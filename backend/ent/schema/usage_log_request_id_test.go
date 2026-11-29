package schema_test

import (
	"strings"
	"testing"

	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/ent/usagelog"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRequestIDBillingWidth(t *testing.T) {
	const prefix = "deepseek_tool:tts:"
	for _, size := range []int{64, 65, 255} {
		require.NoError(t, usagelog.RequestIDValidator(prefix+strings.Repeat("a", size-len(prefix))))
	}
	require.Error(t, usagelog.RequestIDValidator(strings.Repeat("a", 256)))
}
