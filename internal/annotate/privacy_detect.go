package annotate

import (
	"image"
	"image/color"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xkrfer/kairo/internal/bridge"
)

// PrivacyScene classifies the dominant layout of a screenshot so scene-specific
// priors boost precision without blocking universal base detectors.
type PrivacyScene string

const (
	SceneGeneric  PrivacyScene = "generic"
	SceneChat     PrivacyScene = "chat"
	SceneOrder    PrivacyScene = "order"
	SceneCode     PrivacyScene = "code"
	SceneDocument PrivacyScene = "document"
)

var (
	reBankCard = regexp.MustCompile(`\b(?:\d{4}[\s\-]?){3,4}\d{1,4}\b`)
	reSecret   = regexp.MustCompile(`(?:\bsk-[A-Za-z0-9_\-]{12,}\b|\bghp_[A-Za-z0-9]{20,}\b|\bgithub_pat_[A-Za-z0-9_]{20,}\b|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z\-_]{30,}\b|\bxox[baprs]-[A-Za-z0-9\-]{10,}\b|\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\b|\bBearer\s+[A-Za-z0-9._\-]{16,})`)
	rePlate    = regexp.MustCompile(`[京津沪渝冀豫云辽黑湘皖鲁新苏浙赣鄂桂甘晋蒙陕吉闽贵粤青藏川宁琼][A-HJ-NP-Z][·•\s]?[A-HJ-NP-Z0-9]{5,6}`)
	reKVSecret = regexp.MustCompile(`(?i)(?:密码|口令|密钥|微信号|QQ号|订单号|运单号|快递单号|交易单号|商户单号|银行卡号?|卡号|token|secret|api[_-]?key|password|passwd|access[_-]?key)\s*[：:=]\s*([^\s,，;；"']{3,})`)
	reKVPerson = regexp.MustCompile(`(?:收货人|收件人|寄件人|联系人|姓名|户名|开户人|签收人|申请人|持卡人|宝宝名字定了|名字定了|名叫)\s*[：:为是]\s*([\p{Han}A-Za-z·]{2,12})`)
	reKVAddr   = regexp.MustCompile(`(?:收货地址|详细地址|家庭住址|联系地址|配送地址|住址|地址)\s*[：:]\s*(.{4,40})`)
	reCallName = regexp.MustCompile(`(?:^|[，,。！!？?\s])(?:改名|改叫|叫|名字叫|姓名为)\s*([\p{Han}]{2,5})`)
	reQuote    = regexp.MustCompile(`^([^\s:：，,。！!？?、]{1,12})[：:]\s*\S+`)
	reTimeOnly = regexp.MustCompile(`^(?:今天|昨天|前天|星期[一二三四五六日天]|周[一二三四五六日天]|上午|下午|晚上|凌晨|\d{1,2}月\d{1,2}日)?\s*\d{1,2}[:：]\d{2}$`)
	reCodeHint = regexp.MustCompile(`(?i)(?:Bearer\s|API_KEY|SECRET|TOKEN|PASSWORD|const\s|func\s|import\s|export\s|localhost:\d|127\.0\.0\.1|=>)`)
	reHighEnt  = regexp.MustCompile(`\b[A-Za-z0-9_\-]{24,}\b`)
)

// nonNameWords filters common Chinese non-name phrases after "叫" to avoid false positives.
var nonNameWords = map[string]bool{
	"什么": true, "哪个": true, "一下": true, "过来": true, "出去": true,
	"起来": true, "这个": true, "那个": true, "他们": true, "我们": true,
	"你们": true, "自己": true, "大家": true, "老板": true, "老师": true,
	"医生": true, "警察": true, "客服": true, "外卖": true, "滴滴": true,
	"快递": true, "一声": true, "两声": true, "停了": true, "好了": true,
	"人来": true, "车来": true, "醒了": true, "住了": true, "不动": true,
}

// nonQuotePrefixes filters common labels before a colon that are not chat author names.
var nonQuotePrefixes = map[string]bool{
	"提示": true, "注意": true, "备注": true, "说明": true, "时间": true,
	"状态": true, "地址": true, "电话": true, "手机": true, "邮箱": true,
	"姓名": true, "订单": true, "金额": true, "合计": true, "总计": true,
	"密码": true, "账号": true, "原因": true, "结果": true, "详情": true,
	"来源": true, "类型": true, "编号": true, "日期": true, "标题": true,
	"正文": true, "回复": true, "转发": true, "评论": true, "链接": true,
}

type privacyCandidate struct {
	rect       Rect
	category   string
	style      MosaicStyle
	confidence uint8
	text       string
}

