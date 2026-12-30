package tts

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

type pcmFormat struct {
	rate     int
	channels int
	bitDepth int
}

func isPCM(kind string) bool {
	return kind == "audio/pcm" || kind == "audio/l16" || kind == "audio/raw" || kind == "audio/x-pcm"
}

func parseChannels(raw string) (int, error) {
	ch, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || ch < 1 || ch > 2 {
		return 0, ErrAudioFormat
	}
	return ch, nil
}

func parseSampleRate(raw string) (int, error) {
	rate, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || rate < 8000 || rate > 192000 {
		return 0, ErrAudioFormat
	}
	return rate, nil
}

func parseBitDepth(raw string) (int, error) {
	bits, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || bits != 16 {
		return 0, ErrAudioFormat
	}
	return bits, nil
}

func pcmRate(params map[string]string, fallback int) (int, error) {
	f, err := contentTypePCMFormat(params, pcmFormat{rate: fallback, channels: 1})
	if err != nil || f.channels != 1 {
		return 0, ErrAudioFormat
	}
	return f.rate, nil
}

func contentTypePCMFormat(params map[string]string, cur pcmFormat) (pcmFormat, error) {
	if raw := params["channels"]; raw != "" {
		ch, err := parseChannels(raw)
		if err != nil {
			return pcmFormat{}, err
		}
		cur.channels = ch
	}
	if hz, ok := params["rate"]; ok {
		rate, err := parseSampleRate(hz)
		if err != nil {
			return pcmFormat{}, err
		}
		cur.rate = rate
	}
	if cur.rate == 0 {
		cur.rate = 24000
	}
	if cur.channels == 0 {
		cur.channels = 1
	}
	return cur, nil
}

func headerPCMFormat(header http.Header, cur pcmFormat) (pcmFormat, error) {
	if header == nil {
		return cur, nil
	}
	for _, key := range []string{"X-Audio-Channels", "X-Channels", "Audio-Channels"} {
		if raw := strings.TrimSpace(header.Get(key)); raw != "" {
			ch, err := parseChannels(raw)
			if err != nil {
				return pcmFormat{}, err
			}
			cur.channels = ch
			break
		}
	}
	for _, key := range []string{"X-Audio-Sample-Rate", "X-Sample-Rate", "Audio-Sample-Rate", "Sample-Rate"} {
		if raw := strings.TrimSpace(header.Get(key)); raw != "" {
			rate, err := parseSampleRate(raw)
			if err != nil {
				return pcmFormat{}, err
			}
			cur.rate = rate
			break
		}
	}
	for _, key := range []string{"X-Audio-Bit-Depth", "X-Bit-Depth", "Audio-Bit-Depth"} {
		if raw := strings.TrimSpace(header.Get(key)); raw != "" {
			bits, err := parseBitDepth(raw)
			if err != nil {
				return pcmFormat{}, err
			}
			cur.bitDepth = bits
			break
		}
	}
	return cur, nil
}

func encodedFile(first []byte) bool {
	if len(first) < 4 {
		return false
	}
	switch string(first[:4]) {
	case "RIFF", "OggS", "fLaC":
		return true
	}
	return string(first[:3]) == "ID3"
}

// Start with 80 ms, then emit 60 ms blocks so a real-time source can keep
// up. Hold the Gemini tail until EOF so it can fade exactly once.
type audioStream struct {
	emit      func(Audio) error
	buf       []byte
	stereoRem []byte
	rate      int
	started   bool
	fade      bool
}

func (s *audioStream) writePCM(data []byte, rate, channels int) error {
	if len(data) == 0 {
		return nil
	}
	if channels == 2 && rate > 0 {
		// Downmix interleaved stereo PCM16LE (4 bytes/frame) to mono (2 bytes/frame),
		// preserving any partial frame bytes across network chunk boundaries.
		src := data
		if len(s.stereoRem) > 0 {
			src = make([]byte, len(s.stereoRem)+len(data))
			copy(src, s.stereoRem)
			copy(src[len(s.stereoRem):], data)
			s.stereoRem = s.stereoRem[:0]
		}
		full := len(src) &^ 3
		if rem := len(src) - full; rem > 0 {
			s.stereoRem = append(s.stereoRem[:0], src[full:]...)
		}
		if full == 0 {
			return nil
		}
		frames := full / 4
		mono := make([]byte, frames*2)
		le := binary.LittleEndian
		for i := 0; i < frames; i++ {
			l := int32(int16(le.Uint16(src[i*4:])))
			r := int32(int16(le.Uint16(src[i*4+2:])))
			le.PutUint16(mono[i*2:], uint16(int16((l+r)/2)))
		}
		return s.write(mono, rate)
	}
	return s.write(data, rate)
}

