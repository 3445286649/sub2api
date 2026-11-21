//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestVedioStudioListCursorFiltersAndOwnership(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "studio-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 10})
	g := mustCreateGroup(t, client, &service.Group{Name: "studio-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "studio", GroupID: &g.ID})
	other := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "other", GroupID: &g.ID})
	s := NewVedioTaskStore(integrationDB)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID) })
	now := time.Now().UTC()
	ids := []string{}
	for i, kind := range []string{"video", "audio", "image", "video"} {
		task := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: 1, IdempotencyKey: uuid.NewString(), State: "completed", Model: "public", Kind: kind, Created: now.Add(time.Duration(i) * time.Second)}
		if i == 3 {
			task.APIKeyID = other.ID
		}
		data, err := json.Marshal(task)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, `INSERT INTO vedio_tasks(id,user_id,api_key_id,account_id,idempotency_key,state,document,created_at) VALUES($1,$2,$3,1,$4,$5,$6,$7)`, task.ID, u.ID, task.APIKeyID, task.IdempotencyKey, task.State, data, task.Created)
		require.NoError(t, err)
		ids = append(ids, task.ID)
	}
	first, more, err := s.List(ctx, u.ID, k.ID, service.VedioTaskFilter{Limit: 2})
	require.NoError(t, err)
	require.True(t, more)
	require.Equal(t, []string{ids[2], ids[1]}, []string{first[0].ID, first[1].ID})
	last, more, err := s.List(ctx, u.ID, k.ID, service.VedioTaskFilter{Limit: 2, Before: first[1].ID})
	require.NoError(t, err)
	require.False(t, more)
	require.Len(t, last, 1)
	require.Equal(t, ids[0], last[0].ID)
	_, _, err = s.List(ctx, u.ID, k.ID, service.VedioTaskFilter{Limit: 2, Before: ids[3]})
	require.ErrorIs(t, err, service.ErrVedioNotFound)
	filtered, _, err := s.List(ctx, u.ID, k.ID, service.VedioTaskFilter{Limit: 20, Kind: "audio", Status: "completed"})
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	require.Equal(t, ids[1], filtered[0].ID)
	empty, _, err := s.List(ctx, u.ID+1, k.ID, service.VedioTaskFilter{Limit: 20})
	require.NoError(t, err)
	require.Empty(t, empty)
}
