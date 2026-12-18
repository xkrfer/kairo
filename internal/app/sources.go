package app

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/loader"
)

func (c *Coordinator) BatchOCR() {
	go func() {
		paths, err := bridge.PickImageFiles(c.ctx)
		if err != nil {
			c.reportStatusKey(i18n.TrayStatusActionFailed)
			return
		}
		if len(paths) == 0 {
			return
		}
		mygo.RunOnMain(func() {
			c.scanBatch(len(paths), func(ctx context.Context, i int) (*image.NRGBA, error) {
				return bridge.ReadImageFile(ctx, paths[i], 128<<20)
			})
		})
	}()
}

// Explicit local batch recognition never consults the configured cloud OCR engine.
func (c *Coordinator) scanBatch(count int, load func(context.Context, int) (*image.NRGBA, error)) {
	if count <= 0 || c.ctx.Err() != nil {
		return
	}
	c.selectionGen.Add(1)
	tr := c.bundle.TNow
	ctx, gen := c.panel.Start(c.ctx, tr(i18n.BatchOCR), "")
	go func() {
		defer c.panel.Finish(gen)
		failed := false
		for i := 0; i < count; i++ {
			if ctx.Err() != nil {
				return
			}
			c.panel.SetPhase(gen, loader.StateWorking, fmt.Sprintf("%s %d/%d", tr(i18n.PanelRecognizing), i+1, count))
			img, err := load(ctx, i)
			var result bridge.OCRResult
			if err == nil {
				result, err = bridge.RecognizeImage(ctx, img)
			}
			if ctx.Err() != nil {
				return
			}
			text := formatOCRText(result)
			if err != nil {
				failed = true
				text = tr(i18n.PanelOCRFailed)
			} else if strings.TrimSpace(text) == "" {
				text = tr(i18n.PanelNoText)
			}
			c.panel.Append(gen, fmt.Sprintf("[%d/%d]\n%s\n\n", i+1, count, text))
		}
		if failed {
			c.panel.SetPhase(gen, loader.StateError, tr(i18n.ReviewScan))
		} else {
			c.panel.SetPhase(gen, loader.StateDone, tr(i18n.PanelDone))
		}
	}()
}

func (c *Coordinator) dragImage(img *image.NRGBA) transfer.Data {
	mark := annotate.Watermark(c.Config().Output.Watermark, time.Now())
	return transfer.New(transfer.NewItem(transfer.Lazy(transfer.FileList, func() ([]byte, error) {
		out := img
		if mark != nil {
			out = (capture.Selection{Image: img, Watermark: mark}).Render()
		}
		path, err := temporaryPNG(out)
		if err != nil {
			return nil, err
		}
		data, err := transfer.FileData(path)
		if err != nil {
			return nil, err
		}
		return data.Read(transfer.FileList)
	})))
}
