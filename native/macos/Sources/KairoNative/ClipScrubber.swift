import AVFoundation
import AppKit

@MainActor final class ClipScrubber: NSView {
    private(set) var timeline: ClipTimeline?
    var playhead: Int64 = 0 { didSet { needsDisplay = true } }
    var onSeek: ((Int64) -> Void)?
    var onBeginTrim: (() -> Void)?
    var onTrim: ((ClipTimeline, Int64) -> Void)?
    private var sourceTicks: Int64 = 0
    private struct Drag {
        let index: Int
        let leading: Bool
        let origin: CGFloat
        var edit: ClipTimeline
    }
    private var drag: Drag? { didSet { needsDisplay = true } }
    private var scrubbing = false
    private(set) var thumbnails: [CGImage?] = []
    private var slots: [Range<Int>] = []
    private var decoding: Task<Void, Never>?
    private var tracker: NSTrackingArea?
    private var hoveringEdge = false

    private let rulerHeight: CGFloat = 18
    private var trackRect: CGRect {
        let bottomPad: CGFloat = 4
        let trackH = max(24, bounds.height - rulerHeight - bottomPad)
        return CGRect(x: 0, y: bottomPad, width: bounds.width, height: trackH)
    }

    deinit { decoding?.cancel() }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracker { removeTrackingArea(tracker) }
        let area = NSTrackingArea(
            rect: bounds, options: [.mouseMoved, .mouseEnteredAndExited, .activeInKeyWindow], owner: self)
        addTrackingArea(area)
        tracker = area
    }

    override func mouseMoved(with event: NSEvent) {
        let x = convert(event.locationInWindow, from: nil).x
        let onEdge = isOverTrimGrip(x)
        if onEdge != hoveringEdge {
            hoveringEdge = onEdge
            (onEdge ? NSCursor.resizeLeftRight : NSCursor.pointingHand).set()
        }
    }

    override func mouseExited(with event: NSEvent) {
        if hoveringEdge {
            hoveringEdge = false
            NSCursor.arrow.set()
        }
    }

    private func isOverTrimGrip(_ x: CGFloat) -> Bool {
        guard let timeline, bounds.width > 0 else { return false }
        let index = timeline.index(at: playhead)
        let unit = bounds.width / CGFloat(timeline.ticks)
        let start = CGFloat(timeline.position(index)) * unit
        let end = CGFloat(timeline.position(index + 1)) * unit
        let grip = min(10, (end - start) / 3)
        return x >= start && x <= end && min(x - start, end - x) <= grip
    }

    func display(_ edit: ClipTimeline, source: ClipSource) {
        drag = nil
        scrubbing = false
        sourceTicks = source.original.ticks
        let previous = timeline
        timeline = edit
        needsDisplay = true
        // Speed and audio edits do not affect positions on the unscaled ruler.
        if previous?.parts == edit.parts && previous?.crop(in: source.size) == edit.crop(in: source.size) { return }
        decoding?.cancel()
        let widthForDensity = max(bounds.width, 600)
        let density = CGFloat(max(1, min(16, Int(widthForDensity / 60)))) / CGFloat(edit.ticks)
        // Sample each segment independently so a thumbnail never spills across
        // a cut, even when the selected segment is shorter than a tile.
        var samples: [Int64] = []
        slots = []
        var start: Int64 = 0
        for part in edit.parts {
            let count = max(1, Int((CGFloat(part.count) * density).rounded()))
            slots.append(samples.count..<(samples.count + count))
            for i in 0..<count {
                samples.append(start + Int64(part.count) * Int64(2 * i + 1) / Int64(2 * count))
            }
            start += Int64(part.count)
        }
        thumbnails = Array(repeating: nil, count: samples.count)
        decoding = Task { [weak self] in
            // Coalesce repeated undo, trim and split commands. Keep only the
            // downscaled images, never a filmstrip of full resolution frames.
            try? await Task.sleep(for: .milliseconds(90))
            guard !Task.isCancelled, let generator = try? source.frameGenerator(edit) else { return }
            generator.maximumSize = CGSize(width: 144, height: 96)
            for (i, tick) in samples.enumerated() {
                guard !Task.isCancelled else { return }
                guard let (frame, _) = try? await generator.image(at: ClipTimeline.time(tick)) else { continue }
                guard !Task.isCancelled, let self else { return }
                thumbnails[i] = frame
                needsDisplay = true
            }
        }
    }

    private func drawRuler(totalSeconds: Double, dark: Bool) {
        guard totalSeconds > 0, bounds.width > 40 else { return }
        let tickY = trackRect.maxY + 2
        let labelY = tickY + 5
        let candidates: [Double] = [0.5, 1, 2, 5, 10, 15, 30, 60]
        let step = candidates.first { bounds.width / CGFloat(totalSeconds / $0) >= 72 } ?? 60
        let tickColor = dark ? NSColor.white.withAlphaComponent(0.22) : NSColor.black.withAlphaComponent(0.18)
        let minorColor = dark ? NSColor.white.withAlphaComponent(0.11) : NSColor.black.withAlphaComponent(0.09)
        let attrs: [NSAttributedString.Key: Any] = [
            .font: NSFont.monospacedDigitSystemFont(ofSize: 9.5, weight: .medium),
            .foregroundColor: dark ? NSColor.white.withAlphaComponent(0.45) : NSColor.black.withAlphaComponent(0.42),
        ]
        var t: Double = 0
        while t <= totalSeconds + 0.001 {
            let x = min(bounds.width - 1, max(0.5, CGFloat(t / totalSeconds) * bounds.width))
            tickColor.setFill()
            CGRect(x: floor(x), y: tickY, width: 1, height: 4).fill()
            let label = (step < 1 ? String(format: "%.1fs", t) : String(format: "%.0fs", t)) as NSString
            let size = label.size(withAttributes: attrs)
            let centered = x - size.width / 2
            let lx = max(0, min(bounds.width - size.width, centered))
            if t == 0 || x + size.width / 2 <= bounds.width - 2 {
                label.draw(at: CGPoint(x: lx, y: labelY), withAttributes: attrs)
            }
            // Subtle midpoint minor tick.
            let mid = t + step / 2
            if mid < totalSeconds {
                let mx = CGFloat(mid / totalSeconds) * bounds.width
                minorColor.setFill()
                CGRect(x: floor(mx), y: tickY, width: 1, height: 2.5).fill()
            }
            t += step
        }
    }

    private func drawStrip(in rect: CGRect, part: Int, selected: Bool, dark: Bool) {
        let radius = min(6, rect.width / 3)
        let path = NSBezierPath(roundedRect: rect, xRadius: radius, yRadius: radius)
        (dark ? NSColor.white.withAlphaComponent(0.08) : NSColor.black.withAlphaComponent(0.06)).setFill()
        path.fill()
        guard let context = NSGraphicsContext.current?.cgContext else { return }
        context.saveGState()
        path.addClip()
        if !thumbnails.isEmpty, part < slots.count, !slots[part].isEmpty {
            let stride = rect.width / CGFloat(slots[part].count)
            for (index, image) in thumbnails[slots[part]].enumerated() {
                let box = CGRect(x: rect.minX + CGFloat(index) * stride, y: rect.minY, width: stride, height: rect.height)
                guard let image else { continue }
                let scale = max(box.width / CGFloat(image.width), box.height / CGFloat(image.height))
                let w = CGFloat(image.width) * scale
                let h = CGFloat(image.height) * scale
                context.saveGState()
                context.clip(to: box)
                context.draw(image, in: CGRect(x: box.midX - w / 2, y: box.midY - h / 2, width: w, height: h))
                context.restoreGState()
            }
        }
        NSColor.black.withAlphaComponent(selected ? 0.06 : 0.45).setFill()
        rect.fill()
        context.restoreGState()

        if selected {
            let accent = NSColor.controlAccentColor
            let border = NSBezierPath(roundedRect: rect.insetBy(dx: 0.75, dy: 0.75), xRadius: max(2, radius - 0.5), yRadius: max(2, radius - 0.5))
            accent.setStroke()
            border.lineWidth = 1.5
            border.stroke()

            // Sleek pill trim handles on leading & trailing edges.
            if rect.width > 24 {
                let handleW: CGFloat = 8
                for isLeft in [true, false] {
                    let hx = isLeft ? rect.minX : rect.maxX - handleW
                    let hRect = CGRect(x: hx, y: rect.minY, width: handleW, height: rect.height)
                    accent.setFill()
                    NSBezierPath(roundedRect: hRect, xRadius: 3, yRadius: 3).fill()
                    NSColor.white.withAlphaComponent(0.95).setFill()
                    let grip = CGRect(x: hRect.midX - 0.9, y: hRect.midY - 7, width: 1.8, height: 14)
                    NSBezierPath(roundedRect: grip, xRadius: 0.9, yRadius: 0.9).fill()
                }
            }
        } else {
            (dark ? NSColor.white.withAlphaComponent(0.12) : NSColor.black.withAlphaComponent(0.10)).setStroke()
            path.lineWidth = 1
            path.stroke()
        }
    }

    override func draw(_ dirtyRect: NSRect) {
        guard let timeline, bounds.width > 0 else { return }
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let track = trackRect
        drawRuler(totalSeconds: timeline.seconds, dark: dark)

        // Subtle recessed track well.
        (dark ? NSColor.black.withAlphaComponent(0.28) : NSColor.black.withAlphaComponent(0.05)).setFill()
        NSBezierPath(roundedRect: track, xRadius: 6, yRadius: 6).fill()

        let selected = timeline.index(at: playhead)
        let unit = bounds.width / CGFloat(timeline.ticks)
        var left: CGFloat = 0
        for (i, part) in timeline.parts.enumerated() {
            let width = CGFloat(part.count) * unit
            let gap: CGFloat = timeline.parts.count > 1 ? 3 : 0
            let rect = CGRect(x: left, y: track.minY, width: max(2, width - gap), height: track.height)
            drawStrip(in: rect, part: i, selected: i == selected, dark: dark)
            if timeline.parts.count > 1 && rect.width > 48 {
                let label = "#\(i + 1)" as NSString
                let pill = CGRect(x: rect.minX + 11, y: rect.maxY - 20, width: 24, height: 15)
                NSColor.black.withAlphaComponent(0.68).setFill()
                NSBezierPath(roundedRect: pill, xRadius: 4, yRadius: 4).fill()
                label.draw(
                    at: CGPoint(x: pill.minX + 5, y: pill.minY + 1),
                    withAttributes: [
                        .font: NSFont.monospacedDigitSystemFont(ofSize: 9.5, weight: .semibold),
                        .foregroundColor: NSColor.white,
                    ])
            }
            left += width
        }

        // Refined vertical playhead needle + crisp rounded knob.
        let x = min(bounds.width - 1.5, max(1.5, CGFloat(playhead) * unit))
        NSColor.black.withAlphaComponent(0.32).setFill()
        CGRect(x: x - 1.5, y: track.minY - 1, width: 3, height: track.height + 5).fill()
        NSColor.white.setFill()
        CGRect(x: x - 1, y: track.minY - 1, width: 2, height: track.height + 4).fill()
        let knob = CGRect(x: x - 4, y: track.maxY + 1, width: 8, height: 8)
        NSColor.white.setFill()
        NSBezierPath(ovalIn: knob.insetBy(dx: -1, dy: -1)).fill()
        NSColor.controlAccentColor.setFill()
        NSBezierPath(ovalIn: knob).fill()

        // Active trim drag indicator.
        if let drag {
            let part = drag.edit.parts[drag.index]
            let tick = drag.leading ? part.lowerBound : part.upperBound
            let edge = drag.edit.position(drag.index + (drag.leading ? 0 : 1))
            // The ruler stays fixed until mouse-up. A leading trim moves the
            // source in-point, which is not reflected by its edited position.
            let delta = drag.leading ? part.lowerBound - timeline.parts[drag.index].lowerBound : 0
            let mark = min(bounds.width - 1, max(1, CGFloat(edge + delta) * unit))
            NSColor.white.setFill()
            CGRect(x: mark - 1, y: track.minY, width: 2, height: track.height + 4).fill()
            let badge = CGRect(x: max(2, min(bounds.width - 96, mark - 48)), y: track.midY - 11, width: 96, height: 22)
            NSColor.black.withAlphaComponent(0.88).setFill()
            NSBezierPath(roundedRect: badge, xRadius: 6, yRadius: 6).fill()
            let label = String(format: "%@ %.2f s", drag.leading ? "▶│" : "│◀", ClipTimeline.time(tick).seconds) as NSString
            label.draw(
                at: CGPoint(x: badge.minX + 10, y: badge.minY + 4),
                withAttributes: [
                    .foregroundColor: NSColor.white,
                    .font: NSFont.monospacedDigitSystemFont(ofSize: 11, weight: .semibold),
                ])
        }
    }

    func scrub(to x: CGFloat) {
        guard let timeline, bounds.width > 0 else { return }
        let tick = Int64((min(1, max(0, x / bounds.width)) * CGFloat(timeline.ticks)).rounded())
        onSeek?(min(tick, timeline.ticks - 1))
    }

    func begin(at x: CGFloat) {
        guard let timeline, bounds.width > 0 else { return }
        drag = nil
        scrubbing = false
        let index = timeline.index(at: playhead)
        let unit = bounds.width / CGFloat(timeline.ticks)
        let start = CGFloat(timeline.position(index)) * unit
        let end = CGFloat(timeline.position(index + 1)) * unit
        let grip = min(10, (end - start) / 3)
        if x >= start && x <= end && min(x - start, end - x) <= grip {
            onBeginTrim?()
            drag = Drag(index: index, leading: x - start < end - x, origin: x, edit: timeline)
        } else {
            scrubbing = true
            scrub(to: x)
        }
    }

    func move(to x: CGFloat) {
        if scrubbing {
            scrub(to: x)
            return
        }
        guard var drag, var next = timeline, bounds.width > 0 else { return }
        let delta = Int64(((x - drag.origin) * CGFloat(next.ticks) / bounds.width).rounded())
        next.trim(drag.index, leading: drag.leading, delta: delta, sourceTicks: sourceTicks)
        drag.edit = next
        self.drag = drag
    }

    @discardableResult func cancelTrim() -> Bool {
        guard drag != nil else { return false }
        drag = nil
        return true
    }

    func end(at x: CGFloat) {
        scrubbing = false
        guard drag != nil else { return }
        move(to: x)
        guard let drag else { return }
        self.drag = nil
        if drag.edit == timeline {
            if abs(x - drag.origin) < 1 { scrub(to: x) }
            return
        }
        let start = drag.edit.position(drag.index)
        let target = drag.leading ? start : drag.edit.position(drag.index + 1) - 1
        onTrim?(drag.edit, target)
    }

    override func mouseDown(with event: NSEvent) { begin(at: convert(event.locationInWindow, from: nil).x) }
    override func mouseDragged(with event: NSEvent) { move(to: convert(event.locationInWindow, from: nil).x) }
    override func mouseUp(with event: NSEvent) { end(at: convert(event.locationInWindow, from: nil).x) }
}
