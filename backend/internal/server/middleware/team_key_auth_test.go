package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type teamAuthRepository struct {
	service.TeamRepository
	teamStatus, memberStatus string
	teamErr, memberErr       error
}

func (r teamAuthRepository) GetTeamByID(context.Context, int64) (*service.Team, error) {
	return &service.Team{ID: 1, Status: r.teamStatus}, r.teamErr
}

func (r teamAuthRepository) GetMember(context.Context, int64, int64) (*service.TeamMember, error) {
	return &service.TeamMember{Status: r.memberStatus}, r.memberErr
}

func TestTeamKeyAuthenticationRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name string
		repo teamAuthRepository
		want int
	}{
		{"removed member", teamAuthRepository{teamStatus: "active", memberErr: fmt.Errorf("lookup: %w", service.ErrTeamNotMember)}, 401},
		{"inactive member", teamAuthRepository{teamStatus: "active", memberStatus: "disabled"}, 401},
		{"dissolved team", teamAuthRepository{teamErr: fmt.Errorf("lookup: %w", service.ErrTeamNotFound)}, 401},
		{"inactive team", teamAuthRepository{teamStatus: "disabled", memberStatus: "active"}, 401},
		{"team database failure", teamAuthRepository{teamErr: errors.New("database unavailable")}, 503},
		{"member database failure", teamAuthRepository{teamStatus: "active", memberErr: errors.New("database unavailable")}, 503},
	} {
		for _, google := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/google=%t", tc.name, google), func(t *testing.T) {
				teamID := int64(1)
				repo := fakeAPIKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) {
					return &service.APIKey{ID: 2, UserID: 3, TeamID: &teamID, Status: service.StatusAPIKeyDisabled}, nil
				}}
				cfg := &config.Config{RunMode: config.RunModeSimple}
				svc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
				svc.SetTeamDependencies(tc.repo, nil)
				mw := apiKeyAuthWithSubscription(svc, nil, cfg)
				if google {
					mw = APIKeyAuthGoogle(svc, cfg)
				}
				r := gin.New()
				r.Use(mw)
				called := false
				r.GET("/models", func(c *gin.Context) { called = true; c.Status(http.StatusOK) })
				w := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/models", nil)
				req.Header.Set("Authorization", "Bearer stk_"+strings.Repeat("a", 64))
				r.ServeHTTP(w, req)
				require.Equal(t, tc.want, w.Code)
				require.False(t, called)
				if tc.want == 503 {
					require.Contains(t, w.Body.String(), "temporarily unavailable")
					require.NotContains(t, w.Body.String(), "database unavailable")
				}
				if tc.want == 401 {
					if google {
						require.Contains(t, w.Body.String(), "UNAUTHENTICATED")
					} else {
						require.Contains(t, w.Body.String(), "INVALID_API_KEY")
					}
				}
			})
		}
	}
}
