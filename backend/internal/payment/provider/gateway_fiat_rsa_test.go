package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestGatewayFiatRSACreateAndQuery(t *testing.T) {
	created := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	intent := GatewayFiatCreateRequest{OutTradeNo: "rsa-order", AmountFen: 100, Method: "alipay", ExpiresAt: created.Add(30 * time.Minute).Format(time.RFC3339)}
	quote := GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: intent.OutTradeNo,
		GatewayOrderID: "rsa-gateway", RequestDigest: GatewayFiatRequestDigest("subapi", intent), Channel: "zhifufm_rsa",
		Method: intent.Method, AmountFen: intent.AmountFen, Status: "WAITING", QRCode: "https://pay.example/qr",
		CreatedAt: created.Format(time.RFC3339), ExpiresAt: created.Add(14*time.Minute + 57*time.Second).Format(time.RFC3339)}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var got GatewayFiatCreateRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
			require.Equal(t, intent, got)
		}
		require.NoError(t, json.NewEncoder(w).Encode(quote))
	}))
	defer server.Close()
	p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary",
		"apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay"})
	require.NoError(t, err)
	p.client = server.Client()
	result, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: intent.OutTradeNo, Amount: "1.00", ExpiresAt: intent.ExpiresAt})
	require.NoError(t, err)
	require.Equal(t, quote.ExpiresAt, result.Metadata["expires_at"])
	require.Equal(t, quote.Channel, result.Metadata["channel"])
	require.Equal(t, quote.RequestDigest, result.Metadata["request_digest"])
	queried, err := p.QueryOrder(context.Background(), intent.OutTradeNo)
	require.NoError(t, err)
	require.Equal(t, quote.CreatedAt, queried.Metadata["created_at"])
	require.Equal(t, quote.GatewayOrderID, queried.Metadata["gateway_order_id"])
	quote.Status = "PAID"
	_, err = p.Refund(context.Background(), payment.RefundRequest{OrderID: intent.OutTradeNo, TradeNo: quote.GatewayOrderID, Amount: "1.00"})
	require.ErrorContains(t, err, "official-channel", "recognizing RSA must not enable official refunds")
}

func TestGatewayFiatRSAIntentValidation(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		change func(*GatewayFiatOrder, *GatewayFiatCreateRequest)
		ok     bool
	}{
		{"shortened", func(*GatewayFiatOrder, *GatewayFiatCreateRequest) {}, true},
		{"rounded down", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) {
			o.ExpiresAt = base.Add(14*time.Minute + 57*time.Second).Format(time.RFC3339)
		}, true},
		{"wxpay", func(o *GatewayFiatOrder, r *GatewayFiatCreateRequest) { o.Method, r.Method = "wxpay", "wxpay" }, false},
		{"unknown channel", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.Channel = "unknown" }, false},
		{"below minimum", func(o *GatewayFiatOrder, r *GatewayFiatCreateRequest) { o.AmountFen, r.AmountFen = 99, 99 }, false},
		{"old channel shortened", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.Channel = "zhifufm" }, false},
		{"old channel exact", func(o *GatewayFiatOrder, r *GatewayFiatCreateRequest) {
			o.Channel, o.ExpiresAt = "zhifufm", r.ExpiresAt
		}, true},
		{"extended intent", func(_ *GatewayFiatOrder, r *GatewayFiatCreateRequest) {
			r.ExpiresAt = base.Add(10 * time.Minute).Format(time.RFC3339)
		}, false},
		{"over fifteen", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) {
			o.ExpiresAt = base.Add(15*time.Minute + time.Second).Format(time.RFC3339)
		}, false},
		{"zero duration", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.ExpiresAt = o.CreatedAt }, false},
		{"negative duration", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) {
			o.ExpiresAt = base.Add(-time.Second).Format(time.RFC3339)
		}, false},
		{"malformed", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.ExpiresAt = "tomorrow" }, false},
		{"fractional", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.CreatedAt = "2026-12-04T12:00:00.1Z" }, false},
		{"non UTC", func(o *GatewayFiatOrder, _ *GatewayFiatCreateRequest) { o.CreatedAt = "2026-12-04T20:00:00+08:00" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := GatewayFiatCreateRequest{OutTradeNo: "rsa-order", AmountFen: 100, Method: "alipay", ExpiresAt: base.Add(30 * time.Minute).Format(time.RFC3339)}
			order := GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: request.OutTradeNo, GatewayOrderID: "rsa-gateway",
				Channel: "zhifufm_rsa", Method: "alipay", AmountFen: 100, Status: "PAID", CreatedAt: base.Format(time.RFC3339), ExpiresAt: base.Add(15 * time.Minute).Format(time.RFC3339)}
			tc.change(&order, &request)
			order.RequestDigest = GatewayFiatRequestDigest("subapi", request)
			err := order.ValidateIntent("subapi", request)
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
