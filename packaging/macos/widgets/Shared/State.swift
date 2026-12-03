// What the app writes for the widgets, see crates/tailsocks-app/src/widgets.
// The extensions only read it. Their sandbox lets them use one folder of the
// data folder, which their entitlements name; an App Group would need a
// Developer ID.

import Foundation

/// The version of the file that this build knows.
let stateVersion = 1

struct WidgetState: Codable {
    var version: Int
    var running: Bool
    /// Unix seconds of the last change.
    var updated: Double
    /// While the app has no connection to its layer: what the tray says. The
    /// accounts are then not known.
    var problem: String?
    var accounts: [AccountState]

    var updatedDate: Date { Date(timeIntervalSince1970: updated) }

    /// The one that the small widget shows: the first connected one, or else
    /// the first one.
    var main: AccountState? {
        accounts.first { $0.tone == "good" } ?? accounts.first
    }
}

struct AccountState: Codable, Identifiable, Hashable {
    var id: String
    var name: String
    /// In words, as in the tray.
    var state: String
    /// good, idle, busy, info, warn, bad or unknown.
    var tone: String
    var on: Bool
    /// What the account's button in the tray menu does now.
    var action: ActionState?
    var exitNode: String
    var exit: ExitState?
    /// `nil` is not known.
    var killSwitch: Bool?
}

struct ActionState: Codable, Hashable {
    var title: String
    var code: String
}

struct ExitState: Codable, Hashable {
    var title: String
    var choices: [Choice]
}

struct Choice: Codable, Hashable {
    var name: String
    var node: String
    var chosen: Bool
}

/// What a widget can show.
enum Loaded {
    case state(WidgetState)
    /// The app has never written it.
    case none
    /// A newer or older app wrote it.
    case otherVersion
    /// It could not be read, for this reason.
    case broken(String)
}

enum Paths {
    /// The user's own home: in the sandbox NSHomeDirectory() is the container.
    static var home: URL {
        if let entry = getpwuid(getuid()), let dir = entry.pointee.pw_dir {
            return URL(fileURLWithPath: String(cString: dir), isDirectory: true)
        }
        return FileManager.default.homeDirectoryForCurrentUser
    }

    /// The same as the app's `widgets::FOLDER` in its default data folder.
    static var folder: URL {
        home.appendingPathComponent("Library/Application Support/TailSocks/widget", isDirectory: true)
    }

    static var state: URL { folder.appendingPathComponent("state.json") }
    static var requests: URL { folder.appendingPathComponent("requests", isDirectory: true) }
    static var outbox: URL { folder.appendingPathComponent("outbox", isDirectory: true) }
}

func loadState() -> Loaded {
    let data: Data
    do {
        data = try Data(contentsOf: Paths.state)
    } catch CocoaError.fileReadNoSuchFile {
        return .none
    } catch {
        return .broken(error.localizedDescription)
    }
    struct Version: Decodable { var version: Int }
    let decoder = JSONDecoder()
    decoder.keyDecodingStrategy = .convertFromSnakeCase
    guard let version = try? decoder.decode(Version.self, from: data) else { return .broken("state.json") }
    guard version.version == stateVersion else { return .otherVersion }
    do {
        return .state(try decoder.decode(WidgetState.self, from: data))
    } catch {
        return .broken(error.localizedDescription)
    }
}