func (s *audioStream) write(data []byte, rate int) error {
	if len(data) == 0 {
		return nil
	}
	if (s.started || len(s.buf) > 0) && rate != s.rate {
		return ErrAudioFormat
	}
	s.rate = rate
	s.buf = append(s.buf, data...)
	if rate == 0 {
		return nil
	}
	tail := 0
	if s.fade {
		tail = rate * 15 / 1000
	}
	for {
		frames := rate * 60 / 1000
		if !s.started {
			frames = rate * 80 / 1000
		}
		if len(s.buf) < 2*(frames+tail) {
			return nil
		}
		if !s.started {
			fadePCM(s.buf, tail, false)
		}
		n := frames * 2
		if err := s.emit(Audio{Data: s.buf[:n:n], Rate: rate}); err != nil {
			return err
		}
		s.started = true
		s.buf = s.buf[n:]
	}
}

func (s *audioStream) finish() error {
	if len(s.stereoRem) != 0 {
		return ErrAudioFormat
	}
	if len(s.buf) == 0 {
		if !s.started {
			return errProvider
		}
		return nil
	}
	if s.rate != 0 && len(s.buf)%2 != 0 {
		return ErrAudioFormat
	}
	if s.fade {
		n := s.rate * 15 / 1000
		if !s.started {
			n = min(n, len(s.buf)/4)
			fadePCM(s.buf, n, false)
		}
		fadePCM(s.buf, n, true)
	}
	return s.emit(Audio{Data: s.buf, Rate: s.rate})
}

func readAudio(body io.Reader, contentType, provider string, legacy bool, emit func(Audio) error) error {
	var header http.Header
	if contentType != "" {
		header = http.Header{"Content-Type": []string{contentType}}
	}
	return readAudioHeaders(body, header, provider, legacy, emit)
}

func readAudioHeaders(body io.Reader, header http.Header, provider string, legacy bool, emit func(Audio) error) error {
	limit := &io.LimitedReader{R: body, N: maxResponse + 1}
	r := bufio.NewReader(limit)
	contentType := ""
	if header != nil {
		contentType = header.Get("Content-Type")
	}
	kind, params, _ := mime.ParseMediaType(contentType)
	first, _ := r.Peek(6)
	sse := kind == "text/event-stream" || bytes.HasPrefix(first, []byte("data:")) || bytes.HasPrefix(first, []byte("event:"))
	format := pcmFormat{channels: 1}
	if (provider == OpenAI || provider == Volc || provider == MOSS) && !legacy {
		format.rate = 24000
	}
	var err error
	if format.rate > 0 || isPCM(kind) {
		format, err = headerPCMFormat(header, format)
		if err != nil {
			return err
		}
	}
	if isPCM(kind) {
		format, err = contentTypePCMFormat(params, format)
		if err != nil {
			return err
		}
	}
	out := &audioStream{emit: emit, fade: provider == Gemini}
	switch {
	case sse || provider == Volc || kind == "application/x-ndjson":
		err = readEvents(r, func(data []byte) error {
			return readEvent(data, provider, &format, out)
		})
	case provider == Gemini || kind == "application/json":
		var data []byte
		data, err = io.ReadAll(r)
		if err == nil && limit.N > 0 {
			err = readEvent(data, provider, &format, out)
		}
	case format.rate == 0 || (strings.HasPrefix(kind, "audio/") && !isPCM(kind)) || encodedFile(first):
		// Proxies can ignore response_format and still send a complete file.
		out.buf, err = io.ReadAll(r)
	case kind != "" && kind != "application/octet-stream" && kind != "binary/octet-stream" && !isPCM(kind):
		return ErrAudioFormat
	default:
		buf := make([]byte, 16<<10)
		for {
			n, readErr := r.Read(buf)
			if limit.N == 0 {
				return errProvider
			}
			if err := out.writePCM(buf[:n], format.rate, format.channels); err != nil {
				return err
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return errProvider
			}
		}
	}
	if err != nil {
		return err
	}
	if limit.N == 0 {
		return errProvider
	}
	return out.finish()
}

