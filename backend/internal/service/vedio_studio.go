package service

import (
	"slices"
	"strconv"
	"strings"
)

// These public classifications are shared by the plaza and the creation client.
// They describe verified editions, never provider routing IDs or service URLs.
type VedioEdition struct {
	Key            string `json:"key"`
	Badge          string `json:"badge"`
	Special        bool   `json:"special"`
	OfficialResult bool   `json:"official_result"`
	FaceReference  bool   `json:"face_reference,omitempty"`
}

type VedioPresentation struct {
	Vendor  string        `json:"vendor"`
	Series  string        `json:"series"`
	Edition *VedioEdition `json:"edition,omitempty"`
}

func VedioPresentationFor(model string) *VedioPresentation {
	if _, ok := FindVedioModel(model); !ok {
		return nil
	}
	p := &VedioPresentation{Vendor: "Other", Series: "Video"}
	for _, family := range [][3]string{{"seedance-", "字节跳动", "Seedance"}, {"seedream-", "字节跳动", "Seedream"}, {"wan-", "通义万相", "Wan"}, {"kling-", "可灵", "Kling"}, {"minimax-", "海螺", "MiniMax"}, {"happyhorse-", "HappyHorse", "HappyHorse"}, {"suno-", "Suno", "Suno"}} {
		if strings.HasPrefix(model, family[0]) {
			p.Vendor, p.Series = family[1], family[2]
			break
		}
	}
	if strings.HasPrefix(model, "seedance-2.5") {
		e := &VedioEdition{Key: "seedance25Full", Badge: "full", OfficialResult: true}
		switch {
		case model == "seedance-2.5-relay-value":
			e = &VedioEdition{Key: "seedance25RelaySpecial", Badge: "relaySpecial", Special: true}
		case model == "seedance-2.5-relay":
			e = &VedioEdition{Key: "seedance25Relay", Badge: "relay", OfficialResult: true, FaceReference: true}
		case strings.HasSuffix(model, "-value"):
			e = &VedioEdition{Key: "seedance25Special", Badge: "special", Special: true}
		}
		p.Edition = e
	} else if strings.HasPrefix(model, "seedance-2.0") {
		p.Edition = &VedioEdition{Key: "seedance20Full", Badge: "full", OfficialResult: true}
		if strings.HasSuffix(model, "-value") {
			p.Edition = &VedioEdition{Key: "seedance20Special", Badge: "special", Special: true}
		}
	}
	return p
}

type VedioCapabilities struct {
	Version          int                          `json:"version"`
	Protocol         string                       `json:"protocol"`
	SubmitEndpoint   string                       `json:"submit_endpoint"`
	TaskEndpoint     string                       `json:"task_endpoint"`
	QuoteEndpoint    string                       `json:"quote_endpoint"`
	MaterialEndpoint string                       `json:"material_endpoint"`
	InputModes       []string                     `json:"input_modes"`
	Constraints      []string                     `json:"constraints"`
	Materials        map[string]VedioMaterialSpec `json:"materials"`
	OutputsPerTask   int                          `json:"outputs_per_task"`
	ReturnsLastFrame bool                         `json:"returns_last_frame"`
}

// Existing upload limits; the server remains authoritative for public URL inputs.
type VedioMaterialSpec struct {
	MimeTypes       []string `json:"mime_types"`
	MaxBytes        int64    `json:"max_bytes"`
	MinSeconds      float64  `json:"min_seconds,omitempty"`
	MaxSeconds      float64  `json:"max_seconds,omitempty"`
	MinDimension    int      `json:"min_dimension,omitempty"`
	MaxDimension    int      `json:"max_dimension,omitempty"`
	MinAspectRatio  float64  `json:"min_aspect_ratio,omitempty"`
	MaxAspectRatio  float64  `json:"max_aspect_ratio,omitempty"`
	MinFPS          int      `json:"min_fps,omitempty"`
	MaxFPS          int      `json:"max_fps,omitempty"`
	MaxTotalSeconds float64  `json:"max_total_seconds,omitempty"`
}

