package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// MaxLineBytes is the maximum accepted JSON request line size.
	MaxLineBytes = 4096
	// MaxActionLength is the maximum accepted action identifier length.
	MaxActionLength = 64
)

var allowedActions = map[string]struct{}{
	"capture":          {},
	"capture-delay-3":  {},
	"capture-delay-5":  {},
	"capture-delay-10": {},
	"long-shot":        {},
	"shelf":            {},
	"input-translate":  {},
	"batch-ocr":        {},
	"ocr":              {},
	"silent-ocr":       {},
	"translate":        {},
	"grab-translate":   {},
	"pin-clipboard":    {},
	"screenshot-ai":    {},
	"preferences":      {},
	"clipboard":        {},
}

// AllowedActions returns the sorted whitelist of IPC actions.
func AllowedActions() []string {
	out := make([]string, 0, len(allowedActions))
	for action := range allowedActions {
		out = append(out, action)
	}
	sort.Strings(out)
	return out
}

// IsAllowedAction reports whether action is in the strict whitelist.
func IsAllowedAction(action string) bool {
	if action == "" || len(action) > MaxActionLength {
		return false
	}
	for _, r := range action {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	_, ok := allowedActions[action]
	return ok
}

// DefaultSocketPath returns ~/Library/Application Support/Kairo/kairo.sock.
func DefaultSocketPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("ipc: user config directory unavailable")
	}
	return filepath.Join(base, "Kairo", "kairo.sock"), nil
}

// Request is the JSON line request payload.
type Request struct {
	Action string `json:"action"`
}

// Response is the JSON line response payload.
type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// ParseRequest strictly decodes a request line and validates the action.
func ParseRequest(line []byte) (Request, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return Request{}, errors.New("ipc: empty request")
	}
	if len(trimmed) > MaxLineBytes {
		return Request{}, errors.New("ipc: payload too large")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var req Request
	if err := dec.Decode(&req); err != nil {
		return Request{}, errors.New("ipc: invalid request")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Request{}, errors.New("ipc: invalid request")
	}
	if !IsAllowedAction(req.Action) {
		return Request{}, errors.New("ipc: unknown action")
	}
	return req, nil
}

// Handler executes a validated whitelisted action.
type Handler func(action string) error

// Server is a single-instance Unix Domain Socket JSON-lines server.
type Server struct {
	path    string
	ln      net.Listener
	handler Handler

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
	wg     sync.WaitGroup
}

// Listen starts a Unix Domain Socket server at path with 0600 permissions.
func Listen(path string, handler Handler) (*Server, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("ipc: invalid socket path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.New("ipc: create directory failed")
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("ipc: socket path exists and is not a socket")
		}
		if err := os.Remove(path); err != nil {
			return nil, errors.New("ipc: stale socket cleanup failed")
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, errors.New("ipc: listen failed")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return nil, errors.New("ipc: socket permission failed")
	}
	s := &Server{
		path:    path,
		ln:      ln,
		handler: handler,
		conns:   make(map[net.Conn]struct{}),
	}
	go s.acceptLoop()
	return s, nil
}

// SocketPath returns the listening socket path.
func (s *Server) SocketPath() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.conns[conn] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.wg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.conns, conn)
				s.mu.Unlock()
				_ = conn.Close()
			}()
			s.handleConn(conn)
		}()
	}
}

func (s *Server) handleConn(conn net.Conn) {
	reader := bufio.NewReaderSize(conn, MaxLineBytes+2)
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			_ = writeResponse(conn, Response{OK: false, Error: "ipc: payload too large"})
			return
		}
		trimmed := bytes.TrimRight(line, "\r\n")
		if len(trimmed) > MaxLineBytes {
			_ = writeResponse(conn, Response{OK: false, Error: "ipc: payload too large"})
			return
		}
		if len(trimmed) == 0 {
			if err != nil {
				return
			}
			_ = writeResponse(conn, Response{OK: false, Error: "ipc: empty request"})
			return
		}
		req, parseErr := ParseRequest(trimmed)
		if parseErr != nil {
			_ = writeResponse(conn, Response{OK: false, Error: parseErr.Error()})
			return
		}
		if s.handler != nil {
			if handlerErr := s.handler(req.Action); handlerErr != nil {
				_ = writeResponse(conn, Response{OK: false, Error: "ipc: action failed"})
				return
			}
		}
		if writeErr := writeResponse(conn, Response{OK: true}); writeErr != nil {
			return
		}
		if err != nil {
			return
		}
	}
}

func writeResponse(conn net.Conn, resp Response) error {
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = conn.Write(data)
	return err
}

// Close stops accepting connections, closes active connections and removes the
// socket file. It is safe to call multiple times.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	ln := s.ln
	conns := make([]net.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, conn := range conns {
		_ = conn.Close()
	}
	s.wg.Wait()
	if s.path != "" {
		_ = os.Remove(s.path)
	}
	return nil
}

// Send validates action, sends one JSON line request and reads the response.
func Send(ctx context.Context, socketPath, action string) (Response, error) {
	if !IsAllowedAction(action) {
		return Response{}, errors.New("ipc: unknown action")
	}
	if strings.TrimSpace(socketPath) == "" {
		return Response{}, errors.New("ipc: invalid socket path")
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Response{}, ctxErr
		}
		return Response{}, errors.New("ipc: connect failed")
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	payload, err := json.Marshal(Request{Action: action})
	if err != nil {
		return Response{}, errors.New("ipc: encode failed")
	}
	payload = append(payload, '\n')
	if _, err := conn.Write(payload); err != nil {
		return Response{}, errors.New("ipc: send failed")
	}
	reader := bufio.NewReaderSize(conn, MaxLineBytes+2)
	line, readErr := reader.ReadSlice('\n')
	if errors.Is(readErr, bufio.ErrBufferFull) || len(line) > MaxLineBytes+1 {
		return Response{}, errors.New("ipc: invalid response")
	}
	if readErr != nil && len(line) == 0 {
		return Response{}, errors.New("ipc: response failed")
	}
	var resp Response
	if err := json.Unmarshal(bytes.TrimSpace(line), &resp); err != nil {
		return Response{}, errors.New("ipc: invalid response")
	}
	if !resp.OK {
		msg := resp.Error
		if msg == "" {
			msg = "ipc: action failed"
		}
		return resp, errors.New(msg)
	}
	return resp, nil
}
