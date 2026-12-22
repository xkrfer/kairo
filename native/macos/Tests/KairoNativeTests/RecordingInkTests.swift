import AppKit
import Testing

@testable import KairoNative

@MainActor @Test func annotationPanelSwitchesBetweenDrawingAndInteraction() throws {
    _ = NSApplication.shared
    let frame = CGRect(x: 0, y: 0, width: 320, height: 200)
    let panel = NSPanel(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    panel.isReleasedWhenClosed = false
    panel.ignoresMouseEvents = true
    defer { panel.close() }
    let ink = RecordingInk(frame: frame)
    ink.configure(chinese: true)
    panel.contentView = ink
    let tools = try #require(ink.controls.first as? NSPopUpButton)
    func select(_ title: String) {
        tools.selectItem(withTitle: title)
        _ = tools.sendAction(tools.action, to: tools.target)
    }
    func click(_ title: String) throws {
        let button = try #require(ink.controls.compactMap { $0 as? NSButton }.first { $0.title == title })
        try #require(button.isEnabled)
        _ = button.sendAction(button.action, to: button.target)
    }
    func event(_ type: NSEvent.EventType, _ x: CGFloat, _ y: CGFloat) throws -> NSEvent {
        try #require(
            NSEvent.mouseEvent(
                with: type, location: CGPoint(x: x, y: y), modifierFlags: [], timestamp: 0,
                windowNumber: panel.windowNumber, context: nil, eventNumber: 1, clickCount: 1, pressure: 1))
    }
    select("矩形")
    #expect(!panel.ignoresMouseEvents)
    ink.mouseDown(with: try event(.leftMouseDown, 40, 150))
    ink.mouseDragged(with: try event(.leftMouseDragged, 130, 90))
    ink.mouseUp(with: try event(.leftMouseUp, 180, 70))
    #expect(ink.marks.first?.points == [CGPoint(x: 40, y: 50), CGPoint(x: 180, y: 130)])
    select("步骤")
    for x in [80, 140] {
        ink.mouseDown(with: try event(.leftMouseDown, CGFloat(x), 120))
        ink.mouseUp(with: try event(.leftMouseUp, CGFloat(x), 120))
    }
    select("操作桌面")
    #expect(panel.ignoresMouseEvents && ink.marks.last?.number == 2)
    try click("清空")
    #expect(ink.marks.isEmpty)
    try click("撤销")
    try click("撤销")
    #expect(ink.marks.count == 2 && ink.marks.last?.number == 1)
    try click("重做")
    try click("重做")
    #expect(ink.marks.isEmpty)
    try click("撤销")
    select("步骤")
    let fade = try #require(ink.controls.compactMap { $0 as? NSButton }.first { $0.title == "3 秒渐隐" })
    fade.state = .on
    ink.mouseDown(with: try event(.leftMouseDown, 90, 50))
    ink.mouseUp(with: try event(.leftMouseUp, 90, 50))
    let end = try #require(ink.marks.last?.expires)
    try click("撤销")
    ink.advance(to: end + 0.01)
    let redo = try #require(ink.controls.compactMap { $0 as? NSButton }.first { $0.title == "重做" })
    #expect(!redo.isEnabled && ink.marks.count == 3)
    try click("撤销")
    #expect(ink.marks.last?.number == 1)
    fade.state = .off
    select("文字")
    let caption = try #require(ink.controls.compactMap { $0 as? NSTextField }.first)
    caption.stringValue = "  下一步 · Next  "
    ink.mouseDown(with: try event(.leftMouseDown, 40, 50))
    ink.mouseUp(with: try event(.leftMouseUp, 160, 60))
    caption.stringValue = "未放置"
    #expect(ink.marks.last?.text == "下一步 · Next" && ink.marks.last?.points == [CGPoint(x: 160, y: 140)])
    select("步骤")
    ink.mouseDown(with: try event(.leftMouseDown, 40, 100))
    ink.mouseUp(with: try event(.leftMouseUp, 140, 100))
    #expect(!caption.isEnabled && ink.marks.last?.points.count == 2 && ink.marks.last?.number == 2)
    try click("撤销")
    #expect(ink.marks.last?.tool == .text)
}

