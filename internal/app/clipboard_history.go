package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	clip "github.com/xkrfer/kairo/internal/clipboard"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/spacing"
)

const clipboardPageSize = 60

// --- watcher plumbing ----------------------------------------------------

type clipboardService struct {
	store     *clip.Store
	filter    *clip.Filter
	suppress  *clip.Suppressor
	frontmost func() int32
	write     func(clip.Entry, bool) error // (entry, textOnly)
	paste     func(int32) bridge.HistoryPasteResult
	sample    func() (bridge.ClipboardSamplePayload, bool, error)
	toast     func(string)
	started   atomic.Bool
}

func (svc *clipboardService) pollOnce() {
	if svc == nil || svc.store == nil || svc.filter == nil || !svc.filter.Enabled() {
		return
	}
	p, changed, err := svc.sample()
	if err != nil || !changed || p.Suppressed || p.Internal || p.Kind == "" {
		return
	}
	if svc.suppress != nil && svc.suppress.ShouldDrop(p.ChangeCount) {
		return
	}
	sample := clip.Sample{
		Text:       p.Text,
		URLs:       p.URLs,
		Types:      p.Types,
		SourceApp:  p.SourceApp,
		SourceName: p.SourceName,
		Internal:   p.Internal,
	}
	switch p.Kind {
	case "image":
		sample.Kind = clip.KindImage
		sample.ImagePNG = p.DecodeSampleImageBase64()
	case "file":
		sample.Kind = clip.KindFile
	default:
		sample.Kind = clip.KindText
	}
	if !svc.filter.Accept(sample) {
		return
	}
	_, _ = svc.store.Add(sample)
}

func (svc *clipboardService) startWatcher(ctx context.Context) {
	if !svc.started.CompareAndSwap(false, true) {
		return
	}
	go func() {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				svc.pollOnce()
			}
		}
	}()
}

// --- coordinator wiring --------------------------------------------------

func (c *Coordinator) initClipboardHistory(cfg Config) {
	if c.clipSvc != nil {
		return
	}
	key, err := ClipboardKey()
	if err != nil {
		return
	}
	dir, err := ClipboardDir()
	if err != nil {
		return
	}
	store, err := clip.NewStore(clip.Options{
		Dir:        dir,
		Key:        key,
		MaxEntries: cfg.ClipboardHistory.MaxEntries,
		MaxAgeDays: cfg.ClipboardHistory.MaxAgeDays,
	})
	if err != nil {
		return
	}
	svc := &clipboardService{
		store:     store,
		filter:    clip.NewFilter(cfg.ClipboardHistory.IgnoreApps),
		suppress:  &clip.Suppressor{},
		frontmost: func() int32 { return bridge.FrontmostPID(c.ctx) },
		sample:    func() (bridge.ClipboardSamplePayload, bool, error) { return bridge.ClipboardSampleHistory(c.ctx) },
		paste:     func(pid int32) bridge.HistoryPasteResult { return bridge.PasteToPID(c.ctx, pid) },
		toast: func(msg string) {
			bridge.ShowToast(0, msg, false)
		},
	}
	svc.write = func(e clip.Entry, textOnly bool) error {
		return c.writeHistoryEntry(e, textOnly, svc)
	}
	if !cfg.ClipboardHistory.Enabled {
		svc.filter.SetEnabled(false)
	}
	c.clipSvc = svc
	if c.ctx != nil && cfg.ClipboardHistory.Enabled {
		svc.startWatcher(c.ctx)
	}
}

func (c *Coordinator) applyClipboardConfig(cfg Config) {
	if c.clipSvc == nil {
		c.initClipboardHistory(cfg)
		return
	}
	c.clipSvc.filter.SetIgnore(cfg.ClipboardHistory.IgnoreApps)
	wasEnabled := c.clipSvc.filter.Enabled()
	c.clipSvc.filter.SetEnabled(cfg.ClipboardHistory.Enabled)
	c.clipSvc.store.Configure(cfg.ClipboardHistory.MaxEntries, cfg.ClipboardHistory.MaxAgeDays)
	if cfg.ClipboardHistory.Enabled && !wasEnabled && c.ctx != nil {
		// Poller checks Enabled() each tick; restarting is a safety net.
		c.clipSvc.startWatcher(c.ctx)
	}
}

