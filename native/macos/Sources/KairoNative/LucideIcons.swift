import AppKit

/// Unified Lucide vector icons (24x24 viewBox, 2px round stroke) matching
/// `github.com/lobehub/lobe-mygo/pkg/lucide` on the Go/MyGo side.
@MainActor enum LucideIcon: Hashable {
    case play, pause, skipBack, stepBack, stepForward
    case undo, redo, reset
    case scissors, trash, setIn, setOut
    case crop, copy, camera, pin
    case volumeOn, volumeOff
    case download, save, close, check
    case record, stop, pointer, click, pencil, timer, zap, film, mic, progress, chevronDown
    case droplet, globe, external
    case eye, eyeOff, lock, unlock, layoutGrid

    private struct CacheKey: Hashable {
        let icon: LucideIcon
        let size: Int
        let filled: Bool
    }
    private static var cache: [CacheKey: NSImage] = [:]

    /// Draws this Lucide vector icon directly into the active Retina CGContext
    /// (zero intermediate NSImage rasterization or sub-pixel resampling blur).
    func drawVector(in rect: CGRect, color: NSColor, filled: Bool = false) {
        guard let nsCtx = NSGraphicsContext.current else { return }
        let ctx = nsCtx.cgContext
        ctx.saveGState()
        // Lucide coordinates are top-left (0...24). NSButton/NSControl contexts
        // are already flipped (top-left); only flip when drawing in an unflipped
        // bottom-left NSView context.
        let side = min(rect.width, rect.height)
        let ox = floor((rect.minX + (rect.width - side) / 2) * 2) / 2
        let oy = floor((rect.minY + (rect.height - side) / 2) * 2) / 2
        let scale = side / 24.0
        if nsCtx.isFlipped {
            ctx.translateBy(x: ox, y: oy)
            ctx.scaleBy(x: scale, y: scale)
        } else {
            ctx.translateBy(x: ox, y: oy + side)
            ctx.scaleBy(x: scale, y: -scale)
        }
        ctx.setShouldAntialias(true)
        color.setStroke()
        color.setFill()
        draw(filled: filled)
        ctx.restoreGState()
    }

    func image(size: CGFloat = 15, filled: Bool = false) -> NSImage {
        let key = CacheKey(icon: self, size: Int((size * 2).rounded()), filled: filled)
        if let cached = Self.cache[key] { return cached }
        let img = NSImage(size: NSSize(width: size, height: size), flipped: true) { rect in
            guard let ctx = NSGraphicsContext.current?.cgContext else { return false }
            ctx.saveGState()
            let scale = min(rect.width, rect.height) / 24.0
            ctx.translateBy(x: (rect.width - 24 * scale) / 2, y: (rect.height - 24 * scale) / 2)
            ctx.scaleBy(x: scale, y: scale)
            NSColor.labelColor.setStroke()
            NSColor.labelColor.setFill()
            self.draw(filled: filled)
            ctx.restoreGState()
            return true
        }
        img.isTemplate = true
        Self.cache[key] = img
        return img
    }

    private func stroke(_ path: NSBezierPath) {
        path.lineWidth = 2.0
        path.lineCapStyle = .round
        path.lineJoinStyle = .round
        path.stroke()
    }

    private func line(_ x1: CGFloat, _ y1: CGFloat, _ x2: CGFloat, _ y2: CGFloat) {
        let p = NSBezierPath()
        p.move(to: CGPoint(x: x1, y: y1))
        p.line(to: CGPoint(x: x2, y: y2))
        stroke(p)
    }

    private func polyline(_ pts: [(CGFloat, CGFloat)], closed: Bool = false, fill: Bool = false) {
        guard let first = pts.first else { return }
        let p = NSBezierPath()
        p.move(to: CGPoint(x: first.0, y: first.1))
        for pt in pts.dropFirst() { p.line(to: CGPoint(x: pt.0, y: pt.1)) }
        if closed { p.close() }
        if fill { p.fill() }
        stroke(p)
    }

