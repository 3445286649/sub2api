//go:build integration

package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func newTeamKeySecretFixture(t *testing.T) *teamFixture {
	t.Helper()
	f := newTeamFixture(t)
	cfg := &config.Config{}
	cfg.Totp.EncryptionKey = strings.Repeat("ab", 32)
	enc, err := NewAESEncryptor(cfg)
	require.NoError(t, err)
	f.teams.SetKeyEncryptor(enc)
	return f
}

func TestTeamKeyRevealPermissionsAndRotation(t *testing.T) {
	ctx := context.Background()
	f := newTeamKeySecretFixture(t)
	client := testEntClient(t)
	adminID := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("teams-admin-%d@example.com", time.Now().UnixNano()), PasswordHash: "hash", Balance: 100, Concurrency: 5}).ID
	_, err := integrationDB.Exec(`INSERT INTO team_members(team_id,user_id,role,status)VALUES($1,$2,'admin','active')`, f.teamID, adminID)
	require.NoError(t, err)

	memberKey := f.createKey(t)
	require.True(t, f.teams.StoreTeamKeySecret(ctx, f.teamID, memberKey.ID, memberKey.Key))

	// Holder, owner and admin (for a regular member's key) can all view it.
	for _, actor := range []int64{f.memberID, f.ownerID, adminID} {
		got, err := f.teams.RevealTeamKey(ctx, f.teamID, actor, memberKey.ID)
		require.NoError(t, err)
		require.Equal(t, memberKey.Key, got)
	}
	_, err = f.teams.RevealTeamKey(ctx, f.teamID, f.outsiderID, memberKey.ID)
	require.ErrorIs(t, err, service.ErrTeamNotMember)

	// Admins cannot view the owner's key; regular members cannot view others' keys.
	ownerKey, err := f.keys.CreateTeamAPIKey(ctx, f.teamID, f.ownerID, service.CreateAPIKeyRequest{Name: "Owner key", GroupID: &f.groupID})
	require.NoError(t, err)
	require.True(t, f.teams.StoreTeamKeySecret(ctx, f.teamID, ownerKey.ID, ownerKey.Key))
	_, err = f.teams.RevealTeamKey(ctx, f.teamID, adminID, ownerKey.ID)
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	_, err = f.teams.RevealTeamKey(ctx, f.teamID, f.memberID, ownerKey.ID)
	require.ErrorIs(t, err, service.ErrTeamForbidden)

	// Listing exposes a masked hint only.
	items, err := f.teams.ListTeamKeys(ctx, f.teamID, f.ownerID)
	require.NoError(t, err)
	var listed *service.TeamKeyView
	for i := range items {
		if items[i].ID == memberKey.ID {
			listed = &items[i]
		}
	}
	require.NotNil(t, listed)
	require.True(t, listed.Revealable)
	require.Equal(t, memberKey.Key[:8]+"…"+memberKey.Key[len(memberKey.Key)-4:], listed.KeyHint)
	require.NotContains(t, listed.KeyHint, memberKey.Key[8:len(memberKey.Key)-4])

	// Keys created before secrets existed cannot be viewed until rotated.
	legacy := f.createKey(t)
	_, err = f.teams.RevealTeamKey(ctx, f.teamID, f.memberID, legacy.ID)
	require.ErrorIs(t, err, service.ErrTeamKeyNotRevealable)
	rotated, err := f.teams.RotateTeamKey(ctx, f.teamID, f.memberID, legacy.ID)
	require.NoError(t, err)
	require.NotEqual(t, legacy.Key, rotated)
	_, err = f.keys.GetByKey(ctx, legacy.Key)
	require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
	authed, err := f.keys.GetByKey(ctx, rotated)
	require.NoError(t, err)
	require.Equal(t, legacy.ID, authed.ID)
	got, err := f.teams.RevealTeamKey(ctx, f.teamID, f.ownerID, legacy.ID)
	require.NoError(t, err)
	require.Equal(t, rotated, got)

	// Admins cannot rotate the owner's key; members cannot rotate when key management is off.
	_, err = f.teams.RotateTeamKey(ctx, f.teamID, adminID, ownerKey.ID)
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	_, err = integrationDB.Exec(`UPDATE teams SET allow_member_key_creation=false WHERE id=$1`, f.teamID)
	require.NoError(t, err)
	_, err = f.teams.RotateTeamKey(ctx, f.teamID, f.memberID, memberKey.ID)
	require.ErrorIs(t, err, service.ErrTeamForbidden)

	// Deleting a key removes its stored secret.
	require.NoError(t, f.teams.MutateTeamKey(ctx, f.teamID, f.ownerID, memberKey.ID, nil))
	var count int
	require.NoError(t, integrationDB.QueryRow(`SELECT COUNT(*) FROM team_api_key_secrets WHERE api_key_id=$1`, memberKey.ID).Scan(&count))
	require.Zero(t, count)
	_, err = f.teams.RevealTeamKey(ctx, f.teamID, f.ownerID, memberKey.ID)
	require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
}
