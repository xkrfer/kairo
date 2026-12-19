import AppKit

@_cdecl("kairo_caption_pid")
public func kairo_caption_pid(_ raw: UnsafePointer<CChar>?) -> Int32 {
    guard let raw else { return -1 }
    let identifier = String(cString: raw)
    let apps = NSRunningApplication.runningApplications(withBundleIdentifier: identifier)
    guard apps.count == 1, let app = apps.first, !app.isTerminated, app.processIdentifier > 0,
          app.processIdentifier != getpid() else { return -1 }
    return app.processIdentifier
}
