import AppKit
import ApplicationServices
import Testing
@testable import KairoNative

struct SelectionToolbarTests {
    private let pid: pid_t = 12345

    @Test func protectedFieldsAreRejectedBeforeReadingText() {
        for attribute in [kAXRoleAttribute, kAXSubroleAttribute, "AXContainsProtectedContent"] {
            let selection = ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
                if name == attribute {
                    if name == "AXContainsProtectedContent" { return kCFBooleanTrue }
                    return kAXSecureTextFieldSubrole as CFString
                }
                if name == kAXRoleAttribute { return kAXTextFieldRole as CFString }
                if name == kAXSelectedTextAttribute { Issue.record("Read protected text") }
                return nil
            }, writable: { true })
            #expect(selection == nil)
        }
        #expect(ToolbarSelection.read(pid: getpid(), forTranslation: true) == nil)
    }

    private func selection(_ text: String, at location: Int? = nil) -> ToolbarSelection? {
        ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
            switch name {
            case kAXRoleAttribute: return kAXTextAreaRole as CFString
            case kAXSelectedTextAttribute: return text as CFString
            case kAXSelectedTextRangeAttribute:
                guard let location else { return nil }
                var range = CFRange(location: location, length: text.utf16.count)
                return AXValueCreate(.cfRange, &range)
            default: return nil
            }
        }, writable: { true })
    }

    @Test func rejectsUnsafeTextAndPreservesSelectedWhitespace() {
        for text in ["", " \n\t", "one\0two", String(repeating: "x", count: 16_385)] {
            #expect(selection(text) == nil)
            #expect(selection(text, at: 0) == nil)
        }
        #expect(selection(" 你好 👋 ")?.text == " 你好 👋 ")
    }

    @Test func readsRangeOnlyAndBrowserMarkerSelectionsWithoutReplacement() throws {
        let element = AXUIElementCreateApplication(pid)
        let sample = "Kairo test"
        let markerRange = AXTextMarkerRangeCreateWithBytes(nil, [4], 1, [14], 1)
        for marker in [false, true] {
            var range = CFRange(location: 4, length: marker ? 0 : sample.utf16.count)
            let raw = try #require(AXValueCreate(.cfRange, &range))
            let result = ToolbarSelection.read(pid: pid, element: element, attribute: { name in
                switch name {
                case kAXRoleAttribute: return (marker ? "AXWebArea" : kAXTextAreaRole) as CFString
                case kAXSelectedTextRangeAttribute: return raw
                case kAXSelectedTextAttribute where marker: return "" as CFString
                case "AXSelectedTextMarkerRange" where marker: return markerRange
                default: return nil
                }
            }, parameterized: { name, parameter in
                switch name {
                case kAXStringForRangeParameterizedAttribute where !marker:
                    #expect(CFEqual(parameter, raw))
                    return sample as CFString
                case "AXLengthForTextMarkerRange" where marker:
                    #expect(CFEqual(parameter, markerRange))
                    return NSNumber(value: sample.utf16.count)
                case "AXStringForTextMarkerRange" where marker:
                    #expect(CFEqual(parameter, markerRange))
                    return sample as CFString
                default:
                    Issue.record("Unexpected request for \(name)")
                    return nil
                }
            }, writable: { true })
            #expect(result?.text == sample, "Missing \(marker ? "browser marker" : "range-only") selection")
            #expect(result?.editable != true)
            #expect(result?.saveForTranslation() == 0)
        }
    }

    @Test func directTextWithAnUnusableRangeRemainsReadOnly() throws {
        for value in [CFRange(location: 4, length: 0), CFRange(location: -1, length: 4)] {
            var range = value
            let raw = try #require(AXValueCreate(.cfRange, &range))
            let result = ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
                switch name {
                case kAXRoleAttribute: return "AXWebArea" as CFString
                case kAXSelectedTextRangeAttribute: return raw
                case kAXSelectedTextAttribute: return "word" as CFString
                default: return nil
                }
            }, writable: { true })
            #expect(result?.text == "word")
            #expect(result?.editable == false)
        }
    }

    @Test func secureAndOversizedSelectionsSkipFallbackReads() throws {
        for blocked in [kAXSubroleAttribute, "AXContainsProtectedContent", kAXSelectedTextRangeAttribute] {
            var range = CFRange(location: 0, length: blocked == kAXSelectedTextRangeAttribute ? 16_385 : 4)
            let raw = try #require(AXValueCreate(.cfRange, &range))
            let result = ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
                switch name {
                case kAXRoleAttribute: return kAXTextFieldRole as CFString
                case kAXSubroleAttribute where blocked == name: return kAXSecureTextFieldSubrole as CFString
                case "AXContainsProtectedContent" where blocked == name: return kCFBooleanTrue
                case kAXSelectedTextRangeAttribute: return raw
                case kAXSelectedTextAttribute, "AXSelectedTextMarkerRange": Issue.record("Read blocked selection")
                default: break
                }
                return nil
            }, parameterized: { name, _ in
                Issue.record("Requested \(name) for blocked selection")
                return nil
            }, writable: { true })
            #expect(result == nil)
        }
    }

    @Test func rejectsInvalidMarkerLengthsBeforeRequestingText() {
        let lengths: [CFTypeRef] = [0, -1, 16_385, 1.5, true, "4"] as [AnyObject]
        for length in lengths {
            let result = ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
                switch name {
                case kAXRoleAttribute: return "AXWebArea" as CFString
                case "AXSelectedTextMarkerRange": return AXTextMarkerRangeCreateWithBytes(nil, [0], 1, [4], 1)
                default: return nil
                }
            }, parameterized: { name, _ in
                if name == "AXLengthForTextMarkerRange" { return length }
                Issue.record("Read marker text with invalid length \(length)")
                return "word" as CFString
            }, writable: { true })
            #expect(result == nil)
        }
    }

    @Test func validatesMarkerTextWhenLengthIsUnsupported() {
        for text in ["word", " \n", "a\0b", String(repeating: "👋", count: 8_193)] {
            let result = ToolbarSelection.read(pid: pid, element: AXUIElementCreateApplication(pid), attribute: { name in
                switch name {
                case kAXRoleAttribute: return "AXWebArea" as CFString
                case "AXSelectedTextMarkerRange": return AXTextMarkerRangeCreateWithBytes(nil, [0], 1, [4], 1)
                default: return nil
                }
            }, parameterized: { name, _ in
                name == "AXStringForTextMarkerRange" ? text as CFString : nil
            }, writable: { true })
            #expect(result?.text == (text == "word" ? "word" : nil))
        }
    }

    @Test func onlyDragAndDoubleClickTriggerARead() {
        var gesture = ToolbarGesture()
        let end = NSPoint(x: 50, y: 50)
        var results = [gesture.mouseUp(at: end, clickCount: 2)]
        gesture.mouseDown(at: end)
        results.append(gesture.mouseUp(at: NSPoint(x: 51, y: 51), clickCount: 1))
        gesture.mouseDown(at: end)
        results.append(gesture.mouseUp(at: end, clickCount: 2))
        gesture.mouseDown(at: .zero)
        results.append(gesture.mouseUp(at: end, clickCount: 1))
        results.append(gesture.mouseUp(at: .zero, clickCount: 1))
        #expect(results == [false, false, true, true, false])
    }

    @Test func changedSelectionSuppressesAllActions() throws {
        let shown = try #require(selection("word", at: 2))
        let other = ToolbarSelection(pid: pid, element: AXUIElementCreateApplication(pid + 1), text: shown.text,
                                     range: shown.range, editable: true)
        for current in [nil, other, selection("word", at: 20), selection("else", at: 2)] {
            for action in ToolbarAction.allCases where action != .stop {
                _ = action.dispatch(shown: shown, current: current) { _, _, _ in Issue.record("Sent stale selection") }
            }
        }
    }

    @MainActor @Test func localizedPanelSendsOnlyRevalidatedActions() throws {
        _ = NSApplication.shared
        let area = NSRect(x: -1200, y: 0, width: 1200, height: 800)
        let text = " 你好 👋 "
        let shown = try #require(selection(text, at: 4))
        let refreshed = try #require(selection(text, at: 4))
        for chinese in [false, true] {
            var calls: [(Int32, String?, UInt64)] = []
            let point = chinese ? NSPoint(x: -1, y: 799) : NSPoint(x: -1199, y: 1)
            let panel = ToolbarPanel(chinese: chinese, near: point, in: area) { action in
                _ = action.dispatch(shown: shown, current: refreshed) { code, value, id in
                    calls.append((code, value.map { String(cString: $0) }, id))
                }
            }
            defer { panel.close() }
            #expect(panel.styleMask.contains(.nonactivatingPanel))
            #expect(!panel.canBecomeKey && !panel.canBecomeMain)
            #expect(area.contains(panel.frame))
            #expect(!panel.frame.contains(point))
            let view = try #require(panel.contentView)
            let buttons = view.subviews.compactMap { $0 as? NSButton }
            #expect(!panel.hasShadow && panel.frame.width <= 120 && panel.frame.height <= 32)
            let names = chinese ? ["拷贝", "翻译", "使用 Google 搜索", "朗读所选文本"] : ["Copy", "Translate", "Search Google", "Read Aloud"]
            #expect(buttons.compactMap { $0.accessibilityLabel() } == names)
            #expect(buttons.compactMap(\.toolTip) == names)
            for button in buttons {
                #expect(view.bounds.contains(button.frame))
                #expect(button.image != nil && !button.isBordered)
                #expect(button.title.isEmpty && button.imagePosition == .imageOnly)
                #expect(button.frame.width >= 24 && button.frame.height >= 24)
                #expect(button.acceptsFirstMouse(for: nil))
                let frame = button.frame
                _ = button.accessibilityPerformPress()
                #expect(button.frame == frame)
            }
            let stop = try #require(buttons.last)
            panel.updatePlayback(token: 1, state: .begin)
            panel.updatePlayback(token: 1, state: .playing)
            #expect(stop.toolTip == (chinese ? "停止朗读" : "Stop Speaking"))
            #expect(stop.accessibilityLabel() == (chinese ? "停止朗读" : "Stop Speaking"))
            _ = stop.accessibilityPerformPress()
            #expect(calls.map(\.0) == [1, 2, 3, 4, 5])
            #expect(calls.map(\.1) == [text, text, text, text, nil])
            #expect(calls.filter { $0.2 != 0 }.map(\.0) == [2])
        }
        let readOnly = try #require(selection(text))
        var token: UInt64?
        _ = ToolbarAction.translate.dispatch(shown: readOnly, current: readOnly) { _, _, id in token = id }
        #expect(token == 0)
    }

    @MainActor @Test func speechFollowsPlaybackWithoutMovingButtons() throws {
        _ = NSApplication.shared
        var actions: [ToolbarAction] = []
        let panel = ToolbarPanel(chinese: true, near: .zero, in: NSRect(x: 0, y: 0, width: 800, height: 600)) { actions.append($0) }
        defer { panel.close() }
        let button = try #require(panel.contentView?.subviews.compactMap { $0 as? NSButton }.last)
        let frame = button.frame
        func hasWave() -> Bool { button.subviews.contains { $0 is PlaybackWaveform } }
        button.performClick(nil)
        #expect(!hasWave())
        panel.updatePlayback(token: 1, state: .begin)
        #expect(!hasWave() && button.toolTip == "停止朗读")
        panel.updatePlayback(token: 1, state: .playing)
        #expect(hasWave() && button.image == nil)
        panel.updatePlayback(token: 1, state: .preparing)
        #expect(!hasWave() && button.image != nil)
        panel.updatePlayback(token: 2, state: .begin)
        panel.updatePlayback(token: 2, state: .playing)
        panel.updatePlayback(token: 1, state: .idle)
        #expect(hasWave() && button.frame == frame)
        button.performClick(nil)
        #expect(actions == [.readAloud, .stop])
        panel.updatePlayback(token: 2, state: .idle)
        panel.updatePlayback(token: 2, state: .playing)
        #expect(!hasWave() && button.toolTip == "朗读所选文本" && button.image != nil)
        #expect(button.frame == frame)
    }

    @MainActor @Test func toolbarRendersHoverPressAndSpeakingStates() throws {
        _ = NSApplication.shared
        let directory = ProcessInfo.processInfo.environment["KAIRO_TOOLBAR_PNG_DIR"].map { URL(fileURLWithPath: $0, isDirectory: true) }
        if let directory { try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true) }
        for dark in [false, true] {
            let panel = ToolbarPanel(chinese: true, near: .zero, in: NSRect(x: 0, y: 0, width: 800, height: 600)) { _ in }
            defer { panel.close() }
            panel.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
            let view = try #require(panel.contentView)
            let buttons = view.subviews.compactMap { $0 as? NSButton }
            func render(_ state: String) throws -> Data {
                panel.displayIfNeeded()
                view.layoutSubtreeIfNeeded()
                view.displayIfNeeded()
                let size = view.bounds.size
                let rep = try #require(NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size.width * 2),
                    pixelsHigh: Int(size.height * 2), bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true,
                    isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0))
                rep.size = size
                let context = try #require(NSGraphicsContext(bitmapImageRep: rep))
                let layer = try #require(view.layer)
                NSGraphicsContext.saveGraphicsState()
                NSGraphicsContext.current = context
                layer.render(in: context.cgContext)
                NSGraphicsContext.restoreGraphicsState()
                let png = try #require(rep.representation(using: .png, properties: [:]))
                if let directory {
                    try png.write(to: directory.appendingPathComponent("toolbar-\(dark ? "dark" : "light")-\(state).png"))
                }
                return png
            }
            let normal = try render("normal")
            let translate = try #require(buttons.first { $0.accessibilityLabel() == "翻译" })
            let event = try #require(NSEvent.enterExitEvent(with: .mouseEntered, location: .zero, modifierFlags: [],
                timestamp: 0, windowNumber: panel.windowNumber, context: nil, eventNumber: 0, trackingNumber: 0, userData: nil))
            translate.mouseEntered(with: event)
            let hovered = try render("hovered")
            translate.highlight(true)
            let pressed = try render("pressed")
            translate.highlight(false)
            translate.mouseExited(with: event)
            buttons.last?.performClick(nil)
            panel.updatePlayback(token: 4, state: .begin)
            let preparing = try render("preparing")
            panel.updatePlayback(token: 4, state: .playing)
            let speaking = try render("speaking")
            #expect(Set([normal, hovered, pressed, preparing, speaking]).count == 5)
            panel.updatePlayback(token: 4, state: .idle)
            let finished = try render("finished")
            #expect(finished == normal)
        }
    }
}
