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

func TestGatewayFiatRetryReusesLocalOrderAndOriginalIntent(t *testing.T) {
	ctx := context.Background()
	expiry := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
	created := time.Now().UTC().Truncate(time.Second)
	localOrderNo := "sub2_20261108Retry1"
	request := CreateOrderRequest{UserID: 1, Amount: 12.34, PaymentType: payment.TypeAlipay, OrderType: payment.OrderTypeBalance,
		ClientRequestID: uuid.NewString()}
	create := provider.GatewayFiatCreateRequest{OutTradeNo: localOrderNo, AmountFen: 1234, Method: "jianpay", ExpiresAt: expiry.Format(time.RFC3339)}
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
			Channel: "jianpay", Method: "jianpay", AmountFen: 1234, Status: "WAITING", ProviderOrderID: "platform-1",
			PayURL: "https://pay.example/checkout", CreatedAt: created.Format(time.RFC3339), ExpiresAt: create.ExpiresAt})
	}))
	defer server.Close()
	client := newPaymentOrderLifecycleTestClient(t)
	cfg := map[string]string{"apiUrl": server.URL, "merchantId": "subapi", "keyId": "primary", "apiSecret": strings.Repeat("a", 32),
		"callbackSecret": strings.Repeat("b", 32), "channelMethod": "jianpay"}
	rawConfig, _ := json.Marshal(cfg)
	inst, err := client.PaymentProviderInstance.Create().SetProviderKey(payment.ProviderGatewayFiat).SetName("gateway fiat").
		SetConfig(string(rawConfig)).SetEnabled(true).SetSupportedTypes(payment.TypeAlipay).Save(ctx)
	require.NoError(t, err)
	user, err := client.User.Create().SetEmail(uuid.NewString() + "@example.com").SetUsername("u").SetPasswordHash("h").Save(ctx)
	require.NoError(t, err)
	request.UserID = user.ID
	selection := &payment.InstanceSelection{InstanceID: strconv.FormatInt(inst.ID, 10), ProviderKey: payment.ProviderGatewayFiat,
		Config: cfg, SupportedTypes: payment.TypeAlipay}
	snapshot := buildGatewayFiatInitialSnapshot(selection, request, localOrderNo, 12.34, expiry)
	order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
		SetAmount(12.34).SetPayAmount(12.34).SetRechargeCode("PAY-" + uuid.NewString()).SetOutTradeNo(localOrderNo).
		SetPaymentType(payment.TypeAlipay).SetProviderKey(payment.ProviderGatewayFiat).SetProviderInstanceID(selection.InstanceID).
		SetClientRequestID(request.ClientRequestID).SetPaymentTradeNo("").SetStatus(OrderStatusPending).SetExpiresAt(expiry).
		SetClientIP("127.0.0.1").SetSrcHost("example.com").SetProviderSnapshot(snapshot).Save(ctx)
	require.NoError(t, err)
	svc := &PaymentService{entClient: client, configService: NewPaymentConfigService(client, &paymentFulfillmentSettingRepoStub{}, nil),
		loadBalancer: payment.NewDefaultLoadBalancer(client, nil), registry: payment.NewRegistry()}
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
	request.Amount = 12.35
	_, err = svc.findGatewayFiatRequest(ctx, request)
	require.Error(t, err)
}
