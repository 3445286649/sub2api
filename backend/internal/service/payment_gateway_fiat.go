package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
)

func (s *PaymentService) HandleGatewayFiatEvent(ctx context.Context, raw string, headers map[string]string) (string, error) {
	var untrusted provider.GatewayFiatEvent
	if json.Unmarshal([]byte(raw), &untrusted) != nil || !gatewayFiatLocalID(untrusted.Order.OutTradeNo) {
		return "", errors.New("invalid gateway fiat callback")
	}
	order, err := s.entClient.PaymentOrder.Query().Where(paymentorder.OutTradeNoEQ(untrusted.Order.OutTradeNo)).Only(ctx)
	if err != nil {
		return "", err
	}
	if psStringValue(order.ProviderKey) != payment.ProviderGatewayFiat {
		return "", errors.New("gateway fiat callback provider mismatch")
	}
	prov, err := s.getOrderProvider(ctx, order)
	if err != nil {
		return "", err
	}
	gateway, ok := prov.(*provider.GatewayFiat)
	if !ok {
		return "", errors.New("invalid gateway fiat provider")
	}
	event, err := gateway.VerifyEvent(raw, headers)
	if err != nil {
		return "", err
	}
	if err := s.reserveBepusdtCallbackNonce(ctx, order, headers); err != nil {
		return "", err
	}
	confirmed, err := gateway.Query(ctx, order.OutTradeNo)
	if err != nil {
		return "", err
	}
	expectedFen, err := payment.YuanToFen(strconv.FormatFloat(order.PayAmount, 'f', 2, 64))
	if err != nil {
		return "", err
	}
	if confirmed.Status != "PAID" || confirmed.GatewayOrderID != event.Order.GatewayOrderID ||
		confirmed.RequestDigest != event.Order.RequestDigest || confirmed.ProviderOrderID == "" ||
		confirmed.ProviderOrderID != event.Order.ProviderOrderID || confirmed.Channel != event.Order.Channel ||
		confirmed.Method != event.Order.Method || confirmed.AmountFen != expectedFen || event.Order.AmountFen != expectedFen ||
		order.PaymentTradeNo != "" && order.PaymentTradeNo != confirmed.GatewayOrderID {
		return "", fmt.Errorf("gateway fiat payment proof does not match local order")
	}
	confirmedBinding, err := gatewayFiatResolution(confirmed)
	if err != nil {
		return "", err
	}
	eventBinding, err := gatewayFiatResolution(&event.Order)
	if err != nil || confirmedBinding != eventBinding || confirmed.OutTradeNo != event.Order.OutTradeNo {
		return "", errors.New("gateway fiat callback does not match confirmed order")
	}
	order, err = s.persistGatewayFiatOrder(ctx, order.ID, confirmed, nil)
	if err != nil {
		return "", err
	}
	metadata := gateway.MerchantIdentityMetadata()
	metadata["provider_order_id"] = confirmed.ProviderOrderID
	notification := &payment.PaymentNotification{OrderID: order.OutTradeNo, TradeNo: confirmed.GatewayOrderID,
		Amount: float64(expectedFen) / 100, Status: payment.NotificationStatusSuccess, Metadata: metadata}
	if err := s.HandlePaymentNotification(ctx, notification, payment.ProviderGatewayFiat); err != nil {
		return "", err
	}
	return event.EventID, nil
}

func gatewayFiatLocalID(value string) bool {
	return value != "" && len(value) <= 64
}
