package capture

import (
	"image"
	"image/color"
	"testing"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
)

func TestRefreshBaseFramePreservesCommandStackAndInvalidatesFilterCache(t *testing.T) {
	stack := annotate.NewCommandStack()
	rectID := stack.Add(annotate.Annotation{
		Kind:  annotate.KindRect,
		Start: annotate.Point{X: 5, Y: 6},
		End:   annotate.Point{X: 40, Y: 30},
		Style: annotate.Style{Color: color.NRGBA{R: 255, A: 255}, LineWidth: 3},
	})
	mosaicID := stack.Add(annotate.Annotation{
		Kind:      annotate.KindMosaic,
		Start:     annotate.Point{X: 10, Y: 10},
		End:       annotate.Point{X: 50, Y: 50},
		Style:     annotate.Style{Color: color.NRGBA{R: 255, A: 255}, LineWidth: 3},
		BlockSize: 10,
	})
	if rectID == "" || mosaicID == "" {
		t.Fatal("failed to seed annotation stack")
	}
	o := &Overlay{stack: stack}

	oldFrame := bridge.CaptureFrame{Image: solidNRGBA(80, 60, color.NRGBA{R: 10, G: 20, B: 30, A: 255}), DisplayID: 1, ScaleFactor: 2}
	if !o.applyRefreshedFrame(oldFrame) {
		t.Fatal("initial frame apply failed")
	}
	revBefore := o.frameRev
	genBefore := o.filterGeneration()
	oldFrameRev := revBefore

	freshFrame := bridge.CaptureFrame{Image: solidNRGBA(80, 60, color.NRGBA{R: 200, G: 180, B: 90, A: 255}), DisplayID: 1, ScaleFactor: 2}
	if !o.applyRefreshedFrame(freshFrame) {
		t.Fatal("refresh frame apply failed")
	}
	if o.frameRev != revBefore+1 {
		t.Fatalf("frameRev = %d, want %d", o.frameRev, revBefore+1)
	}
	if o.frameRev == oldFrameRev {
		t.Fatal("canvas frame revision did not change")
	}
	if o.filterGeneration() != genBefore+1 {
		t.Fatalf("filter generation = %d, want %d", o.filterGeneration(), genBefore+1)
	}
	current, rev := o.currentFrame()
	if rev != revBefore+1 || current.Image == nil || current.Image.NRGBAAt(0, 0).R != 200 {
		t.Fatalf("fresh frame not installed: rev=%d pixel=%+v", rev, current.Image.NRGBAAt(0, 0))
	}
	items := o.stack.Items()
	if len(items) != 2 {
		t.Fatalf("annotations lost after refresh: %d", len(items))
	}
	gotRect, ok := o.stack.Get(rectID)
	if !ok || gotRect.Kind != annotate.KindRect || gotRect.Start.X != 5 || gotRect.End.X != 40 {
		t.Fatalf("rect annotation mutated after refresh: %+v ok=%v", gotRect, ok)
	}
	gotMosaic, ok := o.stack.Get(mosaicID)
	if !ok || gotMosaic.Kind != annotate.KindMosaic || gotMosaic.BlockSize != 10 {
		t.Fatalf("mosaic annotation mutated after refresh: %+v ok=%v", gotMosaic, ok)
	}
}

func TestApplyRefreshedFrameRejectsClosedOrEmpty(t *testing.T) {
	o := &Overlay{closed: true}
	if o.applyRefreshedFrame(bridge.CaptureFrame{Image: solidNRGBA(4, 4, color.NRGBA{A: 255})}) {
		t.Fatal("closed overlay must reject refresh")
	}
	o = &Overlay{}
	if o.applyRefreshedFrame(bridge.CaptureFrame{}) {
		t.Fatal("empty frame must be rejected")
	}
}

func solidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
