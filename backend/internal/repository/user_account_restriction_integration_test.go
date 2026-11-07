//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUserAccountRestrictionsPersistAndIsolate(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	user, err := client.User.Create().SetEmail("account-restriction-test@example.com").SetPasswordHash("test-only").Save(ctx)
	require.NoError(t, err)
	g1, err := client.Group.Create().SetName("restriction-g1").Save(ctx)
	require.NoError(t, err)
	g2, err := client.Group.Create().SetName("restriction-g2").Save(ctx)
	require.NoError(t, err)
	a, err := client.Account.Create().SetName("restriction-account").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{}).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id = $1", user.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM accounts WHERE id = $1", a.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM groups WHERE id IN ($1, $2)", g1.ID, g2.ID)
	})
	_, err = integrationDB.ExecContext(ctx, "INSERT INTO account_groups (account_id, group_id) VALUES ($1, $2), ($1, $3)", a.ID, g1.ID, g2.ID)
	require.NoError(t, err)
	repo := NewUserAccountRestrictionRepository(integrationDB)
	require.NoError(t, repo.Replace(ctx, user.ID, g1.ID, []int64{a.ID}))
	require.NoError(t, repo.Replace(ctx, user.ID, g2.ID, []int64{a.ID}))
	require.ErrorIs(t, repo.Replace(ctx, user.ID, g1.ID, []int64{a.ID + 1000000}), service.ErrInvalidAccountRestriction)
	rules, err := repo.GetByUserID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, service.UserAccountRestrictions{g1.ID: {a.ID}, g2.ID: {a.ID}}, rules, "invalid replacement must retain existing rules")
	require.NoError(t, repo.Replace(ctx, user.ID, g1.ID, nil))
	rules, err = repo.GetByUserID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, service.UserAccountRestrictions{g2.ID: {a.ID}}, rules)
}

func TestUserAccountRestrictionAdminViewsAgainstRealDB(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	user, err := client.User.Create().SetEmail("restriction-admin-view@example.com").SetPasswordHash("test-only").Save(ctx)
	require.NoError(t, err)
	user2, err := client.User.Create().SetEmail("restriction-admin-view-2@example.com").SetPasswordHash("test-only").Save(ctx)
	require.NoError(t, err)
	group, err := client.Group.Create().SetName("restriction-view-group").Save(ctx)
	require.NoError(t, err)
	a1, err := client.Account.Create().SetName("restriction-view-a1").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{}).Save(ctx)
	require.NoError(t, err)
	a2, err := client.Account.Create().SetName("restriction-view-a2").SetPlatform("openai").SetType("apikey").SetCredentials(map[string]any{}).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id IN ($1, $2)", user.ID, user2.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM accounts WHERE id IN ($1, $2)", a1.ID, a2.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM groups WHERE id = $1", group.ID)
	})
	_, err = integrationDB.ExecContext(ctx, "INSERT INTO account_groups (account_id, group_id) VALUES ($1, $3), ($2, $3)", a1.ID, a2.ID, group.ID)
	require.NoError(t, err)
	repo := NewUserAccountRestrictionRepository(integrationDB)

	// 批量屏蔽：重复执行幂等，第二次没有新增规则。
	affected, err := repo.AddBatch(ctx, []int64{user.ID, user2.ID}, group.ID, []int64{a1.ID, a2.ID})
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{user.ID, user2.ID}, affected)
	affected, err = repo.AddBatch(ctx, []int64{user.ID, user2.ID}, group.ID, []int64{a1.ID, a2.ID})
	require.NoError(t, err)
	require.Empty(t, affected)

	// 账号被移出分组后，规则变成残留：有效读取里看不到，总览里标为失效。
	_, err = integrationDB.ExecContext(ctx, "DELETE FROM account_groups WHERE account_id = $1 AND group_id = $2", a2.ID, group.ID)
	require.NoError(t, err)
	active, err := repo.GetActiveByUserID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, service.UserAccountRestrictions{group.ID: {a1.ID}}, active)
	raw, err := repo.GetByUserID(ctx, user.ID)
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{a1.ID, a2.ID}, raw[group.ID], "认证路径读取保持原样")

	items, total, err := repo.List(ctx, service.UserAccountRestrictionFilter{GroupID: group.ID, PageSize: 50})
	require.NoError(t, err)
	require.Equal(t, int64(4), total)
	require.Len(t, items, 4)
	stale, _, err := repo.List(ctx, service.UserAccountRestrictionFilter{GroupID: group.ID, StaleOnly: true})
	require.NoError(t, err)
	require.Len(t, stale, 2)
	for _, item := range stale {
		require.True(t, item.Stale)
		require.Equal(t, a2.ID, item.AccountID)
	}
	bySearch, _, err := repo.List(ctx, service.UserAccountRestrictionFilter{Search: "restriction-view-a1", GroupID: group.ID})
	require.NoError(t, err)
	require.Len(t, bySearch, 2)
	paged, pagedTotal, err := repo.List(ctx, service.UserAccountRestrictionFilter{GroupID: group.ID, Page: 2, PageSize: 3})
	require.NoError(t, err)
	require.Equal(t, int64(4), pagedTotal)
	require.Len(t, paged, 1)

	// 保存时的整组替换会清掉残留 ID。
	require.NoError(t, repo.Replace(ctx, user.ID, group.ID, []int64{a1.ID}))
	raw, err = repo.GetByUserID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, []int64{a1.ID}, raw[group.ID])

	// 按条恢复：只删指定的那一条，返回受影响的用户。
	users, removed, err := repo.Remove(ctx, []service.UserAccountRestrictionKey{{UserID: user2.ID, GroupID: group.ID, AccountID: a2.ID}})
	require.NoError(t, err)
	require.Equal(t, int64(1), removed)
	require.Equal(t, []int64{user2.ID}, users)
	_, removed, err = repo.Remove(ctx, []service.UserAccountRestrictionKey{{UserID: user2.ID, GroupID: group.ID, AccountID: a2.ID}})
	require.NoError(t, err)
	require.Equal(t, int64(0), removed, "重复恢复不报错也不误删")
}
