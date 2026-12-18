package loader

import (
	"math"
)

// State represents one of the five semantic agent states.
type State int

const (
	StateIdle State = iota
	StateThinking
	StateWorking
	StateWaiting
	StateDone
	StateError
)

// String returns the human-readable state name.
func (s State) String() string {
	switch s {
	case StateThinking:
		return "Thinking"
	case StateWorking:
		return "Working"
	case StateWaiting:
		return "Waiting"
	case StateDone:
		return "Done"
	case StateError:
		return "Error"
	default:
		return "Idle"
	}
}

// Family identifies one of the parametric closed-curve families.
type Family string

const (
	FamilyRose         Family = "rose"
	FamilySuperellipse Family = "superellipse"
	FamilyLemniscate   Family = "lemniscate"
	FamilyRipple       Family = "ripple"
	FamilyKnot         Family = "knot"
	FamilySpirograph   Family = "spirograph"
	FamilyCircle       Family = "circle"
)

// AllFamilies lists all supported curve families in the tuning panel.
var AllFamilies = []Family{
	FamilyRose,
	FamilySuperellipse,
	FamilyLemniscate,
	FamilyRipple,
	FamilyKnot,
	FamilySpirograph,
	FamilyCircle,
}

// FamilyLabel returns a short display label for a curve family.
func FamilyLabel(f Family) string {
	switch f {
	case FamilyRose:
		return "Rose"
	case FamilySuperellipse:
		return "Superellipse"
	case FamilyLemniscate:
		return "Lemniscate"
	case FamilyRipple:
		return "Ripple"
	case FamilyKnot:
		return "Knot"
	case FamilySpirograph:
		return "Spirograph"
	case FamilyCircle:
		return "Circle"
	default:
		return string(f)
	}
}

// Pt is a 2D point in the 64x64 unit coordinate square centered at (32, 32).
type Pt struct {
	X, Y float64
}

// SampleCount is the fixed number of arc-length resampled points per closed curve.
const SampleCount = 240

// StateMotion holds per-state motion parameters.
type StateMotion struct {
	Speed float64 // units per second (10..200)
	Spin  float64 // radians per second (0..3)
	Trail float64 // share of curve length 0.05..0.80
	Guide float64 // guide strength multiplier 0.20..1.0
}

// Params holds all tunable parameters from Section 7, initialized to exact spec defaults.
type Params struct {
	Family Family

	Thinking StateMotion
	Working  StateMotion
	Waiting  StateMotion

	// Line styling (in 64-unit square coordinates)
	GuideWidth float64 // default 2.8
	GuideTone  float64 // default 0.16 (16% ink)
	HeadWidth  float64 // default 5.2
	FadeCurve  float64 // default 1.6
	WidthCurve float64 // default 1.1

	// State transitions
	MorphMs   float64 // default 520
	FadeOutMs float64 // default 240
	WriteMs   float64 // default 420
	MarkWidth float64 // default 4.8
	ShakeAmp  float64 // default 1.6

	// Rose petal parameter k per state (default 3 / 5 / 2 -> 3, 5, 4 petals)
	RoseKThinking float64
	RoseKWorking  float64
	RoseKWaiting  float64
}

// DefaultParams returns the exact specification defaults.
func DefaultParams() Params {
	return Params{
		Family: FamilyRose,
		Thinking: StateMotion{
			Speed: 60,
			Spin:  0,
			Trail: 0.28,
			Guide: 1.0,
		},
		Working: StateMotion{
			Speed: 96,
			Spin:  0.9,
			Trail: 0.22,
			Guide: 1.0,
		},
		Waiting: StateMotion{
			Speed: 26,
			Spin:  0,
			Trail: 0.42,
			Guide: 0.60,
		},
		GuideWidth:    2.8,
		GuideTone:     0.16,
		HeadWidth:     5.2,
		FadeCurve:     1.6,
		WidthCurve:    1.1,
		MorphMs:       520,
		FadeOutMs:     240,
		WriteMs:       420,
		MarkWidth:     4.8,
		ShakeAmp:      1.6,
		RoseKThinking: 3,
		RoseKWorking:  5,
		RoseKWaiting:  2,
	}
}

func (p Params) motionFor(st State) StateMotion {
	switch st {
	case StateWorking:
		return p.Working
	case StateWaiting:
		return p.Waiting
	default:
		return p.Thinking
	}
}

// SampleCurve returns SampleCount (240) points evenly spaced by arc length along
// the closed curve for (family, state) inside the 64x64 unit square, plus its
// total perimeter length in units.
func SampleCurve(p Params, st State) ([]Pt, float64) {
	raw := rawCurve(p, st, 720)
	return ResampleArcLength(raw, SampleCount)
}

