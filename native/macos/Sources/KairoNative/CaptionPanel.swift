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
    struct Style: Decodable, Equatable {
        enum Mode: String, Decodable { case both, original, translation }
        let mode: Mode
        let originalSize, translationSize: Int
        let originalColor, translationColor, backgroundColor: String
        let opacity: Int
        let reverse, outline, bold: Bool
    }

    struct Row: Decodable, Equatable {
        let order, seconds: Int
        let original, translation: String
        let pending, polishFailed, translationFailed: Bool
    }

    let chinese, locked, paused, ended: Bool
    let offset: Int
    let row: Row?
    let status: String
    let style: Style
}

struct CaptionPlacement: Codable {
    enum Command: Int32 { case top = 1, bottom, reset }
    var display: UInt32?
    var x: CGFloat = 0.5
    var y: CGFloat = 0.08
    var width: CGFloat = 0.68
    var height: CGFloat?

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

func captionColor(_ hex: String, fallback: NSColor) -> NSColor {
    guard hex.count == 7, hex.first == "#", let rgb = UInt32(hex.dropFirst(), radix: 16) else { return fallback }
    return NSColor(srgbRed: CGFloat(rgb >> 16) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
                   blue: CGFloat(rgb & 255) / 255, alpha: 1)
}

final class CaptionLabel: NSTextField {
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
    let history = CaptionHistory()
    private let status = NSTextField(labelWithString: "")
    private let jump = NSButton()
    private let buttons = (0..<10).map { _ in NSButton() }
    private enum Drag { case move, left, right, top, bottom }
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
        background.addSubview(history)
        status.alignment = .center
        status.font = .systemFont(ofSize: 12, weight: .medium)
        status.textColor = .white.withAlphaComponent(0.85)
        status.lineBreakMode = .byTruncatingTail
        background.addSubview(status)
        jump.isBordered = false
        jump.wantsLayer = true
        jump.layer?.cornerRadius = 13
        jump.layer?.backgroundColor = NSColor(srgbRed: 0.85, green: 0.97, blue: 0.94, alpha: 1).cgColor
        jump.target = self
        jump.action = #selector(returnToLive)
        background.addSubview(jump)
        history.onScroll = { [weak self] in self?.updateFooter() }
        history.retry = { [weak self] id in self?.action(-Int32(id)) }
        toolbar.isHidden = true
        toolbar.wantsLayer = true
        toolbar.layer?.cornerRadius = 15
        toolbar.layer?.backgroundColor = NSColor(white: 0.09, alpha: 0.94).cgColor
        addSubview(toolbar)
        for button in buttons {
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
        if self.state.paused != state.paused || self.state.chinese != state.chinese || self.state.ended != state.ended {
            configureControls(state)
        }
        self.state = state
        self.action = action
        window?.ignoresMouseEvents = state.locked
        if state.locked {
            drag = nil
            toolbar.isHidden = true
            history.followLatest()
        }
        if state.ended { toolbar.isHidden = false }
        let style = state.style
        background.layer?.backgroundColor = captionColor(style.backgroundColor, fallback: .black)
            .withAlphaComponent(CGFloat(min(100, max(0, style.opacity))) / 100).cgColor
        history.apply(state)
        layoutPanel()
    }

    private func configureControls(_ state: CaptionState) {
        var controls: [(Int, String, String, String)] = [
            state.paused ? (1, "play.fill", "继续字幕", "Resume Captions") : (1, "pause.fill", "暂停字幕", "Pause Captions"),
            (4, "captions.bubble", "切换原文、双语或译文", "Cycle Caption Mode"),
            (7, "arrow.up.arrow.down", "交换原文和译文", "Swap Lines"),
            (5, "textformat.size.smaller", "缩小字号", "Smaller Text"),
            (6, "textformat.size.larger", "增大字号", "Larger Text"),
            (3, "lock", "锁定并穿透鼠标", "Lock and Pass Clicks Through"),
            (8, "gearshape", "字幕设置", "Caption Settings"),
            (9, "doc.on.doc", "复制全部字幕", "Copy All Captions"),
            (10, "arrow.up.left.and.arrow.down.right", "展开或收起字幕", "Expand or Collapse"),
            (2, "stop.fill", "停止字幕", "Stop Captions"),
        ]
        if state.ended {
            controls = controls.filter { $0.0 == 9 || $0.0 == 10 }
            controls.append((2, "xmark", "关闭并清空字幕", "Close and Clear Captions"))
        }
        for button in buttons { button.isHidden = true }
        for (button, (tag, symbol, zh, en)) in zip(buttons, controls) {
            button.isHidden = false
            button.tag = tag
            let title = state.chinese ? zh : en
            button.toolTip = title
            button.setAccessibilityLabel(title)
            button.image = NSImage(systemSymbolName: symbol, accessibilityDescription: title)
        }
    }

