package tts

import (
	"context"
	"encoding/json"
	"time"

	"github.com/MoeForge/moejs"
)

const ExampleScript = `export function buildRequest({text, voice, model, rate}) {
  return {
    headers: {Authorization: "Bearer ${API_KEY}"},
    body: {input: text, voice, model, speed: 1 + rate / 100},
    audioPath: ""
  };
}`

type requestSpec struct {
	Headers   map[string]string `json:"headers"`
	Body      json.RawMessage   `json:"body"`
	AudioPath string            `json:"audioPath"`
	PCMRate   int               `json:"pcmRate"`
}

func compile(source string) (*moejs.Module, error) {
	if len(source) > 32<<10 || source == "" {
		return nil, errProvider
	}
	return moejs.Compile("speech.js", source)
}

func validScript(source string) bool {
	m, err := compile(source)
	if err != nil {
		return false
	}
	_, err = m.Hook("buildRequest")
	return err == nil
}

// Each synthesis gets a fresh, bounded runtime with no imports, file or network APIs.
func buildCustom(ctx context.Context, source string, task Task) (requestSpec, error) {
	var spec requestSpec
	m, err := compile(source)
	if err != nil {
		return spec, errProvider
	}
	hook, err := m.Hook("buildRequest")
	if err != nil {
		return spec, errProvider
	}
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: 8 << 20, DisableDynamicCode: true})
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	defer stop()
	if err = rt.Load(m); err != nil {
		return spec, errProvider
	}
	arg, err := rt.FromGo(task)
	if err != nil {
		return spec, errProvider
	}
	result, err := rt.Call(hook, arg)
	if err != nil {
		return spec, errProvider
	}
	if err = rt.UnmarshalWith(result, &spec, moejs.DecodeOptions{MaxBytes: 256 << 10, MaxNodes: 4096}); err != nil || len(spec.Body) == 0 {
		return spec, errProvider
	}
	if spec.PCMRate != 0 && (spec.PCMRate < 8000 || spec.PCMRate > 192000) {
		return spec, errProvider
	}
	return spec, nil
}
