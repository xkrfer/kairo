package loader

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Global live tunable parameters (shared across all loaders for Section 7 tuning panel).
var (
	globalParamsMu sync.RWMutex
	globalParams   = DefaultParams()
	globalParamRev = ui.NewSignal(0)
)

// CurrentParams returns a snapshot of the active loader parameters.
func CurrentParams() Params {
	globalParamsMu.RLock()
	defer globalParamsMu.RUnlock()
	return globalParams
}

// SetParams updates the global loader parameters and notifies all active loaders.
func SetParams(p Params) {
	globalParamsMu.Lock()
	globalParams = p
	globalParamsMu.Unlock()
	globalParamRev.Set(globalParamRev.Peek() + 1)
}

// ResetParams restores all parameters to the specification defaults.
func ResetParams() {
	SetParams(DefaultParams())
}

// engine holds the live animation state for one loader instance.
type engine struct {
	mu sync.Mutex

	state       State
	activeCurve State // last curve state (Thinking/Working/Waiting)
	paramRev    int

	fromPts []Pt
	toPts   []Pt
	curPts  []Pt
	perim   float64
	morphT  float64 // 0..1

	headDist   float64 // arc-length position along curve
	angle      float64 // accumulated spin angle in radians
	speed      float64
	spin       float64
	trail      float64
	guideScale float64

	// Done / Error transition timelines (in seconds)
	curveAlpha float64 // 0..1
	markAlpha  float64 // 0..1
	markWrite  float64 // 0..1
	terminalT  float64 // seconds since entering Done/Error
	shakeTime  float64 // seconds since cross finished writing
	inTerminal bool
	terminalSt State // StateDone or StateError
	leavingT   float64
	leaving    bool
}

func newEngine(initial State) *engine {
	p := CurrentParams()
	curveSt := initial
	if curveSt != StateThinking && curveSt != StateWorking && curveSt != StateWaiting {
		curveSt = StateThinking
	}
	pts, perim := SampleCurve(p, curveSt)
	m := p.motionFor(curveSt)
	e := &engine{
		state:       initial,
		activeCurve: curveSt,
		paramRev:    globalParamRev.Peek(),
		fromPts:     pts,
		toPts:       pts,
		curPts:      append([]Pt(nil), pts...),
		perim:       perim,
		morphT:      1,
		speed:       m.Speed,
		spin:        m.Spin,
		trail:       m.Trail,
		guideScale:  m.Guide,
		curveAlpha:  1,
	}
	if initial == StateDone || initial == StateError {
		e.inTerminal = true
		e.terminalSt = initial
		e.curveAlpha = 0
		e.markAlpha = 1
		e.markWrite = 1
		e.shakeTime = 2.0
	}
	return e
}

func (e *engine) setState(next State, forceReplay bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !forceReplay && next == e.state {
		return
	}
	p := CurrentParams()
	prev := e.state
	e.state = next

	if next == StateDone || next == StateError {
		e.inTerminal = true
		e.terminalSt = next
		e.leaving = false
		e.terminalT = 0
		e.markAlpha = 0
		e.markWrite = 0
		e.shakeTime = 0
		if forceReplay {
			e.curveAlpha = 1
		}
		return
	}

	if prev == StateDone || prev == StateError {
		e.inTerminal = false
		e.leaving = true
		e.leavingT = 0
	}

	if next == StateThinking || next == StateWorking || next == StateWaiting {
		e.activeCurve = next
		e.fromPts = append([]Pt(nil), e.curPts...)
		pts, perim := SampleCurve(p, next)
		e.toPts = pts
		e.perim = perim
		e.morphT = 0
	}
}

func (e *engine) syncParams() {
	rev := globalParamRev.Peek()
	e.mu.Lock()
	defer e.mu.Unlock()
	if rev == e.paramRev {
		return
	}
	e.paramRev = rev
	p := CurrentParams()
	e.fromPts = append([]Pt(nil), e.curPts...)
	pts, perim := SampleCurve(p, e.activeCurve)
	e.toPts = pts
	e.perim = perim
	e.morphT = 0
}