    @objc private func performAction(_ button: NSButton) {
        guard !state.locked else { return }
        switch button.tag {
        case 9:
            let text = history.transcript
            guard !text.isEmpty else { return }
            NSPasteboard.general.clearContents()
            let copied = NSPasteboard.general.setString(text, forType: .string)
            button.image = NSImage(systemSymbolName: copied ? "checkmark" : "exclamationmark.triangle", accessibilityDescription: nil)
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in
                if let self { self.configureControls(self.state) }
            }
        case 10:
            let maxHeight = (window?.screen?.visibleFrame.height ?? 800) * 0.7
            placement.height = (placement.height ?? 0) >= maxHeight - 1 ? nil : maxHeight
            savePlacement()
            layoutPanel()
        default: action(Int32(button.tag))
        }
    }

    @objc private func returnToLive() { history.followLatest() }

    private func updateFooter() {
        let zh = state.chinese
        jump.isHidden = history.following || state.locked
        status.isHidden = !jump.isHidden
        let title = state.ended ? (zh ? "↓ 回到底部" : "↓ Jump to bottom") : (zh ? "↓ 回到实时" : "↓ Back to live")
        let text = title + (history.unread > 0 ? (zh ? " · \(history.unread) 条新字幕" : " · \(history.unread) new") : "")
        let centered = NSMutableParagraphStyle()
        centered.alignment = .center
        jump.attributedTitle = NSAttributedString(string: text, attributes: [
            .foregroundColor: NSColor(srgbRed: 0.07, green: 0.23, blue: 0.22, alpha: 1),
            .font: NSFont.systemFont(ofSize: 12, weight: .semibold), .paragraphStyle: centered,
        ])
        status.stringValue = state.status.isEmpty ? (state.locked ? "" : (zh ? "实时跟随 · 向上滚动回看" : "Live · Scroll up to review")) : state.status
        status.toolTip = status.stringValue
    }

    private func layoutPanel() {
        guard let window, let screen = NSScreen.screens.first(where: { $0.captionDisplayID == placement.display }) ?? NSScreen.main else { return }
        placement.display = screen.captionDisplayID
        let area = screen.visibleFrame
        let height = min(placement.height ?? 255, area.height * 0.7)
        let rect = placement.frame(in: area, height: height)
        let extra = toolbar.isHidden ? 0 : CaptionPlacement.toolbarHeight
        let below = placement.y <= 0.5
        let frame = CGRect(x: rect.minX, y: rect.minY - (below ? extra : 0), width: rect.width, height: rect.height + extra)
        if frame != window.frame { window.setFrame(frame, display: true) }
        background.frame = CGRect(x: 0, y: below ? extra : 0, width: rect.width, height: rect.height)
        history.resize(to: CGRect(x: 12, y: 34, width: max(1, rect.width - 24), height: max(1, rect.height - 42)))
        status.frame = CGRect(x: 12, y: 10, width: rect.width - 24, height: 17)
        jump.frame = CGRect(x: (rect.width - 218) / 2, y: 4, width: 218, height: 28)
        updateFooter()
        let visible = buttons.filter { !$0.isHidden }
        let width = CGFloat(visible.count * 30 + 12)
        toolbar.frame = CGRect(x: (rect.width - width) / 2, y: below ? 0 : rect.height + 4, width: width, height: 32)
        for (i, button) in visible.enumerated() {
            button.frame = CGRect(x: 6 + i * 30, y: 1, width: 30, height: 30)
        }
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
        return hit is NSButton || hit is NSScroller ? hit : self
    }

    override func scrollWheel(with event: NSEvent) {
        guard !state.locked, !forwardingScroll else { return }
        forwardingScroll = true
        defer { forwardingScroll = false }
        history.scrollWheel(with: event)
    }

    private var forwardingScroll = false

    override func resetCursorRects() {
        guard !state.locked else { return }
        addCursorRect(background.frame, cursor: .openHand)
        for y in [background.frame.minY, background.frame.maxY - 8] {
            addCursorRect(CGRect(x: 12, y: y, width: bounds.width - 24, height: 8), cursor: .resizeUpDown)
        }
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
        guard drag == nil, !toolbar.isHidden, !state.ended else { return }
        toolbar.isHidden = true
        layoutPanel()
    }

    override func mouseDown(with event: NSEvent) {
        guard !state.locked, let window else { return }
        let x = event.locationInWindow.x
        let y = event.locationInWindow.y - background.frame.minY
        let kind: Drag = x <= 12 ? .left : x >= bounds.width - 12 ? .right :
            y <= 8 ? .bottom : y >= background.frame.height - 8 ? .top : .move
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
        case .top, .bottom:
            let delta = (point.y - drag.start.y) * (drag.kind == .top ? 1 : -1)
            let height = min(area.height * 0.7, max(126, rect.height + delta))
            if drag.kind == .bottom { rect.origin.y = rect.maxY - height }
            rect.size.height = height
            placement.height = height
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
