import AVKit
import AppKit
import ScreenCaptureKit
import UniformTypeIdentifiers

@MainActor private var recorder: RecordingPanel?

@_cdecl("kairo_focus_recording")
public func kairo_focus_recording() -> Int32 {
    onMain {
        MainActor.assumeIsolated {
            guard let recorder else { return 0 }
            recorder.window.orderFrontRegardless()
            return 1
        }
    }
}

@_cdecl("kairo_record_area")
public func kairo_record_area(
    _ display: UInt32, _ x: Int32, _ y: Int32, _ width: Int32, _ height: Int32,
    _ scale: Double, _ chinese: Int32
) {
    kairo_record_area_with_pin(display, x, y, width, height, scale, chinese, nil)
}

public typealias FramePin = @convention(c) (UnsafeRawPointer, Int32, Int32) -> Int32

@_cdecl("kairo_record_area_with_pin")
public func kairo_record_area_with_pin(
    _ display: UInt32, _ x: Int32, _ y: Int32, _ width: Int32, _ height: Int32,
    _ scale: Double, _ chinese: Int32, _ pin: FramePin?
) {
    kairo_record_area_configured(display, x, y, width, height, scale, chinese, pin, nil)
}

@_cdecl("kairo_record_area_configured")
public func kairo_record_area_configured(
    _ display: UInt32, _ x: Int32, _ y: Int32, _ width: Int32, _ height: Int32,
    _ scale: Double, _ chinese: Int32, _ pin: FramePin?, _ path: UnsafePointer<CChar>?
) {
    let target = path.flatMap { String(validatingUTF8: $0) }.flatMap { $0.hasPrefix("/") ? URL(fileURLWithPath: $0) : nil }
    onMain {
        MainActor.assumeIsolated {
            if display == 0 {
                recorder?.discard()
                return
            }
            if let recorder {
                recorder.window.orderFrontRegardless()
                return
            }
            let pixels = CGRect(x: Int(x), y: Int(y), width: Int(width), height: Int(height))
            let session = RecordingPanel(display: display, pixels: pixels, scale: scale, chinese: chinese != 0)
            session.pin = pin
            session.quickTarget = target
            recorder = session
            session.prepare()
        }
    }
}

enum ClipDestination {
    case file(URL)
    case copy(Int)
}

enum ClipShortcut: Int, CaseIterable {
    case copyMP4, copyGIF
    var gif: Bool { self == .copyGIF }

    @MainActor static func menu(chinese: Bool, target: AnyObject, action: Selector) -> NSPopUpButton {
        let popup = NSPopUpButton(frame: .zero, pullsDown: true)
        popup.controlSize = .small
        popup.font = .systemFont(ofSize: 11.5, weight: .medium)
        popup.autoenablesItems = false
        popup.addItem(withTitle: chinese ? "直接完成" : "Finish Now")
        for command in allCases {
            let verb = chinese ? "复制" : "Copy"
            let item = NSMenuItem(title: verb + (command.gif ? " GIF" : " MP4"), action: action, keyEquivalent: "")
            item.tag = command.rawValue
            item.target = target
            popup.menu?.addItem(item)
        }
        popup.sizeToFit()
        return popup
    }

    @MainActor static func updateGIF(_ popup: NSPopUpButton, enabled: Bool) {
        for item in popup.itemArray.dropFirst() where ClipShortcut(rawValue: item.tag)?.gif == true {
            item.isEnabled = enabled
        }
    }
}

@MainActor private final class RecordingPanel: NSObject, SCStreamDelegate, NSWindowDelegate {
    enum Phase { case ready, starting, live, pausing, paused, resuming, finishing, preview, exporting, closed }
    private static let fpsOptions = [5, 16, 24, 30, 60]
    private static let delayOptions = [0, 1, 2, 3, 5, 10]

