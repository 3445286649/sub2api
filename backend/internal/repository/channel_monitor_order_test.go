//go:build unit

package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMonitorOrderTransaction(t *testing.T) {
	for _, scenario := range []string{"save", "stale", "missing", "duplicate", "rollback"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := &channelMonitorRepository{db: db}
			original := []service.ChannelMonitorOrderItem{{ID: 1, DisplayOrder: 0}, {ID: 2, DisplayOrder: 10}}
			version := service.MonitorOrderVersion(original)
			ids := []int64{2, 1}
			if scenario == "stale" {
				version = "stale"
			}
			if scenario == "missing" {
				ids = []int64{2, 3}
			}
			if scenario == "duplicate" {
				ids = []int64{2, 2}
			}
			mock.ExpectBegin()
			mock.ExpectExec("LOCK TABLE channel_monitors").WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectQuery("SELECT id,name,provider").WillReturnRows(sqlmock.NewRows([]string{"id", "name", "provider", "display_category", "display_order", "enabled"}).AddRow(1, "a", "openai", "", 0, true).AddRow(2, "b", "openai", "", 10, false))
			if scenario != "stale" {
				mock.ExpectExec("UPDATE channel_monitors").WithArgs(int64(2), 0).WillReturnResult(sqlmock.NewResult(0, 1))
				if scenario == "save" {
					mock.ExpectExec("UPDATE channel_monitors").WithArgs(int64(1), 10).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				if scenario == "rollback" {
					mock.ExpectExec("UPDATE channel_monitors").WithArgs(int64(1), 10).WillReturnError(errors.New("write failed"))
				}
			}
			if scenario == "save" {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			err = repo.SaveMonitorOrder(context.Background(), ids, version)
			if scenario == "save" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
