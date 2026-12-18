package annotate

import (
	"fmt"
	"image"
	"sync"
)

// RegionCache caches locally computed filter regions (mosaic/blur).
type RegionCache struct {
	mu       sync.Mutex
	entries  map[string]*image.NRGBA
	maxItems int
	hits     int
	misses   int
}

// NewRegionCache creates a bounded region cache.
func NewRegionCache() *RegionCache {
	return &RegionCache{entries: make(map[string]*image.NRGBA), maxItems: 64}
}

// GetOrCompute returns a cached local region or computes and stores it.
func (c *RegionCache) GetOrCompute(key string, compute func() *image.NRGBA) *image.NRGBA {
	if c == nil {
		return compute()
	}
	c.mu.Lock()
	if img, ok := c.entries[key]; ok {
		c.hits++
		c.mu.Unlock()
		return img
	}
	c.misses++
	c.mu.Unlock()

	img := compute()
	c.mu.Lock()
	if c.maxItems <= 0 {
		c.maxItems = 64
	}
	if len(c.entries) >= c.maxItems {
		clear(c.entries)
	}
	c.entries[key] = img
	c.mu.Unlock()
	return img
}

// Invalidate clears every cached region.
func (c *RegionCache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// Stats returns cache hits and misses.
func (c *RegionCache) Stats() (hits, misses int) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses
}

func pixelBounds(r Rect, dstRect image.Rectangle) image.Rectangle {
	if r.W <= 0 || r.H <= 0 {
		return image.Rectangle{}
	}
	minX := int(floor(r.X))
	minY := int(floor(r.Y))
	maxX := int(ceil(r.X + r.W))
	maxY := int(ceil(r.Y + r.H))
	b := image.Rect(minX, minY, maxX, maxY).Intersect(image.Rect(0, 0, dstRect.Dx(), dstRect.Dy()))
	if b.Empty() {
		return image.Rectangle{}
	}
	return b
}

func (a Annotation) filterKey(r image.Rectangle) string {
	return fmt.Sprintf("%s|%s|%d,%d,%d,%d|%d|%d", a.ID, a.Kind, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), a.BlockSize, a.BlurRadius)
}

func renderFilter(dst *image.NRGBA, a Annotation, cache *RegionCache, cacheKey string) {
	r := pixelBounds(a.Bounds(), dst.Rect)
	if r.Empty() {
		return
	}
	compute := func() *image.NRGBA {
		region := cloneRegion(dst, r)
		switch a.Kind {
		case KindMosaic:
			pixelate(region, a.BlockSize)
		case KindBlur:
			gaussianBlur(region, a.BlurRadius)
		}
		return region
	}
	var region *image.NRGBA
	if cache != nil {
		region = cache.GetOrCompute(cacheKey+"|"+a.filterKey(r), compute)
	} else {
		region = compute()
	}
	copyRegionTo(dst, r, region)
}

func cloneRegion(dst *image.NRGBA, r image.Rectangle) *image.NRGBA {
	w, h := r.Dx(), r.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := dst.PixOffset(r.Min.X, r.Min.Y+y)
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], dst.Pix[srcOff:srcOff+w*4])
	}
	return out
}

func copyRegionTo(dst *image.NRGBA, r image.Rectangle, region *image.NRGBA) {
	w, h := r.Dx(), r.Dy()
	if region.Rect.Dx() < w || region.Rect.Dy() < h {
		w = min(w, region.Rect.Dx())
		h = min(h, region.Rect.Dy())
	}
	for y := 0; y < h; y++ {
		dstOff := dst.PixOffset(r.Min.X, r.Min.Y+y)
		srcOff := region.PixOffset(0, y)
		copy(dst.Pix[dstOff:dstOff+w*4], region.Pix[srcOff:srcOff+w*4])
	}
}

func pixelate(region *image.NRGBA, blockSize int) {
	if blockSize <= 0 {
		blockSize = 12
	}
	w, h := region.Rect.Dx(), region.Rect.Dy()
	for by := 0; by < h; by += blockSize {
		for bx := 0; bx < w; bx += blockSize {
			endX := min(bx+blockSize, w)
			endY := min(by+blockSize, h)
			var sumR, sumG, sumB, sumA int
			count := 0
			for y := by; y < endY; y++ {
				for x := bx; x < endX; x++ {
					c := region.NRGBAAt(x, y)
					sumR += int(c.R)
					sumG += int(c.G)
					sumB += int(c.B)
					sumA += int(c.A)
					count++
				}
			}
			if count == 0 {
				continue
			}
			avg := colorNRGBA(uint8(sumR/count), uint8(sumG/count), uint8(sumB/count), uint8(sumA/count))
			for y := by; y < endY; y++ {
				for x := bx; x < endX; x++ {
					region.SetNRGBA(x, y, avg)
				}
			}
		}
	}
}

func gaussianBlur(region *image.NRGBA, radius int) {
	if radius <= 0 {
		radius = 8
	}
	w, h := region.Rect.Dx(), region.Rect.Dy()
	if w == 0 || h == 0 {
		return
	}
	if radius > max(w, h) {
		radius = max(w, h)
	}
	kernel := gaussianKernel(radius)
	temp := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, a float64
			for k, weight := range kernel {
				sx := clampIndex(x+k-radius, 0, w-1)
				c := region.NRGBAAt(sx, y)
				r += float64(c.R) * weight
				g += float64(c.G) * weight
				b += float64(c.B) * weight
				a += float64(c.A) * weight
			}
			temp.SetNRGBA(x, y, colorNRGBA(clampByte(r), clampByte(g), clampByte(b), clampByte(a)))
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, a float64
			for k, weight := range kernel {
				sy := clampIndex(y+k-radius, 0, h-1)
				c := temp.NRGBAAt(x, sy)
				r += float64(c.R) * weight
				g += float64(c.G) * weight
				b += float64(c.B) * weight
				a += float64(c.A) * weight
			}
			region.SetNRGBA(x, y, colorNRGBA(clampByte(r), clampByte(g), clampByte(b), clampByte(a)))
		}
	}
}

func gaussianKernel(radius int) []float64 {
	size := radius*2 + 1
	kernel := make([]float64, size)
	sigma := float64(radius) / 2
	if sigma < 0.5 {
		sigma = 0.5
	}
	var sum float64
	for i := range kernel {
		d := float64(i - radius)
		w := exp(-(d * d) / (2 * sigma * sigma))
		kernel[i] = w
		sum += w
	}
	if sum > 0 {
		for i := range kernel {
			kernel[i] /= sum
		}
	}
	return kernel
}
