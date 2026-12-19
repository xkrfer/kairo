package asr

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/text/language"
)

const (
	Apple              = "apple"
	Realtime           = "realtime"
	DefaultAppleLocale = "en-US"
	DefaultEndpoint    = "wss://api.openai.com/v1/realtime?intent=transcription"
	DefaultModel       = "gpt-live-transcribe"
)

type Config struct {
	Provider    string `json:"provider"`
	AppleLocale string `json:"appleLocale"`
	Endpoint    string `json:"endpoint"`
	APIKey      string `json:"-"`
	Model       string `json:"model"`
	Language    string `json:"language"`
}

// Event replaces the text for one speech turn. The final transcript may be empty.
type Event struct {
	ID    string
	Text  string
	Final bool
}

func (c Config) Validate() error {
	if c.Provider == Apple {
		tag, err := language.Parse(c.AppleLocale)
		if err != nil || tag == language.Und {
			return errors.New("choose a spoken language for Apple Speech")
		}
		return nil
	}
	_, err := c.normalized()
	return err
}

func (c Config) normalized() (Config, error) {
	if c.Provider != Realtime {
		return Config{}, errors.New("not a Realtime transcription provider")
	}
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	c.Language = strings.ToLower(strings.TrimSpace(c.Language))
	if c.Endpoint == "" {
		c.Endpoint = DefaultEndpoint
	}
	if c.Model == "" {
		c.Model = DefaultModel
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(c.Endpoint, "#") || strings.HasSuffix(u.Host, ":") {
		return Config{}, errors.New("invalid speech recognition WebSocket URL")
	}
	if u.Port() != "" {
		if p, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || p == 0 {
			return Config{}, errors.New("invalid speech recognition port")
		}
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || net.ParseIP(host).IsLoopback()
	if u.Scheme != "wss" && !(u.Scheme == "ws" && local) {
		return Config{}, errors.New("speech recognition requires wss:// except on loopback")
	}
	if strings.TrimSuffix(host, ".") == "api.openai.com" {
		if c.APIKey == "" {
			return Config{}, errors.New("OpenAI speech recognition requires an API key")
		}
		if c.Model == "gpt-realtime-whisper" {
			return Config{}, errors.New("unsupported transcription model")
		}
	}
	for _, r := range c.APIKey {
		if r < '!' || r > '~' {
			return Config{}, errors.New("invalid speech recognition API key")
		}
	}
	if c.Language != "" {
		if _, err := language.ParseBase(c.Language); len(c.Language) != 2 || err != nil {
			return Config{}, errors.New("speech recognition language must be an ISO 639-1 code")
		}
	}
	return c, nil
}

// Stream consumes raw, signed 24 kHz mono PCM16LE in whole samples. The
// caller transfers each slice to Stream. Calls to emit are serial and must
// return promptly. Close pcm to drain the last turn or cancel ctx to abort.
func (c Config) Stream(ctx context.Context, pcm <-chan []byte, emit func(Event)) error {
	c, err := c.normalized()
	if err != nil {
		return err
	}
	if emit == nil {
		return errors.New("missing speech recognition callback")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var stopClose func() bool
	scheme, _, _ := strings.Cut(c.Endpoint, ":")
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	dialer.NetDialContext = func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(dialCtx, network, addr)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(scheme, "ws") && !conn.RemoteAddr().(*net.TCPAddr).IP.IsLoopback() {
			conn.Close()
			return nil, errors.New("insecure speech recognition connection")
		}
		// Gorilla's HTTP upgrade can be blocked in ReadResponse after dialing.
		stopClose = context.AfterFunc(ctx, func() { conn.Close() })
		return conn, nil
	}
	header := make(http.Header)
	if c.APIKey != "" {
		header.Set("Authorization", "Bearer "+c.APIKey)
	}
	ws, resp, err := dialer.DialContext(ctx, c.Endpoint, header)
	if stopClose != nil {
		defer stopClose()
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if resp != nil {
			return fmt.Errorf("speech recognition handshake failed (HTTP %d)", resp.StatusCode)
		}
		return errors.New("could not connect to the speech recognition service")
	}
	err = c.run(ctx, ws, pcm, emit)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (c Config) manualTurns() bool { return c.Model == DefaultModel || c.Model == "gpt-transcribe" }

func (c Config) sessionUpdate() map[string]any {
	transcription := map[string]any{"model": c.Model}
	if c.Language != "" {
		if c.manualTurns() {
			transcription["languages"] = []string{c.Language}
		} else {
			transcription["language"] = c.Language
		}
	}
	input := map[string]any{
		"format":         map[string]any{"type": "audio/pcm", "rate": 24000},
		"transcription":  transcription,
		"turn_detection": map[string]any{"type": "server_vad"},
	}
	if c.manualTurns() {
		input["turn_detection"] = nil
	}
	return map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"type": "transcription", "audio": map[string]any{"input": input},
		},
	}
}

type serverEvent struct {
	Type       string `json:"type"`
	ItemID     string `json:"item_id"`
	Delta      string `json:"delta"`
	Transcript string `json:"transcript"`
}

func readEvents(ws *websocket.Conn, events chan<- serverEvent, done <-chan struct{}) {
	defer close(events)
	ws.SetReadLimit(1 << 20)
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(time.Minute)) })
	for {
		var event serverEvent
		ws.SetReadDeadline(time.Now().Add(time.Minute))
		if ws.ReadJSON(&event) != nil {
			return
		}
		select {
		case events <- event:
		case <-done:
			return
		}
	}
}