// DetectPrivacyRegions runs the full Pass 1 pure on-device redaction fusion:
// universal visual & text detectors plus lightweight scene-routing priors.
func DetectPrivacyRegions(scan bridge.PrivacyScanResult, img *image.NRGBA, opts AutoMosaicOptions) []Annotation {
	if img == nil || img.Rect.Empty() {
		return nil
	}
	imgW, imgH := img.Rect.Dx(), img.Rect.Dy()
	blockSize := opts.BlockSize
	if blockSize <= 0 {
		blockSize = 12
	}
	blurRadius := opts.BlurRadius
	if blurRadius <= 0 {
		blurRadius = 10
	}
	textStyle := opts.Style
	avatarStyle := opts.AvatarStyle
	if avatarStyle == 0 && textStyle == MosaicBarcode {
		avatarStyle = MosaicAvatar
	}

	lineRects := make([]Rect, len(scan.Lines))
	for i, line := range scan.Lines {
		lineRects[i] = normToPixelRect(line.X, line.Y, line.W, line.H, imgW, imgH)
	}

	// Step 1: Visual avatar candidates from image margin geometry.
	var avatars []chatAvatarCandidate
	if opts.Avatar {
		avatars = detectChatAvatars(img, lineRects)
	}

	// Step 2: Classify scene (boosts precision; base detectors always run).
	scene := classifyPrivacyScene(scan.Lines, avatars)

	var candidates []privacyCandidate

	// Step 3: Visual hits (barcodes, faces, chat avatars).
	for _, v := range scan.VisualHits {
		r := normToPixelRect(v.X, v.Y, v.W, v.H, imgW, imgH)
		if r.Empty() {
			continue
		}
		switch v.Kind {
		case "barcode":
			if opts.QR {
				candidates = append(candidates, privacyCandidate{
					rect:       padPrivacyRect(r, imgW, imgH, 0.08, 0.08),
					category:   "qr",
					style:      textStyle,
					confidence: 2,
					text:       v.Text,
				})
			}
		case "face":
			if opts.Face {
				// Skip tiny faces already covered by a detected chat avatar.
				if overlapsAnyAvatar(r, avatars) {
					continue
				}
				conf := uint8(1)
				if opts.Strict || r.W < float64(imgW)*0.22 {
					conf = 2
				}
				candidates = append(candidates, privacyCandidate{
					rect:       padPrivacyRect(r, imgW, imgH, 0.12, 0.14),
					category:   "face",
					style:      MosaicBlur,
					confidence: conf,
				})
			}
		}
	}

	if opts.Avatar {
		for _, av := range avatars {
			candidates = append(candidates, privacyCandidate{
				rect:       av.rect,
				category:   "avatar",
				style:      avatarStyle,
				confidence: av.confidence,
			})
		}
	}

	// Step 4: Chat layout priors (nickname above bubble + quote-box author prefix).
	if opts.Person && (scene == SceneChat || len(avatars) > 0) {
		nickHits := detectChatNicknames(scan.Lines, lineRects, avatars, img)
		for _, hit := range nickHits {
			r := spanPixelRect(scan.Lines[hit.lineIdx], hit.startRune, hit.endRune, imgW, imgH)
			if r.Empty() {
				continue
			}
			candidates = append(candidates, privacyCandidate{
				rect:       padPrivacyRect(r, imgW, imgH, 0.10, 0.08),
				category:   "nickname",
				style:      textStyle,
				confidence: 2,
				text:       hit.snippet,
			})
		}
	}

	// Step 5: Universal text regex & structured KV matchers.
	for i, line := range scan.Lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		spans := detectTextRuleSpans(line.Text, scene, opts)
		for _, sp := range spans {
			r := spanPixelRect(line, sp.startRune, sp.endRune, imgW, imgH)
			if r.Empty() {
				continue
			}
			candidates = append(candidates, privacyCandidate{
				rect:       padPrivacyRect(r, imgW, imgH, 0.10, 0.08),
				category:   sp.category,
				style:      textStyle,
				confidence: sp.confidence,
				text:       sp.snippet,
			})
		}
		_ = i
	}

	// Step 6: Offline NLTagger entities from Pass 1 Swift scan.
	if opts.Person {
		for _, sh := range scan.SpanHits {
			if sh.LineIdx < 0 || sh.LineIdx >= len(scan.Lines) {
				continue
			}
			if !opts.Strict && sh.Category == "org" {
				continue
			}
			line := scan.Lines[sh.LineIdx]
			r := spanPixelRect(line, sh.StartRune, sh.EndRune, imgW, imgH)
			if r.Empty() {
				continue
			}
			conf := uint8(1)
			if sh.Confidence >= 0.75 || sh.Category == "person" {
				conf = 2
			}
			candidates = append(candidates, privacyCandidate{
				rect:       padPrivacyRect(r, imgW, imgH, 0.10, 0.08),
				category:   normalizePrivacyCategory(sh.Category),
				style:      textStyle,
				confidence: conf,
			})
		}
	}

	return materializePrivacyAnnotations(candidates, nil, img, blockSize, blurRadius)
}