    private func draw(filled: Bool) {
        switch self {
        case .play:
            polyline([(6.5, 4.5), (19.5, 12), (6.5, 19.5)], closed: true, fill: filled)
        case .pause:
            let left = NSBezierPath(roundedRect: CGRect(x: 5, y: 4, width: 4.5, height: 16), xRadius: 1, yRadius: 1)
            let right = NSBezierPath(roundedRect: CGRect(x: 14.5, y: 4, width: 4.5, height: 16), xRadius: 1, yRadius: 1)
            if filled {
                left.fill()
                right.fill()
            } else {
                stroke(left)
                stroke(right)
            }
        case .skipBack:
            line(4, 5, 4, 19)
            polyline([(19, 5), (9, 12), (19, 19)], closed: true)
        case .stepBack:
            line(20, 5, 20, 19)
            polyline([(15.5, 5.5), (6.5, 12), (15.5, 18.5)], closed: true)
        case .stepForward:
            line(4, 5, 4, 19)
            polyline([(8.5, 5.5), (17.5, 12), (8.5, 18.5)], closed: true)
        case .undo:
            polyline([(9, 14), (4, 9), (9, 4)])
            let p = NSBezierPath()
            p.move(to: CGPoint(x: 4, y: 9))
            p.line(to: CGPoint(x: 14.5, y: 9))
            p.appendArc(withCenter: CGPoint(x: 14.5, y: 14.5), radius: 5.5, startAngle: -90, endAngle: 90, clockwise: false)
            p.line(to: CGPoint(x: 11, y: 20))
            stroke(p)
        case .redo:
            polyline([(15, 14), (20, 9), (15, 4)])
            let p = NSBezierPath()
            p.move(to: CGPoint(x: 20, y: 9))
            p.line(to: CGPoint(x: 9.5, y: 9))
            p.appendArc(withCenter: CGPoint(x: 9.5, y: 14.5), radius: 5.5, startAngle: -90, endAngle: 90, clockwise: true)
            p.line(to: CGPoint(x: 13, y: 20))
            stroke(p)
        case .reset:
            let p = NSBezierPath()
            p.appendArc(withCenter: CGPoint(x: 12, y: 12), radius: 8.5, startAngle: 175, endAngle: -135, clockwise: true)
            stroke(p)
            polyline([(3.5, 3.5), (3.5, 8.5), (8.5, 8.5)])
        case .scissors:
            stroke(NSBezierPath(ovalIn: CGRect(x: 3, y: 3, width: 6, height: 6)))
            stroke(NSBezierPath(ovalIn: CGRect(x: 3, y: 15, width: 6, height: 6)))
            line(8.12, 8.12, 12, 12)
            line(20, 4, 8.12, 15.88)
            line(14.8, 14.8, 20, 20)
        case .trash:
            line(3, 6, 21, 6)
            polyline([(8, 6), (8, 3.5), (16, 3.5), (16, 6)])
            polyline([(19, 6), (18.5, 20), (17, 21), (7, 21), (5.5, 20), (5, 6)])
            line(10, 11, 10, 17)
            line(14, 11, 14, 17)
        case .setIn:
            line(3, 12, 17, 12)
            polyline([(11, 6), (17, 12), (11, 18)])
            line(21, 5, 21, 19)
        case .setOut:
            line(3, 5, 3, 19)
            polyline([(13, 6), (7, 12), (13, 18)])
            line(7, 12, 21, 12)
        case .crop:
            polyline([(6, 2), (6, 17), (7, 18), (22, 18)])
            polyline([(18, 22), (18, 7), (17, 6), (2, 6)])
        case .copy:
            stroke(NSBezierPath(roundedRect: CGRect(x: 8, y: 8, width: 13.5, height: 13.5), xRadius: 2, yRadius: 2))
            polyline([(4.5, 16), (3, 14.5), (3, 4.5), (4.5, 3), (14.5, 3), (16, 4.5)])
        case .camera:
            polyline([(4, 20), (20, 20), (22, 18), (22, 9), (20, 7), (17.5, 7), (15.5, 4), (8.5, 4), (6.5, 7), (4, 7), (2, 9), (2, 18)], closed: true)
            stroke(NSBezierPath(ovalIn: CGRect(x: 9, y: 10, width: 6, height: 6)))
        case .pin:
            line(12, 17, 12, 22)
            polyline([(8, 3.5), (16, 3.5), (15, 7), (15, 11), (19, 14), (19, 17), (5, 17), (5, 14), (9, 11), (9, 7)], closed: true)
        case .volumeOn:
            polyline([(11, 5), (6.5, 8.5), (2.5, 8.5), (2.5, 15.5), (6.5, 15.5), (11, 19)], closed: true)
            let p1 = NSBezierPath()
            p1.appendArc(withCenter: CGPoint(x: 13, y: 12), radius: 4, startAngle: -42, endAngle: 42, clockwise: false)
            stroke(p1)
            let p2 = NSBezierPath()
            p2.appendArc(withCenter: CGPoint(x: 13, y: 12), radius: 7.5, startAngle: -45, endAngle: 45, clockwise: false)
            stroke(p2)
        case .volumeOff:
            polyline([(11, 5), (6.5, 8.5), (2.5, 8.5), (2.5, 15.5), (6.5, 15.5), (11, 19)], closed: true)
            line(16.5, 9.5, 21.5, 14.5)
            line(21.5, 9.5, 16.5, 14.5)
        case .download:
            line(12, 3, 12, 15)
            polyline([(7, 10), (12, 15), (17, 10)])
            polyline([(3, 15), (3, 19.5), (4.5, 21), (19.5, 21), (21, 19.5), (21, 15)])
        case .save:
            polyline([(3, 5), (5, 3), (15.5, 3), (21, 8.5), (21, 19), (19, 21), (5, 21), (3, 19)], closed: true)
            polyline([(7, 21), (7, 13.5), (17, 13.5), (17, 21)])
            polyline([(7, 3), (7, 8), (14, 8)])
        case .close:
            line(6, 6, 18, 18)
            line(18, 6, 6, 18)
        case .check:
            polyline([(4.5, 12.5), (9.5, 17.5), (19.5, 6.5)])
        case .record:
            stroke(NSBezierPath(ovalIn: CGRect(x: 3, y: 3, width: 18, height: 18)))
            let dot = NSBezierPath(ovalIn: CGRect(x: 8.5, y: 8.5, width: 7, height: 7))
            dot.fill()
        case .stop:
            let sq = NSBezierPath(roundedRect: CGRect(x: 5.5, y: 5.5, width: 13, height: 13), xRadius: 2.5, yRadius: 2.5)
            if filled { sq.fill() } else { stroke(sq) }
        case .pointer:
            polyline([(5, 3), (5, 19), (9.5, 14.5), (13.5, 21), (16, 19.5), (12, 13.5), (18, 13.5)], closed: true)
        case .click:
            stroke(NSBezierPath(ovalIn: CGRect(x: 7, y: 7, width: 10, height: 10)))
            line(12, 2.5, 12, 5)
            line(12, 19, 12, 21.5)
            line(2.5, 12, 5, 12)
            line(19, 12, 21.5, 12)
        case .pencil:
            polyline([(16.5, 3.5), (20.5, 7.5), (8.5, 19.5), (3.5, 20.5), (4.5, 15.5)], closed: true)
            line(13.5, 6.5, 17.5, 10.5)
        case .timer:
            line(10, 2.5, 14, 2.5)
            line(12, 14, 15, 11)
            stroke(NSBezierPath(ovalIn: CGRect(x: 4, y: 6, width: 16, height: 16)))
        case .zap:
            polyline([(13, 2.5), (4.5, 13.5), (11.5, 13.5), (10.5, 21.5), (19.5, 10.5), (12.5, 10.5)], closed: true)
        case .film:
            stroke(NSBezierPath(roundedRect: CGRect(x: 3, y: 4, width: 18, height: 16), xRadius: 2, yRadius: 2))
            line(7, 4, 7, 20)
            line(17, 4, 17, 20)
            line(3, 12, 21, 12)
        case .mic:
            stroke(NSBezierPath(roundedRect: CGRect(x: 9, y: 2.5, width: 6, height: 11), xRadius: 3, yRadius: 3))
            let arc = NSBezierPath()
            arc.appendArc(withCenter: CGPoint(x: 12, y: 10.5), radius: 6.5, startAngle: 0, endAngle: 180, clockwise: false)
            stroke(arc)
            line(12, 17, 12, 21)
            line(8.5, 21, 15.5, 21)
        case .progress:
            stroke(NSBezierPath(roundedRect: CGRect(x: 3, y: 8.5, width: 18, height: 7), xRadius: 3.5, yRadius: 3.5))
            let fillBar = NSBezierPath(roundedRect: CGRect(x: 5, y: 10.5, width: 9, height: 3), xRadius: 1.5, yRadius: 1.5)
            fillBar.fill()
        case .chevronDown:
            polyline([(6, 9), (12, 15), (18, 9)])
        case .droplet:
            let p = NSBezierPath()
            p.move(to: CGPoint(x: 12, y: 3))
            p.line(to: CGPoint(x: 17.3, y: 9.8))
            p.curve(to: CGPoint(x: 12, y: 20.5),
                    controlPoint1: CGPoint(x: 20.2, y: 13.5),
                    controlPoint2: CGPoint(x: 17.5, y: 20.5))
            p.curve(to: CGPoint(x: 6.7, y: 9.8),
                    controlPoint1: CGPoint(x: 6.5, y: 20.5),
                    controlPoint2: CGPoint(x: 3.8, y: 13.5))
            p.close()
            stroke(p)
        case .globe:
            stroke(NSBezierPath(ovalIn: CGRect(x: 3, y: 3, width: 18, height: 18)))
            do {
                let p2 = NSBezierPath()
                p2.move(to: CGPoint(x: 3, y: 12))
                p2.line(to: CGPoint(x: 21, y: 12))
                stroke(p2)
            }
            for rx in [9.0, 15.0] {
                let p3 = NSBezierPath()
                p3.move(to: CGPoint(x: CGFloat(rx), y: 3.5))
                p3.curve(to: CGPoint(x: CGFloat(rx), y: 20.5), controlPoint1: CGPoint(x: CGFloat(rx - 5), y: 7), controlPoint2: CGPoint(x: CGFloat(rx - 5), y: 17))
                p3.curve(to: CGPoint(x: CGFloat(rx), y: 3.5), controlPoint1: CGPoint(x: CGFloat(rx + 5), y: 17), controlPoint2: CGPoint(x: CGFloat(rx + 5), y: 7))
                stroke(p3)
            }
        case .external:
            polyline([(13, 5), (19, 5), (19, 11)])
            line(19, 5, 11, 13)
            polyline([(19, 13), (19, 19), (5, 19), (5, 5), (11, 5)])
        case .eye:
            let top = NSBezierPath()
            top.move(to: CGPoint(x: 2.5, y: 12))
            top.curve(to: CGPoint(x: 21.5, y: 12), controlPoint1: CGPoint(x: 6.5, y: 5.5), controlPoint2: CGPoint(x: 17.5, y: 5.5))
            top.curve(to: CGPoint(x: 2.5, y: 12), controlPoint1: CGPoint(x: 17.5, y: 18.5), controlPoint2: CGPoint(x: 6.5, y: 18.5))
            stroke(top)
            stroke(NSBezierPath(ovalIn: CGRect(x: 9, y: 9, width: 6, height: 6)))
        case .eyeOff:
            let top = NSBezierPath()
            top.move(to: CGPoint(x: 2.5, y: 12))
            top.curve(to: CGPoint(x: 21.5, y: 12), controlPoint1: CGPoint(x: 6.5, y: 5.5), controlPoint2: CGPoint(x: 17.5, y: 5.5))
            top.curve(to: CGPoint(x: 2.5, y: 12), controlPoint1: CGPoint(x: 17.5, y: 18.5), controlPoint2: CGPoint(x: 6.5, y: 18.5))
            stroke(top)
            line(4, 4, 20, 20)
        case .lock:
            stroke(NSBezierPath(roundedRect: CGRect(x: 5, y: 11, width: 14, height: 10), xRadius: 2, yRadius: 2))
            let shackle = NSBezierPath()
            shackle.move(to: CGPoint(x: 8, y: 11))
            shackle.line(to: CGPoint(x: 8, y: 7.5))
            shackle.curve(to: CGPoint(x: 16, y: 7.5),
                          controlPoint1: CGPoint(x: 8, y: 2.5),
                          controlPoint2: CGPoint(x: 16, y: 2.5))
            shackle.line(to: CGPoint(x: 16, y: 11))
            stroke(shackle)
        case .unlock:
            stroke(NSBezierPath(roundedRect: CGRect(x: 5, y: 11, width: 14, height: 10), xRadius: 2, yRadius: 2))
            let shackle = NSBezierPath()
            shackle.move(to: CGPoint(x: 8, y: 11))
            shackle.line(to: CGPoint(x: 8, y: 7.5))
            shackle.curve(to: CGPoint(x: 15.5, y: 5.8),
                          controlPoint1: CGPoint(x: 8, y: 2.5),
                          controlPoint2: CGPoint(x: 13.8, y: 2.5))
            stroke(shackle)
        case .layoutGrid:
            stroke(NSBezierPath(roundedRect: CGRect(x: 3.5, y: 3.5, width: 7, height: 7), xRadius: 1.5, yRadius: 1.5))
            stroke(NSBezierPath(roundedRect: CGRect(x: 13.5, y: 3.5, width: 7, height: 7), xRadius: 1.5, yRadius: 1.5))
            stroke(NSBezierPath(roundedRect: CGRect(x: 3.5, y: 13.5, width: 7, height: 7), xRadius: 1.5, yRadius: 1.5))
            stroke(NSBezierPath(roundedRect: CGRect(x: 13.5, y: 13.5, width: 7, height: 7), xRadius: 1.5, yRadius: 1.5))
        }
    }
}

