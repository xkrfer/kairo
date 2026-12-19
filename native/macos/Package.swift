// swift-tools-version: 5.9
import Foundation
import PackageDescription

// Command Line Tools on some hosts keep Swift Testing's macro plugin in a
// nested directory that SwiftPM does not load automatically. Point the test
// target at it when present; other toolchains (Xcode) need no extra flag.
var testSwiftSettings: [SwiftSetting] = []
let cltTestingMacros = "/Library/Developer/CommandLineTools/usr/lib/swift/host/plugins/testing/libTestingMacros.dylib"
if FileManager.default.fileExists(atPath: cltTestingMacros) {
    testSwiftSettings.append(.unsafeFlags(["-load-plugin-library", cltTestingMacros]))
}

let package = Package(
    name: "KairoNative",
    platforms: [
        .macOS(.v14),
    ],
    products: [
        .library(
            name: "kairo_macos",
            type: .dynamic,
            targets: ["KairoNative"]
        ),
    ],
    targets: [
        .target(
            name: "KairoNative",
            path: "Sources/KairoNative",
            linkerSettings: [
                .linkedFramework("AppKit"),
                .linkedFramework("ApplicationServices"),
                .linkedFramework("CoreGraphics"),
                .linkedFramework("ScreenCaptureKit"),
                .linkedFramework("Vision"),
                .linkedFramework("AVFoundation"),
                .linkedFramework("Speech"),
                .linkedFramework("Security"),
                .linkedFramework("ServiceManagement"),
                .unsafeFlags(["-Xlinker", "-weak_framework", "-Xlinker", "Translation"]),
            ]
        ),
        .testTarget(
            name: "KairoNativeTests",
            dependencies: ["KairoNative"],
            path: "Tests/KairoNativeTests",
            swiftSettings: testSwiftSettings
        ),
    ]
)
