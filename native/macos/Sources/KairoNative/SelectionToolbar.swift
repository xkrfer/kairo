import AppKit

public typealias SelectionToolbarCallback = @convention(c) (Int32, UnsafePointer<CChar>?, UInt64) -> Void

@MainActor private var selectionToolbar: SelectionToolbar?

@_cdecl("kairo_selection_toolbar")
public func kairo_selection_toolbar(_ enabled: Int32, _ chinese: Int32, _ callback: SelectionToolbarCallback) {
    onMain {
        MainActor.assumeIsolated {
            selectionToolbar?.stop()
            selectionToolbar = nil
            guard enabled != 0 else { return }
            let toolbar = SelectionToolbar(chinese: chinese != 0, callback: callback)
            selectionToolbar = toolbar
            toolbar.start()
        }
    }
}

enum ToolbarPlayback: Int32 {
    case idle, begin, playing, preparing
}

@_cdecl("kairo_selection_playback")
public func kairo_selection_playback(_ token: UInt64, _ state: Int32) {
    guard let state = ToolbarPlayback(rawValue: state) else { return }
    onMain {
        MainActor.assumeIsolated {
            selectionToolbar?.panel?.updatePlayback(token: token, state: state)
        }
    }
}

enum ToolbarAction: Int32, CaseIterable {
    case copy = 1, translate, search, readAloud, stop

    func presentation(chinese: Bool) -> (label: String, symbol: String) {
        switch self {
        case .copy: return (chinese ? "拷贝" : "Copy", "doc.on.doc")
        case .translate: return (chinese ? "翻译" : "Translate", "translate")
        case .search: return (chinese ? "使用 Google 搜索" : "Search Google", "magnifyingglass")
        case .readAloud: return (chinese ? "朗读所选文本" : "Read Aloud", "speaker.wave.2")
        case .stop: return (chinese ? "停止朗读" : "Stop Speaking", "ellipsis")
        }
    }

    func dispatch(shown: ToolbarSelection, current: ToolbarSelection?,
                  callback: (Int32, UnsafePointer<CChar>?, UInt64) -> Void) -> Bool {
        if self == .stop {
            callback(rawValue, nil, 0)
        } else {
            guard let current, shown.matches(current) else { return false }
            let id = self == .translate ? current.saveForTranslation() : 0
            current.text.withCString { callback(rawValue, $0, id) }
        }
        return true
    }
}

struct ToolbarGesture {
    private var start: NSPoint?

    mutating func mouseDown(at point: NSPoint) { start = point }

    mutating func mouseUp(at point: NSPoint, clickCount: Int) -> Bool {
        defer { start = nil }
        guard let start else { return false }
        return clickCount >= 2 || hypot(point.x - start.x, point.y - start.y) >= 4
    }
}

private actor ToolbarReader {
    func read(pid: pid_t, forTranslation: Bool) -> ToolbarSelection? {
        ToolbarSelection.read(pid: pid, forTranslation: forTranslation)
    }
}

@MainActor final class SelectionToolbar: NSObject {
    private let reader = ToolbarReader()
    private let callback: SelectionToolbarCallback
    private let chinese: Bool
    private var monitors: [Any] = []
    private(set) var gesture = ToolbarGesture()
    private var pending: Task<Void, Never>?
    private(set) var panel: ToolbarPanel?

    init(chinese: Bool, callback: SelectionToolbarCallback) {
        self.chinese = chinese
        self.callback = callback
    }

    func start() {
        let dismissEvents: NSEvent.EventTypeMask = [.leftMouseDown, .rightMouseDown, .otherMouseDown, .scrollWheel, .keyDown]
        if let global = NSEvent.addGlobalMonitorForEvents(matching: dismissEvents.union(.leftMouseUp), handler: { [weak self] event in
            self?.handle(event)
        }) { monitors.append(global) }
        if let local = NSEvent.addLocalMonitorForEvents(matching: dismissEvents, handler: { [weak self] event in
            if event.type != .leftMouseDown || event.window !== self?.panel { self?.dismiss() }
            return event
        }) { monitors.append(local) }
        NSWorkspace.shared.notificationCenter.addObserver(self, selector: #selector(appChanged(_:)),
            name: NSWorkspace.didActivateApplicationNotification, object: nil)
    }

    func stop() {
        monitors.forEach(NSEvent.removeMonitor)
        monitors.removeAll()
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        dismiss()
    }

    @objc func appChanged(_ notification: Notification) {
        // A mouse-down in an inactive window can activate its app before mouse-up.
        dismiss(resetGesture: false)
    }

    private func dismiss(resetGesture: Bool = true) {
        pending?.cancel()
        pending = nil
        if resetGesture { gesture = ToolbarGesture() }
        panel?.orderOut(nil)
        panel = nil
    }

    private var frontPID: pid_t? { NSWorkspace.shared.frontmostApplication?.processIdentifier }

    func handle(_ event: NSEvent) {
        guard event.type == .leftMouseUp else {
            dismiss()
            if event.type == .leftMouseDown { gesture.mouseDown(at: event.locationInWindow) }
            return
        }
        let point = event.locationInWindow
        guard gesture.mouseUp(at: point, clickCount: event.clickCount),
              let pid = frontPID, pid != getpid() else { return }
        pending = Task { [self] in
            try? await Task.sleep(for: .milliseconds(150))
            guard !Task.isCancelled, frontPID == pid,
                  let selection = await reader.read(pid: pid, forTranslation: false),
                  !Task.isCancelled, frontPID == pid,
                  let screen = NSScreen.screens.first(where: { $0.frame.contains(point) }) else { return }
            let panel = ToolbarPanel(chinese: chinese, near: point, in: screen.visibleFrame) { [weak self] action in
                self?.choose(action, selection: selection)
            }
            self.panel = panel
            panel.orderFrontRegardless()
        }
    }

