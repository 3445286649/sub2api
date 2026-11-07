//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/authguard"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRegistrationIPQuotaConcurrentLimitAndNoRefund(t *testing.T) {
	ctx := context.Background()
	ip := "198.18.0.21"
	prefix := fmt.Sprintf("registration-ip-%d-", time.Now().UnixNano())
	repo := NewUserRepository(testEntClient(t), integrationDB)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, "DELETE FROM users WHERE email LIKE $1", prefix+"%")
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, "DELETE FROM registration_ip_quotas WHERE ip_hash = $1", authguard.IPKey(ip))
		require.NoError(t, err)
	})
	newUser := func(i int) *service.User {
		return &service.User{Email: fmt.Sprintf("%s%d@example.com", prefix, i), PasswordHash: "test-only",
			Role: service.RoleUser, Status: service.StatusActive, Concurrency: 5}
	}
	type result struct {
		user *service.User
		err  error
	}
	results := make(chan result, 8)
	var workers sync.WaitGroup
	for i := 0; i < cap(results); i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			user := newUser(i)
			err := repo.CreateWithEmailAliasGuard(authguard.WithRegistrationIP(ctx, ip), user)
			results <- result{user: user, err: err}
		}(i)
	}
	workers.Wait()
	close(results)
	var created []*service.User
	limited := 0
	for result := range results {
		if errors.Is(result.err, service.ErrRegistrationIPLimit) {
			limited++
			continue
		}
		require.NoError(t, result.err)
		created = append(created, result.user)
	}
	require.Len(t, created, 2)
	require.Equal(t, 6, limited)
	require.NoError(t, repo.Delete(ctx, created[0].ID))
	require.ErrorIs(t, repo.CreateWithEmailAliasGuard(authguard.WithRegistrationIP(ctx, ip), newUser(20)), service.ErrRegistrationIPLimit)
	// Admin creation has no public-registration marker and does not consume quota.
	require.NoError(t, repo.Create(ctx, newUser(21)))
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT account_count FROM registration_ip_quotas WHERE ip_hash = $1", authguard.IPKey(ip)).Scan(&count))
	require.Equal(t, 2, count)
}

func TestRegistrationIPQuotaRollsBackWithUserCreation(t *testing.T) {
	ctx := context.Background()
	ip := "198.18.0.22"
	repo := NewUserRepository(testEntClient(t), integrationDB)
	tx, err := integrationEntClient.Tx(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	user := &service.User{Email: fmt.Sprintf("registration-rollback-%d@example.com", time.Now().UnixNano()),
		PasswordHash: "test-only", Role: service.RoleUser, Status: service.StatusActive, Concurrency: 5}
	txCtx := dbent.NewTxContext(authguard.WithRegistrationIP(ctx, ip), tx)
	require.NoError(t, repo.CreateWithEmailAliasGuard(txCtx, user))
	require.NoError(t, tx.Rollback())
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT count(*) FROM registration_ip_quotas WHERE ip_hash = $1", authguard.IPKey(ip)).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email = $1", user.Email).Scan(&count))
	require.Zero(t, count)
	invalid := *user
	invalid.ID = 0
	require.ErrorIs(t, repo.CreateWithEmailAliasGuard(authguard.WithRegistrationIP(ctx, "invalid-address"), &invalid), service.ErrServiceUnavailable)
}
