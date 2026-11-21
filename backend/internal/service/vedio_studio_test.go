package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVedioStudioCatalogReflectsAcceptedParameters(t *testing.T) {
	face := 0
	for _, model := range VedioModels() {
		rules := VedioParameters(model.ID)
		for field := range rules {
			require.Contains(t, vedioUserParameters, field)
		}
		require.NotContains(t, rules, "callback_url")
		require.NotContains(t, rules, "draft_task")
		meta := VedioPresentationFor(model.ID)
		if meta.Edition != nil && meta.Edition.FaceReference {
			face++
			require.Equal(t, "seedance-2.5-relay", model.ID)
		}
		data, err := json.Marshal(VedioPublicModel(model))
		require.NoError(t, err)
		if model.Upstream != model.ID {
			require.NotContains(t, string(data), model.Upstream+`"`)
		}
	}
	require.Equal(t, 1, face)
}

func TestVedioStudioRulesAndCapabilities(t *testing.T) {
	rules := VedioParameters("seedance-2.5")
	require.Equal(t, 3, *rules["reference_videos"].Max)
	*rules["reference_videos"].Max = 99
	require.Equal(t, 3, *VedioParameters("seedance-2.5")["reference_videos"].Max)
	require.True(t, VedioParameters("happyhorse-1.1-image")["first_image"].Required)
	c := VedioCapabilitiesFor("suno-music")
	require.Equal(t, 2, c.OutputsPerTask)
	require.Equal(t, []string{"description", "lyrics"}, c.InputModes)
	require.Empty(t, c.Materials)
	require.Equal(t, "/v1/images/generations", VedioCapabilitiesFor("seedream-5.0").SubmitEndpoint)
	require.Contains(t, VedioCapabilitiesFor("seedance-2.5").Constraints, "reference_audio_requires_visual")
	require.Nil(t, VedioCapabilitiesFor("unknown"))
	profiles := VedioVideoProfiles("video-720p")
	require.Equal(t, "video-720p", profiles[0].Model)
	require.Equal(t, 5, profiles[0].MinDuration)
	require.Equal(t, 15, profiles[0].MaxDuration)
	require.Equal(t, []string{"720p"}, profiles[0].Resolutions)
	for _, model := range VedioModels() {
		if model.Kind == "video" {
			require.NotEmpty(t, VedioVideoProfiles(model.ID)[0].Resolutions)
		}
	}
}
