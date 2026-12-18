package capture

import (
	"image"
	"math"
)

// ResizeScalePercent scales img by percent (e.g. 50 = half width & height).
// Percent <= 0 or == 100 returns a copy of img unchanged.
func ResizeScalePercent(img *image.NRGBA, percent int) *image.NRGBA {
	if img == nil || img.Rect.Empty() {
		return img
	}
	if percent <= 0 || percent == 100 {
		return img
	}
	if percent < 10 {
		percent = 10
	}
	if percent > 400 {
		percent = 400
	}
	srcW := img.Rect.Dx()
	srcH := img.Rect.Dy()
	dstW := int(math.Round(float64(srcW) * float64(percent) / 100.0))
	dstH := int(math.Round(float64(srcH) * float64(percent) / 100.0))
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	return ResizeImage(img, dstW, dstH)
}

// ResizeImage resizes img to dstW x dstH using high-quality bilinear/area filtering.
func ResizeImage(img *image.NRGBA, dstW, dstH int) *image.NRGBA {
	if img == nil || img.Rect.Empty() || dstW <= 0 || dstH <= 0 {
		return nil
	}
	srcW := img.Rect.Dx()
	srcH := img.Rect.Dy()
	if srcW == dstW && srcH == dstH {
		out := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
		for y := 0; y < dstH; y++ {
			srcOff := (y+img.Rect.Min.Y-img.Rect.Min.Y)*img.Stride + 0
			copy(out.Pix[y*out.Stride:y*out.Stride+dstW*4], img.Pix[srcOff:srcOff+srcW*4])
		}
		return out
	}

	out := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*scaleY - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y0 >= srcH {
			y0 = srcH - 1
		}
		if y1 >= srcH {
			y1 = srcH - 1
		}
		fy := sy - float64(y0)
		if fy < 0 {
			fy = 0
		}
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*scaleX - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x0 >= srcW {
				x0 = srcW - 1
			}
			if x1 >= srcW {
				x1 = srcW - 1
			}
			fx := sx - float64(x0)
			if fx < 0 {
				fx = 0
			}

			i00 := y0*img.Stride + x0*4
			i10 := y0*img.Stride + x1*4
			i01 := y1*img.Stride + x0*4
			i11 := y1*img.Stride + x1*4

			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy

			a00 := float64(img.Pix[i00+3])
			a10 := float64(img.Pix[i10+3])
			a01 := float64(img.Pix[i01+3])
			a11 := float64(img.Pix[i11+3])

			a := a00*w00 + a10*w10 + a01*w01 + a11*w11
			dstOff := y*out.Stride + x*4
			if a <= 0.001 {
				out.Pix[dstOff] = 0
				out.Pix[dstOff+1] = 0
				out.Pix[dstOff+2] = 0
				out.Pix[dstOff+3] = 0
				continue
			}
			r := (float64(img.Pix[i00])*a00*w00 + float64(img.Pix[i10])*a10*w10 + float64(img.Pix[i01])*a01*w01 + float64(img.Pix[i11])*a11*w11) / a
			g := (float64(img.Pix[i00+1])*a00*w00 + float64(img.Pix[i10+1])*a10*w10 + float64(img.Pix[i01+1])*a01*w01 + float64(img.Pix[i11+1])*a11*w11) / a
			b := (float64(img.Pix[i00+2])*a00*w00 + float64(img.Pix[i10+2])*a10*w10 + float64(img.Pix[i01+2])*a01*w01 + float64(img.Pix[i11+2])*a11*w11) / a

			out.Pix[dstOff] = clampByte(r)
			out.Pix[dstOff+1] = clampByte(g)
			out.Pix[dstOff+2] = clampByte(b)
			out.Pix[dstOff+3] = clampByte(a)
		}
	}
	return out
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