// BuildSemanticPrivacyAnnotations maps Pass 2 FoundationModels span hits into
// non-duplicate Annotations ready to be appended incrementally onto the stack.
func BuildSemanticPrivacyAnnotations(
	lines []bridge.PrivacyLine,
	spans []bridge.PrivacySpanHit,
	existing []Annotation,
	img *image.NRGBA,
	opts AutoMosaicOptions,
) []Annotation {
	if img == nil || img.Rect.Empty() || len(spans) == 0 || !opts.Person {
		return nil
	}
	imgW, imgH := img.Rect.Dx(), img.Rect.Dy()
	blockSize := opts.BlockSize
	if blockSize <= 0 {
		blockSize = 12
	}
	blurRadius := opts.BlurRadius
	if blurRadius <= 0 {
		blurRadius = 10
	}
	var candidates []privacyCandidate
	for _, sh := range spans {
		if sh.LineIdx < 0 || sh.LineIdx >= len(lines) {
			continue
		}
		if !opts.Strict && sh.Category == "org" {
			continue
		}
		r := spanPixelRect(lines[sh.LineIdx], sh.StartRune, sh.EndRune, imgW, imgH)
		if r.Empty() {
			continue
		}
		candidates = append(candidates, privacyCandidate{
			rect:       padPrivacyRect(r, imgW, imgH, 0.10, 0.08),
			category:   normalizePrivacyCategory(sh.Category),
			style:      opts.Style,
			confidence: 2,
		})
	}
	return materializePrivacyAnnotations(candidates, existing, img, blockSize, blurRadius)
}

func materializePrivacyAnnotations(
	candidates []privacyCandidate,
	existing []Annotation,
	img *image.NRGBA,
	blockSize, blurRadius int,
) []Annotation {
	if len(candidates) == 0 {
		return nil
	}
	// Prioritize higher confidence, then wider enclosing spans on the same line
	// (e.g. full "王沐宸锦悦" beats split "王沐宸" + "锦悦").
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].confidence != candidates[j].confidence {
			return candidates[i].confidence > candidates[j].confidence
		}
		ai := candidates[i].rect.W * candidates[i].rect.H
		aj := candidates[j].rect.W * candidates[j].rect.H
		return ai > aj
	})

	existingRects := make([]Rect, 0, len(existing))
	for _, ann := range existing {
		if ann.Kind == KindMosaic || ann.Kind == KindBlur {
			existingRects = append(existingRects, ann.Bounds())
		}
	}

	var kept []privacyCandidate
	for _, cand := range candidates {
		if cand.rect.W < 4 || cand.rect.H < 4 {
			continue
		}
		dup := false
		for _, er := range existingRects {
			if rectOverlapRatio(cand.rect, er) >= 0.55 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		for _, prev := range kept {
			if prev.category == "avatar" && cand.category != "avatar" {
				continue
			}
			if cand.category == "avatar" && prev.category != "avatar" {
				continue
			}
			if rectOverlapRatio(cand.rect, prev.rect) >= 0.55 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		kept = append(kept, cand)
	}
	kept = mergeAdjacentSameCategory(kept)

	out := make([]Annotation, 0, len(kept))
	for _, k := range kept {
		pixR := pixelBounds(k.rect, img.Rect)
		bg := sampleOuterMedianColor(img, pixR)
		out = append(out, Annotation{
			Kind:           KindMosaic,
			Start:          Point{X: k.rect.X, Y: k.rect.Y},
			End:            Point{X: k.rect.X + k.rect.W, Y: k.rect.Y + k.rect.H},
			BlockSize:      blockSize,
			BlurRadius:     blurRadius,
			MosaicStyle:    k.style,
			AutoCategory:   k.category,
			AutoConfidence: k.confidence,
			AutoBgColor:    bg,
		})
	}
	return out
}

func normToPixelRect(nx, ny, nw, nh float64, imgW, imgH int) Rect {
	if nw <= 0 || nh <= 0 || imgW <= 0 || imgH <= 0 {
		return Rect{}
	}
	x := nx * float64(imgW)
	y := (1.0 - ny - nh) * float64(imgH)
	w := nw * float64(imgW)
	h := nh * float64(imgH)
	return clampRectToImage(Rect{X: x, Y: y, W: w, H: h}, imgW, imgH)
}

func clampRectToImage(r Rect, imgW, imgH int) Rect {
	x1 := math.Max(0, r.X)
	y1 := math.Max(0, r.Y)
	x2 := math.Min(float64(imgW), r.X+r.W)
	y2 := math.Min(float64(imgH), r.Y+r.H)
	if x2 <= x1 || y2 <= y1 {
		return Rect{}
	}
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

func padPrivacyRect(r Rect, imgW, imgH int, padXRatio, padYRatio float64) Rect {
	padX := math.Max(3, r.H*padXRatio)
	padY := math.Max(2, r.H*padYRatio)
	return clampRectToImage(Rect{
		X: r.X - padX,
		Y: r.Y - padY,
		W: r.W + padX*2,
		H: r.H + padY*2,
	}, imgW, imgH)
}

// spanPixelRect maps [startRune, endRune) inside a PrivacyLine to physical pixels
// using Vision's exact per-rune CharBoxes when available, or weighted width
// interpolation as fallback.
func spanPixelRect(line bridge.PrivacyLine, startRune, endRune, imgW, imgH int) Rect {
	runes := []rune(line.Text)
	n := len(runes)
	if n == 0 || startRune < 0 || endRune <= startRune {
		return Rect{}
	}
	if endRune > n {
		endRune = n
	}
	if len(line.CharBoxes) == n {
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for i := startRune; i < endRune; i++ {
			cb := line.CharBoxes[i]
			if cb.W <= 0 || cb.H <= 0 {
				continue
			}
			pr := normToPixelRect(cb.X, cb.Y, cb.W, cb.H, imgW, imgH)
			if pr.Empty() {
				continue
			}
			if pr.X < minX {
				minX = pr.X
			}
			if pr.Y < minY {
				minY = pr.Y
			}
			if pr.X+pr.W > maxX {
				maxX = pr.X + pr.W
			}
			if pr.Y+pr.H > maxY {
				maxY = pr.Y + pr.H
			}
		}
		if maxX > minX && maxY > minY {
			return clampRectToImage(Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}, imgW, imgH)
		}
	}

	// Weighted proportional fallback (CJK full-width = 1.0, space = 0.35, ASCII = 0.55).
	base := normToPixelRect(line.X, line.Y, line.W, line.H, imgW, imgH)
	if base.Empty() {
		return Rect{}
	}
	var total, startW, endW float64
	for i, r := range runes {
		w := runeWidthWeight(r)
		if i < startRune {
			startW += w
		}
		if i < endRune {
			endW += w
		}
		total += w
	}
	if total <= 0 {
		return base
	}
	sx := base.X + base.W*(startW/total)
	sw := math.Max(8, base.W*((endW-startW)/total))
	return clampRectToImage(Rect{X: sx, Y: base.Y, W: sw, H: base.H}, imgW, imgH)
}

func runeWidthWeight(r rune) float64 {
	if unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x30FF) || (r >= 0xAC00 && r <= 0xD7AF) || (r >= 0xFF00 && r <= 0xFF60) {
		return 1.0
	}
	if unicode.IsSpace(r) {
		return 0.35
	}
	return 0.55
}

