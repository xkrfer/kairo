import AppKit

/// Callbacks from the detached hover toolbar to its pin panel.
struct LivePinToolbarActions {
    var onTogglePause: (() -> Void)?
    var onFreeze: (() -> Void)?
    var onFPS: ((LivePinFPS) -> Void)?
    var onOpacity: ((Double) -> Void)?
    var onTogglePill: (() -> Void)?
    var onToggleLock: (() -> Void)?
    var onArrangeAll: (() -> Void)?
    var onToggleClickThrough: (() -> Void)?
    var onToggleFollowSpaces: (() -> Void)?
    var onJumpToSource: (() -> Void)?
    var onClose: (() -> Void)?
}

/// Snapshot of what the toolbar/pill should render. Pure value so layout and
/// state logic stay unit-testable without AppKit windows.
struct LivePinToolbarState: Equatable {
    var paused = false
    var fps: LivePinFPS = .fps15
    var opacity: Double = 1.0
    var showPill = true
    var locked = false
    var clickThrough = false
    var followSpaces = true
    var sourceLost = false
    var reconnectingAttempt = 0 // 0 = not reconnecting; 1...3 attempts
    var autoHide = true
    var chinese = true

    var pillText: String {
        if sourceLost { return chinese ? "来源已关闭" : "Source closed" }
        if reconnectingAttempt > 0 {
            return chinese
                ? "重连中 (\(reconnectingAttempt)/3)"
                : "Reconnecting (\(reconnectingAttempt)/3)"
        }
        if paused { return chinese ? "已暂停" : "Paused" }
        if locked { return chinese ? "LIVE · 已锁定" : "LIVE · Locked" }
        return "LIVE"
    }

    var dotIsGreen: Bool { !paused && !sourceLost && reconnectingAttempt == 0 }
}

/// Instant dark floating tooltip pill matching Kairo's Go/MyGo toolbar
/// tooltips, working even when Kairo (an LSUIElement accessory app) is inactive.
@MainActor final class LivePinTooltip {
    let panel = NSPanel(
        contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel],
        backing: .buffered, defer: false)
    private let label = NSTextField(labelWithString: "")
    private let box = NSView(frame: .zero)
    private var showWork: DispatchWorkItem?
    private(set) var currentText = ""

    init() {
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.ignoresMouseEvents = true
        panel.hidesOnDeactivate = false
        panel.animationBehavior = .none

        box.wantsLayer = true
        box.layer?.backgroundColor = NSColor(srgbRed: 0.08, green: 0.09, blue: 0.12, alpha: 0.94).cgColor
        box.layer?.cornerRadius = 6
        box.layer?.borderWidth = 0.5
        box.layer?.borderColor = NSColor.white.withAlphaComponent(0.14).cgColor

        label.font = .systemFont(ofSize: 11.5, weight: .medium)
        label.textColor = .white
        label.translatesAutoresizingMaskIntoConstraints = false
        box.addSubview(label)
        NSLayoutConstraint.activate([
            label.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 8),
            label.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: -8),
            label.topAnchor.constraint(equalTo: box.topAnchor, constant: 4),
            label.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: -4),
        ])
        panel.contentView = box
    }

    deinit { showWork?.cancel() }

    func schedule(text: String, anchor: NSView, hostWindow: NSWindow) {
        showWork?.cancel()
        guard !text.isEmpty else { hide(); return }
        let work = DispatchWorkItem { [weak self, weak anchor, weak hostWindow] in
            guard let self, let anchor, let hostWindow, hostWindow.isVisible else { return }
            self.showNow(text: text, anchor: anchor, hostWindow: hostWindow)
        }
        showWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.10, execute: work)
    }

    func showNow(text: String, anchor: NSView, hostWindow: NSWindow) {
        currentText = text
        label.stringValue = text
        label.sizeToFit()
        let size = NSSize(width: ceil(label.frame.width) + 16, height: ceil(label.frame.height) + 8)
        box.frame = NSRect(origin: .zero, size: size)
        panel.setContentSize(size)
        panel.level = NSWindow.Level(rawValue: hostWindow.level.rawValue + 1)
        panel.collectionBehavior = hostWindow.collectionBehavior

        let rectInWin = anchor.convert(anchor.bounds, to: nil)
        let screenRect = hostWindow.convertToScreen(rectInWin)
        var x = screenRect.midX - size.width / 2
        var y = screenRect.minY - size.height - 6
        if let screen = hostWindow.screen {
            let vis = screen.visibleFrame
            x = min(max(vis.minX + 6, x), vis.maxX - size.width - 6)
            if y < vis.minY + 4 {
                y = screenRect.maxY + 6
            }
        }
        panel.setFrameOrigin(NSPoint(x: x.rounded(), y: y.rounded()))
        panel.orderFrontRegardless()
    }

    func hide() {
        showWork?.cancel()
        showWork = nil
        currentText = ""
        panel.orderOut(nil)
    }

    var isVisible: Bool { panel.isVisible }
}