// ClipboardStore exposes the store for settings (clear) operations.
func (c *Coordinator) ClipboardStore() *clip.Store {
	if c == nil {
		return nil
	}
	return c.clipSvcStore()
}

func (c *Coordinator) clipSvcStore() *clip.Store {
	if c.clipSvc == nil {
		return nil
	}
	return c.clipSvc.store
}

// ClearClipboardHistory empties history, optionally keeping pinned entries.
func (c *Coordinator) ClearClipboardHistory(keepPinned bool) {
	if c.clipSvc == nil || c.clipSvc.store == nil {
		return
	}
	c.clipSvc.store.Clear(keepPinned)
}

func (c *Coordinator) writeHistoryEntry(e clip.Entry, textOnly bool, svc *clipboardService) error {
	var req bridge.HistoryWriteRequest
	switch e.Kind {
	case clip.KindImage:
		if textOnly {
			req = bridge.HistoryWriteRequest{Kind: "text", Text: e.Text}
			if req.Text == "" {
				req.Text = e.SourceName
			}
		} else {
			req = bridge.EncodeHistoryWritePNG(svc.store.ImagePNG(e.BlobHash))
		}
	case clip.KindFile:
		if textOnly {
			req = bridge.HistoryWriteRequest{Kind: "text", Text: strings.Join(e.URLs, "\n")}
		} else {
			req = bridge.HistoryWriteRequest{Kind: "file", URLs: e.URLs}
		}
	default:
		req = bridge.HistoryWriteRequest{Kind: "text", Text: e.Text}
	}
	if err := bridge.ClipboardHistoryWrite(c.ctx, req); err != nil {
		return err
	}
	if svc != nil && svc.store != nil {
		svc.store.Touch(e.ID)
	}
	return nil
}

// --- panel ---------------------------------------------------------------

type clipboardPanelState struct {
	query    *ui.Signal[string]
	filter   *ui.Signal[string]
	selected *ui.Signal[int]
	rev      *ui.Signal[int]
	shown    *ui.Signal[int]
	listScroll *ui.ScrollState
	entries  []clip.Entry
}

// bridgeFrontmostPIDForTest is a test seam for recordFrontPID.
var bridgeFrontmostPIDForTest = func(ctx context.Context) int32 {
	return bridge.FrontmostPID(ctx)
}

// recordFrontPID updates the paste target, ignoring Kairo itself.
func (c *Coordinator) recordFrontPID() {
	if pid := bridgeFrontmostPIDForTest(c.ctx); pid != 0 && int(pid) != myPID() {
		c.clipFrontPID = pid
	}
}

func myPID() int {
	return os.Getpid()
}

