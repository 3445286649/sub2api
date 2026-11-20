//go:build integration

package repository

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestVedioMaterialConcurrentQuotaAndOwnership(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "materials-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 100})
	g := mustCreateGroup(t, client, &service.Group{Name: "materials-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "materials", GroupID: &g.ID})
	store := NewVedioTaskStore(integrationDB).(*vedioTaskStore)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_materials WHERE user_id=$1", u.ID) })
	var accepted atomic.Int32
	var wg sync.WaitGroup
	ids := make(chan string, 120)
	for i := 0; i < 120; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := &service.VedioMaterial{ID: "material_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, Kind: "video", Size: 6 << 20, ObjectKey: "test/" + uuid.NewString(), Expires: time.Now().Add(24 * time.Hour)}
			if store.ReserveMaterial(ctx, m) == nil {
				accepted.Add(1)
				ids <- m.ID
			}
		}()
	}
	wg.Wait()
	close(ids)
	require.EqualValues(t, 83, accepted.Load(), "500 MiB total must hold under concurrent admission")
	var id string
	for value := range ids {
		id = value
		break
	}
	m, err := store.GetMaterial(ctx, id, u.ID, k.ID, g.ID)
	require.NoError(t, err)
	m.URL = "https://our-cdn.example/ref.mp4"
	m.State = "ready"
	require.NoError(t, store.CompleteMaterial(ctx, m))
	for _, owner := range [][3]int64{{u.ID + 1, k.ID, g.ID}, {u.ID, k.ID + 1, g.ID}, {u.ID, k.ID, g.ID + 1}} {
		_, err = store.GetMaterial(ctx, id, owner[0], owner[1], owner[2])
		require.ErrorIs(t, err, service.ErrVedioNotFound)
	}
	require.NoError(t, store.DeleteMaterial(ctx, id, u.ID, k.ID, g.ID))
	_, err = store.GetMaterial(ctx, id, u.ID, k.ID, g.ID)
	require.ErrorIs(t, err, service.ErrVedioNotFound)
	expired, err := store.ExpiredMaterials(ctx)
	require.NoError(t, err)
	found := false
	for _, row := range expired {
		if row.ID == id {
			found = true
		}
	}
	require.True(t, found)
	require.NoError(t, store.PurgeMaterial(ctx, id))
	// Deletion releases byte capacity but never resets the rolling daily count.
	for n := 0; n < 17; n++ {
		m := &service.VedioMaterial{ID: "material_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, Kind: "image", Size: 1, ObjectKey: "test/" + uuid.NewString(), Expires: time.Now().Add(24 * time.Hour)}
		require.NoError(t, store.ReserveMaterial(ctx, m))
	}
	m = &service.VedioMaterial{ID: "material_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, Kind: "image", Size: 1, ObjectKey: "test/limit", Expires: time.Now().Add(24 * time.Hour)}
	require.ErrorIs(t, store.ReserveMaterial(ctx, m), service.ErrVedioUploadBusy)
}

func TestVedioMaterialAdmissionDeletionAndRetention(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{Email: "material-task-" + uuid.NewString() + "@example.com", PasswordHash: "hash", Balance: 100})
	g := mustCreateGroup(t, client, &service.Group{Name: "material-task-" + uuid.NewString(), Platform: service.PlatformVedio})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "materials", GroupID: &g.ID})
	a := mustCreateAccount(t, client, &service.Account{Name: "material-task-" + uuid.NewString(), Type: service.AccountTypeAPIKey, Platform: service.PlatformVedio})
	store := NewVedioTaskStore(integrationDB).(*vedioTaskStore)
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_tasks WHERE user_id=$1", u.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM vedio_materials WHERE user_id=$1", u.ID)
	})
	m := &service.VedioMaterial{ID: "material_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, Kind: "video", Size: 1024, ObjectKey: "test/" + uuid.NewString(), URL: "https://our-cdn.example/ref.mp4", Expires: time.Now().Add(24 * time.Hour)}
	require.NoError(t, store.ReserveMaterial(ctx, m))
	require.NoError(t, store.CompleteMaterial(ctx, m))
	task := &service.VedioTask{ID: "vedio_" + uuid.NewString(), UserID: u.ID, APIKeyID: k.ID, GroupID: g.ID, AccountID: a.ID, IdempotencyKey: uuid.NewString(), State: "created", Model: "seedance-2.5", Kind: "video", RequestHash: "materials", Quote: service.VedioQuote{Amount: 1}, Created: time.Now(), MaterialIDs: []string{m.ID}}
	_, err := store.Create(ctx, task, 3)
	require.NoError(t, err)
	require.ErrorIs(t, store.DeleteMaterial(ctx, m.ID, u.ID, k.ID, g.ID), service.ErrVedioConflict)
	_, err = integrationDB.ExecContext(ctx, "UPDATE vedio_materials SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1", m.ID)
	require.NoError(t, err)
	expired, err := store.ExpiredMaterials(ctx)
	require.NoError(t, err)
	for _, row := range expired {
		require.NotEqual(t, m.ID, row.ID, "running task pins referenced material")
	}
	_, err = integrationDB.ExecContext(ctx, "UPDATE vedio_tasks SET state='failed' WHERE id=$1", task.ID)
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `UPDATE vedio_tasks SET document=jsonb_set(document,'{Assets}','[{"ID":"asset-test","State":"active"}]'::jsonb) WHERE id=$1`, task.ID)
	require.NoError(t, err)
	cleanupTasks, err := store.AssetCleanupTasks(ctx)
	require.NoError(t, err)
	foundAsset := false
	for _, row := range cleanupTasks {
		if row.ID == task.ID {
			foundAsset = true
			require.Equal(t, "asset-test", row.Assets[0].ID)
		}
	}
	require.True(t, foundAsset)
	require.NoError(t, store.CompleteAssetCleanup(ctx, task.ID))
	cleanupTasks, err = store.AssetCleanupTasks(ctx)
	require.NoError(t, err)
	for _, row := range cleanupTasks {
		require.NotEqual(t, task.ID, row.ID)
	}
	expired, err = store.ExpiredMaterials(ctx)
	require.NoError(t, err)
	found := false
	for _, row := range expired {
		if row.ID == m.ID {
			found = true
		}
	}
	require.True(t, found)
	require.NoError(t, store.PurgeMaterial(ctx, m.ID))
	// An expired input must not invalidate replay of an already accepted request.
	replayed, err := store.Create(ctx, task, 3)
	require.NoError(t, err)
	require.Equal(t, task.ID, replayed.ID)
	replay := *task
	replay.ID = "vedio_" + uuid.NewString()
	replay.IdempotencyKey = uuid.NewString()
	_, err = store.Create(ctx, &replay, 3)
	require.ErrorIs(t, err, service.ErrVedioMaterialUnavailable)
	var frozen float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT frozen_balance FROM users WHERE id=$1", u.ID).Scan(&frozen))
	require.Equal(t, 1.0, frozen, "rejected material admission must not reserve another balance hold")
}