func classifyPrivacyScene(lines []bridge.PrivacyLine, avatars []chatAvatarCandidate) PrivacyScene {
	if len(avatars) >= 1 {
		return SceneChat
	}
	var timeHits, orderHits, codeHits, docHits int
	for _, l := range lines {
		t := strings.TrimSpace(l.Text)
		if t == "" {
			continue
		}
		if reTimeOnly.MatchString(t) {
			timeHits++
		}
		if strings.Contains(t, "收货人") || strings.Contains(t, "订单号") || strings.Contains(t, "运单号") || strings.Contains(t, "实付款") || strings.Contains(t, "收货地址") {
			orderHits++
		}
		if reCodeHint.MatchString(t) {
			codeHits++
		}
		if strings.Contains(t, "公民身份号码") || strings.Contains(t, "身份证") || strings.Contains(t, "甲方") || strings.Contains(t, "签字") {
			docHits++
		}
	}
	switch {
	case timeHits >= 1 && len(lines) >= 3:
		return SceneChat
	case orderHits >= 2:
		return SceneOrder
	case codeHits >= 2:
		return SceneCode
	case docHits >= 2:
		return SceneDocument
	default:
		return SceneGeneric
	}
}

type ruleSpan struct {
	startRune  int
	endRune    int
	category   string
	confidence uint8
	snippet    string
}

