package middleware

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestVedioStudioReadOnlyRecoveryRoutes(t *testing.T) {
	for _, prefix := range []string{"", "/v1"} {
		require.True(t, isVedioTaskRead("GET", prefix+"/media/tasks"))
		require.True(t, isVedioTaskRead("POST", prefix+"/media/tasks/lookup"))
		require.True(t, isVedioTaskRead("GET", prefix+"/media/tasks/vedio_ours/results/vedio_ours-1/content"))
		require.False(t, isVedioTaskRead("POST", prefix+"/media/tasks"))
		require.False(t, isVedioTaskRead("POST", prefix+"/media/tasks/lookup-extra"))
		require.False(t, isVedioTaskRead("POST", prefix+"/videos"))
		require.False(t, isVedioTaskRead("POST", prefix+"/media/quote"))
	}
}
