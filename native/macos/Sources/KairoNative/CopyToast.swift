import AppKit

// Only accessed on the main queue. A new confirmation replaces the previous one.
private var copyToast: NSPanel?
private var copyToastDismiss: DispatchWorkItem?

@_cdecl("kairo_show_copy_toast")
public func kairo_show_copy_toast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?) {
    showToast(displayID, message, warning: false)
}

@_cdecl("kairo_show_warning_toast")
public func kairo_show_warning_toast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?) {
    showToast(displayID, message, warning: true)
}

private func showToast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?, warning: Bool) {
    guard let message, let text = String(validatingUTF8: message), !text.isEmpty else { return }
    DispatchQueue.main.async {
        let display = NSScreen.screens.first {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == displayID
        }
        guard let screen = display ?? NSScreen.main else { return }
        copyToastDismiss?.cancel()
        if let old = copyToast {
            old.orderOut(nil)
        }

        let label = NSTextField(labelWithString: text)
        label.font = .systemFont(ofSize: 13, weight: .medium)
        label.textColor = .labelColor
        label.setAccessibilityRole(.staticText)
        label.setAccessibilityLabel(text)
        label.sizeToFit()
        let symbol = warning ? "exclamationmark.triangle.fill" : "checkmark.circle.fill"
        let icon = NSImageView(image: NSImage(systemSymbolName: symbol, accessibilityDescription: text) ?? NSImage())
        icon.contentTintColor = warning ? .systemOrange : .systemGreen
        icon.setAccessibilityRole(.image)
        icon.setAccessibilityLabel(warning ? "Warning" : "Completed")
        icon.frame = NSRect(x: 15, y: 11, width: 16, height: 16)
        label.setFrameOrigin(NSPoint(x: 38, y: floor((38 - label.frame.height) / 2)))

        let width = ceil(label.frame.maxX) + 16
        let area = screen.visibleFrame
        let height: CGFloat = 38
        let frame = NSRect(x: round(area.midX - width / 2), y: area.maxY - 12 - height, width: width, height: height)
        let panel = NSPanel(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.ignoresMouseEvents = true
        panel.hidesOnDeactivate = false
        panel.level = .statusBar
        panel.collectionBehavior = [.transient, .ignoresCycle, .fullScreenAuxiliary]
        panel.animationBehavior = .none
        panel.setAccessibilityRole(.group)
        panel.setAccessibilityLabel(text)

        let background = NSVisualEffectView(frame: NSRect(origin: .zero, size: frame.size))
        background.material = .popover
        background.state = .active
        background.wantsLayer = true
        background.setAccessibilityRole(.group)
        background.setAccessibilityLabel(text)
        background.layer?.cornerRadius = 19
        background.layer?.masksToBounds = true
        background.layer?.borderWidth = 1
        background.layer?.borderColor = NSColor.separatorColor.withAlphaComponent(0.45).cgColor
        let gradient = CAGradientLayer()
        gradient.frame = background.bounds
        gradient.colors = [
            NSColor.controlBackgroundColor.withAlphaComponent(0.98).cgColor,
            NSColor.windowBackgroundColor.withAlphaComponent(0.96).cgColor,
        ]
        gradient.startPoint = CGPoint(x: 0.5, y: 1)
        gradient.endPoint = CGPoint(x: 0.5, y: 0)
        background.layer?.insertSublayer(gradient, at: 0)
        background.addSubview(icon)
        background.addSubview(label)
        panel.contentView = background
        copyToast = panel
        panel.alphaValue = 0
        panel.setFrame(frame.offsetBy(dx: 0, dy: 8), display: false)
        panel.orderFrontRegardless()
        NSAnimationContext.runAnimationGroup { context in
            context.duration = 0.24
            context.timingFunction = CAMediaTimingFunction(name: .easeOut)
            panel.animator().alphaValue = 1
            panel.animator().setFrame(frame, display: true)
        }
        NSAccessibility.post(element: label, notification: .created)

        let dismiss = DispatchWorkItem { [weak panel] in
            guard let panel, copyToast === panel else { return }
            NSAnimationContext.runAnimationGroup({ context in
                context.duration = 0.22
                context.timingFunction = CAMediaTimingFunction(name: .easeIn)
                panel.animator().alphaValue = 0
                panel.animator().setFrame(panel.frame.offsetBy(dx: 0, dy: 6), display: true)
            }, completionHandler: {
                panel.orderOut(nil)
                if copyToast === panel {
                    copyToast = nil
                }
            })
        }
        copyToastDismiss = dismiss
        DispatchQueue.main.asyncAfter(deadline: .now() + 3, execute: dismiss)
    }
}

// ScreenCaptureKit can include a previous confirmation on rapid captures.
@MainActor func copyToastWindowID() -> CGWindowID? {
    guard let panel = copyToast else { return nil }
    return CGWindowID(panel.windowNumber)
}
