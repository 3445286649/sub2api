package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

func TestGatewayFiatCreateQueryAndVerifyEvent(t *testing.T) {
	var created int
	now := time.Now().UTC().Truncate(time.Second)
	expiry := now.Add(30 * time.Minute).Format(time.RFC3339)
	createdAt := now.Format(time.RFC3339)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Merchant-Id") != "subapi" || r.Header.Get("X-Key-Id") != "primary" {
			t.Errorf("wrong merchant identity")
			w.WriteHeader(401)
			return
		}
		body, _ := io.ReadAll(r.Body)
		want := BepusdtSignature(strings.Repeat("a", 32), "subapi", "primary", r.Method, r.URL.EscapedPath(),
			r.Header.Get("X-Timestamp"), r.Header.Get("X-Nonce"), body)
		if r.Header.Get("X-Signature") != want {
			t.Error("invalid gateway request signature")
			w.WriteHeader(401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v2/merchant/fiat/orders":
			created++
			var req GatewayFiatCreateRequest
			if err := json.Unmarshal(body, &req); err != nil || req.AmountFen != 1234 || req.Method != "jianpay" || req.ExpiresAt != expiry {
				t.Errorf("wrong create request: %+v %v", req, err)
			}
			w.WriteHeader(http.StatusCreated)
		case "GET /api/v2/merchant/fiat/orders/order-1":
		default:
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-1",
			GatewayOrderID: "gateway-1", RequestDigest: GatewayFiatRequestDigest("subapi", GatewayFiatCreateRequest{
				OutTradeNo: "order-1", AmountFen: 1234, Method: "jianpay", ExpiresAt: expiry}),
			Channel: "jianpay", Method: "jianpay", AmountFen: 1234, Status: "WAITING", ProviderOrderID: "provider-1",
			PayURL: "https://pay.example/1", CreatedAt: createdAt, ExpiresAt: expiry})
	}))
	defer server.Close()
	p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary",
		"apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "jianpay"})
	if err != nil {
		t.Fatal(err)
	}
	p.client = server.Client()
	p.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	result, err := p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "order-1", Amount: "12.34", ExpiresAt: expiry})
	if err != nil || result.TradeNo != "gateway-1" || created != 1 {
		t.Fatalf("create: %+v %v", result, err)
	}
	queried, err := p.QueryOrder(context.Background(), "order-1")
	if err != nil || queried.TradeNo != "gateway-1" || queried.Amount != 12.34 {
		t.Fatalf("query: %+v %v", queried, err)
	}
	event := GatewayFiatEvent{EventID: "event-1", Order: GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-1",
		GatewayOrderID: "gateway-1", RequestDigest: GatewayFiatRequestDigest("subapi", GatewayFiatCreateRequest{
			OutTradeNo: "order-1", AmountFen: 1234, Method: "jianpay", ExpiresAt: expiry}),
		Channel: "jianpay", Method: "jianpay", AmountFen: 1234, Status: "PAID",
		ProviderOrderID: "provider-1", CreatedAt: createdAt, ExpiresAt: expiry}}
	raw, _ := json.Marshal(event)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	headers := map[string]string{"x-merchant-id": "subapi", "x-key-id": "primary", "x-timestamp": ts,
		"x-nonce": "fixture_nonce_0001", "request-path": GatewayFiatWebhookPath}
	if _, err := p.VerifyEvent(string(raw), headers); err == nil {
		t.Fatal("unsigned event accepted")
	}
	headers["x-signature"] = BepusdtSignature(strings.Repeat("b", 32), "subapi", "primary", http.MethodPost,
		GatewayFiatWebhookPath, ts, headers["x-nonce"], raw)
	verified, err := p.VerifyEvent(string(raw), headers)
	if err != nil || verified.EventID != "event-1" {
		t.Fatalf("signed event: %+v %v", verified, err)
	}
	event.Order.AmountFen++
	tampered, _ := json.Marshal(event)
	if _, err := p.VerifyEvent(string(tampered), headers); err == nil {
		t.Fatal("tampered callback accepted")
	}
}

func TestGatewayFiatCloseRequiresConfirmedClosedStatus(t *testing.T) {
	expiry := time.Now().UTC().Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v2/merchant/fiat/orders/order-close/close" {
			t.Errorf("unexpected close request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-close",
			GatewayOrderID: "gateway-close", RequestDigest: strings.Repeat("a", 64), Channel: "alipay", Method: "alipay_qr",
			AmountFen: 1234, Status: "EXPIRED", CreatedAt: time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), ExpiresAt: expiry})
	}))
	defer server.Close()
	p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary",
		"apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay_qr"})
	if err != nil {
		t.Fatal(err)
	}
	p.client = server.Client()
	closed, err := p.CloseOrder(context.Background(), "order-close")
	if err != nil || closed.Status != "EXPIRED" {
		t.Fatalf("close: %+v %v", closed, err)
	}
}
