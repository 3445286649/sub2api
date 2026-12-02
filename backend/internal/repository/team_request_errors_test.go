package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestTeamBeginRequestRejections(t *testing.T) {
	outage := errors.New("database offline")
	for _, tc := range []struct {
		name               string
		balance            float64
		teamErr, memberErr error
		allowed            bool
		want               error
	}{
		{name: "disabled", teamErr: sql.ErrNoRows, want: service.ErrTeamDisabled},
		{name: "database", teamErr: outage, want: outage},
		{name: "wallet", balance: 0, want: service.ErrTeamInsufficientBalance},
		{name: "removed", balance: 10, memberErr: sql.ErrNoRows, want: service.ErrTeamNotMember},
		{name: "member database", balance: 10, memberErr: outage, want: outage},
		{name: "member quota", balance: 10, allowed: false, want: service.ErrTeamMemberQuotaExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			r := &teamRepository{db: db}
			mock.ExpectBegin()
			query := mock.ExpectQuery("SELECT balance FROM teams").WithArgs(int64(7))
			if tc.teamErr != nil {
				query.WillReturnError(tc.teamErr)
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(tc.balance))
			}
			if tc.teamErr == nil && tc.balance > 0 {
				query = mock.ExpectQuery(`SELECT \(quota_limit=0 OR quota_used<quota_limit\)`).WithArgs(int64(7), int64(42))
				if tc.memberErr != nil {
					query.WillReturnError(tc.memberErr)
				} else {
					query.WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(tc.allowed))
				}
			}
			mock.ExpectRollback()
			err := r.BeginTeamRequest(context.Background(), 7, 42, 9, "hold", "req", false)
			require.ErrorIs(t, err, tc.want)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestTeamReservationBudgetReasons(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		daily, monthly, member bool
		want                   error
	}{
		{"daily", false, true, true, service.ErrTeamDailyBudgetExceeded},
		{"monthly", true, false, true, service.ErrTeamMonthlyBudgetExceeded},
		{"member", true, true, false, service.ErrTeamMemberQuotaExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			r := &teamRepository{db: db}
			mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"enabled"}).AddRow(true))
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT team_id,user_id").WithArgs("hold").WillReturnRows(sqlmock.NewRows([]string{"team_id", "user_id"}).AddRow(7, 42))
			mock.ExpectQuery("SELECT balance FROM teams").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(10))
			mock.ExpectQuery("SELECT COALESCE").WithArgs(int64(7), "hold").WillReturnRows(sqlmock.NewRows([]string{"pending"}).AddRow(0))
			mock.ExpectQuery("SELECT.*daily_limit_usd").WithArgs(int64(7), float64(1), float64(0)).WillReturnRows(sqlmock.NewRows([]string{"daily", "monthly"}).AddRow(tc.daily, tc.monthly))
			if tc.daily && tc.monthly {
				mock.ExpectQuery("SELECT quota_limit=0").WithArgs(int64(7), int64(42), float64(1), "hold").WillReturnRows(sqlmock.NewRows([]string{"member"}).AddRow(tc.member))
			}
			mock.ExpectRollback()
			err := r.ReserveTeamRequest(context.Background(), "hold", 1)
			require.ErrorIs(t, err, tc.want)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestTeamKeyReservationReasons(t *testing.T) {
	for _, tc := range []struct {
		name, status                      string
		present, valid, quota, w5, w1, w7 bool
		want                              error
	}{
		{"disabled", "inactive", true, true, true, true, true, true, service.ErrTeamKeyDisabled},
		{"expired", "active", true, false, true, true, true, true, service.ErrAPIKeyExpired},
		{"quota", "active", true, true, false, true, true, true, service.ErrAPIKeyQuotaExhausted},
		{"quota status", "quota_exhausted", true, true, true, true, true, true, service.ErrAPIKeyQuotaExhausted},
		{"5h", "active", true, true, true, false, true, true, service.ErrAPIKeyRateLimit5hExceeded},
		{"1d", "active", true, true, true, true, false, true, service.ErrAPIKeyRateLimit1dExceeded},
		{"7d", "active", true, true, true, true, true, false, service.ErrAPIKeyRateLimit7dExceeded},
		{"allowed", "active", true, true, true, true, true, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			mock.ExpectBegin()
			tx, err := db.Begin()
			require.NoError(t, err)
			mock.ExpectQuery("WITH pending AS").WithArgs(int64(9), float64(1), "hold").WillReturnRows(sqlmock.NewRows([]string{"status", "present", "valid", "quota", "5h", "1d", "7d"}).AddRow(tc.status, tc.present, tc.valid, tc.quota, tc.w5, tc.w1, tc.w7))
			err = checkTeamKeyReservation(context.Background(), tx, 9, 1, "hold")
			if tc.want == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.want)
			}
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestTeamBatchReservationReasons(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		team, member, quota, daily, monthly bool
		want                                error
	}{
		{"team disabled", false, true, true, true, true, service.ErrTeamDisabled},
		{"member removed", true, false, true, true, true, service.ErrTeamNotMember},
		{"member quota", true, true, false, true, true, service.ErrTeamMemberQuotaExceeded},
		{"daily budget", true, true, true, false, true, service.ErrTeamDailyBudgetExceeded},
		{"monthly budget", true, true, true, true, false, service.ErrTeamMonthlyBudgetExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			mock.ExpectBegin()
			tx, err := db.Begin()
			require.NoError(t, err)
			mock.ExpectQuery("SELECT balance,frozen_balance FROM teams").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen"}).AddRow(10, 0))
			mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"enabled"}).AddRow(true))
			mock.ExpectQuery("SELECT t.status='active'").WithArgs(int64(7), int64(42), float64(1)).WillReturnRows(sqlmock.NewRows([]string{"team", "member", "quota", "daily", "monthly"}).AddRow(tc.team, tc.member, tc.quota, tc.daily, tc.monthly))
			teamID := int64(7)
			_, err = teamBatchBalance(context.Background(), tx, &service.BatchImageBalanceHoldCommand{TeamID: &teamID, UserID: 42, APIKeyID: 9, HoldAmount: 1}, "reserve")
			require.ErrorIs(t, err, tc.want)
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
