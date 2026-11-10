package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGatewayFiatCloseSignsEmptyBodyAndChecksResponse(t *testing.T) {
	for _, tc := range []struct {
		name, status, mutation string
		accepted               bool
	}{
		{"expired", "EXPIRED", "", true}, {"cancelled", "CANCELLED", "", true},
		{"paid", "PAID", "", true}, {"review", "REVIEW", "", true},
		{"waiting", "WAITING", "", false}, {"creating", "CREATING", "", false},
		{"wrong order", "EXPIRED", "order", false}, {"wrong merchant", "EXPIRED", "merchant", false},
		{"wrong method", "EXPIRED", "method", false}, {"wrong channel", "EXPIRED", "channel", false},
		{"invalid amount", "EXPIRED", "amount", false}, {"invalid timestamp", "EXPIRED", "timestamp", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Second)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v2/merchant/fiat/orders/order-close/close" {
					t.Errorf("unexpected close request: %s %s", r.Method, r.URL.Path)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || len(body) != 0 {
					t.Errorf("close body must be empty: %q %v", body, err)
				}
				want := BepusdtSignature(strings.Repeat("a", 32), "subapi", "primary", r.Method, r.URL.EscapedPath(), r.Header.Get("X-Timestamp"), r.Header.Get("X-Nonce"), nil)
				if r.Header.Get("X-Merchant-Id") != "subapi" || r.Header.Get("X-Key-Id") != "primary" || r.Header.Get("X-Signature") != want {
					t.Error("close HMAC identity mismatch")
				}
				order := GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-close", GatewayOrderID: "gateway-close",
					RequestDigest: strings.Repeat("c", 64), Channel: "alipay", Method: "alipay_qr", AmountFen: 100, Status: tc.status,
					CreatedAt: now.Add(-time.Hour).Format(time.RFC3339), ExpiresAt: now.Add(-time.Minute).Format(time.RFC3339)}
				switch tc.mutation {
				case "order":
					order.OutTradeNo = "another-order"
				case "merchant":
					order.MerchantID = "another-merchant"
				case "method":
					order.Method = "alipay_web"
				case "channel":
					order.Channel = "wxpay"
				case "amount":
					order.AmountFen = 0
				case "timestamp":
					order.ExpiresAt = "invalid"
				}
				if err := json.NewEncoder(w).Encode(order); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay_qr"})
			if err != nil {
				t.Fatal(err)
			}
			order, err := p.CloseOrder(context.Background(), "order-close")
			if (err == nil) != tc.accepted {
				t.Fatalf("accepted=%v response=%+v error=%v", tc.accepted, order, err)
			}
		})
	}
}
