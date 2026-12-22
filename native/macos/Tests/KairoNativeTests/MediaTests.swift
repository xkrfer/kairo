import AVKit
import ImageIO
import Testing
import UniformTypeIdentifiers

@testable import KairoNative

@Test func regionClampsOutputWithoutExpandingSource() throws {
    let display = CGSize(width: 3000, height: 2000)
    let region = try ClipRegion(pixels: CGRect(x: 15, y: 33, width: 5001, height: 2049), display: display, scale: 2)
    #expect(region.source == CGRect(x: 7.5, y: 16.5, width: 2500.5, height: 1024.5))
    #expect(region.width <= 3840 && region.width % 2 == 0 && region.height % 2 == 0)
    #expect(throws: ClipFailure.invalidRegion) {
        try ClipRegion(pixels: CGRect(x: 600, y: 0, width: 5900, height: 100), display: display, scale: 2)
    }
    #expect(kairo_scroll_step(0, 0, 0, 0, -80) == 0)
}

@Test func silentRecordingTrimAndGIF() async throws {
    let fm = FileManager.default
    let dir = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try fm.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? fm.removeItem(at: dir) }
    let movie = dir.appendingPathComponent("original.mp4")
    let trim = dir.appendingPathComponent("trim.mp4")
    let gif = dir.appendingPathComponent("preview.gif")
    let region = try ClipRegion(
        pixels: CGRect(x: 20, y: 30, width: 320, height: 180), display: CGSize(width: 800, height: 600), scale: 1)
    let sink = try ClipWriter(url: movie, region: region)
    for i in 0..<12 {
        var buffer: CVPixelBuffer?
        try #require(CVPixelBufferCreate(nil, 320, 180, kCVPixelFormatType_32BGRA, nil, &buffer) == kCVReturnSuccess)
        let frame = try #require(buffer)
        CVPixelBufferLockBaseAddress(frame, [])
        memset(CVPixelBufferGetBaseAddress(frame), Int32(20 * i), CVPixelBufferGetBytesPerRow(frame) * 180)
        CVPixelBufferUnlockBaseAddress(frame, [])
        // The real-time writer drops frames under pressure. Feed every test
        // sample before advancing synthetic time, even on a busy runner.
        let deadline = ContinuousClock.now + .seconds(2)
        while !sink.queue.sync(execute: { sink.append(frame, at: CMTime(value: 3000 + Int64(i), timescale: 10)) }) {
            try #require(ContinuousClock.now < deadline)
            try await Task.sleep(for: .milliseconds(2))
        }
    }
    try await sink.finish(duration: 1.5)
    let original = AVURLAsset(url: movie)
    let length = try await original.load(.duration).seconds
    #expect(abs(length - 1.5) < 0.05)
    let sound = try await original.loadTracks(withMediaType: .audio)
    #expect(sound.isEmpty)
    let source = try await ClipSource(url: movie)
    try await exerciseClipControls(source)
    var edit = source.original
    edit.retain(from: 120, until: 480)
    try await ClipExport.save(source: source, edit: edit, to: trim, gif: false)
    let trimmed = try await AVURLAsset(url: trim).load(.duration).seconds
    #expect(abs(trimmed - 0.6) < 0.05)
    edit.retain(from: 30, until: 330)
    try await ClipExport.save(source: source, edit: edit, to: gif, gif: true)
    let frames = try #require(CGImageSourceCreateWithURL(gif as CFURL, nil))
    #expect(CGImageSourceGetCount(frames) == 5)
    let first = try #require(CGImageSourceCreateImageAtIndex(frames, 0, nil))
    #expect(first.width == 320 && first.height == 180)
    edit = source.original
    edit.retain(from: 120, until: 600)
    edit.speed = 2
    try await ClipExport.save(source: source, edit: edit, to: trim, gif: false)
    let fast = try await AVURLAsset(url: trim).load(.duration).seconds
    #expect(abs(fast - 0.4) < 0.05)
    edit.retain(from: 30, until: 330)
    edit.speed = 0.5
    try await ClipExport.save(source: source, edit: edit, to: gif, gif: true)
    let slow = try #require(CGImageSourceCreateWithURL(gif as CFURL, nil))
    #expect(CGImageSourceGetCount(slow) == 10)
    #expect(!ClipExport.canExportGIF(duration: 16, speed: 0.5))
    edit = source.original
    edit.split(at: 240)
    edit.split(at: 600)
    edit.delete(1)
    edit.speed = 1.5
    edit.aspect = .square
    #expect(source.step(edit, at: 0, forward: true) == 60)
    #expect(source.step(edit, at: 180, forward: true) == 240)
    #expect(source.step(edit, at: 240, forward: false) == 180)
    #expect(source.step(edit, at: 240, forward: true) == 300)
    #expect(source.step(edit, at: 500, forward: false) == 240)
    #expect(source.step(edit, at: 500, forward: true) == 500)
    try await verifyFilmstrip(source, edit)
    try await ClipExport.save(source: source, edit: edit, to: trim, gif: false)
    let cut = AVURLAsset(url: trim)
    let cutLength = try await cut.load(.duration).seconds
    #expect(abs(cutLength - 0.6) < 0.05)
    let decoder = AVAssetImageGenerator(asset: cut)
    decoder.requestedTimeToleranceAfter = .zero
    decoder.requestedTimeToleranceBefore = .zero
    let (early, _) = try await decoder.image(at: ClipTimeline.time(60))
    let (late, _) = try await decoder.image(at: ClipTimeline.time(210))
    #expect(early.width == 180 && early.height == 180)
    #expect(try grayLevel(early) < 65)
    #expect(try grayLevel(late) > 170)
    try await ClipExport.save(source: source, edit: edit, to: gif, gif: true, profile: .sharp)
    let sharp = try #require(CGImageSourceCreateWithURL(gif as CFURL, nil))
    #expect(CGImageSourceGetCount(sharp) == 9)
    let afterCut = try #require(CGImageSourceCreateImageAtIndex(sharp, 5, nil))
    #expect(afterCut.width == 180 && afterCut.height == 180)
    #expect(try grayLevel(afterCut) > 170)
    try await verifyClipClipboard(source: source, edit: edit, directory: dir.appendingPathComponent("Copies"))
    // A stationary screen can leave a single frame spanning both cuts.
    // A successful AVAssetExportSession alone doesn't guarantee a full tail.
    edit = source.original
    edit.split(at: 690)
    edit.split(at: 750)
    edit.delete(1)
    edit.aspect = .square
    try await ClipExport.save(source: source, edit: edit, to: trim, gif: false)
    let stillTail = try await AVURLAsset(url: trim).load(.duration).seconds
    #expect(abs(stillTail - 1.4) < 0.05)
    let tailDecoder = AVAssetImageGenerator(asset: AVURLAsset(url: trim))
    tailDecoder.requestedTimeToleranceBefore = .zero
    tailDecoder.requestedTimeToleranceAfter = .zero
    let (tail, _) = try await tailDecoder.image(at: ClipTimeline.time(810))
    #expect(try grayLevel(tail) > 170)
    edit.speed = 0
    await #expect(throws: ClipFailure.invalidRange) {
        try await ClipExport.save(source: source, edit: edit, to: trim, gif: false)
    }
}

