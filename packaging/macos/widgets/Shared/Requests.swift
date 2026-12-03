// Requests to the app, see crates/tailsocks-app/src/widgets/requests.rs. The
// app does one only while it runs, and only if its tray menu offers it at
// that moment, as for its Jump List and hotkeys. Nothing here can do more
// than a click in that menu, and no confirmation of the app or of macOS is
// skipped: those come from the app.

import Foundation

/// The name that the app listens for. A sandbox lets an extension post only a
/// name, without anything else.
private let notification = Notification.Name("io.github.bropines.tailsocks-desktop.widget")

enum RequestError: Error, CustomLocalizedStringResourceConvertible {
    case notRunning
    case notNow
    case unknown
    case failed(String)

    var localizedStringResource: LocalizedStringResource {
        switch self {
        case .notRunning: return "widget-error-not-running"
        case .notNow: return "widget-error-not-now"
        case .unknown: return "widget-error-unknown"
        case .failed(let why): return LocalizedStringResource(stringLiteral: L("widget-error-failed", why))
        }
    }
}

enum Requests {
    /// The state, if the app runs and knows its accounts.
    static func running() throws -> WidgetState {
        guard case .state(let state) = loadState(), state.running else { throw RequestError.notRunning }
        return state
    }

    /// Writes a request and tells the app. `request` is one of those that
    /// requests.rs knows.
    static func send(_ request: [String: Any]) throws {
        do {
            let data = try JSONSerialization.data(withJSONObject: request)
            let name = UUID().uuidString
            // The app skips names with a dot first, so it never reads half of one.
            let temporary = Paths.requests.appendingPathComponent(".\(name).json")
            try data.write(to: temporary)
            try FileManager.default.moveItem(at: temporary, to: Paths.requests.appendingPathComponent("\(name).json"))
        } catch {
            throw RequestError.failed(error.localizedDescription)
        }
        DistributedNotificationCenter.default().postNotificationName(
            notification, object: nil, userInfo: nil, deliverImmediately: true)
    }

    /// Waits up to `limit` seconds for the app to write a newer state, so a
    /// widget shows the result and not what was before.
    static func waitForChange(after before: Double, limit: TimeInterval = 5) async {
        let end = Date().addingTimeInterval(limit)
        while Date() < end {
            try? await Task.sleep(nanoseconds: 300_000_000)
            if case .state(let state) = loadState(), state.updated != before { return }
        }
    }

    /// Does what the tray menu offers for an account now, by its code.
    static func perform(code: String) async throws {
        let state = try running()
        try send(["do": code])
        await waitForChange(after: state.updated)
    }
}
