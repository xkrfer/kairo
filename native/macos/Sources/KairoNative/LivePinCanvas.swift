import AVKit
import AppKit
import CoreImage
import CoreMedia
import CoreVideo
import QuartzCore

/// GPU zero-copy video host with two mutually exclusive render paths:
///
/// - Full-frame sources (single window / whole display) enqueue
///   `CMSampleBuffer`s on `AVSampleBufferDisplayLayer`.
/// - Shared-stream sub-regions bind the frame's `IOSurface` on a plain
///   `CALayer` via `contents` + `contentsRect` (never assigned to the
///   sample-buffer layer).
///
/// Both paths share one Y-flip convention: `normalizedRect` is top-left in
/// source-image coordinates, while `CALayer.contentsRect` is bottom-left,
/// so the crop rect is flipped (`y = 1 - (r.y + r.h)`) before assignment.
/// Opacity applies ONLY to this view (`alphaValue`), never to panel chrome.
@MainActor final class LivePinCanvasView: NSView {
    /// 0.15...1.0, clamped on every write.
    var contentOpacity: Double = 1.0 {
        didSet {
            contentOpacity = clampLivePinOpacity(contentOpacity)
            alphaValue = CGFloat(contentOpacity)
        }
    }
    var normalizedRect: LivePinNormalizedRect = .full {
        didSet { applyCrop() }
    }
    /// Normalized sub-rect (top-left, 0...1) within the current CVPixelBuffer
    /// where ScreenCaptureKit actually drew the source content (from
    /// SCStreamFrameInfo.contentRect). Eliminates black letterbox/pillarbox
    /// padding on windows where contentScale < 1 (e.g. Chrome on secondary displays).
    var contentBounds: LivePinNormalizedRect = .full
    var cornerRadius: CGFloat = 10 {
        didSet { applyChrome() }
    }

    let displayLayer = AVSampleBufferDisplayLayer()
    /// Plain layer for IOSurface rendering. `contentsRect` for an IOSurface
    /// uses top-left unit coordinates (matching pixel row 0 at top).
    let cropLayer = CALayer()
    /// Retains the currently displayed CVPixelBuffer so ScreenCaptureKit's
    /// IOSurface pool rotates to a fresh surface for the next frame instead
    /// of overwriting the surface CoreAnimation is actively scanning out.
    private var retainedPixelBuffer: CVPixelBuffer?
    private var retainedCGImage: CGImage?
    private var lastSurfaceID: IOSurfaceID = 0

