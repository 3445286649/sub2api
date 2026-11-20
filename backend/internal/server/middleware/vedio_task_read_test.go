package middleware

import "testing"

func TestVedioTaskPollingExemptionIsReadOnly(t *testing.T) {
	for _, path := range []string{"/v1/media/tasks/vedio_one", "/media/tasks/vedio_one", "/v1/music/tasks/vedio_one", "/v1/images/tasks/vedio_one", "/images/tasks/vedio_one", "/v1/videos/vedio_one"} {
		if !isVedioTaskRead("GET", path) {
			t.Errorf("paid task read blocked: %s", path)
		}
		for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
			if isVedioTaskRead(method, path) {
				t.Errorf("mutation bypassed billing: %s %s", method, path)
			}
		}
	}
	for _, path := range []string{"/v1/videos", "/v1/music/generations", "/v1/media/quote", "/v1/media/tasks/other", "/v1/chat/completions"} {
		if isVedioTaskRead("GET", path) {
			t.Errorf("unexpected billing exemption: %s", path)
		}
	}
}
