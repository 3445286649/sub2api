//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestLegacyGatewayReturnIsOwnerScopedAndNotPublic(t *testing.T) {
	ctx := context.Background()
	client := newPaymentOrderLifecycleTestClient(t)
	user, err := client.User.Create().SetEmail("return@example.com").SetUsername("return").SetPasswordHash("hash").Save(ctx)
	require.NoError(t, err)
	order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
		SetAmount(105).SetPayAmount(100).SetRechargeCode("PAY-return").SetOutTradeNo("sub2_return_fixture").
		SetPaymentType(payment.TypeAlipay).SetProviderKey(payment.ProviderGatewayFiat).SetPaymentTradeNo("gateway-return-fixture").
		SetStatus(OrderStatusCompleted).SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("subapi.example").Save(ctx)
	require.NoError(t, err)
	svc := &PaymentService{entClient: client}
	got, err := svc.VerifyOrderByOutTradeNo(ctx, order.PaymentTradeNo, user.ID)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
	require.Equal(t, OrderStatusCompleted, got.Status)
	for _, other := range []int64{0, user.ID + 1} {
		_, err = svc.VerifyOrderByOutTradeNo(ctx, order.PaymentTradeNo, other)
		require.Error(t, err)
	}
	_, err = svc.VerifyOrderPublic(ctx, order.PaymentTradeNo)
	require.Error(t, err)
	// Other provider trade numbers must not enter this compatibility path.
	_, err = client.PaymentOrder.UpdateOneID(order.ID).SetProviderKey(payment.TypeEasyPay).Save(ctx)
	require.NoError(t, err)
	_, err = svc.VerifyOrderByOutTradeNo(ctx, order.PaymentTradeNo, user.ID)
	require.Error(t, err)
}