/// Appearance-aware surface view whose fill, border, and shadow stay soft and
/// accurate across Light and Dark Mode transitions.
@MainActor final class DynamicSurfaceView: NSView {
    struct Palette {
        var lightBg: NSColor
        var darkBg: NSColor
        var lightBorder: NSColor? = nil
        var darkBorder: NSColor? = nil
        var radius: CGFloat = 0
        var borderWidth: CGFloat = 1
        var elevatedShadow: Bool = false
    }

    var palette: Palette { didSet { needsDisplay = true; updateLayer() } }

    init(_ palette: Palette) {
        self.palette = palette
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        wantsLayer = true
    }

    required init?(coder: NSCoder) { fatalError() }

    override var wantsUpdateLayer: Bool { true }

    override func updateLayer() {
        guard let layer else { return }
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        layer.cornerRadius = palette.radius
        layer.backgroundColor = (dark ? palette.darkBg : palette.lightBg).cgColor
        if let border = dark ? palette.darkBorder : palette.lightBorder {
            layer.borderWidth = palette.borderWidth
            layer.borderColor = border.cgColor
        } else {
            layer.borderWidth = 0
            layer.borderColor = nil
        }
        if palette.elevatedShadow {
            layer.shadowColor = NSColor.black.cgColor
            layer.shadowOpacity = dark ? 0.28 : 0.06
            layer.shadowRadius = dark ? 8 : 5
            layer.shadowOffset = CGSize(width: 0, height: -1)
        }
    }
}

