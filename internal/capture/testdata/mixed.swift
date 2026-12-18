// Generates an original dark-mode Vision replay fixture, never a desktop grab.
import AppKit
import CoreImage
import UniformTypeIdentifiers

let w = 880, h = 4800
let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w*4,
    space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
ctx.setFillColor(CGColor(gray: 0.08, alpha: 1))
ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
NSGraphicsContext.current = NSGraphicsContext(cgContext: ctx, flipped: false)
for i in 0..<13 {
    for (j, value) in ["项目 Kairo", "本机识别", "\(1000+i)"].enumerated() {
        if i == 6 && j == 1 { continue }
        (value as NSString).draw(at: NSPoint(x: 50+300*j, y: h-976-160*i),
             withAttributes: [.font: NSFont.systemFont(ofSize: 30), .foregroundColor: NSColor.white])
    }
}
let filter = CIFilter(name: "CIQRCodeGenerator")!
filter.setValue(Data("Kairo seam 3840".utf8), forKey: "inputMessage")
let code = filter.outputImage!
ctx.interpolationQuality = .none
ctx.setFillColor(CGColor(gray: 1, alpha: 1))
ctx.fill(CGRect(x: 100, y: 620, width: 680, height: 680))
ctx.draw(CIContext().createCGImage(code, from: code.extent)!, in: CGRect(x: 140, y: 660, width: 600, height: 600))
let dest = CGImageDestinationCreateWithURL(URL(fileURLWithPath: CommandLine.arguments[1]) as CFURL, UTType.png.identifier as CFString, 1, nil)!
CGImageDestinationAddImage(dest, ctx.makeImage()!, nil)
precondition(CGImageDestinationFinalize(dest))
