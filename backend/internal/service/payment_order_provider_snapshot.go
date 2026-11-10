package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
)

type paymentOrderProviderSnapshot struct {
	SchemaVersion      int
	ProviderInstanceID string
	ProviderKey        string
	PaymentMode        string
	MerchantAppID      string
	MerchantID         string
	Currency           string
}

func psOrderProviderSnapshot(order *dbent.PaymentOrder) *paymentOrderProviderSnapshot {
	if order == nil || len(order.ProviderSnapshot) == 0 {
		return nil
	}

	snapshot := &paymentOrderProviderSnapshot{
		SchemaVersion:      psSnapshotIntValue(order.ProviderSnapshot["schema_version"]),
		ProviderInstanceID: psSnapshotStringValue(order.ProviderSnapshot["provider_instance_id"]),
		ProviderKey:        psSnapshotStringValue(order.ProviderSnapshot["provider_key"]),
		PaymentMode:        psSnapshotStringValue(order.ProviderSnapshot["payment_mode"]),
		MerchantAppID:      psSnapshotStringValue(order.ProviderSnapshot["merchant_app_id"]),
		MerchantID:         psSnapshotStringValue(order.ProviderSnapshot["merchant_id"]),
		Currency:           psSnapshotStringValue(order.ProviderSnapshot["currency"]),
	}
	if snapshot.SchemaVersion == 0 &&
		snapshot.ProviderInstanceID == "" &&
		snapshot.ProviderKey == "" &&
		snapshot.PaymentMode == "" &&
		snapshot.MerchantAppID == "" &&
		snapshot.MerchantID == "" &&
		snapshot.Currency == "" {
		return nil
	}
	return snapshot
}

func psSnapshotStringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

func psSnapshotIntValue(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float32:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return n
		}
	}
	return 0
}

func (s *PaymentService) resolveSnapshotOrderProviderInstance(ctx context.Context, order *dbent.PaymentOrder, snapshot *paymentOrderProviderSnapshot) (*dbent.PaymentProviderInstance, error) {
	if s == nil || s.entClient == nil || order == nil || snapshot == nil {
		return nil, nil
	}

	snapshotInstanceID := strings.TrimSpace(snapshot.ProviderInstanceID)
	columnInstanceID := strings.TrimSpace(psStringValue(order.ProviderInstanceID))
	if snapshotInstanceID == "" {
		snapshotInstanceID = columnInstanceID
	}
	if snapshotInstanceID == "" {
		return nil, fmt.Errorf("order %d provider snapshot is missing provider_instance_id", order.ID)
	}
	if columnInstanceID != "" && snapshot.ProviderInstanceID != "" && !strings.EqualFold(columnInstanceID, snapshot.ProviderInstanceID) {
		return nil, fmt.Errorf("order %d provider snapshot instance mismatch: snapshot=%s order=%s", order.ID, snapshot.ProviderInstanceID, columnInstanceID)
	}

	instID, err := strconv.ParseInt(snapshotInstanceID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("order %d provider snapshot instance id is invalid: %s", order.ID, snapshotInstanceID)
	}

	inst, err := s.entClient.PaymentProviderInstance.Get(ctx, instID)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, fmt.Errorf("order %d provider snapshot instance %s is missing", order.ID, snapshotInstanceID)
		}
		return nil, err
	}

	platformBound := inst.ProviderKey == payment.ProviderLoucer && psSnapshotStringValue(order.ProviderSnapshot["platform_provider_key"]) == payment.ProviderLoucer &&
		((order.PaymentType == payment.TypeUSDTGateway && snapshot.ProviderKey == payment.ProviderBepusdt) ||
			((order.PaymentType == payment.TypeAlipay || order.PaymentType == payment.TypeWxpay) && snapshot.ProviderKey == payment.ProviderGatewayFiat))
	if snapshot.ProviderKey != "" && !strings.EqualFold(strings.TrimSpace(inst.ProviderKey), snapshot.ProviderKey) && !platformBound {
		return nil, fmt.Errorf("order %d provider snapshot key mismatch: snapshot=%s instance=%s", order.ID, snapshot.ProviderKey, inst.ProviderKey)
	}

	return inst, nil
}

func expectedNotificationProviderKeyForOrder(registry *payment.Registry, order *dbent.PaymentOrder, instanceProviderKey string) string {
	if order == nil {
		return strings.TrimSpace(instanceProviderKey)
	}

	orderProviderKey := psStringValue(order.ProviderKey)
	if snapshot := psOrderProviderSnapshot(order); snapshot != nil && snapshot.ProviderKey != "" {
		orderProviderKey = snapshot.ProviderKey
	}
	if instanceProviderKey == payment.ProviderLoucer && psSnapshotStringValue(order.ProviderSnapshot["platform_provider_key"]) == payment.ProviderLoucer &&
		(orderProviderKey == payment.ProviderGatewayFiat || orderProviderKey == payment.ProviderBepusdt) {
		return orderProviderKey
	}

	return expectedNotificationProviderKey(registry, order.PaymentType, orderProviderKey, instanceProviderKey)
}

