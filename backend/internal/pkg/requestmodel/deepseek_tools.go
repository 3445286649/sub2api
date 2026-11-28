package requestmodel

// IsDeepSeekMediaRoute identifies model-free tool requests. Their handler validates
// all JSON/multipart fields before scheduling or billing.
func IsDeepSeekMediaRoute(path string) bool {
	switch path {
	case "/v1/tools/asr", "/v1/tools/tts", "/v1/tools/ocr", "/tools/asr", "/tools/tts", "/tools/ocr":
		return true
	default:
		return false
	}
}