func VedioCapabilitiesFor(model string) *VedioCapabilities {
	m, ok := FindVedioModel(model)
	if !ok {
		return nil
	}
	rules := VedioParameters(model)
	c := &VedioCapabilities{Version: 1, Protocol: "media-async", SubmitEndpoint: "/v1/videos", TaskEndpoint: "/v1/media/tasks/{id}", QuoteEndpoint: "/v1/media/quote", MaterialEndpoint: "/v1/media/materials", InputModes: []string{}, Constraints: []string{}, Materials: map[string]VedioMaterialSpec{}, OutputsPerTask: 1}
	if m.Kind == "audio" {
		c.SubmitEndpoint, c.OutputsPerTask = "/v1/music/generations", 2
		c.InputModes = []string{"description", "lyrics"}
		c.Constraints = []string{"music_prompt_exclusive", "lyrics_require_title_and_tags"}
	} else {
		if m.RequiredImage == "" {
			c.InputModes = append(c.InputModes, "text")
		}
		if m.Kind == "image" {
			c.SubmitEndpoint = "/v1/images/generations"
		}
	}
	for _, field := range vedioReferenceFields {
		_, exists := rules[field]
		if !exists {
			continue
		}
		mode := "reference"
		if field == "first_image" || field == "last_image" {
			mode = "frames"
		}
		if !slices.Contains(c.InputModes, mode) {
			c.InputModes = append(c.InputModes, mode)
		}
		kind := vedioReferenceKind(field)
		spec := VedioMaterialSpec{MimeTypes: []string{"image/png", "image/jpeg", "image/webp"}, MaxBytes: 30 << 20, MinDimension: 300, MaxDimension: 6000, MinAspectRatio: .4, MaxAspectRatio: 2.5}
		if kind == "video" {
			spec = VedioMaterialSpec{MimeTypes: []string{"video/mp4"}, MaxBytes: VedioMaterialMaxBytes, MinSeconds: 2, MaxSeconds: 15, MinFPS: 24, MaxFPS: 60}
		} else if kind == "audio" {
			spec = VedioMaterialSpec{MimeTypes: []string{"audio/wav"}, MaxBytes: 15 << 20, MinSeconds: 2, MaxSeconds: 15}
		}
		if strings.HasPrefix(model, "seedance-") && kind != "image" {
			spec.MaxTotalSeconds = 15
		}
		c.Materials[kind] = spec
	}
	if strings.HasPrefix(model, "seedance-") {
		c.Constraints = append(c.Constraints, "frames_exclusive_with_references", "reference_audio_requires_visual")
	}
	_, c.ReturnsLastFrame = rules["return_last_frame"]
	return c
}

func VedioPublicModel(m VedioModel) map[string]any {
	return map[string]any{"id": m.ID, "object": "model", "owned_by": PlatformVedio, "media_type": m.Kind, "parameters": VedioParameters(m.ID), "presentation": VedioPresentationFor(m.ID), "capabilities": VedioCapabilitiesFor(m.ID)}
}

func VedioVideoProfiles(model string) []VideoModelCapability {
	m, ok := FindVedioModel(model)
	if !ok || m.Kind != "video" {
		return []VideoModelCapability{}
	}
	rules := VedioParameters(model)
	p := VideoModelCapability{Model: model, Resolutions: []string{}, MinDuration: 1, MaxDuration: 600}
	for field, target := range map[string]*int{"reference_images": &p.MaxReferenceImages, "reference_videos": &p.MaxReferenceVideos, "reference_audios": &p.MaxReferenceAudios} {
		if r, ok := rules[field]; ok && r.Max != nil {
			*target = *r.Max
		}
	}
	_, p.SupportsFrames = rules["first_image"]
	if r, ok := rules["duration"]; ok {
		if r.Min != nil {
			p.MinDuration = *r.Min
		}
		if r.Max != nil {
			p.MaxDuration = *r.Max
		}
		if len(r.Enum) > 0 {
			values := make([]int, 0, len(r.Enum))
			for _, value := range r.Enum {
				if n, err := strconv.Atoi(value); err == nil {
					values = append(values, n)
				}
			}
			if len(values) > 0 {
				p.MinDuration, p.MaxDuration = slices.Min(values), slices.Max(values)
			}
		}
	}
	if r, ok := rules["resolution"]; ok {
		p.Resolutions = slices.Clone(r.Enum)
	}
	if model == "video-720p" {
		p.Resolutions = []string{"720p"}
	}
	return []VideoModelCapability{p}
}
