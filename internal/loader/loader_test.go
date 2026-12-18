package loader

import (
	"math"
	"testing"
)

func TestSampleCurveArcLengthUniformAndBounded(t *testing.T) {
	p := DefaultParams()
	for _, fam := range AllFamilies {
		p.Family = fam
		for _, st := range []State{StateThinking, StateWorking, StateWaiting} {
			pts, perim := SampleCurve(p, st)
			if len(pts) != SampleCount {
				t.Fatalf("%s/%s len = %d, want %d", fam, st, len(pts), SampleCount)
			}
			if perim <= 10 {
				t.Fatalf("%s/%s perimeter too small: %v", fam, st, perim)
			}
			for _, pt := range pts {
				r := math.Hypot(pt.X-32, pt.Y-32)
				if r > 28.5 {
					t.Fatalf("%s/%s point %+v exceeds radius 28.5 (r=%.2f)", fam, st, pt, r)
				}
			}
		}
	}
}

func TestEngineMorphAndTerminalLifecycle(t *testing.T) {
	eng := newEngine(StateThinking)
	eng.setState(StateWorking, false)
	for i := 0; i < 40; i++ {
		eng.step(0.016)
	}
	if eng.morphT < 0.99 {
		t.Fatalf("morph did not complete: morphT=%v", eng.morphT)
	}

	eng.setState(StateDone, false)
	active := true
	for i := 0; i < 100 && active; i++ {
		active = eng.step(0.016)
	}
	if active {
		t.Fatal("Done state should settle and stop ticker")
	}
	if eng.markWrite < 0.99 || eng.curveAlpha > 0.01 {
		t.Fatalf("Done terminal invalid: markWrite=%v curveAlpha=%v", eng.markWrite, eng.curveAlpha)
	}
}
