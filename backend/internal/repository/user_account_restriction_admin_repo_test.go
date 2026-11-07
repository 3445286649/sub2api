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

func TestEscapeRestrictionLike(t *testing.T) {
	require.Equal(t, `a\%b\_c\\d`, escapeRestrictionLike(`a%b_c\d`))
	require.Equal(t, "plain", escapeRestrictionLike("plain"))
}

func TestUserAccountRestrictionGetActiveByUserID(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserAccountRestrictionRepository(db)

	mock.ExpectQuery("SELECT r.group_id, r.account_id FROM user_group_account_restrictions r JOIN accounts a.*deleted_at IS NULL JOIN account_groups ag.*WHERE r.user_id = \\$1").
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"group_id", "account_id"}).AddRow(1, 11).AddRow(1, 12).AddRow(2, 21))

	rules, err := repo.GetActiveByUserID(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, service.UserAccountRestrictions{1: {11, 12}, 2: {21}}, rules)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserAccountRestrictionRemove(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserAccountRestrictionRepository(db)

	mock.ExpectQuery("DELETE FROM user_group_account_restrictions r USING unnest.*RETURNING r.user_id").
		WithArgs("{7,7,8}", "{1,2,1}", "{11,12,13}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(7).AddRow(7).AddRow(8))

	affected, removed, err := repo.Remove(context.Background(), []service.UserAccountRestrictionKey{
		{UserID: 7, GroupID: 1, AccountID: 11},
		{UserID: 7, GroupID: 2, AccountID: 12},
		{UserID: 8, GroupID: 1, AccountID: 13},
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), removed)
	require.Equal(t, []int64{7, 8}, affected, "affected users must be deduplicated")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserAccountRestrictionRemoveRejectsInvalidKeys(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserAccountRestrictionRepository(db)

	_, _, err = repo.Remove(context.Background(), nil)
	require.ErrorIs(t, err, service.ErrInvalidAccountRestriction)
	_, _, err = repo.Remove(context.Background(), []service.UserAccountRestrictionKey{{UserID: 7, GroupID: 0, AccountID: 11}})
	require.ErrorIs(t, err, service.ErrInvalidAccountRestriction)
	_, _, err = repo.Remove(context.Background(), make([]service.UserAccountRestrictionKey, service.UserAccountRestrictionRemoveMaxKeys+1))
	require.ErrorIs(t, err, service.ErrInvalidAccountRestriction)
	require.NoError(t, mock.ExpectationsWereMet(), "invalid input must not reach the database")
}

func TestUserAccountRestrictionAddBatch(t *testing.T) {
	for _, scenario := range []string{"ok", "missing_user", "missing_group", "foreign_account", "insert_failure"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := NewUserAccountRestrictionRepository(db)

			mock.ExpectBegin()
			users := sqlmock.NewRows([]string{"id"}).AddRow(7).AddRow(8)
			if scenario == "missing_user" {
				users = sqlmock.NewRows([]string{"id"}).AddRow(7)
			}
			mock.ExpectQuery("SELECT id FROM users WHERE id = ANY.*deleted_at IS NULL ORDER BY id FOR UPDATE").WithArgs("{7,8}").WillReturnRows(users)
			if scenario == "missing_user" {
				mock.ExpectRollback()
			} else {
				group := mock.ExpectQuery("SELECT id FROM groups WHERE id = \\$1 AND deleted_at IS NULL FOR SHARE").WithArgs(int64(3))
				if scenario == "missing_group" {
					group.WillReturnError(sql.ErrNoRows)
					mock.ExpectRollback()
				} else {
					group.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(3))
					accounts := sqlmock.NewRows([]string{"id"}).AddRow(21).AddRow(22)
					if scenario == "foreign_account" {
						accounts = sqlmock.NewRows([]string{"id"}).AddRow(21)
					}
					mock.ExpectQuery("SELECT a.id FROM accounts a JOIN account_groups.*FOR SHARE OF a, ag").WithArgs(int64(3), "{21,22}").WillReturnRows(accounts)
					if scenario == "foreign_account" {
						mock.ExpectRollback()
					} else {
						insert := mock.ExpectQuery("INSERT INTO user_group_account_restrictions.*ON CONFLICT DO NOTHING.*RETURNING user_id").WithArgs("{7,8}", int64(3), "{21,22}")
						if scenario == "insert_failure" {
							insert.WillReturnError(errors.New("write failed"))
							mock.ExpectRollback()
						} else {
							// 用户 7 新增两条规则，用户 8 的规则已存在，因此只返回用户 7。
							insert.WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(7).AddRow(7))
							mock.ExpectCommit()
						}
					}
				}
			}

			affected, err := repo.AddBatch(context.Background(), []int64{7, 8, 7}, 3, []int64{21, 22, 21})
			switch scenario {
			case "ok":
				require.NoError(t, err)
				require.Equal(t, []int64{7}, affected, "only users that gained a rule are reported")
			case "missing_user":
				require.ErrorIs(t, err, service.ErrUserNotFound)
			case "missing_group":
				require.ErrorIs(t, err, service.ErrGroupNotFound)
			case "foreign_account":
				require.ErrorIs(t, err, service.ErrInvalidAccountRestriction)
			default:
				require.Error(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestUserAccountRestrictionAddBatchRejectsInvalidInputBeforeDB(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserAccountRestrictionRepository(db)

	for _, tc := range []struct {
		users    []int64
		group    int64
		accounts []int64
	}{
		{nil, 3, []int64{21}},
		{[]int64{7}, 0, []int64{21}},
		{[]int64{7}, 3, nil},
		{[]int64{0}, 3, []int64{21}},
		{[]int64{7}, 3, []int64{-1}},
	} {
		_, err := repo.AddBatch(context.Background(), tc.users, tc.group, tc.accounts)
		require.ErrorIs(t, err, service.ErrInvalidAccountRestriction)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserAccountRestrictionListScansEntries(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserAccountRestrictionRepository(db)

	cols := []string{"user_id", "email", "status", "group_id", "name", "platform", "account_id", "name", "platform", "status", "schedulable", "created_at", "stale", "total"}
	now := timeNowForTest()
	mock.ExpectQuery("SELECT r.user_id, u.email.*COUNT\\(\\*\\) OVER\\(\\) AS total FROM user_group_account_restrictions r JOIN users u").
		WithArgs(int64(7), int64(0), int64(0), `a\%b`, true, 50, 0).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(7, "u@example.com", "active", 1, "Group", "openai", 11, "acc", "openai", "active", true, now, false, 2).
			AddRow(7, "u@example.com", "active", 1, "Group", "openai", 12, "gone", "openai", "error", nil, now, true, 2))

	items, total, err := repo.List(context.Background(), service.UserAccountRestrictionFilter{UserID: 7, Search: "a%b", StaleOnly: true})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, items, 2)
	require.True(t, items[0].AccountSchedulable)
	require.False(t, items[0].Stale)
	require.False(t, items[1].AccountSchedulable, "NULL schedulable must read as false")
	require.True(t, items[1].Stale)
	require.NoError(t, mock.ExpectationsWereMet())
}
