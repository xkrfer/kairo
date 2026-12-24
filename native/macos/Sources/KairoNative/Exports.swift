import Darwin
import Foundation
import ServiceManagement

private func writeError(_ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?, _ message: String) {
    guard let outError = outError else { return }
    outError.pointee = strdup(message)
}

private func sanitizedMessage(_ error: Error) -> String {
    if let failure = error as? CaptureFailure {
        return failure.message
    }
    if let failure = error as? VisionFailure {
        return failure.message
    }
    return "native bridge operation failed"
}

@_cdecl("kairo_capture_display")
public func kairo_capture_display(
    _ displayID: UInt32,
    _ outWidth: UnsafeMutablePointer<Int32>?,
    _ outHeight: UnsafeMutablePointer<Int32>?,
    _ outScale: UnsafeMutablePointer<Double>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutableRawPointer? {
    captureFrame(displayID, false, outWidth, outHeight, outScale, outError)
}

@_cdecl("kairo_capture_scroll_frame")
public func kairo_capture_scroll_frame(
    _ displayID: UInt32, _ outWidth: UnsafeMutablePointer<Int32>?, _ outHeight: UnsafeMutablePointer<Int32>?,
    _ outScale: UnsafeMutablePointer<Double>?, _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutableRawPointer? {
    captureFrame(displayID, true, outWidth, outHeight, outScale, outError)
}

private func captureFrame(
    _ displayID: UInt32, _ excludeKairo: Bool,
    _ outWidth: UnsafeMutablePointer<Int32>?, _ outHeight: UnsafeMutablePointer<Int32>?,
    _ outScale: UnsafeMutablePointer<Double>?, _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutableRawPointer? {
    outError?.pointee = nil
    do {
        let frame = try captureDisplay(displayID: displayID, excludeKairo: excludeKairo)
        outWidth?.pointee = frame.width
        outHeight?.pointee = frame.height
        outScale?.pointee = frame.scale
        return frame.buffer
    } catch {
        writeError(outError, sanitizedMessage(error))
        return nil
    }
}

@_cdecl("kairo_free_buffer")
public func kairo_free_buffer(_ pointer: UnsafeMutableRawPointer?) {
    free(pointer)
}

@_cdecl("kairo_free_string")
public func kairo_free_string(_ pointer: UnsafeMutablePointer<CChar>?) {
    free(pointer)
}

@_cdecl("kairo_ocr_recognize")
public func kairo_ocr_recognize(
    _ rgba: UnsafeRawPointer?,
    _ width: Int32,
    _ height: Int32,
    _ outJSON: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> Int32 {
    runOCR(rgba, width, height, outJSON, outError, correctLanguage: true)
}

@_cdecl("kairo_ocr_code")
public func kairo_ocr_code(
    _ rgba: UnsafeRawPointer?,
    _ width: Int32,
    _ height: Int32,
    _ outJSON: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> Int32 {
    runOCR(rgba, width, height, outJSON, outError, correctLanguage: false)
}

@_cdecl("kairo_privacy_scan")
public func kairo_privacy_scan(
    _ rgba: UnsafeRawPointer?,
    _ width: Int32,
    _ height: Int32,
    _ outJSON: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> Int32 {
    outJSON?.pointee = nil
    outError?.pointee = nil
    guard let rgba = rgba else {
        writeError(outError, "privacy: empty image buffer")
        return -1
    }
    do {
        let data = try scanPrivacyImage(rgba: rgba, width: width, height: height)
        guard let string = String(data: data, encoding: .utf8) else {
            writeError(outError, "privacy: invalid JSON encoding")
            return -1
        }
        outJSON?.pointee = strdup(string)
        return 0
    } catch {
        writeError(outError, sanitizedMessage(error))
        return -1
    }
}

@_cdecl("kairo_privacy_semantic")
public func kairo_privacy_semantic(
    _ linesJSON: UnsafePointer<CChar>?,
    _ outJSON: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> Int32 {
    outJSON?.pointee = nil
    outError?.pointee = nil
    guard let linesJSON = linesJSON else {
        writeError(outError, "privacy semantic: empty input")
        return -1
    }
    let data = scanPrivacySemantic(linesJSON: String(cString: linesJSON))
    guard let string = String(data: data, encoding: .utf8) else {
        writeError(outError, "privacy semantic: invalid JSON encoding")
        return -1
    }
    outJSON?.pointee = strdup(string)
    return 0
}

private func runOCR(
    _ rgba: UnsafeRawPointer?, _ width: Int32, _ height: Int32,
    _ outJSON: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?, correctLanguage: Bool
) -> Int32 {
    outJSON?.pointee = nil
    outError?.pointee = nil
    guard let rgba = rgba else {
        writeError(outError, "ocr: empty image buffer")
        return -1
    }
    do {
        let data = try recognizeImage(rgba: rgba, width: width, height: height, correctLanguage: correctLanguage)
        guard let string = String(data: data, encoding: .utf8) else {
            writeError(outError, "ocr: invalid JSON encoding")
            return -1
        }
        outJSON?.pointee = strdup(string)
        return 0
    } catch {
        writeError(outError, sanitizedMessage(error))
        return -1
    }
}

@_cdecl("kairo_copy_selected_text")
public func kairo_copy_selected_text(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    kairo_read_selection(outError, nil)
}

@_cdecl("kairo_read_selection")
public func kairo_read_selection(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?,
    _ outID: UnsafeMutablePointer<UInt64>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    outID?.pointee = 0
    let result = selectedTextResult(outID: outID)
    if result.permissionDenied {
        writeError(outError, "accessibility permission denied")
        return nil
    }
    return strdup(result.text) ?? strdup("")
}

@_cdecl("kairo_permission_status")
public func kairo_permission_status(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    do {
        let data = try permissionStatusJSON()
        guard let string = String(data: data, encoding: .utf8) else {
            writeError(outError, "permission status unavailable")
            return nil
        }
        return strdup(string)
    } catch {
        writeError(outError, "permission status unavailable")
        return nil
    }
}

@_cdecl("kairo_open_permission_settings")
public func kairo_open_permission_settings(_ kind: Int32) -> Int32 {
    return openPermissionSettings(kind: kind)
}

@_cdecl("kairo_send_copy")
public func kairo_send_copy() -> Int32 {
    return sendCopyKeystroke()
}

@_cdecl("kairo_ax_element_rect_at")
public func kairo_ax_element_rect_at(
    _ x: Double,
    _ y: Double,
    _ outX: UnsafeMutablePointer<Double>?,
    _ outY: UnsafeMutablePointer<Double>?,
    _ outW: UnsafeMutablePointer<Double>?,
    _ outH: UnsafeMutablePointer<Double>?
) -> Int32 {
    guard let rect = axElementRectAt(x: x, y: y) else {
        return -1
    }
    outX?.pointee = Double(rect.origin.x)
    outY?.pointee = Double(rect.origin.y)
    outW?.pointee = Double(rect.size.width)
    outH?.pointee = Double(rect.size.height)
    return 0
}

@_cdecl("kairo_clipboard_change_count")
public func kairo_clipboard_change_count() -> Int64 {
    return Int64(clipboardChangeCount())
}

@_cdecl("kairo_clipboard_snapshot")
public func kairo_clipboard_snapshot(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    do {
        let data = try clipboardSnapshotJSON()
        guard let string = String(data: data, encoding: .utf8) else {
            writeError(outError, "clipboard snapshot unavailable")
            return nil
        }
        return strdup(string)
    } catch {
        writeError(outError, "clipboard snapshot unavailable")
        return nil
    }
}

@_cdecl("kairo_clipboard_restore")
public func kairo_clipboard_restore(_ json: UnsafePointer<CChar>?) -> Int32 {
    guard let json = json else {
        return -1
    }
    return restoreClipboardJSON(String(cString: json))
}

@_cdecl("kairo_clipboard_write_text")
public func kairo_clipboard_write_text(_ text: UnsafePointer<CChar>?) -> Int32 {
    guard let text = text else {
        return -1
    }
    return clipboardWriteText(String(cString: text))
}

@_cdecl("kairo_clipboard_write_png")
public func kairo_clipboard_write_png(
    _ rgba: UnsafeRawPointer?,
    _ width: Int32,
    _ height: Int32
) -> Int32 {
    return clipboardWritePNG(rgba: rgba, width: width, height: height)
}

@_cdecl("kairo_clipboard_sample")
public func kairo_clipboard_sample(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    let json = onMain { MainActor.assumeIsolated { ClipboardWatcher.shared.sampleJSON() } }
    guard let json else { return strdup("") }
    return strdup(json)
}

@_cdecl("kairo_clipboard_suppress")
public func kairo_clipboard_suppress(_ enabled: Int32) {
    onMain {
        MainActor.assumeIsolated {
            ClipboardWatcher.shared.setSuppressed(enabled != 0)
        }
    }
}

@_cdecl("kairo_clipboard_sync_baseline")
public func kairo_clipboard_sync_baseline(_ changeCount: Int64) {
    onMain {
        MainActor.assumeIsolated {
            ClipboardWatcher.shared.syncBaseline(Int(changeCount))
        }
    }
}

@_cdecl("kairo_clip_history_write")
public func kairo_clip_history_write(_ json: UnsafePointer<CChar>?) -> Int32 {
    guard let json else { return -1 }
    let raw = String(cString: json)
    guard let data = raw.data(using: .utf8),
          let payload = try? JSONDecoder().decode(HistoryWritePayload.self, from: data) else {
        return -1
    }
    return onMain {
        MainActor.assumeIsolated {
            ClipboardWatcher.shared.writeHistory(payload) ? 0 : -1
        }
    }
}

@_cdecl("kairo_frontmost_pid")
public func kairo_frontmost_pid() -> Int32 {
    return PasteAction.frontmostPID()
}

@_cdecl("kairo_paste_to_pid")
public func kairo_paste_to_pid(_ pid: Int32) -> Int32 {
    return PasteAction.pasteToPID(pid)
}

@_cdecl("kairo_system_locale")
public func kairo_system_locale() -> UnsafeMutablePointer<CChar>? {
    return strdup(systemLocale())
}


@_cdecl("kairo_list_windows")
public func kairo_list_windows(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    do {
        let data = try listVisibleWindowsJSON()
        guard let string = String(data: data, encoding: .utf8) else {
            writeError(outError, "window list unavailable")
            return nil
        }
        return strdup(string)
    } catch {
        writeError(outError, "window list unavailable")
        return nil
    }
}

@_cdecl("kairo_clipboard_read_png")
public func kairo_clipboard_read_png(
    _ outWidth: UnsafeMutablePointer<Int32>?,
    _ outHeight: UnsafeMutablePointer<Int32>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutableRawPointer? {
    outError?.pointee = nil
    let result = clipboardReadPNG()
    guard let buffer = result.buffer else {
        outWidth?.pointee = 0
        outHeight?.pointee = 0
        return nil
    }
    outWidth?.pointee = result.width
    outHeight?.pointee = result.height
    return buffer
}

@_cdecl("kairo_tts_speak")
public func kairo_tts_speak(
    _ text: UnsafePointer<CChar>?,
    _ language: UnsafePointer<CChar>?
) -> Int32 {
    guard let text = text else {
        return -1
    }
    let languageTag = language.map { String(cString: $0) } ?? ""
    return ttsSpeak(String(cString: text), language: languageTag)
}

@_cdecl("kairo_tts_stop")
public func kairo_tts_stop() -> Int32 {
    return ttsStop()
}

@_cdecl("kairo_open_url")
public func kairo_open_url(_ url: UnsafePointer<CChar>?) -> Int32 {
    guard let url = url else {
        return -1
    }
    return openWebURL(String(cString: url))
}

@_cdecl("kairo_translate_text")
public func kairo_translate_text(
    _ text: UnsafePointer<CChar>?,
    _ sourceLang: UnsafePointer<CChar>?,
    _ targetLang: UnsafePointer<CChar>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    guard let text = text else {
        writeError(outError, "translate: empty text")
        return nil
    }
    let src = sourceLang.map { String(cString: $0) } ?? ""
    let tgt = targetLang.map { String(cString: $0) } ?? ""
    let result = systemTranslate(text: String(cString: text), sourceTag: src, targetTag: tgt)
    if let err = result.error {
        writeError(outError, err)
        return nil
    }
    guard let translated = result.text else {
        writeError(outError, "translate: empty response")
        return nil
    }
    return strdup(translated)
}

@_cdecl("kairo_keychain_set")
public func kairo_keychain_set(
    _ account: UnsafePointer<CChar>?,
    _ value: UnsafePointer<CChar>?
) -> Int32 {
    guard let account = account, let value = value else {
        return -1
    }
    return keychainSet(account: String(cString: account), value: String(cString: value))
}

@_cdecl("kairo_keychain_get")
public func kairo_keychain_get(
    _ account: UnsafePointer<CChar>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    guard let account = account else {
        writeError(outError, "keychain: invalid account")
        return nil
    }
    let result = keychainLookup(account: String(cString: account))
    if let error = result.error {
        writeError(outError, error)
        return nil
    }
    guard let value = result.value else {
        return nil
    }
    return strdup(value)
}

@_cdecl("kairo_keychain_delete")
public func kairo_keychain_delete(_ account: UnsafePointer<CChar>?) -> Int32 {
    guard let account = account else {
        return -1
    }
    return keychainDelete(account: String(cString: account))
}

@_cdecl("kairo_pick_image_files")
public func kairo_pick_image_files(
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    let result = pickImageFiles()
    if let error = result.error {
        writeError(outError, error)
        return nil
    }
    return strdup(result.pathsJSON ?? "[]")
}

@_cdecl("kairo_save_image_panel")
public func kairo_save_image_panel(
    _ defaultName: UnsafePointer<CChar>?,
    _ defaultDir: UnsafePointer<CChar>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    let name = defaultName.map { String(cString: $0) } ?? ""
    let dir = defaultDir.map { String(cString: $0) } ?? ""
    let result = saveImagePanel(defaultName: name, defaultDir: dir)
    if let error = result.error {
        writeError(outError, error)
        return nil
    }
    return strdup(result.path ?? "")
}

@_cdecl("kairo_pick_directory")
public func kairo_pick_directory(
    _ defaultDir: UnsafePointer<CChar>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> UnsafeMutablePointer<CChar>? {
    outError?.pointee = nil
    let dir = defaultDir.map { String(cString: $0) } ?? ""
    let result = pickDirectory(defaultDir: dir)
    if let error = result.error {
        writeError(outError, error)
        return nil
    }
    return strdup(result.path ?? "")
}

@_cdecl("kairo_reveal_in_finder")
public func kairo_reveal_in_finder(_ path: UnsafePointer<CChar>?) -> Int32 {
    guard let path = path else { return -1 }
    return revealInFinder(path: String(cString: path))
}

@_cdecl("kairo_login_item_status")
public func kairo_login_item_status() -> Int32 {
    onMain { MainLoginItem.current?.read() ?? -1 }
}

@_cdecl("kairo_login_item_set")
public func kairo_login_item_set(_ enabled: Int32) -> Int32 {
    guard enabled == 0 || enabled == 1 else { return -1 }
    return onMain { MainLoginItem.current?.set(enabled: enabled == 1) ?? -1 }
}

@_cdecl("kairo_login_item_migrate")
public func kairo_login_item_migrate(_ enabled: Int32) -> Int32 {
    guard enabled == 0 || enabled == 1 else { return -1 }
    // A standalone development binary is not the login item, and must not
    // touch the installed application's legacy registration.
    return onMain { MainLoginItem.current?.migrate(wasEnabled: enabled == 1) ?? 0 }
}

@_cdecl("kairo_login_item_open_settings")
public func kairo_login_item_open_settings() {
    onMain { SMAppService.openSystemSettingsLoginItems() }
}

// MARK: - Live Pin (L1)

private func livePinStrdup(_ string: String) -> UnsafeMutablePointer<CChar>? {
    strdup(string)
}


// Live Pin main-thread helpers. Fire-and-forget calls dispatch async;
// result-returning calls wait with a bounded timeout so a headless test
// process without an AppKit runloop cannot deadlock forever. In the app
// the main runloop answers within milliseconds.
private func livePinAsync(_ body: @escaping () -> Void) {
    if Thread.isMainThread {
        body()
        return
    }
    DispatchQueue.main.async(execute: body)
}

private func livePinSync<T>(_ fallback: T, _ body: @escaping () -> T) -> T {
    if Thread.isMainThread {
        return body()
    }
    let semaphore = DispatchSemaphore(value: 0)
    var result: T?
    DispatchQueue.main.async {
        result = body()
        semaphore.signal()
    }
    if semaphore.wait(timeout: .now() + 3) == .timedOut {
        return fallback
    }
    return result ?? fallback
}

@_cdecl("kairo_live_pin_set_callbacks")
public func kairo_live_pin_set_callbacks(
    _ onStateChange: LivePinStateChanged?,
    _ onFreezePin: LivePinFreezePin?
) {
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.onStateChange = onStateChange
            LivePinManager.shared.onFreezePin = onFreezePin
        }
    }
}

@_cdecl("kairo_live_pin_create")
public func kairo_live_pin_create(
    _ requestJSON: UnsafePointer<CChar>?,
    _ outError: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>?
) -> Int64 {
    outError?.pointee = nil
    guard let requestJSON else {
        writeError(outError, "live-pin: invalid request")
        return 0
    }
    let raw = String(cString: requestJSON)
    guard raw.utf8.count <= 8192,
          let data = raw.data(using: .utf8),
          let request = try? JSONDecoder().decode(LivePinCreateRequest.self, from: data) else {
        writeError(outError, "live-pin: invalid request")
        return 0
    }
    return livePinSync(Int64(0)) {
        MainActor.assumeIsolated {
            let result = LivePinManager.shared.create(request: request)
            if let error = result.error {
                writeError(outError, error)
                return Int64(0)
            }
            return result.id
        }
    }
}

@_cdecl("kairo_live_pin_update")
public func kairo_live_pin_update(
    _ id: Int64,
    _ patchJSON: UnsafePointer<CChar>?
) -> Int32 {
    guard let patchJSON, id != 0 else { return -1 }
    let raw = String(cString: patchJSON)
    guard raw.utf8.count <= 4096,
          let data = raw.data(using: .utf8),
          let patch = try? JSONDecoder().decode(LivePinUpdatePatch.self, from: data) else {
        return -1
    }
    return livePinSync(Int32(-1)) {
        MainActor.assumeIsolated {
            LivePinManager.shared.update(id: id, patch: patch) ? 0 : -1
        }
    }
}

@_cdecl("kairo_live_pin_close")
public func kairo_live_pin_close(_ id: Int64) -> Int32 {
    guard id != 0 else { return -1 }
    return livePinSync(Int32(-1)) {
        MainActor.assumeIsolated {
            guard LivePinManager.shared.count > 0 else { return Int32(-1) }
            LivePinManager.shared.closePin(id)
            return Int32(0)
        }
    }
}

@_cdecl("kairo_live_pin_set_all_hidden")
public func kairo_live_pin_set_all_hidden(_ hidden: Int32) {
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.setAllHidden(hidden != 0)
        }
    }
}

@_cdecl("kairo_live_pin_set_all_paused")
public func kairo_live_pin_set_all_paused(_ paused: Int32) {
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.setAllPaused(paused != 0)
        }
    }
}

@_cdecl("kairo_live_pin_close_all")
public func kairo_live_pin_close_all() {
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.closeAll()
        }
    }
}

@_cdecl("kairo_live_pin_set_arrange_corner")
public func kairo_live_pin_set_arrange_corner(_ value: UnsafePointer<CChar>?) {
    let corner = value.flatMap { LivePinArrangeCorner(rawValue: String(cString: $0)) } ?? .topRight
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.arrangeCorner = corner
        }
    }
}