/// Detached non-activating hover dock (40px, 8px below the pin) built on
/// `StudioChrome.floatingDockSurface()` plus an inset LIVE pill inside the
/// pin. Chrome is fully opaque regardless of content opacity. Hiding uses a
/// 240 ms delayed dismissal, cancelled on re-entry.
@MainActor final class LivePinToolbar: NSResponder {
    static let height: CGFloat = 40
    static let gap: CGFloat = 8
    static let hideDelay: TimeInterval = 0.240

    var state = LivePinToolbarState() {
        didSet { refreshPill(); rebuildIfNeeded() }
    }
    var actions = LivePinToolbarActions()

    let panel = NSPanel(
        contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel],
        backing: .buffered, defer: false)
    let tooltip = LivePinTooltip()
    private(set) var pill: DynamicSurfaceView?
    private(set) var pillDot: NSView?
    private(set) var pillTextField: NSTextField?
    private(set) var pillFPSField: NSTextField?
    private(set) var pillLabelText = ""
    private(set) var pillFPSLabelText = ""
    private var hideWork: DispatchWorkItem?
    private var opacitySlider: NSSlider?
    private var opacityVal: NSTextField?
    private var opacityPanel: NSPanel?
    private var opacityTracking: NSTrackingArea?
    private var trackingArea: NSTrackingArea?
    private weak var anchorPanel: LivePinPanel?

    override init() {
        super.init()
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.level = .floating
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        panel.hidesOnDeactivate = false
        panel.ignoresMouseEvents = false
        panel.allowsToolTipsWhenApplicationIsInactive = true
        let area = NSTrackingArea(
            rect: .zero,
            options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect],
            owner: self, userInfo: nil)
        trackingArea = area
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit { hideWork?.cancel() }

    // MARK: - Pill

    func makePill(chinese: Bool) -> DynamicSurfaceView {
        let pill = StudioChrome.floatingDockSurface()
        pill.alphaValue = 1.0
        let dot = NSView()
        dot.wantsLayer = true
        dot.layer?.cornerRadius = 3.5
        dot.layer?.backgroundColor = (state.dotIsGreen ? NSColor.systemGreen : NSColor.systemOrange).cgColor
        dot.translatesAutoresizingMaskIntoConstraints = false
        dot.widthAnchor.constraint(equalToConstant: 7).isActive = true
        dot.heightAnchor.constraint(equalToConstant: 7).isActive = true

        let text = NSTextField(labelWithString: pillText())
        text.font = .systemFont(ofSize: 11, weight: .semibold)
        text.textColor = .labelColor
        text.translatesAutoresizingMaskIntoConstraints = false

        let fpsText = NSTextField(labelWithString: "\(state.fps.rawValue)fps")
        fpsText.font = .monospacedDigitSystemFont(ofSize: 11, weight: .medium)
        fpsText.textColor = .secondaryLabelColor
        fpsText.translatesAutoresizingMaskIntoConstraints = false

        let stack = NSStackView(views: [dot, text, fpsText])
        stack.orientation = .horizontal
        stack.alignment = .centerY
        stack.spacing = 6
        stack.translatesAutoresizingMaskIntoConstraints = false
        pill.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: pill.leadingAnchor, constant: 10),
            stack.trailingAnchor.constraint(equalTo: pill.trailingAnchor, constant: -10),
            stack.centerYAnchor.constraint(equalTo: pill.centerYAnchor),
            pill.heightAnchor.constraint(equalToConstant: 24),
        ])
        self.pill = pill
        pillDot = dot
        pillTextField = text
        pillFPSField = fpsText
        refreshPill()
        return pill
    }

    /// Syncs the inset LIVE pill (visibility, text, dot color, fps) from `state`.
    func refreshPill() {
        guard let pill else { return }
        pill.alphaValue = 1.0
        // Hiding the LIVE badge must never make a stale frame look live.
        pill.isHidden = !state.showPill && !state.paused && !state.sourceLost && state.reconnectingAttempt == 0
        pillFPSField?.isHidden = !state.showPill
        let text = pillText()
        pillLabelText = text
        pillTextField?.stringValue = text
        let fpsText = "\(state.fps.rawValue)fps"
        pillFPSLabelText = fpsText
        pillFPSField?.stringValue = fpsText
        pillDot?.layer?.backgroundColor = (state.dotIsGreen ? NSColor.systemGreen : NSColor.systemOrange).cgColor
    }

    // MARK: - Hover tracking (dock panel)

    override func mouseEntered(with event: NSEvent) {
        cancelScheduledHide()
    }

    override func mouseExited(with event: NSEvent) {
        tooltip.hide()
        scheduleHide()
    }

    func pillText() -> String { state.pillText }

    // MARK: - Dock

    func show(anchor: LivePinPanel) {
        anchorPanel = anchor
        panel.level = NSWindow.Level(rawValue: anchor.level.rawValue + 1)
        panel.collectionBehavior = anchor.collectionBehavior
        rebuild()
        position(force: true)
        if panel.parent !== anchor {
            panel.parent?.removeChildWindow(panel)
            if anchor.isVisible {
                anchor.addChildWindow(panel, ordered: .above)
            }
        }
        panel.orderFrontRegardless()
    }

    private func installTrackingArea() {
        guard let area = trackingArea, let content = panel.contentView else { return }
        if !content.trackingAreas.contains(area) {
            content.addTrackingArea(area)
        }
    }

    func hide() {
        hideWork?.cancel()
        hideWork = nil
        tooltip.hide()
        hideOpacityPanel()
        panel.parent?.removeChildWindow(panel)
        panel.orderOut(nil)
    }

    func scheduleHide() {
        guard state.autoHide else { return }
        hideWork?.cancel()
        let work = DispatchWorkItem { [weak self] in self?.hide() }
        hideWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + Self.hideDelay, execute: work)
    }

    func cancelScheduledHide() {
        hideWork?.cancel()
        hideWork = nil
    }

    var isVisible: Bool { panel.isVisible }

    func reposition() {
        tooltip.hide()
        position(force: false)
    }

    private func position(force: Bool = false) {
        guard let anchor = anchorPanel else { return }
        let frame = anchor.frame
        let size = panel.frame.size
        var x = frame.midX - size.width / 2
        var y = frame.minY - Self.height - Self.gap
        if let screen = anchor.screen {
            let visible = screen.visibleFrame
            x = min(max(visible.minX + 8, x), visible.maxX - size.width - 8)
            if y < visible.minY + 4 {
                y = frame.maxY + Self.gap
            }
        }
        let target = NSPoint(x: x.rounded(), y: y.rounded())
        // Child windows already move synchronously with `anchor` in WindowServer;
        // skip redundant setFrameOrigin calls unless edge clamping or resizing changed it.
        if !force && panel.frame.origin == target {
            return
        }
        panel.setFrameOrigin(target)
    }

    private func rebuildIfNeeded() {
        guard panel.isVisible else { return }
        tooltip.hide()
        rebuild()
        position(force: true)
    }

    private func attachTooltip(_ button: StudioButton, tip: String) {
        button.toolTip = tip
        button.onHoverChanged = { [weak self] view, inside in
            guard let self else { return }
            if inside {
                self.cancelScheduledHide()
                self.tooltip.schedule(text: tip, anchor: view, hostWindow: self.panel)
            } else {
                self.tooltip.hide()
            }
        }
    }

    private func attachMenuTooltip(_ button: StudioMenuButton, tip: String) {
        button.toolTip = tip
        button.onHoverChanged = { [weak self] view, inside in
            guard let self else { return }
            if inside {
                self.cancelScheduledHide()
                self.tooltip.schedule(text: tip, anchor: view, hostWindow: self.panel)
            } else {
                self.tooltip.hide()
            }
        }
    }

    private func rebuild() {
        let surface = StudioChrome.floatingDockSurface()
        surface.translatesAutoresizingMaskIntoConstraints = true
        surface.autoresizingMask = [.width, .height]

        let zh = state.chinese
        let pauseTip = state.paused ? (zh ? "恢复实时画面" : "Resume live") : (zh ? "暂停画面" : "Pause")
        let pauseBtn = StudioButton(
            variant: .ghostIcon, title: pauseTip,
            icon: state.paused ? .play : .pause, iconSize: 15,
            tip: pauseTip, target: self, action: #selector(togglePause))
        attachTooltip(pauseBtn, tip: pauseTip)

        let freezeTip = zh ? "定格为静态贴图（OCR / 翻译 / 标注）" : "Freeze to static pin (OCR / Translate)"
        let freezeBtn = StudioButton(
            variant: .ghostIcon, title: zh ? "定格贴图" : "Freeze to Pin", icon: .pin, iconSize: 15,
            tip: freezeTip, target: self, action: #selector(freeze))
        freezeBtn.activeTint = .controlAccentColor
        attachTooltip(freezeBtn, tip: freezeTip)

        let fpsTip = zh ? "切换采集帧率" : "Change frame rate"
        let fpsBtn = StudioMenuButton(
            title: "\(state.fps.rawValue)fps",
            tip: fpsTip) { [weak self] in
            let menu = NSMenu()
            guard let self else { return menu }
            for fps in LivePinFPS.allCases {
                let item = NSMenuItem(title: "\(fps.rawValue) fps", action: #selector(self.pickFPS(_:)), keyEquivalent: "")
                item.target = self
                item.tag = fps.rawValue
                item.state = fps == self.state.fps ? .on : .off
                menu.addItem(item)
            }
            return menu
        }
        attachMenuTooltip(fpsBtn, tip: fpsTip)

        let opacityTip = zh ? "调整画面不透明度" : "Content opacity"
        let opacityBtn = StudioButton(
            variant: .ghostIcon, title: zh ? "画面不透明度" : "Opacity", icon: .droplet, iconSize: 15,
            tip: opacityTip, target: self, action: #selector(toggleOpacityPopover(_:)))
        if state.opacity < 1 { opacityBtn.activeTint = .controlAccentColor }
        attachTooltip(opacityBtn, tip: opacityTip)

        let pillTip = state.showPill
            ? (zh ? "隐藏左上角 LIVE 状态标签" : "Hide LIVE status badge")
            : (zh ? "显示左上角 LIVE 状态标签" : "Show LIVE status badge")
        let pillBtn = StudioButton(
            variant: .ghostIcon, title: pillTip,
            icon: state.showPill ? .eye : .eyeOff, iconSize: 15,
            tip: pillTip, target: self, action: #selector(togglePill))
        if state.showPill { pillBtn.activeTint = .controlAccentColor }
        attachTooltip(pillBtn, tip: pillTip)

        let lockTip = state.locked
            ? (zh ? "解锁位置与尺寸" : "Unlock position & size")
            : (zh ? "锁定位置（防止误触拖动）" : "Lock position (prevent accidental drag)")
        let lockBtn = StudioButton(
            variant: .ghostIcon, title: lockTip,
            icon: state.locked ? .lock : .unlock, iconSize: 15,
            tip: lockTip, target: self, action: #selector(toggleLock))
        if state.locked { lockBtn.activeTint = .systemOrange }
        attachTooltip(lockBtn, tip: lockTip)

        let arrangeTip = zh ? "自动排版全部浮窗" : "Auto-arrange all live pins"
        let arrangeBtn = StudioButton(
            variant: .ghostIcon, title: arrangeTip, icon: .layoutGrid, iconSize: 15,
            tip: arrangeTip, target: self, action: #selector(arrangeAll))
        attachTooltip(arrangeBtn, tip: arrangeTip)

        let throughTip = state.clickThrough ? (zh ? "关闭鼠标穿透" : "Disable click-through")
            : (zh ? "鼠标穿透：操作下方窗口" : "Click-through: interact with the window underneath")
        let throughBtn = StudioButton(
            variant: .ghostIcon, title: throughTip, icon: .pointer, iconSize: 15,
            tip: throughTip, target: self, action: #selector(toggleThrough))
        if state.clickThrough { throughBtn.activeTint = .controlAccentColor }
        attachTooltip(throughBtn, tip: throughTip)

        let spacesTip = state.followSpaces ? (zh ? "跨所有桌面显示（已开启）" : "Show on all Spaces (On)") : (zh ? "仅在当前桌面显示" : "Current Space only")
        let spacesBtn = StudioButton(
            variant: .ghostIcon, title: spacesTip, icon: .globe, iconSize: 15,
            tip: spacesTip, target: self, action: #selector(toggleSpaces))
        if state.followSpaces { spacesBtn.activeTint = .controlAccentColor }
        attachTooltip(spacesBtn, tip: spacesTip)

        var controls: [NSView] = [
            pauseBtn, freezeBtn, fpsBtn, opacityBtn, pillBtn,
            StudioChrome.divider(), lockBtn, arrangeBtn, throughBtn, spacesBtn,
        ]
        if anchorPanel?.sourceApplication != nil {
            let jumpTip = zh ? "跳转并激活源窗口" : "Jump to source window"
            let jumpBtn = StudioButton(
                variant: .ghostIcon, title: jumpTip, icon: .external, iconSize: 15,
                tip: jumpTip, target: self, action: #selector(jumpToSource))
            attachTooltip(jumpBtn, tip: jumpTip)
            controls.append(jumpBtn)
        }

        let closeTip = zh ? "关闭此浮窗" : "Close live pin"
        let closeBtn = StudioButton(
            variant: .destructiveIcon, title: closeTip, icon: .close, iconSize: 15,
            tip: closeTip, target: self, action: #selector(closePin))
        attachTooltip(closeBtn, tip: closeTip)

        let stack = NSStackView(views: controls + [StudioChrome.divider(), closeBtn])
        stack.orientation = .horizontal
        stack.alignment = .centerY
        stack.spacing = 4
        stack.translatesAutoresizingMaskIntoConstraints = false
        surface.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: surface.leadingAnchor, constant: 8),
            stack.trailingAnchor.constraint(equalTo: surface.trailingAnchor, constant: -8),
            stack.centerYAnchor.constraint(equalTo: surface.centerYAnchor),
            surface.heightAnchor.constraint(equalToConstant: Self.height),
        ])
        stack.layoutSubtreeIfNeeded()
        let fit = stack.fittingSize
        let size = NSSize(width: ceil(fit.width) + 16, height: Self.height)
        surface.frame = CGRect(origin: .zero, size: size)
        panel.contentView = surface
        panel.setContentSize(size)
        installTrackingArea()
    }

    // MARK: - Opacity panel (anchored directly to opacity button, crisp surface)

    private func hideOpacityPanel() {
        if let pop = opacityPanel {
            pop.parent?.removeChildWindow(pop)
            pop.orderOut(nil)
        }
        opacityPanel = nil
        opacitySlider = nil
        opacityVal = nil
    }

    @objc private func toggleOpacityPopover(_ sender: NSView) {
        tooltip.hide()
        cancelScheduledHide()
        if opacityPanel?.isVisible == true {
            hideOpacityPanel()
            return
        }

        let size = NSSize(width: 224, height: 66)
        let card = StudioChrome.floatingDockSurface()
        card.translatesAutoresizingMaskIntoConstraints = true
        card.frame = NSRect(origin: .zero, size: size)

        let zh = state.chinese
        let title = NSTextField(labelWithString: zh ? "画面不透明度" : "Opacity")
        title.font = .systemFont(ofSize: 12, weight: .semibold)
        title.textColor = .labelColor
        title.frame = NSRect(x: 12, y: 38, width: 136, height: 16)
        card.addSubview(title)

        let value = NSTextField(labelWithString: "\(Int((state.opacity * 100).rounded()))%")
        value.font = .monospacedDigitSystemFont(ofSize: 12, weight: .medium)
        value.textColor = .secondaryLabelColor
        value.alignment = .right
        value.frame = NSRect(x: 156, y: 38, width: 56, height: 16)
        card.addSubview(value)
        opacityVal = value

        let slider = NSSlider(value: state.opacity, minValue: 0.15, maxValue: 1.0, target: self, action: #selector(opacityChanged(_:)))
        slider.frame = NSRect(x: 12, y: 12, width: 200, height: 20)
        card.addSubview(slider)
        opacitySlider = slider

        let area = NSTrackingArea(
            rect: .zero, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect],
            owner: self, userInfo: nil)
        card.addTrackingArea(area)
        opacityTracking = area

        let pop = NSPanel(
            contentRect: NSRect(origin: .zero, size: size),
            styleMask: [.borderless, .nonactivatingPanel],
            backing: .buffered, defer: false)
        pop.isReleasedWhenClosed = false
        pop.isOpaque = false
        pop.backgroundColor = .clear
        pop.hasShadow = true
        pop.hidesOnDeactivate = false
        pop.animationBehavior = .none
        pop.level = NSWindow.Level(rawValue: panel.level.rawValue + 1)
        pop.collectionBehavior = panel.collectionBehavior
        pop.contentView = card

        let rectInWin = sender.convert(sender.bounds, to: nil)
        let screenRect = panel.convertToScreen(rectInWin)
        var x = screenRect.midX - size.width / 2
        var y = screenRect.minY - size.height - 8
        if let screen = panel.screen {
            let vis = screen.visibleFrame
            x = min(max(vis.minX + 8, x), vis.maxX - size.width - 8)
            if y < vis.minY + 4 {
                y = screenRect.maxY + 8
            }
        }
        pop.setFrameOrigin(NSPoint(x: x.rounded(), y: y.rounded()))
        if panel.isVisible {
            panel.addChildWindow(pop, ordered: .above)
        }
        pop.orderFrontRegardless()
        opacityPanel = pop
    }

    @objc private func opacityChanged(_ sender: NSSlider) {
        let value = clampLivePinOpacity(sender.doubleValue)
        opacityVal?.stringValue = "\(Int((value * 100).rounded()))%"
        actions.onOpacity?(value)
    }

    // MARK: - Actions

    @objc private func togglePause() { tooltip.hide(); actions.onTogglePause?() }
    @objc private func freeze() { tooltip.hide(); actions.onFreeze?() }
    @objc private func pickFPS(_ sender: NSMenuItem) {
        tooltip.hide()
        if let fps = LivePinFPS(rawValue: sender.tag) { actions.onFPS?(fps) }
    }
    @objc private func togglePill() { tooltip.hide(); actions.onTogglePill?() }
    @objc private func toggleLock() { tooltip.hide(); actions.onToggleLock?() }
    @objc private func arrangeAll() { tooltip.hide(); actions.onArrangeAll?() }
    @objc private func toggleThrough() { tooltip.hide(); actions.onToggleClickThrough?() }
    @objc private func toggleSpaces() { tooltip.hide(); actions.onToggleFollowSpaces?() }
    @objc private func jumpToSource() { tooltip.hide(); actions.onJumpToSource?() }
    @objc private func closePin() { tooltip.hide(); actions.onClose?() }
}
