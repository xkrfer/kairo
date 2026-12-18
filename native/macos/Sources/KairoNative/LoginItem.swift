import Foundation
import ServiceManagement

// The legacy plist is only used to migrate installations that opted in.
// Never use its executable path to register or launch an application.
func isLegacyKairoAgent(_ data: Data) -> Bool {
    guard let object = try? PropertyListSerialization.propertyList(from: data, format: nil),
          let dict = object as? [String: Any], dict.count == 4,
          dict["Label"] as? String == "dev.kairo.app",
          dict["RunAtLoad"] as? Bool == true, dict["KeepAlive"] as? Bool == false,
          let args = dict["ProgramArguments"] as? [String], args.count == 1,
          let path = args.first, path.hasPrefix("/"), path.hasSuffix("/Kairo"),
          path.rangeOfCharacter(from: .controlCharacters) == nil else { return false }
    return true
}

struct MainLoginItem {
    let status: () -> SMAppService.Status
    let register: () throws -> Void
    let unregister: () throws -> Void
    let legacyURL: URL
    let legacyStatus: (URL) -> SMAppService.Status

    static var current: MainLoginItem? {
        guard Bundle.main.bundleIdentifier == "dev.kairo.app",
              Bundle.main.bundleURL.pathExtension == "app" else { return nil }
        return MainLoginItem(
            status: { SMAppService.mainApp.status },
            register: {
                let url = Bundle.main.bundleURL
                guard !url.pathComponents.contains("AppTranslocation"),
                      try url.resourceValues(forKeys: [.volumeIsReadOnlyKey]).volumeIsReadOnly != true else {
                    throw CocoaError(.fileWriteVolumeReadOnly)
                }
                try SMAppService.mainApp.register()
            },
            unregister: { try SMAppService.mainApp.unregister() },
            legacyURL: FileManager.default.homeDirectoryForCurrentUser
                .appendingPathComponent("Library/LaunchAgents/dev.kairo.app.plist"),
            legacyStatus: { SMAppService.statusForLegacyPlist(at: $0) }
        )
    }

    // Only a confirmed legacy registration counts as active after a failed
    // migration. Saving other preferences must not discard that opt-in.
    func read() -> Int32 {
        let current = status()
        switch current {
        case .notRegistered, .notFound:
            do {
                if try hasLegacyAgent() {
                    switch legacyStatus(legacyURL) {
                    case .enabled: return 4
                    case .requiresApproval: break
                    default: return -1
                    }
                }
            } catch { return -1 }
            return current == .notFound ? 3 : 0
        case .enabled: return 1
        case .requiresApproval: return 2
        @unknown default: return -1
        }
    }

    func hasLegacyAgent() throws -> Bool {
        guard FileManager.default.fileExists(atPath: legacyURL.path) else { return false }
        let attributes = try legacyURL.resourceValues(forKeys: [.isRegularFileKey, .isSymbolicLinkKey])
        guard attributes.isRegularFile == true, attributes.isSymbolicLink != true else { return false }
        return isLegacyKairoAgent(try Data(contentsOf: legacyURL))
    }

    // A preference alone is not consent to re-register an item removed in
    // System Settings. Only the old agent triggers a one-time migration.
    func migrate(wasEnabled: Bool) -> Int32 {
        do {
            guard try hasLegacyAgent() else { return 0 }
            let current = status()
            if wasEnabled && (current == .notRegistered || current == .notFound) {
                switch legacyStatus(legacyURL) {
                case .enabled: return set(enabled: true)
                case .requiresApproval: break // Respect the user's previous denial.
                default: return -1 // Leave an unconfirmed agent intact for retry.
                }
            }
            try FileManager.default.removeItem(at: legacyURL)
            return current == .requiresApproval ? 2 : 0
        } catch { return -1 }
    }

    // Set returns 0 only after the requested state is confirmed. macOS can
    // require approval even when register() succeeded or threw an error.
    func set(enabled: Bool) -> Int32 {
        let before = status()
        do {
            // A fresh app may report notFound before its first registration.
            if enabled && (before == .notRegistered || before == .notFound) {
                try register()
            } else if !enabled && (before == .enabled || before == .requiresApproval) {
                try unregister()
            }
        } catch {
            if enabled && (error as NSError).code == kSMErrorLaunchDeniedByUser && status() == before {
                return 2
            }
            if status() == before { return -1 }
        }
        let after = status()
        let pending = enabled && after == .requiresApproval
        let legacyOnly = !enabled && before == .notFound && after == .notFound && read() == 4
        guard pending || legacyOnly || after == (enabled ? .enabled : .notRegistered) else { return -1 }
        do {
            if try hasLegacyAgent() { try FileManager.default.removeItem(at: legacyURL) }
        } catch { return -1 }
        return pending ? 2 : 0
    }
}
