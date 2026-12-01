//go:build integration

package repository

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type teamFixture struct {
	repo                                           *teamRepository
	teams                                          *service.TeamService
	keys                                           *service.APIKeyService
	settings                                       *service.SettingService
	cfg                                            *config.Config
	teamID, ownerID, memberID, outsiderID, groupID int64
}

func newTeamFixture(t *testing.T) *teamFixture {
	t.Helper()
	ctx := context.Background()
	client := testEntClient(t)
	makeUser := func(role string) int64 {
		return mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("teams-%s-%d@example.com", role, time.Now().UnixNano()), PasswordHash: "hash", Balance: 100, Concurrency: 5}).ID
	}
	f := &teamFixture{ownerID: makeUser("owner"), memberID: makeUser("member"), outsiderID: makeUser("outside"), cfg: &config.Config{RunMode: config.RunModeStandard}}
	f.cfg.Default.APIKeyPrefix = "sk-"
	f.repo = NewTeamRepository(integrationDB).(*teamRepository)
	f.settings = service.NewSettingService(NewSettingRepository(client), f.cfg)
	require.NoError(t, f.settings.SetTeamsEnabled(ctx, true))
	f.keys = service.NewAPIKeyService(NewAPIKeyRepository(client, integrationDB), NewUserRepository(client, integrationDB), NewGroupRepository(client, integrationDB), NewUserSubscriptionRepository(client), nil, nil, f.cfg)
	f.keys.SetTeamDependencies(f.repo, f.settings)
	f.teams = service.NewTeamService(f.repo, nil, f.keys, f.settings)
	team, err := f.teams.CreateTeam(ctx, f.ownerID, service.CreateTeamRequest{Name: "Fixture team"})
	require.NoError(t, err)
	f.teamID = team.ID
	_, err = integrationDB.Exec(`INSERT INTO team_members(team_id,user_id,role,status)VALUES($1,$2,'member','active')`, f.teamID, f.memberID)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`UPDATE teams SET balance=20 WHERE id=$1`, f.teamID)
	require.NoError(t, err)
	group, err := client.Group.Create().SetName(fmt.Sprintf("team-standard-%d", time.Now().UnixNano())).SetPlatform("openai").Save(ctx)
	require.NoError(t, err)
	f.groupID = group.ID
	return f
}
func (f *teamFixture) createKey(t *testing.T) *service.APIKey {
	t.Helper()
	key, err := f.keys.CreateTeamAPIKey(context.Background(), f.teamID, f.memberID, service.CreateAPIKeyRequest{Name: "Team key", GroupID: &f.groupID})
	require.NoError(t, err)
	return key
}
func TestTeamsPermissionsAndInvitations(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	memberKey := f.createKey(t)
	privateBalance, balanceErr := f.keys.GetTeamWalletForKey(ctx, memberKey)
	require.NoError(t, balanceErr)
	require.Nil(t, privateBalance)
	_, err := f.teams.GetTeamDetail(ctx, f.teamID, f.outsiderID)
	require.Error(t, err)
	name := "stolen"
	_, err = f.teams.UpdateTeam(ctx, f.teamID, f.memberID, service.UpdateTeamRequest{Name: &name})
	require.Error(t, err)
	_, err = f.teams.WithdrawFromTeam(ctx, f.teamID, f.memberID, 1, "forbidden", "")
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	_, err = f.teams.DepositToTeam(ctx, f.teamID, f.memberID, 1, "forbidden", "")
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	_, err = f.teams.CreateInvitation(ctx, f.teamID, f.memberID, service.CreateTeamInvitationRequest{InviteType: "link", Role: "admin"})
	require.Error(t, err)
	invitation, err := f.teams.CreateInvitation(ctx, f.teamID, f.ownerID, service.CreateTeamInvitationRequest{InviteType: "link", Role: "member"})
	require.NoError(t, err)
	_, err = f.teams.AcceptInvitationByToken(ctx, invitation.Token, f.outsiderID)
	require.NoError(t, err)
	_, err = f.teams.AcceptInvitationByToken(ctx, invitation.Token, f.outsiderID)
	require.Error(t, err)
	var used, count int
	require.NoError(t, integrationDB.QueryRow(`SELECT used_count FROM team_invitations WHERE id=$1`, invitation.Invitation.ID).Scan(&used))
	require.Equal(t, 1, used)
	require.NoError(t, integrationDB.QueryRow(`SELECT COUNT(*) FROM team_members WHERE team_id=$1 AND user_id=$2 AND deleted_at IS NULL`, f.teamID, f.outsiderID).Scan(&count))
	require.Equal(t, 1, count)
	_, err = integrationDB.Exec(`UPDATE team_members SET role='admin' WHERE team_id=$1 AND user_id=$2`, f.teamID, f.memberID)
	require.NoError(t, err)
	_, err = f.teams.CreateInvitation(ctx, f.teamID, f.memberID, service.CreateTeamInvitationRequest{InviteType: "link", Role: "admin"})
	require.ErrorIs(t, err, service.ErrTeamForbidden)
}
func TestTeamsHTTPAuthenticationBillingAndOldGatewayIsolation(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	var stored string
	require.NoError(t, integrationDB.QueryRow(`SELECT key FROM api_keys WHERE id=$1`, key.ID).Scan(&stored))
	require.NotEqual(t, key.Key, stored)
	require.Greater(t, len(stored), service.MaxAPIKeyCredentialBytes)
	_, err := f.keys.GetByKey(ctx, stored)
	require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
	// The same lookup used by pre-team gateways cannot find the presented key.
	_, err = NewAPIKeyRepository(testEntClient(t), integrationDB).GetByKeyForAuth(ctx, key.Key)
	require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
	billing := NewUsageBillingRepository(testEntClient(t), integrationDB)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(f.keys, nil, f.cfg)))
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		k, ok := middleware.GetAPIKeyFromContext(c)
		if !ok {
			c.Status(500)
			return
		}
		cmd := &service.UsageBillingCommand{RequestID: "http-team-request", APIKeyID: k.ID, UserID: k.UserID, TeamID: k.TeamID, BalanceCost: 1.5, TeamUsageBucketDate: "2026-12-01", TeamUsageActualCost: 1.5, TeamUsageTotalCost: 1.5}
		result, err := billing.Apply(c.Request.Context(), cmd)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"applied": result.Applied})
	})
	server := httptest.NewServer(router)
	defer server.Close()
	call := func() int {
		req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(`{"model":"fixture","messages":[]}`))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+key.Key)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		return res.StatusCode
	}
	require.Equal(t, 200, call())
	require.Equal(t, 200, call())
	var balance, personal float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance))
	require.Equal(t, 18.5, balance)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.memberID).Scan(&personal))
	require.Equal(t, 100.0, personal)
	status := "suspended"
	_, err = f.teams.UpdateMember(ctx, f.teamID, f.ownerID, f.memberID, service.UpdateTeamMemberRequest{Status: &status})
	require.NoError(t, err)
	require.NotEqual(t, 200, call())
	status = "active"
	_, err = f.teams.UpdateMember(ctx, f.teamID, f.ownerID, f.memberID, service.UpdateTeamMemberRequest{Status: &status})
	require.NoError(t, err)
	// Rejoining or resuming membership never silently reactivates an old key.
	authenticated, err := f.keys.GetByKey(ctx, key.Key)
	require.NoError(t, err)
	require.Equal(t, service.StatusAPIKeyDisabled, authenticated.Status)
}
func TestTeamsWalletReplayAndDurableInflightGuard(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	first, err := f.teams.DepositToTeam(ctx, f.teamID, f.ownerID, 3, "same-transfer", "")
	require.NoError(t, err)
	replay, err := f.teams.DepositToTeam(ctx, f.teamID, f.ownerID, 3, "same-transfer", "")
	require.NoError(t, err)
	require.True(t, replay.IdempotentReplay)
	require.Equal(t, first.TeamBalance, replay.TeamBalance)
	_, err = f.teams.DepositToTeam(ctx, f.teamID, f.ownerID, 4, "same-transfer", "")
	require.ErrorIs(t, err, service.ErrTeamRefIDConflict)
	key := f.createKey(t)
	reqCtx, request, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	require.NoError(t, service.TeamRequestFromContext(reqCtx).Reserve(reqCtx, 2))
	_, err = f.teams.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 1, "while-inflight", "")
	require.ErrorIs(t, err, service.ErrTeamFrozenBalanceNonZero)
	_, err = f.teams.DissolveTeam(ctx, f.teamID, f.ownerID)
	require.ErrorIs(t, err, service.ErrTeamFrozenBalanceNonZero)
	// A new service instance sees the persisted hold (restart simulation).
	restarted := service.NewTeamService(NewTeamRepository(integrationDB), nil, f.keys, f.settings)
	_, err = restarted.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 1, "after-restart", "")
	require.ErrorIs(t, err, service.ErrTeamFrozenBalanceNonZero)
	request.HandlerDone(200)
	_, err = f.teams.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 1, "after-complete", "")
	require.NoError(t, err)
	var total float64
	require.NoError(t, integrationDB.QueryRow(`SELECT t.balance+u.balance FROM teams t JOIN users u ON u.id=t.owner_user_id WHERE t.id=$1`, f.teamID).Scan(&total))
	require.Equal(t, 120.0, total)
}
func TestTeamsConcurrentReservationsRespectMemberQuota(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	key := f.createKey(t)
	_, err := integrationDB.Exec(`UPDATE team_members SET quota_limit=3 WHERE team_id=$1 AND user_id=$2`, f.teamID, f.memberID)
	require.NoError(t, err)
	contexts := make([]context.Context, 2)
	holds := make([]*service.TeamRequest, 2)
	for i := range 2 {
		contexts[i], holds[i], err = f.keys.BeginTeamRequest(ctx, key, false)
		require.NoError(t, err)
		defer holds[i].HandlerDone(200)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results <- holds[i].Reserve(contexts[i], 2) }(i)
	}
	wg.Wait()
	close(results)
	allowed := 0
	for err := range results {
		if err == nil {
			allowed++
		}
	}
	require.Equal(t, 1, allowed)
}
func TestTeamsBatchHoldLifecycleAndPersonalBalanceIsolation(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	repo := NewUsageBillingRepository(testEntClient(t), integrationDB)
	cmd := &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageHoldRequestID("team-batch"), APIKeyID: key.ID, UserID: f.memberID, BatchID: "team-batch", HoldAmount: 5}
	_, err := repo.ReserveBatchImageBalance(ctx, cmd)
	require.NoError(t, err)
	replay, err := repo.ReserveBatchImageBalance(ctx, cmd)
	require.NoError(t, err)
	require.False(t, replay.Applied)
	_, err = f.teams.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 1, "batch-active", "")
	require.ErrorIs(t, err, service.ErrTeamFrozenBalanceNonZero)
	_, err = f.teams.DissolveTeam(ctx, f.teamID, f.ownerID)
	require.ErrorIs(t, err, service.ErrTeamFrozenBalanceNonZero)
	capture := &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageCaptureRequestID("team-batch"), APIKeyID: key.ID, UserID: f.memberID, BatchID: "team-batch", HoldAmount: 5, ActualAmount: 3}
	_, err = repo.CaptureBatchImageBalance(ctx, capture)
	require.NoError(t, err)
	var balance, frozen, personal float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance,frozen_balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance, &frozen))
	require.Equal(t, 17.0, balance)
	require.Zero(t, frozen)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.memberID).Scan(&personal))
	require.Equal(t, 100.0, personal)
}
func TestTeamsDisabledByDefaultAndScopeImmutable(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	require.NoError(t, f.settings.SetTeamsEnabled(ctx, false))
	_, err := f.teams.CreateTeam(ctx, f.ownerID, service.CreateTeamRequest{Name: "Disabled"})
	require.ErrorIs(t, err, service.ErrTeamsDisabled)
	_, err = f.keys.CreateTeamAPIKey(ctx, f.teamID, f.memberID, service.CreateAPIKeyRequest{Name: "Disabled", GroupID: &f.groupID})
	require.ErrorIs(t, err, service.ErrTeamsDisabled)
	require.NoError(t, f.settings.SetTeamsEnabled(ctx, true))
	key := f.createKey(t)
	_, err = integrationDB.Exec(`UPDATE api_keys SET team_id=NULL WHERE id=$1`, key.ID)
	require.Error(t, err)
	_, err = f.keys.Update(ctx, key.ID, f.memberID, service.UpdateAPIKeyRequest{Name: teamTestString("Personal mutation")})
	require.Error(t, err)
	require.Error(t, f.keys.Delete(ctx, key.ID, f.memberID))
}
func teamTestString(s string) *string { return &s }