@MainActor private final class ShortcutReceiver: NSObject {
    var chosen: [ClipShortcut] = []
    @objc func selectItem(_ sender: NSMenuItem) {
        if let item = ClipShortcut(rawValue: sender.tag) { chosen.append(item) }
    }
}

@MainActor @Test func finishNowCommands() throws {
    _ = NSApplication.shared
    let receiver = ShortcutReceiver()
    func popup(chinese: Bool = true) -> NSPopUpButton {
        ClipShortcut.menu(chinese: chinese, target: receiver, action: #selector(ShortcutReceiver.selectItem))
    }
    let live = popup()
    #expect(live.itemTitles == ["直接完成", "复制 MP4", "复制 GIF"])
    let menu = try #require(live.menu)
    ClipShortcut.updateGIF(live, enabled: false)
    menu.update()
    #expect(live.itemArray.dropFirst().map(\.isEnabled) == [true, false])
    ClipShortcut.updateGIF(live, enabled: true)
    for index in 1..<live.numberOfItems { menu.performActionForItem(at: index) }
    #expect(receiver.chosen == [.copyMP4, .copyGIF])
    #expect(popup(chinese: false).itemTitles == ["Finish Now", "Copy MP4", "Copy GIF"])
}

@MainActor private func verifyFilmstrip(_ source: ClipSource, _ edit: ClipTimeline) async throws {
    let strip = ClipScrubber(frame: CGRect(x: 0, y: 0, width: 728, height: 54))
    strip.display(source.original, source: source)
    strip.display(edit, source: source)
    let deadline = ContinuousClock.now + .seconds(4)
    while strip.thumbnails.contains(where: { $0 == nil }) && ContinuousClock.now < deadline {
        try await Task.sleep(for: .milliseconds(10))
    }
    let frames = strip.thumbnails.compactMap { $0 }
    try #require(frames.count == 12)
    for (i, frame) in frames.enumerated() {
        #expect(frame.width == frame.height && frame.height <= 96)
        let level = try grayLevel(frame)
        #expect(i < 5 ? level < 80 : level > 170)
    }
    var audioOnly = edit
    audioOnly.muted = true
    strip.display(audioOnly, source: source)
    #expect(strip.thumbnails.first! === frames.first!)
    strip.display(source.original, source: source)
    #expect(strip.thumbnails.allSatisfy { $0 == nil })
}

@MainActor private func verifyClipClipboard(source: ClipSource, edit: ClipTimeline, directory: URL) async throws {
    let board = NSPasteboard.withUniqueName()
    defer { board.releaseGlobally() }
    let projection = ClipboardProjection(board: board)
    let atStop = board.changeCount
    board.clearContents()
    board.setString("copied during stop", forType: .string)
    do {
        try await ClipClipboard.copy(
            source: source, edit: edit, gif: false, profile: .normal, board: board,
            directory: directory, expectedGeneration: atStop)
        Issue.record("Replaced clipboard while finalizing the recording")
    } catch ClipClipboard.Failure.changed {}
    #expect(board.string(forType: .string) == "copied during stop")
    #expect(!FileManager.default.fileExists(atPath: directory.path))
    for (tick, bright) in [(Int64(179), false), (240, true), (edit.ticks, true)] {
        try await ClipClipboard.copyFrame(source: source, edit: edit, tick: tick, clipboard: projection)
        let png = try #require(board.data(forType: .png))
        let data = try #require(CGImageSourceCreateWithData(png as CFData, nil))
        let frame = try #require(CGImageSourceCreateImageAtIndex(data, 0, nil))
        #expect(frame.width == 180 && frame.height == 180)
        #expect((try grayLevel(frame) > 160) == bright)
    }
    // This main-actor write can only run once copyFrame yields for decoding.
    let replacement = Task { @MainActor in
        board.clearContents()
        board.setString("newer copy", forType: .string)
    }
    do {
        try await ClipClipboard.copyFrame(source: source, edit: edit, tick: 240, clipboard: projection)
        Issue.record("Frame replaced a newer copy")
    } catch ClipClipboard.Failure.changed {}
    await replacement.value
    #expect(board.string(forType: .string) == "newer copy")
    let gif = NSPasteboard.PasteboardType(UTType.gif.identifier)
    for animated in [true, false] {
        try await ClipClipboard.copy(
            source: source, edit: edit, gif: animated, profile: .sharp, board: board, directory: directory)
        let path = try #require(board.string(forType: .fileURL))
        let url = try #require(URL(string: path))
        let attrs = try FileManager.default.attributesOfItem(atPath: url.path)
        #expect((attrs[.posixPermissions] as? NSNumber)?.intValue == 0o600)
        #expect(url != source.asset.url && url.pathExtension == (animated ? "gif" : "mp4"))
        if animated {
            let data = try #require(board.data(forType: gif))
            #expect(try Data(contentsOf: url) == data)
            let frames = try #require(CGImageSourceCreateWithData(data as CFData, nil))
            #expect(CGImageSourceGetCount(frames) == 9)
        } else {
            #expect(board.data(forType: gif) == nil)
            let clip = try await ClipSource(url: url)
            #expect(abs(clip.original.seconds - 0.6) < 0.05 && clip.size.width == 180)
        }
    }
    let old = board.changeCount
    var invalid = edit
    invalid.speed = 0
    await #expect(throws: ClipFailure.invalidRange) {
        try await ClipClipboard.copy(
            source: source, edit: invalid, gif: true, profile: .sharp, board: board, directory: directory)
    }
    #expect(board.changeCount == old)
    #expect(try FileManager.default.contentsOfDirectory(atPath: directory.path).count == 2)
}

