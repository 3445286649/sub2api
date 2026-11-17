//go:build unit

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func expectProbeAccount(mock sqlmock.Sqlmock, schedulable bool) {
	mock.ExpectQuery("SELECT id FROM accounts").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectQuery(`SELECT .* FROM "accounts"`).WillReturnRows(sqlmock.NewRows([]string{"id", "platform", "type", "status", "schedulable", "health_probe_enabled", "credentials", "extra"}).AddRow(7, "openai", "apikey", "active", schedulable, true, []byte(`{}`), []byte(`{}`)))
	mock.ExpectQuery(`SELECT .* FROM "account_groups"`).WillReturnRows(sqlmock.NewRows([]string{"id", "account_id", "group_id", "priority"}))
}

func TestAccountProbeResultOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, oldStatus, newStatus                string
		failures                                  int
		schedulable, success, hard, stale, ignore bool
		update                                    string
		category                                  string
	}{
		{name: "first failure keeps scheduling", oldStatus: "healthy", newStatus: "suspect", schedulable: true},
		{name: "second failure keeps scheduling", oldStatus: "suspect", newStatus: "suspect", failures: 1, schedulable: true},
		{name: "repeated failures keep scheduling", oldStatus: "suspect", newStatus: "suspect", failures: 9, schedulable: true},
		{name: "legacy owned pause recovers", oldStatus: "probe_paused", newStatus: "healthy", failures: 2, success: true, update: "UPDATE accounts SET schedulable=true"},
		{name: "manual pause stays disabled", oldStatus: "healthy", newStatus: "healthy", success: true},
		{name: "failure does not acquire manual pause", oldStatus: "suspect", newStatus: "suspect", failures: 1},
		{name: "hard error stops immediately", oldStatus: "healthy", newStatus: "probe_hard_error", schedulable: true, hard: true, update: "UPDATE accounts SET status='error'"},
		{name: "late duplicate ignored", oldStatus: "suspect", schedulable: true, stale: true},
		{name: "cancellation does not count", oldStatus: "suspect", newStatus: "suspect", failures: 1, schedulable: true, ignore: true},
		{name: "successful probe preserves upstream quota reset instead of normal probe interval", oldStatus: "healthy", newStatus: "healthy", schedulable: true, success: true, category: "rate_limited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			category := tc.category
			if category == "" {
				category = "probe_failed"
			}
			now := time.Now()
			resetAt := now.Add(time.Hour)
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			repo := &accountRepository{client: client, sql: db}
			account := &service.Account{ID: 7, Platform: "openai", Type: "apikey", Status: "active", Schedulable: tc.schedulable, HealthProbeEnabled: true, Credentials: map[string]any{}, Extra: map[string]any{}}
			hash := service.AccountProbeConfigHash(account)
			mock.ExpectBegin()
			mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
			expectProbeAccount(mock, tc.schedulable)
			token := "lease"
			if tc.stale {
				token = "newer-lease"
			}
			mock.ExpectQuery("SELECT probe_token,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"probe_token", "probe_config_hash", "consecutive_failures", "status", "probe_lease_until"}).AddRow(token, hash, tc.failures, tc.oldStatus, now.Add(time.Minute)))
			if tc.stale {
				mock.ExpectRollback()
			} else {
				if tc.update != "" {
					mock.ExpectExec(tc.update).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				count := tc.failures + 1
				if tc.success {
					count = 0
				}
				if tc.ignore {
					count = tc.failures
				}
				if category == "rate_limited" {
					mock.ExpectExec("UPDATE accounts SET rate_limited_at").WithArgs(int64(7), now, resetAt).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				mock.ExpectExec("UPDATE account_health_states SET consecutive_failures").WithArgs(int64(7), count, tc.newStatus, sqlmock.AnyArg(), sqlmock.AnyArg(), category, "", hash).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO account_health_events").WillReturnResult(sqlmock.NewResult(1, 1))
				if tc.update != "" || category == "rate_limited" {
					mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(1, 1))
				}
				mock.ExpectCommit()
			}
			outcome := service.AccountProbeOutcome{Success: tc.success, Hard: tc.hard, Ignore: tc.ignore, Category: category, RetryAt: &resetAt}
			if category == "rate_limited" {
				outcome.RateLimitUntil = &resetAt
			}
			err = repo.FinishHealthProbe(context.Background(), &service.AccountProbeLease{Token: "lease", Account: account}, outcome, "background_probe", nil, now)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAccountProbeManualIgnoresScheduledTime(t *testing.T) {
	for _, manual := range []bool{true, false} {
		t.Run(fmt.Sprintf("manual=%v", manual), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := &accountRepository{client: dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db))), sql: db}
			now := time.Now()
			mock.ExpectBegin()
			mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
			expectProbeAccount(mock, true)
			mock.ExpectExec("INSERT INTO account_health_states").WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectQuery("SELECT status,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"status", "probe_config_hash", "probe_lease_until", "next_probe_at", "probe_legacy_lease_until"}).AddRow("healthy", "", nil, now.Add(time.Hour), nil))
			if manual {
				mock.ExpectExec("UPDATE account_health_states SET consecutive_failures").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("UPDATE account_health_states SET probe_token").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			lease, err := repo.BeginHealthProbe(context.Background(), 7, manual, now)
			if manual {
				require.NoError(t, err)
				require.NotEmpty(t, lease.Token)
			} else {
				require.ErrorIs(t, err, service.ErrAccountProbeNotDue)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAccountProbeClaimRejectsConcurrentExecution(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &accountRepository{client: client, sql: db}
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
	expectProbeAccount(mock, true)
	mock.ExpectExec("INSERT INTO account_health_states").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT status,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"status", "probe_config_hash", "probe_lease_until", "next_probe_at", "probe_legacy_lease_until"}).AddRow("healthy", "", now.Add(time.Minute), nil, nil))
	mock.ExpectRollback()
	_, err = repo.BeginHealthProbe(context.Background(), 7, true, now)
	require.ErrorIs(t, err, service.ErrAccountProbeBusy)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountProbePersistsScopedCooldowns(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &accountRepository{client: dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db))), sql: db}
	now := time.Now()
	until := now.Add(time.Hour)
	a := &service.Account{ID: 7, Platform: "openai", Type: "apikey", Status: "active", Schedulable: true, HealthProbeEnabled: true, Credentials: map[string]any{}, Extra: map[string]any{}}
	hash := service.AccountProbeConfigHash(a)
	mock.ExpectBegin()
	mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
	expectProbeAccount(mock, true)
	mock.ExpectQuery("SELECT probe_token,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"probe_token", "probe_config_hash", "consecutive_failures", "status", "probe_lease_until"}).AddRow("lease", hash, 0, "healthy", now.Add(time.Minute)))
	mock.ExpectExec("UPDATE accounts SET temp_unschedulable_until").WithArgs(int64(7), until, "grok payment required", now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE accounts SET overload_until").WithArgs(int64(7), until, now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE accounts SET\s+extra`).WithArgs("claude", sqlmock.AnyArg(), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE account_health_states SET consecutive_failures").WithArgs(int64(7), 0, "rate_limited", until, now, "rate_limited", "", hash).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO account_health_events").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	err = repo.FinishHealthProbe(context.Background(), &service.AccountProbeLease{Token: "lease", Account: a}, service.AccountProbeOutcome{
		Category: "rate_limited", RetryAt: &until, TempUntil: &until, TempReason: "grok payment required", OverloadUntil: &until,
		ModelRateLimits: map[string]service.AccountProbeModelRateLimit{"claude": {Until: until, Reason: "quota"}},
	}, "background_probe", nil, now)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet(), "model-only rate limits must not write an account-wide rate limit or disable the account")
}
