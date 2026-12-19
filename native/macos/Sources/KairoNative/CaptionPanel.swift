import AppKit

@MainActor private var captionPanel: NSPanel?

@_cdecl("kairo_caption_panel")
public func kairo_caption_panel(_ json: UnsafePointer<CChar>?, _ callback: @escaping @convention(c) (Int32) -> Void) {
    guard let json, let text = String(validatingUTF8: json),
          let update = try? JSONDecoder().decode(CaptionUpdate.self, from: Data(text.utf8)) else { return }
    DispatchQueue.main.async {
        guard let state = update.state else {
            captionPanel?.close()
            captionPanel = nil
            return
        }
        if let view = captionPanel?.contentView as? CaptionView {
            view.update(state, action: callback)
        } else {
            let panel = CaptionView.panel(state, action: callback)
            captionPanel = panel
            panel.orderFrontRegardless()
        }
    }
}

@_cdecl("kairo_caption_position")
public func kairo_caption_position(_ position: Int32) {
    guard let command = CaptionPlacement.Command(rawValue: position) else { return }
    DispatchQueue.main.async {
        (captionPanel?.contentView as? CaptionView)?.position(command)
    }
}

private struct CaptionUpdate: Decodable {
    let state: CaptionState?

    private enum Key: CodingKey { case visible }

    init(from decoder: Decoder) throws {
        let visible = try decoder.container(keyedBy: Key.self).decode(Bool.self, forKey: .visible)
        state = visible ? try CaptionState(from: decoder) : nil
    }
}

struct CaptionState: Decodable {
    struct Style: Decodable {
        enum Mode: String, Decodable { case both, original, translation }
        let mode: Mode
        let originalSize, translationSize: Int
        let originalColor, translationColor, backgroundColor: String
        let opacity: Int
        let reverse, outline, bold: Bool
    }

    let chinese, locked, paused: Bool
    let original, translation, status: String
    let style: Style
}

struct CaptionPlacement: Codable {
    enum Command: Int32 { case top = 1, bottom, reset }
    var display: UInt32?
    var x: CGFloat = 0.5
    var y: CGFloat = 0.08
    var width: CGFloat = 0.68

    static let toolbarHeight: CGFloat = 36
    static let minimumWidth: CGFloat = 320

    func panelWidth(in area: CGRect) -> CGFloat {
        min(area.width, max(Self.minimumWidth, (width * area.width).rounded()))
    }

    func frame(in area: CGRect, height: CGFloat) -> CGRect {
        let w = panelWidth(in: area)
        let h = min(height, max(0, area.height - Self.toolbarHeight))
        let left = area.minX + x * area.width - w / 2
        let bottom = area.minY + y * area.height - (y > 0.5 ? h : 0)
        let lower = area.minY + (y > 0.5 ? 0 : Self.toolbarHeight)
        let upper = area.maxY - h - (y > 0.5 ? Self.toolbarHeight : 0)
        return CGRect(x: min(max(left.rounded(), area.minX), area.maxX - w),
                      y: min(max(bottom.rounded(), lower), upper), width: w, height: h)
    }

    mutating func move(to rect: CGRect, in area: CGRect) {
        x = (rect.midX - area.minX) / area.width
        y = ((rect.midY > area.midY ? rect.maxY : rect.minY) - area.minY) / area.height
        width = rect.width / area.width
    }
}

private extension NSScreen {
    var captionDisplayID: UInt32? {
        (deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value
    }
}

private func captionColor(_ hex: String, fallback: NSColor) -> NSColor {
    guard hex.count == 7, hex.first == "#", let rgb = UInt32(hex.dropFirst(), radix: 16) else { return fallback }
    return NSColor(srgbRed: CGFloat(rgb >> 16) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
                   blue: CGFloat(rgb & 255) / 255, alpha: 1)
}

private final class CaptionLabel: NSTextField {
    override func draw(_ dirtyRect: NSRect) {
        super.draw(dirtyRect)
        // A stroke also traces overlapping paths inside CJK glyphs. Fill those seams back in.
        let text = attributedStringValue
        guard text.length > 0, text.attribute(.strokeWidth, at: 0, effectiveRange: nil) != nil,
              let fill = cell?.copy() as? NSTextFieldCell else { return }
        let foreground = NSMutableAttributedString(attributedString: text)
        foreground.removeAttribute(.strokeWidth, range: NSRange(location: 0, length: text.length))
        fill.attributedStringValue = foreground
        fill.drawInterior(withFrame: bounds, in: self)
    }
}

@MainActor final class CaptionView: NSView {
    private static let placementKey = "Kairo.CaptionPlacement"
    private let defaults: UserDefaults
    private var placement: CaptionPlacement
    private var state: CaptionState
    private var action: (Int32) -> Void
    private let background = NSView()
    private let toolbar = NSView()
    private let labels = (0..<3).map { _ in CaptionLabel(wrappingLabelWithString: "") }
    private let buttons = (0..<8).map { _ in NSButton() }
    private enum Drag { case move, left, right }
    private var drag: (kind: Drag, start: CGPoint, frame: CGRect)?