@MainActor private var pinnedFrames: [Data] = []

@MainActor private func allViews(in root: NSView) -> [NSView] {
    var result: [NSView] = [root]
    for sub in root.subviews { result.append(contentsOf: allViews(in: sub)) }
    return result
}

@MainActor private func exerciseClipControls(_ source: ClipSource) async throws {
    _ = NSApplication.shared
    let editor = try ClipEditor(source: source, chinese: true) { pixels, width, height in
        guard width == 180, height == 180 else { return 0 }
        let data = Data(bytes: pixels, count: Int(width * height * 4))
        MainActor.assumeIsolated { pinnedFrames.append(data) }
        return 1
    }
    defer { pinnedFrames.removeAll() }
    defer { editor.pause() }
    editor.layoutSubtreeIfNeeded()
    let controls = allViews(in: editor)
    let menus = controls.compactMap { $0 as? NSPopUpButton }
    let crop = try #require(menus.first(where: { $0.itemTitles.contains("1:1") }))
    let rate = try #require(
        controls.compactMap { $0 as? NSSegmentedControl }.first(where: { $0.segmentCount == ClipExport.speeds.count }))
    let buttons = controls.compactMap { $0 as? NSButton }
    let undo = try #require(buttons.first(where: { $0.title == "撤销" }))
    let redo = try #require(buttons.first(where: { $0.title == "重做" }))
    #expect(!undo.isEnabled && !redo.isEnabled && editor.profile == .normal)
    crop.selectItem(withTitle: "1:1")
    _ = crop.sendAction(crop.action, to: crop.target)
    rate.selectedSegment = 3  // 1.5×
    _ = rate.sendAction(rate.action, to: rate.target)
    #expect(editor.edit.aspect == .square && editor.edit.speed == 1.5 && undo.isEnabled)
    _ = undo.sendAction(undo.action, to: undo.target)
    #expect(rate.selectedSegment == 2 && crop.title == "1:1" && redo.isEnabled)
    _ = redo.sendAction(redo.action, to: redo.target)
    #expect(editor.edit.speed == 1.5 && !redo.isEnabled)
    let bar = try #require(controls.compactMap { $0 as? ClipScrubber }.first)
    let segments = try #require(menus.first { $0.title.hasPrefix("#1") })
    func key(_ number: UInt16, _ chars: String, _ modifiers: NSEvent.ModifierFlags = []) throws {
        let event = try #require(
            NSEvent.keyEvent(
                with: .keyDown, location: .zero, modifierFlags: modifiers,
                timestamp: 0, windowNumber: 0, context: nil, characters: chars, charactersIgnoringModifiers: chars,
                isARepeat: false, keyCode: number))
        #expect(editor.performKeyEquivalent(with: event))
    }
    try key(124, "→")
    #expect(bar.playhead == 60)
    try key(124, "→", .shift)
    #expect(bar.playhead == 660)
    try key(123, "←")
    #expect(bar.playhead == 600)
    try key(11, "b", .command)
    #expect(editor.edit.parts == [0..<600, 600..<900])
    bar.scrub(to: bar.bounds.width / 3)
    #expect(bar.playhead == 300 && segments.indexOfSelectedItem == 0)
    try key(11, "b", .command)
    bar.scrub(to: bar.bounds.width / 2)
    #expect(bar.playhead == 450 && segments.indexOfSelectedItem == 1)
    try key(51, "\u{7f}")
    #expect(editor.edit.parts == [0..<300, 600..<900] && bar.playhead == 300)
    let pin = try #require(buttons.first { $0.title == "贴出当前帧" })
    _ = pin.sendAction(pin.action, to: pin.target)
    bar.scrub(to: 0)  // Cancel the pending bright frame before decoding finishes.
    _ = pin.sendAction(pin.action, to: pin.target)
    let deadline = ContinuousClock.now + .seconds(3)
    while !pin.isEnabled && ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(10)) }
    try #require(pinnedFrames.count == 1)
    #expect(pinnedFrames[0][0] < 80 && pinnedFrames[0][3] == 255)
    bar.scrub(to: bar.bounds.width / 2)
    _ = pin.sendAction(pin.action, to: pin.target)
    while !pin.isEnabled && ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(10)) }
    try #require(pinnedFrames.count == 2)
    #expect(pinnedFrames[1][0] > 170 && pinnedFrames[1][3] == 255)
    // The second part can extend into the deleted gap. Multiple moves must
    // still be calculated from the initial geometry, with only one undo step.
    let seam = bar.bounds.width / 2
    bar.begin(at: seam + 2)
    bar.move(to: seam - 30)
    bar.move(to: seam - 50)
    try key(53, "\u{1b}")
    bar.end(at: seam - 50)
    #expect(editor.edit.parts == [0..<300, 600..<900] && bar.playhead == 300)
    bar.begin(at: seam + 2)
    bar.move(to: seam - 30)
    bar.end(at: seam + 2 - bar.bounds.width / 10)
    #expect(editor.edit.parts == [0..<300, 540..<900] && bar.playhead == 300)
    _ = undo.sendAction(undo.action, to: undo.target)
    #expect(editor.edit.parts == [0..<300, 600..<900])
    bar.scrub(to: seam / 2)
    bar.begin(at: seam - 2)
    bar.end(at: seam - 2 - bar.bounds.width / 10)
    #expect(editor.edit.parts == [0..<240, 600..<900] && bar.playhead == 239)
    _ = undo.sendAction(undo.action, to: undo.target)
    #expect(editor.edit.parts == [0..<300, 600..<900])
    bar.scrub(to: bar.bounds.width + 20)
    #expect(bar.playhead == 599)
    bar.scrub(to: -18)
    #expect(bar.playhead == 0)
}

