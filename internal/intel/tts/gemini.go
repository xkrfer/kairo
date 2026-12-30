package tts

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"mime"
)

var ErrAudioFormat = errors.New("unsupported speech audio format")

// Gemini usually returns mono signed PCM16LE. Read the advertised rate and
// handle proxies that return a WAV container rather than raw samples.
func geminiEvent(data []byte, out *audioStream) error {
	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData struct {
						MimeType string
						Data     []byte
					}
				}
			}
		}
	}
	if json.Unmarshal(data, &result) != nil {
		return errProvider
	}
	if len(result.Candidates) == 0 { // usage-only event
		return nil
	}
	for _, part := range result.Candidates[0].Content.Parts {
		in := part.InlineData
		if len(in.Data) == 0 {
			continue
		}
		samples, hz, err := geminiPCM(in.Data, in.MimeType)
		if err != nil {
			return err
		}
		if err := out.write(samples, hz); err != nil {
			return err
		}
	}
	return nil
}

func geminiPCM(data []byte, contentType string) ([]byte, int, error) {
	if bytes.HasPrefix(data, []byte("RIFF")) {
		return unpackWAV(data)
	}
	if contentType == "" {
		return data, 24000, nil
	}
	kind, params, err := mime.ParseMediaType(contentType)
	if err != nil || !isPCM(kind) {
		return nil, 0, ErrAudioFormat
	}
	rate, err := pcmRate(params, 24000)
	return data, rate, err
}

// Walk the chunks rather than assuming a 44-byte header. Metadata can also
// follow the audio, and playing those bytes as samples produces loud clicks.
func unpackWAV(data []byte) ([]byte, int, error) {
	if len(data) < 12 || string(data[8:12]) != "WAVE" {
		return nil, 0, ErrAudioFormat
	}
	le := binary.LittleEndian
	rate := 0
	for rest := data[12:]; len(rest) >= 8; {
		size := int(le.Uint32(rest[4:8]))
		if size > len(rest)-8 {
			return nil, 0, ErrAudioFormat
		}
		chunk := rest[8 : 8+size]
		switch string(rest[:4]) {
		case "fmt ":
			if size < 16 || le.Uint16(chunk) != 1 || le.Uint16(chunk[2:]) != 1 || le.Uint16(chunk[14:]) != 16 {
				return nil, 0, ErrAudioFormat
			}
			rate = int(le.Uint32(chunk[4:]))
		case "data":
			if rate < 8000 || rate > 192000 || size%2 != 0 {
				return nil, 0, ErrAudioFormat
			}
			return chunk, rate, nil
		}
		next := 8 + size + size%2
		if next > len(rest) {
			break
		}
		rest = rest[next:]
	}
	return nil, 0, ErrAudioFormat
}

// Apply the 15 ms raised cosine only at utterance boundaries.
func fadePCM(pcm []byte, n int, tail bool) {
	le := binary.LittleEndian
	for i := 0; i < n; i++ {
		gain := 0.5 - 0.5*math.Cos(math.Pi*float64(i)/float64(n))
		offset := 2 * i
		if tail {
			offset = len(pcm) - 2 - offset
		}
		sample := int16(le.Uint16(pcm[offset:]))
		le.PutUint16(pcm[offset:], uint16(int16(math.Round(float64(sample)*gain))))
	}
}
