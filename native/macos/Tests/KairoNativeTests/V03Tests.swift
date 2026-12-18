import Foundation
import ServiceManagement
import Testing
@testable import KairoNative

@Test func keychainRejectsInvalidArguments() {
    #expect(keychainSet(account: "", value: "secret") == -1)
    #expect(keychainSet(account: "account", value: "") == -1)
    #expect(keychainLookup(account: "").error != nil)
    #expect(keychainDelete(account: "") == -1)
    #expect(kairo_keychain_set(nil, nil) == -1)
    #expect(kairo_keychain_delete(nil) == -1)
    var error: UnsafeMutablePointer<CChar>?
    let missing = kairo_keychain_get(nil, &error)
    #expect(missing == nil)
    if let error = error {
        let message = String(cString: error)
        #expect(!message.isEmpty)
        kairo_free_string(error)
    }
}

@Test func keychainRoundTripWithUniqueAccount() {
    let account = "kairo-swift-test-\(UUID().uuidString)"
    let value = "unit-test-placeholder"
    let setCode = kairo_keychain_set(account, value)
    if setCode != 0 {
        // Some headless test hosts have no unlocked login keychain. Parameter
        // validation above still runs deterministically.
        return
    }
    defer { _ = kairo_keychain_delete(account) }
    var error: UnsafeMutablePointer<CChar>?
    let ptr = kairo_keychain_get(account, &error)
    if let error = error {
        kairo_free_string(error)
    }
    if let got = ptr {
        #expect(String(cString: got) == value)
        kairo_free_string(got)
    }
    #expect(kairo_keychain_delete(account) == 0)
    var secondError: UnsafeMutablePointer<CChar>?
    let afterDelete = kairo_keychain_get(account, &secondError)
    #expect(afterDelete == nil)
    if let secondError = secondError {
        kairo_free_string(secondError)
    }
}

@Test func filePickerHelpersEncodePathsAndAllowedTypes() throws {
    let ids = Set(allowedImageContentTypes().map { $0.identifier })
    #expect(ids.contains("public.png"))
    #expect(ids.contains("public.jpeg"))
    #expect(ids.contains("org.webmproject.webp"))
    #expect(ids.contains("public.tiff"))
    #expect(ids.contains("public.heic"))
    let encoded = try #require(encodePathsJSON(["/tmp/a.png", "/tmp/b.jpg"]))
    let decoded = try JSONSerialization.jsonObject(with: Data(encoded.utf8)) as? [String]
    #expect(decoded == ["/tmp/a.png", "/tmp/b.jpg"])
    // Export symbol is present and callable with nil error pointer only through
    // referencing the function without invoking the blocking panel.
    let _: (UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?) -> UnsafeMutablePointer<CChar>? = kairo_pick_image_files
}

@Test func loginItemParameterValidationAndPlistHelpers() throws {
    #expect(kairo_login_item_set(2) == -1)
    #expect(kairo_login_item_set(-1) == -1)
    #expect(kairo_login_item_migrate(2) == -1)
    #expect(try isLegacyKairoAgent(legacyAgent()))
    #expect(try !isLegacyKairoAgent(legacyAgent(label: "other.app")))
    #expect(try !isLegacyKairoAgent(legacyAgent(args: ["/bin/sh", "-c"])))
    #expect(try !isLegacyKairoAgent(legacyAgent(args: ["relative/Kairo"])))
    #expect(try !isLegacyKairoAgent(legacyAgent(args: ["/Applications/Other.app/Contents/MacOS/Other"])))
    #expect(!isLegacyKairoAgent(Data("not a plist".utf8)))
}

private func legacyAgent(label: String = "dev.kairo.app", args: [String] = ["/Applications/Kairo.app/Contents/MacOS/Kairo"]) throws -> Data {
    try PropertyListSerialization.data(fromPropertyList: [
        "Label": label, "ProgramArguments": args, "RunAtLoad": true, "KeepAlive": false
    ] as [String: Any], format: .xml, options: 0)
}

