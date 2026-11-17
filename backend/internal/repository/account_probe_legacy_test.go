//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountProbeLegacyLeaseBlocksManualAndAutomatic(t *testing.T) {
	for _, manual := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		repo := &accountRepository{client: client, sql: db}
		now := time.Now()
		mock.ExpectBegin()
		mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
		expectProbeAccount(mock, true)
		mock.ExpectExec("INSERT INTO account_health_states").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT status,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"status", "probe_config_hash", "probe_lease_until", "next_probe_at", "probe_legacy_lease_until"}).AddRow("healthy", "", nil, nil, now.Add(time.Minute)))
		mock.ExpectRollback()
		_, err = repo.BeginHealthProbe(context.Background(), 7, manual, now)
		require.ErrorIs(t, err, service.ErrAccountProbeBusy)
		require.NoError(t, mock.ExpectationsWereMet())
		db.Close()
	}
}

func TestAccountProbeExpiredResultCannotMutateAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &accountRepository{client: client, sql: db}
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
	expectProbeAccount(mock, true)
	mock.ExpectQuery("SELECT probe_token,probe_config_hash").WillReturnRows(sqlmock.NewRows([]string{"probe_token", "probe_config_hash", "consecutive_failures", "status", "probe_lease_until"}).AddRow("expired", "", 1, "suspect", now.Add(-time.Second)))
	mock.ExpectRollback()
	err = repo.FinishHealthProbe(context.Background(), &service.AccountProbeLease{Token: "expired", Account: &service.Account{ID: 7}}, service.AccountProbeOutcome{Hard: true}, "background_probe", nil, now)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