func detectTextRuleSpans(text string, scene PrivacyScene, opts AutoMosaicOptions) []ruleSpan {
	var out []ruleSpan
	addBytes := func(startByte, endByte int, cat string, conf uint8) {
		if endByte <= startByte || startByte < 0 || endByte > len(text) {
			return
		}
		sr := utf8.RuneCountInString(text[:startByte])
		er := sr + utf8.RuneCountInString(text[startByte:endByte])
		if er > sr {
			out = append(out, ruleSpan{
				startRune:  sr,
				endRune:    er,
				category:   cat,
				confidence: conf,
				snippet:    text[startByte:endByte],
			})
		}
	}

	if opts.Email {
		for _, loc := range reEmail.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "email", 2)
		}
	}
	if opts.URL {
		for _, loc := range reURL.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "url", 2)
		}
	}
	if opts.IP {
		for _, loc := range reIPv4.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "ip", 2)
		}
	}
	if opts.Phone {
		for _, loc := range rePhone.FindAllStringIndex(text, -1) {
			if !isPhoneDigitBoundary(text, loc[0], loc[1]) {
				continue
			}
			addBytes(loc[0], loc[1], "phone", 2)
		}
	}
	if opts.IDCard {
		for _, loc := range reIDCard.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "id", 2)
		}
	}
	if opts.Secret {
		for _, loc := range reSecret.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "secret", 2)
		}
		for _, loc := range reBankCard.FindAllStringIndex(text, -1) {
			if passesLuhn(text[loc[0]:loc[1]]) {
				addBytes(loc[0], loc[1], "secret", 2)
			}
		}
		for _, loc := range rePlate.FindAllStringIndex(text, -1) {
			addBytes(loc[0], loc[1], "id", 2)
		}
		for _, loc := range reKVSecret.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) >= 4 && loc[2] >= 0 && loc[3] > loc[2] {
				addBytes(loc[2], loc[3], "secret", 2)
			}
		}
		if scene == SceneCode {
			for _, loc := range reHighEnt.FindAllStringIndex(text, -1) {
				tok := text[loc[0]:loc[1]]
				if shannonEntropy(tok) >= 3.8 && hasMixedCharClasses(tok) {
					addBytes(loc[0], loc[1], "secret", 2)
				}
			}
		}
	}
	if opts.Person {
		for _, loc := range reKVPerson.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) >= 4 && loc[2] >= 0 && loc[3] > loc[2] {
				addBytes(loc[2], loc[3], "person", 2)
			}
		}
		for _, loc := range reCallName.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) >= 4 && loc[2] >= 0 && loc[3] > loc[2] {
				name := text[loc[2]:loc[3]]
				if !nonNameWords[name] {
					addBytes(loc[2], loc[3], "person", 2)
				}
			}
		}
		for _, loc := range reKVAddr.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) >= 4 && loc[2] >= 0 && loc[3] > loc[2] {
				addBytes(loc[2], loc[3], "address", 2)
			}
		}
	}
	return out
}

func isPhoneDigitBoundary(text string, start, end int) bool {
	if start > 0 && text[start-1] >= '0' && text[start-1] <= '9' {
		return false
	}
	if end < len(text) && text[end] >= '0' && text[end] <= '9' {
		return false
	}
	// Expand across adjacent digits/spaces/hyphens to avoid matching a 10/11-digit
	// slice inside a 16-19 digit bank card or long order number.
	lo, hi := start, end
	for lo > 0 && (text[lo-1] >= '0' && text[lo-1] <= '9' || text[lo-1] == ' ' || text[lo-1] == '-') {
		lo--
	}
	for hi < len(text) && (text[hi] >= '0' && text[hi] <= '9' || text[hi] == ' ' || text[hi] == '-') {
		hi++
	}
	digits := 0
	for i := lo; i < hi; i++ {
		if text[i] >= '0' && text[i] <= '9' {
			digits++
		}
	}
	return digits >= 10 && digits <= 13
}

func passesLuhn(raw string) bool {
	var digits []int
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
		}
	}
	if len(digits) < 16 || len(digits) > 19 {
		return false
	}
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := digits[i]
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	var counts [256]int
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	var ent float64
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		ent -= p * math.Log2(p)
	}
	return ent
}

func hasMixedCharClasses(s string) bool {
	var hasLower, hasUpper, hasDigit bool
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	return hasDigit && (hasLower || hasUpper)
}

type chatAvatarCandidate struct {
	rect       Rect
	isLeft     bool
	confidence uint8
}

// detectChatAvatars locates square, visually textured avatar boxes along the
// left and right margins of a chat screenshot using background color distance.
func detectChatAvatars(img *image.NRGBA, lineRects []Rect) []chatAvatarCandidate {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w < 120 || h < 80 || len(lineRects) == 0 {
		return nil
	}

	canvasBg := estimateCanvasBackground(img)
	minAv := math.Max(22, float64(w)*0.045)
	maxAv := math.Min(float64(w)*0.22, math.Max(160, float64(w)*0.18))

	// Scan left margin strip [0, 22% W] and right margin strip [78% W, W].
	leftX1 := int(math.Round(float64(w) * 0.22))
	rightX0 := int(math.Round(float64(w) * 0.78))

	var out []chatAvatarCandidate
	scanStrip := func(sx0, sx1 int, isLeft bool) {
		blobs := findNonBackgroundBlobs(img, sx0, sx1, canvasBg, 28)
		for _, b := range blobs {
			bw, bh := b.W, b.H
			if bw < minAv || bh < minAv || bw > maxAv || bh > maxAv {
				continue
			}
			aspect := bw / bh
			if aspect < 0.76 || aspect > 1.32 {
				continue
			}
			// Must sit near outer margin rather than floating in center.
			if isLeft && b.X > float64(w)*0.12 {
				continue
			}
			if !isLeft && b.X+b.W < float64(w)*0.88 {
				continue
			}
			// Must have photo/icon visual texture (not a flat UI card).
			if regionColorStddev(img, b) < 14 {
				continue
			}
			// Must align vertically near at least one recognized OCR line.
			if !hasNearbyTextLine(b, lineRects, isLeft, float64(w)) {
				continue
			}
			// Normalize slightly clipped avatars (e.g. bright sky top edge) to a clean square
			// with small bleed so rounded corners are completely erased.
			side := math.Max(b.W, b.H)
			sq := b
			if b.H < side {
				// Grow upward first since bright skies/backgrounds commonly clip the top edge.
				sq.Y -= side - b.H
				sq.H = side
			} else if b.W < side {
				if isLeft {
					sq.W = side
				} else {
					sq.X -= side - b.W
					sq.W = side
				}
			}
			pad := 3.0
			sq = clampRectToImage(Rect{X: sq.X - pad, Y: sq.Y - pad, W: sq.W + pad*2, H: sq.H + pad*2}, w, h)
			out = append(out, chatAvatarCandidate{
				rect:       sq,
				isLeft:     isLeft,
				confidence: 2,
			})
		}
	}
	scanStrip(0, leftX1, true)
	scanStrip(rightX0, w, false)

	return out
}

