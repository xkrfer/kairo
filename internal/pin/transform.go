package pin

import "image"

func cloneNRGBA(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[srcOff:srcOff+w*4])
	}
	return out
}

// Rotate90CW rotates an NRGBA image 90 degrees clockwise.
func Rotate90CW(src *image.NRGBA) *image.NRGBA {
	if src == nil || src.Rect.Empty() {
		return nil
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.NRGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y)
			out.SetNRGBA(h-1-y, x, c)
		}
	}
	return out
}

// Rotate90CCW rotates an NRGBA image 90 degrees counter-clockwise.
func Rotate90CCW(src *image.NRGBA) *image.NRGBA {
	if src == nil || src.Rect.Empty() {
		return nil
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.NRGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y)
			out.SetNRGBA(y, w-1-x, c)
		}
	}
	return out
}

// FlipHorizontal mirrors an NRGBA image left to right.
func FlipHorizontal(src *image.NRGBA) *image.NRGBA {
	if src == nil || src.Rect.Empty() {
		return nil
	}
	out := cloneNRGBA(src)
	w, h := out.Rect.Dx(), out.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w/2; x++ {
			a := out.NRGBAAt(x, y)
			b := out.NRGBAAt(w-1-x, y)
			out.SetNRGBA(x, y, b)
			out.SetNRGBA(w-1-x, y, a)
		}
	}
	return out
}

// FlipVertical mirrors an NRGBA image top to bottom.
func FlipVertical(src *image.NRGBA) *image.NRGBA {
	if src == nil || src.Rect.Empty() {
		return nil
	}
	out := cloneNRGBA(src)
	_, h := out.Rect.Dx(), out.Rect.Dy()
	for y := 0; y < h/2; y++ {
		for x := 0; x < out.Rect.Dx(); x++ {
			a := out.NRGBAAt(x, y)
			b := out.NRGBAAt(x, h-1-y)
			out.SetNRGBA(x, y, b)
			out.SetNRGBA(x, h-1-y, a)
		}
	}
	return out
}

// ThumbnailSize returns the collapsed thumbnail dimensions with the short side
// fixed to shortSide while preserving aspect ratio.
func ThumbnailSize(width, height, shortSide float64) (float64, float64) {
	if width <= 0 || height <= 0 {
		return 1, 1
	}
	if shortSide <= 0 {
		shortSide = 96
	}
	var w, h float64
	if width <= height {
		w = shortSide
		h = shortSide * height / width
	} else {
		h = shortSide
		w = shortSide * width / height
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}
