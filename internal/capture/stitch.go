package capture

import (
	"bytes"
	"errors"
	"image"
	"math"
)

const (
	// DefaultStitchMaxFrames is the hard upper bound on captured frames.
	DefaultStitchMaxFrames = 200
	// DefaultStitchMaxHeight is the hard upper bound on stitched pixel height.
	DefaultStitchMaxHeight  = 60000
	defaultStitchRowSamples = 16
	defaultStitchMaxRows    = 160
)

var (
	// ErrStitchEmptyFrame is returned for a nil or empty input frame.
	ErrStitchEmptyFrame = errors.New("stitch: empty frame")
	// ErrStitchSizeMismatch is returned when a frame differs from the canvas size.
	ErrStitchSizeMismatch = errors.New("stitch: frame size mismatch")
	// ErrStitchMaxFrames is returned when the frame count hard limit is reached.
	ErrStitchMaxFrames = errors.New("stitch: maximum frame limit reached")
	// ErrStitchMaxHeight is returned when appending would exceed the height limit.
	ErrStitchMaxHeight = errors.New("stitch: maximum height limit reached")
	// ErrStitchNoOverlap is returned when no vertical overlap can be matched.
	ErrStitchNoOverlap = errors.New("stitch: no vertical overlap found")
	ErrStitchAmbiguous = errors.New("stitch: repeated content has multiple plausible offsets")
)

// StitchOptions tunes Stitcher. Zero values use the defaults.
type StitchOptions struct {
	Bidirectional  bool
	ReviewSeam     bool
	MaxFrames      int
	MaxHeight      int
	MinOverlap     int
	MatchThreshold float64
}

func (o StitchOptions) withDefaults() StitchOptions {
	if o.MaxFrames <= 0 || o.MaxFrames > DefaultStitchMaxFrames {
		o.MaxFrames = DefaultStitchMaxFrames
	}
	if o.MaxHeight <= 0 || o.MaxHeight > DefaultStitchMaxHeight {
		o.MaxHeight = DefaultStitchMaxHeight
	}
	if o.MinOverlap <= 0 {
		o.MinOverlap = 16
	}
	if o.MatchThreshold <= 0 {
		o.MatchThreshold = 14
	}
	return o
}

// StitchAddResult reports what one Add call did.
type StitchAddResult struct {
	Offset     int
	Duplicate  bool
	FrameCount int
	Height     int
}

// Stitcher vertically stitches scrolling screenshots using sampled row strip
// similarity (normalized SAD) to detect vertical offsets and crop overlaps.
type Stitcher struct {
	opts        StitchOptions
	canvas      *image.NRGBA
	width       int
	height      int
	frameHeight int
	frames      int
	firstSigs   [][]byte
	canvasSigs  [][]byte
	lastSigs    [][]byte
	duplicates  int
	review      *seamReview
}

// NewStitcher creates a stitcher with normalized options and hard caps.
func NewStitcher(opts StitchOptions) *Stitcher {
	return &Stitcher{opts: opts.withDefaults()}
}

// Width returns the stitched canvas width.
func (s *Stitcher) Width() int {
	if s == nil {
		return 0
	}
	return s.width
}

// Height returns the current stitched canvas height.
func (s *Stitcher) Height() int {
	if s == nil {
		return 0
	}
	return s.height
}

// FrameCount returns the number of accepted (distinct) frames.
func (s *Stitcher) FrameCount() int {
	if s == nil {
		return 0
	}
	return s.frames
}

// Duplicates returns how many static duplicate frames were ignored.
func (s *Stitcher) Duplicates() int {
	if s == nil {
		return 0
	}
	return s.duplicates
}

// Reset drops the canvas and frame state.
func (s *Stitcher) Reset() {
	if s == nil {
		return
	}
	s.canvas = nil
	s.width = 0
	s.height = 0
	s.frameHeight = 0
	s.frames = 0
	s.firstSigs = nil
	s.canvasSigs = nil
	s.lastSigs = nil
	s.duplicates = 0
	s.review = nil
}

// Image returns a tight copy of the current stitched canvas.
func (s *Stitcher) Image() *image.NRGBA {
	if s == nil || s.canvas == nil {
		return nil
	}
	return copyNRGBA(s.canvas)
}