func estimateCanvasBackground(img *image.NRGBA) color.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var rs, gs, bs []uint8
	stepY := max(1, h/48)
	xs := []int{2, 4, w - 3, w - 5, w / 2}
	for _, x := range xs {
		if x < 0 || x >= w {
			continue
		}
		for y := 2; y < h-2; y += stepY {
			off := y*img.Stride + x*4
			rs = append(rs, img.Pix[off])
			gs = append(gs, img.Pix[off+1])
			bs = append(bs, img.Pix[off+2])
		}
	}
	if len(rs) == 0 {
		return color.NRGBA{R: 237, G: 237, B: 237, A: 255}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i] < rs[j] })
	sort.Slice(gs, func(i, j int) bool { return gs[i] < gs[j] })
	sort.Slice(bs, func(i, j int) bool { return bs[i] < bs[j] })
	mid := len(rs) / 2
	return color.NRGBA{R: rs[mid], G: gs[mid], B: bs[mid], A: 255}
}

func findNonBackgroundBlobs(img *image.NRGBA, sx0, sx1 int, bg color.NRGBA, thresh int) []Rect {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	sx0 = clampIntRange(sx0, 0, w)
	sx1 = clampIntRange(sx1, sx0, w)
	stripW := sx1 - sx0
	if stripW < 8 || h < 8 {
		return nil
	}
	step := max(2, min(4, stripW/32))
	gw := (stripW + step - 1) / step
	gh := (h + step - 1) / step
	grid := make([]uint8, gw*gh)

	for gy := 0; gy < gh; gy++ {
		py := min(h-1, gy*step)
		for gx := 0; gx < gw; gx++ {
			px := min(sx1-1, sx0+gx*step)
			off := py*img.Stride + px*4
			dr := absInt(int(img.Pix[off]) - int(bg.R))
			dg := absInt(int(img.Pix[off+1]) - int(bg.G))
			db := absInt(int(img.Pix[off+2]) - int(bg.B))
			if dr+dg+db >= thresh*3 {
				grid[gy*gw+gx] = 1
			}
		}
	}

	visited := make([]bool, gw*gh)
	var rects []Rect
	queue := make([]int, 0, 128)
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

	for idx := 0; idx < gw*gh; idx++ {
		if grid[idx] == 0 || visited[idx] {
			continue
		}
		visited[idx] = true
		queue = queue[:0]
		queue = append(queue, idx)
		minGX, maxGX := idx%gw, idx%gw
		minGY, maxGY := idx/gw, idx/gw
		count := 0

		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			cx, cy := cur%gw, cur/gw
			count++
			if cx < minGX {
				minGX = cx
			}
			if cx > maxGX {
				maxGX = cx
			}
			if cy < minGY {
				minGY = cy
			}
			if cy > maxGY {
				maxGY = cy
			}
			for _, d := range dirs {
				nx, ny := cx+d[0], cy+d[1]
				if nx < 0 || ny < 0 || nx >= gw || ny >= gh {
					continue
				}
				nIdx := ny*gw + nx
				if grid[nIdx] == 1 && !visited[nIdx] {
					visited[nIdx] = true
					queue = append(queue, nIdx)
				}
			}
		}

		// Filter sparse/hollow artifacts; avatars fill most of their bounding square.
		area := (maxGX - minGX + 1) * (maxGY - minGY + 1)
		if count < 12 || float64(count)/float64(max(1, area)) < 0.45 {
			continue
		}
		rx := float64(sx0 + minGX*step)
		ry := float64(minGY * step)
		rw := float64((maxGX - minGX + 1) * step)
		rh := float64((maxGY - minGY + 1) * step)
		rects = append(rects, clampRectToImage(Rect{X: rx, Y: ry, W: rw, H: rh}, w, h))
	}
	return rects
}

