package handler

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type monitorRateScope struct {
	fail   bool
	userID int64
}

func (s *monitorRateScope) GetAvailableGroups(_ context.Context, id int64) ([]service.Group, error) {
	s.userID = id
	if s.fail {
		return nil, errors.New("unavailable")
	}
	return []service.Group{{ID: 1, RateMultiplier: 0}, {ID: 3, RateMultiplier: 0.8}}, nil
}
func TestChannelMonitorRatesRespectUserScope(t *testing.T) {
	scope := &monitorRateScope{}
	h := &ChannelMonitorUserHandler{apiKeyService: scope}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/channel-monitors", nil)
	require.Nil(t, h.visibleGroupRates(c))
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	rates := h.visibleGroupRates(c)
	require.Equal(t, int64(42), scope.userID)
	require.Equal(t, map[int64]float64{1: 0, 3: 0.8}, rates)
	require.NotContains(t, rates, int64(2))
	scope.fail = true
	require.Nil(t, h.visibleGroupRates(c))
}
