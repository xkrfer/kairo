import AppKit
import ApplicationServices
import Foundation

/// Focus restore + synthetic paste helpers for clipboard history.
/// Return codes: 0 = pasted, 2 = degraded (no Accessibility trust), -1 = failed.
enum PasteAction {
    static func frontmostPID() -> Int32 {
        onMain { NSWorkspace.shared.frontmostApplication?.processIdentifier ?? 0 }
    }

    static func pasteToPID(_ pid: Int32) -> Int32 {
        guard pid != 0 else { return -1 }
        onMain {
            let running = NSRunningApplication(processIdentifier: pid)
            _ = running?.activate(options: [])
        }
        guard AXIsProcessTrusted() else { return 2 }
        // Brief pause so the target app can restore focus/key window.
        usleep(40_000)
        return sendPasteKeystroke()
    }

    static func sendPasteKeystroke() -> Int32 {
        // Wait briefly for physical modifiers (e.g. Option from Alt+V)
        // to be released so they do not combine with synthetic Cmd+V.
        let interfering: CGEventFlags = [.maskAlternate, .maskControl, .maskShift]
        let deadline = Date().addingTimeInterval(0.25)
        while Date() < deadline {
            let current = CGEventSource.flagsState(.hidSystemState)
            if current.intersection(interfering).isEmpty { break }
            usleep(10_000)
        }
        guard let source = CGEventSource(stateID: .privateState),
              let cmdDown = CGEvent(keyboardEventSource: source, virtualKey: 0x37, keyDown: true),
              let keyDown = CGEvent(keyboardEventSource: source, virtualKey: 0x09, keyDown: true),
              let keyUp = CGEvent(keyboardEventSource: source, virtualKey: 0x09, keyDown: false),
              let cmdUp = CGEvent(keyboardEventSource: source, virtualKey: 0x37, keyDown: false) else {
            return -1
        }
        cmdDown.flags = .maskCommand
        keyDown.flags = .maskCommand
        keyUp.flags = .maskCommand
        cmdUp.flags = []
        cmdDown.post(tap: .cgSessionEventTap)
        usleep(5_000)
        keyDown.post(tap: .cgSessionEventTap)
        usleep(12_000)
        keyUp.post(tap: .cgSessionEventTap)
        usleep(5_000)
        cmdUp.post(tap: .cgSessionEventTap)
        return 0
    }
}
