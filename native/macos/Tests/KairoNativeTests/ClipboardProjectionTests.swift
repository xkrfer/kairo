import AppKit
import Testing

@testable import KairoNative

@MainActor @Test func adaptivePasteHonorsOwnershipAndPromisesFiles() throws {
    let board = NSPasteboard.withUniqueName()
    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
    let projection = ClipboardProjection(board: board)
    defer {
        projection.configure(directory: nil)
        board.releaseGlobally()
        try? FileManager.default.removeItem(at: dir)
    }
    var bytes = [UInt8](repeating: 180, count: 64)
    let png = try #require(bytes.withUnsafeMutableBytes { encodePNGData(rgba: $0.baseAddress!, width: 4, height: 4) })
    let terminal = PasteTarget(bundle: "com.apple.Terminal")
    #expect(projection.copy(png, to: terminal))
    #expect(board.data(forType: .png) == png && board.string(forType: .string) == nil)
    projection.configure(directory: dir)
    #expect(projection.copy(png, to: PasteTarget(bundle: "com.apple.Safari")))
    #expect(board.string(forType: .fileURL) == nil)
    projection.activate(PasteTarget(bundle: "com.apple.finder"))
    #expect(board.string(forType: .string) == nil)
    #expect(!FileManager.default.fileExists(atPath: dir.path))
    let absolute = try #require(board.string(forType: .fileURL))
    let url = try #require(URL(string: absolute))
    #expect(try Data(contentsOf: url) == png)
    let attrs = try FileManager.default.attributesOfItem(atPath: url.path)
    #expect((attrs[.posixPermissions] as? NSNumber)?.intValue == 0o600)
    projection.activate(terminal)
    #expect(board.string(forType: .string) == url.path)
    #expect(board.string(forType: .fileURL) == absolute)
    #expect(try FileManager.default.contentsOfDirectory(atPath: dir.path).count == 1)
    projection.activate(PasteTarget(bundle: "com.apple.TextEdit"))
    #expect(
        board.data(forType: .png) == png && board.string(forType: .string) == nil && board.string(forType: .fileURL) == nil)
    projection.activate(terminal)
    projection.configure(directory: nil)
    #expect(board.string(forType: .string) == nil && board.data(forType: .png) == png)
    projection.configure(directory: dir)
    #expect(projection.copy(png, to: .image))
    board.clearContents()
    board.setString("new copy", forType: .string)
    let changes = board.changeCount
    projection.activate(terminal)
    #expect(board.changeCount == changes && board.string(forType: .string) == "new copy")
}
