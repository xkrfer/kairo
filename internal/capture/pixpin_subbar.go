package capture

import (
	"fmt"
	"image/color"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/i18n"
)

type autoCategoryStat struct {
	Group   string
	LabelZh string
	LabelEn string
	Total   int
	Masked  int
}

func autoCategoryGroup(cat string) (group, zh, en string) {
	switch cat {
	case "avatar":
		return "avatar", "头像", "Avatar"
	case "nickname", "person", "address", "org":
		return "person", "人名", "Name"
	case "phone", "email", "ip", "url":
		return "contact", "联系", "Contact"
	case "id", "secret":
		return "secret", "证件/密钥", "ID/Key"
	case "qr":
		return "qr", "二维码", "QR"
	case "face":
		return "face", "人脸", "Face"
	default:
		return "other", "其他", "Other"
	}
}

func summarizeAutoCategories(items []annotate.Annotation) (stats []autoCategoryStat, maskedCount, totalCount int) {
	order := []string{"avatar", "person", "contact", "secret", "qr", "face", "other"}
	byGroup := map[string]*autoCategoryStat{}
	for _, a := range items {
		if a.Kind != annotate.KindMosaic || a.AutoCategory == "" {
			continue
		}
		g, zh, en := autoCategoryGroup(a.AutoCategory)
		st := byGroup[g]
		if st == nil {
			st = &autoCategoryStat{Group: g, LabelZh: zh, LabelEn: en}
			byGroup[g] = st
		}
		st.Total++
		totalCount++
		if !a.AutoUnmasked {
			st.Masked++
			maskedCount++
		}
	}
	for _, g := range order {
		if st := byGroup[g]; st != nil {
			stats = append(stats, *st)
		}
	}
	return stats, maskedCount, totalCount
}

func filterNewAutoMasks(candidates, existing []annotate.Annotation) []annotate.Annotation {
	if len(candidates) == 0 || len(existing) == 0 {
		return candidates
	}
	var out []annotate.Annotation
	for _, cand := range candidates {
		cb := cand.Bounds()
		if cb.Empty() {
			continue
		}
		dup := false
		for _, ex := range existing {
			if ex.Kind != annotate.KindMosaic && ex.Kind != annotate.KindBlur {
				continue
			}
			eb := ex.Bounds()
			x1 := math.Max(cb.X, eb.X)
			y1 := math.Max(cb.Y, eb.Y)
			x2 := math.Min(cb.X+cb.W, eb.X+eb.W)
			y2 := math.Min(cb.Y+cb.H, eb.Y+eb.H)
			if x2 <= x1 || y2 <= y1 {
				continue
			}
			inter := (x2 - x1) * (y2 - y1)
			minArea := math.Min(cb.W*cb.H, eb.W*eb.H)
			if minArea > 0 && inter/minArea >= 0.55 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, cand)
		}
	}
	return out
}

type pixpinSubBarState struct {
	isZh bool

	// Remembers the last chosen sub-tool for each grouped toolbar slot.
	shapeTool   *ui.Signal[annotate.Kind]
	arrowTool   *ui.Signal[annotate.Kind]
	brushTool   *ui.Signal[annotate.Kind]
	textTool    *ui.Signal[annotate.Kind]
	mosaicTool  *ui.Signal[annotate.Kind]

	picker            *annotationColorPicker
	opacity           *ui.Signal[int]
	lineWidth         *ui.Signal[float64]
	textFontSize      *ui.Signal[float64]
	watermarkFontSize *ui.Signal[float64]
	stepFontSize      *ui.Signal[float64]
	shapeMode         *ui.Signal[annotate.ShapeMode]
	cornerRadius     *ui.Signal[float64]
	arrowStyle       *ui.Signal[annotate.ArrowStyle]
	lineStyle        *ui.Signal[annotate.LineStyle]
	smoothBrush      *ui.Signal[bool]
	spotlightShape   *ui.Signal[annotate.SpotlightShape]
	spotlightDim     *ui.Signal[uint8]
	magnifierShape   *ui.Signal[annotate.MagnifierShape]
	magnifierZoom    *ui.Signal[float64]
	magnifierConn    *ui.Signal[bool]
	magnifierShadow  *ui.Signal[bool]
	textBold         *ui.Signal[bool]
	textStroke       *ui.Signal[bool]
	textBg           *ui.Signal[bool]
	watermarkText    *ui.Signal[string]
	watermarkLayout  *ui.Signal[annotate.WatermarkLayout]
	watermarkOpacity *ui.Signal[uint8]
	stepStyle        *ui.Signal[annotate.StepStyle]
	stepNext         *ui.Signal[int]
	mosaicStyle      *ui.Signal[annotate.MosaicStyle]
	mosaicBrushMode  *ui.Signal[bool]
	mosaicStrength   *ui.Signal[int]
	autoPhone        *ui.Signal[bool]
	autoEmail        *ui.Signal[bool]
	autoIP           *ui.Signal[bool]
	autoURL          *ui.Signal[bool]
	autoID           *ui.Signal[bool]
	autoQR           *ui.Signal[bool]
	autoSecret       *ui.Signal[bool]
	autoPerson       *ui.Signal[bool]
	autoAvatar       *ui.Signal[bool]
	autoFace         *ui.Signal[bool]
	autoStrict       *ui.Signal[bool]
	autoStyle        *ui.Signal[annotate.MosaicStyle]
	autoSummary      []autoCategoryStat
	autoSummaryRev   *ui.Signal[int]
	autoScanning     *ui.Signal[bool]
	autoStatus       *ui.Signal[string]
}