// Add processes one frame. The first frame seeds the canvas; identical static
// frames are ignored. Join inside the moving overlap so fixed bars appear once.
func (s *Stitcher) Add(img *image.NRGBA) (StitchAddResult, error) {
	if s == nil {
		return StitchAddResult{}, ErrStitchEmptyFrame
	}
	if img == nil || img.Rect.Empty() {
		return StitchAddResult{}, ErrStitchEmptyFrame
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= 0 || h <= 0 {
		return StitchAddResult{}, ErrStitchEmptyFrame
	}
	if s.canvas == nil {
		if h > s.opts.MaxHeight {
			return StitchAddResult{}, ErrStitchMaxHeight
		}
		s.canvas = copyNRGBA(img)
		s.width = w
		s.height = h
		s.frameHeight = h
		s.frames = 1
		s.lastSigs = rowSignatures(img)
		s.firstSigs = s.lastSigs
		s.canvasSigs = s.lastSigs
		return StitchAddResult{FrameCount: s.frames, Height: s.height}, nil
	}
	if w != s.width || h != s.frameHeight {
		return StitchAddResult{}, ErrStitchSizeMismatch
	}
	if s.frames >= s.opts.MaxFrames {
		return StitchAddResult{}, ErrStitchMaxFrames
	}

	sigs := rowSignatures(img)
	// Static duplicate frame: identical (or nearly identical) row signatures.
	if rowSigDiff(s.lastSigs, sigs, 0, h) <= 1.5 || s.opts.Bidirectional && (rowSigDiff(s.firstSigs, sigs, 0, h) <= 1.5 || s.revisited(sigs)) {
		s.duplicates++
		return StitchAddResult{Duplicate: true, FrameCount: s.frames, Height: s.height}, nil
	}

	// Compare both outer edges, never the most recent scroll position. A
	// reversal inside the existing canvas must not append the same rows again.
	join, err := s.match(img, sigs, false)
	if s.opts.Bidirectional {
		head, headErr := s.match(img, sigs, true)
		if headErr != ErrStitchNoOverlap {
			// A weak match in the opposite direction is common in text and
			// patterned backgrounds. Only prefer a decisively cleaner seam.
			if err == ErrStitchNoOverlap || head.score+max(.15, head.score*.5) < join.score {
				join, err = head, headErr
			} else if join.score+max(.15, join.score*.5) >= head.score {
				return StitchAddResult{}, ErrStitchAmbiguous
			}
		}
	}
	if err != nil {
		return StitchAddResult{}, err
	}
	newHeight := s.height + join.shift
	if newHeight > s.opts.MaxHeight {
		return StitchAddResult{}, ErrStitchMaxHeight
	}
	if s.opts.ReviewSeam {
		s.rememberSeam(join)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, newHeight))
	rows := make([][]byte, newHeight)
	first, last, base := 0, h, 0
	offset := join.shift
	if join.prepend {
		last = join.seam + join.shift
		copy(out.Pix[last*out.Stride:], s.canvas.Pix[join.seam*out.Stride:])
		copy(rows[last:], s.canvasSigs[join.seam:])
		s.firstSigs = sigs
		offset = -offset
	} else {
		first, base = join.seam, newHeight-h
		cut := (base + first) * out.Stride
		copy(out.Pix[:cut], s.canvas.Pix[:cut])
		copy(rows[:base+first], s.canvasSigs[:base+first])
		s.lastSigs = sigs
	}
	for row := first; row < last; row++ {
		rows[base+row] = sigs[row]
		src := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+row)
		dst := (base + row) * out.Stride
		copy(out.Pix[dst:dst+out.Stride], img.Pix[src:src+out.Stride])
	}
	s.canvas, s.height = out, newHeight
	s.canvasSigs = rows
	s.frames++
	return StitchAddResult{Offset: offset, FrameCount: s.frames, Height: newHeight}, nil
}

