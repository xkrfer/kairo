import AppKit

private final class CaptionDocument: NSView {
    override var isFlipped: Bool { true }
}

// Keep the session's text and row offsets in memory, but only create AppKit
// controls for the visible portion of a long video.
@MainActor final class CaptionHistory: NSScrollView {
    typealias Row = CaptionState.Row
    private let document = CaptionDocument()
    private let measure = CaptionGroup()
    private var state: CaptionState?
    private var rows: [Row] = []
    private var starts: [CGFloat] = [0]
    private var heights: [Int: CGFloat] = [:]
    private var groups: [Int: CaptionGroup] = [:]
    private var deferred: [Int: Row] = [:]
    private var retrying = Set<Int>()
    private var updating = false
    private(set) var following = true
    private(set) var unread = 0
    var onScroll: (() -> Void)?
    var retry: ((Int) -> Void)?

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        drawsBackground = false
        borderType = .noBorder
        hasVerticalScroller = true
        scrollerStyle = .overlay
        autohidesScrollers = true
        verticalScrollElasticity = .none
        documentView = document
        contentView.postsBoundsChangedNotifications = true
        NotificationCenter.default.addObserver(self, selector: #selector(scrolled),
            name: NSView.boundsDidChangeNotification, object: contentView)
    }

    required init?(coder: NSCoder) { nil }

    var transcript: String {
        var all = rows
        for row in deferred.values { replace(row, in: &all) }
        return all.map { row in
            if row.translation.isEmpty || row.translation == row.original { return row.original }
            return row.original + "\n" + row.translation
        }.joined(separator: "\n\n")
    }

    func apply(_ next: CaptionState) {
        let reflow = next.style != state?.style || next.chinese != state?.chinese
        let redraw = reflow || next.ended != state?.ended || next.paused != state?.paused || next.offset != state?.offset
        if reflow { heights.removeAll(keepingCapacity: true) }
        else if redraw {
            for row in rows where row.pending || row.translationFailed { heights[row.order] = nil }
        }
        state = next
        var dirty = redraw ? 0 : rows.count
        if let row = next.row {
            if !following && !retrying.contains(row.order) && row.order <= (rows.last?.order ?? 0) &&
                (row.order <= (groups.keys.max() ?? 0) || deferred[row.order] != nil) {
                // A late translation or insertion above the viewport must not
                // displace the sentence being read. Apply it on return to live.
                deferred[row.order] = row
            } else {
                if !row.pending { retrying.remove(row.order) }
                heights[row.order] = nil
                if !following && !row.original.isEmpty && row.order > (rows.last?.order ?? 0) { unread += 1 }
                dirty = min(dirty, replace(row, in: &rows))
            }
        }
        if (next.ended || next.paused) && !deferred.isEmpty {
            let anchor = firstVisible()
            let id = rows.indices.contains(anchor) ? rows[anchor].order : nil
            let delta = contentView.bounds.minY - starts[anchor]
            mergeDeferred()
            layoutRows(from: 0)
            if let id, let i = rows.firstIndex(where: { $0.order == id }) {
                contentView.scroll(to: CGPoint(x: 0, y: starts[i] + delta))
            }
        } else if redraw || next.row != nil {
            layoutRows(from: dirty)
        }
    }

    @discardableResult private func replace(_ row: Row, in list: inout [Row]) -> Int {
        var i = list.count
        while i > 0 && list[i - 1].order >= row.order { i -= 1 }
        if i < list.count && list[i].order == row.order {
            if row.original.isEmpty { list.remove(at: i) } else { list[i] = row }
        } else if !row.original.isEmpty {
            list.insert(row, at: i)
        }
        return i
    }

    @discardableResult private func mergeDeferred() -> Int {
        var first = rows.count
        for row in deferred.values {
            heights[row.order] = nil
            first = min(first, replace(row, in: &rows))
        }
        deferred.removeAll()
        return first
    }

    func resize(to rect: CGRect) {
        guard frame != rect else { return }
        let reflow = frame.width != rect.width
        if reflow { heights.removeAll(keepingCapacity: true) }
        updating = true
        frame = rect
        updating = false
        layoutRows(from: reflow ? 0 : rows.count)
    }

    func followLatest() {
        guard !following else { return }
        following = true
        unread = 0
        layoutRows(from: mergeDeferred())
        onScroll?()
    }

    @objc private func scrolled() {
        guard !updating else { return }
        if contentView.bounds.maxY >= document.frame.height - 2 {
            if !following { followLatest(); return }
        } else { following = false }
        displayRows()
        onScroll?()
    }

    private func firstVisible() -> Int {
        var lo = 0, hi = starts.count - 1
        while lo < hi {
            let mid = (lo + hi) / 2
            if starts[mid + 1] <= contentView.bounds.minY { lo = mid + 1 } else { hi = mid }
        }
        return lo
    }

    private func layoutRows(from index: Int) {
        guard let state, contentSize.width > 0 else { return }
        updating = true
        defer { updating = false }
        let start = min(index, starts.count - 1)
        starts.removeSubrange((start + 1)...)
        for i in start..<rows.count {
            let row = rows[i]
            let h = heights[row.order] ?? measure.configure(row, state: state, width: contentSize.width)
            heights[row.order] = h
            starts.append(starts[i] + h)
        }
        document.frame.size = CGSize(width: contentSize.width, height: max(contentSize.height, starts.last ?? 0))
        if following {
            contentView.scroll(to: CGPoint(x: 0, y: document.frame.height - contentSize.height))
        }
        reflectScrolledClipView(contentView)
        displayRows()
    }

    private func displayRows() {
        guard let state else { return }
        var old = groups
        groups.removeAll(keepingCapacity: true)
        for i in firstVisible()..<rows.count {
            guard starts[i] < contentView.bounds.maxY else { break }
            if following && i < rows.count - 1 && starts[i] < contentView.bounds.minY &&
                starts[i + 1] - contentView.bounds.minY < 36 { continue }
            let row = rows[i]
            let group = old.removeValue(forKey: row.order) ?? CaptionGroup()
            if group.superview == nil { document.addSubview(group) }
            group.frame = CGRect(x: 0, y: starts[i], width: contentSize.width, height: starts[i + 1] - starts[i])
            group.configure(row, state: state, width: contentSize.width)
            group.alphaValue = i == rows.count - 1 || !following ? 1 : 0.84
            group.retry = { [weak self] in
                // An explicit retry should update the selected line even while reading history.
                self?.retrying.insert(row.order)
                self?.deferred.removeValue(forKey: row.order)
                self?.retry?(row.order)
            }
            groups[row.order] = group
        }
        for group in old.values { group.removeFromSuperview() }
    }
}

