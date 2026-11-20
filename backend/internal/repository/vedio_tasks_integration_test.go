//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestVedioConcurrentAdmissionOwnershipAndFencing(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "vedio-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 100})
	g := mustCreateGroup(t, client, &service.Group{Name: "vedio-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "vedio", Quota: 5, GroupID: &g.ID})
	a := mustCreateAccount(t, client, &service.Account{Name: "vedio-" + uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformVedio})
	s := NewVedioTaskStore(integrationDB)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID) })
	var accepted atomic.Int32
	var wg sync.WaitGroup
	ids := make(chan string, 100)
	for n := 0; n < 100; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			task := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: fmt.Sprint(n), RequestHash: "request", State: "created", Model: "video-720p", Kind: "video", Quote: service.VedioQuote{Amount: 1}, Created: time.Now()}
			if _, err := s.Create(ctx, task, 20); err == nil {
				accepted.Add(1)
				ids <- task.ID
			}
		}(n)
	}
	wg.Wait()
	close(ids)
	require.EqualValues(t, 5, accepted.Load(), "outstanding jobs must count against key quota")
	var balance, frozen float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance,frozen_balance FROM users WHERE id=$1", u.ID).Scan(&balance, &frozen))
	require.Equal(t, 95.0, balance)
	require.Equal(t, 5.0, frozen)
	var first string
	for id := range ids {
		first = id
		break
	}
	original, err := s.Get(ctx, first, u.ID, k.ID)
	require.NoError(t, err)
	_, err = s.Get(ctx, first, u.ID, k.ID+1)
	require.ErrorIs(t, err, service.ErrVedioNotFound)
	_, err = s.Get(ctx, first, u.ID+1, k.ID)
	require.ErrorIs(t, err, service.ErrVedioNotFound)
	replay, err := s.Create(ctx, original, 20)
	require.NoError(t, err)
	require.Equal(t, first, replay.ID)
	changed := *original
	changed.RequestHash = "different"
	_, err = s.Create(ctx, &changed, 20)
	require.ErrorIs(t, err, service.ErrVedioConflict)
	claimed, err := s.Claim(ctx)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	stale := *claimed
	_, err = integrationDB.ExecContext(ctx, "UPDATE vedio_tasks SET lease_until=NOW()-INTERVAL '1 day' WHERE id=$1", claimed.ID)
	require.NoError(t, err)
	fresh, err := s.Claim(ctx)
	require.NoError(t, err)
	require.NotNil(t, fresh)
	require.Equal(t, claimed.ID, fresh.ID)
	require.Error(t, s.Save(ctx, &stale, 0), "a stale worker cannot overwrite a new lease")
}

func TestVedioChannelPriceRoundTrip(t *testing.T) {
	ctx := context.Background()
	repo := &channelRepository{db: integrationDB}
	ch := &service.Channel{Name: "vedio-" + uuid.NewString(), Status: service.StatusActive}
	require.NoError(t, repo.Create(ctx, ch))
	t.Cleanup(func() { require.NoError(t, repo.Delete(ctx, ch.ID)) })
	p := service.ChannelModelPricing{ChannelID: ch.ID, Platform: service.PlatformVedio, Models: []string{"video-720p"}, BillingMode: service.BillingModePerRequest, MediaPrices: []service.VedioPrice{{Resolution: "720p", Unit: "second", Price: .25}}}
	require.NoError(t, repo.CreateModelPricing(ctx, &p))
	list, err := repo.ListModelPricing(ctx, ch.ID)
	require.NoError(t, err)
	require.Equal(t, p.MediaPrices, list[0].MediaPrices)
	p.MediaPrices[0].Price = .35
	require.NoError(t, repo.UpdateModelPricing(ctx, &p))
	list, err = repo.ListModelPricing(ctx, ch.ID)
	require.NoError(t, err)
	require.Equal(t, .35, list[0].MediaPrices[0].Price)
	require.NoError(t, repo.ReplaceModelPricing(ctx, ch.ID, []service.ChannelModelPricing{p}))
	batch, err := repo.batchLoadModelPricing(ctx, []int64{ch.ID})
	require.NoError(t, err)
	require.Equal(t, p.MediaPrices, batch[ch.ID][0].MediaPrices)
}

func TestVedioConcurrentIdempotencyAndSettlementReplay(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "vedio-replay-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 10})
	g := mustCreateGroup(t, client, &service.Group{Name: "vedio-replay-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, GroupID: &g.ID, Key: "sk-" + uuid.NewString(), Name: "vedio-replay", RateLimit1d: 2})
	a := mustCreateAccount(t, client, &service.Account{Name: "vedio-replay-" + uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformVedio})
	s := NewVedioTaskStore(integrationDB)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID) })
	var wg sync.WaitGroup
	ids := make(chan string, 100)
	errs := make(chan error, 100)
	for n := 0; n < 100; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: "one-music-request", RequestHash: "same-body", State: "created", Kind: "audio", Outputs: 2, Quote: service.VedioQuote{Amount: 2}, Created: time.Now()}
			got, err := s.Create(ctx, task, 100)
			if err != nil {
				errs <- err
			} else {
				ids <- got.ID
			}
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var id string
	for got := range ids {
		if id == "" {
			id = got
		}
		require.Equal(t, id, got)
	}
	require.NotEmpty(t, id)
	var balance, frozen float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance,frozen_balance FROM users WHERE id=$1", u.ID).Scan(&balance, &frozen))
	require.Equal(t, 8.0, balance)
	require.Equal(t, 2.0, frozen)
	other := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: "over-window", RequestHash: "other", State: "created", Quote: service.VedioQuote{Amount: 1}}
	_, err := s.Create(ctx, other, 100)
	require.Error(t, err, "pending tasks consume the spending window")
	billing := NewUsageBillingRepository(client, integrationDB)
	for repeat := 0; repeat < 3; repeat++ {
		_, err = billing.CaptureBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageCaptureRequestID(id), APIKeyID: k.ID, UserID: u.ID, BatchID: id, HoldAmount: 2, ActualAmount: 1, RequestPayloadHash: "same-body"})
		require.NoError(t, err)
		_, err = billing.Apply(ctx, &service.UsageBillingCommand{RequestID: "vedio-usage:" + id, APIKeyID: k.ID, UserID: u.ID, AccountID: a.ID, AccountType: a.Type, APIKeyQuotaCost: 1, APIKeyRateLimitCost: 1, AccountQuotaCost: 1, RequestPayloadHash: "same-body"})
		require.NoError(t, err)
	}
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance,frozen_balance FROM users WHERE id=$1", u.ID).Scan(&balance, &frozen))
	require.Equal(t, 9.0, balance)
	require.Zero(t, frozen)
	var quota float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT quota_used FROM api_keys WHERE id=$1", k.ID).Scan(&quota))
	require.Equal(t, 1.0, quota)
}

