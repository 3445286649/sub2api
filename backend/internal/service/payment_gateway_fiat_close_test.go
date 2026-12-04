//go:build unit

package service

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

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGatewayFiatExpiryRequiresMatchingConfirmedClosure(t *testing.T) {
	for _, rsa := range []bool{false, true} {
		t.Run("rsa="+strconv.FormatBool(rsa), func(t *testing.T) {
			testGatewayFiatExpiryRequiresMatchingConfirmedClosure(t, rsa)
		})
	}
}

func testGatewayFiatExpiryRequiresMatchingConfirmedClosure(t *testing.T, rsa bool) {
	for _, tc := range []struct {
		name, before, after, mutate, wantStatus string
		wantClose, wantExpired                  int
		paid                                    bool
		active                                  bool
		poll                                    bool
	}{
		{name: "cashier cancellation sync", poll: true, before: "CANCELLED", wantStatus: OrderStatusCancelled},
		{name: "cashier sync wrong amount", poll: true, before: "CANCELLED", mutate: "before_amount", wantStatus: OrderStatusPending},
		{name: "cashier sync wrong digest", poll: true, before: "CANCELLED", mutate: "before_digest", wantStatus: OrderStatusPending},
		{name: "active official cancel", active: true, before: "WAITING", after: "CANCELLED", wantStatus: OrderStatusCancelled, wantClose: 1},
		{name: "active hosted abandon", active: true, before: "WAITING", after: "CANCELLED", mutate: "upstream_open", wantStatus: OrderStatusCancelled, wantClose: 1},
		{name: "active payment race", active: true, before: "WAITING", after: "PAID", wantStatus: OrderStatusCompleted, wantClose: 1, paid: true},
		{name: "active mismatched intent", active: true, before: "WAITING", after: "CANCELLED", mutate: "after_digest", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "active timeout", active: true, before: "WAITING", after: "timeout", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "official close", before: "WAITING", after: "EXPIRED", wantStatus: OrderStatusExpired, wantClose: 1, wantExpired: 1},
		{name: "close paid race", before: "WAITING", after: "PAID", wantStatus: OrderStatusCompleted, wantClose: 1, paid: true},
		{name: "already paid", before: "PAID", wantStatus: OrderStatusCompleted, paid: true},
		{name: "review before close", before: "REVIEW", wantStatus: OrderStatusPending},
		{name: "review after close", before: "WAITING", after: "REVIEW", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "pending after close", before: "WAITING", after: "WAITING", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "gateway timeout", before: "WAITING", after: "timeout", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "wrong amount before", before: "WAITING", after: "EXPIRED", mutate: "before_amount", wantStatus: OrderStatusPending},
		{name: "wrong digest before", before: "WAITING", after: "EXPIRED", mutate: "before_digest", wantStatus: OrderStatusPending},
		{name: "wrong expiry before", before: "WAITING", after: "EXPIRED", mutate: "before_expiry", wantStatus: OrderStatusPending},
		{name: "wrong gateway before", before: "WAITING", after: "EXPIRED", mutate: "before_id", wantStatus: OrderStatusPending},
		{name: "wrong amount after", before: "WAITING", after: "EXPIRED", mutate: "after_amount", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "wrong digest after", before: "WAITING", after: "EXPIRED", mutate: "after_digest", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "wrong expiry after", before: "WAITING", after: "EXPIRED", mutate: "after_expiry", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "wrong gateway after", before: "WAITING", after: "EXPIRED", mutate: "after_id", wantStatus: OrderStatusPending, wantClose: 1},
		{name: "paid missing proof", before: "WAITING", after: "PAID", mutate: "after_proof", wantStatus: OrderStatusPending, wantClose: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			client := newPaymentOrderLifecycleTestClient(t)
			expiry := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
			if tc.active {
				expiry = time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
			}
			orderNo := "fiat-close-" + uuid.NewString()
			input := provider.GatewayFiatCreateRequest{OutTradeNo: orderNo, AmountFen: 1234, Method: "alipay_qr", ExpiresAt: expiry.Format(time.RFC3339)}
			base := provider.GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: orderNo, GatewayOrderID: "gateway-close-1",
				RequestDigest: provider.GatewayFiatRequestDigest("subapi", input), Channel: "alipay", Method: input.Method,
				AmountFen: input.AmountFen, ProviderOrderID: "provider-payment-1", CreatedAt: expiry.Add(-time.Hour).Format(time.RFC3339), ExpiresAt: input.ExpiresAt}
			originalExpiry := expiry
			if rsa {
				originalExpiry = expiry.Add(15 * time.Minute)
				input.Method, input.ExpiresAt = "alipay", originalExpiry.Format(time.RFC3339)
				base.Method, base.Channel = input.Method, "zhifufm_rsa"
				base.CreatedAt = expiry.Add(-15 * time.Minute).Format(time.RFC3339)
				base.RequestDigest = provider.GatewayFiatRequestDigest("subapi", input)
			}
			var localOrder *dbent.PaymentOrder
			closeCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Empty(t, body)
				wantSignature := provider.BepusdtSignature(strings.Repeat("a", 32), "subapi", "primary", r.Method, r.URL.EscapedPath(), r.Header.Get("X-Timestamp"), r.Header.Get("X-Nonce"), body)
				require.Equal(t, wantSignature, r.Header.Get("X-Signature"))
				quote := base
				phase := "before"
				quote.Status = tc.before
				if tc.poll {
					quote.UserCancelled = true
				}
				if r.Method == http.MethodPost {
					closeCalls++
					suffix := "/close"
					if tc.active {
						suffix = "/cancel"
					}
					require.Equal(t, "/api/v2/merchant/fiat/orders/"+orderNo+suffix, r.URL.Path)
					fresh, err := client.PaymentOrder.Get(ctx, localOrder.ID)
					require.NoError(t, err)
					require.Equal(t, OrderStatusPending, fresh.Status, "local order changed before official close response")
					if tc.after == "timeout" {
						w.WriteHeader(http.StatusGatewayTimeout)
						return
					}
					phase, quote.Status = "after", tc.after
					quote.UserCancelled, quote.UpstreamClosed = tc.after == "CANCELLED", tc.mutate != "upstream_open"
				} else {
					require.Equal(t, http.MethodGet, r.Method)
					require.Equal(t, "/api/v2/merchant/fiat/orders/"+orderNo, r.URL.Path)
				}
				switch tc.mutate {
				case phase + "_amount":
					quote.AmountFen++
				case phase + "_digest":
					quote.RequestDigest = strings.Repeat("f", 64)
				case phase + "_expiry":
					quote.ExpiresAt = expiry.Add(time.Minute).Format(time.RFC3339)
				case phase + "_id":
					quote.GatewayOrderID = "other-gateway-id"
				case phase + "_proof":
					quote.ProviderOrderID = ""
				}
				require.NoError(t, json.NewEncoder(w).Encode(quote))
			}))
			defer server.Close()
			cfg := map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32), "callbackSecret": strings.Repeat("b", 32), "channelMethod": input.Method}
			raw, err := json.Marshal(cfg)
			require.NoError(t, err)
			inst, err := client.PaymentProviderInstance.Create().SetProviderKey(payment.ProviderGatewayFiat).SetName("fiat close").SetConfig(string(raw)).SetEnabled(true).SetSupportedTypes(payment.TypeAlipay).Save(ctx)
			require.NoError(t, err)
			user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("u").SetPasswordHash("h").Save(ctx)
			require.NoError(t, err)
			request := CreateOrderRequest{UserID: user.ID, Amount: 12.34, PaymentType: payment.TypeAlipay, OrderType: payment.OrderTypeBalance}
			selection := &payment.InstanceSelection{InstanceID: strconv.FormatInt(inst.ID, 10), ProviderKey: payment.ProviderGatewayFiat, Config: cfg, SupportedTypes: payment.TypeAlipay}
			localOrder, err = client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
				SetAmount(12.34).SetPayAmount(12.34).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo(orderNo).
				SetPaymentType(payment.TypeAlipay).SetOrderType(payment.OrderTypeBalance).SetProviderKey(payment.ProviderGatewayFiat).SetProviderInstanceID(selection.InstanceID).
				SetPaymentTradeNo(base.GatewayOrderID).SetStatus(OrderStatusPending).SetExpiresAt(originalExpiry).SetClientIP("127.0.0.1").SetSrcHost("example.com").
				SetProviderSnapshot(buildGatewayFiatInitialSnapshot(selection, request, orderNo, 12.34, originalExpiry)).Save(ctx)
			require.NoError(t, err)
			userRepo := &mockUserRepo{getByIDUser: &User{ID: user.ID, Email: user.Email, Username: user.Username}}
			userRepo.updateBalanceFn = func(_ context.Context, id int64, value float64) error {
				require.Equal(t, user.ID, id)
				userRepo.getByIDUser.Balance += value
				return nil
			}
			redeemRepo := &paymentOrderLifecycleRedeemRepo{codesByCode: map[string]*RedeemCode{localOrder.RechargeCode: {ID: 1, Code: localOrder.RechargeCode, Type: RedeemTypeBalance, Value: 12.34, Status: StatusUnused}}}
			svc := &PaymentService{entClient: client, configService: NewPaymentConfigService(client, &paymentFulfillmentSettingRepoStub{}, nil), loadBalancer: payment.NewDefaultLoadBalancer(client, nil), registry: payment.NewRegistry(), userRepo: userRepo,
				redeemService: NewRedeemService(redeemRepo, userRepo, nil, nil, nil, client, nil, nil)}
			if rsa {
				initial := base
				initial.Status = "WAITING"
				localOrder, err = svc.persistGatewayFiatOrder(ctx, localOrder.ID, &initial, nil)
				require.NoError(t, err)
			}
			if tc.poll {
				svc.reconcilePaid(ctx, localOrder)
			} else if tc.active {
				_, forbidden := svc.CancelOrder(ctx, localOrder.ID, user.ID+1)
				require.Error(t, forbidden)
				_, cancelErr := svc.CancelOrder(ctx, localOrder.ID, user.ID)
				if tc.wantStatus == OrderStatusPending {
					require.Error(t, cancelErr)
				} else {
					require.NoError(t, cancelErr)
				}
				if tc.wantStatus == OrderStatusCancelled {
					_, cancelErr = svc.CancelOrder(ctx, localOrder.ID, user.ID)
					require.NoError(t, cancelErr)
				}
			} else {
				n, err := svc.ExpireTimedOutOrders(ctx)
				require.NoError(t, err)
				require.Equal(t, tc.wantExpired, n)
			}
			require.Equal(t, tc.wantClose, closeCalls)
			fresh, err := client.PaymentOrder.Get(ctx, localOrder.ID)
			require.NoError(t, err)
			require.Equal(t, tc.wantStatus, fresh.Status)
			if tc.paid {
				require.Equal(t, 12.34, userRepo.getByIDUser.Balance)
			} else {
				require.Zero(t, userRepo.getByIDUser.Balance)
			}
		})
	}
}

func TestGatewayFiatCancellationRejectsMissingOriginalIntent(t *testing.T) {
	ctx := context.Background()
	client := newPaymentOrderLifecycleTestClient(t)
	user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("u").SetPasswordHash("h").Save(ctx)
	require.NoError(t, err)
	order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
		SetAmount(1).SetPayAmount(1).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo("fiat-active-" + uuid.NewString()).
		SetPaymentType(payment.TypeAlipay).SetProviderKey(payment.ProviderGatewayFiat).SetPaymentTradeNo("").SetStatus(OrderStatusPending).
		SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("example.com").Save(ctx)
	require.NoError(t, err)
	svc := &PaymentService{entClient: client}
	_, err = svc.CancelOrder(ctx, order.ID, user.ID)
	require.ErrorContains(t, err, "snapshot missing")
	_, err = svc.AdminCancelOrder(ctx, order.ID)
	require.ErrorContains(t, err, "snapshot missing")
	fresh, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusPending, fresh.Status)
}