func regionColorStddev(img *image.NRGBA, r Rect) float64 {
	b := pixelBounds(r, img.Rect)
	if b.Empty() {
		return 0
	}
	step := max(1, min(b.Dx(), b.Dy())/16)
	var sumR, sumG, sumB float64
	var sumR2, sumG2, sumB2 float64
	var n float64
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			off := y*img.Stride + x*4
			fr, fg, fb := float64(img.Pix[off]), float64(img.Pix[off+1]), float64(img.Pix[off+2])
			sumR += fr
			sumG += fg
			sumB += fb
			sumR2 += fr * fr
			sumG2 += fg * fg
			sumB2 += fb * fb
			n++
		}
	}
	if n < 2 {
		return 0
	}
	channelStd := func(s, s2 float64) float64 {
		mean := s / n
		v := s2/n - mean*mean
		if v <= 0 {
			return 0
		}
		return math.Sqrt(v)
	}
	return math.Max(channelStd(sumR, sumR2), math.Max(channelStd(sumG, sumG2), channelStd(sumB, sumB2)))
}

func hasNearbyTextLine(av Rect, lines []Rect, isLeft bool, imgW float64) bool {
	for _, lr := range lines {
		if lr.Empty() {
			continue
		}
		// Vertical proximity: text starts near or overlaps avatar vertical span.
		if lr.Y+lr.H < av.Y-av.H*0.6 || lr.Y > av.Y+av.H*1.8 {
			continue
		}
		if isLeft && lr.X >= av.X+av.W*0.7 && lr.X <= av.X+av.W*4.5 {
			return true
		}
		if !isLeft && lr.X+lr.W <= av.X+av.W*0.3 && lr.X+lr.W >= av.X-imgW*0.65 {
			return true
		}
	}
	return false
}

func overlapsAnyAvatar(r Rect, avatars []chatAvatarCandidate) bool {
	for _, av := range avatars {
		if rectOverlapRatio(r, av.rect) >= 0.35 {
			return true
		}
	}
	return false
}

type chatNicknameHit struct {
	lineIdx   int
	startRune int
	endRune   int
	snippet   string
}

func detectChatNicknames(
	lines []bridge.PrivacyLine,
	lineRects []Rect,
	avatars []chatAvatarCandidate,
	img *image.NRGBA,
) []chatNicknameHit {
	var out []chatNicknameHit
	matchedLine := make([]bool, len(lines))

	// 1. Sender nickname sitting immediately to the right of a left avatar's top edge.
	for _, av := range avatars {
		if !av.isLeft {
			continue
		}
		bestIdx := -1
		bestScore := math.Inf(1)
		for i, lr := range lineRects {
			if lr.Empty() || matchedLine[i] {
				continue
			}
			txt := strings.TrimSpace(lines[i].Text)
			rc := utf8.RuneCountInString(txt)
			if rc == 0 || rc > 20 || reTimeOnly.MatchString(txt) {
				continue
			}
			dx := lr.X - (av.rect.X + av.rect.W)
			if dx < -4 || dx > av.rect.W*1.6 {
				continue
			}
			// Nickname sits near the top half of the avatar, above the message bubble.
			if lr.Y < av.rect.Y-lr.H*0.7 || lr.Y > av.rect.Y+av.rect.H*0.52 {
				continue
			}
			// Must sit above another message line nearby, OR be noticeably shorter/smaller than avatar height.
			if lr.H > av.rect.H*0.65 {
				continue
			}
			score := math.Abs(lr.Y-av.rect.Y) + math.Max(0, dx)*0.5
			if score < bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			// Verify this candidate sits above a message bubble (not the message bubble itself).
			candRect := lineRects[bestIdx]
			hasMessageBelow := false
			for j, other := range lineRects {
				if j == bestIdx || other.Empty() {
					continue
				}
				if other.Y > candRect.Y+candRect.H*0.4 && other.Y < av.rect.Y+av.rect.H*2.2 &&
					math.Abs(other.X-candRect.X) < av.rect.W*1.5 {
					hasMessageBelow = true
					break
				}
			}
			if hasMessageBelow {
				matchedLine[bestIdx] = true
				nRunes := utf8.RuneCountInString(lines[bestIdx].Text)
				out = append(out, chatNicknameHit{
					lineIdx:   bestIdx,
					startRune: 0,
					endRune:   nRunes,
					snippet:   lines[bestIdx].Text,
				})
			}
		}
	}

	// 2. Quoted-reply author name before colon (e.g. "浩浩：这是新开的楼盘吗").
	canvasBg := estimateCanvasBackground(img)
	for i, line := range lines {
		if matchedLine[i] {
			continue
		}
		trimmed := strings.TrimSpace(line.Text)
		if reTimeOnly.MatchString(trimmed) {
			continue
		}
		m := reQuote.FindStringSubmatchIndex(line.Text)
		if len(m) < 4 {
			continue
		}
		prefix := line.Text[m[2]:m[3]]
		prefixRunes := utf8.RuneCountInString(prefix)
		if prefixRunes < 1 || prefixRunes > 10 || nonQuotePrefixes[prefix] || isAllDigits(prefix) {
			continue
		}
		// Skip sentence-like prefixes such as "宝宝名字定了：..." (handled by reKVPerson).
		if strings.HasSuffix(prefix, "定了") || strings.HasSuffix(prefix, "如下") || strings.HasSuffix(prefix, "包括") {
			continue
		}
		// Confirm the line sits inside a muted quote box (darker than white bubble) or after a chat message.
		lr := lineRects[i]
		bg := sampleOuterMedianColor(img, pixelBounds(lr, img.Rect))
		isQuoteBg := isMutedQuoteBoxColor(bg, canvasBg)
		if !isQuoteBg && prefixRunes > 4 {
			continue
		}
		sr := utf8.RuneCountInString(line.Text[:m[2]])
		er := sr + prefixRunes
		out = append(out, chatNicknameHit{
			lineIdx:   i,
			startRune: sr,
			endRune:   er,
			snippet:   prefix,
		})
	}
	return out
}

