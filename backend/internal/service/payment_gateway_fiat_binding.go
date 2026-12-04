package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
)

type gatewayFiatResolvedOrder struct {
	GatewayOrderID string `json:"gateway_order_id"`
	Channel        string `json:"channel"`
	CreatedAt      string `json:"created_at"`
	ExpiresAt      string `json:"expires_at"`
}

func gatewayFiatResolution(quote *provider.GatewayFiatOrder) (gatewayFiatResolvedOrder, error) {
	if quote == nil {
		return gatewayFiatResolvedOrder{}, errors.New("missing gateway fiat order")
	}
	created, err := time.Parse(time.RFC3339, quote.CreatedAt)
	if err != nil {
		return gatewayFiatResolvedOrder{}, err
	}
	expiry, err := time.Parse(time.RFC3339, quote.ExpiresAt)
	if err != nil {
		return gatewayFiatResolvedOrder{}, err
	}
	return gatewayFiatResolvedOrder{quote.GatewayOrderID, quote.Channel,
		created.UTC().Format(time.RFC3339Nano), expiry.UTC().Format(time.RFC3339Nano)}, nil
}

func gatewayFiatMetadataOrder(metadata map[string]string) (*provider.GatewayFiatOrder, error) {
	var quote provider.GatewayFiatOrder
	if err := json.Unmarshal([]byte(metadata["gateway_fiat_order"]), &quote); err != nil {
		return nil, errors.New("missing gateway fiat order evidence")
	}
	return &quote, nil
}

func validateGatewayFiatBinding(order *dbent.PaymentOrder, quote *provider.GatewayFiatOrder) (gatewayFiatResolvedOrder, error) {
	resolved, err := gatewayFiatResolution(quote)
	if err != nil {
		return resolved, err
	}
	snapshot := psOrderProviderSnapshot(order)
	amount, amountErr := payment.YuanToFen(strconv.FormatFloat(order.PayAmount, 'f', 2, 64))
	if snapshot == nil || snapshot.MerchantID == "" || amountErr != nil || quote.AmountFen != amount ||
		psStringValue(order.ProviderKey) != payment.ProviderGatewayFiat || quote.MerchantID != snapshot.MerchantID ||
		quote.OutTradeNo != order.OutTradeNo || quote.Method != psSnapshotStringValue(order.ProviderSnapshot["payment_method"]) ||
		(order.PaymentTradeNo != "" && order.PaymentTradeNo != quote.GatewayOrderID) {
		return resolved, errors.New("gateway fiat payment proof does not match local order")
	}
	nested := gatewayFiatSnapshot(order)
	if nested == nil {
		// Pre-intent legacy orders cannot safely acquire an RSA identity. Keep
		// their existing exact expiry and transaction identity requirements.
		expiry, _ := time.Parse(time.RFC3339, quote.ExpiresAt)
		if quote.Channel == "zhifufm_rsa" || order.PaymentTradeNo == "" || !expiry.Equal(order.ExpiresAt.Truncate(time.Second)) ||
			psSnapshotStringValue(order.ProviderSnapshot["platform_provider_key"]) == payment.ProviderLoucer {
			return resolved, errors.New("gateway fiat creation snapshot missing")
		}
		return resolved, nil
	}
	input, err := gatewayFiatStoredRequest(order)
	if err != nil {
		return resolved, err
	}
	if err := quote.ValidateIntent(snapshot.MerchantID, input); err != nil {
		return resolved, err
	}
	if psSnapshotStringValue(nested["request_digest"]) != quote.RequestDigest {
		return resolved, errors.New("gateway fiat original digest mismatch")
	}
	if raw, exists := nested["resolved_order"]; exists {
		var previous gatewayFiatResolvedOrder
		data, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(data, &previous) != nil || previous != resolved {
			return resolved, errors.New("gateway fiat resolved order changed")
		}
		expiry, _ := time.Parse(time.RFC3339, resolved.ExpiresAt)
		if !expiry.Equal(order.ExpiresAt) {
			return resolved, errors.New("gateway fiat persisted expiry mismatch")
		}
	} else {
		original, _ := time.Parse(time.RFC3339, input.ExpiresAt)
		if !original.Equal(order.ExpiresAt.Truncate(time.Second)) {
			return resolved, errors.New("gateway fiat unbound expiry mismatch")
		}
	}
	return resolved, nil
}

// All network calls happen before this short transaction. Serialize binding and
// snapshot changes on the order row, and always merge with its latest contents.
func (s *PaymentService) persistGatewayFiatOrder(ctx context.Context, id int64, quote *provider.GatewayFiatOrder,
	mutate func(*dbent.PaymentOrder, *dbent.PaymentOrderUpdateOne) error) (*dbent.PaymentOrder, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := lockCryptoPaymentOrder(ctx, tx.Client(), id); err != nil {
		return nil, err
	}
	order, err := tx.PaymentOrder.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	resolved, err := validateGatewayFiatBinding(order, quote)
	if err != nil {
		return nil, err
	}
	beforeSnapshot, err := json.Marshal(order.ProviderSnapshot)
	if err != nil {
		return nil, err
	}
	update := tx.PaymentOrder.UpdateOneID(id)
	if nested := gatewayFiatSnapshot(order); nested != nil {
		if _, exists := nested["resolved_order"]; !exists {
			nested["resolved_order"] = resolved
			expiry, _ := time.Parse(time.RFC3339, resolved.ExpiresAt)
			update.SetPaymentTradeNo(quote.GatewayOrderID).SetExpiresAt(expiry)
		}
	}
	if mutate != nil {
		if err := mutate(order, update); err != nil {
			return nil, err
		}
	}
	afterSnapshot, err := json.Marshal(order.ProviderSnapshot)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(beforeSnapshot, afterSnapshot) {
		update.SetProviderSnapshot(order.ProviderSnapshot)
	}
	// Repeated proofs must not refresh expiry grace windows or invalidate the
	// updated_at version used by an in-progress fulfillment lease.
	if len(update.Mutation().Fields()) == 0 && len(update.Mutation().ClearedFields()) == 0 {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return order.Unwrap(), nil
	}
	// First-time binding of an older order must not reopen its payment grace
	// window either. Only a real status transition starts a new status timestamp.
	if _, changed := update.Mutation().Status(); !changed {
		update.SetUpdatedAt(order.UpdatedAt)
	}
	fresh, err := update.Save(ctx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return fresh.Unwrap(), nil
}
