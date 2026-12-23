package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLivePinConfigNormalizationBreakCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := []byte(`{"livePin":{"defaultFPS":120,"defaultOpacity":0.01,"cornerRadius":-5,"maxConcurrent":99,"alwaysOnTop":true}}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	lp := cfg.LivePin
	if lp.ArrangeCorner != LivePinTopRight || !lp.ShowPill {
		t.Fatalf("missing settings should preserve legacy appearance: %+v", lp)
	}
	if lp.DefaultFPS != 15 || lp.DefaultOpacity != 1.0 || lp.CornerRadius != 10 || lp.MaxConcurrent != 12 {
		t.Fatalf("normalized livePin = %+v", lp)
	}
	// Save round-trip keeps 0600 and normalized values.
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 0600", info.Mode().Perm())
	}
	loaded, err := LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LivePin != lp {
		t.Fatalf("roundtrip livePin = %+v, want %+v", loaded.LivePin, lp)
	}
}

func TestLivePinConfigDefaultsAndExplicitValues(t *testing.T) {
	def := DefaultConfig()
	if def.LivePin != DefaultLivePinConfig() {
		t.Fatalf("default livePin = %+v", def.LivePin)
	}
	// Explicit valid values survive normalization; zero maxConcurrent means legacy default.
	in := def
	in.LivePin = LivePinConfig{
		DefaultFPS: 30, DefaultOpacity: 0.5, CornerRadius: 12,
		AlwaysOnTop: false, FollowSpaces: false, AutoHide: false,
		ArrangeCorner: LivePinBottomLeft, ShowPill: false,
		AdaptiveScale: false, MaxConcurrent: 3,
	}
	out := NormalizeConfig(in)
	if out.LivePin != in.LivePin {
		t.Fatalf("valid livePin changed: %+v -> %+v", in.LivePin, out.LivePin)
	}
	for _, corner := range []string{LivePinTopLeft, LivePinTopRight, LivePinBottomLeft, LivePinBottomRight} {
		in.LivePin.ArrangeCorner = corner
		if got := NormalizeConfig(in).LivePin.ArrangeCorner; got != corner {
			t.Fatalf("normalized %q to %q", corner, got)
		}
	}
	in.LivePin.ArrangeCorner = "unknown"
	if got := NormalizeConfig(in).LivePin.ArrangeCorner; got != LivePinTopRight {
		t.Fatalf("invalid corner fell back to %q", got)
	}
	legacy := NormalizeConfig(Config{LivePin: LivePinConfig{}})
	if legacy.LivePin.MaxConcurrent != 6 || legacy.LivePin.DefaultFPS != 15 {
		t.Fatalf("legacy zero livePin = %+v", legacy.LivePin)
	}
	// Live pin shortcuts: only the main picker is bound by default.
	sc := DefaultShortcuts()
	if sc.LivePin == "" || sc.LivePinWindow != "" || sc.LivePinDisplay != "" {
		t.Fatalf("live pin shortcut defaults = %+v", sc)
	}
	if err := ValidateShortcuts(sc); err != nil {
		t.Fatal(err)
	}
	conflict := sc
	conflict.LivePin = sc.Capture
	if err := ValidateShortcuts(conflict); err == nil {
		t.Fatal("live pin conflict with capture not detected")
	}
}