@_cdecl("kairo_live_pin_arrange")
public func kairo_live_pin_arrange() {
    livePinAsync {
        MainActor.assumeIsolated {
            LivePinManager.shared.arrangeAll()
        }
    }
}

@_cdecl("kairo_live_pin_list_json")
public func kairo_live_pin_list_json() -> UnsafeMutablePointer<CChar>? {
    let json = livePinSync("{\"pins\":[],\"sharedStreams\":0,\"count\":0}") {
        MainActor.assumeIsolated {
            LivePinManager.shared.listJSON()
        }
    }
    return livePinStrdup(json) ?? strdup("{\"pins\":[],\"sharedStreams\":0,\"count\":0}")
}

@_cdecl("kairo_live_pin_capabilities_json")
public func kairo_live_pin_capabilities_json() -> UnsafeMutablePointer<CChar>? {
    let space = LivePinSkyLight.shared.supportsSpaceCapture ? "true" : "false"
    let occlusion = LivePinSkyLight.shared.supportsOcclusionSuppression ? "true" : "false"
    let json = "{\"l1\":true,\"l2Space\":\(space),\"l2Occlusion\":\(occlusion)}"
    return livePinStrdup(json) ?? strdup("{\"l1\":true,\"l2Space\":false,\"l2Occlusion\":false}")
}

@_cdecl("kairo_live_pin_run_occlusion_guardian")
public func kairo_live_pin_run_occlusion_guardian() {
    livePinRunOcclusionGuardian()
}
