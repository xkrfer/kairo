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
            let titles = chinese ? ["拷贝", "翻译", "谷歌搜索", "朗读"] : ["Copy", "Translate", "Search Google", "Read Aloud"]
            #expect(buttons.map(\.title) == titles)
            for button in buttons {
                #expect(view.bounds.contains(button.frame))
                #expect(button.acceptsFirstMouse(for: nil))
                _ = button.sendAction(button.action, to: button.target)
            }
            let stop = try #require(buttons.last)
            #expect(stop.title == (chinese ? "停止" : "Stop"))
            _ = stop.sendAction(stop.action, to: stop.target)
            #expect(calls.map(\.0) == [1, 2, 3, 4, 5])
            #expect(calls.map(\.1) == [text, text, text, text, nil])
            #expect(calls.filter { $0.2 != 0 }.map(\.0) == [2])
        }
        let readOnly = try #require(selection(text))
        var token: UInt64?
        _ = ToolbarAction.translate.dispatch(shown: readOnly, current: readOnly) { _, _, id in token = id }
        #expect(token == 0)
    }
}
