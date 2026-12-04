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

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGatewayFiatCallbackCreditsOnlyMatchingPaidOrder(t *testing.T) {
	for _, name := range []string{"legacy", "loucer", "rsa", "loucer-rsa"} {
		t.Run(name, func(t *testing.T) {
			platform, rsa := strings.Contains(name, "loucer"), strings.Contains(name, "rsa")
			instanceKey, method := payment.ProviderGatewayFiat, "jianpay"
			if platform {
				instanceKey, method = payment.ProviderLoucer, "alipay"
			}
			if rsa {
				method = "alipay"
			}
			ctx := context.Background()
			orderID := "fiat-" + uuid.NewString()
			expiry := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
			created := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
			create := provider.GatewayFiatCreateRequest{OutTradeNo: orderID, AmountFen: 1234, Method: method, ExpiresAt: expiry.Format(time.RFC3339)}
			if platform {
				create.ReturnURL = "https://subapi.example/payment/result?resume_token=fixture"
			}
			quote := provider.GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: orderID,
				GatewayOrderID: "gateway-1", RequestDigest: provider.GatewayFiatRequestDigest("subapi", create),
				Channel: "jianpay", Method: method, AmountFen: 1234, Status: "WAITING", ProviderOrderID: "platform-1",
				PayURL: "https://pay.example/checkout", CreatedAt: created.Format(time.RFC3339), ExpiresAt: create.ExpiresAt}
			if rsa {
				quote.Channel = "zhifufm_rsa"
				quote.ExpiresAt = created.Add(15 * time.Minute).Format(time.RFC3339)
			}
			queries := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				queries++
				require.Equal(t, http.MethodGet, r.Method)
				require.Equal(t, "/api/v2/merchant/fiat/orders/"+orderID, r.URL.Path)
				_ = json.NewEncoder(w).Encode(quote)
			}))
			defer server.Close()
			client := newPaymentOrderLifecycleTestClient(t)
			_, err := client.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS payment_callback_nonces(id INTEGER PRIMARY KEY, provider_instance_id TEXT NOT NULL,key_id TEXT NOT NULL,nonce TEXT NOT NULL,expires_at DATETIME NOT NULL,UNIQUE(provider_instance_id,key_id,nonce))")
			require.NoError(t, err)
			cfg := map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32),
				"callbackSecret": strings.Repeat("b", 32), "channelMethod": method}
			rawConfig, _ := json.Marshal(cfg)
			inst, err := client.PaymentProviderInstance.Create().SetProviderKey(instanceKey).SetName("gateway fiat").SetConfig(string(rawConfig)).SetEnabled(true).SetSupportedTypes(payment.TypeAlipay).Save(ctx)
			require.NoError(t, err)
			user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("u").SetPasswordHash("h").Save(ctx)
			require.NoError(t, err)
			order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
				SetAmount(12.34).SetPayAmount(12.34).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo(orderID).
				SetPaymentType(payment.TypeAlipay).SetProviderKey(payment.ProviderGatewayFiat).SetProviderInstanceID(strconv.FormatInt(inst.ID, 10)).
				SetPaymentTradeNo("gateway-1").SetStatus(OrderStatusPending).SetExpiresAt(expiry).SetClientIP("127.0.0.1").SetSrcHost("example.com").
				SetProviderSnapshot(map[string]any{"platform_provider_key": func() string {
					if platform {
						return payment.ProviderLoucer
					}
					return ""
				}(), "provider_key": payment.ProviderGatewayFiat, "merchant_id": "subapi", "currency": "CNY", "payment_method": method}).Save(ctx)
			require.NoError(t, err)
			if platform || rsa {
				original := order.ProviderSnapshot
				original[payment.ProviderGatewayFiat] = map[string]any{"create_request": create, "request_digest": provider.GatewayFiatRequestDigest("subapi", create)}
				order, err = client.PaymentOrder.UpdateOneID(order.ID).SetProviderSnapshot(original).Save(ctx)
				require.NoError(t, err)
			}
			if rsa {
				order, err = client.PaymentOrder.UpdateOneID(order.ID).SetPaymentTradeNo("").Save(ctx)
				require.NoError(t, err)
			}
			if platform {
				_, err = client.PaymentProviderInstance.UpdateOneID(inst.ID).SetSupportedTypes("").SetEnabled(false).Save(ctx)
				require.NoError(t, err)
			}
			userRepo := &mockUserRepo{getByIDUser: &User{ID: user.ID, Email: user.Email, Username: user.Username}}
			userRepo.updateBalanceFn = func(_ context.Context, _ int64, value float64) error {
				userRepo.getByIDUser.Balance += value
				return nil
			}
			redeemRepo := &paymentOrderLifecycleRedeemRepo{codesByCode: map[string]*RedeemCode{order.RechargeCode: {ID: 1, Code: order.RechargeCode, Type: RedeemTypeBalance, Value: 12.34, Status: StatusUnused}}}
			svc := &PaymentService{entClient: client, configService: NewPaymentConfigService(client, &paymentFulfillmentSettingRepoStub{}, nil),
				loadBalancer: payment.NewDefaultLoadBalancer(client, nil), registry: payment.NewRegistry(),
				redeemService: NewRedeemService(redeemRepo, userRepo, nil, nil, nil, client, nil, nil), userRepo: userRepo}
			event := provider.GatewayFiatEvent{EventID: "event-1", Order: quote}
			event.Order.Status = "PAID"
			raw, _ := json.Marshal(event)
			headers := map[string]string{"x-merchant-id": "subapi", "x-key-id": "primary", "x-timestamp": strconv.FormatInt(time.Now().Unix(), 10),
				"x-nonce": "gateway_fiat_nonce_001", "request-path": provider.GatewayFiatWebhookPath}
			sign := func() {
				headers["x-signature"] = provider.BepusdtSignature(strings.Repeat("b", 32), "subapi", "primary", http.MethodPost,
					provider.GatewayFiatWebhookPath, headers["x-timestamp"], headers["x-nonce"], raw)
			}
			if _, err := svc.HandleGatewayFiatEvent(ctx, string(raw), headers); err == nil {
				t.Fatal("unsigned upstream payment was credited")
			}
			quote.Status = "PAID"
			quote.AmountFen++
			headers["x-nonce"] = "gateway_fiat_nonce_002"
			sign()
			if _, err := svc.HandleGatewayFiatEvent(ctx, string(raw), headers); err == nil {
				t.Fatal("mismatched upstream amount was credited")
			}
			require.Zero(t, userRepo.getByIDUser.Balance)
			quote.AmountFen = 1234
			headers["x-nonce"] = "gateway_fiat_nonce_003"
			sign()
			ack, err := svc.HandleGatewayFiatEvent(ctx, string(raw), headers)
			require.NoError(t, err)
			require.Equal(t, "event-1", ack)
			require.Equal(t, 12.34, userRepo.getByIDUser.Balance)
			require.Equal(t, 2, queries)
			headers["x-nonce"] = "gateway_fiat_nonce_004"
			sign()
			_, err = svc.HandleGatewayFiatEvent(ctx, string(raw), headers)
			require.NoError(t, err)
			require.Equal(t, 12.34, userRepo.getByIDUser.Balance)
			fresh, err := client.PaymentOrder.Get(ctx, order.ID)
			require.NoError(t, err)
			require.Equal(t, quote.ExpiresAt, fresh.ExpiresAt.UTC().Format(time.RFC3339))
			require.Equal(t, quote.GatewayOrderID, fresh.PaymentTradeNo)
		})
	}
}
