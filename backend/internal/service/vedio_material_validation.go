package service

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"

	_ "golang.org/x/image/webp"
)

// The first upload version intentionally accepts a documented subset of formats.
// Parse container metadata rather than trusting the filename or client MIME type.
func validateVedioMaterial(data []byte) (kind, mime string, duration float64, err error) {
	invalid := func() (string, string, float64, error) {
		return "", "", 0, fmt.Errorf("unsupported or invalid reference material")
	}
	detected := http.DetectContentType(data)
	switch detected {
	case "image/png", "image/jpeg", "image/webp":
		if len(data) > 30<<20 {
			return invalid()
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil {
			return invalid()
		}
		ratio := float64(cfg.Width) / float64(cfg.Height)
		if cfg.Width < 300 || cfg.Height < 300 || cfg.Width > 6000 || cfg.Height > 6000 || ratio < .4 || ratio > 2.5 {
			return invalid()
		}
		return "image", detected, 0, nil
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		if len(data) > 15<<20 || uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
			return invalid()
		}
		var rate, size uint32
		for offset := 12; offset+8 <= len(data); {
			n := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
			start := offset + 8
			if n > len(data)-start {
				return invalid()
			}
			switch string(data[offset : offset+4]) {
			case "fmt ":
				if rate != 0 || n < 16 || binary.LittleEndian.Uint16(data[start:start+2]) != 1 {
					return invalid()
				}
				rate = binary.LittleEndian.Uint32(data[start+8 : start+12])
				channels := uint32(binary.LittleEndian.Uint16(data[start+2 : start+4]))
				samples := binary.LittleEndian.Uint32(data[start+4 : start+8])
				align := uint32(binary.LittleEndian.Uint16(data[start+12 : start+14]))
				bits := uint32(binary.LittleEndian.Uint16(data[start+14 : start+16]))
				if channels < 1 || channels > 2 || samples < 8000 || samples > 192000 || (bits != 8 && bits != 16 && bits != 24 && bits != 32) || align != channels*bits/8 || rate != samples*align {
					return invalid()
				}
			case "data":
				if size != 0 {
					return invalid()
				}
				size = binary.LittleEndian.Uint32(data[offset+4 : offset+8])
			}
			offset = start + n + n%2
		}
		if rate == 0 || size == 0 {
			return invalid()
		}
		seconds := float64(size) / float64(rate)
		if seconds < 2 || seconds > 15 {
			return invalid()
		}
		return "audio", "audio/wav", seconds, nil
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		seconds, fps, e := vedioMP4Metadata(data)
		if e != nil || seconds < 2 || seconds > 15 || fps < 24 || fps > 60 {
			return invalid()
		}
		return "video", "video/mp4", seconds, nil
	}
	return invalid()
}

type vedioAtom struct {
	kind string
	data []byte
}

func vedioAtoms(data []byte) ([]vedioAtom, error) {
	result := []vedioAtom{}
	for len(data) > 0 {
		if len(data) < 8 {
			return nil, fmt.Errorf("truncated container")
		}
		size := uint64(binary.BigEndian.Uint32(data[:4]))
		header := uint64(8)
		if size == 1 {
			if len(data) < 16 {
				return nil, fmt.Errorf("invalid extended atom")
			}
			size = binary.BigEndian.Uint64(data[8:16])
			header = 16
		}
		if size == 0 {
			size = uint64(len(data))
		}
		if size < header || size > uint64(len(data)) {
			return nil, fmt.Errorf("invalid atom size")
		}
		result = append(result, vedioAtom{string(data[4:8]), data[header:size]})
		if len(result) > 10000 {
			return nil, fmt.Errorf("too many atoms")
		}
		data = data[size:]
	}
	return result, nil
}

func vedioMP4Metadata(data []byte) (float64, float64, error) {
	invalid := fmt.Errorf("video metadata unavailable")
	top, err := vedioAtoms(data)
	if err != nil {
		return 0, 0, err
	}
	hasMedia := false
	for _, atom := range top {
		if atom.kind == "moof" {
			return 0, 0, invalid
		}
		if atom.kind == "mdat" && len(atom.data) > 0 {
			hasMedia = true
		}
	}
	if !hasMedia {
		return 0, 0, invalid
	}
	for _, atom := range top {
		if atom.kind != "moov" {
			continue
		}
		tracks, e := vedioAtoms(atom.data)
		if e != nil {
			return 0, 0, e
		}
		for _, track := range tracks {
			if track.kind != "trak" {
				continue
			}
			parts, e := vedioAtoms(track.data)
			if e != nil {
				return 0, 0, e
			}
			for _, part := range parts {
				if part.kind != "mdia" {
					continue
				}
				media, e := vedioAtoms(part.data)
				if e != nil {
					return 0, 0, e
				}
				video := false
				seconds := float64(0)
				samples := uint64(0)
				for _, m := range media {
					switch m.kind {
					case "hdlr":
						if len(m.data) >= 12 && string(m.data[8:12]) == "vide" {
							video = true
						}
					case "mdhd":
						if len(m.data) < 20 {
							return 0, 0, invalid
						}
						var scale uint32
						var duration uint64
						switch m.data[0] {
						case 0:
							scale = binary.BigEndian.Uint32(m.data[12:16])
							duration = uint64(binary.BigEndian.Uint32(m.data[16:20]))
						case 1:
							if len(m.data) < 32 {
								return 0, 0, invalid
							}
							scale = binary.BigEndian.Uint32(m.data[20:24])
							duration = binary.BigEndian.Uint64(m.data[24:32])
						default:
							return 0, 0, invalid
						}
						if scale > 0 {
							seconds = float64(duration) / float64(scale)
						}
					case "minf":
						infos, e := vedioAtoms(m.data)
						if e != nil {
							return 0, 0, e
						}
						for _, info := range infos {
							if info.kind != "stbl" {
								continue
							}
							table, e := vedioAtoms(info.data)
							if e != nil {
								return 0, 0, e
							}
							for _, entry := range table {
								if entry.kind != "stts" {
									continue
								}
								if len(entry.data) < 8 {
									return 0, 0, invalid
								}
								count := int(binary.BigEndian.Uint32(entry.data[4:8]))
								if count > (len(entry.data)-8)/8 {
									return 0, 0, invalid
								}
								for i := 0; i < count; i++ {
									samples += uint64(binary.BigEndian.Uint32(entry.data[8+i*8 : 12+i*8]))
								}
							}
						}
					}
				}
				if video && seconds > 0 && samples > 0 && !math.IsInf(seconds, 0) {
					return seconds, float64(samples) / seconds, nil
				}
			}
		}
	}
	return 0, 0, invalid
}