// ShowClipboardHistory opens (or focuses) the history panel on the cursor display.
func (c *Coordinator) ShowClipboardHistory() {
	c.initClipboardHistory(c.Config())
	c.selectionGen.Add(1)
	c.recordFrontPID()
	if c.panel != nil {
		c.panel.Hide()
	}
	if c.clipSvc != nil {
		c.clipSvc.pollOnce()
	}
	if c.clipWindow != nil {
		if pos := centeredPosition(720, 480); pos != nil {
			c.clipWindow.SetPosition(pos.X, pos.Y)
		}
		c.refreshClipboardPanel()
		c.clipWindow.Show()
		c.clipWindow.Focus()
		return
	}

	tr := c.bundle.TNow
	var w *mygo.Window
	st := &clipboardPanelState{
		query:      ui.NewSignal(""),
		filter:     ui.NewSignal("all"),
		selected:   ui.NewSignal(0),
		rev:        ui.NewSignal(0),
		shown:      ui.NewSignal(clipboardPageSize),
		listScroll: ui.NewScrollState(),
	}
	c.clipState = st
	pos := centeredPosition(720, 480)
	content := c.clipboardHistoryView(st, tr, func() {
		if w != nil {
			w.Hide()
		}
	}, func() {
		c.dismissClipboardPanel()
	})
	w = mygo.NewWindow(mygo.WindowOptions{
		Title:           tr(i18n.ClipboardHistory),
		Width:           720,
		Height:          480,
		Frameless:       true,
		Transparent:     true,
		Vibrancy:        mygo.VibrancyPopover,
		Panel:           true,
		CornerRadius:    16,
		DisableResize:   true,
		Hidden:          true,
		BackgroundColor: "#00000000",
		Position:        pos,
		Content:         ui.View(content),
	})
	bridge.ConfigureResultWindow(w.NativeHandle(), false)
	c.clipWindow = w
	w.OnClosed(func() {
		if c.clipWindow == w {
			c.clipWindow = nil
			c.clipState = nil
		}
	})
	w.OnBlur(func() {
		w.Hide()
	})
	c.refreshClipboardPanel()
	w.Show()
	w.Focus()
}

func centeredPosition(width, height int) *mygo.Point {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	b := d.WorkArea
	x := b.X + (b.Width-width)/2
	y := b.Y + (b.Height-height)/2
	if x < b.X {
		x = b.X
	}
	if y < b.Y {
		y = b.Y
	}
	return &mygo.Point{X: x, Y: y}
}

