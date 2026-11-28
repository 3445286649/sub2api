package service

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"strings"
	"unicode"

	"github.com/tidwall/gjson"
)

const (
	DeepSeekToolASR           DeepSeekTool = "asr"
	DeepSeekToolTTS           DeepSeekTool = "tts"
	DeepSeekToolOCR           DeepSeekTool = "ocr"
	DeepSeekASRFileLimit                   = 8 << 20
	DeepSeekOCRFileLimit                   = 100 << 20
	DeepSeekTTSBodyLimit                   = 64 << 10
	DeepSeekMultipartOverhead              = 64 << 10
)

var ErrDeepSeekMediaTooLarge = errors.New("DeepSeek tool payload exceeds size limit")

// DeepSeekToolUsage is the immutable unit-price receipt stored with a usage row.
type DeepSeekToolUsage struct {
	Tool           DeepSeekTool `json:"tool"`
	Quantity       int64        `json:"quantity"`
	Unit           string       `json:"unit"`
	PricePerUnit   float64      `json:"price_per_unit"`
	RateMultiplier float64      `json:"rate_multiplier"`
	DurationMS     int64        `json:"duration_ms,omitempty"`
}

func IsDeepSeekMediaTool(tool DeepSeekTool) bool {
	return tool == DeepSeekToolASR || tool == DeepSeekToolTTS || tool == DeepSeekToolOCR
}

func DeepSeekTTSCharacters(text string) int64 {
	var count int64
	for _, char := range text {
		count++
		if unicode.Is(unicode.Han, char) {
			count++
		}
	}
	return count
}

// ValidateDeepSeekMediaRequest validates the same bytes that will be forwarded.
// The returned quantity is a conservative reservation bound for uploads.
func ValidateDeepSeekMediaRequest(tool DeepSeekTool, contentType string, body []byte) (*DeepSeekToolUsage, error) {
	if tool == DeepSeekToolTTS {
		return validateDeepSeekTTS(contentType, body)
	}
	if tool != DeepSeekToolASR && tool != DeepSeekToolOCR {
		return nil, errors.New("unsupported DeepSeek media tool")
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, errors.New("multipart/form-data with a boundary is required")
	}
	limit := DeepSeekASRFileLimit
	if tool == DeepSeekToolOCR {
		limit = DeepSeekOCRFileLimit
	}
	if len(body) > limit+DeepSeekMultipartOverhead {
		return nil, ErrDeepSeekMediaTooLarge
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	seen := make(map[string]bool)
	usage := &DeepSeekToolUsage{Tool: tool, Unit: "seconds", Quantity: 120}
	if tool == DeepSeekToolOCR {
		usage.Unit = "pages"
		usage.Quantity = 1000
	}
	for {
		part, readErr := reader.NextPart()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, errors.New("invalid multipart body")
		}
		name := part.FormName()
		if seen[name] {
			return nil, fmt.Errorf("duplicate multipart field %q", name)
		}
		seen[name] = true
		switch name {
		case "file":
			if part.FileName() == "" {
				return nil, errors.New("file must include a filename")
			}
			if tool == DeepSeekToolASR {
				data, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
				if len(data) > limit {
					return nil, ErrDeepSeekMediaTooLarge
				}
				if err != nil || len(data) == 0 {
					return nil, errors.New("audio file must be between 1 byte and 8 MiB")
				}
				seconds, err := deepSeekAudioReservationSeconds(data)
				if err != nil {
					return nil, err
				}
				usage.Quantity = seconds
			} else {
				var prefix [512]byte
				n, err := io.ReadFull(part, prefix[:])
				if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
					return nil, errors.New("failed to read document")
				}
				if !deepSeekOCRFileHeader(prefix[:n]) {
					return nil, errors.New("unsupported document or image format")
				}
				rest, err := io.Copy(io.Discard, io.LimitReader(part, int64(limit-n)+1))
				if int64(n)+rest > int64(limit) {
					return nil, ErrDeepSeekMediaTooLarge
				}
				if err != nil {
					return nil, errors.New("failed to read document")
				}
			}
		case "purpose":
			if tool != DeepSeekToolOCR || part.FileName() != "" {
				return nil, errors.New("unexpected multipart field")
			}
			value, err := io.ReadAll(io.LimitReader(part, 64))
			if err != nil || (string(value) != "text_recognition" && string(value) != "rich_layout_recognition") {
				return nil, errors.New("purpose must be text_recognition or rich_layout_recognition")
			}
		default:
			return nil, fmt.Errorf("unexpected multipart field %q", name)
		}
	}
	if !seen["file"] || (tool == DeepSeekToolOCR && !seen["purpose"]) {
		return nil, errors.New("required multipart field is missing")
	}
	return usage, nil
}