    static func panel(_ state: CaptionState, defaults: UserDefaults = .standard, action: @escaping (Int32) -> Void) -> NSPanel {
        let panel = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.hidesOnDeactivate = false
        panel.level = .statusBar
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient, .ignoresCycle]
        panel.animationBehavior = .none
        let view = CaptionView(state: state, defaults: defaults, action: action)
        panel.contentView = view
        view.update(state, action: action)
        return panel
    }

    private init(state: CaptionState, defaults: UserDefaults, action: @escaping (Int32) -> Void) {
        self.defaults = defaults
        placement = defaults.data(forKey: Self.placementKey).flatMap {
            try? JSONDecoder().decode(CaptionPlacement.self, from: $0)
        } ?? CaptionPlacement()
        self.state = state
        self.action = action
        super.init(frame: .zero)
        background.wantsLayer = true
        background.layer?.cornerRadius = 14
        addSubview(background)
        for label in labels { background.addSubview(label) }
        toolbar.isHidden = true
        toolbar.wantsLayer = true
        toolbar.layer?.cornerRadius = 15
        toolbar.layer?.backgroundColor = NSColor(white: 0.09, alpha: 0.94).cgColor
        addSubview(toolbar)
        for (i, button) in buttons.enumerated() {
            button.frame = CGRect(x: 6 + i * 34, y: 1, width: 32, height: 30)
            button.isBordered = false
            button.imagePosition = .imageOnly
            button.contentTintColor = .white
            button.target = self
            button.action = #selector(performAction)
            toolbar.addSubview(button)
        }
        configureControls(state)
        addTrackingArea(NSTrackingArea(rect: .zero, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect, .enabledDuringMouseDrag],
                                       owner: self, userInfo: nil))
        NotificationCenter.default.addObserver(self, selector: #selector(screenChanged),
                                               name: NSApplication.didChangeScreenParametersNotification, object: nil)
    }

    required init?(coder: NSCoder) { nil }

    func update(_ state: CaptionState, action: @escaping (Int32) -> Void) {
        if self.state.paused != state.paused || self.state.chinese != state.chinese {
            configureControls(state)
        }
        self.state = state
        self.action = action
        window?.ignoresMouseEvents = state.locked
        if state.locked {
            drag = nil
            toolbar.isHidden = true
        }
        let style = state.style
        background.layer?.backgroundColor = captionColor(style.backgroundColor, fallback: .black)
            .withAlphaComponent(CGFloat(min(100, max(0, style.opacity))) / 100).cgColor
        layoutPanel()
    }

    private func configureControls(_ state: CaptionState) {
        let controls: [(Int, String, String, String)] = [
            state.paused ? (1, "play.fill", "继续字幕", "Resume Captions") : (1, "pause.fill", "暂停字幕", "Pause Captions"),
            (4, "captions.bubble", "切换原文、双语或译文", "Cycle Caption Mode"),
            (7, "arrow.up.arrow.down", "交换原文和译文", "Swap Lines"),
            (5, "textformat.size.smaller", "缩小字号", "Smaller Text"),
            (6, "textformat.size.larger", "增大字号", "Larger Text"),
            (3, "lock", "锁定并穿透鼠标", "Lock and Pass Clicks Through"),
            (8, "gearshape", "字幕设置", "Caption Settings"),
            (2, "xmark", "停止字幕", "Stop Captions"),
        ]
        for (button, (tag, symbol, zh, en)) in zip(buttons, controls) {
            button.tag = tag
            let title = state.chinese ? zh : en
            button.toolTip = title
            button.setAccessibilityLabel(title)
            button.image = NSImage(systemSymbolName: symbol, accessibilityDescription: title)
        }
    }

    @objc private func performAction(_ button: NSButton) {
        if !state.locked { action(Int32(button.tag)) }
    }

    private func layoutText(width: CGFloat, maxHeight: CGFloat) -> CGFloat {
        let style = state.style
        var rows: [(text: String, size: Int, color: String)] = []
        if style.mode != .translation, !state.original.isEmpty {
            rows.append((state.original, style.originalSize, style.originalColor))
        }
        if style.mode != .original, !state.translation.isEmpty {
            rows.append((state.translation, style.translationSize, style.translationColor))
        }
        if style.reverse { rows.reverse() }
        if !state.status.isEmpty {
            rows.append((state.status, 14, style.originalColor))
        } else if rows.isEmpty {
            rows.append((state.chinese ? "等待字幕…" : "Waiting for captions…", 14, style.originalColor))
        }
        let paragraph = NSMutableParagraphStyle()
        paragraph.alignment = .center
        let available = (maxHeight - 24 - 4 * CGFloat(rows.count - 1)) / CGFloat(rows.count)
        var y: CGFloat = 12
        for (i, label) in labels.enumerated() {
            label.isHidden = i >= rows.count
            guard !label.isHidden else { label.stringValue = ""; continue }
            let row = rows[rows.count - i - 1]
            let size = CGFloat(max(12, min(72, row.size)))
            let font = NSFont.systemFont(ofSize: size, weight: style.bold ? .bold : .medium)
            var attrs: [NSAttributedString.Key: Any] = [
                .font: font, .foregroundColor: captionColor(row.color, fallback: .white), .paragraphStyle: paragraph,
            ]
            if style.outline {
                attrs[.strokeColor] = NSColor.black
                attrs[.strokeWidth] = -4.5
            }
            let bounds = CGRect(x: 0, y: 0, width: width - 36, height: 100_000)
            func measure(_ text: String) -> CGFloat {
                label.attributedStringValue = NSAttributedString(string: text, attributes: attrs)
                return ceil(label.cell!.cellSize(forBounds: bounds).height)
            }
            let text = row.text.suffix(2048)
            var height = measure(String(text))
            let limit = min(available, size * 5.5)
            if height > limit {
                var low = 0, high = text.count
                while high - low > 1 {
                    let mid = (low + high) / 2
                    if measure("…" + text.suffix(mid)) <= limit { low = mid } else { high = mid }
                }
                height = measure("…" + text.suffix(low))
            }
            label.frame = CGRect(x: 18, y: y, width: bounds.width, height: height)
            y += height + 4
        }
        return y + 8
    }

    private func layoutPanel() {
        guard let window, let screen = NSScreen.screens.first(where: { $0.captionDisplayID == placement.display }) ?? NSScreen.main else { return }
        placement.display = screen.captionDisplayID
        let area = screen.visibleFrame
        let height = layoutText(width: placement.panelWidth(in: area), maxHeight: area.height * 0.55)
        let rect = placement.frame(in: area, height: height)
        let extra = toolbar.isHidden ? 0 : CaptionPlacement.toolbarHeight
        let below = placement.y <= 0.5
        let frame = CGRect(x: rect.minX, y: rect.minY - (below ? extra : 0), width: rect.width, height: rect.height + extra)
        if frame != window.frame { window.setFrame(frame, display: true) }
        background.frame = CGRect(x: 0, y: below ? extra : 0, width: rect.width, height: rect.height)
        toolbar.frame = CGRect(x: (rect.width - 284) / 2, y: below ? 0 : rect.height + 4, width: 284, height: 32)
        window.invalidateCursorRects(for: self)
    }

    @objc private func screenChanged() {
        drag = nil
        layoutPanel()
    }

    func position(_ command: CaptionPlacement.Command) {
        drag = nil
        placement.x = 0.5
        placement.y = command == .top ? 0.92 : 0.08
        if command == .reset { placement = CaptionPlacement() }
        savePlacement()
        layoutPanel()
    }

    private func savePlacement() {
        defaults.set(try? JSONEncoder().encode(placement), forKey: Self.placementKey)
    }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func hitTest(_ point: NSPoint) -> NSView? {
        guard !state.locked, let hit = super.hitTest(point) else { return nil }
        return hit is NSButton ? hit : self
    }

    override func resetCursorRects() {
        guard !state.locked else { return }
        addCursorRect(background.frame, cursor: .openHand)
        for x in [0, bounds.width - 12] {
            addCursorRect(CGRect(x: x, y: background.frame.minY, width: 12, height: background.frame.height), cursor: .resizeLeftRight)
        }
    }

    override func mouseEntered(with event: NSEvent) {
        guard !state.locked, toolbar.isHidden else { return }
        toolbar.isHidden = false
        layoutPanel()
    }

    override func mouseExited(with event: NSEvent) {
        guard drag == nil, !toolbar.isHidden else { return }
        toolbar.isHidden = true
        layoutPanel()
    }

    override func mouseDown(with event: NSEvent) {
        guard !state.locked, let window else { return }
        let x = event.locationInWindow.x
        let kind: Drag = x <= 12 ? .left : x >= bounds.width - 12 ? .right : .move
        drag = (kind, window.convertPoint(toScreen: event.locationInWindow), window.convertToScreen(background.frame))
    }

    override func mouseDragged(with event: NSEvent) {
        guard let drag, let window else { return }
        let point = window.convertPoint(toScreen: event.locationInWindow)
        let dx = point.x - drag.start.x
        var rect = drag.frame
        let screen = drag.kind == .move ? NSScreen.screens.first { $0.frame.contains(point) } : nil
        guard let screen = screen ?? window.screen ?? NSScreen.main else { return }
        let area = screen.visibleFrame
        switch drag.kind {
        case .move:
            rect = rect.offsetBy(dx: dx, dy: point.y - drag.start.y)
            rect.size.width = min(area.width, rect.width)
        case .left:
            let left = max(area.minX, min(rect.minX + dx, rect.maxX - CaptionPlacement.minimumWidth))
            rect.size.width = rect.maxX - left
            rect.origin.x = left
        case .right:
            rect.size.width = min(area.maxX - rect.minX, max(CaptionPlacement.minimumWidth, rect.width + dx))
        }
        placement.display = screen.captionDisplayID
        placement.move(to: rect, in: area)
        layoutPanel()
    }

    override func mouseUp(with event: NSEvent) {
        guard drag != nil else { return }
        drag = nil
        savePlacement()
        if !bounds.contains(event.locationInWindow) { mouseExited(with: event) }
    }
}