// Accept standard SSE (including multiline data), and Volc's JSON lines
// with or without a data: prefix and no separating blank line.
func readEvents(r io.Reader, consume func([]byte) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), maxResponse)
	var event []byte
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			if len(event) > 0 {
				return errProvider
			}
			continue
		}
		if line[0] == ':' || bytes.HasPrefix(line, []byte("id:")) || bytes.HasPrefix(line, []byte("retry:")) {
			continue
		}
		if bytes.HasPrefix(line, []byte("event:")) {
			evType := strings.TrimSpace(string(line[6:]))
			if evType == "error" || strings.HasSuffix(evType, ".error") || evType == "speech.failed" {
				return errProvider
			}
			continue
		}
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if bytes.Equal(line, []byte("[DONE]")) && len(event) == 0 {
			return nil
		}
		if len(event) > 0 {
			event = append(event, '\n')
		}
		event = append(event, line...)
		if len(event) == 0 || event[len(event)-1] != '}' || !json.Valid(event) {
			continue
		}
		if err := consume(event); err != nil {
			return err
		}
		event = event[:0]
	}
	if scanner.Err() != nil || len(event) > 0 {
		return errProvider
	}
	return nil
}

func decodeBase64Field(raw json.RawMessage) ([]byte, bool, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, false, nil
	}
	if raw[0] == '"' {
		var decoded []byte
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, true, errProvider
		}
		return decoded, true, nil
	}
	return nil, false, errProvider
}

func readEvent(data []byte, provider string, format *pcmFormat, out *audioStream) error {
	var e struct {
		Code       int             `json:"code"`
		Type       string          `json:"type"`
		Error      json.RawMessage `json:"error"`
		Audio      json.RawMessage `json:"audio"`
		Delta      json.RawMessage `json:"delta"`
		Data       json.RawMessage `json:"data"`
		SampleRate int             `json:"sample_rate"`
		Channels   int             `json:"channels"`
		BitDepth   int             `json:"bit_depth"`
		Choices    []struct {
			Delta struct {
				Audio struct {
					Data json.RawMessage `json:"data"`
				} `json:"audio"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &e) != nil ||
		(len(e.Error) > 0 && string(e.Error) != "null") ||
		e.Type == "error" || strings.HasSuffix(e.Type, ".error") || e.Type == "speech.failed" ||
		(e.Code != 0 && e.Code != 20000000) {
		return errProvider
	}
	if provider == Gemini {
		return geminiEvent(data, out)
	}
	// Persist stream-level PCM metadata (e.g. MOSS speech.created) for all subsequent delta chunks.
	if e.SampleRate != 0 {
		if e.SampleRate < 8000 || e.SampleRate > 192000 {
			return ErrAudioFormat
		}
		format.rate = e.SampleRate
	}
	if e.Channels != 0 {
		if e.Channels < 1 || e.Channels > 2 {
			return ErrAudioFormat
		}
		format.channels = e.Channels
	}
	if e.BitDepth != 0 {
		if e.BitDepth != 16 {
			return ErrAudioFormat
		}
		format.bitDepth = e.BitDepth
	}
	// OpenAI official and MOSS SSE events carry base64 PCM in "audio".
	if chunk, ok, err := decodeBase64Field(e.Audio); err != nil {
		return err
	} else if ok {
		return out.writePCM(chunk, format.rate, format.channels)
	}
	if chunk, ok, err := decodeBase64Field(e.Delta); err != nil {
		return err
	} else if ok {
		return out.writePCM(chunk, format.rate, format.channels)
	}
	rawData := bytes.TrimSpace(e.Data)
	if len(rawData) > 0 && !bytes.Equal(rawData, []byte("null")) {
		if rawData[0] == '{' {
			var nested struct {
				Audio      json.RawMessage `json:"audio"`
				Delta      json.RawMessage `json:"delta"`
				SampleRate int             `json:"sample_rate"`
				Channels   int             `json:"channels"`
			}
			if json.Unmarshal(rawData, &nested) != nil {
				return errProvider
			}
			if nested.SampleRate >= 8000 && nested.SampleRate <= 192000 {
				format.rate = nested.SampleRate
			}
			if nested.Channels == 1 || nested.Channels == 2 {
				format.channels = nested.Channels
			}
			if chunk, ok, err := decodeBase64Field(nested.Audio); err != nil {
				return err
			} else if ok {
				return out.writePCM(chunk, format.rate, format.channels)
			}
			if chunk, ok, err := decodeBase64Field(nested.Delta); err != nil {
				return err
			} else if ok {
				return out.writePCM(chunk, format.rate, format.channels)
			}
			return nil
		}
		if chunk, ok, err := decodeBase64Field(rawData); err != nil {
			return err
		} else if ok {
			return out.writePCM(chunk, format.rate, format.channels)
		}
	}
	if len(e.Choices) > 0 {
		if chunk, ok, err := decodeBase64Field(e.Choices[0].Delta.Audio.Data); err != nil {
			return err
		} else if ok {
			return out.writePCM(chunk, format.rate, format.channels)
		}
	}
	return nil
}
