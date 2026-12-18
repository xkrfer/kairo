package bridge

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// ErrURLRejected is returned when a URL is not an allowed http/https link.
var ErrURLRejected = errors.New("url: scheme must be http or https")

// ValidateWebURL strictly allows only http or https URLs with a non-empty host.
// It rejects control characters and every other scheme (file, javascript,
// applescript, data, mailto, ftp, ...). Both Go and Swift perform this check.
func ValidateWebURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("url: empty")
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New("url: invalid characters")
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("url: invalid format")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrURLRejected
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return "", errors.New("url: missing host")
	}
	return trimmed, nil
}

// IsAllowedWebURL reports whether raw passes ValidateWebURL.
func IsAllowedWebURL(raw string) bool {
	_, err := ValidateWebURL(raw)
	return err == nil
}
