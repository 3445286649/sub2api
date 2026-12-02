package repository

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestInvitationEmailRejectsOrdinaryMemberBeforeDelivery(t *testing.T) {
	db, mock := newSQLMock(t)
	r := &teamRepository{db: db}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status FROM teams").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("active"))
	mock.ExpectQuery("SELECT role FROM team_members").WithArgs(int64(7), int64(42)).WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("member"))
	mock.ExpectRollback()
	_, err := r.BeginInvitationEmail(context.Background(), 7, 42, 9)
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	require.NoError(t, mock.ExpectationsWereMet())
}