    private func choose(_ action: ToolbarAction, selection: ToolbarSelection) {
        pending?.cancel()
        if action == .stop {
            callback(action.rawValue, nil, 0)
            return
        }
        pending = Task {
            guard !Task.isCancelled else { return }
            guard frontPID == selection.pid else { return dismiss() }
            let current = await reader.read(pid: selection.pid, forTranslation: action == .translate)
            guard !Task.isCancelled else { return }
            guard frontPID == selection.pid else { return dismiss() }
            let sent = action.dispatch(shown: selection, current: current, callback: callback)
            if !sent || action != .readAloud { dismiss() }
        }
    }
}

private final class ToolbarBackground: NSView {
    override var wantsUpdateLayer: Bool { true }

    override func updateLayer() {
        layer?.backgroundColor = NSColor.windowBackgroundColor.withAlphaComponent(0.96).cgColor
        layer?.borderColor = NSColor.separatorColor.cgColor
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        needsDisplay = true
    }
}

private final class ToolbarButton: NSButton {
    private var hovered = false

    func configure(_ action: ToolbarAction, chinese: Bool) {
        let item = action.presentation(chinese: chinese)
        tag = Int(action.rawValue)
        toolTip = item.label
        setAccessibilityLabel(item.label)
        image = NSImage(systemSymbolName: item.symbol, accessibilityDescription: nil)
        if action == .translate && image == nil {
            image = NSImage(systemSymbolName: "character.bubble", accessibilityDescription: nil)
        }
        symbolConfiguration = .init(pointSize: 12, weight: .regular)
    }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func mouseEntered(with event: NSEvent) {
        hovered = true
        contentTintColor = .labelColor
        needsDisplay = true
    }

    override func mouseExited(with event: NSEvent) {
        hovered = false
        contentTintColor = .secondaryLabelColor
        needsDisplay = true
    }

    override func updateLayer() {
        super.updateLayer()
        let opacity: CGFloat = isHighlighted ? 0.13 : hovered ? 0.07 : 0
        layer?.backgroundColor = NSColor.labelColor.withAlphaComponent(opacity).cgColor
    }
}

final class ToolbarPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }
    private let choose: (ToolbarAction) -> Void
    private let chinese: Bool
    private var playbackToken: UInt64?
    private var waveform: PlaybackWaveform?
    private let speechButton = ToolbarButton()

    init(chinese: Bool, near point: NSPoint, in area: NSRect, choose: @escaping (ToolbarAction) -> Void) {
        self.choose = choose
        self.chinese = chinese
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        isReleasedWhenClosed = false
        isOpaque = false
        backgroundColor = .clear
        hasShadow = false
        hidesOnDeactivate = false
        level = .popUpMenu
        collectionBehavior = [.transient, .ignoresCycle, .fullScreenAuxiliary, .canJoinAllSpaces]
        animationBehavior = .none

        let background = ToolbarBackground()
        background.wantsLayer = true
        background.layer?.cornerCurve = .continuous
        background.layer?.cornerRadius = 10
        background.layer?.borderWidth = 0.5
        background.layer?.masksToBounds = true
        let inset: CGFloat = 3
        let buttonSize = NSSize(width: 28, height: 24)
        var x = inset
        for action in ToolbarAction.allCases where action != .stop {
            let button = action == .readAloud ? speechButton : ToolbarButton()
            button.title = ""
            button.target = self
            button.action = #selector(click(_:))
            button.configure(action, chinese: chinese)
            button.isBordered = false
            button.imagePosition = .imageOnly
            button.contentTintColor = .secondaryLabelColor
            button.refusesFirstResponder = true
            button.frame = NSRect(origin: NSPoint(x: x, y: inset), size: buttonSize)
            button.wantsLayer = true
            button.layer?.cornerCurve = .continuous
            button.layer?.cornerRadius = 7
            button.addTrackingArea(NSTrackingArea(rect: .zero, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect],
                                                  owner: button, userInfo: nil))
            background.addSubview(button)
            x = button.frame.maxX
        }
        let size = NSSize(width: x + inset, height: buttonSize.height + 2 * inset)
        let y = point.y + 16 + size.height <= area.maxY ? point.y + 16 : point.y - 20 - size.height
        let origin = NSPoint(x: max(area.minX, min(round(point.x - size.width / 2), area.maxX - size.width)),
                             y: max(area.minY, min(y, area.maxY - size.height)))
        setFrame(NSRect(origin: origin, size: size), display: false)
        contentView = background
    }

    func updatePlayback(token: UInt64, state: ToolbarPlayback) {
        if state == .begin { playbackToken = token }
        guard playbackToken == token else { return }
        if state == .idle { playbackToken = nil }
        if state == .playing {
            guard waveform == nil else { return }
            let bars = PlaybackWaveform(frame: speechButton.bounds.insetBy(dx: 6, dy: 5))
            speechButton.image = nil
            speechButton.addSubview(bars)
            waveform = bars
        } else {
            waveform?.removeFromSuperview()
            waveform = nil
            speechButton.configure(state == .idle ? .readAloud : .stop, chinese: chinese)
        }
    }

    @objc private func click(_ button: ToolbarButton) {
        guard let action = ToolbarAction(rawValue: Int32(button.tag)) else { return }
        choose(action)
    }
}
