import AppKit
import Foundation

/// Validates that raw is a strict http or https URL with a non-empty host.
/// All other schemes (file, javascript, applescript, data, mailto, ...) are rejected.
func validateWebURL(_ raw: String) -> URL? {
    let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else { return nil }
    if trimmed.rangeOfCharacter(from: .controlCharacters) != nil {
        return nil
    }
    guard let components = URLComponents(string: trimmed),
          let scheme = components.scheme?.lowercased(),
          scheme == "http" || scheme == "https",
          let host = components.host,
          !host.isEmpty
    else {
        return nil
    }
    return components.url
}

/// Opens a validated web URL with NSWorkspace on the main thread.
func openWebURL(_ raw: String) -> Int32 {
    guard let url = validateWebURL(raw) else {
        return -1
    }
    return onMain {
        NSWorkspace.shared.open(url) ? 0 : -1
    }
}