func validateDeepSeekTTS(contentType string, body []byte) (*DeepSeekToolUsage, error) {
	if len(body) > DeepSeekTTSBodyLimit {
		return nil, ErrDeepSeekMediaTooLarge
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "application/json" || len(body) > DeepSeekTTSBodyLimit || !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, errors.New("TTS requires a JSON object no larger than 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	_, _ = decoder.Token()
	seen := make(map[string]bool)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, errors.New("invalid JSON object")
		}
		key := token.(string)
		if seen[key] {
			return nil, errors.New("duplicate JSON field: " + key)
		}
		seen[key] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		switch key {
		case "text", "voice_id", "format", "filter_markdown":
		default:
			return nil, fmt.Errorf("unexpected TTS field %q", key)
		}
	}
	text := gjson.GetBytes(body, "text")
	quantity := DeepSeekTTSCharacters(text.String())
	if text.Type != gjson.String || strings.TrimSpace(text.String()) == "" || quantity > 10000 {
		return nil, errors.New("text must contain 1 to 10000 billable characters")
	}
	if voice := gjson.GetBytes(body, "voice_id"); voice.Exists() && (voice.Type != gjson.String || (voice.String() != "stella" && voice.String() != "tide")) {
		return nil, errors.New("voice_id must be stella or tide")
	}
	if format := gjson.GetBytes(body, "format"); format.Exists() && (format.Type != gjson.String || (format.String() != "wav" && format.String() != "pcm")) {
		return nil, errors.New("format must be wav or pcm")
	}
	if filter := gjson.GetBytes(body, "filter_markdown"); filter.Exists() && filter.Type != gjson.True && filter.Type != gjson.False {
		return nil, errors.New("filter_markdown must be a boolean")
	}
	return &DeepSeekToolUsage{Tool: DeepSeekToolTTS, Quantity: quantity, Unit: "characters"}, nil
}

func deepSeekOCRFileHeader(data []byte) bool {
	for _, prefix := range []string{"%PDF-", "PK\x03\x04", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", "\x89PNG\r\n\x1a\n", "\xff\xd8\xff", "GIF87a", "GIF89a", "BM", "II\x2a\x00", "MM\x00\x2a"} {
		if bytes.HasPrefix(data, []byte(prefix)) {
			return true
		}
	}
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

func deepSeekAudioReservationSeconds(data []byte) (int64, error) {
	if bytes.HasPrefix(data, []byte("OggS")) && bytes.Contains(data[:min(len(data), 512)], []byte("OpusHead")) {
		return 120, nil
	}
	if len(data) < 44 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0, errors.New("audio must be 16-bit PCM WAV or Ogg Opus")
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if riffSize != math.MaxUint32 && uint64(riffSize)+8 != uint64(len(data)) {
		return 0, errors.New("WAV length does not match its header")
	}
	var byteRate, dataSize uint32
	var validFormat bool
	seen := make(map[string]bool)
	for offset := 12; offset+8 <= len(data); {
		kind := string(data[offset : offset+4])
		size := uint64(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		// Streaming WAV files use unknown RIFF/data lengths. Measure the actual
		// uploaded bytes, including audio produced by DeepSeek's own TTS API.
		if kind == "data" && size == math.MaxUint32 {
			size = uint64(len(data) - offset - 8)
		}
		end := uint64(offset) + 8 + size
		if end > uint64(len(data)) {
			return 0, errors.New("truncated WAV chunk")
		}
		chunk := data[offset+8 : int(end)]
		if (kind == "fmt " || kind == "data") && seen[kind] {
			return 0, errors.New("duplicate WAV audio chunk")
		}
		seen[kind] = true
		switch kind {
		case "fmt ":
			if len(chunk) < 16 {
				return 0, errors.New("invalid WAV format")
			}
			channels := binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate := binary.LittleEndian.Uint32(chunk[4:8])
			byteRate = binary.LittleEndian.Uint32(chunk[8:12])
			allowedRate := sampleRate == 8000 || sampleRate == 16000 || sampleRate == 22050 || sampleRate == 24000 || sampleRate == 32000 || sampleRate == 44100 || sampleRate == 48000
			validFormat = binary.LittleEndian.Uint16(chunk[:2]) == 1 && (channels == 1 || channels == 2) && binary.LittleEndian.Uint16(chunk[14:16]) == 16 && allowedRate && byteRate == sampleRate*uint32(channels)*2 && binary.LittleEndian.Uint16(chunk[12:14]) == channels*2
		case "data":
			dataSize = uint32(size)
		}
		offset = int(end + size%2)
	}
	if !validFormat || dataSize == 0 || byteRate == 0 || float64(dataSize)/float64(byteRate) > 120 {
		return 0, errors.New("WAV must contain 16-bit PCM audio no longer than 120 seconds")
	}
	return int64(math.Ceil(float64(dataSize) / float64(byteRate))), nil
}
