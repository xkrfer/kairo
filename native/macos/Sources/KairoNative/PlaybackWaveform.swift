import AppKit
import QuartzCore

@MainActor final class PlaybackWaveform: NSView {
    private let bars: [(layer: CALayer, heights: [CGFloat], duration: TimeInterval)] = [
        (CALayer(), [4, 7, 3, 6, 4], 0.94),
        (CALayer(), [8, 4, 10, 5, 8], 1.12),
        (CALayer(), [12, 6, 10, 5, 12], 1.02),
        (CALayer(), [7, 10, 4, 9, 7], 0.88),
        (CALayer(), [4, 3, 7, 3, 4], 1.18),
    ]

    override init(frame: NSRect) {
        super.init(frame: frame)
        setAccessibilityElement(false)
        wantsLayer = true
        for (index, bar) in bars.enumerated() {
            bar.layer.bounds.size = CGSize(width: 2, height: bar.heights[0])
            bar.layer.position = CGPoint(x: bounds.midX + CGFloat(index - 2) * 3, y: bounds.midY)
            bar.layer.cornerRadius = 1
            layer?.addSublayer(bar.layer)
        }
        updateColor()
    }

    required init?(coder: NSCoder) { nil }

    override func hitTest(_ point: NSPoint) -> NSView? { nil }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        updateColor()
    }

    private func updateColor() {
        effectiveAppearance.performAsCurrentDrawingAppearance {
            let color = NSColor.secondaryLabelColor.cgColor
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            for bar in bars { bar.layer.backgroundColor = color }
            CATransaction.commit()
        }
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        let center = NSWorkspace.shared.notificationCenter
        let name = NSWorkspace.accessibilityDisplayOptionsDidChangeNotification
        center.removeObserver(self, name: name, object: nil)
        if window != nil {
            center.addObserver(self, selector: #selector(updateMotion), name: name, object: nil)
        }
        updateMotion()
    }

    @objc private func updateMotion() {
        let animate = window != nil && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion
        for bar in bars {
            guard animate else {
                bar.layer.removeAnimation(forKey: "playback")
                continue
            }
            let animation = CAKeyframeAnimation(keyPath: "bounds.size.height")
            animation.values = bar.heights
            animation.duration = bar.duration
            animation.timingFunctions = Array(repeating: CAMediaTimingFunction(name: .easeInEaseOut),
                                              count: bar.heights.count - 1)
            animation.repeatCount = .infinity
            bar.layer.add(animation, forKey: "playback")
        }
    }
}
