// The actions of TailSocks in Shortcuts and Spotlight, in an App Intents
// extension: the app itself is not written in Swift. Each one asks the app,
// which does it only if its tray menu offers it now, see Requests.swift.

import AppIntents
import ExtensionFoundation
import Foundation

@main
struct TailSocksIntents: AppIntentsExtension {}

// MARK: Entities

struct AccountEntity: AppEntity {
    static var typeDisplayRepresentation: TypeDisplayRepresentation = "widget-param-account"
    static var defaultQuery = AccountQuery()

    var id: String
    var name: String

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)") }

    init(_ account: AccountState) {
        id = account.id
        name = account.name
    }
}

struct AccountQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [AccountEntity] {
        let accounts = (try? Requests.running().accounts) ?? []
        return accounts.filter { identifiers.contains($0.id) }.map(AccountEntity.init)
    }

    func suggestedEntities() async throws -> [AccountEntity] {
        try Requests.running().accounts.map(AccountEntity.init)
    }
}

/// An exit node of one account, or none. The tray menu offers at most 15.
struct ExitNodeEntity: AppEntity {
    static var typeDisplayRepresentation: TypeDisplayRepresentation = "widget-param-node"
    static var defaultQuery = ExitNodeQuery()

    /// "account/node"; node is empty for none.
    var id: String
    var title: String

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)") }

    var account: String { String(id.split(separator: "/", maxSplits: 1, omittingEmptySubsequences: false)[0]) }
    var node: String {
        let parts = id.split(separator: "/", maxSplits: 1, omittingEmptySubsequences: false)
        return parts.count > 1 ? String(parts[1]) : ""
    }

    static func all(_ state: WidgetState) -> [ExitNodeEntity] {
        state.accounts.flatMap { account in
            (account.exit?.choices ?? []).map { choice in
                ExitNodeEntity(id: "\(account.id)/\(choice.node)", title: "\(account.name): \(choice.name)")
            }
        }
    }
}

struct ExitNodeQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [ExitNodeEntity] {
        guard let state = try? Requests.running() else { return [] }
        return ExitNodeEntity.all(state).filter { identifiers.contains($0.id) }
    }

    func suggestedEntities() async throws -> [ExitNodeEntity] {
        ExitNodeEntity.all(try Requests.running())
    }
}

/// The account as the app knows it now.
func current(_ entity: AccountEntity) throws -> (WidgetState, AccountState) {
    let state = try Requests.running()
    guard let account = state.accounts.first(where: { $0.id == entity.id }) else { throw RequestError.unknown }
    return (state, account)
}

/// Asks the app for the account's action if it starts with one of `prefixes`.
/// If the account already is as wanted, nothing is asked.
func ask(_ entity: AccountEntity, on wanted: Bool, prefixes: [String]) async throws -> String {
    let (state, account) = try current(entity)
    guard let action = account.action, prefixes.contains(where: { action.code.hasPrefix($0) }) else {
        if account.on == wanted { return account.state }
        throw RequestError.notNow
    }
    try Requests.send(["do": action.code])
    await Requests.waitForChange(after: state.updated)
    return L("widget-asked")
}

// MARK: Intents

struct ConnectIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-connect"
    static var description = IntentDescription("widget-intent-connect-desc")

    @Parameter(title: "widget-param-account")
    var account: AccountEntity

    func perform() async throws -> some IntentResult & ProvidesDialog {
        let text = try await ask(account, on: true, prefixes: ["start:", "connect:"])
        return .result(dialog: "\(text)")
    }
}

struct DisconnectIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-disconnect"
    static var description = IntentDescription("widget-intent-disconnect-desc")

    @Parameter(title: "widget-param-account")
    var account: AccountEntity

    func perform() async throws -> some IntentResult & ProvidesDialog {
        let text = try await ask(account, on: false, prefixes: ["disconnect:", "stop:"])
        return .result(dialog: "\(text)")
    }
}

