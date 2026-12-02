package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageResponsesPreserveTeamAttribution(t *testing.T) {
	teamID := int64(7)
	record := &service.UsageLog{ID: 19, UserID: 42, APIKeyID: 63, TeamID: &teamID, TeamName: "Shared team"}
	for name, result := range map[string]any{
		"user":  UsageLogFromService(record),
		"admin": UsageLogFromServiceAdmin(record),
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(result)
			require.NoError(t, err)
			var out map[string]any
			require.NoError(t, json.Unmarshal(raw, &out))
			require.Equal(t, float64(teamID), out["team_id"])
			require.Equal(t, record.TeamName, out["team_name"])
			require.Equal(t, float64(record.UserID), out["user_id"])
			require.Equal(t, float64(record.APIKeyID), out["api_key_id"])
		})
	}
}
