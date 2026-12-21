import AppKit

// Fit the view to the decoded frame rather than the player, so no letterbox
// pixels or previous crop transform enter the draft. Coordinates are top-down.
@MainActor final class ClipCropView: NSView {
    override var isFlipped: Bool { true }
    private let image: NSImage
    private let size: CGSize
    private let scale: CGFloat
    private let readout = NSTextField(labelWithString: "")
    private let preset = NSPopUpButton()
    private var ratio: CGFloat?
    private var anchor = CGPoint.zero
    private var moving: CGRect?
    private(set) var selection: CGRect { didSet { updateReadout() } }

    private func updateReadout() {
        readout.stringValue = "\(Int(selection.width)) × \(Int(selection.height)) px"
        needsDisplay = true
    }

    required init?(coder: NSCoder) { fatalError() }
    init(image frame: CGImage, edit: ClipTimeline) {
        size = CGSize(width: frame.width, height: frame.height)
        image = NSImage(cgImage: frame, size: size)
        scale = min(692 / size.width, 334 / size.height)
        selection = edit.crop(in: size)
        super.init(frame: CGRect(x: 0, y: 0, width: size.width * scale, height: size.height * scale))
        readout.font = .monospacedDigitSystemFont(ofSize: 12, weight: .medium)
        readout.textColor = .secondaryLabelColor
        updateReadout()
    }

    override func resetCursorRects() { addCursorRect(bounds, cursor: .crosshair) }

    private func corners(_ rect: CGRect) -> [CGPoint] {
        [
            CGPoint(x: rect.minX, y: rect.minY), CGPoint(x: rect.maxX, y: rect.minY),
            CGPoint(x: rect.minX, y: rect.maxY), CGPoint(x: rect.maxX, y: rect.maxY),
        ]
    }

    override func draw(_ dirtyRect: NSRect) {
        image.draw(in: bounds, from: .zero, operation: .copy, fraction: 1, respectFlipped: true, hints: nil)
        let rect = selection.applying(CGAffineTransform(scaleX: scale, y: scale))
        let shade = NSBezierPath(rect: bounds)
        shade.appendRect(rect)
        shade.windingRule = .evenOdd
        NSColor.black.withAlphaComponent(0.6).setFill()
        shade.fill()
        // Rule-of-thirds guides.
        NSColor.white.withAlphaComponent(0.28).setFill()
        for f: CGFloat in [1 / 3, 2 / 3] {
            CGRect(x: rect.minX + rect.width * f, y: rect.minY, width: 1, height: rect.height).fill()
            CGRect(x: rect.minX, y: rect.minY + rect.height * f, width: rect.width, height: 1).fill()
        }
        NSColor.white.set()
        let border = NSBezierPath(rect: rect.insetBy(dx: 0.75, dy: 0.75))
        border.lineWidth = 1.5
        border.stroke()
        for corner in corners(rect) {
            NSColor.white.setFill()
            NSBezierPath(ovalIn: CGRect(x: corner.x - 5, y: corner.y - 5, width: 10, height: 10)).fill()
            NSColor.controlAccentColor.setStroke()
            let ring = NSBezierPath(ovalIn: CGRect(x: corner.x - 5, y: corner.y - 5, width: 10, height: 10))
            ring.lineWidth = 1.5
            ring.stroke()
        }
    }

    override func mouseDown(with event: NSEvent) { begin(convert(event.locationInWindow, from: nil)) }
    override func mouseDragged(with event: NSEvent) { drag(convert(event.locationInWindow, from: nil)) }

    func begin(_ point: CGPoint) {
        let p = point.applying(CGAffineTransform(scaleX: 1 / scale, y: 1 / scale))
        moving = nil
        let handles = corners(selection)
        if let i = handles.firstIndex(where: { hypot(p.x - $0.x, p.y - $0.y) * scale <= 10 }) {
            anchor = handles[3 - i]
        } else {
            anchor = p
            if selection.size != size && selection.contains(p) { moving = selection }
        }
    }

    func drag(_ point: CGPoint) {
        let x = min(size.width, max(0, point.x / scale))
        let y = min(size.height, max(0, point.y / scale))
        if var rect = moving {
            rect.origin.x = min(size.width - rect.width, max(0, (rect.minX + x - anchor.x).rounded()))
            rect.origin.y = min(size.height - rect.height, max(0, (rect.minY + y - anchor.y).rounded()))
            selection = rect
            return
        }
        var w = abs(x - anchor.x)
        var h = abs(y - anchor.y)
        if let ratio {
            w = min(w, h * ratio)
            h = w / ratio
        }
        let rect = CGRect(
            x: x < anchor.x ? anchor.x - w : anchor.x, y: y < anchor.y ? anchor.y - h : anchor.y,
            width: w, height: h)
        if let crop = ClipTimeline.pixelCrop(rect, in: size) { selection = crop }
    }

    @objc private func choosePreset() {
        guard let aspect = ClipAspect(rawValue: preset.indexOfSelectedItem) else { return }
        ratio = nil
        if aspect != .original {
            let crop = aspect.crop(in: size)
            guard min(crop.width, crop.height) >= 16 else {
                preset.selectItem(at: 0)
                NSSound.beep()
                return
            }
            selection = crop
            ratio = selection.width / selection.height
        }
    }

