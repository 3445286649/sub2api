//go:build unit

package service

import (
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestGatewayFiatVisibleMethodSourceAndAvailability(t *testing.T) {
	for _, tc := range []struct{ method, source string }{
		{payment.TypeAlipay, VisibleMethodSourceGatewayAlipay},
		{payment.TypeWxpay, VisibleMethodSourceGatewayWechat},
	} {
		require.Equal(t, tc.source, NormalizeVisibleMethodSource(tc.method, payment.ProviderGatewayFiat))
		key, ok := VisibleMethodProviderKeyForSource(tc.method, tc.source)
		require.True(t, ok)
		require.Equal(t, payment.ProviderGatewayFiat, key)
	}
	instance := &dbent.PaymentProviderInstance{ProviderKey: payment.ProviderGatewayFiat, SupportedTypes: "alipay,wxpay", Enabled: true}
	require.ElementsMatch(t, []string{payment.TypeAlipay, payment.TypeWxpay}, enabledVisibleMethodsForProvider(instance.ProviderKey, instance.SupportedTypes))
	available := buildVisibleMethodSourceAvailability([]*dbent.PaymentProviderInstance{instance})
	require.True(t, available[VisibleMethodSourceGatewayAlipay])
	require.True(t, available[VisibleMethodSourceGatewayWechat])
}

func TestGatewayFiatInstanceRequiresOneMatchingMethod(t *testing.T) {
	for _, tc := range []struct {
		method string
		types  string
		valid  bool
	}{
		{"alipay_qr", "alipay", true},
		{"wx_native", "wxpay", true},
		{"jianpay_wxpay", "wxpay", true},
		{"zhifufm_wxpay", "wxpay", true},
		{"alipay_qr", "wxpay", false},
		{"wx_native", "alipay", false},
		{"alipay_qr", "alipay,wxpay", false},
		{"unknown", "alipay", false},
	} {
		err := validateGatewayFiatMethod(payment.ProviderGatewayFiat, map[string]string{"channelMethod": tc.method}, tc.types, true)
		if (err == nil) != tc.valid {
			t.Fatalf("method=%s types=%s valid=%v error=%v", tc.method, tc.types, tc.valid, err)
		}
	}
}
