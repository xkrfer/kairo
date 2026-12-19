package main

import (
	"sort"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

type shortcutHost interface {
	Register(string, func()) error
	Unregister(string)
}
type bindings map[string]func()

func desiredBindings(c *app.Coordinator, sc app.ShortcutConfig, custom []ai.Action) bindings {
	b := bindings{
		sc.Capture: c.StartCapture, sc.ScreenshotTranslate: c.StartScreenshotTranslate,
		sc.GrabTranslate: c.TranslateSelection, sc.SilentOCR: c.StartSilentOCR,
		sc.ScreenshotAI: c.StartScreenshotAI, sc.PinFromClipboard: c.PinFromClipboard,
		sc.TogglePins: func() { c.TogglePins() }, sc.Repeat: c.RepeatCapture,
		sc.LongShot: c.StartLongShot, sc.RecordArea: c.StartRecording, sc.Shelf: c.ShowShelf,
		sc.ManualTranslation: c.ManualTranslation, sc.Delay: func() { c.DelayCapture(5) },
		sc.FullScreen: func() { c.QuickCapture(false) },
		sc.Captions:   c.ToggleCaptions, sc.CaptionPause: c.PauseCaptions,
		sc.CaptionLock: c.LockCaptions, sc.CaptionMode: c.CycleCaptions,
	}
	delete(b, "")
	for _, act := range custom {
		if !act.SupportsText || ai.IsBuiltinActionID(act.ID) {
			continue
		}
		if key, err := app.NormalizeShortcut(act.Shortcut); err == nil && key != "" && b[key] == nil {
			b[key] = func() { c.RunCustomActionOnSelection(act.ID) }
		}
	}
	return b
}

// The main thread owns all bindings. A handler dispatches through its key,
// so swapping two actions never gives up either system registration.
type shortcutRegistry struct {
	host    shortcutHost
	live    bindings
	missing []string
}

func (r *shortcutRegistry) prepare(next bindings) (finish func(bool), failed []string) {
	var added []string
	for key := range next {
		if r.live[key] != nil {
			continue
		}
		if err := r.host.Register(key, func() {
			if fn := r.live[key]; fn != nil {
				fn()
			}
		}); err != nil {
			failed = append(failed, key)
			delete(next, key)
		} else {
			added = append(added, key)
		}
	}
	sort.Strings(failed)
	return func(commit bool) {
		if !commit {
			for _, key := range added {
				r.host.Unregister(key)
			}
			return
		}
		for key := range r.live {
			if next[key] == nil {
				r.host.Unregister(key)
			}
		}
		r.live = next
		r.missing = failed
	}, failed
}
