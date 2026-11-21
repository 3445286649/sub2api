package service

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

//go:embed vedio_parameters.json
var vedioParameterJSON []byte

type VedioParameter struct {
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Min      *int     `json:"min,omitempty"`
	Max      *int     `json:"max,omitempty"`
	Enum     []string `json:"enum,omitempty"`
	Default  string   `json:"default,omitempty"`
}

var vedioParameters = func() map[string]map[string]VedioParameter {
	var result map[string]map[string]VedioParameter
	if err := json.Unmarshal(vedioParameterJSON, &result); err != nil {
		panic(err)
	}
	for model, rules := range result {
		for field, rule := range rules {
			if !slices.Contains(vedioUserParameters, field) {
				delete(rules, field)
				continue
			}
			if strings.HasPrefix(model, "seedance-") && (field == "reference_videos" || field == "reference_audios") {
				n := 3
				rule.Max = &n
			}
			if model == "video-720p" && field == "duration" {
				rule.Enum = []string{"5", "10", "15"}
			}
			if m, ok := FindVedioModel(model); ok && m.RequiredImage == field {
				n := 1
				rule.Min, rule.Required = &n, true
			}
			rules[field] = rule
		}
	}
	return result
}()

func VedioParameters(model string) map[string]VedioParameter {
	result := make(map[string]VedioParameter, len(vedioParameters[model]))
	for field, rule := range vedioParameters[model] {
		rule.Enum = slices.Clone(rule.Enum)
		if rule.Min != nil {
			n := *rule.Min
			rule.Min = &n
		}
		if rule.Max != nil {
			n := *rule.Max
			rule.Max = &n
		}
		result[field] = rule
	}
	return result
}

func validateVedioParameters(r *VedioRequest, m VedioModel) error {
	rules := vedioParameters[m.ID]
	for field, raw := range r.Body {
		if field == "model" {
			continue
		}
		rule, ok := rules[field]
		if !ok {
			return fmt.Errorf("parameter %s is not supported by this model", field)
		}
		if string(raw) == "null" {
			return fmt.Errorf("%s cannot be null", field)
		}
		var text string
		switch rule.Type {
		case "string":
			if json.Unmarshal(raw, &text) != nil {
				return fmt.Errorf("%s must be a string", field)
			}
			if len(rule.Enum) > 0 && !slices.Contains(rule.Enum, text) {
				return fmt.Errorf("unsupported %s", field)
			}
			if rule.Min != nil && utf8.RuneCountInString(text) < *rule.Min || rule.Max != nil && utf8.RuneCountInString(text) > *rule.Max {
				return fmt.Errorf("%s is outside this model's range", field)
			}
		case "integer", "number":
			var n float64
			if json.Unmarshal(raw, &n) != nil {
				return fmt.Errorf("%s must be a number", field)
			}
			if rule.Type == "integer" && n != float64(int64(n)) {
				return fmt.Errorf("%s must be an integer", field)
			}
			if rule.Min != nil && n < float64(*rule.Min) || rule.Max != nil && n > float64(*rule.Max) {
				return fmt.Errorf("%s is outside this model's range", field)
			}
			if len(rule.Enum) > 0 && !slices.Contains(rule.Enum, strconv.FormatFloat(n, 'f', -1, 64)) {
				return fmt.Errorf("unsupported %s", field)
			}
		case "boolean":
			var b bool
			if json.Unmarshal(raw, &b) != nil {
				return fmt.Errorf("%s must be boolean", field)
			}
		case "object":
			var object map[string]json.RawMessage
			if json.Unmarshal(raw, &object) != nil || object == nil {
				return fmt.Errorf("%s must be an object", field)
			}
		case "array":
			var values []json.RawMessage
			if json.Unmarshal(raw, &values) != nil || values == nil {
				return fmt.Errorf("%s must be an array", field)
			}
		case "image[]", "video[]", "audio[]":
			var refs []string
			if json.Unmarshal(raw, &refs) != nil {
				if field != "first_image" && field != "last_image" || json.Unmarshal(raw, &text) != nil {
					return fmt.Errorf("%s must be a resource array", field)
				}
				refs = []string{text}
			}
			if rule.Min != nil && len(refs) < *rule.Min || rule.Max != nil && len(refs) > *rule.Max {
				return fmt.Errorf("invalid number of %s", field)
			}
			for _, ref := range refs {
				if !isVedioResource(ref) {
					return fmt.Errorf("%s requires public resource URLs", field)
				}
			}
		default:
			return fmt.Errorf("unsupported parameter type")
		}
	}
	for field, rule := range rules {
		if _, ok := r.Body[field]; ok {
			continue
		}
		if rule.Default != "" {
			var value any = rule.Default
			if rule.Type == "integer" {
				n, err := strconv.Atoi(rule.Default)
				if err != nil {
					continue
				}
				value = n
			}
			r.Body[field], _ = json.Marshal(value)
		} else if rule.Required {
			return fmt.Errorf("%s is required", field)
		}
	}
	encoded, _ := json.Marshal(r.Body)
	if json.Unmarshal(encoded, r) != nil {
		return fmt.Errorf("invalid model parameters")
	}
	// Prompt references must be backed by visual material for Seedance audio input.
	if strings.HasPrefix(m.ID, "seedance-") {
		var audios, videos, images []string
		_ = json.Unmarshal(r.Body["reference_audios"], &audios)
		_ = json.Unmarshal(r.Body["reference_videos"], &videos)
		_ = json.Unmarshal(r.Body["reference_images"], &images)
		if len(audios) > 0 && len(videos)+len(images) == 0 {
			return fmt.Errorf("audio references require visual reference material")
		}
		if len(images)+len(videos)+len(audios) > 0 && (r.Body["first_image"] != nil || r.Body["last_image"] != nil) {
			return fmt.Errorf("frame inputs cannot be mixed with reference materials")
		}
	}
	return nil
}