func grayLevel(_ image: CGImage) throws -> Int {
    let ctx = try #require(
        CGContext(
            data: nil, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 1,
            space: CGColorSpaceCreateDeviceGray(), bitmapInfo: CGImageAlphaInfo.none.rawValue))
    ctx.draw(image, in: CGRect(x: 0, y: 0, width: 1, height: 1))
    let bytes = try #require(ctx.data)
    return Int(bytes.load(as: UInt8.self))
}

@Test @MainActor func freeCropTracksSourcePixelsThroughExport() async throws {
    let fm = FileManager.default
    let dir = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try fm.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? fm.removeItem(at: dir) }
    let movie = dir.appendingPathComponent("source.mp4")
    let size = CGSize(width: 320, height: 180)
    let region = try ClipRegion(pixels: CGRect(origin: .zero, size: size), display: size, scale: 1)
    let writer = try ClipWriter(url: movie, region: region)
    var buffer: CVPixelBuffer?
    try #require(CVPixelBufferCreate(nil, 320, 180, kCVPixelFormatType_32BGRA, nil, &buffer) == kCVReturnSuccess)
    let frame = try #require(buffer)
    CVPixelBufferLockBaseAddress(frame, [])
    let base = try #require(CVPixelBufferGetBaseAddress(frame))
    let stride = CVPixelBufferGetBytesPerRow(frame)
    memset(base, 0, stride * 180)
    // White only in the top right; a center crop or reversed Y is dark.
    for row in 0..<90 { memset(base.advanced(by: stride * row + 160 * 4), 255, 160 * 4) }
    CVPixelBufferUnlockBaseAddress(frame, [])
    try #require(writer.queue.sync { writer.append(frame, at: .zero) })
    try await writer.finish(duration: 1)
    let source = try await ClipSource(url: movie)
    let full = try await source.frame(source.original, at: 0)
    try await exerciseCropSheet(source)
    let canvas = ClipCropView(image: full, edit: source.original)
    let scale = canvas.bounds.width / size.width
    func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: x * scale, y: y * scale) }
    canvas.begin(point(145.6, 80.5))
    canvas.drag(point(16.2, 12.3))
    #expect(canvas.selection == CGRect(x: 17, y: 13, width: 128, height: 66))
    canvas.begin(point(50, 40))
    canvas.drag(point(400, -100))
    #expect(canvas.selection == CGRect(x: 192, y: 0, width: 128, height: 66))
    canvas.begin(point(192, 66))
    canvas.drag(point(180.4, 72.3))
    #expect(canvas.selection == CGRect(x: 181, y: 0, width: 138, height: 72))
    var history = ClipHistory(source.original)
    history.edit { $0.crop(to: canvas.selection, in: size) }
    history.edit { $0.aspect = .square }
    #expect(history.current.customCrop == nil)
    history.undo()
    let edit = history.current
    #expect(edit.customCrop == canvas.selection)
    func check(_ image: CGImage) throws {
        #expect(image.width == 138 && image.height == 72)
        #expect(try grayLevel(image) > 230)
    }
    try check(try await source.frame(edit, at: 331))
    let mp4 = dir.appendingPathComponent("clip.mp4")
    let gif = dir.appendingPathComponent("clip.gif")
    try await ClipExport.save(source: source, edit: edit, to: mp4, gif: false)
    let exported = try await ClipSource(url: mp4)
    try check(try await exported.frame(exported.original, at: 330))
    try await ClipExport.save(source: source, edit: edit, to: gif, gif: true)
    let data = try #require(CGImageSourceCreateWithURL(gif as CFURL, nil))
    try check(try #require(CGImageSourceCreateImageAtIndex(data, 4, nil)))
}

