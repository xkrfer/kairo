package upload

import (
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func s3Destination(endpoint string) Config {
	return Config{Enabled: true, Provider: S3, Script: "invalid inactive script", S3: S3Config{
		Endpoint: endpoint, Bucket: "captures", AccessKey: "test-id", SecretKey: "test-only",
	}}
}

func TestS3Upload(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 7, 3))
	for _, tc := range []struct{ prefix, region, path, scope string }{
		{"", "", "/captures/Kairo-", "us-east-1"},
		{"/工作/shot + 1/", "auto", "/captures/工作/shot + 1/Kairo-", "auto"},
	} {
		t.Run(tc.scope, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPut || !strings.HasPrefix(r.URL.Path, tc.path) || !strings.HasSuffix(r.URL.Path, ".png") {
					t.Errorf("unexpected destination: %s %s", r.Method, r.URL.Path)
				}
				auth := r.Header.Get("Authorization")
				if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=test-id/") || !strings.Contains(auth, "/"+tc.scope+"/s3/aws4_request") || !strings.Contains(auth, "Signature=") {
					t.Error("missing or incorrect SigV4 scope")
				}
				got, err := png.Decode(r.Body)
				if err != nil || got.Bounds() != img.Bounds() || r.Header.Get("Content-Type") != "image/png" || r.ContentLength <= 0 {
					t.Error("expected a PNG upload with a known size")
				}
			}))
			defer srv.Close()
			cfg := s3Destination(srv.URL + "/")
			cfg.S3.Region, cfg.S3.Prefix = tc.region, tc.prefix
			if err := cfg.Send(t.Context(), img); err != nil || calls.Load() != 1 {
				t.Fatalf("upload: %v, requests: %d", err, calls.Load())
			}
		})
	}
}

func TestS3FailureDoesNotRedirectOrRetry(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusForbidden, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/other")
				w.WriteHeader(status)
			}))
			defer srv.Close()
			err := s3Destination(srv.URL).Send(t.Context(), image.NewNRGBA(image.Rect(0, 0, 2, 2)))
			if !errors.Is(err, ErrFailed) || calls.Load() != 1 {
				t.Fatalf("upload: %v, requests: %d", err, calls.Load())
			}
		})
	}
}

func TestS3Deadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	err := s3Destination(srv.URL).Send(ctx, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected unconfirmed upload, got %v", err)
	}
}

func TestS3Configuration(t *testing.T) {
	for _, endpoint := range []string{"", "https://account.r2.cloudflarestorage.com", "http://localhost:9000"} {
		if !s3Destination(endpoint).Ready() {
			t.Errorf("rejected %s", endpoint)
		}
	}
	for _, endpoint := range []string{"http://storage.example", "file:///tmp", "https://user@storage.example", "https://storage.example?token=abc", "missing.scheme"} {
		if s3Destination(endpoint).Ready() {
			t.Errorf("accepted %s", endpoint)
		}
	}
	for _, edit := range []func(*Config){
		func(c *Config) { c.Enabled = false },
		func(c *Config) { c.Provider = "unknown" },
		func(c *Config) { c.S3.SecretKey = "" },
		func(c *Config) { c.S3.AccessKey = "" },
		func(c *Config) { c.S3.Bucket = "bucket/folder" },
		func(c *Config) { c.S3.Prefix = "../other" },
		func(c *Config) { c.S3.Prefix = strings.Repeat("图", 350) },
		func(c *Config) { c.S3.Region = "invalid region" },
	} {
		cfg := s3Destination("")
		edit(&cfg)
		if cfg.Ready() {
			t.Error("invalid S3 destination exposed the upload toolbar action")
		}
	}
}