func TestTeamsOldWorkerAndWrongScopeRejected(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	repo := NewUsageBillingRepository(testEntClient(t), integrationDB)
	// Pre-team workers must fail before debiting a personal wallet.
	_, err := repo.Apply(ctx, &service.UsageBillingCommand{RequestID: "old-worker", APIKeyID: key.ID, UserID: f.memberID, BalanceCost: 2})
	require.Error(t, err)
	_, err = repo.Apply(ctx, &service.UsageBillingCommand{RequestID: "wrong-owner", APIKeyID: key.ID, UserID: f.ownerID, TeamID: key.TeamID, BalanceCost: 2})
	require.Error(t, err)
	_, err = repo.ApplyBatch(ctx, []*service.UsageBillingCommand{{RequestID: "old-batch-worker", APIKeyID: key.ID, UserID: f.memberID, BalanceCost: 2}})
	require.Error(t, err)
	var personal, team float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.memberID).Scan(&personal))
	require.Equal(t, 100.0, personal)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, f.teamID).Scan(&team))
	require.Equal(t, 20.0, team)
}

func TestTeamsKeyQuotaIncludesOutstandingWork(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	_, err := integrationDB.Exec(`UPDATE api_keys SET quota=3 WHERE id=$1`, key.ID)
	require.NoError(t, err)
	firstCtx, first, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	defer first.HandlerDone(200)
	secondCtx, second, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	defer second.HandlerDone(200)
	require.NoError(t, first.Reserve(firstCtx, 2))
	require.Error(t, second.Reserve(secondCtx, 2))
	require.NoError(t, second.Reserve(secondCtx, 1))
	require.Error(t, second.ReserveAdditional(secondCtx, 1))
}