    /// Number of frames presented (diagnostics/tests).
    private(set) var presentedFrames = 0
    /// Whether the crop path (vs sample-buffer path) rendered the last frame.
    private(set) var lastFrameUsedCropPath = false

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        displayLayer.videoGravity = .resizeAspect
        displayLayer.backgroundColor = NSColor.black.cgColor
        cropLayer.backgroundColor = NSColor.black.cgColor
        cropLayer.contentsGravity = .resize
        cropLayer.isHidden = true
        layer?.addSublayer(displayLayer)
        layer?.addSublayer(cropLayer)
        applyChrome()
    }

    required init?(coder: NSCoder) { fatalError() }

    override func layout() {
        super.layout()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        displayLayer.frame = bounds
        cropLayer.frame = bounds
        CATransaction.commit()
    }

    private func applyChrome() {
        layer?.cornerRadius = cornerRadius
        layer?.masksToBounds = true
        layer?.borderWidth = 1
        layer?.borderColor = NSColor.white.withAlphaComponent(0.18).cgColor
    }

    private func applyCrop() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        let eff = LivePinCropMath.effectiveRect(crop: normalizedRect, contentBounds: contentBounds)
        cropLayer.contentsRect = LivePinCropMath.flippedContentsRect(eff)
        CATransaction.commit()
    }

    private func showSamplePath() {
        displayLayer.isHidden = false
        cropLayer.isHidden = true
    }

    private func showCropPath() {
        displayLayer.isHidden = true
        cropLayer.isHidden = false
    }

    /// Bind an IOSurface (full-frame or sub-region) directly to `cropLayer`
    /// for guaranteed immediate GPU zero-copy presentation.
    func bindCrop(surface: IOSurface, normalizedRect: LivePinNormalizedRect,
                  contentBounds: LivePinNormalizedRect = .full,
                  pixelBuffer: CVPixelBuffer? = nil) {
        self.normalizedRect = normalizedRect
        self.contentBounds = contentBounds.clamped()
        if let pixelBuffer {
            retainedPixelBuffer = pixelBuffer
        }
        retainedCGImage = nil
        let eff = LivePinCropMath.effectiveRect(crop: normalizedRect, contentBounds: self.contentBounds)
        let surfaceID = IOSurfaceGetID(surface)
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        showCropPath()
        // If ScreenCaptureKit recycles the same IOSurface ID, clear first so
        // CoreAnimation never short-circuits pointer-equal contents updates.
        if surfaceID != 0 && surfaceID == lastSurfaceID {
            cropLayer.contents = nil
        }
        cropLayer.contents = surface
        cropLayer.contentsRect = LivePinCropMath.flippedContentsRect(eff)
        CATransaction.commit()
        lastSurfaceID = surfaceID
        lastFrameUsedCropPath = normalizedRect.clamped() != .full
        presentedFrames += 1
    }

    /// Presents a hardware-composited CGImage (used by L2 fixed-Space capture).
    /// `SLSHWCaptureWindowListInRect` already crops to the exact region, so
    /// `contentsRect` is always unit full-frame.
    func setCGImage(_ image: CGImage) {
        retainedCGImage = image
        retainedPixelBuffer = nil
        lastSurfaceID = 0
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        showCropPath()
        cropLayer.contents = image
        cropLayer.contentsRect = CGRect(x: 0, y: 0, width: 1, height: 1)
        CATransaction.commit()
        lastFrameUsedCropPath = false
        presentedFrames += 1
    }

    func setFrame(pixelBuffer: CVPixelBuffer, surface: IOSurface?,
                  contentBounds: LivePinNormalizedRect = .full) {
        let cropped = normalizedRect.clamped()
        if let surface {
            bindCrop(surface: surface, normalizedRect: cropped,
                     contentBounds: contentBounds, pixelBuffer: pixelBuffer)
            return
        }
        guard cropped == .full else { return }
        presentedFrames += 1
        lastFrameUsedCropPath = false
        showSamplePath()
        var format: CMVideoFormatDescription?
        let status = CMVideoFormatDescriptionCreateForImageBuffer(
            allocator: kCFAllocatorDefault, imageBuffer: pixelBuffer, formatDescriptionOut: &format)
        guard status == noErr, let format else { return }
        var timing = CMSampleTimingInfo(
            duration: .invalid, presentationTimeStamp: .invalid, decodeTimeStamp: .invalid)
        var buffer: CMSampleBuffer?
        guard CMSampleBufferCreateReadyWithImageBuffer(
            allocator: kCFAllocatorDefault, imageBuffer: pixelBuffer,
            formatDescription: format, sampleTiming: &timing,
            sampleBufferOut: &buffer) == noErr, let buffer else { return }
        // AVSampleBufferDisplayLayer requires DisplayImmediately when PTS is
        // invalid; otherwise frames are never painted and stay solid black.
        if let attachments = CMSampleBufferGetSampleAttachmentsArray(buffer, createIfNecessary: true),
           CFArrayGetCount(attachments) > 0 {
            let dict = unsafeBitCast(CFArrayGetValueAtIndex(attachments, 0), to: CFMutableDictionary.self)
            CFDictionarySetValue(
                dict,
                Unmanaged.passUnretained(kCMSampleAttachmentKey_DisplayImmediately).toOpaque(),
                Unmanaged.passUnretained(kCFBooleanTrue).toOpaque())
        }
        displayLayer.sampleBufferRenderer.enqueue(buffer)
    }
}

