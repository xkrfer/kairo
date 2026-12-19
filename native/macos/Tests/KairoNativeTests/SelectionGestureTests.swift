import AppKit
import Testing
@testable import KairoNative

@MainActor struct SelectionGestureTests {
    @Test func dragSurvivesActivationOfTheClickedWindow() throws {
        _ = NSApplication.shared
        let toolbar = SelectionToolbar(chinese: false) { _, _, _ in }
        let point = NSPoint(x: 22, y: 80)
        let event = try #require(NSEvent.mouseEvent(with: .leftMouseDown, location: point,
            modifierFlags: [], timestamp: 0, windowNumber: 0, context: nil, eventNumber: 1, clickCount: 1, pressure: 1))
        toolbar.handle(event)
        toolbar.appChanged(Notification(name: NSWorkspace.didActivateApplicationNotification))
        var drag = toolbar.gesture
        let selected = drag.mouseUp(at: NSPoint(x: 160, y: 80), clickCount: 1)
        #expect(selected)
    }

    @Test func queuedMouseDownUsesThePointAtEventTime() throws {
        _ = NSApplication.shared
        let toolbar = SelectionToolbar(chinese: false) { _, _, _ in }
        let point = NSPoint(x: -8000, y: -1000)
        let event = try #require(NSEvent.mouseEvent(with: .leftMouseDown, location: point,
            modifierFlags: [], timestamp: 0, windowNumber: 0, context: nil, eventNumber: 1, clickCount: 1, pressure: 1))
        toolbar.handle(event)
        var click = toolbar.gesture
        let selected = click.mouseUp(at: point, clickCount: 1)
        #expect(!selected)
    }
}