func TestTeamsConcurrentConsumeAndWithdrawConserveMoney(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	billing := NewUsageBillingRepository(testEntClient(t), integrationDB)
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		reqctx, hold, err := f.keys.BeginTeamRequest(ctx, key, false)
		if err != nil {
			results <- err
			return
		}
		defer hold.HandlerDone(200)
		if err = hold.Reserve(reqctx, 10); err == nil {
			_, err = billing.Apply(reqctx, &service.UsageBillingCommand{RequestID: "concurrent-consume", APIKeyID: key.ID, UserID: f.memberID, TeamID: key.TeamID, BalanceCost: 10})
		}
		results <- err
	}()
	go func() {
		<-start
		_, err := f.teams.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 15, "concurrent-withdraw", "")
		results <- err
	}()
	close(start)
	allowed := 0
	for range 2 {
		if <-results == nil {
			allowed++
		}
	}
	require.Equal(t, 1, allowed)
	var balance, owner, member float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance))
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.ownerID).Scan(&owner))
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.memberID).Scan(&member))
	require.GreaterOrEqual(t, balance, 0.0)
	require.Equal(t, 100.0, member)
	require.True(t, (balance == 5 && owner == 115) || (balance == 10 && owner == 100))
}

func TestTeamsBatchReservationIncludesInflightAndCannotRefundCapture(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	reqctx, hold, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	require.NoError(t, hold.Reserve(reqctx, 18))
	repo := NewUsageBillingRepository(testEntClient(t), integrationDB)
	reserve := func(id string, amount float64) error {
		_, err := repo.ReserveBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageHoldRequestID(id), BatchID: id, UserID: f.memberID, APIKeyID: key.ID, HoldAmount: amount})
		return err
	}
	require.ErrorIs(t, reserve("too-much", 5), service.ErrTeamInsufficientBalance)
	hold.HandlerDone(200)
	require.NoError(t, reserve("one", 5))
	require.NoError(t, reserve("two", 5))
	_, err = repo.CaptureBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageCaptureRequestID("one"), BatchID: "one", UserID: f.memberID, APIKeyID: key.ID, HoldAmount: 5, ActualAmount: 3})
	require.NoError(t, err)
	_, err = repo.ReleaseBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageReleaseRequestID("one"), BatchID: "one", UserID: f.memberID, APIKeyID: key.ID, HoldAmount: 5})
	require.NoError(t, err)
	var balance, frozen float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance,frozen_balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance, &frozen))
	require.Equal(t, 12.0, balance)
	require.Equal(t, 5.0, frozen)
}

