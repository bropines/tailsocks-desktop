// The widgets: small (one account), medium (up to four with their switches)
// and large (also exit nodes and kill switches). A switch does what the
// account's button in the tray menu does now. Exit nodes and the kill switch
// only open their page in the app: a link never changes anything there, and
// the kill switch is a protection whose change belongs in the app.

import AppIntents
import SwiftUI
import WidgetKit

@main
struct TailSocksWidgets: WidgetBundle {
    var body: some Widget {
        StatusWidget()
        AccountsWidget()
        OverviewWidget()
    }
}

struct Entry: TimelineEntry {
    let date: Date
    let loaded: Loaded
}

struct Provider: TimelineProvider {
    func placeholder(in context: Context) -> Entry {
        Entry(date: Date(), loaded: .none)
    }

    func getSnapshot(in context: Context, completion: @escaping (Entry) -> Void) {
        completion(Entry(date: Date(), loaded: loadState()))
    }

    /// The app has the widgets drawn again when its state changes, see
    /// widgets/reload.rs. This is only for the case that it could not.
    func getTimeline(in context: Context, completion: @escaping (Timeline<Entry>) -> Void) {
        let entry = Entry(date: Date(), loaded: loadState())
        completion(Timeline(entries: [entry], policy: .after(Date().addingTimeInterval(15 * 60))))
    }
}

/// What the three widgets have in common.
func configuration(kind: String, family: WidgetFamily, name: LocalizedStringResource,
                   description: LocalizedStringResource) -> some WidgetConfiguration {
    StaticConfiguration(kind: kind, provider: Provider()) { entry in
        StatusView(entry: entry)
            .containerBackground(.fill.tertiary, for: .widget)
    }
    .configurationDisplayName(Text(name))
    .description(Text(description))
    .supportedFamilies([family])
}

struct StatusWidget: Widget {
    var body: some WidgetConfiguration {
        configuration(kind: "status", family: .systemSmall, name: "widget-name-status",
                      description: "widget-desc-status")
    }
}

struct AccountsWidget: Widget {
    var body: some WidgetConfiguration {
        configuration(kind: "accounts", family: .systemMedium, name: "widget-name-accounts",
                      description: "widget-desc-accounts")
    }
}

struct OverviewWidget: Widget {
    var body: some WidgetConfiguration {
        configuration(kind: "overview", family: .systemLarge, name: "widget-name-overview",
                      description: "widget-desc-overview")
    }
}

/// A switch of a widget. Shortcuts does not show it: it has its own actions.
struct AccountActionIntent: AppIntent {
    static var title: LocalizedStringResource = "widget-intent-toggle"
    static var isDiscoverable = false

    @Parameter(title: "widget-param-account")
    var code: String

    init() {}

    init(code: String) {
        self.code = code
    }

    func perform() async throws -> some IntentResult {
        try await Requests.perform(code: code)
        return .result()
    }
}

private let home = URL(string: "tailsocks://")!
private let exitNodes = URL(string: "tailsocks://exitnode")!
private let killSwitch = URL(string: "tailsocks://settings/account/kill_switch")!

func color(_ tone: String) -> Color {
    switch tone {
    case "good": return .green
    case "busy": return .blue
    case "info": return .orange
    case "warn": return .yellow
    case "bad": return .red
    case "idle": return .gray
    default: return .secondary
    }
}

struct StatusView: View {
    @Environment(\.widgetFamily) var family
    let entry: Entry

    var body: some View {
        switch entry.loaded {
        case .none: Message(text: L("widget-no-data"))
        case .otherVersion: Message(text: L("widget-newer"))
        case .broken(let why): Message(text: why)
        case .state(let state) where !state.running: Message(text: L("widget-not-running"))
        case .state(let state):
            if let problem = state.problem {
                Message(text: problem)
            } else if state.accounts.isEmpty {
                Message(text: L("widget-no-accounts"))
            } else {
                switch family {
                case .systemSmall: Small(state: state)
                case .systemLarge: Accounts(state: state, count: 4, details: true)
                default: Accounts(state: state, count: 4, details: false)
                }
            }
        }
    }
}

struct Message: View {
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("TailSocks").font(.headline)
            Text(text).font(.caption).foregroundStyle(.secondary)
            Spacer(minLength: 0)
            Link(L("widget-open"), destination: home).font(.caption)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .widgetURL(home)
    }
}

struct Small: View {
    let state: WidgetState

    var body: some View {
        let account = state.main!
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Circle().fill(color(account.tone)).frame(width: 10, height: 10)
                Text(account.name).font(.headline).lineLimit(1)
            }
            Text(account.state).font(.caption).foregroundStyle(.secondary).lineLimit(2)
            Spacer(minLength: 0)
            Text(account.exitNode.isEmpty ? L("widget-exit-none") : L("widget-exit", account.exitNode))
                .font(.caption2).lineLimit(1)
            Text(state.updatedDate, style: .relative).font(.caption2).foregroundStyle(.tertiary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .widgetURL(home)
    }
}

struct Accounts: View {
    let state: WidgetState
    let count: Int
    let details: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: details ? 8 : 4) {
            ForEach(state.accounts.prefix(count)) { account in
                Row(account: account, details: details)
            }
            Spacer(minLength: 0)
            HStack {
                if details {
                    Link(L("widget-open"), destination: home).font(.caption2)
                }
                Spacer()
                Text(state.updatedDate, style: .relative).font(.caption2).foregroundStyle(.tertiary)
            }
        }
    }
}

struct Row: View {
    let account: AccountState
    let details: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack {
                Circle().fill(color(account.tone)).frame(width: 8, height: 8)
                VStack(alignment: .leading, spacing: 0) {
                    Text(account.name).font(.subheadline).lineLimit(1)
                    Text(account.state).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                }
                Spacer()
                Switch(account: account)
            }
            if details {
                HStack(spacing: 10) {
                    Link(destination: exitNodes) {
                        Label(account.exitNode.isEmpty ? L("widget-exit-none") : L("widget-exit", account.exitNode),
                              systemImage: "arrow.triangle.branch")
                    }
                    Link(destination: killSwitch) {
                        Label(killText(account.killSwitch), systemImage: "lock.shield")
                    }
                }
                .font(.caption2)
                .lineLimit(1)
                .padding(.leading, 16)
            }
        }
    }

    func killText(_ on: Bool?) -> String {
        switch on {
        case .some(true): return L("widget-kill-on")
        case .some(false): return L("widget-kill-off")
        case .none: return L("widget-kill-unknown")
        }
    }
}

/// On while the account runs. Without an action, as during another call, it
/// can only be seen.
struct Switch: View {
    let account: AccountState

    var body: some View {
        let image = Image(systemName: account.on ? "power.circle.fill" : "power.circle")
            .font(.title2)
            .foregroundStyle(account.on ? Color.green : Color.secondary)
        if let action = account.action {
            Button(intent: AccountActionIntent(code: action.code)) { image }
                .buttonStyle(.plain)
                .help(action.title)
                .accessibilityLabel(Text(action.title))
        } else {
            image.opacity(0.4)
        }
    }
}