func (c *Coordinator) refreshClipboardPanel() {
	st := c.clipState
	if st == nil || c.clipSvc == nil || c.clipSvc.store == nil {
		return
	}
	st.entries = c.clipSvc.store.Search(st.filter.Peek(), st.query.Peek())
	if st.selected.Peek() >= len(st.entries) && len(st.entries) > 0 {
		st.selected.Set(len(st.entries) - 1)
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (c *Coordinator) dismissClipboardPanel() {
	if c.clipWindow != nil {
		c.clipWindow.Hide()
	}
}

func (c *Coordinator) clipboardActivate(textOnly, paste bool) {
	st := c.clipState
	if st == nil || len(st.entries) == 0 {
		return
	}
	idx := st.selected.Peek()
	if idx < 0 || idx >= len(st.entries) {
		return
	}
	entry := st.entries[idx]
	c.activateClipboardEntry(entry, textOnly, paste)
}

func (c *Coordinator) activateClipboardEntry(entry clip.Entry, textOnly, paste bool) {
	if c.clipSvc == nil {
		return
	}
	svc := c.clipSvc
	if svc.suppress != nil {
		svc.suppress.Begin()
		defer svc.suppress.End()
	}
	if err := svc.write(entry, textOnly); err != nil {
		c.dismissClipboardPanel()
		return
	}
	// write() already touched the entry (no duplicate created).
	// Paste + toast run off the main thread: the native paste path
	// sleeps (usleep) and must not block focus handoff.
	c.dismissClipboardPanel()
	frontPID := c.clipFrontPID
	tr := c.bundle.TNow
	go func() {
		if !paste {
			svc.toast(tr(i18n.ClipboardCopied))
			return
		}
		if svc.paste(frontPID) == bridge.HistoryPasteDegraded {
			svc.toast(tr(i18n.ClipboardPasteHint))
		}
	}()
}

func (c *Coordinator) clipboardHistoryView(st *clipboardPanelState, tr func(i18n.Key) string, cancel, hide func()) func() {
	return func() {
		theme.Apply()
		tk := theme.TokensOf()
		isChinese := tr(i18n.ClipboardHistory) == "历史剪贴板"
		zhEn := func(zh, en string) string {
			if isChinese {
				return zh
			}
			return en
		}
		accent := s.Hex("#2B7CFF")
		accentHover := s.Hex("#1A66E8")
		pinColor := s.Hex("#D97706")
		dangerFg := s.Hex("#E5484D")
		shellBg := s.RGBA(250, 251, 253, 0.95)
		shellRim := s.RGBA(15, 23, 42, 0.09)
		cardBg := s.RGBA(255, 255, 255, 0.98)
		cardSelBg := s.Hex("#EEF5FF")
		cardRim := s.RGBA(15, 23, 42, 0.08)
		pillBg := s.Hex("#F2F4F8")
		pillHover := s.Hex("#E6EAF0")
		if tk.Dark {
			accent = s.Hex("#0A84FF")
			accentHover = s.Hex("#2E96FF")
			pinColor = s.Hex("#FBBF24")
			dangerFg = s.Hex("#FF6961")
			shellBg = s.RGBA(28, 30, 35, 0.92)
			shellRim = s.RGBA(255, 255, 255, 0.14)
			cardBg = s.RGBA(40, 42, 48, 0.94)
			cardSelBg = s.Hex("#1A2942")
			cardRim = s.RGBA(255, 255, 255, 0.10)
			pillBg = s.RGBA(255, 255, 255, 0.07)
			pillHover = s.RGBA(255, 255, 255, 0.13)
		}

		move := func(delta int) {
			n := len(st.entries)
			if n == 0 {
				return
			}
			next := st.selected.Peek() + delta
			if next < 0 {
				next = 0
			}
			if next >= n {
				next = n - 1
			}
			st.selected.Set(next)
			if next+1 > st.shown.Peek() {
				st.shown.Set(next + 1)
			}
			st.rev.Set(st.rev.Peek() + 1)
			if st.listScroll != nil {
				// ~52px per row: keep the selection in view.
				st.listScroll.ScrollTo(0, float32(next*52))
			}
		}
		pick := func(textOnly, paste bool) { c.clipboardActivate(textOnly, paste) }
		ui.Shortcut(0, ui.KeyUp, func() { move(-1) })
		ui.Shortcut(0, ui.KeyDown, func() { move(1) })
		ui.Shortcut(0, ui.KeyEscape, hide)
		ui.Shortcut(0, ui.KeyEnter, func() { pick(false, true) })
		ui.Shortcut(ui.Shift, ui.KeyEnter, func() { pick(true, true) })
		ui.Shortcut(ui.Cmd, ui.KeyC, func() { pick(false, false) })
		ui.Shortcut(ui.Cmd, ui.KeyS, func() {
			if len(st.entries) == 0 {
				return
			}
			idx := st.selected.Peek()
			if idx < 0 || idx >= len(st.entries) {
				return
			}
			e := st.entries[idx]
			c.clipboardTogglePin(e.ID, !e.Pinned)
		})
		// ⌘⌫ primary handling is an OnKey hook on the search field
		// below (window shortcuts run after the focused field, which
		// swallows Cmd+Backspace as delete-line). This window shortcut
		// is the fallback when focus is on the list; the search hook
		// returns true so the two never double-fire.
		ui.Shortcut(ui.Cmd, ui.KeyBackspace, func() { c.clipboardDeleteSelected() })
		// ⌘1..⌘9 direct select.
		digitKeys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
		for i, key := range digitKeys {
			i := i
			ui.Shortcut(ui.Cmd, key, func() { c.clipboardDirectPick(i) })
		}

		filters := []struct {
			value string
			key   i18n.Key
		}{
			{"all", i18n.ClipboardAll},
			{"text", i18n.ClipboardText},
			{"image", i18n.ClipboardImage},
			{"file", i18n.ClipboardFile},
			{"pinned", i18n.ClipboardPinned},
		}

		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Radius(16), s.Overflow(s.Clip),
			s.Background(shellBg),
			s.BorderWidth(1), s.BorderColor(shellRim),
		).Children(func() {
			// Header: icon + title + close.
			ui.Row().DragWindow().Style(
				s.Width(s.Fill), s.Height(48), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Box().Style(
					s.Width(24), s.Height(24), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(accent.Alpha(0.12)), s.NoShrink(true),
				).Children(func() {
					ui.Icon(lucide.Clipboard()).Style(s.FontSize(13.5), s.TextColor(accent))
				})
				ui.Text(tr(i18n.ClipboardHistory)).Style(
					s.FontSize(13.5), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true),
				)
				ui.Box().Style(s.Grow(1))
				closeBtn := ui.ButtonBase().Label(tr(i18n.PanelClose)).Style(
					s.Width(28), s.Height(28), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
					s.Pressed(s.Scale(0.95)),
				).OnClick(hide).Children(func() {
					ui.Icon(lucide.X()).Style(s.FontSize(14))
				})
				_ = closeBtn
			})

			// Search.
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, spacing.Panel, spacing.Related, spacing.Panel)).Children(func() {
				sig := st.query
				ui.Watch(sig.Get, func(_, _ string) {
					st.selected.Set(0)
					st.shown.Set(clipboardPageSize)
					c.refreshClipboardPanel()
				})
				search := field.SearchBar(sig, field.SearchBarProps{
					Placeholder: tr(i18n.ClipboardSearch),
					Size:        theme.Small,
				}).Style(s.Width(s.Fill)).AutoFocus()
				search.OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyBackspace && ev.Mods == ui.Cmd {
						c.clipboardDeleteSelected()
						return true
					}
					return false
				})
			})

			// Filter pills.
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(0, spacing.Panel, spacing.Related, spacing.Panel), s.Gap(6),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				for _, f := range filters {
					f := f
					ui.DynamicOn(st.filter.Get, func(cur string) {
						active := cur == f.value
						bg := tk.FillQuaternary
						fg := tk.TextSecondary
						if active {
							bg = accent
							fg = s.RGB(255, 255, 255)
						}
						ui.ButtonBase().Style(
							s.Height(24), s.Padding(0, 10), s.Radius(12),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(bg), s.TextColor(fg), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							st.filter.Set(f.value)
							st.selected.Set(0)
							st.shown.Set(clipboardPageSize)
							c.refreshClipboardPanel()
						}).Children(func() {
							ui.Text(tr(f.key)).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
						})
					})
				}
			})

			// Body: list + preview.
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, spacing.Panel)).Children(func() {
				// Left list (paged).
				layout.Configure(ui.ScrollView().TrackScroll(st.listScroll).Style(s.Width(330), s.Height(s.Fill), s.MinHeight(0), s.Background(cardBg), s.Radius(12), s.BorderWidth(1), s.BorderColor(cardRim)), tk).Children(func() {
					ui.DynamicOn(st.rev.Get, func(_ int) {
						_ = st.query.Get()
						_ = st.filter.Get()
						_ = st.shown.Get()
						entries := st.entries
						if len(entries) == 0 {
							msg := tr(i18n.ClipboardEmpty)
							if strings.TrimSpace(st.query.Peek()) != "" {
								msg = tr(i18n.ClipboardNoResults)
							}
							ui.Box().Style(s.Width(s.Fill), s.Padding(spacing.Section, spacing.Panel), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text(msg).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.TextAlign(s.Center))
							})
							return
						}
						shown := st.shown.Peek()
						if shown > len(entries) || shown <= 0 {
							shown = len(entries)
						}
						// shown stays paged until the user loads more.
						ui.Column().Style(s.Width(s.Fill), s.Padding(6), s.Gap(4)).Children(func() {
							for i := 0; i < shown && i < len(entries); i++ {
								i := i
								e := entries[i]
								sel := st.selected.Peek() == i
								rowBg := cardBg
								if sel {
									rowBg = cardSelBg
								}
								ui.Row().Style(
									s.Width(s.Fill), s.Padding(6, 8), s.Gap(6),
									s.Radius(10), s.Align(s.Center),
									s.Background(rowBg), s.BorderWidth(1), s.BorderColor(cardRim),
								).Children(func() {
									// Clickable entry body: single click selects, double click pastes.
									ui.Row().Style(
										s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center),
										s.Cursor(s.CursorPointer),
									).OnClick(func() {
										st.selected.Set(i)
										st.rev.Set(st.rev.Peek() + 1)
									}).OnPointer(func(ev ui.PointerEvent) {
										if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
											st.selected.Set(i)
											c.activateClipboardEntry(e, false, true)
										}
									}).Children(func() {
										// Kind icon / thumbnail.
										switch e.Kind {
										case clip.KindImage:
											if c.clipSvc != nil && c.clipSvc.store != nil {
												if thumb := c.clipSvc.store.Thumbnail(e.BlobHash); thumb != nil {
													ui.Image(ui.NewBitmap(thumb)).Fit(ui.Cover).Style(s.Width(40), s.Height(40), s.Radius(6), s.NoShrink(true))
												} else {
													ui.Icon(lucide.Image()).Style(s.FontSize(16), s.TextColor(tk.TextTertiary), s.NoShrink(true))
												}
											}
										case clip.KindFile:
											ui.Icon(lucide.FileText()).Style(s.FontSize(16), s.TextColor(accent), s.NoShrink(true))
										default:
											ui.Icon(lucide.FileText()).Style(s.FontSize(16), s.TextColor(tk.TextTertiary), s.NoShrink(true))
										}
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(clipboardEntryTitle(e)).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
											sub := e.SourceName
											if sub == "" {
												sub = e.SourceApp
											}
											if e.Pinned {
												sub = "★ " + sub
											}
											ui.Text(sub).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true))
										})
									})
									// Inline quick actions (pin / delete) for mouse users.
									pinLabel := tr(i18n.ClipboardActionPin)
									pinFg := tk.TextTertiary
									if e.Pinned {
										pinLabel = tr(i18n.ClipboardActionUnpin)
										pinFg = pinColor
									}
									rowPinBtn := ui.ButtonBase().Label(fmt.Sprintf("%s #%d", pinLabel, i+1)).Style(
										s.Width(24), s.Height(24), s.Radius(6),
										s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
										s.TextColor(pinFg), s.Cursor(s.CursorPointer),
										s.Hover(s.Background(tk.FillTertiary), s.TextColor(pinColor)),
										s.Pressed(s.Scale(0.92)),
									).OnClick(func() {
										c.clipboardTogglePin(e.ID, !e.Pinned)
									}).Children(func() {
										ui.Icon(lucide.Star()).Style(s.FontSize(13))
									})
									overlay.Tooltip(rowPinBtn, pinLabel+" (⌘S)", overlay.TooltipProps{})

									delLabel := tr(i18n.ClipboardActionDelete)
									rowDelBtn := ui.ButtonBase().Label(fmt.Sprintf("%s #%d", delLabel, i+1)).Style(
										s.Width(24), s.Height(24), s.Radius(6),
										s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
										s.TextColor(tk.TextTertiary), s.Cursor(s.CursorPointer),
										s.Hover(s.Background(dangerFg.Alpha(0.12)), s.TextColor(dangerFg)),
										s.Pressed(s.Scale(0.92)),
									).OnClick(func() {
										c.clipboardDeleteEntry(e.ID)
									}).Children(func() {
										ui.Icon(lucide.Trash2()).Style(s.FontSize(13))
									})
									overlay.Tooltip(rowDelBtn, delLabel+" (⌘⌫)", overlay.TooltipProps{})

									if i < 9 {
										ui.Text(fmt.Sprintf("⌘%d", i+1)).Style(s.FontSize(10), s.TextColor(tk.TextTertiary), s.SingleLine(true), s.NoShrink(true))
									}
								})
							}
							if len(entries) > shown {
								ui.ButtonBase().Style(
									s.Width(s.Fill), s.Height(28), s.Radius(8),
									s.Align(s.Center), s.Justify(s.Center),
									s.Background(tk.FillQuaternary), s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer),
								).OnClick(func() {
									st.shown.Set(st.shown.Peek() + clipboardPageSize)
									st.rev.Set(st.rev.Peek() + 1)
								}).Children(func() {
									ui.Text(zhEn("加载更多", "Load more")).Style(s.FontSize(11.5), s.SingleLine(true))
								})
							}
						})
					})
				})

				ui.Box().Style(s.Width(8))

				// Right preview (scrollable for long text/images) + bottom action bar.
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), s.Radius(12), s.Overflow(s.Clip), s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardRim)).Children(func() {
					layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)), tk).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(spacing.Panel), s.Gap(8)).Children(func() {
							ui.DynamicOn(st.rev.Get, func(_ int) {
								if len(st.entries) == 0 {
									ui.Text(tr(i18n.ClipboardEmpty)).Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
									return
								}
								idx := st.selected.Peek()
								if idx < 0 || idx >= len(st.entries) {
									idx = 0
								}
								e := st.entries[idx]
								switch e.Kind {
								case clip.KindImage:
									if c.clipSvc != nil && c.clipSvc.store != nil {
										if img := c.clipSvc.store.Image(e.BlobHash); img != nil {
											ui.Image(ui.NewBitmap(img)).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(220))
										}
									}
								case clip.KindFile:
									for _, name := range e.FileNames {
										ui.Text(name).Style(s.FontSize(12.5), s.TextColor(tk.Text), s.SingleLine(true))
									}
									for _, u := range e.URLs {
										ui.Text(u).Style(s.FontSize(11), s.TextColor(tk.TextTertiary))
									}
								default:
									ui.Text(e.Text).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(tk.Text))
								}
								src := e.SourceName
								if src == "" {
									src = e.SourceApp
								}
								ui.Text(fmt.Sprintf("%s · %s", src, e.LastUsedAt.Format("2006-01-02 15:04"))).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true))
							})
						})
					})
					// Fixed clickable action bar for the selected entry.
					ui.DynamicOn(st.rev.Get, func(_ int) {
						if len(st.entries) == 0 {
							return
						}
						idx := st.selected.Peek()
						if idx < 0 || idx >= len(st.entries) {
							idx = 0
						}
						e := st.entries[idx]
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))
						ui.Row().Style(
							s.Width(s.Fill), s.Height(46), s.Padding(0, spacing.Panel), s.Gap(6),
							s.Align(s.Center), s.NoShrink(true),
						).Children(func() {
							pinLabel := tr(i18n.ClipboardActionPin)
							pinAccessLabel := zhEn("收藏当前", "Pin entry")
							pinFg := tk.TextSecondary
							pinBg := pillBg
							if e.Pinned {
								pinLabel = tr(i18n.ClipboardActionUnpin)
								pinAccessLabel = zhEn("取消收藏当前", "Unpin entry")
								pinFg = pinColor
								pinBg = pinColor.Alpha(0.12)
							}
							pinBtn := ui.ButtonBase().Label(pinAccessLabel).Style(
								s.Height(28), s.Padding(0, 10), s.Radius(7),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Background(pinBg), s.BorderWidth(1), s.BorderColor(cardRim),
								s.TextColor(pinFg), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(pinColor.Alpha(0.18)), s.TextColor(pinColor)),
								s.Pressed(s.Scale(0.96)),
							).OnClick(func() {
								c.clipboardTogglePin(e.ID, !e.Pinned)
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.Star()).Style(s.FontSize(13), s.NoShrink(true))
									ui.Text(pinLabel).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
								})
							})
							overlay.Tooltip(pinBtn, pinLabel+" (⌘S)", overlay.TooltipProps{})

							delLabel := tr(i18n.ClipboardActionDelete)
							delBtn := ui.ButtonBase().Label(delLabel).Style(
								s.Width(28), s.Height(28), s.Radius(7),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Background(pillBg), s.BorderWidth(1), s.BorderColor(cardRim),
								s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(dangerFg.Alpha(0.12)), s.TextColor(dangerFg)),
								s.Pressed(s.Scale(0.96)),
							).OnClick(func() {
								c.clipboardDeleteEntry(e.ID)
							}).Children(func() {
								ui.Icon(lucide.Trash2()).Style(s.FontSize(13.5))
							})
							overlay.Tooltip(delBtn, delLabel+" (⌘⌫)", overlay.TooltipProps{})

							ui.Box().Style(s.Grow(1))

							copyLabel := tr(i18n.ClipboardActionCopy)
							copyBtn := ui.ButtonBase().Label(copyLabel).Style(
								s.Height(28), s.Padding(0, 10), s.Radius(7),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Background(pillBg), s.BorderWidth(1), s.BorderColor(cardRim),
								s.TextColor(tk.Text), s.Cursor(s.CursorPointer),
								s.Hover(s.Background(pillHover)),
								s.Pressed(s.Scale(0.96)),
							).OnClick(func() {
								c.activateClipboardEntry(e, false, false)
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.Copy()).Style(s.FontSize(13), s.NoShrink(true))
									ui.Text(copyLabel).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
								})
							})
							overlay.Tooltip(copyBtn, copyLabel+" (⌘C)", overlay.TooltipProps{})

							pasteLabel := tr(i18n.ClipboardActionPaste)
							pasteBtn := ui.ButtonBase().Label(pasteLabel).Style(
								s.Height(28), s.Padding(0, 12), s.Radius(7),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Background(accent), s.TextColor(s.RGB(255, 255, 255)),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(accentHover)),
								s.Pressed(s.Scale(0.96)),
							).OnClick(func() {
								c.activateClipboardEntry(e, false, true)
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.CornerDownLeft()).Style(s.FontSize(13), s.NoShrink(true))
									ui.Text(pasteLabel).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
								})
							})
							overlay.Tooltip(pasteBtn, pasteLabel+" (Enter)", overlay.TooltipProps{})
						})
					})
				})
			})

			// Footer hint.
			ui.Row().Style(
				s.Width(s.Fill), s.Height(32), s.Padding(0, spacing.Panel), s.Gap(8),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Text(tr(i18n.ClipboardHint)).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true))
			})
		})
	}
}

