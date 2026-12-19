import AppKit
import QuartzCore
import Testing
@testable import KairoNative

@MainActor struct PlaybackWaveformTests {
    private let frame = NSRect(x: 6, y: 5, width: 16, height: 14)

    @Test func animationFollowsAttachmentAndMotionPreference() throws {
        _ = NSApplication.shared
        let panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: 28, height: 24),
                            styleMask: .borderless, backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        defer { panel.close() }
        let button = NSButton(frame: panel.contentRect(forFrameRect: panel.frame))
        panel.contentView = button
        let waveform = PlaybackWaveform(frame: frame)
        button.addSubview(waveform)
        let bars = try #require(waveform.layer?.sublayers)
        #expect(bars.count == 5)
        #expect(bars.allSatisfy { waveform.bounds.contains($0.frame) && $0.frame.midY == 7 })
        #expect(button.hitTest(NSPoint(x: 14, y: 12)) === button)
        #expect(!waveform.isAccessibilityElement())

        if NSWorkspace.shared.accessibilityDisplayShouldReduceMotion {
            #expect(bars.allSatisfy { $0.animationKeys()?.isEmpty != false })
        } else {
            let animations = bars.flatMap { bar in
                (bar.animationKeys() ?? []).compactMap { bar.animation(forKey: $0) as? CAKeyframeAnimation }
            }
            #expect(animations.count == bars.count)
            #expect(Set(animations.map(\.duration)).count == bars.count)
            for animation in animations {
                #expect(animation.repeatCount.isInfinite)
                let heights = try #require(animation.values as? [CGFloat])
                #expect(Set(heights).count > 1)
                #expect(heights.first == heights.last)
                #expect(heights.allSatisfy { (2...14).contains($0) })
            }
        }
        waveform.removeFromSuperview()
        #expect(bars.allSatisfy { $0.animationKeys()?.isEmpty != false })
    }

    @Test func barsFollowLightAndDarkAppearances() throws {
        _ = NSApplication.shared
        let waveform = PlaybackWaveform(frame: frame)
        for name in [NSAppearance.Name.aqua, .darkAqua] {
            let appearance = try #require(NSAppearance(named: name))
            waveform.appearance = appearance
            let bars = try #require(waveform.layer?.sublayers)
            appearance.performAsCurrentDrawingAppearance {
                #expect(bars.allSatisfy { $0.backgroundColor == NSColor.secondaryLabelColor.cgColor })
            }
        }
    }
}