func newPixPinSubBarState(isZh bool) *pixpinSubBarState {
	return &pixpinSubBarState{
		isZh:             isZh,
		shapeTool:        ui.NewSignal(annotate.KindRect),
		arrowTool:        ui.NewSignal(annotate.KindArrow),
		brushTool:        ui.NewSignal(annotate.KindBrush),
		textTool:         ui.NewSignal(annotate.KindText),
		mosaicTool:       ui.NewSignal(annotate.KindMosaic),
		picker:            newAnnotationColorPicker(),
		opacity:           ui.NewSignal(100),
		lineWidth:         ui.NewSignal(float64(3)),
		textFontSize:      ui.NewSignal(float64(18)),
		watermarkFontSize: ui.NewSignal(float64(20)),
		stepFontSize:      ui.NewSignal(float64(20)),
		shapeMode:         ui.NewSignal(annotate.ShapeOutline),
		cornerRadius:     ui.NewSignal(float64(0)),
		arrowStyle:       ui.NewSignal(annotate.ArrowSolid),
		lineStyle:        ui.NewSignal(annotate.LineSolid),
		smoothBrush:      ui.NewSignal(true),
		spotlightShape:   ui.NewSignal(annotate.SpotlightRect),
		spotlightDim:     ui.NewSignal(uint8(145)),
		magnifierShape:   ui.NewSignal(annotate.MagnifierCircle),
		magnifierZoom:    ui.NewSignal(2.0),
		magnifierConn:    ui.NewSignal(true),
		magnifierShadow:  ui.NewSignal(true),
		textBold:         ui.NewSignal(false),
		textStroke:       ui.NewSignal(false),
		textBg:           ui.NewSignal(false),
		watermarkText:    ui.NewSignal("Kairo {date}"),
		watermarkLayout:  ui.NewSignal(annotate.WatermarkTile),
		watermarkOpacity: ui.NewSignal(uint8(96)),
		stepStyle:        ui.NewSignal(annotate.StepFilled),
		stepNext:         ui.NewSignal(1),
		mosaicStyle:      ui.NewSignal(annotate.MosaicPixel),
		mosaicBrushMode:  ui.NewSignal(false),
		mosaicStrength:   ui.NewSignal(12),
		autoPhone:        ui.NewSignal(true),
		autoEmail:        ui.NewSignal(true),
		autoIP:           ui.NewSignal(true),
		autoURL:          ui.NewSignal(true),
		autoID:           ui.NewSignal(true),
		autoQR:           ui.NewSignal(true),
		autoSecret:       ui.NewSignal(true),
		autoPerson:       ui.NewSignal(true),
		autoAvatar:       ui.NewSignal(true),
		autoFace:         ui.NewSignal(true),
		autoStrict:       ui.NewSignal(false),
		autoStyle:        ui.NewSignal(annotate.MosaicBarcode),
		autoSummaryRev:   ui.NewSignal(0),
		autoScanning:     ui.NewSignal(false),
		autoStatus:       ui.NewSignal(""),
	}
}

// rememberTool syncs the group's remembered sub-tool when kind is activated.
func (st *pixpinSubBarState) rememberTool(kind annotate.Kind) {
	switch kind {
	case annotate.KindRect, annotate.KindEllipse, annotate.KindSpotlight:
		st.shapeTool.Set(kind)
	case annotate.KindArrow, annotate.KindPolyline, annotate.KindLine:
		st.arrowTool.Set(kind)
	case annotate.KindBrush, annotate.KindHighlighter:
		st.brushTool.Set(kind)
	case annotate.KindText, annotate.KindWatermark:
		st.textTool.Set(kind)
	case annotate.KindMosaic, annotate.KindAutoMosaic, annotate.KindErase:
		st.mosaicTool.Set(kind)
	}
}

func (st *pixpinSubBarState) tr(zh, en string) string {
	if st.isZh {
		return zh
	}
	return en
}

func (st *pixpinSubBarState) styleColorFor(kind annotate.Kind, c color.NRGBA) color.NRGBA {
	if c.A == 0 {
		return c
	}
	pct := clampInt(st.opacity.Peek(), 10, 100)
	c.A = uint8(math.Round(255 * float64(pct) / 100))
	if kind == annotate.KindHighlighter && c.A > 110 {
		c.A = 110
	}
	return c
}

func (st *pixpinSubBarState) lineWidthFor(kind annotate.Kind, base, scale float64) float64 {
	if scale <= 0 {
		scale = 1
	}
	v := base * scale
	if kind == annotate.KindHighlighter {
		v *= 3.2
		if v < 12*scale {
			v = 12 * scale
		}
	}
	if v < 1 {
		v = 1
	}
	return v
}

func (st *pixpinSubBarState) fontSizeFor(kind annotate.Kind) float64 {
	switch kind {
	case annotate.KindWatermark:
		return st.watermarkFontSize.Peek()
	case annotate.KindStep:
		return st.stepFontSize.Peek()
	default:
		return st.textFontSize.Peek()
	}
}

