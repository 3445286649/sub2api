package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

var vedioUserParameters = strings.Fields("prompt gpt_description_prompt resolution duration aspect_ratio mv reference_images reference_videos reference_audios first_image last_image seed generate_audio audio multi_shot watermark return_last_frame omni_reference_task_type image_roles output_format draft camera_fixed make_instrumental tags title negative_tags metadata reference_mode audio_setting size tools")

// Model names exposed to clients stay independent of the provider's routing IDs.
type VedioModel struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Upstream      string `json:"-"`
	RequiredImage string `json:"-"`
}

var vedioModels = []VedioModel{
	{"seedance-2.5", "video", "sd_2.5_discount_v1", ""},
	{"seedance-2.5-fast", "video", "sd_2.5_flash_discount", ""},
	{"seedance-2.5-value", "video", "sd_2.5_special_v1", ""},
	{"seedance-2.5-fast-value", "video", "sd_2.5_flash_special", ""},
	{"seedance-2.5-relay", "video", "sd_2.5_ORelay", ""},
	{"seedance-2.5-relay-value", "video", "sd_2.5_ORelay_special", ""},
	{"seedance-2.0", "video", "sd_2.0_discount", ""},
	{"seedance-2.0-fast", "video", "sd_2.0_fast_discount", ""},
	{"seedance-2.0-mini", "video", "sd_2.0_mini_discount", ""},
	{"seedance-2.0-value", "video", "sd_2.0_special", ""},
	{"seedance-2.0-fast-value", "video", "sd_2.0_fast_special", ""},
	{"seedance-2.0-mini-value", "video", "sd_2.0_mini_special", ""},
	{"video-standard", "video", "videos_30_10_10_c3", ""},
	{"video-720p", "video", "videos_900_720p", ""},
	{"minimax-h3-1080p", "video", "MiniMax-H3_933_1080p", ""},
	{"minimax-h3-768p", "video", "MiniMax-H3-768p", ""},
	{"minimax-h3-768p-plus", "video", "MiniMax-H3-768p-c2", ""},
	{"happyhorse-1.1-text", "video", "hh-1.1-t2v-o", ""},
	{"happyhorse-1.1-image", "video", "hh-1.1-i2v-o", "first_image"},
	{"happyhorse-1.1-reference", "video", "hh-1.1-r2v-o", "reference_images"},
	{"wan-3.0-prime", "video", "wan3.0-prime-c2", ""},
	{"wan-3.0", "video", "wan3.0-video-c2", ""},
	{"wan-3.0-plus", "video", "wan3.0-video-c3", ""},
	{"wan-3.0-reference", "video", "wan3.0-video-r2v-c4", ""},
	{"kling-o3", "video", "KlingO3", ""},
	{"kling-v3-omni", "video", "kling-v3-omni", ""},
	{"seedream-5.0", "image", "seedream-5.0", ""},
	{"seedream-5.0-pro", "image", "seedream_5.0Pro", ""},
	{"suno-music", "audio", "suno_music", ""},
}

func VedioModels() []VedioModel { return slices.Clone(vedioModels) }

func FindVedioModel(id string) (VedioModel, bool) {
	for _, m := range vedioModels {
		if m.ID == id {
			return m, true
		}
	}
	return VedioModel{}, false
}

func validateVedioAccount(a *Account) error {
	if a.Platform != PlatformVedio {
		return nil
	}
	u, err := url.Parse(a.GetCredential("base_url"))
	if a.Type != AccountTypeAPIKey || strings.TrimSpace(a.GetCredential("api_key")) == "" || err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("Vedio requires API key credentials and a valid service base URL")
	}
	return nil
}