// step advances physics by dt seconds and reports whether animation is still active.
func (e *engine) step(dt float64) bool {
	if dt <= 0 {
		return true
	}
	if dt > 0.05 {
		dt = 0.05
	}
	e.syncParams()

	e.mu.Lock()
	defer e.mu.Unlock()

	p := CurrentParams()

	// Leaving Done/Error: mark fades over 160ms, loader returns over 240ms.
	if e.leaving {
		e.leavingT += dt
		e.markAlpha = math.Max(0, 1-e.leavingT/0.16)
		e.curveAlpha = math.Min(1, e.leavingT/0.24)
		if e.leavingT >= 0.24 {
			e.leaving = false
			e.markAlpha = 0
			e.curveAlpha = 1
		}
	}

	// Entering Done / Error: loader slows & fades over FadeOutMs (240ms);
	// from 140ms, mark writes stroke-by-stroke over WriteMs (420ms).
	if e.inTerminal {
		rate := 4.0
		if e.terminalSt == StateError {
			rate = 16.0
		}
		k := math.Min(1, dt*rate)
		e.speed += (0 - e.speed) * k
		e.spin += (0 - e.spin) * k
		fadeSec := math.Max(0.05, p.FadeOutMs/1000.0)
		writeSec := math.Max(0.10, p.WriteMs/1000.0)

		e.terminalT += dt
		e.curveAlpha = math.Max(0, 1-e.terminalT/fadeSec)

		if e.terminalT >= 0.14 {
			e.markAlpha = 1
			wElapsed := e.terminalT - 0.14
			if e.markWrite < 1 {
				e.markWrite = math.Min(1, wElapsed/writeSec)
			} else if e.terminalSt == StateError {
				e.shakeTime += dt
			}
		}

		// Keep stepping until fade, write, and error shake settle.
		if e.curveAlpha <= 0 && e.markWrite >= 1 {
			if e.terminalSt == StateDone {
				return false
			}
			if e.shakeTime >= 0.85 {
				return false
			}
		}
	} else if e.state != StateIdle {
		// Active curve state (Thinking / Working / Waiting).
		m := p.motionFor(e.state)
		k := math.Min(1, dt*7.0)
		e.speed += (m.Speed - e.speed) * k
		e.spin += (m.Spin - e.spin) * k
		e.trail += (m.Trail - e.trail) * k
		e.guideScale += (m.Guide - e.guideScale) * k
		e.curveAlpha = math.Min(1, e.curveAlpha+dt/0.24)
	}

	// Advance morph (ease-out cubic over MorphMs).
	if e.morphT < 1 {
		morphSec := math.Max(0.10, p.MorphMs/1000.0)
		e.morphT = math.Min(1, e.morphT+dt/morphSec)
		remaining := 1 - e.morphT
		ease := 1 - remaining*remaining*remaining
		if len(e.curPts) == len(e.fromPts) && len(e.curPts) == len(e.toPts) {
			for i := range e.curPts {
				e.curPts[i] = Pt{
					X: e.fromPts[i].X + (e.toPts[i].X-e.fromPts[i].X)*ease,
					Y: e.fromPts[i].Y + (e.toPts[i].Y-e.fromPts[i].Y)*ease,
				}
			}
		}
	}

	// Advance head by steady arc-length speed and spin.
	if e.perim > 1e-6 {
		e.headDist = math.Mod(e.headDist+e.speed*dt, e.perim)
	}
	e.angle += e.spin * dt
	return e.state != StateIdle
}

// opaqueMix blends bg and ink with no alpha translucency so overlapping round
// stroke caps never darken into beads (Section 2).
func opaqueMix(bg, ink [3]uint8, tone float64) s.Color {
	if tone < 0 {
		tone = 0
	}
	if tone > 1 {
		tone = 1
	}
	r := uint8(math.Round(float64(bg[0])*(1-tone) + float64(ink[0])*tone))
	g := uint8(math.Round(float64(bg[1])*(1-tone) + float64(ink[1])*tone))
	b := uint8(math.Round(float64(bg[2])*(1-tone) + float64(ink[2])*tone))
	return s.RGB(r, g, b)
}