func TestTeamsRemovalDuringRequestAndMissingFeatureSetting(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	reqctx, hold, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	require.NoError(t, hold.Reserve(reqctx, 2))
	require.NoError(t, f.teams.RemoveMember(ctx, f.teamID, f.ownerID, f.memberID))
	require.Error(t, hold.ReserveAdditional(reqctx, 1))
	repo := NewUsageBillingRepository(testEntClient(t), integrationDB)
	cmd := &service.UsageBillingCommand{RequestID: "removed-inflight", UserID: f.memberID, APIKeyID: key.ID, TeamID: key.TeamID, BalanceCost: 2}
	_, err = repo.Apply(ctx, cmd)
	require.NoError(t, err)
	hold.HandlerDone(200)
	var used float64
	require.NoError(t, integrationDB.QueryRow(`SELECT quota_used FROM team_members WHERE team_id=$1 AND user_id=$2 ORDER BY id DESC LIMIT 1`, f.teamID, f.memberID).Scan(&used))
	require.Equal(t, 2.0, used)
	_, err = integrationDB.Exec(`DELETE FROM settings WHERE key='teams_enabled'`)
	require.NoError(t, err)
	enabled, err := f.settings.IsTeamsEnabled(ctx)
	require.NoError(t, err)
	require.False(t, enabled)
}

