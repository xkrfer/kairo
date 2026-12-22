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
    let window = NSPanel(
        contentRect: .zero, styleMask: [.titled, .closable, .nonactivatingPanel], backing: .buffered, defer: false)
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
    private weak var copyExportBtn: NSButton?
    private weak var saveExportBtn: NSButton?
    var pin: FramePin?
    var quickTarget: URL?
    private weak var finishMenu: NSPopUpButton?
    private var job: Task<Void, Never>?
    private let label = NSTextField(labelWithString: "")
    private let cursor = NSButton(checkboxWithTitle: "", target: nil, action: nil)
    private let clicks = NSButton(checkboxWithTitle: "", target: nil, action: nil)
    private let countdown = NSButton(checkboxWithTitle: "", target: nil, action: nil)
    private let annotate = NSButton(checkboxWithTitle: "", target: nil, action: nil)
    private let audio = NSPopUpButton()
    private var sources: Set<RecordingAudio> = []
    private var inkPanel: NSPanel?
    private var area = CGRect.zero
    private var observer: NSObjectProtocol?
    private var outlines: [NSPanel] = []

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
        window.titlebarAppearsTransparent = true
        window.isMovableByWindowBackground = true
        window.title = text("Kairo · 选区录屏", "Kairo · Record Area")
        label.font = .monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
    }

    private func text(_ zh: String, _ en: String) -> String { chinese ? zh : en }
    private func button(_ zh: String, _ en: String, _ action: Selector) -> NSButton {
        NSButton(title: text(zh, en), target: self, action: action)
    }
    private func layout(_ actions: [NSView], preview: NSView? = nil, tools: [NSView] = []) {
        window.styleMask.remove(.resizable)
        let row = NSStackView(views: actions)
        row.orientation = .horizontal
        row.spacing = StudioSpacing.related
        let content = NSView()
        let extra = NSStackView(views: tools)
        extra.orientation = .horizontal
        extra.spacing = StudioSpacing.related
        let offset = tools.isEmpty ? 0 : StudioSpacing.rowHeight + StudioSpacing.group
        let height = StudioSpacing.dockHeight + offset
        let width = max(preview?.frame.width ?? 380, max(row.fittingSize.width, extra.fittingSize.width) + 2 * StudioSpacing.panel)
        let rowFrame = CGRect(
            x: StudioSpacing.panel, y: StudioSpacing.group,
            width: width - 2 * StudioSpacing.panel, height: StudioSpacing.rowHeight)
        if !tools.isEmpty {
            extra.frame = rowFrame
            content.addSubview(extra)
        }
        row.frame = rowFrame.offsetBy(dx: 0, dy: offset)
        content.addSubview(row)
        if let preview {
            preview.frame.origin = CGPoint(x: (width - preview.frame.width) / 2, y: height)
            content.addSubview(preview)
        }
        window.contentView = content
        window.setContentSize(CGSize(width: width, height: height + (preview?.frame.height ?? 0)))
        if let screen = NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == display
        }) {
            let f = screen.visibleFrame
            let y = preview == nil ? f.maxY - window.frame.height - 12 : f.midY - window.frame.height / 2
            window.setFrameOrigin(NSPoint(x: f.midX - width / 2, y: y))
        }
        window.orderFrontRegardless()
    }

    func prepare() {
        guard let region = try? ClipRegion(pixels: pixels, display: originalBounds.size, scale: scale) else {
            fail()
            return
        }
        guard
            let screen = NSScreen.screens.first(where: {
                ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == display
            })
        else {
            fail()
            return
        }
        let frame = CGRect(
            x: screen.frame.minX + region.source.minX, y: screen.frame.maxY - region.source.maxY,
            width: region.source.width, height: region.source.height)
        outlines = outlinePanels(frame, color: .systemRed)
        area = frame
        cursor.title = text("显示指针", "Cursor")
        clicks.title = text("点击高亮", "Clicks")
        countdown.title = text("倒计时 3 秒", "3s delay")
        annotate.title = text("实时标注", "Live annotations")
        audio.setAccessibilityLabel(text("录音来源", "Audio source"))
        audio.addItems(withTitles: [text("无声", "Silent"), text("系统声音", "System audio")])
        if #available(macOS 15, *) {
            audio.addItems(withTitles: [text("麦克风", "Microphone"), text("系统声音 + 麦克风", "System audio + mic")])
        }
        audio.selectItem(at: 0)
        showOptions(region)
    }

    private func showOptions(_ region: ClipRegion) {
        phase = .ready
        window.title = text("Kairo · 选区录屏", "Kairo · Record Area")
        label.stringValue = "\(region.width) × \(region.height) · 5 min"
        var options: [NSView] = [cursor]
        if #available(macOS 15, *) { options.append(clicks) }
        let startBtn = button("开始录制", "Record", #selector(begin))
        startBtn.bezelColor = .systemRed
        layout(
            [
                label, audio, button("取消", "Cancel", #selector(discard)),
                startBtn,
            ], tools: options + [annotate, countdown])
    }

    private var displayMatches: Bool {
        guard let mode = CGDisplayCopyDisplayMode(display) else { return false }
        return originalBounds == CGDisplayBounds(display)
            && abs(Double(mode.pixelWidth) / originalBounds.width - scale) < 0.001
    }

    @objc private func begin() {
        guard phase == .ready else { return }
        phase = .starting
        switch audio.indexOfSelectedItem {
        case 1: sources = [.system]
        case 2: sources = [.microphone]
        case 3: sources = [.system, .microphone]
        default: sources = []
        }
        window.title = text("Kairo · 选区录屏 · ", "Kairo · Record Area · ") + audio.title
        label.stringValue = text("准备中…", "Preparing…")
        layout([label, button("取消", "Cancel", #selector(discard))])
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
                if countdown.state == .on {
                    for n in (1...3).reversed() {
                        label.stringValue = text("即将录制 · ", "Starting in ") + String(n)
                        try await Task.sleep(for: .seconds(1))
                        guard phase == .starting else { return }
                    }
                    label.stringValue = text("准备中…", "Preparing…")
                }
                if annotate.state == .on {
                    inkPanel = RecordingInk.panel(frame: area, chinese: chinese)
                    window.level = NSWindow.Level(rawValue: NSWindow.Level.floating.rawValue + 1)
                }
                let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
                guard phase == .starting else { return }
                guard displayMatches, let screen = content.displays.first(where: { $0.displayID == display }),
                    let own = content.applications.first(where: { $0.processID == getpid() })
                else { throw ClipFailure.invalidRegion }
                var included: [SCWindow] = []
                if let inkPanel {
                    guard
                        let ink = content.windows.first(where: {
                            $0.owningApplication?.processID == getpid() && Int($0.windowID) == inkPanel.windowNumber
                        })
                    else { throw ClipFailure.invalidRegion }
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
                    config.showMouseClicks = clicks.state == .on
                }
                config.showsCursor = cursor.state == .on
                config.pixelFormat = kCVPixelFormatType_32BGRA
                config.minimumFrameInterval = CMTime(value: 1, timescale: 30)
                config.queueDepth = 4
                try FileManager.default.createDirectory(
                    at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
                let sink = try ClipWriter(url: movie, region: region, sources: sources)
                writer = sink
                captureSettings = (filter, config)
                try await startSegment()
            } catch { fail() }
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

    private func showTransport() {
        let live = phase == .live
        label.textColor = live ? .systemRed : .systemOrange
        label.stringValue =
            live
            ? timeLabel(Int(recorded))
            : text("已暂停 · ", "Paused · ") + String(format: "%02d:%02d", Int(recorded) / 60, Int(recorded) % 60)
        let controls = (inkPanel?.contentView as? RecordingInk)?.controls ?? []
        let menu = ClipShortcut.menu(chinese: chinese, target: self, action: #selector(finishDirect))
        finishMenu = menu
        ClipShortcut.updateGIF(menu, enabled: recorded <= 30)
        let stopBtn = button("停止并预览", "Stop & Review", #selector(stop))
        stopBtn.bezelColor = .systemRed
        layout(
            [
                label,
                live ? button("暂停", "Pause", #selector(pauseRecording)) : button("继续", "Resume", #selector(resumeRecording)),
                button("放弃", "Discard", #selector(discard)), menu, stopBtn,
            ], tools: controls)
    }

    @objc private func pauseRecording() {
        guard phase == .live, let writer, let stream else { return }
        phase = .pausing
        recorded = writer.pause(at: elapsed)
        label.stringValue = text("暂停中…", "Pausing…")
        layout([label, button("放弃", "Discard", #selector(discard))])
        job = Task {
            do { try await stream.stopCapture() } catch {
                // Keep the completed portion even if the system already ended the stream.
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
        label.stringValue = text("准备中…", "Preparing…")
        layout([label, button("放弃", "Discard", #selector(discard))])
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
        String(format: "● REC %02d:%02d / 05:00", seconds / 60, seconds % 60)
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
        if let finishMenu { ClipShortcut.updateGIF(finishMenu, enabled: elapsed <= 30) }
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
        // Capture ownership before stream teardown and writer finalization.
        let destination = ClipDestination.copy(NSPasteboard.general.changeCount)
        if phase == .preview {
            export(gif: action.gif, to: destination)
        } else if phase == .live || phase == .paused {
            finish(direct: destination, gif: action.gif)
        }
    }

    @objc private func stop() { finish(direct: nil, gif: false) }

    private func finish(direct: ClipDestination?, gif: Bool) {
        guard phase == .live || phase == .paused || phase == .pausing || phase == .resuming, let writer else { return }
        let duration = writer.pause(at: phase == .live ? elapsed : recorded)
        // A space change can arrive while a stream is stopping or starting.
        // Serialize teardown after that request, without stopping it twice.
        let transition = phase == .pausing || phase == .resuming ? job : nil
        let stream = phase == .pausing ? nil : self.stream
        phase = .finishing
        captureSettings = nil
        inkPanel?.ignoresMouseEvents = true
        clearOutline()
        timer?.invalidate()
        timer = nil
        label.textColor = .labelColor
        label.stringValue = direct == nil ? text("正在生成预览…", "Preparing preview…") : text("正在完成录屏…", "Finishing recording…")
        layout([label, button("放弃", "Discard", #selector(discard))])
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
        gifLimitBadge?.isHidden = !(gifSelected && !gifOK)
        let enabled = !gifSelected || gifOK
        copyExportBtn?.isEnabled = enabled
        saveExportBtn?.isEnabled = enabled
    }

    @objc private func formatChanged() { syncExportDock() }
    @objc private func copySelectedFormat() { export(gif: selectedGIF, to: .copy(NSPasteboard.general.changeCount)) }
    @objc private func saveSelectedFormat() { save(gif: selectedGIF) }

    private func showPreview() {
        guard let editor else { return }
        phase = .preview
        window.title = text("Kairo · 录屏编辑", "Kairo · Clip Editor")
        window.styleMask.insert(.resizable)
        window.minSize = NSSize(width: 760, height: 540)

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

        let formatStack = NSStackView(views: [exportFormat, editor.quality, limit])
        formatStack.translatesAutoresizingMaskIntoConstraints = false
        formatStack.orientation = .horizontal
        formatStack.alignment = .centerY
        formatStack.spacing = StudioSpacing.related

        let copyBtn = StudioButton(
            variant: .subtlePill, title: text("复制", "Copy"), icon: .copy, iconSize: 13.5, showsTitle: true,
            tip: text("复制当前所选格式到剪贴板", "Copy selected format to clipboard"),
            target: self, action: #selector(copySelectedFormat))
        copyExportBtn = copyBtn

        var rightButtons: [NSView] = [copyBtn]
        let saveBtn = StudioButton(
            variant: .primaryPill, title: text("保存…", "Save…"), icon: .download, iconSize: 13.5, showsTitle: true,
            tip: text("另存为所选格式 (↵)", "Save selected format… (↵)"),
            target: self, action: #selector(saveSelectedFormat))
        saveBtn.keyEquivalent = "\r"
        saveExportBtn = saveBtn
        rightButtons.append(saveBtn)

        let exportStack = NSStackView(views: rightButtons)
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

        let size = NSSize(width: 840, height: 600)
        window.contentView = root
        window.setContentSize(size)
        if let screen = NSScreen.screens.first(where: {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == display
        }) {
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
        label.stringValue = text("导出中…", "Exporting…")
        layout([label, button("放弃", "Discard", #selector(discard))])
        job = Task {
            do {
                switch destination {
                case .file(let url):
                    try await ClipExport.save(source: source, edit: edit, to: url, gif: gif, profile: profile)
                case .copy(let generation):
                    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(
                        "Kairo-Clipboard", isDirectory: true)
                    try await ClipClipboard.copy(
                        source: source, edit: edit, gif: gif, profile: profile, board: .general, directory: dir,
                        expectedGeneration: generation)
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