func isMutedQuoteBoxColor(bg, canvas color.NRGBA) bool {
	// Quote boxes in WeChat/Feishu/Slack are slightly darker than canvas in light mode
	// or slightly lighter than canvas in dark mode, and not bright pure white/green.
	lumaBg := 0.299*float64(bg.R) + 0.587*float64(bg.G) + 0.114*float64(bg.B)
	lumaCanvas := 0.299*float64(canvas.R) + 0.587*float64(canvas.G) + 0.114*float64(canvas.B)
	isNeutral := absInt(int(bg.R)-int(bg.G)) < 16 && absInt(int(bg.G)-int(bg.B)) < 16
	if !isNeutral {
		return false
	}
	if lumaCanvas > 160 {
		// Light mode: quote box sits between ~195 and canvas-4 (e.g., #E2E2E2 vs #EDEDED canvas and #FFFFFF bubble).
		return lumaBg >= 185 && lumaBg <= lumaCanvas-3
	}
	// Dark mode: quote box is slightly brighter than dark canvas.
	return lumaBg >= lumaCanvas+6 && lumaBg <= lumaCanvas+55
}

func normalizePrivacyCategory(cat string) string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "person", "name":
		return "person"
	case "nickname", "nick":
		return "nickname"
	case "address", "location":
		return "address"
	case "org", "organization":
		return "org"
	default:
		return cat
	}
}

func rectOverlapRatio(a, b Rect) float64 {
	x1 := math.Max(a.X, b.X)
	y1 := math.Max(a.Y, b.Y)
	x2 := math.Min(a.X+a.W, b.X+b.W)
	y2 := math.Min(a.Y+a.H, b.Y+b.H)
	if x2 <= x1 || y2 <= y1 {
		return 0
	}
	inter := (x2 - x1) * (y2 - y1)
	areaA := a.W * a.H
	areaB := b.W * b.H
	if areaA <= 0 || areaB <= 0 {
		return 0
	}
	minArea := math.Min(areaA, areaB)
	iou := inter / (areaA + areaB - inter)
	containment := inter / minArea
	return math.Max(iou, containment)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func mergeAdjacentSameCategory(items []privacyCandidate) []privacyCandidate {
	if len(items) < 2 {
		return items
	}
	merged := make([]privacyCandidate, 0, len(items))
	used := make([]bool, len(items))
	for i := 0; i < len(items); i++ {
		if used[i] {
			continue
		}
		cur := items[i]
		used[i] = true
		if cur.category == "person" || cur.category == "address" {
			changed := true
			for changed {
				changed = false
				for j := 0; j < len(items); j++ {
					if used[j] || items[j].category != cur.category {
						continue
					}
					other := items[j].rect
					vOverlap := math.Min(cur.rect.Y+cur.rect.H, other.Y+other.H) - math.Max(cur.rect.Y, other.Y)
					minH := math.Min(cur.rect.H, other.H)
					if minH <= 0 || vOverlap/minH < 0.6 {
						continue
					}
					gap := math.Max(other.X-(cur.rect.X+cur.rect.W), cur.rect.X-(other.X+other.W))
					if gap <= math.Max(cur.rect.H, other.H)*0.45 {
						x1 := math.Min(cur.rect.X, other.X)
						y1 := math.Min(cur.rect.Y, other.Y)
						x2 := math.Max(cur.rect.X+cur.rect.W, other.X+other.W)
						y2 := math.Max(cur.rect.Y+cur.rect.H, other.Y+other.H)
						cur.rect = Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
						if items[j].confidence > cur.confidence {
							cur.confidence = items[j].confidence
						}
						used[j] = true
						changed = true
					}
				}
			}
		}
		merged = append(merged, cur)
	}
	return merged
}
