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

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

func TestLoucerFiatUsesGenericMethodsAndRestrictedCashier(t *testing.T) {
	for _, method := range []string{"alipay", "wxpay"} {
		for _, mode := range []string{"qrcode", "popup"} {
			t.Run(method+"/"+mode, func(t *testing.T) {
				now := time.Now().UTC().Truncate(time.Second)
				expiry := now.Add(30 * time.Minute).Format(time.RFC3339)
				cashierCalls := 0
				server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, _ := io.ReadAll(r.Body)
					want := BepusdtSignature(strings.Repeat("a", 32), "merchant", "primary", r.Method, r.URL.EscapedPath(), r.Header.Get("X-Timestamp"), r.Header.Get("X-Nonce"), body)
					if r.Header.Get("X-Signature") != want {
						t.Error("unsigned platform request")
						w.WriteHeader(401)
						return
					}
					if r.URL.Path == "/api/v2/merchant/cashier" {
						cashierCalls++
						var input map[string]string
						_ = json.Unmarshal(body, &input)
						if input["kind"] != "fiat" || input["out_trade_no"] != "local-order" {
							t.Error("cashier scope mismatch")
						}
						_ = json.NewEncoder(w).Encode(map[string]string{"path": "/pay/restricted-token"})
						return
					}
					var input GatewayFiatCreateRequest
					_ = json.Unmarshal(body, &input)
					if input.Method != method || input.AmountFen != 1234 || input.OpenID != "" || input.ClientIP != "" {
						t.Errorf("platform caller knows an upstream method: %+v", input)
					}
					_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "merchant", OutTradeNo: input.OutTradeNo, GatewayOrderID: "gateway-order", RequestDigest: GatewayFiatRequestDigest("merchant", input), Method: method, Channel: "jianpay", AmountFen: 1234, Status: "WAITING", QRCode: "PAYMENT-CODE", PayURL: "https://upstream.example/pay", CreatedAt: now.Format(time.RFC3339), ExpiresAt: expiry})
				}))
				defer server.Close()
				p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "merchant", "keyId": "primary", "apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": method, "paymentMode": mode})
				if err != nil {
					t.Fatal(err)
				}
				p.client = server.Client()
				result, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "local-order", Amount: "12.34", ExpiresAt: expiry})
				if err != nil {
					t.Fatal(err)
				}
				if mode == "popup" && (result.PayURL != server.URL+"/pay/restricted-token" || cashierCalls != 1) {
					t.Fatalf("popup not bound to platform cashier: %+v", result)
				}
				if mode == "qrcode" && (result.QRCode != "PAYMENT-CODE" || cashierCalls != 0) {
					t.Fatal("QR mode discarded real payment code")
				}
			})
		}
	}
}

func TestLoucerFiatPresentation(t *testing.T) {
	for _, tc := range []struct {
		name, presentation, qr, mode string
		cashier                      bool
	}{
		{"auto hosted qr preference", "auto", "", "qrcode", false},
		{"auto hosted popup preference", "auto", "", "popup", false},
		{"upstream with QR", "upstream", "PAYMENT-CODE", "qrcode", false},
		{"Loucer hosted", "loucer", "", "qrcode", true},
		{"auto true QR", "auto", "PAYMENT-CODE", "qrcode", false},
		{"auto popup true QR", "auto", "PAYMENT-CODE", "popup", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Second)
			expiry := now.Add(30 * time.Minute).Format(time.RFC3339)
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/merchant/cashier" {
					calls++
					_ = json.NewEncoder(w).Encode(map[string]string{"path": "/pay/restricted"})
					return
				}
				var input GatewayFiatCreateRequest
				_ = json.NewDecoder(r.Body).Decode(&input)
				_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "merchant", OutTradeNo: input.OutTradeNo, GatewayOrderID: "gateway-order", RequestDigest: GatewayFiatRequestDigest("merchant", input), Channel: "zhifufm", Method: "alipay", AmountFen: 100, Status: "WAITING", Presentation: tc.presentation, QRCode: tc.qr, PayURL: "https://upstream.example/pay", CreatedAt: now.Format(time.RFC3339), ExpiresAt: expiry})
			}))
			defer server.Close()
			p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "merchant", "keyId": "primary", "apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay", "paymentMode": tc.mode})
			if err != nil {
				t.Fatal(err)
			}
			p.client = server.Client()
			result, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "local-order", Amount: "1.00", ExpiresAt: expiry})
			if err != nil {
				t.Fatal(err)
			}
			if tc.cashier {
				if calls != 1 || result.PayURL != server.URL+"/pay/restricted" || result.QRCode != "" || result.Metadata["payment_mode"] != "popup" {
					t.Fatalf("cashier: %+v calls=%d", result, calls)
				}
			} else {
				if calls != 0 || result.PayURL != "https://upstream.example/pay" {
					t.Fatalf("extra hop: %+v", result)
				}
				if tc.qr == "" || tc.presentation == "upstream" {
					if result.Metadata["payment_mode"] != "popup" || result.QRCode != "" {
						t.Fatalf("native page ignored: %+v", result)
					}
				} else if result.QRCode != tc.qr {
					t.Fatal("real QR lost")
				}
			}
		})
	}
}