/// Custom-drawn NSButton matching Kairo's Go/MyGo Lucide aesthetic: clean
/// ghost icons, crisp elevated secondary pills, and guaranteed white-on-accent
/// primary buttons regardless of macOS Tahoe bezelColor quirks.
@MainActor final class StudioButton: NSButton {
    enum Variant {
        case ghostIcon
        case destructiveIcon
        case primaryIcon
        case subtlePill
        case ghostPill
        case primaryPill
        case dangerPill
    }

    var variant: Variant = .ghostIcon { didSet { needsDisplay = true } }
    var lucideIcon: LucideIcon? { didSet { needsDisplay = true } }
    var iconSize: CGFloat = 15 { didSet { needsDisplay = true } }
    var iconFilled: Bool = false { didSet { needsDisplay = true } }
    var showsTitle: Bool = false { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }
    var activeTint: NSColor? { didSet { needsDisplay = true } }
    var fixedSize: NSSize? { didSet { invalidateIntrinsicContentSize() } }
    var onHoverChanged: ((NSView, Bool) -> Void)?

    private var hovered = false { didSet { if hovered != oldValue { needsDisplay = true } } }
    private var tracker: NSTrackingArea?

    override var isEnabled: Bool { didSet { needsDisplay = true } }
    override var title: String { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }

