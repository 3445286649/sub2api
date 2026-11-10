package service

import (
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
)

func TestLoucerSelectionBindsEachMethodAndPreservesSingleInstance(t *testing.T) {
	cfg := map[string]string{"apiUrl": "https://pay.example", "merchantId": "test", "keyId": "key", "alipayMode": "popup", "wxpayMode": "qrcode", "usdt_gatewayMode": "popup", "allowedNetworks": "bsc_mainnet"}
	for _, method := range []string{payment.TypeAlipay, payment.TypeWxpay, payment.TypeUSDTGateway} {
		original := &payment.InstanceSelection{InstanceID: "42", ProviderKey: payment.ProviderLoucer, Config: cfg}
		selected, err := loucerRuntimeSelection(original, method)
		if err != nil || selected.InstanceID != "42" || original.ProviderKey != payment.ProviderLoucer {
			t.Fatalf("selection: %+v %v", selected, err)
		}
		expected := payment.ProviderGatewayFiat
		if method == payment.TypeUSDTGateway {
			expected = payment.ProviderBepusdt
		}
		if selected.ProviderKey != expected {
			t.Fatalf("method %s provider %s", method, selected.ProviderKey)
		}
		current := &dbent.PaymentProviderInstance{ProviderKey: payment.ProviderLoucer, SupportedTypes: "alipay,wxpay,usdt_gateway"}
		req := CreateOrderRequest{PaymentType: method, CryptoNetwork: "bsc_mainnet"}
		if !sameCryptoInstanceSelection(current, cfg, selected, req) {
			t.Fatal("valid single platform selection rejected")
		}
		if selected.PaymentMode != cfg[method+"Mode"] {
			t.Fatalf("presentation not bound: %+v", selected)
		}
	}
	if _, err := loucerRuntimeSelection(&payment.InstanceSelection{ProviderKey: payment.ProviderLoucer, Config: cfg}, "card"); err == nil {
		t.Fatal("unexpected platform method")
	}
	if _, ok := cfg["channelMethod"]; ok {
		t.Fatal("selection mutated shared credentials")
	}
}

func TestLoucerDisabledMethodsAreNotExposed(t *testing.T) {
	instance := &dbent.PaymentProviderInstance{ProviderKey: payment.ProviderLoucer, SupportedTypes: "alipay", Enabled: true}
	available := buildVisibleMethodSourceAvailability([]*dbent.PaymentProviderInstance{instance})
	vals := map[string]string{SettingPaymentVisibleMethodAlipayEnabled: "true", SettingPaymentVisibleMethodWxpayEnabled: "true", SettingPaymentVisibleMethodAlipaySource: payment.ProviderLoucer, SettingPaymentVisibleMethodWxpaySource: payment.ProviderLoucer}
	if !visibleMethodShouldBeExposed(payment.TypeAlipay, vals, available) || visibleMethodShouldBeExposed(payment.TypeWxpay, vals, available) {
		t.Fatal("platform method toggles leak across payment types")
	}
}