@MainActor private func exerciseCropSheet(_ source: ClipSource) async throws {
    _ = NSApplication.shared
    let editor = try ClipEditor(source: source, chinese: false)
    let panel = NSPanel(
        contentRect: editor.bounds, styleMask: [.titled, .nonactivatingPanel], backing: .buffered, defer: false)
    panel.isReleasedWhenClosed = false
    panel.contentView = editor
    defer { panel.close() }
    func controls(_ root: NSView) -> [NSButton] {
        allViews(in: root).compactMap { $0 as? NSButton }
    }
    func click(_ view: NSView, _ title: String) throws {
        let button = try #require(controls(view).first { $0.title.trimmingCharacters(in: .whitespaces) == title })
        try #require(button.isEnabled)
        _ = button.sendAction(button.action, to: button.target)
    }
    for apply in [false, true] {
        try click(editor, "Crop Frame")
        let deadline = ContinuousClock.now + .seconds(3)
        while panel.attachedSheet == nil && ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(10)) }
        let sheet = try #require(panel.attachedSheet?.contentView)
        let canvas = try #require(allViews(in: sheet).compactMap { $0 as? ClipCropView }.first)
        let aspect = try #require(allViews(in: sheet).compactMap { $0 as? NSPopUpButton }.first)
        aspect.selectItem(withTitle: "1:1")
        _ = aspect.sendAction(aspect.action, to: aspect.target)
        canvas.begin(CGPoint(x: canvas.bounds.midX, y: canvas.bounds.midY))
        canvas.drag(CGPoint(x: canvas.bounds.maxX, y: canvas.bounds.midY))
        #expect(canvas.selection == CGRect(x: 140, y: 0, width: 180, height: 180))
        try click(sheet, apply ? "Apply Crop" : "Cancel")
        while panel.attachedSheet != nil && ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(10)) }
        #expect(editor.edit.customCrop == (apply ? canvas.selection : nil))
    }
    try click(editor, "Undo")
    #expect(editor.edit == source.original)
}