// Keep the provider's console-to-media routing inside its adapter.
func vedioServiceBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("invalid media service address")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	for _, suffix := range []string{"/v1", "/v2"} {
		u.Path = strings.TrimSuffix(u.Path, suffix)
	}
	switch strings.ToLower(u.Hostname()) {
	case "globalaiopc.com", "www.globalaiopc.com", "api.globalaiopc.com":
		if u.Path != "" && u.Path != "/kyyReactApiServer" {
			return "", fmt.Errorf("invalid media service path")
		}
		u.Scheme = "https"
		u.Host = "zcbservice.aizfw.cn"
		u.Path = "/kyyReactApiServer"
	case "zcbservice.aizfw.cn":
		if u.Path == "" {
			u.Path = "/kyyReactApiServer"
		}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

type VedioRequest struct {
	Model       string                     `json:"model"`
	Prompt      string                     `json:"prompt,omitempty"`
	Description string                     `json:"gpt_description_prompt,omitempty"`
	Resolution  string                     `json:"resolution,omitempty"`
	Duration    int                        `json:"duration,omitempty"`
	AspectRatio string                     `json:"aspect_ratio,omitempty"`
	Version     string                     `json:"mv,omitempty"`
	Body        map[string]json.RawMessage `json:"-"`
	materialIDs []string
}

func ParseVedioRequest(body []byte, kind string) (VedioRequest, VedioModel, error) {
	var r VedioRequest
	if len(body) > 256*1024 || json.Unmarshal(body, &r) != nil || json.Unmarshal(body, &r.Body) != nil || r.Body == nil {
		return r, VedioModel{}, fmt.Errorf("request must be a JSON object smaller than 256 KiB")
	}
	m, ok := FindVedioModel(r.Model)
	if !ok || kind != "" && m.Kind != kind {
		return r, m, fmt.Errorf("model is not supported by this endpoint")
	}
	// Only documented model parameters are accepted; connection and callback controls are server-owned.
	for field := range r.Body {
		if field != "model" && !slices.Contains(vedioUserParameters, field) {
			return r, m, fmt.Errorf("unsupported parameter %q", field)
		}
	}
	if err := validateVedioParameters(&r, m); err != nil {
		return r, m, err
	}
	if len(r.Prompt) > 32000 || len(r.Description) > 16000 {
		return r, m, fmt.Errorf("prompt is too long")
	}
	if m.Kind == "audio" {
		if !slices.Contains([]string{"chirp-hawk", "chirp-hawk-wild", "chirp-goose"}, r.Version) {
			return r, m, fmt.Errorf("mv must select a supported music version")
		}
		if (strings.TrimSpace(r.Prompt) == "") == (strings.TrimSpace(r.Description) == "") {
			return r, m, fmt.Errorf("provide either lyrics or a music description")
		}
		if r.Prompt != "" {
			for _, key := range []string{"tags", "title"} {
				var v string
				if json.Unmarshal(r.Body[key], &v) != nil || strings.TrimSpace(v) == "" {
					return r, m, fmt.Errorf("lyrics require tags and title")
				}
			}
		}
	} else if strings.TrimSpace(r.Prompt) == "" {
		return r, m, fmt.Errorf("prompt is required")
	}
	if m.Kind == "video" && (r.Duration < 1 || r.Duration > 600) {
		return r, m, fmt.Errorf("duration must be between 1 and 600 seconds")
	}
	if m.ID == "video-720p" && !slices.Contains([]int{5, 10, 15}, r.Duration) {
		return r, m, fmt.Errorf("this model supports 5, 10 or 15 seconds")
	}
	if r.AspectRatio != "" && !slices.Contains([]string{"16:9", "9:16", "1:1", "4:3", "3:4", "3:2", "2:3", "21:9", "4:5", "5:4", "9:21", "auto", "adaptive"}, r.AspectRatio) {
		return r, m, fmt.Errorf("unsupported aspect_ratio")
	}
	for _, field := range []string{"reference_images", "reference_videos", "reference_audios", "first_image", "last_image"} {
		raw, exists := r.Body[field]
		if !exists {
			if m.RequiredImage == field {
				return r, m, fmt.Errorf("%s is required", field)
			}
			continue
		}
		var urls []string
		if json.Unmarshal(raw, &urls) != nil {
			var single string
			if json.Unmarshal(raw, &single) != nil {
				return r, m, fmt.Errorf("%s must contain resource URLs", field)
			}
			urls = []string{single}
		}
		limit := 30
		if field == "first_image" || field == "last_image" {
			limit = 1
		}
		if m.ID == "video-720p" && field == "reference_images" {
			limit = 9
		}
		if len(urls) > limit || m.RequiredImage == field && len(urls) == 0 {
			return r, m, fmt.Errorf("invalid number of %s", field)
		}
		for _, u := range urls {
			if !isVedioResource(u) {
				return r, m, fmt.Errorf("%s requires public HTTP(S) URLs", field)
			}
		}
	}
	return r, m, nil
}
