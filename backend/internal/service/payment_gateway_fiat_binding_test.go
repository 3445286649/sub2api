//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func gatewayFiatRSAFixture(t *testing.T, client *dbent.Client, endpoint string) (*PaymentService, *dbent.PaymentOrder, CreateOrderRequest, provider.GatewayFiatOrder) {
	t.Helper()
	ctx := context.Background()
	created := time.Now().UTC().Truncate(time.Second)
	cfg := map[string]string{"apiUrl": endpoint, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32),
		"callbackSecret": strings.Repeat("b", 32), "channelMethod": "alipay"}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	inst, err := client.PaymentProviderInstance.Create().SetProviderKey(payment.ProviderGatewayFiat).SetName("RSA fixture").
		SetConfig(string(raw)).SetEnabled(true).SetSupportedTypes(payment.TypeAlipay).Save(ctx)
	require.NoError(t, err)
	user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("rsa").SetPasswordHash("h").Save(ctx)
	require.NoError(t, err)
	req := CreateOrderRequest{UserID: user.ID, Amount: 1, PaymentType: payment.TypeAlipay, OrderType: payment.OrderTypeBalance, ClientRequestID: uuid.NewString()}
	sel := &payment.InstanceSelection{InstanceID: strconv.FormatInt(inst.ID, 10), ProviderKey: payment.ProviderGatewayFiat, Config: cfg, SupportedTypes: payment.TypeAlipay}
	orderNo := "rsa-" + uuid.NewString()
	expiry := created.Add(30 * time.Minute)
	order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
		SetAmount(1).SetPayAmount(1).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo(orderNo).
		SetPaymentType(payment.TypeAlipay).SetOrderType(payment.OrderTypeBalance).SetProviderKey(payment.ProviderGatewayFiat).SetProviderInstanceID(sel.InstanceID).
		SetClientRequestID(req.ClientRequestID).SetPaymentTradeNo("").SetStatus(OrderStatusPending).SetExpiresAt(expiry).
		SetClientIP("127.0.0.1").SetSrcHost("example.com").SetProviderSnapshot(buildGatewayFiatInitialSnapshot(sel, req, orderNo, 1, expiry)).Save(ctx)
	require.NoError(t, err)
	input, err := gatewayFiatStoredRequest(order)
	require.NoError(t, err)
	quote := provider.GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: orderNo, GatewayOrderID: "gateway-" + uuid.NewString(),
		RequestDigest: provider.GatewayFiatRequestDigest("subapi", input), Channel: "zhifufm_rsa", Method: "alipay", AmountFen: 100, Status: "WAITING",
		PayURL: "https://pay.example/rsa", QRCode: "https://pay.example/qr", Presentation: "upstream", ProviderOrderID: "platform-rsa",
		CreatedAt: created.Format(time.RFC3339), ExpiresAt: created.Add(14*time.Minute + 59*time.Second).Format(time.RFC3339)}
	svc := &PaymentService{entClient: client, configService: NewPaymentConfigService(client, &paymentFulfillmentSettingRepoStub{}, nil),
		loadBalancer: payment.NewDefaultLoadBalancer(client, nil), registry: payment.NewRegistry(), resumeService: NewPaymentResumeService([]byte(strings.Repeat("r", 32)))}
	return svc, order, req, quote
}