    init(
        variant: Variant,
        title: String,
        icon: LucideIcon?,
        iconSize: CGFloat = 15,
        showsTitle: Bool = false,
        fixedSize: NSSize? = nil,
        tip: String? = nil,
        target: AnyObject? = nil,
        action: Selector? = nil
    ) {
        self.variant = variant
        self.lucideIcon = icon
        self.iconSize = iconSize
        self.showsTitle = showsTitle
        self.fixedSize = fixedSize
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        isBordered = false
        bezelStyle = .regularSquare
        self.title = title
        self.toolTip = tip ?? title
        self.setAccessibilityLabel(title)
        self.target = target
        self.action = action
        self.font = .systemFont(
            ofSize: (variant == .primaryPill || variant == .dangerPill) ? 12.5 : 12,
            weight: (variant == .primaryPill || variant == .dangerPill) ? .semibold : .medium)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracker { removeTrackingArea(tracker) }
        let area = NSTrackingArea(
            rect: bounds, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect], owner: self)
        addTrackingArea(area)
        tracker = area
    }

    override func mouseEntered(with event: NSEvent) { hovered = true; onHoverChanged?(self, true) }
    override func mouseExited(with event: NSEvent) { hovered = false; onHoverChanged?(self, false) }

    override var intrinsicContentSize: NSSize {
        if let fixedSize { return fixedSize }
        let height: CGFloat = 28
        if !showsTitle { return NSSize(width: 28, height: height) }
        let text = title.trimmingCharacters(in: .whitespaces) as NSString
        let attrs: [NSAttributedString.Key: Any] = [.font: font ?? NSFont.systemFont(ofSize: 12, weight: .medium)]
        let textW = ceil(text.size(withAttributes: attrs).width)
        let iconW: CGFloat = lucideIcon == nil ? 0 : iconSize + StudioSpacing.inline
        return NSSize(width: StudioSpacing.group * 2 + iconW + textW, height: height)
    }

    private func tintedImage(_ img: NSImage, color: NSColor) -> NSImage {
        let size = img.size
        return NSImage(size: size, flipped: false) { rect in
            img.draw(in: rect, from: .zero, operation: .sourceOver, fraction: 1)
            color.set()
            rect.fill(using: .sourceIn)
            return true
        }
    }

    override func draw(_ dirtyRect: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let pressed = cell?.isHighlighted ?? false
        let enabled = isEnabled
        let radius: CGFloat = variant == .primaryIcon ? bounds.height / 2 : 7

        var bg: NSColor = .clear
        var border: NSColor? = nil
        var fg: NSColor = dark ? NSColor(white: 0.92, alpha: 1) : NSColor(white: 0.14, alpha: 1)

        switch variant {
        case .ghostIcon, .ghostPill:
            if let activeTint, enabled {
                fg = activeTint
                bg = activeTint.withAlphaComponent(pressed ? 0.20 : (hovered ? 0.14 : 0.10))
            } else if enabled {
                if pressed {
                    bg = dark ? NSColor.white.withAlphaComponent(0.14) : NSColor(srgbRed: 0.90, green: 0.93, blue: 0.96, alpha: 1)
                } else if hovered {
                    bg = dark ? NSColor.white.withAlphaComponent(0.09) : NSColor(srgbRed: 0.945, green: 0.96, blue: 0.976, alpha: 1)
                }
            }
            if !enabled { fg = fg.withAlphaComponent(0.32) }

        case .destructiveIcon:
            let red = NSColor.systemRed
            fg = enabled ? red : (dark ? NSColor.white.withAlphaComponent(0.28) : NSColor.black.withAlphaComponent(0.26))
            if enabled {
                if pressed {
                    bg = red.withAlphaComponent(0.18)
                } else if hovered {
                    bg = red.withAlphaComponent(0.11)
                }
            }

        case .primaryIcon, .primaryPill:
            let accent = NSColor.controlAccentColor
            if enabled {
                bg = pressed ? accent.blended(withFraction: 0.18, of: .black) ?? accent
                    : (hovered ? accent.blended(withFraction: 0.08, of: .white) ?? accent : accent)
                fg = .white
            } else {
                bg = accent.withAlphaComponent(0.35)
                fg = NSColor.white.withAlphaComponent(0.75)
            }

        case .dangerPill:
            let red = NSColor(srgbRed: 0.90, green: 0.28, blue: 0.30, alpha: 1)
            if enabled {
                bg = pressed ? red.blended(withFraction: 0.18, of: .black) ?? red
                    : (hovered ? red.blended(withFraction: 0.08, of: .white) ?? red : red)
                fg = .white
            } else {
                bg = red.withAlphaComponent(0.35)
                fg = NSColor.white.withAlphaComponent(0.75)
            }

        case .subtlePill:
            if dark {
                bg = pressed ? NSColor.white.withAlphaComponent(0.15)
                    : (hovered ? NSColor.white.withAlphaComponent(0.12) : NSColor.white.withAlphaComponent(0.08))
                border = NSColor.white.withAlphaComponent(0.10)
            } else {
                bg = pressed ? NSColor.black.withAlphaComponent(0.07)
                    : (hovered ? NSColor(white: 0.96, alpha: 1) : NSColor.white)
                border = NSColor.black.withAlphaComponent(0.11)
            }
            if !enabled {
                fg = fg.withAlphaComponent(0.35)
                bg = bg.withAlphaComponent(0.55)
            }
        }

        let rect = bounds.insetBy(dx: 0.5, dy: 0.5)
        let path = NSBezierPath(roundedRect: rect, xRadius: radius, yRadius: radius)
        if bg != .clear {
            bg.setFill()
            path.fill()
        }
        if let border {
            border.setStroke()
            path.lineWidth = 1
            path.stroke()
        }

        let iconSide = iconSize.rounded()
        if !showsTitle {
            if let icon = lucideIcon {
                let x = floor(((bounds.width - iconSide) / 2) * 2) / 2
                let y = floor(((bounds.height - iconSide) / 2) * 2) / 2
                icon.drawVector(in: CGRect(x: x, y: y, width: iconSide, height: iconSide), color: fg, filled: iconFilled)
            }
            return
        }

        let label = title.trimmingCharacters(in: .whitespaces) as NSString
        let attrs: [NSAttributedString.Key: Any] = [
            .font: font ?? NSFont.systemFont(ofSize: 12, weight: .medium),
            .foregroundColor: fg,
        ]
        let textSize = label.size(withAttributes: attrs)
        let gap: CGFloat = lucideIcon == nil ? 0 : StudioSpacing.inline
        let totalW = (lucideIcon == nil ? 0 : iconSide) + gap + textSize.width
        var x = floor(((bounds.width - totalW) / 2) * 2) / 2
        if let icon = lucideIcon {
            let iy = floor(((bounds.height - iconSide) / 2) * 2) / 2
            icon.drawVector(in: CGRect(x: x, y: iy, width: iconSide, height: iconSide), color: fg, filled: iconFilled)
            x += iconSide + gap
        }
        let ty = floor(((bounds.height - textSize.height) / 2) * 2) / 2
        label.draw(at: CGPoint(x: x, y: ty), withAttributes: attrs)
    }
}

