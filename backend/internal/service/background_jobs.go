package service

import "os"

const disableBackgroundJobsEnv = "SUB2API_DISABLE_BACKGROUND_JOBS"

// BackgroundJobsDisabled reports whether this process must leave proactive
// maintenance and shared work queues to the production workers.
func BackgroundJobsDisabled() bool {
	return parseDebugEnvBool(os.Getenv(disableBackgroundJobsEnv))
}
