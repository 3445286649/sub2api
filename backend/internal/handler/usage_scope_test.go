package handler

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

type usageScopeSettings struct{ service.SettingRepository }

func (usageScopeSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{"teams_enabled": "true"}, nil
}

type usageScopeTeamRepo struct {
	service.TeamRepository
	role, status string
}

func (r usageScopeTeamRepo) GetTeamByID(context.Context, int64) (*service.Team, error) {
	return &service.Team{ID: 7, Status: "active"}, nil
}
func (r usageScopeTeamRepo) GetMember(context.Context, int64, int64) (*service.TeamMember, error) {
	return &service.TeamMember{Role: r.role, Status: r.status}, nil
}

func TestUsageReportingScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, query, role, status string
		http                      int
		user                      int64
		payer                     string
	}{
		{"my all", "", "member", "active", 200, 42, "all"},
		{"my team history", "?team_id=7", "member", "removed", 200, 42, "team"},
		{"member cannot widen", "?view=team&team_id=7", "member", "active", 200, 42, "team"},
		{"member cannot impersonate", "?view=team&team_id=7&user_id=99", "member", "active", 403, 0, ""},
		{"owner team", "?view=team&team_id=7", "owner", "active", 200, 0, "team"},
		{"admin one member", "?view=team&team_id=7&user_id=99", "admin", "active", 200, 99, "team"},
		{"removed admin", "?view=team&team_id=7", "admin", "removed", 403, 0, ""},
		{"invalid payer", "?payer=wrong", "member", "active", 400, 0, ""},
		{"conflicting payer", "?payer=personal&team_id=7", "member", "active", 400, 0, ""},
		{"no team", "?view=team", "owner", "active", 403, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &userUsageRepoCapture{}
			h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil, nil)
			h.teamService = service.NewTeamService(usageScopeTeamRepo{role: tc.role, status: tc.status}, nil, nil, service.NewSettingService(usageScopeSettings{}, &config.Config{}))
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42}) })
			router.GET("/usage", h.List)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", "/usage"+tc.query, nil))
			require.Equal(t, tc.http, w.Code, w.Body.String())
			if tc.http == 200 {
				require.Equal(t, tc.user, repo.listFilters.UserID)
				require.Equal(t, tc.payer, repo.listFilters.Payer)
			}
		})
	}
}
func TestTeamUsageProjectionDoesNotExposePrivateState(t *testing.T) {
	team := int64(7)
	item := &dto.UsageLog{TeamID: &team, User: &dto.User{ID: 42, Email: "member@example.invalid", Balance: 100, TotalRecharged: 200}, APIKey: &dto.APIKey{ID: 9, Key: "secret", Name: "team key"}}
	redactTeamUsageAssociations(item)
	require.Zero(t, item.User.Balance)
	require.Zero(t, item.User.TotalRecharged)
	require.Empty(t, item.APIKey.Key)
	require.Equal(t, "member@example.invalid", item.User.Email)
	require.Equal(t, "team key", item.APIKey.Name)
}
