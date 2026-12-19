import AppKit
import Testing
@testable import KairoNative

@MainActor struct CaptionPanelTests {
    private let suite = "Kairo.CaptionTests.\(UUID().uuidString)"

    private func state(mode: String = "both", reverse: Bool = false, locked: Bool = false,
                       paused: Bool = false, chinese: Bool = false, status: String = "",
                       original: String = "Good morning", translation: String = "早上好") throws -> CaptionState {
        let data = try JSONSerialization.data(withJSONObject: [
            "visible": true, "locked": locked, "paused": paused, "chinese": chinese,
            "original": original, "translation": translation, "status": status,
            "style": ["mode": mode, "originalSize": 20, "translationSize": 26,
                      "originalColor": "#FFFFFF", "translationColor": "#FFEBAD", "backgroundColor": "#060C14",
                      "opacity": 64, "reverse": reverse, "outline": true, "bold": true],
        ])
        return try JSONDecoder().decode(CaptionState.self, from: data)
    }

    private func labels(_ view: NSView) -> [NSTextField] {
        view.subviews.flatMap(\.subviews).compactMap { $0 as? NSTextField }
            .filter { !$0.isHidden }.sorted { $0.frame.minY > $1.frame.minY }
    }

    @Test func bilingualStyleAndStatus() throws {
        _ = NSApplication.shared
        let defaults = try #require(UserDefaults(suiteName: suite))
        let panel = CaptionView.panel(try state(), defaults: defaults) { _ in }
        defer { panel.close() }
        let view = try #require(panel.contentView as? CaptionView)
        #expect(!panel.canBecomeKey && !panel.canBecomeMain && !panel.hidesOnDeactivate)
        #expect(panel.styleMask.contains(.nonactivatingPanel))
        #expect(panel.collectionBehavior.contains([.canJoinAllSpaces, .fullScreenAuxiliary]))
        #expect(labels(view).map(\.stringValue) == ["Good morning", "早上好"])
        let bilingual = panel.frame
        view.update(try state(reverse: true, paused: true, status: "Paused")) { _ in }
        #expect(labels(view).map(\.stringValue) == ["早上好", "Good morning", "Paused"])
        let translated = try #require(labels(view).first)
        let attrs = translated.attributedStringValue.attributes(at: 0, effectiveRange: nil)
        let font = try #require(attrs[.font] as? NSFont)
        #expect(font.pointSize == 26 && font.fontDescriptor.symbolicTraits.contains(.bold))
        let color = try #require((attrs[.foregroundColor] as? NSColor)?.usingColorSpace(.sRGB))
        #expect(abs(color.blueComponent - 173.0 / 255) < 0.001)
        #expect((attrs[.strokeWidth] as? NSNumber)?.doubleValue ?? 0 < 0)
        let alpha = try #require(translated.superview?.layer?.backgroundColor?.alpha)
        #expect(abs(alpha - 0.64) < 0.001)
        view.update(try state(mode: "translation")) { _ in }
        #expect(labels(view).map(\.stringValue) == ["早上好"])
        #expect(panel.frame.height < bilingual.height && panel.frame.minY == bilingual.minY)
        view.update(try state(mode: "original")) { _ in }
        #expect(labels(view).map(\.stringValue) == ["Good morning"])
        view.update(try state(status: "Connecting…", original: "", translation: "")) { _ in }
        #expect(labels(view).map(\.stringValue) == ["Connecting…"])
    }