@Test func migrateAndManageLoginItem() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: url) }
    var state = SMAppService.Status.notRegistered
    var oldState = SMAppService.Status.enabled
    var attempts = 0
    let item = MainLoginItem(status: { state }, register: {
        attempts += 1
        if attempts == 1 { throw CocoaError(.fileWriteNoPermission) }
        state = .enabled
    }, unregister: { state = .notRegistered }, legacyURL: url, legacyStatus: { _ in oldState })
    #expect(item.migrate(wasEnabled: true) == 0)
    #expect(attempts == 0)
    try legacyAgent().write(to: url)
    #expect(item.migrate(wasEnabled: true) == -1)
    #expect(FileManager.default.fileExists(atPath: url.path))
    #expect(item.read() == 4)
    #expect(item.migrate(wasEnabled: true) == 0)
    #expect(item.read() == 1)
    #expect(!FileManager.default.fileExists(atPath: url.path))
    #expect(item.set(enabled: true) == 0)
    #expect(attempts == 2)
    #expect(item.set(enabled: false) == 0)
    #expect(item.read() == 0)
    try legacyAgent().write(to: url)
    oldState = .requiresApproval
    #expect(item.migrate(wasEnabled: true) == 0)
    #expect(attempts == 2)
    state = .requiresApproval
    #expect(item.read() == 2)
    #expect(item.set(enabled: true) == 2)
    #expect(attempts == 2)
    #expect(item.set(enabled: false) == 0)
    try legacyAgent(label: "other.app").write(to: url)
    #expect(item.migrate(wasEnabled: true) == 0)
    #expect(FileManager.default.fileExists(atPath: url.path))
    #expect(attempts == 2)
}

@Test func v03CdeclSymbolsAreExported() {
    #expect(kairo_keychain_set(nil, nil) == -1)
    #expect(kairo_keychain_delete(nil) == -1)
    #expect(kairo_login_item_set(2) == -1)
    let status = kairo_login_item_status()
    #expect([-1, 0, 1, 2, 3, 4].contains(status))
    let _: () -> Void = kairo_login_item_open_settings
}

@Test func pendingLoginRegistrationIsNotSuccess() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: url) }
    var state = SMAppService.Status.notRegistered
    let item = MainLoginItem(status: { state }, register: { state = .requiresApproval },
                             unregister: { }, legacyURL: url, legacyStatus: { _ in .enabled })
    try legacyAgent().write(to: url)
    #expect(item.migrate(wasEnabled: true) == 2)
    #expect(item.read() == 2)
    #expect(!FileManager.default.fileExists(atPath: url.path))
    #expect(item.set(enabled: false) == -1) // An unconfirmed change must fail.
    state = .notRegistered
    #expect(item.migrate(wasEnabled: true) == 0)
    #expect(item.read() == 0)
}

@Test func newAppCanRequestRegistrationWhenNotFound() {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    var state = SMAppService.Status.notFound
    let item = MainLoginItem(status: { state }, register: { state = .enabled },
                             unregister: { state = .notRegistered }, legacyURL: url, legacyStatus: { _ in .notFound })
    #expect(item.read() == 3)
    #expect(item.set(enabled: true) == 0)
    #expect(item.read() == 1)
}

@Test func disableLegacyItemAfterMigrationFailure() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: url) }
    try legacyAgent().write(to: url)
    let item = MainLoginItem(status: { .notFound }, register: { throw CocoaError(.fileWriteVolumeReadOnly) },
                             unregister: { Issue.record("No native item to unregister") },
                             legacyURL: url, legacyStatus: { _ in .enabled })
    #expect(item.migrate(wasEnabled: true) == -1)
    #expect(item.read() == 4)
    #expect(item.set(enabled: false) == 0)
    #expect(!FileManager.default.fileExists(atPath: url.path))
    #expect(item.read() == 3)
}
