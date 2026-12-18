package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadFormats(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 7, 4))
	img.SetNRGBA(3, 2, color.NRGBA{R: 128, G: 45, B: 75, A: 255})
	for _, tc := range []struct{ name, spec string }{
		{"multipart", `multipart: { screenshot: image, album: "work" }`},
		{"binary", `body: image, method: "PUT"`},
		{"json", `json: { files: [{ content: image, mime: image.type }] }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("X-Album") != "work" || r.ContentLength <= 0 {
					t.Error("missing headers or content length")
				}
				var payload io.Reader = r.Body
				switch tc.name {
				case "multipart":
					f, meta, err := r.FormFile("screenshot")
					if err != nil {
						t.Error(err)
						return
					}
					defer func() { _ = f.Close() }()
					if !strings.HasSuffix(meta.Filename, ".png") || meta.Header.Get("Content-Type") != "image/png" || r.FormValue("album") != "work" {
						t.Error("incorrect multipart fields")
					}
					payload = f
				case "binary":
					if r.Method != "PUT" || r.Header.Get("Content-Type") != "image/png" {
						t.Error("incorrect binary request")
					}
				case "json":
					var envelope struct {
						Files []struct {
							Content []byte
							Mime    string
						}
					}
					if json.NewDecoder(r.Body).Decode(&envelope) != nil || len(envelope.Files) != 1 || envelope.Files[0].Mime != "image/png" {
						t.Error("invalid JSON body")
						return
					}
					payload = bytes.NewReader(envelope.Files[0].Content)
				}
				got, err := png.Decode(payload)
				if err != nil || got.Bounds() != img.Bounds() || color.NRGBAModel.Convert(got.At(3, 2)) != img.NRGBAAt(3, 2) {
					t.Error("incorrect PNG pixels")
				}
				w.WriteHeader(201)
				_, _ = io.WriteString(w, `{"id":42}`)
			}))
			defer srv.Close()
			script := fmt.Sprintf(`export function upload(image){
              if (image.width!==7 || image.height!==4 || !image.size) throw Error();
              const r=http.request({url:%q, headers:{"X-Album":"work"}, %s});
              return {ok:r.status===201 && r.json.id===42 && r.text.includes("42")};
            }`, srv.URL, tc.spec)
			cfg := Config{Enabled: true, Script: script}
			if err := cfg.Send(t.Context(), img); err != nil || calls.Load() != 1 {
				t.Fatalf("upload: %v, requests: %d", err, calls.Load())
			}
		})
	}
}

func TestCheckIsOfflineAndBusinessFailureIsRespected(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"success":false}`)
	}))
	defer srv.Close()
	source := strings.Replace(ExampleScript, "https://example.com/api/images", srv.URL+"/a?token=hidden", 1)
	preview, err := Check(t.Context(), source)
	if err != nil || preview != "POST  "+strings.TrimPrefix(srv.URL, "http://") || calls.Load() != 0 {
		t.Fatalf("preview: %q, %v, calls %d", preview, err, calls.Load())
	}
	cfg := Config{Enabled: true, Provider: Custom, Script: source}
	if err := cfg.Send(t.Context(), image.NewNRGBA(image.Rect(0, 0, 1, 1))); !errors.Is(err, ErrFailed) || calls.Load() != 1 {
		t.Fatalf("HTTP 200 with rejected upload: %v, calls %d", err, calls.Load())
	}
}

func TestCheckRequiresOneImageAndBooleanResult(t *testing.T) {
	for _, body := range []string{
		`return {ok:true}`,
		`http.request({url:"file:///local", body:image});return {ok:true}`,
		`http.request({url:"https://example.com", json:[image,image]});return {ok:true}`,
		`http.request({url:"https://example.com", body:image});return {ok:"true"}`,
		`for(let i=0;i<2;i++) http.request({url:"https://example.com",body:image});return {ok:true}`,
	} {
		if _, err := Check(t.Context(), "export function upload(image){"+body+"}"); err == nil {
			t.Errorf("accepted invalid script: %s", body)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := Check(ctx, `export function upload(image){while(true){}}`); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("loop not interrupted: %v", err)
	}
}

func TestCancelUpload(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	source := strings.Replace(ExampleScript, "https://example.com/api/images", srv.URL, 1)
	cfg := Config{Enabled: true, Script: source}
	if err := cfg.Send(ctx, image.NewNRGBA(image.Rect(0, 0, 2, 2))); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request: %v", err)
	}
}