func (st *pixpinSubBarState) syncSelected(ann annotate.Annotation, scale float64) {
	if c := ann.Style.Color; c.A != 0 {
		c.A = 255
		st.picker.color.Set(c)
	}
	if scale <= 0 {
		scale = 1
	}
	if ann.Style.FontSize > 0 {
		pt := math.Round(ann.Style.FontSize / scale)
		switch ann.Kind {
		case annotate.KindText:
			st.textFontSize.Set(math.Max(10, math.Min(72, pt)))
		case annotate.KindWatermark:
			st.watermarkFontSize.Set(math.Max(12, math.Min(64, pt)))
		case annotate.KindStep:
			st.stepFontSize.Set(math.Max(14, math.Min(48, pt)))
		}
	}
}

func (st *pixpinSubBarState) currentStyle(kind annotate.Kind, scale float64) annotate.Style {
	if scale <= 0 {
		scale = 1
	}
	return annotate.Style{
		Color:     st.styleColorFor(kind, st.picker.color.Peek()),
		LineWidth: st.lineWidthFor(kind, st.lineWidth.Peek(), scale),
		FontSize:  st.fontSizeFor(kind) * scale,
	}
}

func (st *pixpinSubBarState) applyToolProps(ann *annotate.Annotation, scale float64) {
	if scale <= 0 {
		scale = 1
	}
	switch ann.Kind {
	case annotate.KindRect:
		ann.ShapeMode = st.shapeMode.Peek()
		ann.CornerRadius = st.cornerRadius.Peek() * scale
	case annotate.KindEllipse:
		ann.ShapeMode = st.shapeMode.Peek()
	case annotate.KindArrow:
		ann.ArrowStyle = st.arrowStyle.Peek()
	case annotate.KindPolyline, annotate.KindLine:
		ann.LineStyle = st.lineStyle.Peek()
	case annotate.KindBrush, annotate.KindHighlighter:
		ann.SmoothBrush = st.smoothBrush.Peek()
	case annotate.KindSpotlight:
		ann.SpotlightShape = st.spotlightShape.Peek()
		ann.SpotlightDim = st.spotlightDim.Peek()
	case annotate.KindMagnifier:
		ann.MagnifierShape = st.magnifierShape.Peek()
		ann.MagnifierZoom = st.magnifierZoom.Peek()
		ann.ShowConnector = st.magnifierConn.Peek()
		ann.ShowShadow = st.magnifierShadow.Peek()
	case annotate.KindText:
		ann.TextBold = st.textBold.Peek()
		ann.TextStroke = st.textStroke.Peek()
		ann.TextBg = st.textBg.Peek()
	case annotate.KindWatermark:
		ann.Text = st.watermarkText.Peek()
		ann.WatermarkLayout = st.watermarkLayout.Peek()
		ann.WatermarkOpacity = st.watermarkOpacity.Peek()
	case annotate.KindStep:
		ann.StepStyle = st.stepStyle.Peek()
	case annotate.KindMosaic:
		ann.MosaicStyle = st.mosaicStyle.Peek()
		strength := maxInt(6, st.mosaicStrength.Peek())
		ann.BlockSize = maxInt(6, int(math.Round(float64(strength)*scale)))
		ann.BlurRadius = maxInt(3, int(math.Round(float64(strength)*0.65*scale)))
	case annotate.KindBlur:
		strength := maxInt(4, st.mosaicStrength.Peek())
		ann.BlurRadius = maxInt(3, int(math.Round(float64(strength)*0.65*scale)))
	}
}

func (st *pixpinSubBarState) setAutoSummary(stats []autoCategoryStat) {
	st.autoSummary = stats
	st.autoSummaryRev.Set(st.autoSummaryRev.Peek() + 1)
}

func (st *pixpinSubBarState) autoMosaicOptions(scale float64) annotate.AutoMosaicOptions {
	if scale <= 0 {
		scale = 1
	}
	strength := maxInt(8, st.mosaicStrength.Peek())
	return annotate.AutoMosaicOptions{
		Phone:       st.autoPhone.Peek(),
		Email:       st.autoEmail.Peek(),
		IP:          st.autoIP.Peek(),
		URL:         st.autoURL.Peek(),
		IDCard:      st.autoID.Peek(),
		QR:          st.autoQR.Peek(),
		Secret:      st.autoSecret.Peek(),
		Person:      st.autoPerson.Peek(),
		Avatar:      st.autoAvatar.Peek(),
		Face:        st.autoFace.Peek(),
		Strict:      st.autoStrict.Peek(),
		Style:       st.autoStyle.Peek(),
		AvatarStyle: annotate.MosaicAvatar,
		BlockSize:   int(math.Round(float64(strength) * scale)),
		BlurRadius:  int(math.Round(float64(strength) * 0.65 * scale)),
	}
}

type subBarCallbacks struct {
	averageScale      float64
	mutateSelected    func(func(*annotate.Annotation)) bool
	selectedAnn       func() (annotate.Annotation, bool)
	selectedID        *ui.Signal[string]
	onSwitchTool      func(annotate.Kind)
	onApplyWM         func()
	onAutoMosaic      func()
	onToggleAutoCat   func(group string)
	onChangeAutoStyle func(style annotate.MosaicStyle)
	onRotate          func(delta float64)
}