func TestGatewayFiatRSABindingIsImmutable(t *testing.T) {
	ctx := context.Background()
	client := newPaymentOrderLifecycleTestClient(t)
	svc, order, _, quote := gatewayFiatRSAFixture(t, client, "https://gateway.example")
	bound, err := svc.persistGatewayFiatOrder(ctx, order.ID, &quote, nil)
	require.NoError(t, err)
	bound, err = client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	unchanged, err := svc.persistGatewayFiatOrder(ctx, order.ID, &quote, nil)
	require.NoError(t, err)
	require.True(t, unchanged.UpdatedAt.Equal(bound.UpdatedAt), "repeated proof must preserve fulfillment lease and expiry grace")
	for _, tc := range []struct {
		name   string
		mutate func(*provider.GatewayFiatOrder)
	}{
		{"id", func(q *provider.GatewayFiatOrder) { q.GatewayOrderID += "x" }},
		{"channel", func(q *provider.GatewayFiatOrder) {
			q.Channel = "zhifufm"
			q.ExpiresAt = order.ExpiresAt.Format(time.RFC3339)
		}},
		{"created", func(q *provider.GatewayFiatOrder) {
			v, _ := time.Parse(time.RFC3339, q.CreatedAt)
			q.CreatedAt = v.Add(time.Second).Format(time.RFC3339)
		}},
		{"expiry within bounds", func(q *provider.GatewayFiatOrder) {
			v, _ := time.Parse(time.RFC3339, q.ExpiresAt)
			q.ExpiresAt = v.Add(-time.Second).Format(time.RFC3339)
		}},
		{"merchant", func(q *provider.GatewayFiatOrder) { q.MerchantID = "other" }},
		{"local id", func(q *provider.GatewayFiatOrder) { q.OutTradeNo += "x" }},
		{"amount", func(q *provider.GatewayFiatOrder) { q.AmountFen++ }},
		{"digest", func(q *provider.GatewayFiatOrder) { q.RequestDigest = strings.Repeat("f", 64) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := quote
			tc.mutate(&changed)
			_, err := svc.persistGatewayFiatOrder(ctx, order.ID, &changed, nil)
			require.Error(t, err)
			fresh, err := client.PaymentOrder.Get(ctx, order.ID)
			require.NoError(t, err)
			require.Equal(t, bound.ProviderSnapshot, fresh.ProviderSnapshot)
			require.Equal(t, bound.ExpiresAt, fresh.ExpiresAt)
		})
	}
}

func TestGatewayFiatRSAFirstBindingPreservesExpiredGrace(t *testing.T) {
	ctx := context.Background()
	client := newPaymentOrderLifecycleTestClient(t)
	svc, order, _, quote := gatewayFiatRSAFixture(t, client, "https://gateway.example")
	ended := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	_, err := client.PaymentOrder.UpdateOneID(order.ID).SetStatus(OrderStatusExpired).SetUpdatedAt(ended).Save(ctx)
	require.NoError(t, err)
	bound, err := svc.persistGatewayFiatOrder(ctx, order.ID, &quote, nil)
	require.NoError(t, err)
	require.True(t, ended.Equal(bound.UpdatedAt), "binding must not reopen an expired order's recovery window")
	require.Equal(t, OrderStatusExpired, bound.Status)
}

func TestGatewayFiatRSARecoveryBindsLostCreateResponse(t *testing.T) {
	var quote provider.GatewayFiatOrder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/v2/merchant/fiat/orders/"+quote.OutTradeNo, r.URL.Path)
		require.NoError(t, json.NewEncoder(w).Encode(quote))
	}))
	defer server.Close()
	client := newPaymentOrderLifecycleTestClient(t)
	svc, order, _, initial := gatewayFiatRSAFixture(t, client, server.URL)
	quote = initial
	token, err := svc.resumeService.CreateToken(ResumeTokenClaims{OrderID: order.ID, UserID: order.UserID, ProviderKey: payment.ProviderGatewayFiat,
		ProviderInstanceID: psStringValue(order.ProviderInstanceID), PaymentType: payment.TypeAlipay, CanonicalReturnURL: "https://example.com/payment/result"})
	require.NoError(t, err)
	recovered, err := svc.GetPublicOrderByResumeToken(context.Background(), token)
	require.NoError(t, err)
	require.Equal(t, quote.GatewayOrderID, recovered.PaymentTradeNo)
	require.Equal(t, quote.ExpiresAt, recovered.ExpiresAt.UTC().Format(time.RFC3339))
	stored, err := client.PaymentOrder.Get(context.Background(), order.ID)
	require.NoError(t, err)
	recoveredJSON, _ := json.Marshal(recovered.ProviderSnapshot)
	storedJSON, _ := json.Marshal(stored.ProviderSnapshot)
	require.JSONEq(t, string(recoveredJSON), string(storedJSON))
	require.True(t, recovered.ExpiresAt.Equal(stored.ExpiresAt))
}

