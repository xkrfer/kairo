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

enum ToolbarAction: Int32, CaseIterable {
    case copy = 1, translate, search, readAloud, stop

    func title(chinese: Bool) -> String {
        switch self {
        case .copy: return chinese ? "拷贝" : "Copy"
        case .translate: return chinese ? "翻译" : "Translate"
        case .search: return chinese ? "谷歌搜索" : "Search Google"
        case .readAloud: return chinese ? "朗读" : "Read Aloud"
        case .stop: return chinese ? "停止" : "Stop"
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

@MainActor private final class SelectionToolbar: NSObject {
    private let reader = ToolbarReader()
    private let callback: SelectionToolbarCallback
    private let chinese: Bool
    private var monitors: [Any] = []
    private var gesture = ToolbarGesture()
    private var pending: Task<Void, Never>?
    private var panel: ToolbarPanel?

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

    @objc private func appChanged(_ notification: Notification) { dismiss() }

    private func dismiss() {
        pending?.cancel()
        pending = nil
        gesture = ToolbarGesture()
        panel?.orderOut(nil)
        panel = nil
    }

    private var frontPID: pid_t? { NSWorkspace.shared.frontmostApplication?.processIdentifier }

    private func handle(_ event: NSEvent) {
        guard event.type == .leftMouseUp else {
            dismiss()
            if event.type == .leftMouseDown { gesture.mouseDown(at: NSEvent.mouseLocation) }
            return
        }
        let point = NSEvent.mouseLocation
        guard gesture.mouseUp(at: point, clickCount: event.clickCount),
              let pid = frontPID, pid != getpid() else { return }
        pending = Task { [self] in
            try? await Task.sleep(for: .milliseconds(75))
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
            dismiss()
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

private final class ToolbarButton: NSButton {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
}

final class ToolbarPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }
    private let choose: (ToolbarAction) -> Void

    init(chinese: Bool, near point: NSPoint, in area: NSRect, choose: @escaping (ToolbarAction) -> Void) {
        self.choose = choose
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        isReleasedWhenClosed = false
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        hidesOnDeactivate = false
        level = .popUpMenu
        collectionBehavior = [.transient, .ignoresCycle, .fullScreenAuxiliary, .canJoinAllSpaces]
        animationBehavior = .none

        let background = NSVisualEffectView()
        background.material = .popover
        background.state = .active
        background.wantsLayer = true
        background.layer?.cornerRadius = 10
        background.layer?.masksToBounds = true
        var x: CGFloat = 5
        for action in ToolbarAction.allCases where action != .stop {
            let button = ToolbarButton(title: action.title(chinese: chinese), target: self, action: #selector(click(_:)))
            button.tag = Int(action.rawValue)
            button.bezelStyle = .accessoryBar
            button.font = .systemFont(ofSize: 13, weight: .medium)
            button.refusesFirstResponder = true
            button.frame = NSRect(x: x, y: 5, width: ceil(button.intrinsicContentSize.width) + 6, height: 26)
            if action == .readAloud { button.alternateTitle = ToolbarAction.stop.title(chinese: chinese) }
            background.addSubview(button)
            x = button.frame.maxX + 2
        }
        let size = NSSize(width: x + 3, height: 36)
        let y = point.y + 16 + size.height <= area.maxY ? point.y + 16 : point.y - 20 - size.height
        let origin = NSPoint(x: max(area.minX, min(round(point.x - size.width / 2), area.maxX - size.width)),
                             y: max(area.minY, min(y, area.maxY - size.height)))
        setFrame(NSRect(origin: origin, size: size), display: false)
        contentView = background
    }

    @objc private func click(_ button: NSButton) {
        guard let action = ToolbarAction(rawValue: Int32(button.tag)) else { return }
        if action == .readAloud {
            button.title = button.alternateTitle
            button.tag = Int(ToolbarAction.stop.rawValue)
        }
        choose(action)
    }
}
