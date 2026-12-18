package bridge

import (
	"context"
	"errors"
	"testing"
)

func TestValidateWebURLAllowsHTTPAndHTTPS(t *testing.T) {
	good := []string{
		"http://example.com",
		"https://example.com/path?q=1#frag",
		"HTTPS://Example.COM/Path",
		"http://localhost:11434/api/tags",
	}
	for _, raw := range good {
		got, err := ValidateWebURL(raw)
		if err != nil {
			t.Errorf("ValidateWebURL(%q) error = %v", raw, err)
			continue
		}
		if got == "" {
			t.Errorf("ValidateWebURL(%q) returned empty", raw)
		}
	}
}

func TestValidateWebURLRejectsDangerousSchemes(t *testing.T) {
	dangerous := []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"JavaScript:alert(1)",
		"applescript:do shell script \"rm -rf /\"",
		"data:text/html,<script>alert(1)</script>",
		"mailto:test@example.com",
		"ftp://example.com/file",
		"about:blank",
		"smb://server/share",
		"ssh://host",
		"http://",
		"https://",
		"",
		"   ",
		"https://example.com\nfile:///etc/passwd",
	}
	for _, raw := range dangerous {
		if _, err := ValidateWebURL(raw); err == nil {
			t.Errorf("ValidateWebURL(%q) unexpectedly accepted", raw)
		}
	}
	if _, err := ValidateWebURL("file:///etc/passwd"); !errors.Is(err, ErrURLRejected) {
		t.Fatalf("file URL error = %v, want ErrURLRejected", err)
	}
}

// BreakCheck: if the scheme whitelist were removed or loosened, dangerous
// schemes would be accepted and this test fails.
func TestBreakCheckURLSchemeWhitelist(t *testing.T) {
	for _, raw := range []string{"file:///tmp/x", "javascript:void(0)", "applescript:beep", "data:text/plain,x"} {
		if IsAllowedWebURL(raw) {
			t.Fatalf("break check: dangerous scheme accepted: %q", raw)
		}
		if err := OpenURL(context.Background(), raw); err == nil {
			t.Fatalf("break check: OpenURL accepted dangerous scheme %q", raw)
		}
	}
	if !IsAllowedWebURL("https://example.com") {
		t.Fatal("break check: valid https URL rejected")
	}
}
