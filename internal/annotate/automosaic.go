package annotate

import (
	"math"
	"regexp"
	"unicode/utf8"

	"github.com/xkrfer/kairo/internal/bridge"
)

// AutoMosaicOptions configures which sensitive entities Auto-Mosaic masks.
type AutoMosaicOptions struct {
	Phone       bool
	Email       bool
	IP          bool
	URL         bool
	IDCard      bool
	QR          bool
	Secret      bool
	Person      bool
	Avatar      bool
	Face        bool
	Strict      bool
	Style       MosaicStyle
	AvatarStyle MosaicStyle
	BlockSize   int
	BlurRadius  int
}

// DefaultAutoMosaicOptions enables common privacy categories out of the box.
func DefaultAutoMosaicOptions() AutoMosaicOptions {
	return AutoMosaicOptions{
		Phone:       true,
		Email:       true,
		IP:          true,
		URL:         true,
		IDCard:      true,
		QR:          true,
		Secret:      true,
		Person:      true,
		Avatar:      true,
		Face:        true,
		Strict:      false,
		Style:       MosaicBarcode,
		AvatarStyle: MosaicAvatar,
		BlockSize:   12,
		BlurRadius:  10,
	}
}

var (
	rePhone  = regexp.MustCompile(`(?:\+?\d{1,3}[\s\-]?)?(?:1[3-9]\d[\s\-]?\d{4}[\s\-]?\d{4}|\(?\d{3}\)?[\s\-]?\d{3}[\s\-]?\d{4})`)
	reEmail  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reIPv4   = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\b`)
	reURL    = regexp.MustCompile(`(?:https?://|www\.)[^\s<>"{}|\\^` + "`" + `\[\]]+`)
	reIDCard = regexp.MustCompile(`(?:\b[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]\b|\bsk-[A-Za-z0-9_\-]{12,}\b)`)
)

// DetectSensitiveRegions scans Vision OCR blocks and barcode bounds and returns
// individual KindMosaic annotations covering matched privacy spans.
func DetectSensitiveRegions(res bridge.OCRResult, imgW, imgH int, opts AutoMosaicOptions) []Annotation {
	if imgW <= 0 || imgH <= 0 {
		return nil
	}
	blockSize := opts.BlockSize
	if blockSize <= 0 {
		blockSize = 12
	}
	blurRadius := opts.BlurRadius
	if blurRadius <= 0 {
		blurRadius = 10
	}
	makeMask := func(x, y, w, h float64, category string) Annotation {
		padX := math.Max(4, h*0.14)
		padY := math.Max(3, h*0.12)
		x1 := math.Max(0, x-padX)
		y1 := math.Max(0, y-padY)
		x2 := math.Min(float64(imgW), x+w+padX)
		y2 := math.Min(float64(imgH), y+h+padY)
		return Annotation{
			Kind:         KindMosaic,
			Start:        Point{X: x1, Y: y1},
			End:          Point{X: x2, Y: y2},
			BlockSize:    blockSize,
			BlurRadius:   blurRadius,
			MosaicStyle:  opts.Style,
			AutoCategory: category,
		}
	}

	type matcher struct {
		enabled  bool
		category string
		re       *regexp.Regexp
	}
	matchers := []matcher{
		{opts.Email, "email", reEmail},
		{opts.URL, "url", reURL},
		{opts.IP, "ip", reIPv4},
		{opts.Phone, "phone", rePhone},
		{opts.IDCard, "id", reIDCard},
	}

	var out []Annotation
	for _, blk := range res.Blocks {
		if blk.Text == "" || blk.W <= 0 || blk.H <= 0 {
			continue
		}
		// Apple Vision uses bottom-left normalized coordinates.
		bx := blk.X * float64(imgW)
		by := (1.0 - blk.Y - blk.H) * float64(imgH)
		bw := blk.W * float64(imgW)
		bh := blk.H * float64(imgH)
		totalRunes := float64(utf8.RuneCountInString(blk.Text))
		if totalRunes <= 0 {
			continue
		}
		for _, m := range matchers {
			if !m.enabled {
				continue
			}
			locs := m.re.FindAllStringIndex(blk.Text, -1)
			for _, loc := range locs {
				startFrac := float64(utf8.RuneCountInString(blk.Text[:loc[0]])) / totalRunes
				endFrac := float64(utf8.RuneCountInString(blk.Text[:loc[1]])) / totalRunes
				sx := bx + bw*startFrac
				sw := math.Max(8, bw*(endFrac-startFrac))
				out = append(out, makeMask(sx, by, sw, bh, m.category))
			}
		}
	}
	if opts.QR {
		for _, code := range res.CodeBounds {
			if code.W <= 0 || code.H <= 0 {
				continue
			}
			cx := code.X * float64(imgW)
			cy := (1.0 - code.Y - code.H) * float64(imgH)
			cw := code.W * float64(imgW)
			ch := code.H * float64(imgH)
			out = append(out, makeMask(cx, cy, cw, ch, "qr"))
		}
	}
	return out
}
