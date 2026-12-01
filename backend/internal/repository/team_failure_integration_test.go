//go:build integration

package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Execute a real PostgreSQL commit, then lose only its acknowledgement.
// This models the ambiguity that a SQL mock returning an error cannot prove.
type lostCommitDriver struct{ fail atomic.Bool }

func (d *lostCommitDriver) Open(dsn string) (driver.Conn, error) {
	c, e := (&pq.Driver{}).Open(dsn)
	if e != nil {
		return nil, e
	}
	return &lostCommitConn{Conn: c, owner: d}, nil
}

type lostCommitConn struct {
	driver.Conn
	owner *lostCommitDriver
}

func (c *lostCommitConn) Begin() (driver.Tx, error) {
	tx, e := c.Conn.Begin()
	if e != nil {
		return nil, e
	}
	return &lostCommitTx{Tx: tx, owner: c.owner}, nil
}

type lostCommitTx struct {
	driver.Tx
	owner *lostCommitDriver
}

func (t *lostCommitTx) Commit() error {
	if e := t.Tx.Commit(); e != nil {
		return e
	}
	if t.owner.fail.Swap(false) {
		return errors.New("fixture: commit acknowledgement lost")
	}
	return nil
}

func TestTeamsLostCommitAcknowledgementRetry(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	d := &lostCommitDriver{}
	name := "team-lost-commit-" + time.Now().Format("150405.000000000")
	sql.Register(name, d)
	db, err := sql.Open(name, integrationDSN)
	require.NoError(t, err)
	defer db.Close()
	billing := NewUsageBillingRepository(testEntClient(t), db)
	command := &service.UsageBillingCommand{RequestID: "lost-commit", APIKeyID: key.ID, UserID: f.memberID, TeamID: key.TeamID, BalanceCost: 2, TeamUsageBucketDate: "2026-12-01", TeamUsageActualCost: 2}
	d.fail.Store(true)
	_, err = billing.Apply(ctx, command)
	require.ErrorContains(t, err, "acknowledgement lost")
	result, err := billing.Apply(ctx, command)
	require.NoError(t, err)
	require.False(t, result.Applied)
	transfers := NewTeamRepository(db)
	d.fail.Store(true)
	_, err = transfers.DepositToTeamAtomic(ctx, f.teamID, f.ownerID, decimal.NewFromInt(3), "lost-deposit", "")
	require.ErrorContains(t, err, "acknowledgement lost")
	transfer, err := transfers.DepositToTeamAtomic(ctx, f.teamID, f.ownerID, decimal.NewFromInt(3), "lost-deposit", "")
	require.NoError(t, err)
	require.True(t, transfer.IdempotentReplay)
	var balance, personal float64
	var count int
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance))
	require.Equal(t, 21.0, balance)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.ownerID).Scan(&personal))
	require.Equal(t, 97.0, personal)
	require.NoError(t, integrationDB.QueryRow(`SELECT requests FROM team_usage_daily WHERE team_id=$1`, f.teamID).Scan(&count))
	require.Equal(t, 1, count)
}

func TestTeamsRedisFailureDoesNotRestoreRevokedMembership(t *testing.T) {
	f := newTeamFixture(t)
	key := f.createKey(t)
	ctx := context.Background()
	client := testEntClient(t)
	offline := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond, MaxRetries: -1})
	defer offline.Close()
	require.Error(t, offline.Ping(ctx).Err())
	keys := service.NewAPIKeyService(NewAPIKeyRepository(client, integrationDB), NewUserRepository(client, integrationDB), NewGroupRepository(client, integrationDB), NewUserSubscriptionRepository(client), nil, NewAPIKeyCache(offline), f.cfg)
	keys.SetTeamDependencies(f.repo, f.settings)
	_, err := keys.GetByKey(ctx, key.Key)
	require.NoError(t, err)
	require.NoError(t, f.teams.RemoveMember(ctx, f.teamID, f.ownerID, f.memberID))
	_, err = keys.GetByKey(ctx, key.Key)
	require.Error(t, err)
}