// In points, matching the logical spacing scale in internal/spacing.
enum StudioSpacing {
    static let inline: CGFloat = 4
    static let related = 2 * inline
    static let group = 3 * inline
    static let panel = 4 * inline
    static let rowHeight: CGFloat = 32
    static let dockHeight = rowHeight + 2 * group
}

@MainActor enum StudioChrome {
    static func divider(vertical: Bool = true) -> NSView {
        let v = DynamicSurfaceView(.init(
            lightBg: NSColor.black.withAlphaComponent(0.10),
            darkBg: NSColor.white.withAlphaComponent(0.12)
        ))
        if vertical {
            v.widthAnchor.constraint(equalToConstant: 1).isActive = true
            v.heightAnchor.constraint(equalToConstant: 15).isActive = true
        } else {
            v.heightAnchor.constraint(equalToConstant: 1).isActive = true
        }
        return v
    }

    static func hairline() -> NSView {
        let v = DynamicSurfaceView(.init(
            lightBg: NSColor.black.withAlphaComponent(0.08),
            darkBg: NSColor.white.withAlphaComponent(0.10)
        ))
        v.heightAnchor.constraint(equalToConstant: 1).isActive = true
        return v
    }

    static func cardSurface() -> DynamicSurfaceView {
        DynamicSurfaceView(.init(
            lightBg: .white,
            darkBg: NSColor(calibratedWhite: 0.18, alpha: 1),
            lightBorder: NSColor.black.withAlphaComponent(0.08),
            darkBorder: NSColor.white.withAlphaComponent(0.10),
            radius: 10,
            borderWidth: 1,
            elevatedShadow: true
        ))
    }