func TestVedioManualRecoveryDoesNotResubmitAndPreservesDelivery(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "vedio-recovery-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 10})
	g := mustCreateGroup(t, client, &service.Group{Name: "vedio-recovery-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, GroupID: &g.ID, Key: "sk-" + uuid.NewString(), Name: "vedio-recovery"})
	a := mustCreateAccount(t, client, &service.Account{Name: "vedio-recovery-" + uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformVedio})
	s := NewVedioTaskStore(integrationDB)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID) })
	originalCreated := time.Now().UTC().Truncate(time.Microsecond)
	task := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: "recover", RequestHash: "same", State: "manual_required", Outputs: 2, Items: []service.VedioItem{{State: "completed", UpstreamID: "one", URL: "https://our-cdn.example/one.mp3"}, {State: "processing", UpstreamID: "two"}}, Created: originalCreated}
	_, err := s.Create(ctx, task, 10)
	require.NoError(t, err)
	require.Error(t, s.ResolveReview(ctx, task.ID, "resume", []string{"replacement-a", "replacement-b"}), "delivered items cannot be replaced")
	require.NoError(t, s.ResolveReview(ctx, task.ID, "resume", nil))
	resumed, err := s.Get(ctx, task.ID, u.ID, k.ID)
	require.NoError(t, err)
	require.Equal(t, "processing", resumed.State)
	require.Equal(t, originalCreated, resumed.Created)
	require.False(t, resumed.ResumedAt.IsZero())
	require.Error(t, s.ResolveReview(ctx, task.ID, "settle", nil), "active task cannot be administratively settled")
	_, err = integrationDB.ExecContext(ctx, "UPDATE vedio_tasks SET state='manual_required' WHERE id=$1", task.ID)
	require.NoError(t, err)
	require.NoError(t, s.ResolveReview(ctx, task.ID, "settle", nil))
	settled, err := s.Get(ctx, task.ID, u.ID, k.ID)
	require.NoError(t, err)
	require.Equal(t, "settling", settled.State)
	require.Equal(t, "completed", settled.Items[0].State)
	require.Equal(t, "failed", settled.Items[1].State)
}

func TestVedioPlatformQuotaIncludesPendingAndCommitsUsageOnce(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "vedio-quota-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 10})
	g := mustCreateGroup(t, client, &service.Group{Name: "vedio-quota-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, GroupID: &g.ID, Key: "sk-" + uuid.NewString(), Name: "vedio-quota"})
	a := mustCreateAccount(t, client, &service.Account{Name: "vedio-quota-" + uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformVedio})
	s := NewVedioTaskStore(integrationDB)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID) })
	_, err := integrationDB.ExecContext(ctx, "INSERT INTO user_platform_quotas(user_id,platform,daily_limit_usd) VALUES($1,'vedio',1.5)", u.ID)
	require.NoError(t, err)
	makeTask := func() *service.VedioTask {
		return &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: uuid.NewString(), RequestHash: "same", State: "created", Quote: service.VedioQuote{Amount: 1}, Created: time.Now()}
	}
	first := makeTask()
	_, err = s.Create(ctx, first, 100)
	require.NoError(t, err)
	_, err = s.Create(ctx, makeTask(), 100)
	require.Error(t, err, "outstanding reservation must consume platform quota")
	claimed, err := s.Claim(ctx)
	require.NoError(t, err)
	require.Equal(t, first.ID, claimed.ID)
	billing := NewUsageBillingRepository(client, integrationDB)
	_, err = billing.CaptureBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageCaptureRequestID(first.ID), APIKeyID: k.ID, UserID: u.ID, BatchID: first.ID, HoldAmount: 1, ActualAmount: .25, RequestPayloadHash: "same"})
	require.NoError(t, err)
	claimed.State = "completed"
	claimed.ActualCost = .25
	require.NoError(t, s.Save(ctx, claimed, 0))
	require.NoError(t, s.Save(ctx, claimed, 0))
	var used float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT daily_usage_usd FROM user_platform_quotas WHERE user_id=$1 AND platform='vedio'", u.ID).Scan(&used))
	require.Equal(t, .25, used)
	_, err = s.Create(ctx, makeTask(), 100)
	require.NoError(t, err, "only actual cost remains after settlement")
	_, err = integrationDB.ExecContext(ctx, "UPDATE user_platform_quotas SET daily_limit_usd=0 WHERE user_id=$1 AND platform='vedio'", u.ID)
	require.NoError(t, err)
	_, err = s.Create(ctx, makeTask(), 100)
	require.Error(t, err, "zero platform limit explicitly disables generation")
}
