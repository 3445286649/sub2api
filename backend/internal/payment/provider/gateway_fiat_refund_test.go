package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

func TestGatewayFiatRefundRequiresFullOfficialAmountAndFixedID(t *testing.T) {
	expiry := time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339)
	created := time.Now().UTC().Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339)
	posts := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refund/reconcile") {
			if r.Method != http.MethodPost {
				t.Errorf("refund reconciliation used %s", r.Method)
			}
			_ = json.NewEncoder(w).Encode(GatewayFiatRefund{RefundRequestID: "gateway-1-refund", AmountFen: 1234, Status: "SUCCEEDED"})
			return
		}
		if r.Method == http.MethodPost {
			posts++
			var req struct {
				AmountFen int64 `json:"amount_fen"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.AmountFen != 1234 {
				t.Errorf("wrong refund amount %d", req.AmountFen)
			}
			_ = json.NewEncoder(w).Encode(GatewayFiatRefund{RefundRequestID: "gateway-1-refund", AmountFen: 1234, Status: "PENDING"})
			return
		}
		_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-1",
			GatewayOrderID: "gateway-1", RequestDigest: strings.Repeat("a", 64), Channel: "alipay", Method: "alipay_qr",
			AmountFen: 1234, Status: "PAID", ProviderOrderID: "alipay-transaction", CreatedAt: created, ExpiresAt: expiry})
	}))
	defer server.Close()
	p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary",
		"apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay_qr"})
	if err != nil {
		t.Fatal(err)
	}
	p.client = server.Client()
	req := payment.RefundRequest{OrderID: "order-1", TradeNo: "gateway-1", Amount: "12.33"}
	if _, err := p.Refund(context.Background(), req); err == nil || posts != 0 {
		t.Fatal("partial refund reached gateway")
	}
	req.Amount = "12.34"
	refund, err := p.Refund(context.Background(), req)
	if err != nil || refund.Status != payment.ProviderStatusPending || refund.RefundID != "gateway-1-refund" || posts != 1 {
		t.Fatalf("refund: %+v %v posts=%d", refund, err, posts)
	}
	query, err := p.QueryRefund(context.Background(), payment.RefundQueryRequest{OrderID: "order-1", RefundID: "gateway-1-refund", Amount: strconv.FormatFloat(12.34, 'f', 2, 64)})
	if err != nil || query.Status != payment.ProviderStatusSuccess || posts != 1 {
		t.Fatalf("refund query: %+v %v posts=%d", query, err, posts)
	}
}

func TestGatewayFiatUncertainRefundStaysPending(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refund") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: "order-1",
			GatewayOrderID: "gateway-1", RequestDigest: strings.Repeat("a", 64), Channel: "alipay", Method: "alipay_qr",
			AmountFen: 1234, Status: "PAID", ProviderOrderID: "alipay-transaction",
			CreatedAt: time.Now().UTC().Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339),
			ExpiresAt: time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339)})
	}))
	defer server.Close()
	p, err := NewGatewayFiat("1", map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary",
		"apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay_qr"})
	if err != nil {
		t.Fatal(err)
	}
	p.client = server.Client()
	result, err := p.Refund(context.Background(), payment.RefundRequest{OrderID: "order-1", TradeNo: "gateway-1", Amount: "12.34"})
	if err != nil || result.Status != payment.ProviderStatusPending || result.RefundID != "gateway-1-refund" {
		t.Fatalf("uncertain refund: %+v %v", result, err)
	}
}