    static func pillSurface(accent: Bool = false) -> DynamicSurfaceView {
        if accent {
            return DynamicSurfaceView(.init(
                lightBg: NSColor.controlAccentColor.withAlphaComponent(0.10),
                darkBg: NSColor.controlAccentColor.withAlphaComponent(0.18),
                radius: 6
            ))
        }
        return DynamicSurfaceView(.init(
            lightBg: NSColor.black.withAlphaComponent(0.045),
            darkBg: NSColor.white.withAlphaComponent(0.08),
            radius: 6
        ))
    }

    static func floatingDockSurface() -> DynamicSurfaceView {
        DynamicSurfaceView(.init(
            lightBg: .white,
            darkBg: NSColor(srgbRed: 0.118, green: 0.133, blue: 0.169, alpha: 1),
            lightBorder: NSColor(srgbRed: 0.06, green: 0.09, blue: 0.16, alpha: 0.11),
            darkBorder: NSColor.white.withAlphaComponent(0.13),
            radius: 11,
            borderWidth: 1,
            elevatedShadow: false
        ))
    }
}

/// Sleek PixPin-style borderless dropdown pill button (transparent at rest,
/// delicate hover pill, miniature downward chevron) replacing bulky system NSPopUpButtons.
@MainActor final class StudioMenuButton: NSButton {
    var lucideIcon: LucideIcon? { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }
    var iconSize: CGFloat = 15 { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }
    var activeTint: NSColor? { didSet { needsDisplay = true } }
    var menuBuilder: (() -> NSMenu)?
    var onHoverChanged: ((NSView, Bool) -> Void)?

    private var hovered = false { didSet { if hovered != oldValue { needsDisplay = true } } }
    private var tracker: NSTrackingArea?

    override var isEnabled: Bool { didSet { needsDisplay = true } }
    override var title: String { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }

    init(title: String, icon: LucideIcon? = nil, tip: String? = nil, menuBuilder: @escaping () -> NSMenu) {
        self.lucideIcon = icon
        self.menuBuilder = menuBuilder
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        isBordered = false
        bezelStyle = .regularSquare
        self.title = title
        self.toolTip = tip ?? title
        self.setAccessibilityLabel(tip ?? title)
        self.font = .monospacedDigitSystemFont(ofSize: 12, weight: .medium)
        self.target = self
        self.action = #selector(openDropdown)
    }