func (st *pixpinSubBarState) render(kind annotate.Kind, cb subBarCallbacks) {
	tk := theme.TokensOf()
	pt := pixpinPalette(tk.Dark)

	divider := func() {
		ui.Box().Style(s.Width(1), s.Height(16), s.Background(pt.Divider), s.Margin(0, 3), s.NoShrink(true))
	}

	renderGroupTabs := func(tabs []struct {
		kind  annotate.Kind
		label string
	}) {
		if cb.onSwitchTool == nil {
			return
		}
		ui.Row().Style(
			s.Height(24), s.Padding(2), s.Gap(2), s.Radius(7),
			s.Align(s.Center), s.Background(pt.SegmentTrackBg), s.NoShrink(true),
		).Children(func() {
			for _, tab := range tabs {
				tab := tab
				pixpinSegmentOption(tab.label, kind == tab.kind, func() {
					cb.onSwitchTool(tab.kind)
				})
			}
		})
		divider()
	}

	renderColors := func(withOpacity bool) {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
			st.colorButton(pt)
			if withOpacity {
				ui.ButtonBase().Style(
					s.Width(38), s.Height(22), s.Radius(6),
					s.Background(pt.PillBg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(pt.PressedBg)),
				).OnClick(func() {
					cur := st.opacity.Peek()
					next := 60
					switch cur {
					case 60:
						next = 30
					case 30:
						next = 100
					}
					st.opacity.Set(next)
					c := st.picker.color.Peek()
					cb.mutateSelected(func(a *annotate.Annotation) {
						a.Style.Color = st.styleColorFor(a.Kind, c)
					})
				}).Children(func() {
					ui.Textf("%d%%", st.opacity).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(pt.TextSecondary), s.TextAlign(s.Center), s.SingleLine(true))
				})
			}
		})
	}

	renderStrokeDots := func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				cur := st.lineWidth.Get()
				presets := []struct {
					w   float64
					dot float32
				}{{2, 4}, {3.5, 6.5}, {6, 9}}
				for _, p := range presets {
					p := p
					active := math.Abs(cur-p.w) < 0.8
					bg := s.Transparent
					dotCol := pt.TextSecondary
					if active {
						bg = pt.PillActiveBg
						dotCol = pt.ActiveBlueFg
					}
					ui.ButtonBase().Style(
						s.Width(22), s.Height(22), s.Radius(6),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(bg), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pt.HoverBg)),
					).OnClick(func() {
						st.lineWidth.Set(p.w)
						cb.mutateSelected(func(a *annotate.Annotation) {
							a.Style.LineWidth = st.lineWidthFor(a.Kind, p.w, cb.averageScale)
						})
					}).Children(func() {
						ui.Box().Style(s.Width(p.dot), s.Height(p.dot), s.Radius(p.dot/2), s.Background(dotCol))
					})
				}
			})
		})
	}

	renderRotate := func() {
		if cb.onRotate == nil || cb.selectedID == nil {
			return
		}
		ui.Show(func() bool {
			if cb.selectedID.Get() == "" {
				return false
			}
			ann, ok := cb.selectedAnn()
			return ok && ann.Rotatable()
		}, func() {
			divider()
			action.ActionIcon(lucide.RotateCcw(), action.ActionIconProps{BlockSize: 22, GlyphSize: 13, Title: st.tr("左旋 15°", "Rotate Left")}).OnClick(func() { cb.onRotate(-15) })
			action.ActionIcon(lucide.RotateCw(), action.ActionIconProps{BlockSize: 22, GlyphSize: 13, Title: st.tr("右旋 15°", "Rotate Right")}).OnClick(func() { cb.onRotate(15) })
		})
	}

	ui.Row().Style(s.Height(28), s.Align(s.Center), s.Gap(4)).Children(func() {
		switch kind {
		case annotate.KindRect, annotate.KindEllipse:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindRect, st.tr("矩形", "Rect")},
				{annotate.KindEllipse, st.tr("椭圆", "Ellipse")},
				{annotate.KindSpotlight, st.tr("聚光灯", "Spot")},
			})
			ui.Dynamic(func() {
				cur := st.shapeMode.Get()
				pixpinChip(st.tr("描边", "Line"), cur == annotate.ShapeOutline, func() {
					st.shapeMode.Set(annotate.ShapeOutline)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ShapeMode = annotate.ShapeOutline })
				})
				pixpinChip(st.tr("实心", "Fill"), cur == annotate.ShapeFilled, func() {
					st.shapeMode.Set(annotate.ShapeFilled)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ShapeMode = annotate.ShapeFilled })
				})
				pixpinChip(st.tr("虚线", "Dash"), cur == annotate.ShapeDashed, func() {
					st.shapeMode.Set(annotate.ShapeDashed)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ShapeMode = annotate.ShapeDashed })
				})
				if kind == annotate.KindRect {
					rounded := st.cornerRadius.Get() > 0
					pixpinChip(st.tr("圆角", "Round"), rounded, func() {
						next := float64(8)
						if rounded {
							next = 0
						}
						st.cornerRadius.Set(next)
						cb.mutateSelected(func(a *annotate.Annotation) { a.CornerRadius = next * cb.averageScale })
					})
				}
			})
			divider()
			renderStrokeDots()
			divider()
			renderColors(false)
			renderRotate()

		case annotate.KindSpotlight:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindRect, st.tr("矩形", "Rect")},
				{annotate.KindEllipse, st.tr("椭圆", "Ellipse")},
				{annotate.KindSpotlight, st.tr("聚光灯", "Spot")},
			})
			ui.Dynamic(func() {
				sh := st.spotlightShape.Get()
				pixpinChip(st.tr("方框", "Box"), sh == annotate.SpotlightRect, func() {
					st.spotlightShape.Set(annotate.SpotlightRect)
					cb.mutateSelected(func(a *annotate.Annotation) { a.SpotlightShape = annotate.SpotlightRect })
				})
				pixpinChip(st.tr("圆框", "Oval"), sh == annotate.SpotlightEllipse, func() {
					st.spotlightShape.Set(annotate.SpotlightEllipse)
					cb.mutateSelected(func(a *annotate.Annotation) { a.SpotlightShape = annotate.SpotlightEllipse })
				})
			})
			divider()
			ui.Text(st.tr("暗度", "Dim")).Style(s.FontSize(11), s.TextColor(pt.TextSecondary), s.NoShrink(true))
			ui.Dynamic(func() {
				dim := st.spotlightDim.Get()
				for _, opt := range []struct {
					label string
					val   uint8
				}{{"30%", 76}, {"55%", 145}, {"75%", 195}} {
					opt := opt
					pixpinChip(opt.label, dim == opt.val, func() {
						st.spotlightDim.Set(opt.val)
						cb.mutateSelected(func(a *annotate.Annotation) { a.SpotlightDim = opt.val })
					})
				}
			})

		case annotate.KindBrush, annotate.KindHighlighter:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindBrush, st.tr("画笔", "Brush")},
				{annotate.KindHighlighter, st.tr("荧光笔", "Highlight")},
			})
			if kind == annotate.KindBrush {
				ui.Dynamic(func() {
					sm := st.smoothBrush.Get()
					pixpinChip(st.tr("平滑", "Smooth"), sm, func() {
						st.smoothBrush.Set(!sm)
						cb.mutateSelected(func(a *annotate.Annotation) { a.SmoothBrush = !sm })
					})
				})
				divider()
			}
			renderStrokeDots()
			divider()
			renderColors(true)

		case annotate.KindArrow:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindArrow, st.tr("箭头", "Arrow")},
				{annotate.KindPolyline, st.tr("折线", "Polyline")},
				{annotate.KindLine, st.tr("直线", "Line")},
			})
			ui.Dynamic(func() {
				as := st.arrowStyle.Get()
				pixpinChip(st.tr("实心", "Solid"), as == annotate.ArrowSolid, func() {
					st.arrowStyle.Set(annotate.ArrowSolid)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ArrowStyle = annotate.ArrowSolid })
				})
				pixpinChip(st.tr("细线", "Open"), as == annotate.ArrowOpen, func() {
					st.arrowStyle.Set(annotate.ArrowOpen)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ArrowStyle = annotate.ArrowOpen })
				})
				pixpinChip(st.tr("双向", "Double"), as == annotate.ArrowDouble, func() {
					st.arrowStyle.Set(annotate.ArrowDouble)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ArrowStyle = annotate.ArrowDouble })
				})
			})
			divider()
			renderStrokeDots()
			divider()
			renderColors(false)

		case annotate.KindPolyline, annotate.KindLine:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindArrow, st.tr("箭头", "Arrow")},
				{annotate.KindPolyline, st.tr("折线", "Polyline")},
				{annotate.KindLine, st.tr("直线", "Line")},
			})
			ui.Dynamic(func() {
				ls := st.lineStyle.Get()
				pixpinChip(st.tr("实线", "Solid"), ls == annotate.LineSolid, func() {
					st.lineStyle.Set(annotate.LineSolid)
					cb.mutateSelected(func(a *annotate.Annotation) { a.LineStyle = annotate.LineSolid })
				})
				pixpinChip(st.tr("虚线", "Dash"), ls == annotate.LineDashed, func() {
					st.lineStyle.Set(annotate.LineDashed)
					cb.mutateSelected(func(a *annotate.Annotation) { a.LineStyle = annotate.LineDashed })
				})
				pixpinChip(st.tr("波浪线", "Wavy"), ls == annotate.LineWavy, func() {
					st.lineStyle.Set(annotate.LineWavy)
					cb.mutateSelected(func(a *annotate.Annotation) { a.LineStyle = annotate.LineWavy })
				})
			})
			divider()
			renderStrokeDots()
			divider()
			renderColors(false)

		case annotate.KindMagnifier:
			ui.Dynamic(func() {
				ms := st.magnifierShape.Get()
				pixpinChip(st.tr("圆形", "Circle"), ms == annotate.MagnifierCircle, func() {
					st.magnifierShape.Set(annotate.MagnifierCircle)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MagnifierShape = annotate.MagnifierCircle })
				})
				pixpinChip(st.tr("矩形", "Rect"), ms == annotate.MagnifierRect, func() {
					st.magnifierShape.Set(annotate.MagnifierRect)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MagnifierShape = annotate.MagnifierRect })
				})
			})
			divider()
			ui.Dynamic(func() {
				z := st.magnifierZoom.Get()
				for _, opt := range []float64{1.5, 2.0, 3.0, 4.0} {
					opt := opt
					lbl := fmt.Sprintf("%.1f×", opt)
					if opt == math.Trunc(opt) {
						lbl = fmt.Sprintf("%.0f×", opt)
					}
					pixpinChip(lbl, math.Abs(z-opt) < 0.05, func() {
						st.magnifierZoom.Set(opt)
						cb.mutateSelected(func(a *annotate.Annotation) { a.MagnifierZoom = opt })
					})
				}
			})
			divider()
			ui.Dynamic(func() {
				conn := st.magnifierConn.Get()
				sh := st.magnifierShadow.Get()
				pixpinChip(st.tr("引出线", "Line"), conn, func() {
					st.magnifierConn.Set(!conn)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ShowConnector = !conn })
				})
				pixpinChip(st.tr("阴影", "Shadow"), sh, func() {
					st.magnifierShadow.Set(!sh)
					cb.mutateSelected(func(a *annotate.Annotation) { a.ShowShadow = !sh })
				})
			})
			divider()
			renderColors(false)

		case annotate.KindText:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindText, st.tr("文字", "Text")},
				{annotate.KindWatermark, st.tr("水印", "Watermark")},
			})
			action.ActionIcon(lucide.Minus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Max(10, st.textFontSize.Peek()-2)
				st.textFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindText {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			ui.Textf("%.0f", st.textFontSize).Style(s.Width(24), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(600), s.TextColor(pt.Text), s.NoShrink(true))
			action.ActionIcon(lucide.Plus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Min(72, st.textFontSize.Peek()+2)
				st.textFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindText {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			divider()
			ui.Dynamic(func() {
				bold := st.textBold.Get()
				stroke := st.textStroke.Get()
				bg := st.textBg.Get()
				pixpinChip("B", bold, func() {
					st.textBold.Set(!bold)
					cb.mutateSelected(func(a *annotate.Annotation) { a.TextBold = !bold })
				})
				pixpinChip(st.tr("描边", "Stroke"), stroke, func() {
					st.textStroke.Set(!stroke)
					cb.mutateSelected(func(a *annotate.Annotation) { a.TextStroke = !stroke })
				})
				pixpinChip(st.tr("底色", "Pill"), bg, func() {
					st.textBg.Set(!bg)
					cb.mutateSelected(func(a *annotate.Annotation) { a.TextBg = !bg })
				})
			})
			divider()
			renderColors(false)

		case annotate.KindWatermark:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindText, st.tr("文字", "Text")},
				{annotate.KindWatermark, st.tr("水印", "Watermark")},
			})
			ui.Row().Style(
				s.Width(104), s.Height(24), s.Padding(0, 7), s.Radius(6),
				s.Background(pt.PillBg), s.BorderWidth(1), s.BorderColor(pt.Rim),
				s.Align(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.TextInput(st.watermarkText).Placeholder("Kairo {date}").OnSubmit(func() {
					if cb.onApplyWM != nil {
						cb.onApplyWM()
					}
				}).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(pt.Text), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0))
			})
			action.ActionIcon(lucide.Minus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Max(12, st.watermarkFontSize.Peek()-2)
				st.watermarkFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindWatermark {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			ui.Textf("%.0f", st.watermarkFontSize).Style(s.Width(24), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(600), s.TextColor(pt.Text), s.NoShrink(true))
			action.ActionIcon(lucide.Plus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Min(64, st.watermarkFontSize.Peek()+2)
				st.watermarkFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindWatermark {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			ui.Dynamic(func() {
				wl := st.watermarkLayout.Get()
				pixpinChip(st.tr("平铺", "Tile"), wl == annotate.WatermarkTile, func() {
					st.watermarkLayout.Set(annotate.WatermarkTile)
					cb.mutateSelected(func(a *annotate.Annotation) { a.WatermarkLayout = annotate.WatermarkTile })
				})
				pixpinChip(st.tr("角落", "Corner"), wl == annotate.WatermarkCorner, func() {
					st.watermarkLayout.Set(annotate.WatermarkCorner)
					cb.mutateSelected(func(a *annotate.Annotation) { a.WatermarkLayout = annotate.WatermarkCorner })
				})
				pixpinChip(st.tr("居中", "Center"), wl == annotate.WatermarkCenter, func() {
					st.watermarkLayout.Set(annotate.WatermarkCenter)
					cb.mutateSelected(func(a *annotate.Annotation) { a.WatermarkLayout = annotate.WatermarkCenter })
				})
			})
			if cb.onApplyWM != nil {
				ui.ButtonBase().Label(st.tr("应用水印", "Apply")).Style(
					s.Height(22), s.Padding(0, 8), s.Radius(6), s.NoShrink(true),
					s.Background(pt.SelectionBlue), s.TextColor(s.RGB(255, 255, 255)),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				).OnClick(cb.onApplyWM).Children(func() {
					ui.Text(st.tr("应用水印", "Apply")).Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true))
				})
			}

		case annotate.KindStep:
			ui.Dynamic(func() {
				ss := st.stepStyle.Get()
				pixpinChip(st.tr("实心", "Filled"), ss == annotate.StepFilled, func() {
					st.stepStyle.Set(annotate.StepFilled)
					cb.mutateSelected(func(a *annotate.Annotation) { a.StepStyle = annotate.StepFilled })
				})
				pixpinChip(st.tr("描边", "Outline"), ss == annotate.StepOutline, func() {
					st.stepStyle.Set(annotate.StepOutline)
					cb.mutateSelected(func(a *annotate.Annotation) { a.StepStyle = annotate.StepOutline })
				})
				pixpinChip(st.tr("带箭头", "Pointer"), ss == annotate.StepArrow, func() {
					st.stepStyle.Set(annotate.StepArrow)
					cb.mutateSelected(func(a *annotate.Annotation) { a.StepStyle = annotate.StepArrow })
				})
			})
			divider()
			action.ActionIcon(lucide.Minus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := maxInt(1, st.stepNext.Peek()-1)
				st.stepNext.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindStep {
						a.StepNumber = next
					}
				})
			})
			ui.Textf("#%d", st.stepNext).Style(s.Width(28), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(600), s.TextColor(pt.Text), s.NoShrink(true))
			action.ActionIcon(lucide.Plus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := min(99, st.stepNext.Peek()+1)
				st.stepNext.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindStep {
						a.StepNumber = next
					}
				})
			})
			divider()
			action.ActionIcon(lucide.Minus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Max(14, st.stepFontSize.Peek()-2)
				st.stepFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindStep {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			ui.Textf("%.0f", st.stepFontSize).Style(s.Width(24), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(600), s.TextColor(pt.Text), s.NoShrink(true))
			action.ActionIcon(lucide.Plus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := math.Min(48, st.stepFontSize.Peek()+2)
				st.stepFontSize.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					if a.Kind == annotate.KindStep {
						a.Style.FontSize = next * cb.averageScale
					}
				})
			})
			divider()
			renderColors(false)

		case annotate.KindMosaic, annotate.KindBlur:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindMosaic, st.tr("马赛克", "Mosaic")},
				{annotate.KindAutoMosaic, st.tr("自动马赛克", "Auto")},
				{annotate.KindErase, st.tr("抹除", "Erase")},
			})
			ui.Dynamic(func() {
				brush := st.mosaicBrushMode.Get()
				pixpinChip(st.tr("框", "Box"), !brush, func() { st.mosaicBrushMode.Set(false) })
				pixpinChip(st.tr("刷", "Brush"), brush, func() { st.mosaicBrushMode.Set(true) })
			})
			divider()
			ui.Dynamic(func() {
				ms := st.mosaicStyle.Get()
				pixpinChip(st.tr("像素", "Pixel"), ms == annotate.MosaicPixel, func() {
					st.mosaicStyle.Set(annotate.MosaicPixel)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MosaicStyle = annotate.MosaicPixel })
				})
				pixpinChip(st.tr("模糊", "Blur"), ms == annotate.MosaicBlur, func() {
					st.mosaicStyle.Set(annotate.MosaicBlur)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MosaicStyle = annotate.MosaicBlur })
				})
				pixpinChip(st.tr("多边形", "Poly"), ms == annotate.MosaicLowPoly, func() {
					st.mosaicStyle.Set(annotate.MosaicLowPoly)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MosaicStyle = annotate.MosaicLowPoly })
				})
				pixpinChip(st.tr("条码", "Barcode"), ms == annotate.MosaicBarcode, func() {
					st.mosaicStyle.Set(annotate.MosaicBarcode)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MosaicStyle = annotate.MosaicBarcode })
				})
				pixpinChip(st.tr("纯色", "Solid"), ms == annotate.MosaicSolid, func() {
					st.mosaicStyle.Set(annotate.MosaicSolid)
					cb.mutateSelected(func(a *annotate.Annotation) { a.MosaicStyle = annotate.MosaicSolid })
				})
			})
			divider()
			action.ActionIcon(lucide.Minus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := maxInt(6, st.mosaicStrength.Peek()-2)
				st.mosaicStrength.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					a.BlockSize = int(math.Round(float64(next) * cb.averageScale))
					a.BlurRadius = int(math.Round(float64(next) * 0.65 * cb.averageScale))
				})
			})
			ui.Textf("%d", st.mosaicStrength).Style(s.Width(24), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(600), s.TextColor(pt.Text), s.NoShrink(true))
			action.ActionIcon(lucide.Plus(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12}).OnClick(func() {
				next := min(32, st.mosaicStrength.Peek()+2)
				st.mosaicStrength.Set(next)
				cb.mutateSelected(func(a *annotate.Annotation) {
					a.BlockSize = int(math.Round(float64(next) * cb.averageScale))
					a.BlurRadius = int(math.Round(float64(next) * 0.65 * cb.averageScale))
				})
			})

		case annotate.KindAutoMosaic:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindMosaic, st.tr("马赛克", "Mosaic")},
				{annotate.KindAutoMosaic, st.tr("自动马赛克", "Auto")},
				{annotate.KindErase, st.tr("抹除", "Erase")},
			})
			ui.Dynamic(func() {
				cur := st.autoStyle.Get()
				pickStyle := func(label string, style annotate.MosaicStyle) {
					pixpinChip(label, cur == style, func() {
						st.autoStyle.Set(style)
						if cb.onChangeAutoStyle != nil {
							cb.onChangeAutoStyle(style)
						}
					})
				}
				pickStyle(st.tr("条码", "Barcode"), annotate.MosaicBarcode)
				pickStyle(st.tr("纯色", "Solid"), annotate.MosaicSolid)
				pickStyle(st.tr("像素", "Pixel"), annotate.MosaicPixel)
				pickStyle(st.tr("模糊", "Blur"), annotate.MosaicBlur)
			})
			divider()
			ui.Dynamic(func() {
				_ = st.autoSummaryRev.Get()
				summary := st.autoSummary
				if len(summary) > 0 && cb.onToggleAutoCat != nil {
					for _, item := range summary {
						item := item
						lbl := fmt.Sprintf("%s %d", st.tr(item.LabelZh, item.LabelEn), item.Total)
						pixpinChip(lbl, item.Masked > 0, func() {
							cb.onToggleAutoCat(item.Group)
						})
					}
					return
				}
				toggle := func(label string, sig *ui.Signal[bool]) {
					v := sig.Get()
					pixpinChip(label, v, func() { sig.Set(!v) })
				}
				toggle(st.tr("头像", "Avatar"), st.autoAvatar)
				toggle(st.tr("人名", "Name"), st.autoPerson)
				toggle(st.tr("手机", "Phone"), st.autoPhone)
				toggle(st.tr("密钥", "Key"), st.autoSecret)
				toggle("QR", st.autoQR)
				toggle(st.tr("人脸", "Face"), st.autoFace)
			})
			divider()
			ui.Dynamic(func() {
				strict := st.autoStrict.Get()
				pixpinChip(st.tr("严格", "Strict"), strict, func() {
					st.autoStrict.Set(!strict)
				})
			})
			if cb.onAutoMosaic != nil {
				ui.Dynamic(func() {
					scanning := st.autoScanning.Get()
					lbl := st.tr("扫描打码", "Scan")
					if scanning {
						lbl = st.tr("扫描中…", "Scanning…")
					}
					ui.ButtonBase().Disabled(func() bool { return st.autoScanning.Get() }).Style(
						s.Height(22), s.Padding(0, 9), s.Radius(6), s.NoShrink(true),
						s.Background(pt.SelectionBlue), s.TextColor(s.RGB(255, 255, 255)),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					).OnClick(cb.onAutoMosaic).Children(func() {
						ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true))
					})
				})
			}
			ui.Show(func() bool { return st.autoStatus.Get() != "" }, func() {
				ui.Text(st.autoStatus).Style(s.FontSize(10.5), s.TextColor(pt.TextSecondary), s.SingleLine(true), s.NoShrink(true))
			})

		case annotate.KindErase:
			renderGroupTabs([]struct {
				kind  annotate.Kind
				label string
			}{
				{annotate.KindMosaic, st.tr("马赛克", "Mosaic")},
				{annotate.KindAutoMosaic, st.tr("自动马赛克", "Auto")},
				{annotate.KindErase, st.tr("抹除", "Erase")},
			})
			ui.Text(st.tr("框选区域自动融合背景抹除", "Drag over an object to smart-erase")).Style(s.FontSize(11), s.TextColor(pt.TextSecondary), s.SingleLine(true))

		default:
			renderColors(true)
			divider()
			renderStrokeDots()
		}
	})
}