@MainActor @Test func inkUsesTransparentUnionAndDistinctStrokeStyles() throws {
    let ctx = try #require(
        CGContext(
            data: nil, width: 200, height: 160, bitsPerComponent: 8, bytesPerRow: 800,
            space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
    // Match the top-left origin of RecordingInk.isFlipped.
    ctx.translateBy(x: 0, y: 160)
    ctx.scaleBy(x: 1, y: -1)
    let graphics = NSGraphicsContext(cgContext: ctx, flipped: true)
    NSGraphicsContext.saveGraphicsState()
    defer { NSGraphicsContext.restoreGraphicsState() }
    NSGraphicsContext.current = graphics
    let pixels = try #require(ctx.data)
    func alpha(_ x: Int, _ y: Int) -> Int {
        Int(pixels.load(fromByteOffset: y * 800 + 4 * x + 3, as: UInt8.self))
    }
    let bounds = CGRect(x: 0, y: 0, width: 200, height: 160)
    let spots = [
        RecordingInk.Mark(tool: .spotlight, color: .red, number: 0, points: [CGPoint(x: 90, y: 90), CGPoint(x: 10, y: 10)]),
        RecordingInk.Mark(
            tool: .spotlight, color: .red, number: 0, points: [CGPoint(x: 40, y: 40), CGPoint(x: 120, y: 120)]),
    ]
    RecordingInk.paint(spots, in: bounds, context: ctx)
    #expect(alpha(20, 20) == 0 && alpha(60, 60) == 0 && alpha(100, 100) == 0)
    #expect((135...145).contains(alpha(150, 20)))
    ctx.clear(bounds)
    let strokes: [RecordingInk.Mark] = [
        .init(tool: .pen, color: .red, number: 0, points: [CGPoint(x: 10, y: 20), CGPoint(x: 100, y: 20)]),
        .init(tool: .marker, color: .yellow, number: 0, points: [CGPoint(x: 10, y: 40), CGPoint(x: 100, y: 40)]),
        .init(tool: .rectangle, color: .blue, number: 0, points: [CGPoint(x: 100, y: 90), CGPoint(x: 10, y: 60)]),
        .init(tool: .arrow, color: .red, number: 0, points: [CGPoint(x: 10, y: 120), CGPoint(x: 100, y: 120)]),
        .init(tool: .ellipse, color: .red, number: 0, points: [CGPoint(x: 125, y: 50), CGPoint(x: 175, y: 100)]),
        .init(tool: .step, color: .green, number: 1, points: [CGPoint(x: 150, y: 120)]),
    ]
    RecordingInk.paint(strokes, in: bounds, context: ctx)
    #expect(alpha(50, 20) == 255 && alpha(50, 25) == 0)
    #expect((98...106).contains(alpha(50, 45)))
    #expect(alpha(50, 60) == 255 && alpha(50, 70) == 0)
    #expect(alpha(100, 120) > 200 && alpha(125, 75) > 200 && alpha(150, 120) == 255)
    ctx.clear(bounds)
    var pen = strokes[0]
    pen.expires = 10
    RecordingInk.paint([pen], in: bounds, context: ctx, time: 9.7)
    #expect((125...130).contains(alpha(50, 20)))
    ctx.clear(bounds)
    let label = RecordingInk.Mark(tool: .text, color: .yellow, number: 0, points: [CGPoint(x: 199, y: 159)], text: "演示")
    let pointer = RecordingInk.Mark(
        tool: .step, color: .blue, number: 1, points: [CGPoint(x: 30, y: 80), CGPoint(x: 135, y: 80)])
    RecordingInk.paint([label, pointer], in: bounds, context: ctx)
    #expect(alpha(190, 150) > 200 && alpha(100, 80) > 200 && alpha(100, 90) == 0)
}

@Test func gifProgressBarDrawsBottomTrackAndFill() throws {
    let ctx = try #require(
        CGContext(
            data: nil, width: 100, height: 60, bitsPerComponent: 8, bytesPerRow: 400,
            space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
    ctx.setFillColor(CGColor(red: 1, green: 1, blue: 1, alpha: 1))
    ctx.fill(CGRect(x: 0, y: 0, width: 100, height: 60))
    let white = try #require(ctx.makeImage())
    let rendered = ClipExport.drawProgressBar(on: white, fraction: 0.5)
    #expect(rendered.width == 100 && rendered.height == 60)
    #expect(ClipExport.speeds.contains(0.25))
}
