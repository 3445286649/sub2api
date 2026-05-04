//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type redeemRepoGenerateStub struct {
	redeemRepoStub

	created []*RedeemCode
}

func (s *redeemRepoGenerateStub) Create(_ context.Context, code *RedeemCode) error {
	cp := *code
	cp.ID = int64(len(s.created) + 1)
	s.created = append(s.created, &cp)
	code.ID = cp.ID
	return nil
}

func TestAdminServiceGenerateRedeemCodesQuotaResetRequiresGroupID(t *testing.T) {
	svc := &adminServiceImpl{
		groupRepo:      groupRepoNoop{},
		redeemCodeRepo: &redeemRepoGenerateStub{},
	}

	_, err := svc.GenerateRedeemCodes(context.Background(), &GenerateRedeemCodesInput{
		Count:           1,
		Type:            RedeemTypeSubscriptionQuotaReset,
		QuotaResetScope: QuotaResetScopeDaily,
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "group_id is required")
}

func TestAdminServiceGenerateRedeemCodesQuotaResetRejectsInvalidScope(t *testing.T) {
	groupID := int64(3)
	svc := &adminServiceImpl{
		groupRepo: &subscriptionGroupRepoStub{
			group: &Group{ID: groupID, SubscriptionType: SubscriptionTypeSubscription},
		},
		redeemCodeRepo: &redeemRepoGenerateStub{},
	}

	_, err := svc.GenerateRedeemCodes(context.Background(), &GenerateRedeemCodesInput{
		Count:           1,
		Type:            RedeemTypeSubscriptionQuotaReset,
		GroupID:         &groupID,
		QuotaResetScope: "bad-scope",
	})

	require.ErrorIs(t, err, ErrInvalidQuotaResetScope)
}

func TestAdminServiceGenerateRedeemCodesQuotaResetPersistsScope(t *testing.T) {
	groupID := int64(9)
	redeemRepo := &redeemRepoGenerateStub{}
	svc := &adminServiceImpl{
		groupRepo: &subscriptionGroupRepoStub{
			group: &Group{ID: groupID, SubscriptionType: SubscriptionTypeSubscription},
		},
		redeemCodeRepo: redeemRepo,
	}

	codes, err := svc.GenerateRedeemCodes(context.Background(), &GenerateRedeemCodesInput{
		Count:           2,
		Type:            RedeemTypeSubscriptionQuotaReset,
		GroupID:         &groupID,
		QuotaResetScope: QuotaResetScopeDaily,
	})

	require.NoError(t, err)
	require.Len(t, codes, 2)
	require.Len(t, redeemRepo.created, 2)
	for _, code := range redeemRepo.created {
		require.Equal(t, RedeemTypeSubscriptionQuotaReset, code.Type)
		require.Equal(t, QuotaResetScopeDaily, code.QuotaResetScope)
		require.NotNil(t, code.GroupID)
		require.Equal(t, groupID, *code.GroupID)
		require.Equal(t, 0.0, code.Value, "额度刷新码不依赖 value")
	}
}
