package capture

import (
	"image"
	"image/color"
)

// Only the edge replaced by the last join is needed for recovery. Keep
// neither the previous long canvas nor the stream of display-sized frames.
type seamReview struct {
	join  stitchJoin
	edge  *image.NRGBA
	sigs  [][]byte
	delta int
}

func (s *Stitcher) rememberSeam(j stitchJoin) {
	y, sigs := s.height-s.frameHeight, s.lastSigs
	if j.prepend {
		y, sigs = 0, s.firstSigs
	}
	edge := image.NewNRGBA(image.Rect(0, 0, s.width, s.frameHeight))
	copy(edge.Pix, s.canvas.Pix[y*s.canvas.Stride:])
	s.review = &seamReview{join: j, edge: edge, sigs: sigs}
}

// Move the cut on the old edge, keeping the new frame's side of the
// seam fixed. Never expose rows outside the overlap or remove a whole step.
func (s *Stitcher) adjustSeam(delta int) bool {
	r := s.review
	if r == nil {
		return false
	}
	shift := r.join.shift + delta
	if delta < -32 || delta > min(32, r.join.margin) || shift < 1 || s.height+delta > s.opts.MaxHeight {
		return false
	}
	r.delta = delta
	return true
}

// Return the two strips adjacent to the cut, in output order. The rest of
// the canvas is unchanged. Preview and final rendering share these slices.
func (s *Stitcher) seamStrips() ([]byte, []byte) {
	r := s.review
	j, stride := r.join, s.canvas.Stride
	if j.prepend {
		return s.canvas.Pix[:(j.seam+j.shift)*stride], r.edge.Pix[(j.seam-r.delta)*stride:]
	}
	return r.edge.Pix[:(j.seam+j.shift+r.delta)*stride], s.canvas.Pix[(s.height-s.frameHeight+j.seam)*stride:]
}

func (s *Stitcher) resolveSeam(undo bool) {
	r := s.review
	if r == nil {
		return
	}
	if !undo && r.delta == 0 {
		return
	}
	a, b := s.seamStrips()
	if undo {
		a, b = r.edge.Pix, nil
		s.frames--
		if r.join.prepend {
			s.firstSigs = r.sigs
		} else {
			s.lastSigs = r.sigs
		}
	}
	stride := s.canvas.Stride
	remaining := s.height - r.join.shift - s.frameHeight
	s.height = remaining + (len(a)+len(b))/stride
	out := image.NewNRGBA(image.Rect(0, 0, s.width, s.height))
	if r.join.prepend {
		copy(out.Pix[len(a)+len(b):], s.canvas.Pix[len(s.canvas.Pix)-remaining*stride:])
	} else {
		copy(out.Pix[:remaining*stride], s.canvas.Pix)
	}
	base := 0
	if !r.join.prepend {
		base = remaining * stride
	}
	copy(out.Pix[base:], a)
	copy(out.Pix[base+len(a):], b)
	s.canvas = out
	s.canvasSigs = rowSignatures(out)
	s.review = nil
}

// Inspect a native-pixel crop without allocating another full-length image.
// Orange ticks only touch the preview, never the exported pixels.
func (s *Stitcher) seamPreview(across bool, column int) *image.NRGBA {
	if s.review == nil {
		return nil
	}
	a, b := s.seamStrips()
	w, depth := 680, 90
	if across {
		w, depth = 180, 340
	}
	w = min(w, s.width)
	x := min(max(0, column-w/2), s.width-w)
	stride := s.canvas.Stride
	before, after := min(depth, len(a)/stride), min(depth, len(b)/stride)
	out := image.NewNRGBA(image.Rect(0, 0, w, before+after))
	for y := range before + after {
		var row []byte
		if y < before {
			row = a[len(a)-(before-y)*stride:]
		} else {
			row = b[(y-before)*stride:]
		}
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], row[x*4:])
	}
	for i := range min(12, w/5) {
		for _, y := range []int{before - 1, before} {
			mark := color.NRGBA{R: 255, G: 135, A: 255}
			out.SetNRGBA(i, y, mark)
			out.SetNRGBA(w-i-1, y, mark)
		}
	}
	if across {
		return transpose(out)
	}
	return out
}
