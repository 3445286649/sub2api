//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUpdateSettingsIntegratedFeatureSwitches(t *testing.T) {
	// Deliberately use non-default values so a partial save cannot silently reset
	// a switch that came from another independently developed feature branch.
	stored := map[string]string{
		service.SettingKeyRegistrationIPLimitEnabled:         "true",
		service.SettingKeyRegistrationEmailAliasBlockEnabled: "false",
		service.SettingKeyLoginRateLimitEnabled:              "false",
		service.SettingKeyBalanceForecastNotifyEnabled:       "true",
	}
	for _, changedKey := range []string{"site_name", service.SettingKeyRegistrationIPLimitEnabled,
		service.SettingKeyRegistrationEmailAliasBlockEnabled, service.SettingKeyLoginRateLimitEnabled,
		service.SettingKeyBalanceForecastNotifyEnabled} {
		t.Run(changedKey, func(t *testing.T) {
			initial := make(map[string]string, len(stored))
			for key, value := range stored {
				initial[key] = value
			}
			h, repo := newStepUpSwitchTestHandler(t, initial)
			payload := map[string]any{"site_name": "Integrated Gateway"}
			if changedKey != "site_name" {
				payload = map[string]any{changedKey: stored[changedKey] != "true"}
			}
			response := doUpdateSettings(t, h, payload, nil)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var body struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			for key, value := range stored {
				want := value == "true"
				if key == changedKey {
					want = !want
				}
				require.Equal(t, strconv.FormatBool(want), repo.values[key], key)
				require.Equal(t, want, body.Data[key], key)
			}
		})
	}
}