func validateProviderSnapshotMetadata(order *dbent.PaymentOrder, providerKey string, metadata map[string]string) error {
	if providerKey == payment.ProviderJianPay && (order == nil || len(metadata) == 0 || psOrderProviderSnapshot(order) == nil) {
		return fmt.Errorf("JianPay order identity metadata is required")
	}
	if order == nil || len(metadata) == 0 {
		return nil
	}

	snapshot := psOrderProviderSnapshot(order)
	if snapshot == nil {
		return nil
	}

	switch strings.TrimSpace(providerKey) {
	case payment.ProviderGatewayFiat:
		if snapshot.MerchantID == "" || metadata["merchant_id"] != snapshot.MerchantID ||
			metadata["channel_method"] != psSnapshotStringValue(order.ProviderSnapshot["payment_method"]) ||
			metadata["currency"] != payment.DefaultPaymentCurrency {
			return fmt.Errorf("gateway fiat merchant, method or currency mismatch")
		}
	case payment.TypeWxpay:
		if expected := strings.TrimSpace(snapshot.MerchantAppID); expected != "" {
			actual := strings.TrimSpace(metadata["appid"])
			if actual == "" {
				return fmt.Errorf("wxpay notification missing appid")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("wxpay appid mismatch: expected %s, got %s", expected, actual)
			}
		}
		if expected := strings.TrimSpace(snapshot.MerchantID); expected != "" {
			actual := strings.TrimSpace(metadata["mchid"])
			if actual == "" {
				return fmt.Errorf("wxpay notification missing mchid")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("wxpay mchid mismatch: expected %s, got %s", expected, actual)
			}
		}
		if expected := strings.TrimSpace(snapshot.Currency); expected != "" {
			actual := strings.ToUpper(strings.TrimSpace(metadata["currency"]))
			if actual == "" {
				return fmt.Errorf("wxpay notification missing currency")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("wxpay currency mismatch: expected %s, got %s", expected, actual)
			}
		}
		if actual := strings.TrimSpace(metadata["trade_state"]); actual != "" && !strings.EqualFold(actual, "SUCCESS") {
			return fmt.Errorf("wxpay trade_state mismatch: expected SUCCESS, got %s", actual)
		}
	case payment.TypeAlipay:
		if expected := strings.TrimSpace(snapshot.MerchantAppID); expected != "" {
			actual := strings.TrimSpace(metadata["app_id"])
			if actual == "" {
				return fmt.Errorf("alipay app_id missing")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("alipay app_id mismatch: expected %s, got %s", expected, actual)
			}
		}
	case payment.ProviderJianPay:
		if snapshot.MerchantID == "" || metadata["clientNo"] != snapshot.MerchantID {
			return fmt.Errorf("JianPay merchant mismatch")
		}
		if metadata["merchantOrderNo"] != order.OutTradeNo {
			return fmt.Errorf("JianPay merchant order mismatch")
		}
		expectedMethod := "alipay"
		if order.PaymentType == payment.TypeWxpay {
			expectedMethod = "wx"
		}
		if metadata["payMethod"] != expectedMethod {
			return fmt.Errorf("JianPay payment method mismatch")
		}
		expectedCents := strconv.FormatFloat(order.PayAmount*100, 'f', 0, 64)
		if metadata["amount_cents"] != expectedCents {
			return fmt.Errorf("JianPay amount mismatch")
		}
	case payment.TypeEasyPay, payment.ProviderZhifuFM:
		if expected := strings.TrimSpace(snapshot.MerchantID); expected != "" {
			actual := strings.TrimSpace(metadata["pid"])
			if actual == "" {
				return fmt.Errorf("easypay pid missing")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("easypay pid mismatch: expected %s, got %s", expected, actual)
			}
		}
	case payment.TypeStripe:
		if expected := strings.TrimSpace(snapshot.Currency); expected != "" {
			actual := strings.ToUpper(strings.TrimSpace(metadata["currency"]))
			if actual == "" {
				return fmt.Errorf("stripe notification missing currency")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("stripe currency mismatch: expected %s, got %s", expected, actual)
			}
		}
	case payment.TypeAirwallex:
		if expected := strings.TrimSpace(snapshot.MerchantID); expected != "" {
			actual := strings.TrimSpace(metadata["account_id"])
			if actual == "" {
				return fmt.Errorf("airwallex account_id missing")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("airwallex account_id mismatch: expected %s, got %s", expected, actual)
			}
		}
		if expected := strings.TrimSpace(snapshot.Currency); expected != "" {
			actual := strings.ToUpper(strings.TrimSpace(metadata["currency"]))
			if actual == "" {
				return fmt.Errorf("airwallex notification missing currency")
			}
			if !strings.EqualFold(expected, actual) {
				return fmt.Errorf("airwallex currency mismatch: expected %s, got %s", expected, actual)
			}
		}
		if actual := strings.TrimSpace(metadata["status"]); actual != "" && !strings.EqualFold(actual, "SUCCEEDED") {
			return fmt.Errorf("airwallex status mismatch: expected SUCCEEDED, got %s", actual)
		}
	}

	return nil
}