func (e *engine) draw(painter *ui.Painter, rect ui.Rect, bgRGB, inkRGB [3]uint8) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if rect.W <= 0 || rect.H <= 0 || len(e.curPts) < 2 {
		return
	}
	p := CurrentParams()
	scale := float64(rect.W) / 64.0
	if sy := float64(rect.H) / 64.0; sy < scale {
		scale = sy
	}
	ox := float64(rect.X) + (float64(rect.W)-64.0*scale)/2
	oy := float64(rect.Y) + (float64(rect.H)-64.0*scale)/2

	cosA, sinA := math.Cos(e.angle), math.Sin(e.angle)
	tx := func(pt Pt) [2]float32 {
		dx := pt.X - 32.0
		dy := pt.Y - 32.0
		rx := 32.0 + dx*cosA - dy*sinA
		ry := 32.0 + dx*sinA + dy*cosA
		return [2]float32{float32(ox + rx*scale), float32(oy + ry*scale)}
	}

	// 1. Draw full closed guide + tapered comet trail.
	if e.curveAlpha > 0.01 {
		guideTone := p.GuideTone * e.guideScale * e.curveAlpha
		guideColor := opaqueMix(bgRGB, inkRGB, guideTone)
		guideW := float32(math.Max(1.0, p.GuideWidth*scale))

		n := len(e.curPts)
		poly := make([][2]float32, n+1)
		for i := 0; i < n; i++ {
			poly[i] = tx(e.curPts[i])
		}
		poly[n] = poly[0]
		painter.StrokePolyline(poly, guideW, guideColor)

		// Head index along 240 evenly spaced points.
		headFrac := 0.0
		if e.perim > 1e-6 {
			headFrac = e.headDist / e.perim
		}
		trailPts := int(math.Round(float64(n) * e.trail))
		if trailPts < 4 {
			trailPts = 4
		}
		if trailPts >= n {
			trailPts = n - 1
		}
		headIdx := headFrac * float64(n)
		// Draw trail in ~28 smooth short segments from tail (s=0) to head (s=1).
		const segs = 28
		for k := 0; k < segs; k++ {
			s0 := float64(k) / float64(segs)
			s1 := float64(k+1) / float64(segs)
			sm := (s0 + s1) * 0.5
			idx0 := headIdx - (1-s0)*float64(trailPts)
			idx1 := headIdx - (1-s1)*float64(trailPts)
			p0 := sampleAtFloat(e.curPts, idx0)
			p1 := sampleAtFloat(e.curPts, idx1)

			tone := (p.GuideTone*e.guideScale + (1-p.GuideTone*e.guideScale)*math.Pow(sm, p.FadeCurve)) * e.curveAlpha
			w := (p.GuideWidth + (p.HeadWidth-p.GuideWidth)*math.Pow(sm, p.WidthCurve)) * scale
			if w < 1.0 {
				w = 1.0
			}
			painter.StrokePolyline([][2]float32{tx(p0), tx(p1)}, float32(w), opaqueMix(bgRGB, inkRGB, tone))
		}
	}

	// 2. Draw Done tick or Error cross (with horizontal damped shake).
	if e.markAlpha > 0.01 && e.markWrite > 0 {
		shakeX := 0.0
		if e.terminalSt == StateError && e.markWrite >= 1 && e.shakeTime > 0 {
			shakeX = p.ShakeAmp * math.Sin(2*math.Pi*7*e.shakeTime) * math.Exp(-7*e.shakeTime)
		}
		markPt := func(x, y float64) [2]float32 {
			return [2]float32{
				float32(ox + (x+shakeX)*scale),
				float32(oy + y*scale),
			}
		}
		markW := float32(math.Max(1.5, p.MarkWidth*scale))
		markCol := opaqueMix(bgRGB, inkRGB, e.markAlpha)

		if e.terminalSt == StateDone {
			// Tick: (17, 33) -> (27, 43) -> (47, 22)
			drawProgressPolyline(painter, [][2]float32{
				markPt(17, 33),
				markPt(27, 43),
				markPt(47, 22),
			}, e.markWrite, markW, markCol)
		} else {
			// Cross: stroke 1 (21,21)->(43,43), stroke 2 (43,21)->(21,43)
			t1 := math.Min(1, e.markWrite*2)
			if t1 > 0 {
				drawProgressPolyline(painter, [][2]float32{
					markPt(21, 21),
					markPt(43, 43),
				}, t1, markW, markCol)
			}
			if e.markWrite > 0.5 {
				t2 := (e.markWrite - 0.5) * 2
				drawProgressPolyline(painter, [][2]float32{
					markPt(43, 21),
					markPt(21, 43),
				}, t2, markW, markCol)
			}
		}
	}
}

func sampleAtFloat(pts []Pt, idx float64) Pt {
	n := len(pts)
	if n == 0 {
		return Pt{32, 32}
	}
	wrapped := math.Mod(idx, float64(n))
	if wrapped < 0 {
		wrapped += float64(n)
	}
	i0 := int(math.Floor(wrapped)) % n
	i1 := (i0 + 1) % n
	f := wrapped - math.Floor(wrapped)
	return Pt{
		X: pts[i0].X + (pts[i1].X-pts[i0].X)*f,
		Y: pts[i0].Y + (pts[i1].Y-pts[i0].Y)*f,
	}
}

