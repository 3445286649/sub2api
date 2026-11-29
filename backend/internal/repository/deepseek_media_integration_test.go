//go:build integration

package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekMediaGroupAndUsageRoundTrip(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	groupRepo := newGroupRepositoryWithSQL(client, tx)
	price := 1.25
	group := &service.Group{Name: "deepseek-tools-" + uuid.NewString(), Platform: service.PlatformDeepseek, Status: service.StatusActive, RateMultiplier: 2, SubscriptionType: service.SubscriptionTypeStandard, AllowDeepSeekASR: true, AllowDeepSeekTTS: true, AllowDeepSeekOCR: true, DeepSeekToolPricing: map[string]domain.DeepSeekToolPricing{
		"asr": {Mode: "group", PricePerHour: &price}, "tts": {Mode: "fixed", PricePerMillionChars: &price}, "ocr": {Mode: "group", PricePerThousandPages: &price},
	}}
	require.NoError(t, groupRepo.Create(ctx, group))
	loaded, err := groupRepo.GetByIDLite(ctx, group.ID)
	require.NoError(t, err)
	require.True(t, loaded.AllowDeepSeekASR)
	require.True(t, loaded.AllowDeepSeekTTS)
	require.True(t, loaded.AllowDeepSeekOCR)
	require.Equal(t, group.DeepSeekToolPricing, loaded.DeepSeekToolPricing)
	user := mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@example.com"})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: user.ID, GroupID: &group.ID, Key: "synthetic-" + uuid.NewString(), Name: "deepseek-tools"})
	account := mustCreateAccount(t, client, &service.Account{Name: "deepseek-tools"})
	usageRepo := newUsageLogRepositoryWithSQL(client, tx)
	for _, tool := range []service.DeepSeekTool{service.DeepSeekToolASR, service.DeepSeekToolTTS, service.DeepSeekToolOCR} {
		requestID := "deepseek_tool:" + string(tool) + ":" + strings.Repeat("a", 47)
		row := &service.UsageLog{UserID: user.ID, APIKeyID: key.ID, AccountID: account.ID, GroupID: &group.ID, RequestID: requestID, Model: "deepseek-tool-" + string(tool), CreatedAt: time.Now().UTC(), ToolUsage: &service.DeepSeekToolUsage{Tool: tool, Quantity: 2, Unit: "pages", PricePerUnit: 0.001, RateMultiplier: 2}}
		inserted, err := usageRepo.createSingle(ctx, tx, row)
		require.NoError(t, err)
		require.True(t, inserted)
		stored, err := usageRepo.GetByID(ctx, row.ID)
		require.NoError(t, err)
		require.Equal(t, requestID, stored.RequestID)
		require.Equal(t, row.ToolUsage, stored.ToolUsage)
	}
	group.AllowDeepSeekOCR = false
	require.NoError(t, groupRepo.Update(ctx, group))
	loaded, err = groupRepo.GetByIDLite(ctx, group.ID)
	require.NoError(t, err)
	require.False(t, loaded.AllowDeepSeekOCR)
	var invalidations int
	rows, err := tx.QueryContext(ctx, "SELECT count(*) FROM auth_cache_invalidation_outbox WHERE cache_key = encode(sha256(convert_to($1, 'UTF8')), 'hex')", key.Key)
	require.NoError(t, err)
	defer rows.Close()
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&invalidations))
	require.Positive(t, invalidations)
}
