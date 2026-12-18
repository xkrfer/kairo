package app

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestShelfJoinOrderPaddingAndLimits(t *testing.T) {
	a := image.NewNRGBA(image.Rect(2, 1, 4, 4))
	b := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	a.SetNRGBA(2, 1, color.NRGBA{R: 255, A: 255})
	b.SetNRGBA(0, 0, color.NRGBA{G: 255, A: 255})
	items := []*image.NRGBA{b, a}
	h := joinImages(items, true, 60)
	v := joinImages(items, false, 48)
	if h == nil || h.Rect != image.Rect(0, 0, 5, 3) || h.NRGBAAt(3, 0).R != 255 || h.NRGBAAt(0, 1).A != 0 {
		t.Fatal("horizontal alignment")
	}
	if v == nil || v.Rect != image.Rect(0, 0, 3, 4) || v.NRGBAAt(0, 0).G != 255 || v.NRGBAAt(0, 1).R != 255 {
		t.Fatal("vertical alignment")
	}
	if joinImages(items, true, 59) != nil || joinImages(items, false, 47) != nil {
		t.Fatal("allocated over budget")
	}
}

func TestCanceledCountdownIgnoresQueuedTick(t *testing.T) {
	var ticks []int
	d := &countdown{deadline: time.Now().Add(-time.Second)}
	c := &Coordinator{ctx: context.Background(), delay: d, OnCountdown: func(n int) { ticks = append(ticks, n) }}
	c.CancelDelay()
	c.CancelDelay()
	c.tickDelay(d)
	if c.captureGen.Load() != 0 || len(ticks) != 1 || ticks[0] != 0 {
		t.Fatal("stale tick scheduled a capture")
	}
}

func TestShelfViewSelectionAndActions(t *testing.T) {
	items := []*image.NRGBA{
		image.NewNRGBA(image.Rect(0, 0, 1280, 720)),
		image.NewNRGBA(image.Rect(0, 0, 800, 600)),
	}
	var joinedAcross bool
	var joinedCount, collageCount, batchCount int
	rev := ui.NewSignal(0)
	tr := i18n.NewManager("zh-CN", nil).TNow
	view, _ := shelfView(rev, tr, shelfActions{
		items:    func() []*image.NRGBA { return items },
		batchOCR: func(imgs []*image.NRGBA) { batchCount = len(imgs) },
		joinImages: func(imgs []*image.NRGBA, across bool) {
			joinedCount = len(imgs)
			joinedAcross = across
		},
		openCollage: func(imgs []*image.NRGBA) { collageCount = len(imgs) },
		removeImage: func(img *image.NRGBA) {
			for i, cur := range items {
				if cur == img {
					items = append(items[:i], items[i+1:]...)
					break
				}
			}
		},
		copyImage:   func(*image.NRGBA) {},
		pinImage:    func(*image.NRGBA) {},
		editImage:   func(*image.NRGBA) {},
		saveImage:   func(*image.NRGBA) {},
		ocrImage:    func(*image.NRGBA) {},
		closeWindow: func() {},
	})
	v := ui.NewTester(view, 760, 540)
	defer v.Close()
	if !v.HasText("2 / 10") {
		t.Fatalf("missing count badge: %v", v.Texts())
	}
	if err := v.Click("全选"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if !v.HasText("已选 2 张") {
		t.Fatalf("select all failed: %v", v.Texts())
	}
	if err := v.Click("批量识别"); err != nil || batchCount != 2 {
		t.Fatalf("batch OCR failed: %v %d", err, batchCount)
	}
	if err := v.Click("横向拼接"); err != nil || joinedCount != 2 || !joinedAcross {
		t.Fatalf("join across failed: %v %d %v", err, joinedCount, joinedAcross)
	}
	if err := v.Click("拼图预览"); err != nil || collageCount != 2 {
		t.Fatalf("collage failed: %v %d", err, collageCount)
	}
}