func TestGatewayFiatRSALateCreatePreservesTerminalAndSnapshot(t *testing.T) {
	for _, status := range []string{OrderStatusPaid, OrderStatusCompleted, OrderStatusCancelled, OrderStatusExpired, OrderStatusRefunded} {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()
			client := newPaymentOrderLifecycleTestClient(t)
			var quote provider.GatewayFiatOrder
			var order *dbent.PaymentOrder
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fresh, err := client.PaymentOrder.Get(ctx, order.ID)
				require.NoError(t, err)
				fresh.ProviderSnapshot["concurrent_note"] = "preserved"
				gatewayFiatSnapshot(fresh)["concurrent_nested"] = "preserved"
				_, err = client.PaymentOrder.UpdateOneID(order.ID).SetStatus(status).SetProviderSnapshot(fresh.ProviderSnapshot).Save(ctx)
				require.NoError(t, err)
				require.NoError(t, json.NewEncoder(w).Encode(quote))
			}))
			defer server.Close()
			svc, initialOrder, req, initialQuote := gatewayFiatRSAFixture(t, client, server.URL)
			order, quote = initialOrder, initialQuote
			response, err := svc.resumeGatewayFiatCreation(ctx, order, req)
			require.NoError(t, err)
			require.Equal(t, status, response.Status)
			require.Empty(t, response.PayURL)
			require.Empty(t, response.QRCode)
			fresh, err := client.PaymentOrder.Get(ctx, order.ID)
			require.NoError(t, err)
			require.Equal(t, status, fresh.Status)
			require.Equal(t, "preserved", fresh.ProviderSnapshot["concurrent_note"])
			require.Equal(t, "preserved", gatewayFiatSnapshot(fresh)["concurrent_nested"])
			require.Empty(t, fresh.PayURL)
			require.Empty(t, fresh.QrCode)
		})
	}
}

func TestGatewayFiatRSACallbackRejectsChangedEvidence(t *testing.T) {
	var quote provider.GatewayFiatOrder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewEncoder(w).Encode(quote))
	}))
	defer server.Close()
	client := newPaymentOrderLifecycleTestClient(t)
	svc, order, _, initial := gatewayFiatRSAFixture(t, client, server.URL)
	quote = initial
	quote.Status = "PAID"
	ctx := context.Background()
	_, err := client.ExecContext(ctx, "CREATE TABLE payment_callback_nonces(id INTEGER PRIMARY KEY, provider_instance_id TEXT NOT NULL,key_id TEXT NOT NULL,nonce TEXT NOT NULL,expires_at DATETIME NOT NULL,UNIQUE(provider_instance_id,key_id,nonce))")
	require.NoError(t, err)
	for i, field := range []string{"created_at", "expires_at", "merchant", "amount", "digest", "channel", "gateway_id"} {
		t.Run(field, func(t *testing.T) {
			changed := quote
			switch field {
			case "created_at":
				v, _ := time.Parse(time.RFC3339, changed.CreatedAt)
				changed.CreatedAt = v.Add(time.Second).Format(time.RFC3339)
			case "expires_at":
				v, _ := time.Parse(time.RFC3339, changed.ExpiresAt)
				changed.ExpiresAt = v.Add(-time.Second).Format(time.RFC3339)
			case "merchant":
				changed.MerchantID = "other"
			case "amount":
				changed.AmountFen++
			case "digest":
				changed.RequestDigest = strings.Repeat("f", 64)
			case "channel":
				changed.Channel = "zhifufm"
			case "gateway_id":
				changed.GatewayOrderID += "x"
			}
			raw, err := json.Marshal(provider.GatewayFiatEvent{EventID: "event-mismatch", Order: changed})
			require.NoError(t, err)
			headers := map[string]string{"x-merchant-id": "subapi", "x-key-id": "primary", "x-timestamp": strconv.FormatInt(time.Now().Unix(), 10),
				"x-nonce": "rsa_mismatch_nonce_" + strconv.Itoa(i), "request-path": provider.GatewayFiatWebhookPath}
			headers["x-signature"] = provider.BepusdtSignature(strings.Repeat("b", 32), "subapi", "primary", http.MethodPost,
				provider.GatewayFiatWebhookPath, headers["x-timestamp"], headers["x-nonce"], raw)
			_, err = svc.HandleGatewayFiatEvent(ctx, string(raw), headers)
			require.Error(t, err)
			fresh, err := client.PaymentOrder.Get(ctx, order.ID)
			require.NoError(t, err)
			require.Equal(t, OrderStatusPending, fresh.Status)
			require.Nil(t, fresh.PaidAt)
			require.Empty(t, fresh.PaymentTradeNo)
			require.Nil(t, gatewayFiatSnapshot(fresh)["resolved_order"])
		})
	}
}