    required init?(coder: NSCoder) { fatalError() }

    @objc private func openDropdown() {
        onHoverChanged?(self, false)
        guard let menu = menuBuilder?() else { return }
        menu.popUp(positioning: nil, at: NSPoint(x: 0, y: -4), in: self)
    }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracker { removeTrackingArea(tracker) }
        let area = NSTrackingArea(
            rect: bounds, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect], owner: self)
        addTrackingArea(area)
        tracker = area
    }

    override func mouseEntered(with event: NSEvent) { hovered = true; onHoverChanged?(self, true) }
    override func mouseExited(with event: NSEvent) { hovered = false; onHoverChanged?(self, false) }

    override var intrinsicContentSize: NSSize {
        let padX: CGFloat = 8
        let chevronW: CGFloat = 10
        let text = title.trimmingCharacters(in: .whitespaces)
        var w: CGFloat = padX * 2 + chevronW
        if lucideIcon != nil {
            w += iconSize + (text.isEmpty ? 2 : 5)
        }
        if !text.isEmpty {
            let attrs: [NSAttributedString.Key: Any] = [.font: font ?? NSFont.systemFont(ofSize: 12, weight: .medium)]
            w += ceil((text as NSString).size(withAttributes: attrs).width) + 4
        }
        return NSSize(width: ceil(w), height: 28)
    }

    private func tintedImage(_ img: NSImage, color: NSColor) -> NSImage {
        NSImage(size: img.size, flipped: false) { rect in
            img.draw(in: rect, from: .zero, operation: .sourceOver, fraction: 1)
            color.set()
            rect.fill(using: .sourceIn)
            return true
        }
    }

    override func draw(_ dirtyRect: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let pressed = cell?.isHighlighted ?? false
        let enabled = isEnabled
        var bg: NSColor = .clear
        var fg: NSColor = dark ? NSColor(white: 0.92, alpha: 1) : NSColor(srgbRed: 0.12, green: 0.16, blue: 0.23, alpha: 1)
        let chevCol: NSColor

        if let activeTint, enabled {
            fg = activeTint
            chevCol = activeTint.withAlphaComponent(0.75)
            bg = activeTint.withAlphaComponent(pressed ? 0.20 : (hovered ? 0.15 : 0.10))
        } else {
            chevCol = dark ? NSColor.white.withAlphaComponent(0.45) : NSColor(srgbRed: 0.52, green: 0.58, blue: 0.66, alpha: 1)
            if enabled {
                if pressed {
                    bg = dark ? NSColor.white.withAlphaComponent(0.14) : NSColor(srgbRed: 0.90, green: 0.93, blue: 0.96, alpha: 1)
                } else if hovered {
                    bg = dark ? NSColor.white.withAlphaComponent(0.09) : NSColor(srgbRed: 0.945, green: 0.96, blue: 0.976, alpha: 1)
                }
            } else {
                fg = fg.withAlphaComponent(0.35)
            }
        }

        if bg != .clear {
            let path = NSBezierPath(roundedRect: bounds.insetBy(dx: 0.5, dy: 0.5), xRadius: 7, yRadius: 7)
            bg.setFill()
            path.fill()
        }

        let text = title.trimmingCharacters(in: .whitespaces)
        let attrs: [NSAttributedString.Key: Any] = [
            .font: font ?? NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .medium),
            .foregroundColor: fg,
        ]
        let textSize = text.isEmpty ? .zero : (text as NSString).size(withAttributes: attrs)
        let iconSide = iconSize.rounded()
        let chevSize: CGFloat = 10
        var totalW: CGFloat = chevSize
        if lucideIcon != nil {
            totalW += iconSide + (text.isEmpty ? 2 : 5)
        }
        if !text.isEmpty {
            totalW += textSize.width + 4
        }

        var x = floor(((bounds.width - totalW) / 2) * 2) / 2
        if let icon = lucideIcon {
            let iy = floor(((bounds.height - iconSide) / 2) * 2) / 2
            icon.drawVector(in: CGRect(x: x, y: iy, width: iconSide, height: iconSide), color: fg)
            x += iconSide + (text.isEmpty ? 2 : 5)
        }
        if !text.isEmpty {
            let ty = floor(((bounds.height - textSize.height) / 2) * 2) / 2
            (text as NSString).draw(at: CGPoint(x: x, y: ty), withAttributes: attrs)
            x += textSize.width + 4
        }
        let cy = floor(((bounds.height - chevSize) / 2) * 2) / 2
        LucideIcon.chevronDown.drawVector(in: CGRect(x: x, y: cy, width: chevSize, height: chevSize), color: chevCol)
    }
}