    @objc private func reset() {
        preset.selectItem(at: 0)
        ratio = nil
        selection = CGRect(origin: .zero, size: size)
    }
    @objc private func cancel() { if let window { window.sheetParent?.endSheet(window, returnCode: .cancel) } }
    @objc private func apply() { if let window { window.sheetParent?.endSheet(window, returnCode: .OK) } }

    func present(on parent: NSWindow, chinese: Bool, commit: @escaping (CGRect) -> Void) {
        let sheet = NSPanel(
            contentRect: CGRect(x: 0, y: 0, width: 740, height: 452), styleMask: [.titled],
            backing: .buffered, defer: false)
        let root = NSView(frame: CGRect(x: 0, y: 0, width: 740, height: 452))
        sheet.contentView = root

        let hint = NSTextField(
            labelWithString: chinese
                ? "拖出裁切框，拖动框内移动，拖动角点调整大小" : "Drag to crop, move inside the selection, or resize from a corner")
        hint.translatesAutoresizingMaskIntoConstraints = false
        hint.font = .systemFont(ofSize: 12)
        hint.textColor = .secondaryLabelColor

        readout.translatesAutoresizingMaskIntoConstraints = false

        let stage = NSView()
        stage.translatesAutoresizingMaskIntoConstraints = false
        stage.wantsLayer = true
        stage.layer?.cornerRadius = 10
        stage.layer?.backgroundColor = NSColor(white: 0.09, alpha: 1).cgColor

        self.translatesAutoresizingMaskIntoConstraints = false
        stage.addSubview(self)
        NSLayoutConstraint.activate([
            self.centerXAnchor.constraint(equalTo: stage.centerXAnchor),
            self.centerYAnchor.constraint(equalTo: stage.centerYAnchor),
            self.widthAnchor.constraint(equalToConstant: bounds.width),
            self.heightAnchor.constraint(equalToConstant: bounds.height),
        ])

        preset.translatesAutoresizingMaskIntoConstraints = false
        preset.controlSize = .regular
        preset.addItems(withTitles: [chinese ? "自由裁切" : "Freeform", "16:9", "4:3", "1:1", "9:16"])
        preset.target = self
        preset.action = #selector(choosePreset)

        let restore = StudioButton(
            variant: .subtlePill, title: chinese ? "还原全画面" : "Full Frame", icon: .reset, iconSize: 13.5, showsTitle: true,
            target: self, action: #selector(reset))
        let discard = StudioButton(
            variant: .ghostPill, title: chinese ? "取消" : "Cancel", icon: .close, iconSize: 13.5, showsTitle: true,
            target: self, action: #selector(cancel))
        discard.keyEquivalent = "\u{1b}"
        let confirm = StudioButton(
            variant: .primaryPill, title: chinese ? "应用裁切" : "Apply Crop", icon: .check, iconSize: 13.5, showsTitle: true,
            target: self, action: #selector(apply))
        confirm.keyEquivalent = "\r"

        let leftRow = NSStackView(views: [preset, restore])
        leftRow.translatesAutoresizingMaskIntoConstraints = false
        leftRow.orientation = .horizontal
        leftRow.spacing = StudioSpacing.related

        let rightRow = NSStackView(views: [discard, confirm])
        rightRow.translatesAutoresizingMaskIntoConstraints = false
        rightRow.orientation = .horizontal
        rightRow.spacing = StudioSpacing.related

        let sep = StudioChrome.hairline()

        root.addSubview(hint)
        root.addSubview(readout)
        root.addSubview(stage)
        root.addSubview(sep)
        root.addSubview(leftRow)
        root.addSubview(rightRow)
        NSLayoutConstraint.activate([
            hint.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 16),
            hint.topAnchor.constraint(equalTo: root.topAnchor, constant: 12),
            readout.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -16),
            readout.centerYAnchor.constraint(equalTo: hint.centerYAnchor),

            stage.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 16),
            stage.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -16),
            stage.topAnchor.constraint(equalTo: hint.bottomAnchor, constant: 12),
            stage.bottomAnchor.constraint(equalTo: sep.topAnchor, constant: -12),

            sep.leadingAnchor.constraint(equalTo: root.leadingAnchor),
            sep.trailingAnchor.constraint(equalTo: root.trailingAnchor),
            sep.bottomAnchor.constraint(equalTo: root.bottomAnchor, constant: -StudioSpacing.dockHeight),

            leftRow.leadingAnchor.constraint(equalTo: root.leadingAnchor, constant: 16),
            leftRow.centerYAnchor.constraint(equalTo: root.bottomAnchor, constant: -StudioSpacing.dockHeight / 2),
            rightRow.trailingAnchor.constraint(equalTo: root.trailingAnchor, constant: -16),
            rightRow.centerYAnchor.constraint(equalTo: leftRow.centerYAnchor),
        ])

        parent.beginSheet(sheet) { [self] response in
            if response == .OK { commit(selection) }
        }
    }
}