func drawProgressPolyline(p *ui.Painter, pts [][2]float32, progress float64, width float32, col s.Color) {
	if len(pts) < 2 || progress <= 0 {
		return
	}
	if progress >= 1 {
		p.StrokePolyline(pts, width, col)
		return
	}
	total := 0.0
	lens := make([]float64, len(pts)-1)
	for i := 0; i < len(pts)-1; i++ {
		l := math.Hypot(float64(pts[i+1][0]-pts[i][0]), float64(pts[i+1][1]-pts[i][1]))
		lens[i] = l
		total += l
	}
	target := total * progress
	out := [][2]float32{pts[0]}
	acc := 0.0
	for i, l := range lens {
		if acc+l <= target {
			out = append(out, pts[i+1])
			acc += l
		} else {
			rem := target - acc
			frac := float32(0)
			if l > 1e-6 {
				frac = float32(rem / l)
			}
			out = append(out, [2]float32{
				pts[i][0] + (pts[i+1][0]-pts[i][0])*frac,
				pts[i][1] + (pts[i+1][1]-pts[i][1])*frac,
			})
			break
		}
	}
	if len(out) >= 2 {
		p.StrokePolyline(out, width, col)
	}
}

// Props configures a mounted Loader view.
type Props struct {
	Size      float32                          // square DIP size (default 20)
	ReplayRev *ui.Signal[int]                  // optional signal bumped to replay Done/Error
	Surface   func(tk *theme.Tokens) [3]uint8  // optional surface RGB for opaque mixing
	Ink       func(tk *theme.Tokens) [3]uint8  // optional ink RGB (default theme text)
}

// View mounts a shared 60fps Rose-curve loader bound to stateSig.
// The ticker stops automatically when settled (Done/Error complete or Idle) or unmounted.
func View(stateSig *ui.Signal[State], props Props) ui.Element {
	size := props.Size
	if size <= 0 {
		size = 20
	}
	eng := newEngine(stateSig.Peek())
	var box ui.Element

	stopCh := make(chan struct{})
	var stopOnce sync.Once
	stopTicker := func() {
		stopOnce.Do(func() { close(stopCh) })
	}

	var wakeMu sync.Mutex
	running := false

	startLoop := func() {
		wakeMu.Lock()
		if running {
			wakeMu.Unlock()
			return
		}
		running = true
		wakeMu.Unlock()

		go func() {
			defer func() {
				wakeMu.Lock()
				running = false
				wakeMu.Unlock()
			}()
			ticker := time.NewTicker(16 * time.Millisecond)
			defer ticker.Stop()
			last := time.Now()
			for {
				select {
				case <-stopCh:
					return
				case now := <-ticker.C:
					dt := now.Sub(last).Seconds()
					last = now
					keepGoing := eng.step(dt)
					mygo.RunOnMain(func() {
						box.Repaint()
					})
					if !keepGoing {
						return
					}
				}
			}
		}()
	}

	ui.Watch(stateSig.Get, func(next, _ State) {
		eng.setState(next, false)
		box.Repaint()
		if next != StateIdle {
			startLoop()
		}
	})
	ui.Watch(globalParamRev.Get, func(_, _ int) {
		eng.syncParams()
		box.Repaint()
		if stateSig.Peek() != StateIdle {
			startLoop()
		}
	})
	if props.ReplayRev != nil {
		ui.Watch(props.ReplayRev.Get, func(_, _ int) {
			eng.setState(stateSig.Peek(), true)
			box.Repaint()
			if stateSig.Peek() != StateIdle {
				startLoop()
			}
		})
	}
	ui.OnCleanup(stopTicker)

	if stateSig.Peek() != StateIdle {
		startLoop()
	}

	return ui.Box().Ref(&box).Style(
		s.Width(size),
		s.Height(size),
		s.NoShrink(true),
		s.Margin(1, 0, 0, 0), // 1px optical nudge to align with lowercase x-height (Section 6)
	).Draw(func(painter *ui.Painter, rect ui.Rect) {
		tk := theme.TokensOf()
		bg := defaultSurfaceRGB(tk)
		if props.Surface != nil {
			bg = props.Surface(tk)
		}
		ink := defaultInkRGB(tk)
		if props.Ink != nil {
			ink = props.Ink(tk)
		}
		eng.draw(painter, rect, bg, ink)
	})
}

func defaultSurfaceRGB(tk *theme.Tokens) [3]uint8 {
	if tk.Dark {
		return [3]uint8{34, 34, 38}
	}
	return [3]uint8{255, 255, 255}
}

func defaultInkRGB(tk *theme.Tokens) [3]uint8 {
	if tk.Dark {
		return [3]uint8{235, 235, 240}
	}
	return [3]uint8{28, 28, 32}
}