type pixpinToolSlot struct {
	group    string
	kinds    []annotate.Kind
	current  func() annotate.Kind
	hasGroup bool
}

func (st *pixpinSubBarState) primarySlots() []pixpinToolSlot {
	return []pixpinToolSlot{
		{group: "shape", kinds: []annotate.Kind{annotate.KindRect, annotate.KindEllipse, annotate.KindSpotlight}, current: st.shapeTool.Get, hasGroup: true},
		{group: "arrow", kinds: []annotate.Kind{annotate.KindArrow, annotate.KindPolyline, annotate.KindLine}, current: st.arrowTool.Get, hasGroup: true},
		{group: "brush", kinds: []annotate.Kind{annotate.KindBrush, annotate.KindHighlighter}, current: st.brushTool.Get, hasGroup: true},
		{group: "magnifier", kinds: []annotate.Kind{annotate.KindMagnifier}, current: func() annotate.Kind { return annotate.KindMagnifier }},
		{group: "text", kinds: []annotate.Kind{annotate.KindText, annotate.KindWatermark}, current: st.textTool.Get, hasGroup: true},
		{group: "step", kinds: []annotate.Kind{annotate.KindStep}, current: func() annotate.Kind { return annotate.KindStep }},
		{group: "mosaic", kinds: []annotate.Kind{annotate.KindMosaic, annotate.KindAutoMosaic, annotate.KindErase, annotate.KindBlur}, current: st.mosaicTool.Get, hasGroup: true},
	}
}