// gpt-live-transcribe requires client-side commits instead of server VAD.
type turnBoundary struct {
	samples, quiet int
	voiced         bool
}

func (t *turnBoundary) append(pcm []byte) bool {
	const rate = 24000
	var power int64
	for i := 0; i < len(pcm); i += 2 {
		v := int64(int16(binary.LittleEndian.Uint16(pcm[i:])))
		power += v * v
	}
	n := len(pcm) / 2
	t.samples += n
	if power > int64(n)*160*160 {
		t.quiet = 0
		t.voiced = true
	} else {
		t.quiet += n
	}
	return t.samples >= rate*5 || t.voiced && t.quiet >= rate*3/10 && t.samples >= rate/2
}

func (c Config) run(ctx context.Context, ws *websocket.Conn, pcm <-chan []byte, emit func(Event)) error {
	defer ws.Close()
	write := func(message any) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if ws.WriteJSON(message) != nil {
			return errors.New("could not send data to the speech recognition service")
		}
		return nil
	}
	if err := write(c.sessionUpdate()); err != nil {
		return err
	}
	appendAudio := func(samples []byte) error {
		return write(map[string]any{"type": "input_audio_buffer.append", "audio": samples})
	}
	var turn turnBoundary
	awaitingCommit := 0
	commit := func() error {
		kind := "input_audio_buffer.commit"
		if !turn.voiced {
			kind = "input_audio_buffer.clear"
		} else {
			awaitingCommit++
			if awaitingCommit > 32 {
				return errors.New("speech recognition commits not acknowledged")
			}
		}
		turn = turnBoundary{}
		return write(map[string]string{"type": kind})
	}
	events := make(chan serverEvent)
	done := make(chan struct{})
	defer close(done)
	go readEvents(ws, events, done)
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	setup := time.After(10 * time.Second)
	var audio <-chan []byte
	var drain, timeout <-chan time.Time
	sent := false
	turns := make(pendingTurns)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-setup:
			return errors.New("speech recognition setup timed out")
		case <-ping.C:
			if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return errors.New("speech recognition connection lost")
			}
		case samples, ok := <-audio:
			if !ok {
				if !sent {
					return nil
				}
				if c.manualTurns() {
					if turn.voiced {
						if padding := 2400 - turn.samples; padding > 0 {
							if err := appendAudio(make([]byte, padding*2)); err != nil {
								return err
							}
						}
						if err := commit(); err != nil {
							return err
						}
					}
				} else if err := appendAudio(make([]byte, 24000*2)); err != nil {
					// Server VAD commits on silence and rejects commits of empty buffers.
					return err
				}
				audio = nil
				drain = time.After(time.Second)
				timeout = time.After(10 * time.Second)
				continue
			}
			if len(samples)%2 != 0 {
				return errors.New("incomplete PCM16 speech sample")
			}
			for len(samples) > 0 {
				n := min(len(samples), 9600)
				if err := appendAudio(samples[:n]); err != nil {
					return err
				}
				if c.manualTurns() && turn.append(samples[:n]) {
					if err := commit(); err != nil {
						return err
					}
				}
				samples = samples[n:]
				sent = true
			}
		case <-drain:
			drain = nil
		case <-timeout:
			return errors.New("timed out waiting for final speech transcript")
		case event, ok := <-events:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !ok {
				return errors.New("speech recognition connection closed or returned invalid data")
			}
			if event.Type == "session.updated" && setup != nil {
				audio = pcm
				setup = nil
			}
			if event.Type == "input_audio_buffer.committed" && c.manualTurns() {
				if awaitingCommit > 0 {
					awaitingCommit--
				}
				event.Type = "input_audio_buffer.speech_started"
			}
			if err := turns.apply(event, emit); err != nil {
				return err
			}
		}
		if timeout != nil && drain == nil && awaitingCommit == 0 && len(turns) == 0 {
			return nil
		}
	}
}

type pendingTurns map[string]*strings.Builder

func (turns pendingTurns) apply(e serverEvent, emit func(Event)) error {
	const (
		start = "input_audio_buffer.speech_started"
		delta = "conversation.item.input_audio_transcription.delta"
		final = "conversation.item.input_audio_transcription.completed"
	)
	switch e.Type {
	case "error", "conversation.item.input_audio_transcription.failed":
		return errors.New("speech recognition service failed to transcribe audio")
	case start, delta, final:
	default:
		return nil
	}
	id := e.ItemID
	if id == "" || len(id) > 256 {
		return errors.New("invalid speech turn ID")
	}
	const maxText = 64 << 10
	if e.Type == final {
		if len(e.Transcript) > maxText {
			return errors.New("speech transcript is too large")
		}
		delete(turns, id)
		emit(Event{ID: id, Text: e.Transcript, Final: true})
		return nil
	}
	text := turns[id]
	if text == nil {
		if len(turns) >= 32 {
			return errors.New("too many pending speech turns")
		}
		text = new(strings.Builder)
		turns[id] = text
		if e.Type == start {
			emit(Event{ID: id})
		}
	}
	if e.Type == delta && e.Delta != "" {
		if text.Len()+len(e.Delta) > maxText {
			return errors.New("speech transcript is too large")
		}
		text.WriteString(e.Delta)
		emit(Event{ID: id, Text: text.String()})
	}
	return nil
}
