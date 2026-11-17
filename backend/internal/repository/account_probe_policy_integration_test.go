//go:build integration

package repository

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
	dbmigrations "github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestAccountProbeSaveThenManualAndRepeatedFailuresIntegration(t *testing.T) {
	ctx := context.Background()
	a := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "probe-compat", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey})
	cleanupSchedulingHoldAccounts(t, a.ID)
	r := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
	health := NewAccountHealthRepository(integrationDB)
	now := time.Now().UTC()
	next := now.Add(time.Hour)
	_, err := integrationEntClient.Account.UpdateOneID(a.ID).SetHealthProbeEnabled(true).SetHealthProbeIntervalMinutes(60).Save(ctx)
	require.NoError(t, err)
	require.NoError(t, health.ScheduleNextProbe(ctx, a.ID, &next, now))
	_, err = r.BeginHealthProbe(ctx, a.ID, false, now)
	require.ErrorIs(t, err, service.ErrAccountProbeNotDue)
	for i := range 3 {
		at := now.Add(time.Duration(i*5+1) * time.Second)
		lease, err := r.BeginHealthProbe(ctx, a.ID, true, at)
		require.NoError(t, err, "a future schedule must not create a fake occupancy lease")
		_, err = r.BeginHealthProbe(ctx, a.ID, true, at)
		require.ErrorIs(t, err, service.ErrAccountProbeBusy)
		require.NoError(t, r.FinishHealthProbe(ctx, lease, service.AccountProbeOutcome{Category: "upstream_5xx", Message: "fixture 503"}, "manual_probe", nil, at.Add(time.Second)))
		current, err := r.GetByID(ctx, a.ID)
		require.NoError(t, err)
		require.True(t, current.Schedulable)
		require.Equal(t, service.StatusActive, current.Status)
	}
	policy, err := r.GetHealthProbePolicy(ctx, []int64{a.ID})
	require.NoError(t, err)
	require.Equal(t, 3, policy[a.ID].Failures)
	require.Equal(t, "suspect", policy[a.ID].Status)
	require.NoError(t, r.SetSchedulable(ctx, a.ID, false))
	lease, err := r.BeginHealthProbe(ctx, a.ID, true, now.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, r.FinishHealthProbe(ctx, lease, service.AccountProbeOutcome{Success: true}, "manual_probe", nil, now.Add(time.Minute+time.Second)))
	current, err := r.GetByID(ctx, a.ID)
	require.NoError(t, err)
	require.False(t, current.Schedulable, "successful probe cannot undo a manual pause")
}

func TestAccountProbeOwnedPauseMigrationIntegration(t *testing.T) {
	ctx := context.Background()
	a := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "probe-owned-pause"})
	b := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "probe-manual-pause"})
	cleanupSchedulingHoldAccounts(t, a.ID, b.ID)
	tx := testTx(t)
	for _, id := range []int64{a.ID, b.ID} {
		_, err := tx.ExecContext(ctx, "UPDATE accounts SET schedulable=false WHERE id=$1", id)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, "INSERT INTO account_health_states(account_id,status,consecutive_failures) VALUES($1,'probe_paused',2)", id)
		require.NoError(t, err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE accounts SET schedulable=false WHERE id=$1", b.ID)
	require.NoError(t, err, "manual write revokes probe ownership")
	script, err := dbmigrations.FS.ReadFile("265_account_probe_observation_only.sql")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, string(script))
	require.NoError(t, err)
	for _, tc := range []struct {
		id   int64
		want bool
	}{{a.ID, true}, {b.ID, false}} {
		var schedulable bool
		require.NoError(t, tx.QueryRowContext(ctx, "SELECT schedulable FROM accounts WHERE id=$1", tc.id).Scan(&schedulable))
		require.Equal(t, tc.want, schedulable)
	}
	_, err = tx.ExecContext(ctx, string(script))
	require.NoError(t, err)
	var notifications int
	require.NoError(t, tx.QueryRowContext(ctx, "SELECT count(*) FROM scheduler_outbox WHERE account_id=$1", a.ID).Scan(&notifications))
	require.Equal(t, 1, notifications, "replay must not restore or notify twice")
}