func mergePaymentProviderMetadata(snapshot map[string]any, providerKey string, metadata map[string]string) map[string]any {
	if len(metadata) == 0 {
		return nil
	}
	if strings.TrimSpace(providerKey) != payment.TypeUSDTBSC {
		return nil
	}
	next := cloneProviderSnapshot(snapshot)
	usdt := map[string]any{}
	if existing, ok := next["usdt_bsc"].(map[string]any); ok {
		for k, v := range existing {
			usdt[k] = v
		}
	}
	for _, key := range []string{
		"intent_trade_no",
		"cny_amount",
		"token_amount",
		"locked_cny_per_usdt",
		"locked_at",
		"rate_source",
		"crypto_currency",
		"network",
		"tx_hash",
		"block_number",
		"from_address",
		"to_address",
		"confirmations",
	} {
		if value := strings.TrimSpace(metadata[key]); value != "" {
			usdt[key] = value
		}
	}
	if len(usdt) == 0 {
		return nil
	}
	next["usdt_bsc"] = usdt
	return next
}

func cloneProviderSnapshot(snapshot map[string]any) map[string]any {
	next := map[string]any{}
	for k, v := range snapshot {
		if nested, ok := v.(map[string]any); ok {
			cloned := map[string]any{}
			for nk, nv := range nested {
				cloned[nk] = nv
			}
			next[k] = cloned
			continue
		}
		next[k] = v
	}
	return next
}

func providerMerchantIdentityMetadata(prov payment.Provider) map[string]string {
	if prov == nil {
		return nil
	}
	reporter, ok := prov.(payment.MerchantIdentityProvider)
	if !ok {
		return nil
	}
	return reporter.MerchantIdentityMetadata()
}

// PaymentOrderCryptoReceipt is the on-chain proof shown to the user after a
// crypto order is paid.
type PaymentOrderCryptoReceipt struct {
	TxHash      string
	Amount      string
	Currency    string
	Network     string
	ExplorerURL string
}

var (
	cryptoTxHashPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)
	cryptoAmountPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
)

// PaymentOrderCryptoReceiptOf returns nil unless the order is a paid USDT-BSC
// order with a well-formed transaction hash. Before payment PaymentTradeNo holds
// the internal payment intent (amount, rate, receive address), so it is only
// trusted as a fallback once the order is paid and it looks like a tx hash.
func PaymentOrderCryptoReceiptOf(order *dbent.PaymentOrder) *PaymentOrderCryptoReceipt {
	if order == nil || order.PaidAt == nil {
		return nil
	}
	if quote := bepusdtSnapshotOrder(order); quote != nil && quote.Payment != nil && quote.Status == "PAID" {
		return &PaymentOrderCryptoReceipt{TxHash: quote.Payment.TxHash, Amount: quote.CryptoAmount, Currency: "USDT", Network: quote.Network, ExplorerURL: cryptoReceiptExplorer(quote.Network, quote.Payment.TxHash)}
	}
	switch order.Status {
	case OrderStatusPending, OrderStatusExpired, OrderStatusCancelled:
		return nil
	}
	if order.PaymentType != payment.TypeUSDTBSC && psStringValue(order.ProviderKey) != payment.TypeUSDTBSC {
		return nil
	}
	usdt, _ := order.ProviderSnapshot[payment.TypeUSDTBSC].(map[string]any)
	hash := psSnapshotStringValue(usdt["tx_hash"])
	if !cryptoTxHashPattern.MatchString(hash) {
		hash = strings.TrimSpace(order.PaymentTradeNo)
	}
	if !cryptoTxHashPattern.MatchString(hash) {
		return nil
	}
	receipt := &PaymentOrderCryptoReceipt{TxHash: strings.ToLower(hash), Currency: "USDT", Network: "bsc_mainnet", ExplorerURL: cryptoReceiptExplorer("bsc_mainnet", strings.ToLower(hash))}
	if amount := psSnapshotStringValue(usdt["token_amount"]); cryptoAmountPattern.MatchString(amount) {
		receipt.Amount = amount
	}
	return receipt
}
