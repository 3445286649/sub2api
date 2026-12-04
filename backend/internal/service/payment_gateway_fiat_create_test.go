//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestGatewayFiatRetryReusesLocalOrderAndOriginalIntent(t *testing.T) {
	for _, origin := range []string{"", "https://codeplan.codes", "https://subapi.loucer.cn", "https://usapi.codeplan.codes"} {
		t.Run(origin, func(t *testing.T) { testGatewayFiatRetryReturn(t, origin, false) })
		t.Run(origin+"/rsa", func(t *testing.T) { testGatewayFiatRetryReturn(t, origin, true) })
	}
}
func testGatewayFiatRetryReturn(t *testing.T, origin string, rsa bool) {
	ctx := context.Background()
	expiry := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
	created := time.Now().UTC().Truncate(time.Second)
	localOrderNo := "sub2_20261108Retry1"
	request := CreateOrderRequest{UserID: 1, Amount: 12.34, PaymentType: payment.TypeAlipay, OrderType: payment.OrderTypeBalance,
		ClientRequestID: uuid.NewString()}
	create := provider.GatewayFiatCreateRequest{OutTradeNo: localOrderNo, AmountFen: 1234, Method: "jianpay", ExpiresAt: expiry.Format(time.RFC3339)}
	channel, actualExpiry := "jianpay", create.ExpiresAt
	if rsa {
		create.Method, channel = "alipay", "zhifufm_rsa"
		actualExpiry = created.Add(14*time.Minute + 57*time.Second).Format(time.RFC3339)
	}
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		var got provider.GatewayFiatCreateRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		require.Equal(t, create, got)
		if posts == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(provider.GatewayFiatOrder{ProtocolVersion: "2", MerchantID: "subapi", OutTradeNo: localOrderNo,
			GatewayOrderID: "gateway-retry-1", RequestDigest: provider.GatewayFiatRequestDigest("subapi", create),
			Channel: channel, Method: create.Method, AmountFen: 1234, Status: "WAITING", ProviderOrderID: "platform-1",
			PayURL: "https://pay.example/checkout", QRCode: "https://pay.example/qr", Presentation: "upstream",
			CreatedAt: created.Format(time.RFC3339), ExpiresAt: actualExpiry})
	}))
	defer server.Close()
	client := newPaymentOrderLifecycleTestClient(t)
	cfg := map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32),
		"callbackSecret": strings.Repeat("b", 32), "channelMethod": create.Method}
	rawConfig, _ := json.Marshal(cfg)
	inst, err := client.PaymentProviderInstance.Create().SetProviderKey(payment.ProviderGatewayFiat).SetName("gateway fiat").
		SetConfig(string(rawConfig)).SetEnabled(true).SetSupportedTypes(payment.TypeAlipay).Save(ctx)
	require.NoError(t, err)
	user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("u").SetPasswordHash("h").Save(ctx)
	require.NoError(t, err)
	request.UserID = user.ID
	selection := &payment.InstanceSelection{InstanceID: strconv.FormatInt(inst.ID, 10), ProviderKey: payment.ProviderGatewayFiat,
		Config: cfg, SupportedTypes: payment.TypeAlipay}
	svc := &PaymentService{entClient: client, configService: NewPaymentConfigService(client, &paymentFulfillmentSettingRepoStub{}, nil),
		loadBalancer: payment.NewDefaultLoadBalancer(client, nil), registry: payment.NewRegistry()}
	var order *dbent.PaymentOrder
	if origin == "" {
		snapshot := buildGatewayFiatInitialSnapshot(selection, request, localOrderNo, 12.34, expiry)
		order, err = client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
			SetAmount(12.34).SetPayAmount(12.34).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo(localOrderNo).
			SetPaymentType(payment.TypeAlipay).SetProviderKey(payment.ProviderGatewayFiat).SetProviderInstanceID(selection.InstanceID).
			SetClientRequestID(request.ClientRequestID).SetPaymentTradeNo("").SetStatus(OrderStatusPending).SetExpiresAt(expiry).
			SetClientIP("127.0.0.1").SetSrcHost("example.com").SetProviderSnapshot(snapshot).Save(ctx)
		require.NoError(t, err)
	} else {
		request.ReturnURL = origin + "/payment/result"
		request.SrcHost = strings.TrimPrefix(origin, "https://")
		request.ClientIP = "127.0.0.1"
		svc.resumeService = NewPaymentResumeService([]byte(strings.Repeat("r", 32)))
		order, err = svc.createOrderInTx(ctx, request, &User{ID: user.ID, Email: user.Email, Username: user.Username}, nil,
			&PaymentConfig{MaxPendingOrders: 3, OrderTimeoutMin: 30}, 12.34, 12.34, 0, 12.34, 0, selection)
		require.NoError(t, err)
		localOrderNo = order.OutTradeNo
		create, err = gatewayFiatStoredRequest(order)
		require.NoError(t, err)
		if !rsa {
			actualExpiry = create.ExpiresAt
		}
		target, err := url.Parse(create.ReturnURL)
		require.NoError(t, err)
		require.Equal(t, origin+"/payment/result", target.Scheme+"://"+target.Host+target.Path)
		require.Equal(t, order.OutTradeNo, target.Query().Get("out_trade_no"))
		claims, err := svc.resumeService.ParseToken(target.Query().Get("resume_token"))
		require.NoError(t, err)
		require.Equal(t, order.ID, claims.OrderID)
		require.Equal(t, user.ID, claims.UserID)
		require.Equal(t, selection.InstanceID, claims.ProviderInstanceID)
		require.Equal(t, request.ReturnURL, claims.CanonicalReturnURL)
		// A retried request must not redirect a persisted order to a new origin.
		request.ReturnURL = "https://other.example/payment/result"
	}
	found, err := svc.findGatewayFiatRequest(ctx, request)
	require.NoError(t, err)
	require.Equal(t, order.ID, found.ID)
	_, err = svc.resumeGatewayFiatCreation(ctx, found, request)
	require.Error(t, err)
	found, err = svc.findGatewayFiatRequest(ctx, request)
	require.NoError(t, err)
	result, err := svc.resumeGatewayFiatCreation(ctx, found, request)
	require.NoError(t, err)
	require.Equal(t, order.ID, result.OrderID)
	require.Equal(t, localOrderNo, result.OutTradeNo)
	require.Equal(t, "https://pay.example/checkout", result.PayURL)
	require.Equal(t, 2, posts)
	fresh, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, actualExpiry, fresh.ExpiresAt.UTC().Format(time.RFC3339))
	require.True(t, fresh.ExpiresAt.Equal(result.ExpiresAt))
	stored, err := gatewayFiatStoredRequest(fresh)
	require.NoError(t, err)
	require.Equal(t, create, stored)
	require.Equal(t, provider.GatewayFiatRequestDigest("subapi", create), gatewayFiatSnapshot(fresh)["request_digest"])
	_, err = svc.resumeGatewayFiatCreation(ctx, fresh, request)
	require.NoError(t, err, "retry must replay original expiry after actual expiry was bound")
	if origin != "" {
		target, _ := url.Parse(create.ReturnURL)
		require.Equal(t, target.Query().Get("resume_token"), result.ResumeToken)
	}
	request.Amount = 12.35
	_, err = svc.findGatewayFiatRequest(ctx, request)
	require.Error(t, err)
}
