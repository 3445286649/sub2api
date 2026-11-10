package service

import (
	"context"
	"errors"
	"strconv"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
)

func loucerRuntimeSelection(sel *payment.InstanceSelection, method string) (*payment.InstanceSelection, error) {
	if sel == nil || sel.ProviderKey != payment.ProviderLoucer {
		return sel, nil
	}
	cfg := make(map[string]string, len(sel.Config)+2)
	for k, v := range sel.Config {
		cfg[k] = v
	}
	selected := *sel
	selected.Config = cfg
	cfg["platformProvider"] = payment.ProviderLoucer
	switch method {
	case payment.TypeAlipay, payment.TypeWxpay:
		selected.ProviderKey = payment.ProviderGatewayFiat
		cfg["channelMethod"] = method
	case payment.TypeUSDTGateway:
		selected.ProviderKey = payment.ProviderBepusdt
	default:
		return nil, errors.New("unsupported Loucer platform payment type")
	}
	selected.PaymentMode = cfg[method+"Mode"]
	if selected.PaymentMode == "" {
		selected.PaymentMode = "qrcode"
	}
	cfg["paymentMode"] = selected.PaymentMode
	return &selected, nil
}

func (s *PaymentService) createLoucerOrderProvider(ctx context.Context, inst *dbent.PaymentProviderInstance, order *dbent.PaymentOrder) (payment.Provider, error) {
	cfg, err := s.loadBalancer.GetInstanceConfig(ctx, int64(inst.ID))
	if err != nil {
		return nil, err
	}
	sel, err := loucerRuntimeSelection(&payment.InstanceSelection{ProviderKey: inst.ProviderKey, Config: cfg}, order.PaymentType)
	if err != nil {
		return nil, err
	}
	// Presentation and adapter type come from the original order, while signing
	// credentials remain protected against edits once the instance has history.
	if key := psSnapshotStringValue(order.ProviderSnapshot["provider_key"]); key != sel.ProviderKey {
		return nil, errors.New("platform order adapter mismatch")
	}
	if mode := psSnapshotStringValue(order.ProviderSnapshot["payment_mode"]); mode != "" {
		sel.Config["paymentMode"] = mode
	}
	return createPaymentProviderFromInstance(sel.ProviderKey, strconv.FormatInt(int64(inst.ID), 10), sel.Config)
}

func (s *PaymentService) loucerCryptoDisplay(ctx context.Context, order *dbent.PaymentOrder) (*CreateOrderResponse, error) {
	if order != nil && psSnapshotStringValue(order.ProviderSnapshot["platform_provider_key"]) == payment.ProviderLoucer &&
		psSnapshotStringValue(order.ProviderSnapshot["payment_mode"]) == "popup" && order.Status == OrderStatusPending && order.PayURL == nil && bepusdtSnapshotOrder(order) != nil {
		prov, err := s.getOrderProvider(ctx, order)
		if err != nil {
			return nil, err
		}
		gateway, ok := prov.(*provider.Bepusdt)
		if !ok {
			return nil, errors.New("invalid platform crypto adapter")
		}
		checkout, err := gateway.Cashier(ctx, order.OutTradeNo)
		if err != nil {
			return nil, err
		}
		order, err = s.entClient.PaymentOrder.UpdateOneID(order.ID).SetPayURL(checkout).Save(ctx)
		if err != nil {
			return nil, err
		}
	}
	return BepusdtOrderDisplay(order), nil
}
