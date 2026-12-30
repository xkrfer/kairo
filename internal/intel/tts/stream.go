package tts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"strconv"
	"strings"
)

func isPCM(kind string) bool {
	return kind == "audio/pcm" || kind == "audio/l16" || kind == "audio/raw" || kind == "audio/x-pcm"
}

func pcmRate(params map[string]string, fallback int) (int, error) {
	if channels := params["channels"]; channels != "" && channels != "1" {
		return 0, ErrAudioFormat
	}
	if hz, ok := params["rate"]; ok {
		rate, err := strconv.Atoi(hz)
		if err != nil || rate < 8000 || rate > 192000 {
			return 0, ErrAudioFormat
		}
		return rate, nil
	}
	if fallback == 0 {
		fallback = 24000
	}
	return fallback, nil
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
	emit    func(Audio) error
	buf     []byte
	rate    int
	started bool
	fade    bool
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

func readAudio(body io.Reader, contentType, provider string, custom requestSpec, legacy bool, emit func(Audio) error) error {
	limit := &io.LimitedReader{R: body, N: maxResponse + 1}
	r := bufio.NewReader(limit)
	kind, params, _ := mime.ParseMediaType(contentType)
	first, _ := r.Peek(6)
	sse := kind == "text/event-stream" || bytes.HasPrefix(first, []byte("data:")) || bytes.HasPrefix(first, []byte("event:"))
	rate := custom.PCMRate
	if (provider == OpenAI || provider == Volc) && !legacy {
		rate = 24000
	}
	var err error
	if isPCM(kind) {
		rate, err = pcmRate(params, rate)
		if err != nil {
			return err
		}
	}
	out := &audioStream{emit: emit, fade: provider == Gemini}
	switch {
	case sse || provider == Volc || kind == "application/x-ndjson":
		err = readEvents(r, func(data []byte) error {
			return readEvent(data, provider, custom.AudioPath, rate, out)
		})
	case provider == Gemini || custom.AudioPath != "" || kind == "application/json":
		var data []byte
		data, err = io.ReadAll(r)
		if err == nil && limit.N > 0 {
			err = readEvent(data, provider, custom.AudioPath, rate, out)
		}
	case rate == 0 || (strings.HasPrefix(kind, "audio/") && !isPCM(kind)) || encodedFile(first):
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
			if err := out.write(buf[:n], rate); err != nil {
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
			if strings.TrimSpace(string(line[6:])) == "error" {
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

func readEvent(data []byte, provider, path string, rate int, out *audioStream) error {
	var e struct {
		Code  int
		Type  string
		Error json.RawMessage
		Data  []byte
		Delta []byte
	}
	if provider == Custom && path != "" {
		var meta struct{ Type string }
		if json.Unmarshal(data, &meta) == nil && meta.Type == "speech.audio.done" {
			return nil
		}
		b, err := audioField(data, path)
		if err != nil {
			return err
		}
		return out.write(b, rate)
	}
	if json.Unmarshal(data, &e) != nil || (len(e.Error) > 0 && string(e.Error) != "null") || e.Type == "error" || (e.Code != 0 && e.Code != 20000000) {
		return errProvider
	}
	if provider == Gemini {
		return geminiEvent(data, out)
	}
	if e.Delta != nil {
		return out.write(e.Delta, rate)
	}
	return out.write(e.Data, rate)
}