@Test func trimHandlesRespectNeighborsAndSource() throws {
    var edit = try ClipTimeline(duration: ClipTimeline.time(1200))
    for cut in [Int64(300), 600, 900] { edit.split(at: cut) }
    edit.delete(1)
    edit.trim(1, leading: true, delta: -900, sourceTicks: 1200)
    #expect(edit.parts == [0..<300, 300..<900, 900..<1200])
    edit.trim(1, leading: false, delta: 500, sourceTicks: 1200)
    #expect(edit.parts[1] == 300..<900)
    edit.trim(1, leading: false, delta: -1000, sourceTicks: 1200)
    #expect(edit.parts[1] == 300..<320)
    edit.trim(0, leading: true, delta: 500, sourceTicks: 1200)
    #expect(edit.parts[0] == 280..<300)
    edit.trim(0, leading: true, delta: -1000, sourceTicks: 1200)
    edit.trim(2, leading: false, delta: 1000, sourceTicks: 1200)
    #expect(edit.parts == [0..<300, 300..<320, 900..<1200])
}

@Test func editsUseGapFreePlayhead() throws {
    let original = try ClipTimeline(duration: ClipTimeline.time(3600))
    var h = ClipHistory(original)
    h.edit {
        $0.split(at: 3)
        $0.delete(0)
        $0.retain(from: 400, until: 20)
    }
    #expect(h.current == original && !h.canUndo)
    h.edit {
        $0.split(at: 600)
        $0.split(at: 1800)
    }
    h.edit { $0.delete(1) }
    h.edit { $0.split(at: 1200) }
    #expect(h.current.parts == [0..<600, 1800..<2400, 2400..<3600])
    #expect(h.current.index(at: 600) == 1)
    h.undo()
    h.undo()
    h.redo()
    #expect(h.current.parts == [0..<600, 1800..<3600])
    h.edit { $0.retain(from: 300, until: 1500) }
    #expect(!h.canRedo && h.current.parts == [300..<600, 1800..<2700])
    #expect(h.current.seconds == 2)
}

@Test func imageSourceValidatesBudgetAndAlpha() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).png")
    defer { try? FileManager.default.removeItem(at: url) }
    let ctx = try #require(
        CGContext(
            data: nil, width: 40, height: 14, bitsPerComponent: 8, bytesPerRow: 160,
            space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
    ctx.setFillColor(red: 1, green: 0, blue: 0, alpha: 0.5)
    ctx.fill(CGRect(x: 0, y: 0, width: 40, height: 14))
    let dest = try #require(CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil))
    CGImageDestinationAddImage(dest, try #require(ctx.makeImage()), nil)
    try #require(CGImageDestinationFinalize(dest))
    #expect(readImageFile(url, budget: 2239) == nil)
    var w: Int32 = 0
    var h: Int32 = 0
    let pixels = try #require(kairo_read_image_file(url.path, 2240, &w, &h))
    defer { kairo_free_buffer(pixels) }
    #expect(w == 40 && h == 14)
    #expect(pixels.load(as: UInt8.self) == 255)
    #expect(abs(Int(pixels.load(fromByteOffset: 3, as: UInt8.self)) - 128) <= 1)
}