@MainActor final class CaptionGroup: NSView {
    override var isFlipped: Bool { true }
    private let timestamp = NSTextField(labelWithString: "")
    private let labels = (0..<2).map { _ in CaptionLabel(wrappingLabelWithString: "") }
    private let again = NSButton()
    private let separator = NSView()
    var retry: (() -> Void)?

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        timestamp.font = .monospacedDigitSystemFont(ofSize: 11, weight: .medium)
        timestamp.textColor = .white.withAlphaComponent(0.72)
        addSubview(timestamp)
        for label in labels { addSubview(label) }
        again.target = self
        again.action = #selector(retryTranslation)
        again.isBordered = false
        again.contentTintColor = .white
        addSubview(again)
        separator.wantsLayer = true
        separator.layer?.backgroundColor = NSColor.white.withAlphaComponent(0.13).cgColor
        addSubview(separator)
    }
    required init?(coder: NSCoder) { nil }
    @objc private func retryTranslation() { retry?() }

    @discardableResult func configure(_ row: CaptionState.Row, state: CaptionState, width: CGFloat) -> CGFloat {
        let style = state.style
        let zh = state.chinese
        let live = !state.ended && !state.paused && row.order > state.offset
        let retryable = row.translationFailed && live && style.mode != .original
        let left: CGFloat = width < 400 ? 6 : 62
        let available = max(1, width - left - 10)
        timestamp.isHidden = left < 10
        timestamp.stringValue = String(format: "%02d:%02d", row.seconds / 60, row.seconds % 60)
        timestamp.frame = CGRect(x: 6, y: 13, width: 54, height: 16)
        var lines: [(String, Int, String)] = []
        if style.mode != .translation || (row.translation.isEmpty && (!row.pending || !live)) {
            lines.append((row.original, style.originalSize, style.originalColor))
        }
        if style.mode != .original && (style.mode == .translation || row.translation != row.original) {
            if !row.translation.isEmpty {
                lines.append((row.translation, style.translationSize, style.translationColor))
            } else if row.pending && live {
                lines.append((zh ? "正在翻译…" : "Translating…", 13, "#A6B5C6"))
            }
        }
        if style.reverse { lines.reverse() }
        var y: CGFloat = 8
        for (i, label) in labels.enumerated() {
            label.isHidden = i >= lines.count
            guard !label.isHidden else { continue }
            let (text, size, color) = lines[i]
            let font = NSFont.systemFont(ofSize: CGFloat(size), weight: style.bold ? .bold : .medium)
            var attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: captionColor(color, fallback: .white)]
            if style.outline {
                attrs[.strokeColor] = NSColor.black
                attrs[.strokeWidth] = -4.5
            }
            label.attributedStringValue = NSAttributedString(string: text, attributes: attrs)
            let box = CGRect(x: 0, y: 0, width: available, height: 1_000_000)
            var height = ceil(label.cell!.cellSize(forBounds: box).height)
            if row.pending && row.translation.isEmpty && live && size == 13 {
                height = max(height, ceil(CGFloat(style.translationSize) * 1.25))
            }
            label.frame = CGRect(x: left, y: y, width: available, height: height)
            y += height + 2
        }
        again.isHidden = !retryable
        if retryable {
            again.attributedTitle = NSAttributedString(string: zh ? "翻译失败 · 重试" : "Translation failed · Retry",
                attributes: [.foregroundColor: NSColor.white, .font: NSFont.systemFont(ofSize: 12, weight: .medium)])
            again.frame = CGRect(x: left, y: y, width: min(available, 170), height: 22)
            y += 22
        }
        toolTip = row.polishFailed ? (zh ? "润色失败，使用原文" : "Editing failed; showing original") : nil
        separator.frame = CGRect(x: 6, y: y + 4, width: max(1, width - 12), height: 1)
        return y + 5
    }
}