func clipboardEntryTitle(e clip.Entry) string {
	switch e.Kind {
	case clip.KindFile:
		if len(e.FileNames) > 0 {
			if len(e.FileNames) == 1 {
				return e.FileNames[0]
			}
			return fmt.Sprintf("%s +%d", e.FileNames[0], len(e.FileNames)-1)
		}
		return "file"
	case clip.KindImage:
		return "Image"
	default:
		text := strings.TrimSpace(e.Text)
		text = strings.ReplaceAll(text, "\n", " ")
		runes := []rune(text)
		if len(runes) > 42 {
			text = string(runes[:42]) + "…"
		}
		if text == "" {
			return "Text"
		}
		return text
	}
}

func (c *Coordinator) clipboardTogglePin(id string, pinned bool) {
	if id == "" || c.clipSvc == nil || c.clipSvc.store == nil {
		return
	}
	c.clipSvc.store.SetPinned(id, pinned)
	c.refreshClipboardPanel()
}

func (c *Coordinator) clipboardDeleteEntry(id string) {
	if id == "" || c.clipSvc == nil || c.clipSvc.store == nil {
		return
	}
	c.clipSvc.store.Delete(id)
	c.refreshClipboardPanel()
}

func (c *Coordinator) clipboardDeleteSelected() {
	st := c.clipState
	if st == nil || len(st.entries) == 0 {
		return
	}
	idx := st.selected.Peek()
	if idx < 0 || idx >= len(st.entries) {
		return
	}
	c.clipboardDeleteEntry(st.entries[idx].ID)
}

func (c *Coordinator) clipboardDirectPick(i int) {
	st := c.clipState
	if st == nil || i < 0 || i >= len(st.entries) {
		return
	}
	st.selected.Set(i)
	c.clipboardActivate(false, true)
}