/// Frozen-frame placeholder shown in `sourceLost`: last frame, grayscaled.
@MainActor final class LivePinLostView: NSView {
    static func make(pixelBuffer: CVPixelBuffer?, cgImage: CGImage? = nil,
                     normalizedRect: LivePinNormalizedRect = .full,
                     cornerRadius: CGFloat) -> LivePinLostView {
        let view = LivePinLostView(frame: .zero)
        view.wantsLayer = true
        view.layer?.cornerRadius = cornerRadius
        view.layer?.masksToBounds = true
        if let pixelBuffer, let surface = CVPixelBufferGetIOSurface(pixelBuffer)?.takeUnretainedValue() {
            view.layer?.contents = surface
            // Same Y-flip as the live crop path.
            view.layer?.contentsRect = LivePinCropMath.flippedContentsRect(normalizedRect)
        } else if let cgImage {
            view.layer?.contents = cgImage
            view.layer?.contentsRect = CGRect(x: 0, y: 0, width: 1, height: 1)
        } else {
            view.layer?.backgroundColor = NSColor.darkGray.cgColor
            view.alphaValue = 0.45
        }
        if let filter = CIFilter(name: "CIColorControls") {
            filter.setValue(0.0, forKey: "inputSaturation")
            filter.setValue(-0.05, forKey: "inputBrightness")
            view.layer?.filters = [filter]
        }
        return view
    }

    func setMessage(_ text: String) {
        let label = NSTextField(wrappingLabelWithString: text)
        label.alignment = .center
        label.font = .systemFont(ofSize: 13, weight: .semibold)
        label.textColor = .white
        label.translatesAutoresizingMaskIntoConstraints = false
        addSubview(label)
        NSLayoutConstraint.activate([
            label.centerXAnchor.constraint(equalTo: centerXAnchor),
            label.centerYAnchor.constraint(equalTo: centerYAnchor),
            label.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 16),
            label.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -16),
        ])
    }
}

// MARK: - Pure helpers (unit-tested)

/// Pure crop helpers shared by the canvas paths (nonisolated for tests).
enum LivePinCropMath {
    /// Maps a source-relative top-left normalized crop into the pixel buffer's
    /// actual `contentBounds` (derived from `SCStreamFrameInfo.contentRect`).
    static func effectiveRect(crop: LivePinNormalizedRect,
                              contentBounds: LivePinNormalizedRect) -> LivePinNormalizedRect {
        let c = crop.clamped()
        let b = contentBounds.clamped()
        return LivePinNormalizedRect(
            x: b.x + c.x * b.w,
            y: b.y + c.y * b.h,
            w: c.w * b.w,
            h: c.h * b.h
        ).clamped()
    }

    /// CALayer contentsRect (bottom-left origin, empirically verified on macOS
    /// with SCStream IOSurfaces) for a top-left normalized rect.
    static func flippedContentsRect(_ r: LivePinNormalizedRect) -> CGRect {
        let c = r.clamped()
        return CGRect(x: c.x, y: 1.0 - (c.y + c.h), width: c.w, height: c.h)
    }
}

enum LivePinCanvasMath {
    /// Normalized rect for a pixel rect inside a source of the given size.
    static func normalized(pixelRect: CGRect, sourceWidth: Double, sourceHeight: Double) -> LivePinNormalizedRect {
        guard sourceWidth > 0, sourceHeight > 0 else { return .full }
        let r = LivePinNormalizedRect(
            x: pixelRect.minX / sourceWidth,
            y: pixelRect.minY / sourceHeight,
            w: pixelRect.width / sourceWidth,
            h: pixelRect.height / sourceHeight)
        return r.clamped()
    }

    /// Aspect-preserving pin size for a source aspect ratio.
    static func fitSize(width: CGFloat, height: CGFloat, aspect: CGFloat) -> CGSize {
        guard aspect > 0, width > 0, height > 0 else { return CGSize(width: width, height: height) }
        let current = width / height
        if current > aspect {
            return CGSize(width: (height * aspect).rounded(), height: height)
        }
        return CGSize(width: width, height: (width / aspect).rounded())
    }

    /// CG top-left logical point (Go) -> AppKit bottom-left point (NSWindow).
    /// `primaryHeight` is the primary display height in points; CG display
    /// bounds are expressed on the primary display's coordinate space.
    static func appKitPoint(cgX: Double, cgY: Double, primaryHeight: Double) -> CGPoint {
        CGPoint(x: cgX, y: primaryHeight - cgY)
    }
}