func rawCurve(p Params, st State, n int) []Pt {
	const cx, cy = 32.0, 32.0
	pts := make([]Pt, n)
	switch p.Family {
	case FamilyCircle:
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			pts[i] = Pt{X: cx + 23*math.Cos(t), Y: cy + 23*math.Sin(t)}
		}
	case FamilyLemniscate:
		if st == StateWaiting {
			for i := 0; i < n; i++ {
				t := 2 * math.Pi * float64(i) / float64(n)
				pts[i] = Pt{X: cx + 23*math.Cos(t), Y: cy + 23*math.Sin(t)}
			}
			return pts
		}
		const a = 25.5
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			sinT, cosT := math.Sin(t), math.Cos(t)
			denom := 1 + sinT*sinT
			pts[i] = Pt{
				X: cx + a*cosT/denom,
				Y: cy + a*sinT*cosT/denom,
			}
		}
	case FamilySuperellipse:
		exp := 4.0
		rad := 22.0
		switch st {
		case StateWorking:
			exp = 2.0 / 3.0
			rad = 26.0
		case StateWaiting:
			exp = 2.0
			rad = 23.0
		}
		pow := 2.0 / exp
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			ct, stSin := math.Cos(t), math.Sin(t)
			pts[i] = Pt{
				X: cx + rad*sign(ct)*math.Pow(math.Abs(ct), pow),
				Y: cy + rad*sign(stSin)*math.Pow(math.Abs(stSin), pow),
			}
		}
	case FamilyRipple:
		waves, amp := 6.0, 4.0
		switch st {
		case StateWorking:
			waves, amp = 9.0, 4.5
		case StateWaiting:
			waves, amp = 3.0, 3.0
		}
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			r := 22.0 + amp*math.Sin(waves*t)
			pts[i] = Pt{X: cx + r*math.Cos(t), Y: cy + r*math.Sin(t)}
		}
	case FamilyKnot:
		if st == StateWaiting {
			for i := 0; i < n; i++ {
				t := 2 * math.Pi * float64(i) / float64(n)
				pts[i] = Pt{X: cx + 23*math.Cos(t), Y: cy + 23*math.Sin(t)}
			}
			return pts
		}
		pp, sc := 2.0, 8.6
		if st == StateWorking {
			pp, sc = 3.0, 8.4
		}
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / float64(n)
			pts[i] = Pt{
				X: cx + sc*(math.Sin(t)+2*math.Sin(pp*t)),
				Y: cy + sc*(math.Cos(t)-2*math.Cos(pp*t)),
			}
		}
	case FamilySpirograph:
		R, r, d := 5.0, 3.0, 5.0
		laps := 3.0
		switch st {
		case StateWorking:
			R, r, d = 7.0, 4.0, 6.0
			laps = 4.0
		case StateWaiting:
			R, r, d = 3.0, 1.0, 1.2
			laps = 1.0
		}
		maxR := (R - r) + d
		scale := 26.0 / maxR
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * laps * float64(i) / float64(n)
			x := (R-r)*math.Cos(t) + d*math.Cos((R-r)/r*t)
			y := (R-r)*math.Sin(t) - d*math.Sin((R-r)/r*t)
			pts[i] = Pt{X: cx + x*scale, Y: cy + y*scale}
		}
	default: // FamilyRose: r = 26 cos(k * theta)
		k := p.RoseKThinking
		switch st {
		case StateWorking:
			k = p.RoseKWorking
		case StateWaiting:
			k = p.RoseKWaiting
		}
		kInt := math.Round(k)
		if kInt < 1 {
			kInt = 1
		}
		// Odd integer k closes in [0, pi]; even integer k closes in [0, 2*pi].
		period := math.Pi
		if int(kInt)%2 == 0 {
			period = 2 * math.Pi
		}
		for i := 0; i < n; i++ {
			theta := period * float64(i) / float64(n)
			r := 26.0 * math.Cos(kInt*theta)
			pts[i] = Pt{
				X: cx + r*math.Cos(theta),
				Y: cy + r*math.Sin(theta),
			}
		}
	}
	return pts
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// ResampleArcLength resamples a closed polygon raw into count evenly spaced points
// by arc length, returning the resampled points and the total closed perimeter.
func ResampleArcLength(raw []Pt, count int) ([]Pt, float64) {
	n := len(raw)
	if n == 0 || count <= 0 {
		return nil, 0
	}
	cum := make([]float64, n+1)
	for i := 0; i < n; i++ {
		next := raw[(i+1)%n]
		dx := next.X - raw[i].X
		dy := next.Y - raw[i].Y
		cum[i+1] = cum[i] + math.Hypot(dx, dy)
	}
	total := cum[n]
	if total <= 1e-6 {
		out := make([]Pt, count)
		for i := range out {
			out[i] = raw[0]
		}
		return out, 0
	}
	out := make([]Pt, count)
	seg := 0
	for i := 0; i < count; i++ {
		target := total * float64(i) / float64(count)
		for seg < n-1 && cum[seg+1] < target {
			seg++
		}
		segLen := cum[seg+1] - cum[seg]
		frac := 0.0
		if segLen > 1e-9 {
			frac = (target - cum[seg]) / segLen
		}
		a := raw[seg]
		b := raw[(seg+1)%n]
		out[i] = Pt{
			X: a.X + (b.X-a.X)*frac,
			Y: a.Y + (b.Y-a.Y)*frac,
		}
	}
	return out, total
}