    @Test func hoverActionsAndLock() throws {
        _ = NSApplication.shared
        var actions: [Int32] = []
        let defaults = try #require(UserDefaults(suiteName: suite))
        let panel = CaptionView.panel(try state(), defaults: defaults) { actions.append($0) }
        defer { panel.close() }
        let view = try #require(panel.contentView as? CaptionView)
        let buttons = view.subviews.flatMap(\.subviews).compactMap { $0 as? NSButton }
        let event = try #require(NSEvent.enterExitEvent(with: .mouseEntered, location: .zero, modifierFlags: [], timestamp: 0,
                                                        windowNumber: panel.windowNumber, context: nil, eventNumber: 1,
                                                        trackingNumber: 0, userData: nil))
        #expect(buttons.allSatisfy { $0.isHiddenOrHasHiddenAncestor })
        view.mouseEntered(with: event)
        let titles = ["Pause Captions", "Stop Captions", "Lock and Pass Clicks Through", "Cycle Caption Mode",
                      "Smaller Text", "Larger Text", "Swap Lines", "Caption Settings"]
        for title in titles {
            let button = try #require(buttons.first { $0.toolTip == title })
            #expect(!button.isHiddenOrHasHiddenAncestor && button.image != nil)
            let center = button.convert(CGPoint(x: button.bounds.midX, y: button.bounds.midY), to: view)
            #expect(view.hitTest(center) === button)
            _ = button.sendAction(button.action, to: button.target)
        }
        #expect(actions == [1, 2, 3, 4, 5, 6, 7, 8])
        #expect(!panel.ignoresMouseEvents)
        view.update(try state(locked: true)) { actions.append($0) }
        view.mouseEntered(with: event)
        #expect(panel.ignoresMouseEvents && view.hitTest(.zero) == nil)
        #expect(buttons.allSatisfy { $0.isHiddenOrHasHiddenAncestor })
        view.update(try state(paused: true, chinese: true)) { actions.append($0 + 10) }
        #expect(!panel.ignoresMouseEvents)
        view.mouseEntered(with: event)
        let resume = try #require(buttons.first { $0.toolTip == "继续字幕" })
        _ = resume.sendAction(resume.action, to: resume.target)
        #expect(actions.last == 11)
        view.mouseExited(with: event)
        #expect(buttons.allSatisfy { $0.isHiddenOrHasHiddenAncestor })
    }

    @Test func dragResizeRestoreAndWrap() throws {
        _ = NSApplication.shared
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let panel = CaptionView.panel(try state(), defaults: defaults) { _ in }
        defer { panel.close() }
        let view = try #require(panel.contentView as? CaptionView)
        let start = panel.frame
        let area = try #require(panel.screen?.visibleFrame)
        func drag(x: CGFloat, dx: CGFloat, dy: CGFloat) throws {
            let y = panel.frame.height / 2
            func event(_ type: NSEvent.EventType, _ x: CGFloat, _ y: CGFloat) throws -> NSEvent {
                try #require(NSEvent.mouseEvent(with: type, location: CGPoint(x: x, y: y), modifierFlags: [], timestamp: 0,
                                                windowNumber: panel.windowNumber, context: nil, eventNumber: 1, clickCount: 1, pressure: 1))
            }
            view.mouseDown(with: try event(.leftMouseDown, x, y))
            view.mouseDragged(with: try event(.leftMouseDragged, x + dx, y + dy))
            view.mouseUp(with: try event(.leftMouseUp, 20, 20))
        }
        try drag(x: start.width / 2, dx: 30, dy: 20)
        #expect(panel.frame == start.offsetBy(dx: 30, dy: 20))
        try drag(x: 2, dx: 40, dy: 0)
        #expect(panel.frame.minX == start.minX + 70 && panel.frame.width == start.width - 40)
        try drag(x: panel.frame.width - 2, dx: -30, dy: 0)
        let saved = panel.frame
        #expect(saved.width == start.width - 70 && saved.minX == start.minX + 70)
        let restored = CaptionView.panel(try state(), defaults: defaults) { _ in }
        defer { restored.close() }
        #expect(restored.frame == saved)
        view.position(.top)
        let top = panel.frame
        #expect(top.midY > area.midY && abs(top.midX - area.midX) <= 0.5 && top.width == saved.width)
        view.update(try state(original: String(repeating: "many words ", count: 500) + "newest",
                              translation: String(repeating: "很长的句子", count: 500) + "结束👩🏽‍💻")) { _ in }
        #expect(panel.frame.maxY == top.maxY && panel.frame.height > top.height)
        #expect(panel.frame.height <= area.height * 0.55 && area.contains(panel.frame))
        #expect(labels(view).first?.stringValue.hasSuffix("newest") == true)
        #expect(labels(view).last?.stringValue.hasSuffix("结束👩🏽‍💻") == true)
        view.position(.bottom)
        #expect(panel.frame.minY == start.minY && panel.frame.width == saved.width)
        view.update(try state()) { _ in }
        view.position(.reset)
        #expect(panel.frame == start)
    }

    @Test func screenChangesPreserveRelativePlacementAndClamp() {
        var placement = CaptionPlacement()
        placement.move(to: CGRect(x: -1300, y: 220, width: 800, height: 80),
                       in: CGRect(x: -1600, y: 20, width: 1600, height: 1000))
        let next = CGRect(x: 100, y: -800, width: 800, height: 600)
        #expect(placement.frame(in: next, height: 120) == CGRect(x: 250, y: -680, width: 400, height: 120))
        placement.move(to: CGRect(x: -240, y: -100, width: 1900, height: 900), in: next)
        #expect(next.contains(placement.frame(in: next, height: 900)))
        let small = CGRect(x: 10, y: 10, width: 300, height: 240)
        #expect(small.contains(placement.frame(in: small, height: 200)))
    }
}
