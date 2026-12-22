import AVKit

@MainActor final class ClipEditor: NSView {
    let source: ClipSource
    private var history: ClipHistory
    var edit: ClipTimeline { history.current }
    var onChange: ((ClipTimeline) -> Void)?
    private let player = AVPlayer()
    private let chinese: Bool
    private let scrubber = ClipScrubber()
    private let summary = NSTextField(labelWithString: "")
    private let clock = NSTextField(labelWithString: "")
    private let toastLabel = NSTextField(labelWithString: "")
    private let toastPill = NSView()
    private var toastTask: Task<Void, Never>?
    private let playPause: StudioButton
    private var playing = false {
        didSet {
            playPause.title = playing ? (chinese ? "暂停" : "Pause") : (chinese ? "播放" : "Play")
            playPause.lucideIcon = playing ? .pause : .play
            playPause.toolTip = playing ? (chinese ? "暂停 (Space)" : "Pause (Space)") : (chinese ? "播放 (Space)" : "Play (Space)")
            playPause.setAccessibilityLabel(playPause.title)
        }
    }
    private let snapshot: StudioButton
    private let pinButton: StudioButton
    private let pin: FramePin?
    private var timeObserver: Any?
    private var frameJob: Task<Void, Never>?
    private let pieces = NSPopUpButton()
    private let speedSegment = NSSegmentedControl()
    private let aspect = NSPopUpButton()
    let quality = NSPopUpButton()
    var profile: GIFProfile { GIFProfile(rawValue: quality.indexOfSelectedItem) ?? .normal }
    private let remove: StudioButton
    private let back: StudioButton
    private let forward: StudioButton
    private let muteButton: StudioButton

