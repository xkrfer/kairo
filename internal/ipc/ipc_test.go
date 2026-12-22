package ipc

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// shortSocketPath keeps Unix socket paths under the platform limit of ~104
// bytes, which t.TempDir() paths can exceed.
func shortSocketPath(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("kr%d", time.Now().UnixNano()))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir, filepath.Join(dir, "kairo.sock")
}

func TestAllowedActionsWhitelist(t *testing.T) {
	want := []string{
		"batch-ocr", "capture", "clipboard", "grab-translate", "input-translate",
		"live-pin", "live-pin-display", "live-pin-window", "long-shot",
		"ocr", "pin-clipboard", "preferences", "screenshot-ai", "shelf",
		"silent-ocr", "translate",
	}
	got := AllowedActions()
	if len(got) != len(want) {
		t.Fatalf("allowed = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] || !IsAllowedAction(want[i]) {
			t.Fatalf("allowed[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	rejected := []string{
		"", "capture ", "Capture", "capture;rm", "../capture", "capture\n", "eval",
		"capture-delay-3", "capture-delay-5", "capture-delay-10", "capture-delay-0", "capture-delay-4", "batch-ocr?file=x", "input-translate?text=x", strings.Repeat("a", 100), "capture/../../x", "open -a Calculator",
		"live-pin?window=1", "live-pin-window/1", "live-pin-display;x", "../live-pin", "live-pin ", "LIVE-PIN",
		// Break checks for the Live Pin actions keep rejecting params.
		"live-pin/display", "live-pin%2fwindow", "live-pin\\window",
	}
	for _, action := range rejected {
		if IsAllowedAction(action) {
			t.Fatalf("action %q must be rejected", action)
		}
	}
}

func TestParseRequestRejectsUnknownFieldsAndOversizedPayloads(t *testing.T) {
	req, err := ParseRequest([]byte(`{"action":"capture"}`))
	if err != nil || req.Action != "capture" {
		t.Fatalf("valid request = %+v err=%v", req, err)
	}
	bad := [][]byte{
		nil,
		[]byte("   "),
		[]byte(`{"action":"unknown"}`),
		[]byte(`{"action":"capture","extra":1}`),
		[]byte(`{"action":"capture"} {"action":"capture"}`),
		[]byte(`not-json`),
		[]byte(`{"action":""}`),
		[]byte(`{"action":"capture;rm -rf /"}`),
		[]byte(`{"action":"` + strings.Repeat("a", MaxLineBytes+1) + `"}`),
	}
	for _, payload := range bad {
		if _, err := ParseRequest(payload); err == nil {
			t.Fatalf("payload %q must be rejected", payload)
		}
	}
}

func TestServerSocketPermissionsWhitelistAndCleanup(t *testing.T) {
	_, socketPath := shortSocketPath(t)
	var mu sync.Mutex
	var dispatched []string
	server, err := Listen(socketPath, func(action string) error {
		mu.Lock()
		dispatched = append(dispatched, action)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(socketPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("socket permission = %o, want 600", perm)
	}
	if info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("path is not a socket: %v", info.Mode())
	}
	// Whitelisted action succeeds.
	resp, err := Send(context.Background(), socketPath, "translate")
	if err != nil || !resp.OK {
		t.Fatalf("send valid: resp=%+v err=%v", resp, err)
	}
	// Raw malicious requests are rejected by the server and do not kill it.
	rawCases := []string{
		`{"action":"evil"}` + "\n",
		`{"action":"capture","extra":true}` + "\n",
		`{"action":` + "\n",
		"\n",
		`{"action":"` + strings.Repeat("x", MaxLineBytes+10) + `"}` + "\n",
	}
	for _, raw := range rawCases {
		conn, err := net.Dial("unix", socketPath)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		_, _ = conn.Write([]byte(raw))
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		line, _ := bufio.NewReader(conn).ReadString('\n')
		_ = conn.Close()
		if !strings.Contains(line, `"ok":false`) {
			t.Fatalf("raw payload %q got response %q, want ok:false", raw, line)
		}
	}
	// Server still accepts valid requests after rejects.
	resp, err = Send(context.Background(), socketPath, "ocr")
	if err != nil || !resp.OK {
		t.Fatalf("send after rejects: resp=%+v err=%v", resp, err)
	}
	// Client-side whitelist rejects before dialing.
	if _, err := Send(context.Background(), socketPath, "evil"); err == nil {
		t.Fatal("client must reject unknown action")
	}
	mu.Lock()
	got := append([]string(nil), dispatched...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "translate" || got[1] != "ocr" {
		t.Fatalf("dispatched = %v", got)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(socketPath); !os.IsNotExist(err) {
		t.Fatalf("socket file not cleaned up: err=%v", err)
	}
	if _, err := Send(context.Background(), socketPath, "capture"); err == nil {
		t.Fatal("send after close must fail")
	}
	if err := server.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestOpenURLRequiresUserInputForContent(t *testing.T) {
	for _, action := range AllowedActions() {
		raw := "kairo://" + action
		if got, handled, err := ParseCLIArgs([]string{"--url", raw}); err != nil || !handled || got != action {
			t.Fatal(action, got, err)
		}
		got, err := ParseOpenURL(raw)
		if action == "pin-clipboard" || action == "grab-translate" {
			if err == nil || got != "" {
				t.Fatal("external URL read content", action)
			}
		} else if got != action || err != nil {
			t.Fatal(action, got, err)
		}
	}
}

func TestParseActionURLAndCLIArgumentsBreakCheck(t *testing.T) {
	valid := map[string]string{
		"kairo://capture":            "capture",
		"KAIRO://screenshot-ai":      "screenshot-ai",
		"kairo://ocr":                "ocr",
		"kairo://preferences":        "preferences",
		"kairo://live-pin":           "live-pin",
		"kairo://live-pin-window":    "live-pin-window",
		"kairo://live-pin-display":   "live-pin-display",
	}
	for raw, want := range valid {
		got, err := ParseActionURL(raw)
		if err != nil || got != want {
			t.Fatalf("ParseActionURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	malicious := []string{
		"",
		"kairo://",
		"kairo://capture;rm -rf /",
		"kairo://../../etc/passwd",
		"kairo://capture?x=1",
		"kairo://capture#frag",
		"kairo://capture/extra",
		"kairo://user@capture",
		"kairo://capture:8080",
		"kairo://capture%20",
		"kairo://unknown",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"applescript:do shell script",
		"http://example.com",
		"https://example.com/capture",
		"kairo://capture\nfile:///etc/passwd",
		" kairo://capture",
		"kairo://" + strings.Repeat("a", 300),
		// Live Pin break checks: any query/path/traversal payload is rejected.
		"kairo://live-pin?window=1",
		"kairo://live-pin-window/123",
		"kairo://live-pin-display?x=/etc/passwd",
		"kairo://live-pin;rm",
		"kairo://../live-pin",
	}
	for _, raw := range malicious {
		if action, err := ParseActionURL(raw); err == nil {
			t.Fatalf("ParseActionURL(%q) accepted as %q", raw, action)
		}
	}

	cases := []struct {
		args    []string
		handled bool
		action  string
		wantErr bool
	}{
		{[]string{"--action", "capture"}, true, "capture", false},
		{[]string{"--action=translate"}, true, "translate", false},
		{[]string{"--url", "kairo://capture"}, true, "capture", false},
		{[]string{"--url=kairo://ocr"}, true, "ocr", false},
		{[]string{"kairo://silent-ocr"}, true, "silent-ocr", false},
		{[]string{}, false, "", false},
		{[]string{"--some-app-arg"}, false, "", false},
		{[]string{"--action"}, true, "", true},
		{[]string{"--url"}, true, "", true},
		{[]string{"--action", "evil"}, true, "", true},
		{[]string{"--action", "capture", "--url", "kairo://capture"}, true, "", true},
		{[]string{"--url", "kairo://capture;rm -rf /"}, true, "", true},
		{[]string{"--url", "file:///etc/passwd"}, true, "", true},
		{[]string{"--action=capture", "--extra"}, true, "", true},
		{[]string{"--action=batch-ocr", "/private/image.png"}, true, "", true},
		{[]string{"--action", "live-pin"}, true, "live-pin", false},
		{[]string{"--action=live-pin-window"}, true, "live-pin-window", false},
		{[]string{"--url", "kairo://live-pin-display"}, true, "live-pin-display", false},
		{[]string{"--action", "live-pin?window=1"}, true, "", true},
		{[]string{"--url", "kairo://live-pin?window=1"}, true, "", true},
	}
	for _, tc := range cases {
		action, handled, err := ParseCLIArgs(tc.args)
		if handled != tc.handled || action != tc.action || (err != nil) != tc.wantErr {
			t.Fatalf("ParseCLIArgs(%v) = (%q, %v, %v), want (%q, %v, err=%v)", tc.args, action, handled, err, tc.action, tc.handled, tc.wantErr)
		}
	}
}

func TestRunCLIExitCodesAndDispatch(t *testing.T) {
	dir, socketPath := shortSocketPath(t)
	var mu sync.Mutex
	var actions []string
	server, err := Listen(socketPath, func(action string) error {
		mu.Lock()
		actions = append(actions, action)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()

	var stderr bytes.Buffer
	handled, code := RunCLIWithSocket([]string{"--action", "capture"}, socketPath, &stderr)
	if !handled || code != ExitOK {
		t.Fatalf("valid action: handled=%v code=%d stderr=%q", handled, code, stderr.String())
	}
	handled, code = RunCLIWithSocket([]string{"--url", "kairo://screenshot-ai"}, socketPath, &stderr)
	if !handled || code != ExitOK {
		t.Fatalf("valid url: handled=%v code=%d stderr=%q", handled, code, stderr.String())
	}
	// Malicious URL is rejected before dialing the server.
	stderr.Reset()
	handled, code = RunCLIWithSocket([]string{"--url", "kairo://capture;rm -rf /"}, socketPath, &stderr)
	if !handled || code != ExitUsage {
		t.Fatalf("malicious url: handled=%v code=%d", handled, code)
	}
	stderr.Reset()
	handled, code = RunCLIWithSocket([]string{"--action", "unknown"}, socketPath, &stderr)
	if !handled || code != ExitUsage {
		t.Fatalf("unknown action: handled=%v code=%d", handled, code)
	}
	// Missing instance returns a distinct exit code.
	stderr.Reset()
	handled, code = RunCLIWithSocket([]string{"--action", "capture"}, filepath.Join(dir, "missing.sock"), &stderr)
	if !handled || code != ExitNoInstance {
		t.Fatalf("missing instance: handled=%v code=%d stderr=%q", handled, code, stderr.String())
	}
	// Non-automation args are left for the app.
	handled, code = RunCLIWithSocket([]string{"--version"}, socketPath, &stderr)
	if handled {
		t.Fatalf("--version should not be handled as automation, code=%d", code)
	}
	mu.Lock()
	got := append([]string(nil), actions...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "capture" || got[1] != "screenshot-ai" {
		t.Fatalf("dispatched actions = %v", got)
	}
	// Sanity check default socket path shape.
	path, err := DefaultSocketPath()
	if err != nil || !strings.HasSuffix(path, filepath.Join("Kairo", "kairo.sock")) {
		t.Fatalf("DefaultSocketPath = %q err=%v", path, err)
	}
}
