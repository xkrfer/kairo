import AppKit

struct CaptionApplication: Encodable {
    let id: String
    let name: String
}

@_cdecl("kairo_caption_applications")
public func kairo_caption_applications() -> UnsafeMutablePointer<CChar>? {
    let running = NSWorkspace.shared.runningApplications.filter { !$0.isTerminated && $0.processIdentifier > 0 }
    let groups = Dictionary(grouping: running, by: \.bundleIdentifier)
    let choices = groups.compactMap { id, apps -> CaptionApplication? in
        guard let id, !id.isEmpty, apps.count == 1, let app = apps.first,
              app.processIdentifier != getpid(), app.activationPolicy == .regular,
              let name = app.localizedName, !name.isEmpty else { return nil }
        return CaptionApplication(id: id, name: name)
    }.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    guard let data = try? JSONEncoder().encode(choices) else { return nil }
    return strdup(String(decoding: data, as: UTF8.self))
}

@_cdecl("kairo_caption_pid")
public func kairo_caption_pid(_ raw: UnsafePointer<CChar>?) -> Int32 {
    guard let raw else { return -1 }
    let identifier = String(cString: raw)
    let apps = NSRunningApplication.runningApplications(withBundleIdentifier: identifier)
    guard apps.count == 1, let app = apps.first, !app.isTerminated, app.processIdentifier > 0,
          app.processIdentifier != getpid() else { return -1 }
    return app.processIdentifier
}