    required init?(coder: NSCoder) { fatalError() }
    init(source: ClipSource, chinese: Bool, pin: FramePin? = nil) throws {
        self.source = source
        self.chinese = chinese
        self.pin = pin
        history = ClipHistory(source.original)
        func text(_ zh: String, _ en: String) -> String { chinese ? zh : en }

        playPause = StudioButton(
            variant: .primaryIcon, title: text("播放", "Play"), icon: .play, iconSize: 13.5,
            showsTitle: false, fixedSize: NSSize(width: 40, height: 28),
            tip: text("播放 / 暂停 (Space)", "Play / Pause (Space)"))
        playPause.iconFilled = true

        snapshot = StudioButton(
            variant: .ghostIcon, title: text("复制当前帧", "Copy Frame"), icon: .camera, iconSize: 15,
            tip: text("复制当前帧 (⌥ 点击可贴图)", "Copy current frame (⌥-click to pin)"))
        pinButton = StudioButton(
            variant: .ghostIcon, title: text("贴出当前帧", "Pin Frame"), icon: .pin, iconSize: 15,
            tip: text("贴出当前帧到桌面", "Pin current frame to desktop"))
        remove = StudioButton(
            variant: .destructiveIcon, title: text("删除所选段", "Delete Selected"), icon: .trash, iconSize: 14.5,
            tip: text("删除当前片段 (⌫)", "Delete selected segment (⌫)"))
        back = StudioButton(
            variant: .ghostIcon, title: text("撤销", "Undo"), icon: .undo, iconSize: 15,
            tip: text("撤销 (⌘Z)", "Undo (⌘Z)"))
        forward = StudioButton(
            variant: .ghostIcon, title: text("重做", "Redo"), icon: .redo, iconSize: 15,
            tip: text("重做 (⇧⌘Z)", "Redo (⇧⌘Z)"))
        muteButton = StudioButton(
            variant: .ghostIcon, title: text("静音", "Mute"), icon: .volumeOn, iconSize: 15,
            tip: text("静音 / 取消静音", "Mute / Unmute"))

        super.init(frame: CGRect(x: 0, y: 0, width: 820, height: 536))

        playPause.target = self; playPause.action = #selector(togglePlay)
        snapshot.target = self; snapshot.action = #selector(copyFrame)
        pinButton.target = self; pinButton.action = #selector(pinFrame)
        remove.target = self; remove.action = #selector(deletePart)
        back.target = self; back.action = #selector(undoEdit)
        forward.target = self; forward.action = #selector(redoEdit)
        muteButton.target = self; muteButton.action = #selector(changeMute)

        // Configure GIF quality selector (hosted in RecordingPanel's Export Dock).
        quality.controlSize = .small
        quality.font = .systemFont(ofSize: 11.5)
        quality.addItems(withTitles: GIFProfile.allCases.map { "\($0.edge) px · \($0.fps) fps" })
        quality.selectItem(at: GIFProfile.normal.rawValue)
        quality.setAccessibilityLabel(text("GIF 画质", "GIF quality"))

        // --- Section A: Compact Header Bar (Summary Pill + History Controls) ---
        let header = NSView()
        header.translatesAutoresizingMaskIntoConstraints = false

        let summaryPill = StudioChrome.pillSurface(accent: true)
        summary.translatesAutoresizingMaskIntoConstraints = false
        summary.font = .monospacedDigitSystemFont(ofSize: 11.5, weight: .medium)
        summary.textColor = .secondaryLabelColor
        summaryPill.addSubview(summary)
        NSLayoutConstraint.activate([
            summary.leadingAnchor.constraint(equalTo: summaryPill.leadingAnchor, constant: 8),
            summary.trailingAnchor.constraint(equalTo: summaryPill.trailingAnchor, constant: -8),
            summary.topAnchor.constraint(equalTo: summaryPill.topAnchor, constant: 4),
            summary.bottomAnchor.constraint(equalTo: summaryPill.bottomAnchor, constant: -4),
        ])

        let resetBtn = StudioButton(
            variant: .ghostIcon, title: text("重置", "Reset"), icon: .reset, iconSize: 15,
            tip: text("重置全部编辑", "Reset all edits"),
            target: self, action: #selector(reset))
        back.keyEquivalent = "z"
        back.keyEquivalentModifierMask = .command
        forward.keyEquivalent = "z"
        forward.keyEquivalentModifierMask = [.command, .shift]

        let historyStack = NSStackView(views: [back, forward, resetBtn])
        historyStack.translatesAutoresizingMaskIntoConstraints = false
        historyStack.orientation = .horizontal
        historyStack.spacing = StudioSpacing.inline

        header.addSubview(summaryPill)
        header.addSubview(historyStack)
        NSLayoutConstraint.activate([
            header.heightAnchor.constraint(equalToConstant: 36),
            summaryPill.leadingAnchor.constraint(equalTo: header.leadingAnchor),
            summaryPill.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            historyStack.trailingAnchor.constraint(equalTo: header.trailingAnchor),
            historyStack.centerYAnchor.constraint(equalTo: header.centerYAnchor),
        ])

        // --- Section B: Dark Studio Stage + Transport Bar ---
        let stage = NSView()
        stage.translatesAutoresizingMaskIntoConstraints = false
        stage.wantsLayer = true
        stage.layer?.cornerRadius = 10
        stage.layer?.backgroundColor = NSColor(white: 0.09, alpha: 1).cgColor
        stage.layer?.borderWidth = 1
        stage.layer?.borderColor = NSColor.white.withAlphaComponent(0.08).cgColor

        let playerFrame = NSView()
        playerFrame.translatesAutoresizingMaskIntoConstraints = false
        playerFrame.wantsLayer = true
        playerFrame.layer?.cornerRadius = 6
        playerFrame.layer?.masksToBounds = true

        let playerView = AVPlayerView()
        playerView.translatesAutoresizingMaskIntoConstraints = false
        playerView.controlsStyle = .none
        playerView.player = player
        playerFrame.addSubview(playerView)
        NSLayoutConstraint.activate([
            playerView.leadingAnchor.constraint(equalTo: playerFrame.leadingAnchor),
            playerView.trailingAnchor.constraint(equalTo: playerFrame.trailingAnchor),
            playerView.topAnchor.constraint(equalTo: playerFrame.topAnchor),
            playerView.bottomAnchor.constraint(equalTo: playerFrame.bottomAnchor),
        ])

        toastPill.translatesAutoresizingMaskIntoConstraints = false
        toastPill.wantsLayer = true
        toastPill.layer?.cornerRadius = 12
        toastPill.layer?.backgroundColor = NSColor.black.withAlphaComponent(0.82).cgColor
        toastPill.alphaValue = 0
        toastLabel.translatesAutoresizingMaskIntoConstraints = false
        toastLabel.font = .systemFont(ofSize: 11.5, weight: .medium)
        toastLabel.textColor = .white
        toastPill.addSubview(toastLabel)
        NSLayoutConstraint.activate([
            toastLabel.leadingAnchor.constraint(equalTo: toastPill.leadingAnchor, constant: 12),
            toastLabel.trailingAnchor.constraint(equalTo: toastPill.trailingAnchor, constant: -12),
            toastLabel.topAnchor.constraint(equalTo: toastPill.topAnchor, constant: 4),
            toastLabel.bottomAnchor.constraint(equalTo: toastPill.bottomAnchor, constant: -4),
        ])

        stage.addSubview(playerFrame)
        stage.addSubview(toastPill)
        NSLayoutConstraint.activate([
            stage.heightAnchor.constraint(greaterThanOrEqualToConstant: 220),
            playerFrame.leadingAnchor.constraint(equalTo: stage.leadingAnchor, constant: 12),
            playerFrame.trailingAnchor.constraint(equalTo: stage.trailingAnchor, constant: -12),
            playerFrame.topAnchor.constraint(equalTo: stage.topAnchor, constant: 12),
            playerFrame.bottomAnchor.constraint(equalTo: stage.bottomAnchor, constant: -12),
            toastPill.centerXAnchor.constraint(equalTo: stage.centerXAnchor),
            toastPill.bottomAnchor.constraint(equalTo: stage.bottomAnchor, constant: -16),
        ])

        // Transport bar below stage.
        let transportBar = NSView()
        transportBar.translatesAutoresizingMaskIntoConstraints = false

        let fromStart = StudioButton(
            variant: .ghostIcon, title: text("从头播放", "Play From Start"), icon: .skipBack, iconSize: 14.5,
            target: self, action: #selector(play))
        let previous = StudioButton(
            variant: .ghostIcon, title: text("上一帧", "Prev Frame"), icon: .stepBack, iconSize: 14.5,
            tip: text("← 上一帧，⇧← 后退一秒", "← Previous frame, ⇧← back one second"),
            target: self, action: #selector(stepBack))
        let next = StudioButton(
            variant: .ghostIcon, title: text("下一帧", "Next Frame"), icon: .stepForward, iconSize: 14.5,
            tip: text("→ 下一帧，⇧→ 前进一秒", "→ Next frame, ⇧→ forward one second"),
            target: self, action: #selector(stepForward))

        let clockPill = StudioChrome.pillSurface(accent: false)
        clock.translatesAutoresizingMaskIntoConstraints = false
        clock.font = .monospacedDigitSystemFont(ofSize: 11.5, weight: .medium)
        clock.textColor = .labelColor
        clockPill.addSubview(clock)
        NSLayoutConstraint.activate([
            clock.leadingAnchor.constraint(equalTo: clockPill.leadingAnchor, constant: 12),
            clock.trailingAnchor.constraint(equalTo: clockPill.trailingAnchor, constant: -12),
            clock.topAnchor.constraint(equalTo: clockPill.topAnchor, constant: 4),
            clock.bottomAnchor.constraint(equalTo: clockPill.bottomAnchor, constant: -4),
        ])

        let centerTransport = NSStackView(views: [fromStart, previous, playPause, next, clockPill])
        centerTransport.translatesAutoresizingMaskIntoConstraints = false
        centerTransport.orientation = .horizontal
        centerTransport.alignment = .centerY
        centerTransport.spacing = StudioSpacing.related

        muteButton.isHidden = source.sound.isEmpty

        var frameViews: [NSView] = [snapshot]
        if pin != nil { frameViews.append(pinButton) }
        let frameStack = NSStackView(views: frameViews)
        frameStack.translatesAutoresizingMaskIntoConstraints = false
        frameStack.orientation = .horizontal
        frameStack.spacing = StudioSpacing.inline

        transportBar.addSubview(muteButton)
        transportBar.addSubview(centerTransport)
        transportBar.addSubview(frameStack)
        NSLayoutConstraint.activate([
            transportBar.heightAnchor.constraint(equalToConstant: 36),
            muteButton.leadingAnchor.constraint(equalTo: transportBar.leadingAnchor),
            muteButton.centerYAnchor.constraint(equalTo: transportBar.centerYAnchor),
            centerTransport.centerXAnchor.constraint(equalTo: transportBar.centerXAnchor),
            centerTransport.centerYAnchor.constraint(equalTo: transportBar.centerYAnchor),
            frameStack.trailingAnchor.constraint(equalTo: transportBar.trailingAnchor),
            frameStack.centerYAnchor.constraint(equalTo: transportBar.centerYAnchor),
        ])

        // --- Section C: Elevated Timeline Card ---
        let card = StudioChrome.cardSurface()

        let editRow = NSView()
        editRow.translatesAutoresizingMaskIntoConstraints = false

        let setInBtn = StudioButton(
            variant: .ghostIcon, title: text("设为起点", "Set In"), icon: .setIn, iconSize: 14.5,
            tip: text("从当前播放头开始保留", "Trim start to playhead"),
            target: self, action: #selector(markIn))
        let setOutBtn = StudioButton(
            variant: .ghostIcon, title: text("设为终点", "Set Out"), icon: .setOut, iconSize: 14.5,
            tip: text("保留至当前播放头", "Trim end to playhead"),
            target: self, action: #selector(markOut))
        let splitBtn = StudioButton(
            variant: .subtlePill, title: text("分割", "Split"), icon: .scissors, iconSize: 13.5, showsTitle: true,
            tip: text("在播放头处分割 (S / ⌘B)", "Split at playhead (S / ⌘B)"),
            target: self, action: #selector(split))

        pieces.translatesAutoresizingMaskIntoConstraints = false
        pieces.controlSize = .small
        pieces.font = .monospacedDigitSystemFont(ofSize: 11, weight: .regular)
        pieces.setAccessibilityLabel(text("选择并跳到片段", "Select and seek to segment"))
        pieces.target = self
        pieces.action = #selector(jump)

        let leftEditStack = NSStackView(views: [setInBtn, setOutBtn, StudioChrome.divider(), splitBtn, remove, pieces])
        leftEditStack.translatesAutoresizingMaskIntoConstraints = false
        leftEditStack.orientation = .horizontal
        leftEditStack.alignment = .centerY
        leftEditStack.spacing = StudioSpacing.inline

        aspect.translatesAutoresizingMaskIntoConstraints = false
        aspect.controlSize = .small
        aspect.font = .systemFont(ofSize: 11.5)
        aspect.addItems(withTitles: [text("原始画幅", "Original"), "16:9", "4:3", "1:1", "9:16", text("自定义…", "Custom…")])
        aspect.setAccessibilityLabel(text("居中裁切", "Center crop"))
        aspect.target = self
        aspect.action = #selector(reframe)

        let cropBtn = StudioButton(
            variant: .ghostIcon, title: text("裁切画面", "Crop Frame"), icon: .crop, iconSize: 14.5,
            tip: text("自由裁切画面区域", "Custom crop frame"),
            target: self, action: #selector(cropFrame))

        speedSegment.translatesAutoresizingMaskIntoConstraints = false
        speedSegment.segmentCount = ClipExport.speeds.count
        speedSegment.segmentStyle = .rounded
        speedSegment.controlSize = .small
        speedSegment.trackingMode = .selectOne
        let speedLabels = ["0.25×", "0.5×", "1×", "1.5×", "2×"]
        for (i, label) in speedLabels.enumerated() {
            speedSegment.setLabel(label, forSegment: i)
            speedSegment.setWidth(i == 0 ? 44 : 36, forSegment: i)
        }
        speedSegment.setAccessibilityLabel(text("播放与导出速度", "Playback and export speed"))
        speedSegment.target = self
        speedSegment.action = #selector(changeRate)

        let rightEditStack = NSStackView(views: [aspect, cropBtn, StudioChrome.divider(), speedSegment])
        rightEditStack.translatesAutoresizingMaskIntoConstraints = false
        rightEditStack.orientation = .horizontal
        rightEditStack.alignment = .centerY
        rightEditStack.spacing = StudioSpacing.related

        editRow.addSubview(leftEditStack)
        editRow.addSubview(rightEditStack)
        NSLayoutConstraint.activate([
            editRow.heightAnchor.constraint(equalToConstant: 30),
            leftEditStack.leadingAnchor.constraint(equalTo: editRow.leadingAnchor),
            leftEditStack.centerYAnchor.constraint(equalTo: editRow.centerYAnchor),
            rightEditStack.trailingAnchor.constraint(equalTo: editRow.trailingAnchor),
            rightEditStack.centerYAnchor.constraint(equalTo: editRow.centerYAnchor),
            leftEditStack.trailingAnchor.constraint(lessThanOrEqualTo: rightEditStack.leadingAnchor, constant: -12),
        ])

        scrubber.translatesAutoresizingMaskIntoConstraints = false
        scrubber.onSeek = { [weak self] tick in self?.seek(tick) }
        scrubber.onBeginTrim = { [weak self] in self?.pause() }
        scrubber.onTrim = { [weak self] trimmed, tick in
            self?.update(at: tick) { history, _ in history.edit { $0 = trimmed } }
        }
        scrubber.toolTip = text(
            "拖动所选段两侧手柄调整出入点，Esc 取消。S 或 ⌘B 分割，⌫ 删除。",
            "Drag the segment handles to trim or restore frames. Esc cancels. S or ⌘B splits, ⌫ deletes.")

        card.addSubview(editRow)
        card.addSubview(scrubber)
        NSLayoutConstraint.activate([
            editRow.leadingAnchor.constraint(equalTo: card.leadingAnchor, constant: 12),
            editRow.trailingAnchor.constraint(equalTo: card.trailingAnchor, constant: -12),
            editRow.topAnchor.constraint(equalTo: card.topAnchor, constant: 12),
            scrubber.leadingAnchor.constraint(equalTo: card.leadingAnchor, constant: 12),
            scrubber.trailingAnchor.constraint(equalTo: card.trailingAnchor, constant: -12),
            scrubber.topAnchor.constraint(equalTo: editRow.bottomAnchor, constant: 8),
            scrubber.bottomAnchor.constraint(equalTo: card.bottomAnchor, constant: -12),
            scrubber.heightAnchor.constraint(equalToConstant: 70),
        ])

        // Assemble main vertical layout.
        addSubview(header)
        addSubview(stage)
        addSubview(transportBar)
        addSubview(card)
        NSLayoutConstraint.activate([
            header.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 16),
            header.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -16),
            header.topAnchor.constraint(equalTo: topAnchor, constant: 8),

            stage.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 16),
            stage.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -16),
            stage.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 8),

            transportBar.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 16),
            transportBar.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -16),
            transportBar.topAnchor.constraint(equalTo: stage.bottomAnchor, constant: 8),

            card.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 16),
            card.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -16),
            card.topAnchor.constraint(equalTo: transportBar.bottomAnchor, constant: 8),
            card.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -16),
        ])

        try display(history, at: 0)
        timeObserver = player.addPeriodicTimeObserver(forInterval: CMTime(value: 1, timescale: 30), queue: .main) {
            [weak self] _ in
            MainActor.assumeIsolated { self?.syncPlayback() }
        }
    }

    deinit {
        if let timeObserver { player.removeTimeObserver(timeObserver) }
        frameJob?.cancel()
        toastTask?.cancel()
    }

    override func viewWillMove(toWindow newWindow: NSWindow?) {
        if newWindow == nil { pause() }
        super.viewWillMove(toWindow: newWindow)
    }

    private func showToast(_ message: String) {
        toastTask?.cancel()
        toastLabel.stringValue = message
        guard window != nil else { return }
        NSAnimationContext.runAnimationGroup({ ctx in
            ctx.duration = 0.15
            toastPill.animator().alphaValue = 1
        }, completionHandler: nil)
        toastTask = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(1600))
            guard !Task.isCancelled, let self else { return }
            NSAnimationContext.runAnimationGroup({ ctx in
                ctx.duration = 0.25
                self.toastPill.animator().alphaValue = 0
            }, completionHandler: nil)
        }
    }

    func pause() {
        scrubber.cancelTrim()
        syncPlayback()
        player.pause()
        playing = false
        frameJob?.cancel()
        frameJob = nil
        snapshot.isEnabled = true
        pinButton.isEnabled = true
    }

    private func syncPlayback() {
        // While paused the last requested position wins over asynchronous seeks.
        guard playing else { return }
        let time = player.currentTime()
        guard time.isNumeric else { return }
        let tick = ClipTimeline.ticks(time)
        showPosition(tick)
        if tick >= edit.ticks {
            playing = false
        }
    }

    private func showPosition(_ tick: Int64) {
        let position = min(edit.ticks, max(0, tick))
        scrubber.playhead = position
        let index = edit.index(at: position)
        if pieces.indexOfSelectedItem != index { pieces.selectItem(at: index) }
        clock.stringValue = String(format: "%.3f / %.3f s", ClipTimeline.time(position).seconds, edit.seconds)
    }

    private func syncControls() {
        back.isEnabled = history.canUndo
        forward.isEnabled = history.canRedo
        remove.isEnabled = edit.parts.count > 1
        pieces.isHidden = edit.parts.count <= 1
        muteButton.lucideIcon = edit.muted ? .volumeOff : .volumeOn
        muteButton.activeTint = edit.muted ? .systemOrange : nil
        speedSegment.selectedSegment = ClipExport.speeds.firstIndex(of: edit.speed) ?? 2
        aspect.selectItem(at: edit.customCrop == nil ? edit.aspect.rawValue : ClipAspect.allCases.count)
        let crop = edit.crop(in: source.size)
        let dim = "\(Int(crop.width)) × \(Int(crop.height))"
        if abs(edit.speed - 1.0) < 0.01 {
            summary.stringValue = String(format: "%@ · %.2f s", dim, edit.seconds)
        } else {
            summary.stringValue = String(format: "%@ · %.2f s → %.2f s", dim, edit.seconds, edit.seconds / edit.speed)
        }
        onChange?(edit)
    }

    private func display(_ next: ClipHistory, at tick: Int64) throws {
        let (timeline, framing, mix) = try source.build(next.current, exporting: false)
        let item = AVPlayerItem(asset: timeline)
        item.videoComposition = framing
        item.audioMix = mix
        item.audioTimePitchAlgorithm = .timeDomain
        history = next
        scrubber.display(edit, source: source)
        player.replaceCurrentItem(with: item)
        player.defaultRate = Float(edit.speed)
        pieces.removeAllItems()
        for (i, part) in edit.parts.enumerated() {
            let start = edit.position(i)
            pieces.addItem(
                withTitle: String(
                    format: "#%d · %.2f–%.2fs", i + 1, ClipTimeline.time(start).seconds,
                    ClipTimeline.time(start + Int64(part.count)).seconds))
        }
        let position = min(edit.ticks - 1, max(0, tick))
        seek(position)
        syncControls()
    }

    private func seek(_ tick: Int64) {
        pause()
        let target = min(edit.ticks - 1, max(0, tick))
        showPosition(target)
        player.seek(to: ClipTimeline.time(target), toleranceBefore: .zero, toleranceAfter: .zero)
    }

    private func update(at target: Int64? = nil, _ change: (inout ClipHistory, Int64) -> Void) {
        pause()
        let tick = scrubber.playhead
        var next = history
        change(&next, tick)
        guard next.current != edit else {
            NSSound.beep()
            return
        }
        do { try display(next, at: target ?? tick) } catch {
            syncControls()
            NSSound.beep()
        }
    }

    @objc private func jump() {
        let index = pieces.indexOfSelectedItem
        guard edit.parts.indices.contains(index) else { return }
        seek(edit.position(index))
    }
    @objc private func play() {
        seek(0)
        togglePlay()
    }
    @objc private func togglePlay() {
        if playing {
            pause()
            return
        }
        pause()
        if scrubber.playhead >= edit.ticks { seek(0) }
        playing = true
        player.rate = Float(edit.speed)
    }
    private func step(forward: Bool, second: Bool) {
        pause()
        let position = scrubber.playhead
        let stride = Int64(ClipTimeline.scale) * (forward ? 1 : -1)
        seek(second ? position + stride : source.step(edit, at: position, forward: forward))
    }
    @objc private func stepBack() { step(forward: false, second: NSEvent.modifierFlags.contains(.shift)) }
    @objc private func stepForward() { step(forward: true, second: NSEvent.modifierFlags.contains(.shift)) }

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        let flags = event.modifierFlags.intersection([.shift, .command, .option, .control])
        if flags.isEmpty && event.keyCode == 53 && scrubber.cancelTrim() { return true }
        if (flags == .command && event.charactersIgnoringModifiers == "b")
            || (flags.isEmpty && event.charactersIgnoringModifiers == "s")
        {
            if !event.isARepeat { split() }
            return true
        }
        if flags.isEmpty || flags == .shift {
            switch event.keyCode {
            case 123, 124:
                step(forward: event.keyCode == 124, second: flags == .shift)
                return true
            case 49 where flags.isEmpty:
                if !event.isARepeat { togglePlay() }
                return true
            case 51 where flags.isEmpty:
                if !event.isARepeat && remove.isEnabled { deletePart() }
                return true
            default: break
            }
        }
        return super.performKeyEquivalent(with: event)
    }

    @objc private func pinFrame() {
        guard let pin else { return }
        pause()
        pinButton.isEnabled = false
        let tick = scrubber.playhead
        frameJob = Task { [weak self, source, edit] in
            defer { if !Task.isCancelled { self?.pinButton.isEnabled = true } }
            do {
                let frame = try await source.frame(edit, at: tick)
                try Task.checkCancellation()
                guard self != nil, frame.width <= (128 << 20) / 4 / frame.height else { throw ClipFailure.encoding }
                let (pixels, w, h) = straightRGBA(frame)
                guard let pixels else { throw ClipFailure.encoding }
                defer { free(pixels) }
                // The host copies the borrowed pixels before returning. The pin
                // survives discarding the recording and never owns the movie.
                guard pin(pixels, w, h) == 1 else { throw ClipFailure.encoding }
                self?.showToast(self?.chinese == true ? "已贴出当前帧" : "Frame pinned")
            } catch {
                if !Task.isCancelled {
                    self?.showToast(self?.chinese == true ? "贴图失败，请重试" : "Pin failed, retry")
                }
            }
        }
    }

    @objc private func copyFrame() {
        if pin != nil && NSEvent.modifierFlags.contains(.option) {
            pinFrame()
            return
        }
        pause()
        snapshot.isEnabled = false
        let tick = scrubber.playhead
        frameJob = Task { [weak self, source, edit] in
            defer { if !Task.isCancelled { self?.snapshot.isEnabled = true } }
            do {
                try await ClipClipboard.copyFrame(source: source, edit: edit, tick: tick, clipboard: .shared)
                self?.showToast(self?.chinese == true ? "已复制当前帧 PNG" : "Frame PNG copied")
            } catch {
                if !Task.isCancelled {
                    self?.showToast(self?.chinese == true ? "未复制，请重试" : "Copy failed, retry")
                }
            }
        }
    }

    @objc private func cropFrame() {
        pause()
        var full = edit
        full.aspect = .original
        let tick = scrubber.playhead
        frameJob = Task { [weak self, source] in
            do {
                let frame = try await source.frame(full, at: tick)
                guard !Task.isCancelled, let self, let window else { return }
                ClipCropView(image: frame, edit: edit).present(on: window, chinese: chinese) { [weak self] rect in
                    guard let self, rect != self.edit.crop(in: source.size) else { return }
                    self.update { h, _ in h.edit { $0.crop(to: rect, in: source.size) } }
                }
            } catch { if !Task.isCancelled { NSSound.beep() } }
        }
    }
    @objc private func undoEdit() { update { h, _ in h.undo() } }
    @objc private func redoEdit() { update { h, _ in h.redo() } }
    @objc private func reset() { update(at: 0) { h, _ in h.edit { $0 = source.original } } }
    @objc private func changeMute() { update { h, _ in h.edit { $0.muted.toggle() } } }
    @objc private func split() { update { h, t in h.edit { $0.split(at: t) } } }
    @objc private func markIn() { update(at: 0) { h, t in h.edit { $0.retain(from: t, until: $0.ticks) } } }
    @objc private func markOut() { update(at: 0) { h, t in h.edit { $0.retain(from: 0, until: t) } } }
    @objc private func deletePart() {
        let index = pieces.indexOfSelectedItem
        guard edit.parts.indices.contains(index) else { return }
        update(at: edit.position(index)) { h, _ in h.edit { $0.delete(index) } }
    }
    @objc private func reframe() {
        guard let value = ClipAspect(rawValue: aspect.indexOfSelectedItem) else {
            syncControls()
            cropFrame()
            return
        }
        update { h, _ in h.edit { $0.aspect = value } }
    }
    @objc private func changeRate() {
        let index = speedSegment.selectedSegment
        guard ClipExport.speeds.indices.contains(index) else { return }
        update { h, _ in h.edit { $0.speed = ClipExport.speeds[index] } }
    }
}
