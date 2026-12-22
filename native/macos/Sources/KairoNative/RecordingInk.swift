import AppKit

// The transparent panel is the only Kairo window included by the recording
// filter. It occupies the exact source rectangle, so AppKit and the screen
// compositor handle Retina scaling, including downscaled recordings.
@MainActor final class RecordingInk: NSView {
    enum Tool: Int { case pointer, pen, marker, arrow, rectangle, ellipse, step, spotlight, text }

    struct Mark {
        let id = UUID()
        let tool: Tool
        let color: NSColor
        let number: Int
        var points: [CGPoint]
        var text = ""
        var expires: TimeInterval?

        func opacity(at time: TimeInterval) -> CGFloat {
            guard let expires else { return 1 }
            return min(1, max(0, (expires - time) / 0.6))
        }
    }

    private(set) var marks: [Mark] = []
    private var previous: [[Mark]] = []
    private var undone: [[Mark]] = []
    private var draft: Mark?
    private let tools = NSPopUpButton()
    private let colors = NSPopUpButton()
    private let caption = NSTextField()
    private let fade = NSButton(checkboxWithTitle: "", target: nil, action: nil)
    private var fadeTask: Task<Void, Never>?
    private var nextExpiry: TimeInterval?
    private let palette: [NSColor] = [.systemRed, .systemYellow, .systemBlue, .systemGreen, .white]
    private let undoButton = NSButton(), redoButton = NSButton(), clearButton = NSButton()
    private var tool: Tool { Tool(rawValue: tools.indexOfSelectedItem) ?? .pointer }
    override var isFlipped: Bool { true }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    static func panel(frame: CGRect, chinese: Bool) -> NSPanel {
        let panel = NSPanel(
            contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.backgroundColor = .clear
        panel.isOpaque = false
        panel.hasShadow = false
        panel.hidesOnDeactivate = false
        panel.ignoresMouseEvents = true
        panel.level = .floating
        panel.collectionBehavior = [.fullScreenAuxiliary, .transient, .ignoresCycle]
        panel.animationBehavior = .none
        let ink = RecordingInk(frame: CGRect(origin: .zero, size: frame.size))
        ink.configure(chinese: chinese)
        panel.contentView = ink
        panel.orderFrontRegardless()
        return panel
    }

    var controls: [NSView] { [tools, colors, caption, fade, undoButton, redoButton, clearButton] }

    func configure(chinese: Bool) {
        tools.addItems(
            withTitles: chinese
                ? ["操作桌面", "画笔", "荧光笔", "箭头", "矩形", "椭圆", "步骤", "聚光灯", "文字"]
                : ["Interact", "Pen", "Highlighter", "Arrow", "Rectangle", "Ellipse", "Step", "Spotlight", "Text"])
        tools.target = self
        tools.action = #selector(changeTool)
        colors.addItems(withTitles: chinese ? ["红色", "黄色", "蓝色", "绿色", "白色"] : ["Red", "Yellow", "Blue", "Green", "White"])
        fade.title = chinese ? "3 秒渐隐" : "Fade 3s"
        caption.placeholderString = chinese ? "输入文字后点选画面" : "Type, then click area"
        caption.setAccessibilityLabel(caption.placeholderString)
        caption.isEnabled = false
        caption.usesSingleLineMode = true
        caption.widthAnchor.constraint(equalToConstant: 165).isActive = true
        for (button, name, action) in [
            (undoButton, chinese ? "撤销" : "Undo", #selector(undoInk)),
            (redoButton, chinese ? "重做" : "Redo", #selector(redoInk)),
            (clearButton, chinese ? "清空" : "Clear", #selector(clearInk)),
        ] {
            button.title = name
            button.bezelStyle = .rounded
            button.target = self
            button.action = action
        }
        refresh()
    }

    @objc private func changeTool() {
        draft = nil
        window?.ignoresMouseEvents = tool == .pointer
        caption.isEnabled = tool == .text
        if caption.isEnabled { caption.selectText(nil) }
        refresh()
    }

    private func refresh() {
        undoButton.isEnabled = !previous.isEmpty
        redoButton.isEnabled = !undone.isEmpty
        clearButton.isEnabled = !marks.isEmpty
        needsDisplay = true
    }

    // Expiry applies to the stroke, including copies in both history stacks.
    // An undo after a pause must not resurrect an old pointer or spotlight.
    func advance(to time: TimeInterval) {
        guard let nextExpiry else { return }
        if time >= nextExpiry {
            var next: TimeInterval?
            func remaining(_ state: [Mark]) -> [Mark] {
                state.filter { mark in
                    guard let end = mark.expires else { return true }
                    if end <= time { return false }
                    next = min(next ?? end, end)
                    return true
                }
            }
            marks = remaining(marks)
            func prune(_ stack: [[Mark]]) -> [[Mark]] {
                var result: [[Mark]] = []
                for state in stack.reversed() {
                    let visible = remaining(state)
                    if !visible.elementsEqual(result.last ?? marks, by: { $0.id == $1.id }) { result.append(visible) }
                }
                return result.reversed()
            }
            previous = prune(previous)
            undone = prune(undone)
            self.nextExpiry = next
            refresh()
        } else if time >= nextExpiry - 0.6 {
            needsDisplay = true
        }
    }

    private func scheduleFade(_ end: TimeInterval) {
        nextExpiry = min(nextExpiry ?? end, end)
        guard fadeTask == nil else { return }
        fadeTask = Task { [weak self] in
            while self?.nextExpiry != nil {
                try? await Task.sleep(for: .milliseconds(40))
                if Task.isCancelled { return }
                self?.advance(to: ProcessInfo.processInfo.systemUptime)
            }
            self?.fadeTask = nil
        }
    }

    private func replaceMarks(_ next: [Mark]) {
        if previous.count == 50 { previous.removeFirst() }
        previous.append(marks)
        undone.removeAll()
        marks = next
        refresh()
    }
    @objc private func undoInk() {
        guard let state = previous.popLast() else { return }
        undone.append(marks)
        marks = state
        refresh()
    }
    @objc private func redoInk() {
        guard let state = undone.popLast() else { return }
        previous.append(marks)
        marks = state
        refresh()
    }
    @objc private func clearInk() {
        guard !marks.isEmpty else { return }
        replaceMarks([])
    }

    override func mouseDown(with event: NSEvent) {
        guard tool != .pointer, palette.indices.contains(colors.indexOfSelectedItem) else { return }
        if marks.count >= 128 {
            NSSound.beep()
            return
        }
        let text = tool == .text ? caption.stringValue.trimmingCharacters(in: .whitespacesAndNewlines) : ""
        if tool == .text && (text.isEmpty || text.utf8.count > 512) {
            caption.selectText(nil)
            NSSound.beep()
            return
        }
        let n = marks.last(where: { $0.tool == .step })?.number ?? 0
        draft = Mark(
            tool: tool, color: palette[colors.indexOfSelectedItem], number: n + 1,
            points: [convert(event.locationInWindow, from: nil)], text: text)
        needsDisplay = true
    }

    override func mouseDragged(with event: NSEvent) {
        guard let last = draft?.points.last else { return }
        let p = convert(event.locationInWindow, from: nil)
        guard hypot(p.x - last.x, p.y - last.y) >= 1 else { return }
        switch tool {
        case .pen, .marker:
            if (draft?.points.count ?? 0) < 2048 { draft?.points.append(p) }
        case .text: draft?.points[0] = p
        case .pointer: return
        default:
            if draft?.points.count == 2 { draft?.points[1] = p } else { draft?.points.append(p) }
        }
        needsDisplay = true
    }

    override func mouseUp(with event: NSEvent) {
        mouseDragged(with: event)
        if var draft, draft.tool == .step || draft.tool == .text || draft.points.count > 1 {
            if fade.state == .on {
                let end = ProcessInfo.processInfo.systemUptime + 3
                draft.expires = end
                scheduleFade(end)
            }
            replaceMarks(marks + [draft])
        }
        draft = nil
        refresh()
    }

    override func draw(_ dirtyRect: NSRect) {
        guard let ctx = NSGraphicsContext.current?.cgContext else { return }
        ctx.clear(dirtyRect)
        var items = marks
        if let draft { items.append(draft) }
        Self.paint(items, in: bounds, context: ctx)
    }

    static func paint(
        _ items: [Mark], in bounds: CGRect, context ctx: CGContext, time: TimeInterval = ProcessInfo.processInfo.systemUptime
    ) {
        ctx.saveGState()
        defer { ctx.restoreGState() }
        func box(_ a: CGPoint, _ b: CGPoint) -> CGRect {
            CGRect(x: min(a.x, b.x), y: min(a.y, b.y), width: abs(a.x - b.x), height: abs(a.y - b.y))
        }
        let spots = items.filter { $0.tool == .spotlight && $0.points.count > 1 }
        if let opacity = spots.map({ $0.opacity(at: time) }).max(), opacity > 0 {
            ctx.beginTransparencyLayer(auxiliaryInfo: nil)
            ctx.setFillColor(CGColor(gray: 0, alpha: 0.55 * opacity))
            ctx.fill(bounds)
            ctx.setBlendMode(.destinationOut)
            for spot in spots {
                ctx.setFillColor(CGColor(gray: 0, alpha: spot.opacity(at: time) / opacity))
                ctx.fill(box(spot.points[0], spot.points[1]))
            }
            ctx.setBlendMode(.normal)
            ctx.endTransparencyLayer()
        }
        ctx.setLineCap(.round)
        ctx.setLineJoin(.round)
        for mark in items {
            guard let a = mark.points.first, let b = mark.points.last else { continue }
            ctx.setAlpha(mark.opacity(at: time))
            ctx.setStrokeColor(mark.color.cgColor)
            ctx.setLineWidth(3)
            switch mark.tool {
            case .pointer, .spotlight: continue
            case .pen, .marker:
                if mark.tool == .marker {
                    ctx.setLineWidth(15)
                    ctx.setStrokeColor(mark.color.withAlphaComponent(0.4).cgColor)
                }
                ctx.addLines(between: mark.points)
                ctx.strokePath()
            case .rectangle: ctx.stroke(box(a, b))
            case .ellipse: ctx.strokeEllipse(in: box(a, b))
            case .text:
                let style = NSMutableParagraphStyle()
                style.lineBreakMode = .byTruncatingTail
                let label = NSAttributedString(
                    string: mark.text,
                    attributes: [
                        .font: NSFont.boldSystemFont(ofSize: 18), .foregroundColor: mark.color, .paragraphStyle: style,
                    ])
                let size = label.size()
                let w = min(bounds.width, ceil(size.width) + 16)
                let h = min(bounds.height, ceil(size.height) + 8)
                let rect = CGRect(
                    x: min(max(bounds.minX, a.x), bounds.maxX - w), y: min(max(bounds.minY, a.y), bounds.maxY - h), width: w,
                    height: h)
                ctx.setFillColor(CGColor(gray: 0.06, alpha: 0.86))
                ctx.addPath(CGPath(roundedRect: rect, cornerWidth: 5, cornerHeight: 5, transform: nil))
                ctx.fillPath()
                if w > 16 && h > 8 { label.draw(in: rect.insetBy(dx: 8, dy: 4)) }
            case .step, .arrow:
                let dist = hypot(b.x - a.x, b.y - a.y)
                if mark.tool == .arrow || dist > 22 {
                    let angle = atan2(b.y - a.y, b.x - a.x)
                    let headLen = min(20, max(10, dist * 0.34))
                    let headHalfW = headLen * 0.42
                    let ux = cos(angle), uy = sin(angle)
                    let px = -uy, py = ux
                    let base = CGPoint(x: b.x - ux * headLen * 0.78, y: b.y - uy * headLen * 0.78)
                    let leftWing = CGPoint(x: b.x - ux * headLen + px * headHalfW, y: b.y - uy * headLen + py * headHalfW)
                    let rightWing = CGPoint(x: b.x - ux * headLen - px * headHalfW, y: b.y - uy * headLen - py * headHalfW)
                    // Tapered shaft + crisp filled arrowhead matching PixPin style.
                    ctx.setFillColor(mark.color.cgColor)
                    ctx.move(to: a)
                    ctx.addLine(to: base)
                    ctx.strokePath()
                    ctx.beginPath()
                    ctx.move(to: b)
                    ctx.addLine(to: leftWing)
                    ctx.addLine(to: base)
                    ctx.addLine(to: rightWing)
                    ctx.closePath()
                    ctx.drawPath(using: .fillStroke)
                }
                guard mark.tool == .step else { continue }
                ctx.setFillColor(mark.color.cgColor)
                ctx.fillEllipse(in: CGRect(x: a.x - 14, y: a.y - 14, width: 28, height: 28))
                let light = mark.color == .systemYellow || mark.color == .white || mark.color == .systemGreen
                let title = NSAttributedString(
                    string: String(mark.number),
                    attributes: [
                        .font: NSFont.boldSystemFont(ofSize: mark.number < 100 ? 15 : 12),
                        .foregroundColor: light ? NSColor.black : NSColor.white,
                    ])
                let size = title.size()
                title.draw(at: CGPoint(x: a.x - size.width / 2, y: a.y - size.height / 2))
            }
        }
    }
}
