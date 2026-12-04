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

	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestGatewayFiatPostgresConcurrentBinding(t *testing.T) {
	client := bepusdtPostgresClient(t)
	svc, order, _, quote := gatewayFiatRSAFixture(t, client, "https://gateway.example")
	ctx := context.Background()
	tx, err := client.Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	require.NoError(t, lockCryptoPaymentOrder(ctx, tx.Client(), order.ID))
	latest := cloneProviderSnapshot(order.ProviderSnapshot)
	latest["concurrent_note"] = "preserved"
	_, err = tx.PaymentOrder.UpdateOneID(order.ID).SetProviderSnapshot(latest).Save(ctx)
	require.NoError(t, err)
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		q := quote
		if i%2 == 1 {
			expiry, _ := time.Parse(time.RFC3339, q.ExpiresAt)
			q.ExpiresAt = expiry.Add(-time.Second).Format(time.RFC3339)
		}
		go func() { _, err := svc.persistGatewayFiatOrder(ctx, order.ID, &q, nil); results <- err }()
	}
	select {
	case err := <-results:
		t.Fatalf("binding bypassed row lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, tx.Commit())
	successes := 0
	for i := 0; i < 8; i++ {
		select {
		case err := <-results:
			if err == nil {
				successes++
			}
		case <-time.After(10 * time.Second):
			t.Fatal("binding did not finish")
		}
	}
	require.Equal(t, 4, successes, "only the winning immutable resolution and its exact retries may commit")
	fresh, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, "preserved", fresh.ProviderSnapshot["concurrent_note"])
	require.NotNil(t, gatewayFiatSnapshot(fresh)["resolved_order"])
	input, err := gatewayFiatStoredRequest(fresh)
	require.NoError(t, err)
	require.Equal(t, order.ExpiresAt.Format(time.RFC3339), input.ExpiresAt)
}

func TestGatewayFiatPostgresConcurrentCallbacksBeforeCreate(t *testing.T) {
	client := bepusdtPostgresClient(t)
	var quote provider.GatewayFiatOrder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.NoError(t, json.NewEncoder(w).Encode(quote))
	}))
	defer server.Close()
	svc, order, _, initial := gatewayFiatRSAFixture(t, client, server.URL)
	quote = initial
	quote.Status = "PAID"
	userRepo := &mockUserRepo{getByIDUser: &User{ID: order.UserID, Email: order.UserEmail, Username: order.UserName}}
	userRepo.updateBalanceFn = func(_ context.Context, _ int64, value float64) error {
		userRepo.getByIDUser.Balance += value
		return nil
	}
	redeemRepo := &paymentOrderLifecycleRedeemRepo{codesByCode: map[string]*RedeemCode{order.RechargeCode: {ID: 1, Code: order.RechargeCode, Type: RedeemTypeBalance, Value: 1, Status: StatusUnused}}}
	svc.userRepo = userRepo
	svc.redeemService = NewRedeemService(redeemRepo, userRepo, nil, nil, nil, client, nil, nil)
	raw, err := json.Marshal(provider.GatewayFiatEvent{EventID: "rsa-paid", Order: quote})
	require.NoError(t, err)
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		headers := map[string]string{"x-merchant-id": "subapi", "x-key-id": "primary", "x-timestamp": strconv.FormatInt(time.Now().Unix(), 10),
			"x-nonce": "rsa_concurrent_nonce_" + strconv.Itoa(i), "request-path": provider.GatewayFiatWebhookPath}
		headers["x-signature"] = provider.BepusdtSignature(strings.Repeat("b", 32), "subapi", "primary", http.MethodPost,
			provider.GatewayFiatWebhookPath, headers["x-timestamp"], headers["x-nonce"], raw)
		go func() {
			_, err := svc.HandleGatewayFiatEvent(context.Background(), string(raw), headers)
			results <- err
		}()
	}
	var callbackErrors []error
	for i := 0; i < 8; i++ {
		select {
		case err := <-results:
			callbackErrors = append(callbackErrors, err)
		case <-time.After(10 * time.Second):
			t.Fatal("callback did not finish")
		}
	}
	for _, err := range callbackErrors {
		if err != nil {
			require.Equal(t, http.StatusConflict, infraerrors.Code(err), "only the existing fulfillment lease may defer a concurrent callback: %v", err)
		}
	}
	// A busy fulfillment lease deliberately asks the gateway to retry. Once the
	// winning callback finishes, every redelivery must acknowledge the same event.
	for i := 0; i < 8; i++ {
		headers := map[string]string{"x-merchant-id": "subapi", "x-key-id": "primary", "x-timestamp": strconv.FormatInt(time.Now().Unix(), 10),
			"x-nonce": "rsa_redelivery_nonce_" + strconv.Itoa(i), "request-path": provider.GatewayFiatWebhookPath}
		headers["x-signature"] = provider.BepusdtSignature(strings.Repeat("b", 32), "subapi", "primary", http.MethodPost,
			provider.GatewayFiatWebhookPath, headers["x-timestamp"], headers["x-nonce"], raw)
		ack, err := svc.HandleGatewayFiatEvent(context.Background(), string(raw), headers)
		require.NoError(t, err)
		require.Equal(t, "rsa-paid", ack)
	}
	require.Equal(t, float64(1), userRepo.getByIDUser.Balance)
	require.Len(t, redeemRepo.useCalls, 1)
	fresh, err := client.PaymentOrder.Get(context.Background(), order.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusCompleted, fresh.Status)
	require.Equal(t, quote.GatewayOrderID, fresh.PaymentTradeNo)
	require.Equal(t, quote.ExpiresAt, fresh.ExpiresAt.UTC().Format(time.RFC3339))
	// The creation response can arrive after every callback has completed.
	quote.Status = "WAITING"
	fresh, err = svc.persistGatewayFiatOrder(context.Background(), order.ID, &quote, nil)
	require.NoError(t, err)
	require.Equal(t, OrderStatusCompleted, fresh.Status)
}
