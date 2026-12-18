package upload

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/MoeForge/moejs"
)

const ExampleScript = `export function upload(image) {
  const res = http.request({
    url: "https://example.com/api/images",
    method: "POST",
    multipart: { file: image }
  });
  return { ok: res.status === 200 && res.json.success === true };
}`

var (
	ErrScript  = errors.New("upload: invalid script")
	ErrRequest = errors.New("upload: invalid image request")
	ErrFailed  = errors.New("upload: request failed")
)

func compile(source string) (*moejs.Module, moejs.Hook, error) {
	if source == "" || len(source) > 32<<10 {
		return nil, moejs.Hook{}, ErrScript
	}
	m, err := moejs.Compile("upload.js", source)
	if err != nil {
		return nil, moejs.Hook{}, ErrScript
	}
	hook, err := m.Hook("upload")
	if err != nil {
		return nil, moejs.Hook{}, ErrScript
	}
	return m, hook, nil
}

// Valid checks the exported entry point without evaluating user code on save.
func Valid(source string) bool {
	_, _, err := compile(source)
	return err == nil
}

type session struct {
	client  *http.Client // nil for a dry run; never falls back to a network client
	png     []byte
	name    string
	preview string
	calls   int
}

// Check executes the hook with synthetic data. A real service may return a
// different JSON schema, so only the type of ok matters for this preview.
func Check(ctx context.Context, source string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	s := session{name: "sample.png", png: make([]byte, 4096)}
	err := s.run(ctx, source, 640, 480)
	return s.preview, err
}

func (s *session) run(ctx context.Context, source string, width, height int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m, hook, err := compile(source)
	if err != nil {
		return err
	}
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: 8 << 20, DisableDynamicCode: true})
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	defer stop()
	// Bound script execution separately from network I/O. No filesystem,
	// environment, imports or general-purpose fetch are installed.
	limit := time.AfterFunc(time.Second, func() { rt.Interrupt(ErrScript) })
	defer limit.Stop()
	var requestErr error
	active := false
	request := moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !active || requestErr != nil || s.calls >= 4 || ctx.Err() != nil {
			return moejs.Undefined(), ErrRequest
		}
		// Decoding the request may invoke JS getters. Do not allow nested I/O.
		active = false
		defer func() { active = true }()
		s.calls++
		var spec requestSpec
		if err := rt.UnmarshalWith(moejs.Arg(args, 0), &spec, moejs.DecodeOptions{MaxBytes: 256 << 10, MaxNodes: 4096}); err != nil {
			requestErr = ErrRequest
			return moejs.Undefined(), requestErr
		}
		if !limit.Stop() {
			return moejs.Undefined(), ErrScript
		}
		response, err := s.request(ctx, spec)
		limit.Reset(time.Second)
		if err != nil {
			requestErr = err
			return moejs.Undefined(), err
		}
		return r.FromGo(response)
	})
	if rt.SetGlobal("http", map[string]any{"request": request}) != nil || rt.Load(m) != nil {
		return ErrScript
	}
	// The JS image is a reference. Even a full Retina screenshot costs only
	// a handful of fields in the JS heap, including in Base64/JSON mode.
	arg, err := rt.FromGo(map[string]any{
		"name": s.name, "type": "image/png", "width": width, "height": height,
		"size": len(s.png), "__kairoImage": s.name,
	})
	if err != nil {
		return ErrScript
	}
	active = true
	result, err := rt.Call(hook, arg)
	active = false
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if requestErr != nil {
		return requestErr
	}
	var outcome struct {
		OK *bool `json:"ok"`
	}
	if err != nil || rt.UnmarshalWith(result, &outcome, moejs.DecodeOptions{MaxBytes: 8192, MaxNodes: 128}) != nil || outcome.OK == nil {
		return ErrScript
	}
	if s.preview == "" {
		return ErrRequest
	}
	if s.client != nil && !*outcome.OK {
		return ErrFailed
	}
	return nil
}