func toolMetaFor(kind annotate.Kind) (i18n.Key, func() *ui.SVG) {
	switch kind {
	case annotate.KindEllipse:
		return i18n.ToolEllipse, lucide.Circle
	case annotate.KindSpotlight:
		return i18n.Spotlight, lucide.Lightbulb
	case annotate.KindArrow:
		return i18n.ToolArrow, lucide.MoveUpRight
	case annotate.KindPolyline:
		return i18n.ToolPolyline, lucide.Activity
	case annotate.KindLine:
		return i18n.ToolLine, lucide.Minus
	case annotate.KindBrush:
		return i18n.ToolBrush, lucide.Pencil
	case annotate.KindHighlighter:
		return i18n.ToolHighlighter, lucide.Highlighter
	case annotate.KindMagnifier:
		return i18n.ToolMagnifier, lucide.Search
	case annotate.KindText:
		return i18n.ToolText, lucide.Type
	case annotate.KindWatermark:
		return i18n.ToolWatermark, lucide.Droplet
	case annotate.KindStep:
		return i18n.ToolStep, lucide.Hash
	case annotate.KindMosaic:
		return i18n.ToolMosaic, lucide.Grid2x2
	case annotate.KindAutoMosaic:
		return i18n.ToolAutoMosaic, lucide.Wand2
	case annotate.KindErase:
		return i18n.ToolErase, lucide.Sparkles
	default:
		return i18n.ToolRect, lucide.Square
	}
}