    let window = NSPanel(
        contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    private let display: UInt32
    private let originalBounds: CGRect
    private let pixels: CGRect
    private let scale: Double
    private let chinese: Bool
    private let directory = FileManager.default.temporaryDirectory.appendingPathComponent(
        "Kairo-Clip-\(UUID().uuidString)", isDirectory: true)
    private var movie: URL { directory.appendingPathComponent("clip.mp4") }
    private var phase = Phase.ready
    private var stream: SCStream?
    private var captureSettings: (SCContentFilter, SCStreamConfiguration)?
    private var writer: ClipWriter?
    private var timer: Timer?
    private var startTime: TimeInterval = 0
    private var recorded: TimeInterval = 0
    private var elapsed: Double { recorded + max(0, ProcessInfo.processInfo.systemUptime - startTime) }
    private var editor: ClipEditor?
    private var exportFormat = NSSegmentedControl()
    private weak var gifLimitBadge: NSTextField?
    private weak var gifProgressBtn: StudioButton?
    private var gifProgressBar = false
    private weak var copyExportBtn: NSButton?
    private weak var saveExportBtn: NSButton?
    var pin: FramePin?
    var quickTarget: URL?
    private var job: Task<Void, Never>?

    private var quickMode = false
    private var showCursor = true
    private var showClicks = false
    private var liveAnnotate = false
    private var selectedFPSValue = 24
    private var selectedDelayValue = 0
    private var selectedAudioIndex = 0
    private var sources: Set<RecordingAudio> = []
    private var selectedFPS: Int { selectedFPSValue }
    private var selectedDelay: Int { selectedDelayValue }

    private let label = NSTextField(labelWithString: "")
    private var inkPanel: NSPanel?
    private var countdownPanel: NSPanel?
    private var area = CGRect.zero
    private var observer: NSObjectProtocol?
    private var outlines: [NSPanel] = []
    private var userDraggedDock = false

    init(display: UInt32, pixels: CGRect, scale: Double, chinese: Bool) {
        self.display = display
        self.pixels = pixels
        self.scale = scale
        self.chinese = chinese
        originalBounds = CGDisplayBounds(display)
        super.init()
        window.delegate = self
        window.isReleasedWhenClosed = false
        window.level = .floating
        window.collectionBehavior = [.fullScreenAuxiliary, .moveToActiveSpace]
        window.hidesOnDeactivate = false
        window.isMovableByWindowBackground = true
        window.hasShadow = true
        window.allowsToolTipsWhenApplicationIsInactive = true
        label.translatesAutoresizingMaskIntoConstraints = false
        label.font = .monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
        label.setContentHuggingPriority(.required, for: .horizontal)
        label.setContentCompressionResistancePriority(.required, for: .horizontal)
    }

    private func text(_ zh: String, _ en: String) -> String { chinese ? zh : en }

    private var activeScreen: NSScreen? {
        NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == display
        })
    }

    private func setOutlineColor(_ color: NSColor) {
        clearOutline()
        guard !area.isEmpty else { return }
        outlines = outlinePanels(area, color: color)
    }

    private func configureDockAppearance() {
        window.styleMask = [.borderless, .nonactivatingPanel]
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = true
        window.isMovableByWindowBackground = true
    }

    private func configureEditorAppearance() {
        window.styleMask = [.titled, .closable, .resizable, .nonactivatingPanel]
        window.isOpaque = true
        window.backgroundColor = .windowBackgroundColor
        window.titlebarAppearsTransparent = true
        window.hasShadow = true
        window.isMovableByWindowBackground = true
    }

    private func layoutDock(_ primary: [NSView], secondary: [NSView] = []) {
        configureDockAppearance()

        let surface = StudioChrome.floatingDockSurface()
        surface.translatesAutoresizingMaskIntoConstraints = true
        surface.autoresizingMask = [.width, .height]

        let vStack = NSStackView()
        vStack.translatesAutoresizingMaskIntoConstraints = false
        vStack.orientation = .vertical
        vStack.alignment = .leading
        vStack.spacing = 6

        let topRow = NSStackView(views: primary)
        topRow.translatesAutoresizingMaskIntoConstraints = false
        topRow.orientation = .horizontal
        topRow.alignment = .centerY
        topRow.spacing = 4
        vStack.addArrangedSubview(topRow)

        if !secondary.isEmpty {
            let hairline = StudioChrome.hairline()
            vStack.addArrangedSubview(hairline)
            hairline.widthAnchor.constraint(equalTo: vStack.widthAnchor).isActive = true

            let botRow = NSStackView(views: secondary)
            botRow.translatesAutoresizingMaskIntoConstraints = false
            botRow.orientation = .horizontal
            botRow.alignment = .centerY
            botRow.spacing = 6
            vStack.addArrangedSubview(botRow)
        }

        surface.addSubview(vStack)
        NSLayoutConstraint.activate([
            vStack.leadingAnchor.constraint(equalTo: surface.leadingAnchor, constant: 8),
            vStack.trailingAnchor.constraint(equalTo: surface.trailingAnchor, constant: -8),
            vStack.topAnchor.constraint(equalTo: surface.topAnchor, constant: 6),
            vStack.bottomAnchor.constraint(equalTo: surface.bottomAnchor, constant: -6),
        ])

        vStack.layoutSubtreeIfNeeded()
        let fit = vStack.fittingSize
        let size = CGSize(width: max(112, ceil(fit.width) + 16), height: max(40, ceil(fit.height) + 12))
        surface.frame = CGRect(origin: .zero, size: size)
        window.contentView = surface
        window.setContentSize(size)
        positionDock(size: size)
        window.orderFrontRegardless()
    }

    private func showStatusDock(_ message: String, color: NSColor = .labelColor, cancelTitle: String) {
        label.textColor = color
        label.stringValue = message
        let padWrap = NSView()
        padWrap.translatesAutoresizingMaskIntoConstraints = false
        padWrap.addSubview(label)
        NSLayoutConstraint.activate([
            label.leadingAnchor.constraint(equalTo: padWrap.leadingAnchor, constant: 4),
            label.trailingAnchor.constraint(equalTo: padWrap.trailingAnchor, constant: -4),
            label.centerYAnchor.constraint(equalTo: padWrap.centerYAnchor),
            padWrap.heightAnchor.constraint(equalToConstant: 28),
        ])
        let cancelBtn = StudioButton(
            variant: .destructiveIcon, title: cancelTitle, icon: .close, iconSize: 15,
            tip: cancelTitle, target: self, action: #selector(discard))
        layoutDock([padWrap, StudioChrome.divider(), cancelBtn])
    }

    private func positionDock(size: CGSize) {
        guard !userDraggedDock, let screen = activeScreen else { return }
        let vis = screen.visibleFrame
        let margin: CGFloat = 10
        var x = area.midX - size.width / 2
        x = min(max(vis.minX + 12, x), vis.maxX - size.width - 12)

        // PixPin placement: directly below the recording area; fallback above; fallback bottom-center.
        let belowY = area.minY - size.height - margin
        let aboveY = area.maxY + margin
        let y: CGFloat
        if belowY >= vis.minY + 8 {
            y = belowY
        } else if aboveY + size.height <= vis.maxY - 8 {
            y = aboveY
        } else {
            y = vis.minY + 24
        }
        window.setFrameOrigin(NSPoint(x: round(x), y: round(y)))
    }

    func windowDidMove(_ notification: Notification) {
        if phase == .ready || phase == .live || phase == .paused {
            // Preserve user's manual dock position when they drag it.
            if NSApp.currentEvent?.type == .leftMouseDragged {
                userDraggedDock = true
            }
        }
    }

    private func mutedMonospaceLabel(_ textValue: String) -> NSTextField {
        let tf = NSTextField(labelWithString: textValue)
        tf.translatesAutoresizingMaskIntoConstraints = false
        tf.font = .monospacedDigitSystemFont(ofSize: 11.5, weight: .medium)
        tf.textColor = .secondaryLabelColor
        return tf
    }

    func prepare() {
        guard let region = try? ClipRegion(pixels: pixels, display: originalBounds.size, scale: scale),
            let screen = activeScreen
        else {
            fail()
            return
        }
        let frame = CGRect(
            x: screen.frame.minX + region.source.minX, y: screen.frame.maxY - region.source.maxY,
            width: region.source.width, height: region.source.height)
        area = frame
        setOutlineColor(.systemBlue)
        showOptions(region)
    }

    private func refreshReadyOptions() {
        if let region = try? ClipRegion(pixels: pixels, display: originalBounds.size, scale: scale), phase == .ready {
            showOptions(region)
        }
    }

    @objc private func pickFPS(_ sender: NSMenuItem) {
        selectedFPSValue = sender.tag
        refreshReadyOptions()
    }

    @objc private func pickDelay(_ sender: NSMenuItem) {
        selectedDelayValue = sender.tag
        refreshReadyOptions()
    }

    @objc private func pickAudio(_ sender: NSMenuItem) {
        selectedAudioIndex = sender.tag
        refreshReadyOptions()
    }

    @objc private func toggleQuickMode() {
        quickMode.toggle()
        refreshReadyOptions()
    }

    @objc private func toggleCursor() {
        showCursor.toggle()
        refreshReadyOptions()
    }

    @objc private func toggleClicks() {
        showClicks.toggle()
        refreshReadyOptions()
    }

    @objc private func toggleReadyAnnotate() {
        liveAnnotate.toggle()
        refreshReadyOptions()
    }

    private func audioOptions() -> [(Int, String)] {
        var opts: [(Int, String)] = [
            (0, text("无声", "Silent")),
            (1, text("系统声音", "System audio")),
        ]
        if #available(macOS 15, *) {
            opts.append((2, text("麦克风", "Microphone")))
            opts.append((3, text("系统 + 麦克风", "System + Mic")))
        }
        return opts
    }

    private func audioIcon() -> LucideIcon {
        switch selectedAudioIndex {
        case 1: return .volumeOn
        case 2, 3: return .mic
        default: return .volumeOff
        }
    }

    private func audioSummary() -> String {
        audioOptions().first(where: { $0.0 == selectedAudioIndex })?.1 ?? text("无声", "Silent")
    }

    private func showOptions(_ region: ClipRegion) {
        phase = .ready
        setOutlineColor(.systemBlue)

        let pixpinBlue = NSColor(srgbRed: 0.17, green: 0.49, blue: 1.0, alpha: 1)

        // Clean muted size readout (no heavy gray box).
        let dimWrap = NSView()
        dimWrap.translatesAutoresizingMaskIntoConstraints = false
        let dimText = mutedMonospaceLabel("\(region.width) × \(region.height)")
        dimWrap.addSubview(dimText)
        NSLayoutConstraint.activate([
            dimText.leadingAnchor.constraint(equalTo: dimWrap.leadingAnchor, constant: 4),
            dimText.trailingAnchor.constraint(equalTo: dimWrap.trailingAnchor, constant: -4),
            dimText.centerYAnchor.constraint(equalTo: dimWrap.centerYAnchor),
            dimWrap.heightAnchor.constraint(equalToConstant: 28),
        ])

        let modeBtn = StudioButton(
            variant: .ghostPill,
            title: quickMode ? text("快速", "Quick") : text("普通", "Normal"),
            icon: quickMode ? .zap : .film,
            iconSize: 15, showsTitle: true,
            tip: quickMode
                ? text("快速录制：停止后直接导出 MP4，不打开预览窗（点击切换）", "Quick mode: exports MP4 directly on stop (click to toggle)")
                : text("普通录制：停止后打开回放剪辑与 GIF/MP4 导出窗（点击切换）", "Normal mode: opens preview & trim studio on stop (click to toggle)"),
            target: self, action: #selector(toggleQuickMode))
        modeBtn.activeTint = quickMode ? .systemOrange : nil

        let fpsBtn = StudioMenuButton(
            title: "\(selectedFPSValue) FPS",
            tip: text("帧率：GIF 建议 16–24 FPS，视频 30–60 FPS", "Frame rate (FPS)")
        ) { [weak self] in
            let menu = NSMenu()
            guard let self else { return menu }
            for fps in Self.fpsOptions {
                let item = NSMenuItem(title: "\(fps) FPS", action: #selector(self.pickFPS(_:)), keyEquivalent: "")
                item.target = self
                item.tag = fps
                item.state = fps == self.selectedFPSValue ? .on : .off
                menu.addItem(item)
            }
            return menu
        }

        let delayLabel = selectedDelayValue == 0 ? text("0s", "0s") : "\(selectedDelayValue)s"
        let delayBtn = StudioMenuButton(
            title: delayLabel, icon: .timer,
            tip: selectedDelayValue == 0
                ? text("录制延迟：无延迟（点击设置倒计时）", "Delay: None (click to set countdown)")
                : text("录制延迟：\(selectedDelayValue) 秒倒计时", "Delay: \(selectedDelayValue)s countdown")
        ) { [weak self] in
            let menu = NSMenu()
            guard let self else { return menu }
            for sec in Self.delayOptions {
                let title = sec == 0 ? self.text("无延迟", "No delay") : self.text("\(sec) 秒倒计时", "\(sec)s countdown")
                let item = NSMenuItem(title: title, action: #selector(self.pickDelay(_:)), keyEquivalent: "")
                item.target = self
                item.tag = sec
                item.state = sec == self.selectedDelayValue ? .on : .off
                menu.addItem(item)
            }
            return menu
        }
        delayBtn.activeTint = selectedDelayValue > 0 ? pixpinBlue : nil

        let audioBtn = StudioMenuButton(
            title: "", icon: audioIcon(),
            tip: text("声音来源：", "Audio: ") + audioSummary()
        ) { [weak self] in
            let menu = NSMenu()
            guard let self else { return menu }
            for (idx, title) in self.audioOptions() {
                let item = NSMenuItem(title: title, action: #selector(self.pickAudio(_:)), keyEquivalent: "")
                item.target = self
                item.tag = idx
                item.state = idx == self.selectedAudioIndex ? .on : .off
                menu.addItem(item)
            }
            return menu
        }
        audioBtn.activeTint = selectedAudioIndex > 0 ? pixpinBlue : nil

        let cursorBtn = StudioButton(
            variant: .ghostIcon, title: text("显示指针", "Show Cursor"), icon: .pointer, iconSize: 15,
            tip: text("录制鼠标指针", "Capture mouse cursor"),
            target: self, action: #selector(toggleCursor))
        cursorBtn.activeTint = showCursor ? pixpinBlue : nil

        var toggleViews: [NSView] = [cursorBtn]
        if #available(macOS 15, *) {
            let clickBtn = StudioButton(
                variant: .ghostIcon, title: text("点击高亮", "Show Clicks"), icon: .click, iconSize: 15,
                tip: text("鼠标点击时显示高亮涟漪", "Highlight mouse clicks"),
                target: self, action: #selector(toggleClicks))
            clickBtn.activeTint = showClicks ? pixpinBlue : nil
            toggleViews.append(clickBtn)
        }

        let inkBtn = StudioButton(
            variant: .ghostIcon, title: text("边录边标", "Live Annotate"), icon: .pencil, iconSize: 15,
            tip: text("录制时展开实时画笔/箭头/序号/聚光灯标注", "Open live annotation tools while recording"),
            target: self, action: #selector(toggleReadyAnnotate))
        inkBtn.activeTint = liveAnnotate ? pixpinBlue : nil
        toggleViews.append(inkBtn)

        let startBtn = StudioButton(
            variant: .dangerPill,
            title: text("录制", "Record"),
            icon: .record, iconSize: 15, showsTitle: true,
            tip: text("开始录制所选区域 (↵)", "Start recording selected area (↵)"),
            target: self, action: #selector(begin))
        startBtn.keyEquivalent = "\r"

        let closeBtn = StudioButton(
            variant: .destructiveIcon, title: text("取消", "Cancel"), icon: .close, iconSize: 15,
            tip: text("取消录屏 (Esc)", "Cancel recording (Esc)"),
            target: self, action: #selector(discard))
        closeBtn.keyEquivalent = "\u{1b}"

        var row: [NSView] = [
            dimWrap, StudioChrome.divider(),
            modeBtn, fpsBtn, delayBtn, audioBtn,
            StudioChrome.divider(),
        ]
        row.append(contentsOf: toggleViews)
        row.append(contentsOf: [StudioChrome.divider(), startBtn, closeBtn])
        layoutDock(row)
    }

    private func showCountdownHUD(_ secondsLeft: Int) {
        let size: CGFloat = 88
        let rect = CGRect(
            x: round(area.midX - size / 2), y: round(area.midY - size / 2), width: size, height: size)
        if countdownPanel == nil {
            let hud = NSPanel(
                contentRect: rect, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
            hud.isReleasedWhenClosed = false
            hud.isOpaque = false
            hud.backgroundColor = .clear
            hud.hasShadow = true
            hud.ignoresMouseEvents = true
            hud.hidesOnDeactivate = false
            hud.level = NSWindow.Level(rawValue: NSWindow.Level.floating.rawValue + 2)
            hud.collectionBehavior = [.fullScreenAuxiliary, .transient, .ignoresCycle]
            hud.animationBehavior = .none

            let circle = NSVisualEffectView(frame: CGRect(origin: .zero, size: rect.size))
            circle.material = .hudWindow
            circle.appearance = NSAppearance(named: .darkAqua)
            circle.state = .active
            circle.wantsLayer = true
            circle.layer?.cornerRadius = size / 2
            circle.layer?.masksToBounds = true
            circle.layer?.borderWidth = 1.5
            circle.layer?.borderColor = NSColor.white.withAlphaComponent(0.22).cgColor

            let num = NSTextField(labelWithString: "\(secondsLeft)")
            num.tag = 101
            num.alignment = .center
            num.font = .monospacedDigitSystemFont(ofSize: 38, weight: .bold)
            num.textColor = .white
            num.frame = CGRect(x: 0, y: 20, width: size, height: 48)
            circle.addSubview(num)
            hud.contentView = circle
            hud.orderFrontRegardless()
            countdownPanel = hud
        } else if let num = countdownPanel?.contentView?.viewWithTag(101) as? NSTextField {
            num.stringValue = "\(secondsLeft)"
            countdownPanel?.orderFrontRegardless()
        }
    }

    private func hideCountdownHUD() {
        countdownPanel?.orderOut(nil)
        countdownPanel?.close()
        countdownPanel = nil
    }

    private var displayMatches: Bool {
        guard let mode = CGDisplayCopyDisplayMode(display) else { return false }
        return originalBounds == CGDisplayBounds(display)
            && abs(Double(mode.pixelWidth) / originalBounds.width - scale) < 0.001
    }

    @objc private func begin() {
        guard phase == .ready else { return }
        phase = .starting
        let fps = selectedFPS
        let delay = selectedDelay
        switch selectedAudioIndex {
        case 1: sources = [.system]
        case 2: sources = [.microphone]
        case 3: sources = [.system, .microphone]
        default: sources = []
        }
        showStatusDock(text("准备中…", "Preparing…"), cancelTitle: text("取消", "Cancel"))

        observer = NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.activeSpaceDidChangeNotification, object: nil, queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.interrupt() }
        }
        job = Task {
            do {
                let region = try ClipRegion(pixels: pixels, display: originalBounds.size, scale: scale)
                if sources.contains(.microphone) {
                    let allowed = await microphoneAllowed()
                    guard phase == .starting else { return }
                    if !allowed {
                        if let observer {
                            NSWorkspace.shared.notificationCenter.removeObserver(observer)
                            self.observer = nil
                        }
                        showOptions(region)
                        let message = NSAlert()
                        message.messageText = text("无法使用麦克风，录制未开始。", "Microphone unavailable. Recording has not started.")
                        message.informativeText = text(
                            "请检查默认输入设备与系统设置中的麦克风权限，或选择其他录音来源。",
                            "Check your input device and microphone access in System Settings, or choose a different audio source."
                        )
                        await message.beginSheetModal(for: window)
                        return
                    }
                }
                if delay > 0 {
                    for n in (1...delay).reversed() {
                        showStatusDock(text("即将录制 · ", "Starting in ") + "\(n)s", color: .systemRed, cancelTitle: text("取消", "Cancel"))
                        showCountdownHUD(n)
                        try await Task.sleep(for: .seconds(1))
                        guard phase == .starting else {
                            hideCountdownHUD()
                            return
                        }
                    }
                    hideCountdownHUD()
                    showStatusDock(text("准备中…", "Preparing…"), cancelTitle: text("取消", "Cancel"))
                }
                // Always attach click-through ink panel so live annotations can be toggled anytime mid-recording.
                inkPanel = RecordingInk.panel(frame: area, chinese: chinese)
                window.level = NSWindow.Level(rawValue: NSWindow.Level.floating.rawValue + 1)

                let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
                guard phase == .starting else { return }
                guard displayMatches, let screen = content.displays.first(where: { $0.displayID == display }),
                    let own = content.applications.first(where: { $0.processID == getpid() })
                else { throw ClipFailure.invalidRegion }
                var included: [SCWindow] = []
                if let inkPanel,
                    let ink = content.windows.first(where: {
                        $0.owningApplication?.processID == getpid() && Int($0.windowID) == inkPanel.windowNumber
                    })
                {
                    included = [ink]
                }
                let filter = SCContentFilter(display: screen, excludingApplications: [own], exceptingWindows: included)
                let config = SCStreamConfiguration()
                config.sourceRect = region.source
                config.width = region.width
                config.height = region.height
                config.capturesAudio = sources.contains(.system)
                config.excludesCurrentProcessAudio = true
                config.sampleRate = 48_000
                config.channelCount = 2
                if #available(macOS 15, *) {
                    config.captureMicrophone = sources.contains(.microphone)
                    config.showMouseClicks = showClicks
                }
                config.showsCursor = showCursor
                config.pixelFormat = kCVPixelFormatType_32BGRA
                config.minimumFrameInterval = CMTime(value: 1, timescale: Int32(fps))
                config.queueDepth = 4
                try FileManager.default.createDirectory(
                    at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
                let sink = try ClipWriter(url: movie, region: region, sources: sources, fps: fps)
                writer = sink
                captureSettings = (filter, config)
                try await startSegment()
            } catch {
                hideCountdownHUD()
                fail()
            }
        }
    }

    private func startSegment() async throws {
        guard phase == .starting || phase == .resuming else { return }
        guard displayMatches, let (filter, config) = captureSettings, let writer else { throw ClipFailure.invalidRegion }
        let capture = SCStream(filter: filter, configuration: config, delegate: self)
        stream = capture
        try writer.connect(capture)
        try await capture.startCapture()
        guard phase == .starting || phase == .resuming else {
            if phase == .closed { try? await capture.stopCapture() }
            return
        }
        startTime = ProcessInfo.processInfo.systemUptime
        phase = .live
        showTransport()
        if timer == nil {
            let clock = Timer(timeInterval: 0.25, target: self, selector: #selector(tick), userInfo: nil, repeats: true)
            timer = clock
            RunLoop.main.add(clock, forMode: .common)
        }
    }

    @objc private func toggleLiveInkBar() {
        liveAnnotate.toggle()
        if !liveAnnotate {
            inkPanel?.ignoresMouseEvents = true
        }
        if phase == .live || phase == .paused {
            showTransport()
        }
    }

    private func showTransport() {
        let live = phase == .live
        setOutlineColor(live ? .systemRed : .systemOrange)
        label.textColor = live ? NSColor(srgbRed: 0.90, green: 0.25, blue: 0.28, alpha: 1) : .systemOrange
        label.stringValue =
            live
            ? timeLabel(Int(recorded))
            : text("已暂停 ", "Paused ") + String(format: "%02d:%02d", Int(recorded) / 60, Int(recorded) % 60)

        let statusWrap = NSView()
        statusWrap.translatesAutoresizingMaskIntoConstraints = false
        let fpsText = mutedMonospaceLabel("\(selectedFPS)fps")
        statusWrap.addSubview(label)
        statusWrap.addSubview(fpsText)
        NSLayoutConstraint.activate([
            label.leadingAnchor.constraint(equalTo: statusWrap.leadingAnchor, constant: 4),
            label.centerYAnchor.constraint(equalTo: statusWrap.centerYAnchor),
            fpsText.leadingAnchor.constraint(equalTo: label.trailingAnchor, constant: 6),
            fpsText.trailingAnchor.constraint(equalTo: statusWrap.trailingAnchor, constant: -4),
            fpsText.centerYAnchor.constraint(equalTo: statusWrap.centerYAnchor),
            statusWrap.heightAnchor.constraint(equalToConstant: 28),
        ])

        let pixpinBlue = NSColor(srgbRed: 0.17, green: 0.49, blue: 1.0, alpha: 1)
        let pauseBtn = StudioButton(
            variant: .ghostIcon,
            title: live ? text("暂停", "Pause") : text("继续", "Resume"),
            icon: live ? .pause : .play, iconSize: 15,
            tip: live ? text("暂停录制以跳过等待画面", "Pause recording") : text("继续录制", "Resume recording"),
            target: self, action: live ? #selector(pauseRecording) : #selector(resumeRecording))

        let inkToggle = StudioButton(
            variant: .ghostIcon,
            title: text("边录边标", "Annotate"),
            icon: .pencil, iconSize: 15,
            tip: text("边录边标：在画面上实时画箭头、聚光灯、步骤序号", "Toggle live annotation tools"),
            target: self, action: #selector(toggleLiveInkBar))
        inkToggle.activeTint = liveAnnotate ? pixpinBlue : nil

        let quickFinishBtn = StudioMenuButton(
            title: "", icon: .download,
            tip: text("直接完成：复制 MP4 / GIF 到剪贴板", "Finish now: copy MP4 / GIF to clipboard")
        ) { [weak self] in
            let menu = NSMenu()
            menu.autoenablesItems = false
            guard let self else { return menu }
            let gifOK = (self.phase == .live ? self.elapsed : self.recorded) <= 30
            for command in ClipShortcut.allCases {
                let verb = self.chinese ? "复制" : "Copy"
                let item = NSMenuItem(
                    title: verb + (command.gif ? " GIF" : " MP4"),
                    action: #selector(self.finishDirect(_:)), keyEquivalent: "")
                item.tag = command.rawValue
                item.target = self
                item.isEnabled = !command.gif || gifOK
                menu.addItem(item)
            }
            return menu
        }

        let stopTitle = quickMode ? text("导出", "Save") : text("停止", "Stop")
        let stopBtn = StudioButton(
            variant: .dangerPill,
            title: stopTitle, icon: .stop, iconSize: 13, showsTitle: true,
            tip: quickMode ? text("停止录制并直接导出 MP4", "Stop and export MP4 directly") : text("停止录制并进入剪辑预览", "Stop and open clip editor"),
            target: self, action: #selector(stop))
        stopBtn.iconFilled = true

        let discardBtn = StudioButton(
            variant: .destructiveIcon, title: text("放弃", "Discard"), icon: .trash, iconSize: 15,
            tip: text("放弃本次录屏", "Discard recording"),
            target: self, action: #selector(discard))

        let inkControls = liveAnnotate ? ((inkPanel?.contentView as? RecordingInk)?.controls ?? []) : []
        layoutDock(
            [statusWrap, StudioChrome.divider(), pauseBtn, inkToggle, quickFinishBtn, StudioChrome.divider(), stopBtn, discardBtn],
            secondary: inkControls)
    }

    @objc private func pauseRecording() {
        guard phase == .live, let writer, let stream else { return }
        phase = .pausing
        recorded = writer.pause(at: elapsed)
        showStatusDock(text("暂停中…", "Pausing…"), color: .systemOrange, cancelTitle: text("放弃", "Discard"))
        job = Task {
            do { try await stream.stopCapture() } catch {
                guard phase == .pausing else { return }
                self.stream = nil
                phase = .paused
                stop()
                return
            }
            guard phase == .pausing else { return }
            self.stream = nil
            phase = .paused
            if recorded >= 300 || !displayMatches { stop() } else { showTransport() }
        }
    }

    @objc private func resumeRecording() {
        guard phase == .paused else { return }
        guard displayMatches else {
            stop()
            return
        }
        phase = .resuming
        showStatusDock(text("继续中…", "Resuming…"), cancelTitle: text("放弃", "Discard"))
        job = Task {
            do { try await startSegment() } catch {
                guard phase == .resuming else { return }
                stop()
            }
        }
    }

    private func microphoneAllowed() async -> Bool {
        guard #available(macOS 15, *), Bundle.main.object(forInfoDictionaryKey: "NSMicrophoneUsageDescription") != nil else {
            return false
        }
        switch AVCaptureDevice.authorizationStatus(for: .audio) {
        case .authorized: break
        case .notDetermined:
            guard await AVCaptureDevice.requestAccess(for: .audio) else { return false }
        default: return false
        }
        return AVCaptureDevice.default(for: .audio) != nil
    }

    private func timeLabel(_ seconds: Int) -> String {
        String(format: "● %02d:%02d", seconds / 60, seconds % 60)
    }

    @objc private func tick() {
        if phase == .paused && !displayMatches {
            stop()
            return
        }
        guard phase == .live else { return }
        let seconds = Int(elapsed)
        if seconds >= 300 || !displayMatches {
            stop()
            return
        }
        label.stringValue = timeLabel(seconds)
    }

    private func interrupt() {
        if phase == .starting { discard() }
        if phase == .live || phase == .paused || phase == .pausing || phase == .resuming { stop() }
    }

    nonisolated func stream(_ stream: SCStream, didStopWithError error: Error) {
        Task { @MainActor in
            guard self.stream === stream else { return }
            if self.phase == .starting {
                self.fail()
                return
            }
            self.stream = nil
            self.stop()
        }
    }

    @objc private func finishDirect(_ item: NSMenuItem) {
        guard let action = ClipShortcut(rawValue: item.tag) else { return }
        let destination = ClipDestination.copy(NSPasteboard.general.changeCount)
        if phase == .preview {
            export(gif: action.gif, to: destination)
        } else if phase == .live || phase == .paused {
            finish(direct: destination, gif: action.gif)
        }
    }

    @objc private func stop() {
        if quickMode {
            if let target = quickTarget {
                finish(direct: .file(target), gif: false)
            } else {
                finish(direct: .copy(NSPasteboard.general.changeCount), gif: false)
            }
            return
        }
        finish(direct: nil, gif: false)
    }

    private func finish(direct: ClipDestination?, gif: Bool) {
        guard phase == .live || phase == .paused || phase == .pausing || phase == .resuming, let writer else { return }
        let duration = writer.pause(at: phase == .live ? elapsed : recorded)
        let transition = phase == .pausing || phase == .resuming ? job : nil
        let stream = phase == .pausing ? nil : self.stream
        phase = .finishing
        captureSettings = nil
        inkPanel?.ignoresMouseEvents = true
        clearOutline()
        hideCountdownHUD()
        timer?.invalidate()
        timer = nil
        showStatusDock(
            direct == nil ? text("正在生成预览…", "Preparing preview…") : text("正在导出录屏…", "Exporting recording…"),
            cancelTitle: text("放弃", "Discard"))
        job = Task {
            do {
                await transition?.value
                try? await stream?.stopCapture()
                guard phase == .finishing else { return }
                inkPanel?.close()
                inkPanel = nil
                window.level = .floating
                self.stream = nil
                try await writer.finish(duration: duration)
                let source = try await ClipSource(url: movie)
                guard phase == .finishing else { return }
                self.writer = nil
                if let direct, source.sound.count >= sources.count,
                    !gif || ClipExport.canExportGIF(duration: source.original.seconds, speed: 1)
                {
                    export(source: source, edit: source.original, profile: .normal, gif: gif, to: direct)
                    return
                }
                editor = try ClipEditor(source: source, chinese: chinese, pin: pin)
                showPreview()
                if source.sound.count < sources.count {
                    let warning = NSAlert()
                    warning.messageText = text(
                        "部分录音来源没有音频，请在导出前试听。", "Some audio sources produced no track. Listen before exporting.")
                    await warning.beginSheetModal(for: window)
                } else if gif {
                    kairo_show_warning_toast(
                        display, text("请将录屏剪至 30 秒以内再导出 GIF", "Trim the recording to 30 seconds for GIF export."))
                }
            } catch { fail() }
        }
    }

    private var selectedGIF: Bool { exportFormat.selectedSegment == 1 }

    private func syncExportDock() {
        guard let editor else { return }
        let gifSelected = selectedGIF
        let gifOK = ClipExport.canExportGIF(duration: editor.edit.seconds, speed: editor.edit.speed)
        editor.quality.isHidden = !gifSelected
        gifProgressBtn?.isHidden = !gifSelected
        gifProgressBtn?.activeTint = gifProgressBar ? .controlAccentColor : nil
        gifLimitBadge?.isHidden = !(gifSelected && !gifOK)
        let enabled = !gifSelected || gifOK
        copyExportBtn?.isEnabled = enabled
        saveExportBtn?.isEnabled = enabled
    }

    @objc private func formatChanged() { syncExportDock() }
    @objc private func toggleGIFProgressBar() {
        gifProgressBar.toggle()
        syncExportDock()
    }
    @objc private func copySelectedFormat() { export(gif: selectedGIF, to: .copy(NSPasteboard.general.changeCount)) }
    @objc private func saveSelectedFormat() { save(gif: selectedGIF) }

    private func showPreview() {
        guard let editor else { return }
        phase = .preview
        configureEditorAppearance()
        window.title = text("Kairo · 录屏编辑", "Kairo · Clip Editor")
        window.minSize = NSSize(width: 780, height: 540)

        let root = NSView()
        editor.translatesAutoresizingMaskIntoConstraints = false
        let sep = StudioChrome.hairline()

        let dock = NSView()
        dock.translatesAutoresizingMaskIntoConstraints = false

        let discardBtn = StudioButton(
            variant: .ghostPill, title: text("放弃", "Discard"), icon: .close, iconSize: 13.5, showsTitle: true,
            target: self, action: #selector(discard))

        exportFormat = NSSegmentedControl()
        exportFormat.translatesAutoresizingMaskIntoConstraints = false
        exportFormat.segmentCount = 2
        exportFormat.segmentStyle = .rounded
        exportFormat.trackingMode = .selectOne
        exportFormat.setLabel("MP4", forSegment: 0)
        exportFormat.setLabel("GIF", forSegment: 1)
        exportFormat.setWidth(56, forSegment: 0)
        exportFormat.setWidth(56, forSegment: 1)
        exportFormat.selectedSegment = 0
        exportFormat.target = self
        exportFormat.action = #selector(formatChanged)

        let limit = NSTextField(labelWithString: text("需 ≤ 30 秒", "Must be ≤ 30 s"))
        limit.translatesAutoresizingMaskIntoConstraints = false
        limit.font = .systemFont(ofSize: 11.5, weight: .medium)
        limit.textColor = .systemOrange
        limit.toolTip = text("GIF 要求变速前后均不超过 30 秒", "GIF requires ≤ 30 seconds before and after speed adjustment")
        limit.isHidden = true
        gifLimitBadge = limit

        editor.quality.translatesAutoresizingMaskIntoConstraints = false
        editor.quality.isHidden = true

        let progressBtn = StudioButton(
            variant: .ghostPill, title: text("进度条", "Progress"), icon: .progress, iconSize: 13.5, showsTitle: true,
            tip: text("在导出 GIF 底部叠加播放进度条", "Overlay playback progress bar along bottom of exported GIF"),
            target: self, action: #selector(toggleGIFProgressBar))
        progressBtn.isHidden = true
        gifProgressBtn = progressBtn

        let formatStack = NSStackView(views: [exportFormat, editor.quality, progressBtn, limit])
        formatStack.translatesAutoresizingMaskIntoConstraints = false
        formatStack.orientation = .horizontal
        formatStack.alignment = .centerY
        formatStack.spacing = StudioSpacing.related

        let copyBtn = StudioButton(
            variant: .subtlePill, title: text("复制", "Copy"), icon: .copy, iconSize: 13.5, showsTitle: true,
            tip: text("复制当前所选格式到剪贴板", "Copy selected format to clipboard"),
            target: self, action: #selector(copySelectedFormat))
        copyExportBtn = copyBtn

        let saveBtn = StudioButton(
            variant: .primaryPill, title: text("保存…", "Save…"), icon: .download, iconSize: 13.5, showsTitle: true,
            tip: text("另存为所选格式 (↵)", "Save selected format… (↵)"),
            target: self, action: #selector(saveSelectedFormat))
        saveBtn.keyEquivalent = "\r"
        saveExportBtn = saveBtn

        let exportStack = NSStackView(views: [copyBtn, saveBtn])
        exportStack.translatesAutoresizingMaskIntoConstraints = false
        exportStack.orientation = .horizontal
        exportStack.alignment = .centerY
        exportStack.spacing = StudioSpacing.related

        dock.addSubview(discardBtn)
        dock.addSubview(formatStack)
        dock.addSubview(exportStack)
        NSLayoutConstraint.activate([
            dock.heightAnchor.constraint(equalToConstant: StudioSpacing.dockHeight),
            discardBtn.leadingAnchor.constraint(equalTo: dock.leadingAnchor, constant: 16),
            discardBtn.centerYAnchor.constraint(equalTo: dock.centerYAnchor),
            formatStack.leadingAnchor.constraint(equalTo: discardBtn.trailingAnchor, constant: 16),
            formatStack.centerYAnchor.constraint(equalTo: dock.centerYAnchor),
            exportStack.trailingAnchor.constraint(equalTo: dock.trailingAnchor, constant: -16),
            exportStack.centerYAnchor.constraint(equalTo: dock.centerYAnchor),
            formatStack.trailingAnchor.constraint(lessThanOrEqualTo: exportStack.leadingAnchor, constant: -12),
        ])

        root.addSubview(editor)
        root.addSubview(sep)
        root.addSubview(dock)
        NSLayoutConstraint.activate([
            editor.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            editor.trailingAnchor.constraint(equalTo: root.trailingAnchor),
            editor.topAnchor.constraint(equalTo: root.topAnchor),
            editor.bottomAnchor.constraint(equalTo: sep.topAnchor),

            sep.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            sep.trailingAnchor.constraint(equalTo: root.trailingAnchor),
            sep.bottomAnchor.constraint(equalTo: dock.topAnchor),

            dock.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            dock.trailingAnchor.constraint(equalTo: root.trailingAnchor),
            dock.bottomAnchor.constraint(equalTo: root.bottomAnchor),
        ])

        editor.onChange = { [weak self] _ in self?.syncExportDock() }
        syncExportDock()

        let size = NSSize(width: 860, height: 608)
        window.contentView = root
        window.setContentSize(size)
        if let screen = activeScreen {
            let f = screen.visibleFrame
            window.setFrameOrigin(NSPoint(x: f.midX - size.width / 2, y: f.midY - size.height / 2))
        }
        window.makeKeyAndOrderFront(nil)
    }

    private func save(gif: Bool) {
        guard phase == .preview, let editor else { return }
        editor.pause()
        let panel = NSSavePanel()
        panel.allowedContentTypes = [gif ? .gif : .mpeg4Movie]
        panel.directoryURL = quickTarget?.deletingLastPathComponent()
        panel.nameFieldStringValue =
            (quickTarget?.deletingPathExtension().lastPathComponent ?? "Kairo") + (gif ? ".gif" : ".mp4")
        panel.beginSheetModal(for: window) { [weak self] response in
            guard let self, self.phase == .preview, response == .OK, let url = panel.url else { return }
            self.export(gif: gif, to: .file(url))
        }
    }

    private func export(gif: Bool, to destination: ClipDestination) {
        guard phase == .preview, let editor else { return }
        editor.pause()
        export(source: editor.source, edit: editor.edit, profile: editor.profile, gif: gif, to: destination)
    }

    private func export(
        source: ClipSource, edit: ClipTimeline, profile: GIFProfile, gif: Bool, to destination: ClipDestination
    ) {
        phase = .exporting
        showStatusDock(text("导出中…", "Exporting…"), cancelTitle: text("放弃", "Discard"))
        let bar = gif && gifProgressBar
        job = Task {
            do {
                switch destination {
                case .file(let url):
                    try await ClipExport.save(
                        source: source, edit: edit, to: url, gif: gif, profile: profile, progressBar: bar)
                    kairo_show_copy_toast(display, text("已保存 ", "Saved ") + url.lastPathComponent)
                case .copy(let generation):
                    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(
                        "Kairo-Clipboard", isDirectory: true)
                    try await ClipClipboard.copy(
                        source: source, edit: edit, gif: gif, profile: profile, board: .general, directory: dir,
                        expectedGeneration: generation, progressBar: bar)
                    kairo_show_copy_toast(display, text("已复制 ", "Copied ") + (gif ? "GIF" : "MP4"))
                }
                discard()
            } catch {
                guard phase == .exporting else { return }
                if editor == nil {
                    do { editor = try ClipEditor(source: source, chinese: chinese, pin: pin) } catch {
                        fail()
                        return
                    }
                }
                showPreview()
                if case ClipClipboard.Failure.changed = error {
                    let warning = NSAlert()
                    warning.messageText = text(
                        "剪贴板已有新内容，录屏未复制。请重试。", "Clipboard changed. Copy the clip again to replace it.")
                    await warning.beginSheetModal(for: window)
                } else {
                    alert()
                }
            }
        }
    }

    private func alert() {
        let alert = NSAlert()
        alert.messageText = text(
            "录制或导出失败，请检查选区尺寸、屏幕录制权限和磁盘空间。",
            "Recording or export failed. Check area size, screen recording access and disk space.")
        alert.runModal()
    }
    private func fail() {
        if phase != .closed {
            discard()
            alert()
        }
    }
    private func clearOutline() {
        for edge in outlines { edge.close() }
        outlines.removeAll()
    }
    func windowShouldClose(_ sender: NSWindow) -> Bool {
        discard()
        return false
    }
    @objc func discard() {
        guard phase != .closed else { return }
        phase = .closed
        clearOutline()
        hideCountdownHUD()
        if let observer { NSWorkspace.shared.notificationCenter.removeObserver(observer) }
        timer?.invalidate()
        timer = nil
        job?.cancel()
        job = nil
        stream?.stopCapture(completionHandler: nil)
        stream = nil
        inkPanel?.close()
        inkPanel = nil
        writer?.cancel()
        writer = nil
        editor?.pause()
        editor = nil
        window.orderOut(nil)
        window.close()
        try? FileManager.default.removeItem(at: directory)
        recorder = nil
    }
}