func TestTeamsCompleteManagementLifecycle(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	summary, err := f.teams.ListMyTeams(ctx, f.ownerID)
	require.NoError(t, err)
	require.NotEmpty(t, summary)
	members, err := f.teams.ListMembers(ctx, f.teamID, f.memberID)
	require.NoError(t, err)
	for _, m := range members {
		if m.UserID != f.memberID {
			require.Nil(t, m.QuotaUsed)
			require.Empty(t, m.Email)
		}
	}
	invite, err := f.teams.CreateInvitation(ctx, f.teamID, f.ownerID, service.CreateTeamInvitationRequest{InviteType: "direct", InviteeUserID: &f.outsiderID, Role: "member"})
	require.NoError(t, err)
	preview, err := f.teams.GetInvitationPreview(ctx, invite.Token, f.outsiderID)
	require.NoError(t, err)
	require.True(t, preview.Valid)
	_, err = f.teams.AcceptInvitationByID(ctx, invite.Invitation.ID, f.memberID)
	require.Error(t, err)
	require.NoError(t, f.teams.DeclineInvitation(ctx, invite.Invitation.ID, f.outsiderID))
	revoked, err := f.teams.CreateInvitation(ctx, f.teamID, f.ownerID, service.CreateTeamInvitationRequest{InviteType: "link", Role: "member"})
	require.NoError(t, err)
	require.NoError(t, f.teams.RevokeInvitation(ctx, f.teamID, f.ownerID, revoked.Invitation.ID))
	_, err = f.teams.AcceptInvitationByToken(ctx, revoked.Token, f.outsiderID)
	require.Error(t, err)
	name := "Updated team"
	_, err = f.teams.UpdateTeam(ctx, f.teamID, f.ownerID, service.UpdateTeamRequest{Name: &name})
	require.NoError(t, err)
	limit := 10.0
	_, err = f.teams.UpdateMember(ctx, f.teamID, f.ownerID, f.memberID, service.UpdateTeamMemberRequest{QuotaLimit: &limit})
	require.NoError(t, err)
	_, err = f.teams.ResetMemberQuota(ctx, f.teamID, f.ownerID, f.memberID)
	require.NoError(t, err)
	_, err = f.teams.TransferOwnership(ctx, f.teamID, f.ownerID, f.memberID)
	require.NoError(t, err)
	require.NoError(t, f.teams.LeaveTeam(ctx, f.teamID, f.ownerID))
	_, err = f.teams.GetTeamDetail(ctx, f.teamID, f.ownerID)
	require.Error(t, err)
	result, err := f.teams.DissolveTeam(ctx, f.teamID, f.memberID)
	require.NoError(t, err)
	require.Equal(t, 20.0, result.RefundedAmount)
}
func TestTeamsAdminManagementAndHoldRecovery(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	key := f.createKey(t)
	items, _, err := f.teams.AdminListTeams(ctx, service.TeamAdminListFilters{})
	require.NoError(t, err)
	require.NotEmpty(t, items)
	detail, err := f.teams.AdminGetTeamDetail(ctx, f.teamID)
	require.NoError(t, err)
	require.Equal(t, f.teamID, detail.Team.ID)
	memberships, err := f.teams.ListUserTeamMemberships(ctx, f.memberID)
	require.NoError(t, err)
	require.NotEmpty(t, memberships)
	_, request, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	request.MarkFailed()
	request.HandlerDone(500)
	holds, err := f.teams.AdminListRequestHolds(ctx, f.teamID)
	require.NoError(t, err)
	require.Len(t, holds, 1)
	require.NoError(t, f.teams.AdminResolveRequestHold(ctx, f.teamID, f.ownerID, holds[0].ID, "verified no unbilled upstream work"))
	require.NoError(t, f.teams.AdminResolveRequestHold(ctx, f.teamID, f.ownerID, holds[0].ID, "repeat reconciliation"))
	ledger, _, err := f.teams.AdminListWalletLedger(ctx, f.teamID, pagination.PaginationParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, ledger, 1)
	require.Equal(t, "hold_release", ledger[0].Action)
	_, err = f.teams.AdminAdjustTeamBalance(ctx, f.teamID, f.ownerID, 2, "admin-add", "test adjustment")
	require.NoError(t, err)
	_, err = f.teams.AdminSetTeamStatus(ctx, f.teamID, "disabled")
	require.NoError(t, err)
	_, err = f.keys.GetByKey(ctx, key.Key)
	require.Error(t, err)
	_, err = f.teams.AdminSetTeamStatus(ctx, f.teamID, "active")
	require.NoError(t, err)
	require.NoError(t, f.teams.AdminRemoveMember(ctx, f.teamID, f.memberID))
	result, err := f.teams.AdminDissolveTeam(ctx, f.teamID)
	require.NoError(t, err)
	require.Equal(t, 22.0, result.RefundedAmount)
}