// When returning through a captured page, the middle of the viewport may
// already be present even though neither end matches. Verify the whole band
// before considering approximate edge matches (e.g. regularly spaced rows).
func (s *Stitcher) revisited(sigs [][]byte) bool {
	h := len(sigs)
	if s.height <= h || h < 8 {
		return false
	}
	lo, hi := h/4, h-h/4
	anchor := lo
	for anchor < hi && bytes.Equal(sigs[lo], sigs[anchor]) {
		anchor++
	}
	if anchor == hi {
		return false
	}
	for start := 1; start < s.height-h; start++ {
		if !bytes.Equal(s.canvasSigs[start+anchor], sigs[anchor]) {
			continue
		}
		match := true
		for y := lo; y < hi; y++ {
			if !bytes.Equal(s.canvasSigs[start+y], sigs[y]) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

type stitchJoin struct {
	shift, seam int
	margin      int // extra rows available before the fixed bars or minimum overlap
	prepend     bool
	score       float64
}

func (s *Stitcher) match(img *image.NRGBA, sigs [][]byte, prepend bool) (stitchJoin, error) {
	a, b := s.lastSigs, sigs
	if prepend {
		a, b = sigs, s.firstSigs
	}
	h := len(a)
	// Only compare the scrolling band. Matching blank margins can make this
	// estimate conservative; the seam is always inside the verified overlap.
	top, end := 0, h
	for top < end && bytes.Equal(a[top], b[top]) {
		top++
	}
	for end > top && bytes.Equal(a[end-1], b[end-1]) {
		end--
	}
	prev, cur := movingColumns(a[top:end], b[top:end])
	band := len(cur)
	minOverlap := s.opts.MinOverlap
	if minOverlap >= h {
		minOverlap = maxInt(1, h/4)
	}
	if band <= minOverlap {
		return stitchJoin{}, ErrStitchNoOverlap
	}
	bestShift := 0
	bestDiff := math.Inf(1)
	scores := make([]float64, band-minOverlap)
	for shift := 1; shift <= band-minOverlap; shift++ {
		diff := rowSigDiff(prev, cur, shift, band)
		scores[shift-1] = diff
		if diff < bestDiff {
			bestDiff = diff
			bestShift = shift
		}
	}
	if bestShift == 0 || bestDiff > s.opts.MatchThreshold || bestDiff >= rowSigDiff(prev, cur, 0, band)*0.85 {
		return stitchJoin{}, ErrStitchNoOverlap
	}
	// A periodic list can match several offsets perfectly. Keep the last
	// accepted frame as the anchor rather than silently dropping whole rows.
	var candidates []int
	for i, score := range scores {
		if score <= bestDiff+max(.15, bestDiff*.08) {
			candidates = append(candidates, i+1)
		}
	}
	if len(candidates) > 1 {
		// Check unsampled details (e.g. a line number between columns).
		// Only break a tie on one exact match; bound the extra pixel work.
		if len(candidates) > 12 {
			return stitchJoin{score: bestDiff}, ErrStitchAmbiguous
		}
		bestShift = 0
		for _, shift := range candidates {
			if s.exactOverlap(img, top, end, shift, prepend) {
				if bestShift != 0 {
					return stitchJoin{score: bestDiff}, ErrStitchAmbiguous
				}
				bestShift = shift
			}
		}
		if bestShift == 0 {
			return stitchJoin{score: bestDiff}, ErrStitchAmbiguous
		}
	}
	overlap := band - bestShift
	return stitchJoin{shift: bestShift, seam: top + overlap/2, margin: min(overlap/2, overlap-minOverlap), prepend: prepend, score: bestDiff}, nil
}

// Fixed side panels distort the overlap score. Exclude only contiguous
// stationary edge samples, keeping the complete pixel rows for the output.
func movingColumns(a, b [][]byte) ([][]byte, [][]byte) {
	if len(a) == 0 {
		return a, b
	}
	stationary := func(x int) bool {
		for y := range a {
			if !bytes.Equal(a[y][x:x+3], b[y][x:x+3]) {
				return false
			}
		}
		return true
	}
	l, r := 0, len(a[0])
	for l < r && stationary(l) {
		l += 3
	}
	for r > l && stationary(r-3) {
		r -= 3
	}
	if r-l < 12 || r-l == len(a[0]) {
		return a, b
	}
	trim := func(rows [][]byte) [][]byte {
		out := make([][]byte, len(rows))
		for i, row := range rows {
			out[i] = row[l:r]
		}
		return out
	}
	return trim(a), trim(b)
}

func (s *Stitcher) exactOverlap(img *image.NRGBA, top, end, shift int, prepend bool) bool {
	for y := top; y < end-shift; y++ {
		cy, iy := s.height-s.frameHeight+y+shift, y
		if prepend {
			cy, iy = y, y+shift
		}
		a := s.canvas.PixOffset(0, cy)
		b := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+iy)
		if !bytes.Equal(s.canvas.Pix[a:a+4*s.width], img.Pix[b:b+4*s.width]) {
			return false
		}
	}
	return true
}

func copyNRGBA(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[srcOff:srcOff+w*4])
	}
	return out
}

func rowSignatures(img *image.NRGBA) [][]byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	samples := defaultStitchRowSamples
	if w < samples {
		samples = w
	}
	sigLen := samples * 3
	sigs := make([][]byte, h)
	for y := 0; y < h; y++ {
		row := make([]byte, sigLen)
		srcRow := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		for i := 0; i < samples; i++ {
			x := 0
			if samples > 1 {
				x = i * (w - 1) / (samples - 1)
			}
			off := srcRow + x*4
			row[i*3] = img.Pix[off]
			row[i*3+1] = img.Pix[off+1]
			row[i*3+2] = img.Pix[off+2]
		}
		sigs[y] = row
	}
	return sigs
}

// rowSigDiff computes normalized mean absolute difference between prev rows
// shifted by shift (prev[shift+i]) and cur rows (cur[i]) over the overlap.
func rowSigDiff(prev, cur [][]byte, shift, height int) float64 {
	overlap := height - shift
	if overlap <= 0 || shift < 0 || len(prev) < height || len(cur) < height {
		return math.Inf(1)
	}
	step := 1
	if overlap > defaultStitchMaxRows {
		step = overlap / defaultStitchMaxRows
		if step < 1 {
			step = 1
		}
	}
	total := 0.0
	count := 0
	for i := 0; i < overlap; i += step {
		a := prev[shift+i]
		b := cur[i]
		if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
			return math.Inf(1)
		}
		for j := range a {
			d := int(a[j]) - int(b[j])
			if d < 0 {
				d = -d
			}
			total += float64(d)
		}
		count += len(a)
	}
	if count == 0 {
		return math.Inf(1)
	}
	return total / float64(count)
}