struct ToggleAccountIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-toggle"
    static var description = IntentDescription("widget-intent-toggle-desc")

    @Parameter(title: "widget-param-account")
    var account: AccountEntity

    func perform() async throws -> some IntentResult & ProvidesDialog {
        let (_, current) = try current(account)
        guard let action = current.action else { throw RequestError.notNow }
        try await Requests.perform(code: action.code)
        return .result(dialog: "\(L("widget-asked"))")
    }
}

struct SetExitNodeIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-exit"
    static var description = IntentDescription("widget-intent-exit-desc")

    @Parameter(title: "widget-param-node")
    var node: ExitNodeEntity

    func perform() async throws -> some IntentResult & ProvidesDialog {
        let state = try Requests.running()
        guard ExitNodeEntity.all(state).contains(where: { $0.id == node.id }) else { throw RequestError.notNow }
        try Requests.send(["exit": ["account": node.account, "node": node.node]])
        await Requests.waitForChange(after: state.updated)
        return .result(dialog: "\(L("widget-asked"))")
    }
}

struct GetStatusIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-status"
    static var description = IntentDescription("widget-intent-status-desc")

    func perform() async throws -> some IntentResult & ReturnsValue<String> & ProvidesDialog {
        let text: String
        switch loadState() {
        case .state(let state) where state.running:
            if let problem = state.problem {
                text = problem
            } else if state.accounts.isEmpty {
                text = L("widget-no-accounts")
            } else {
                text = state.accounts.map { account in
                    let exit = account.exitNode.isEmpty ? "" : ", " + L("widget-exit", account.exitNode)
                    return "\(account.name): \(account.state)\(exit)"
                }.joined(separator: "\n")
            }
        case .otherVersion: text = L("widget-newer")
        case .broken(let why): text = why
        default: text = L("widget-not-running")
        }
        return .result(value: text, dialog: "\(text)")
    }
}

struct SendFilesIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-send"
    static var description = IntentDescription("widget-intent-send-desc")

    @Parameter(title: "widget-param-files")
    var files: [IntentFile]

    /// Copies them where the app can read them. The app removes them after a
    /// day.
    func perform() async throws -> some IntentResult {
        _ = try Requests.running()
        let folder = Paths.outbox.appendingPathComponent(UUID().uuidString, isDirectory: true)
        var paths: [String] = []
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            for (n, file) in files.enumerated() {
                // Each in its own folder, so files with the same name keep it.
                let dir = folder.appendingPathComponent("\(n)", isDirectory: true)
                try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
                let name = (file.filename as NSString).lastPathComponent
                let target = dir.appendingPathComponent(name.isEmpty || name == ".." ? "file" : name)
                if let url = file.fileURL {
                    let scoped = url.startAccessingSecurityScopedResource()
                    defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                    try FileManager.default.copyItem(at: url, to: target)
                } else {
                    try file.data.write(to: target)
                }
                paths.append(target.path)
            }
        } catch {
            throw RequestError.failed(error.localizedDescription)
        }
        try Requests.send(["send": paths])
        return .result()
    }
}

// MARK: Shortcuts

struct TailSocksShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: GetStatusIntent(), phrases: ["Status of \(.applicationName)"],
                    shortTitle: "widget-intent-status", systemImageName: "network")
        AppShortcut(intent: ConnectIntent(), phrases: ["Connect \(.applicationName)"],
                    shortTitle: "widget-intent-connect", systemImageName: "power")
        AppShortcut(intent: DisconnectIntent(), phrases: ["Disconnect \(.applicationName)"],
                    shortTitle: "widget-intent-disconnect", systemImageName: "poweroff")
        AppShortcut(intent: ToggleAccountIntent(), phrases: ["Toggle \(.applicationName)"],
                    shortTitle: "widget-intent-toggle", systemImageName: "power.circle")
    }
}
