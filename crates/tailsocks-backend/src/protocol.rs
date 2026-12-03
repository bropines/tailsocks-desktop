//! The types of `go/internal/protocol`; read the rules there. The tests compare
//! both sides through `schema/v1.json`. Unknown fields are ignored, so a newer
//! layer with the same version may send more.

pub mod admin;
pub mod admin_access;
pub mod admin_checks;
pub mod admin_device;
pub mod admin_hosted;
pub mod admin_pages;
pub mod admin_policy;
pub mod admin_policy_derp;
pub mod admin_policy_model;
pub mod admin_policy_reach;
pub mod admin_policy_server;
pub mod admin_policy_tags;
pub mod admin_policy_template;
pub mod admin_scopes;
pub mod admin_server;
pub mod admin_tailnet;
mod agents;
pub mod backup;
mod byedpi;
mod cli;
pub mod dns_bridge;
mod drive;
mod drive_proxy;
mod drive_share;
mod first_way;
mod lan;
mod listeners;
mod live;
mod lock;
mod managed;
mod nettests;
mod node_options;
mod places;
mod presets;
mod remote;
mod remote_change;
mod route_check;
mod serve;
mod speed;
mod system_network;
mod tailcat;
mod taildrop;
mod tun;
mod tun_node;
mod tv;
mod updates;
mod wake;
mod webcheck;
mod whois;

use serde::{Deserialize, Serialize};

use crate::Build;
use crate::diagnostics::{Health, LogPos};
pub use agents::{AgentCreated, AgentDetail, AgentEvent, AgentQuestion, AgentToken, Agents, AgentsPage};
pub use byedpi::ByeDpi;
pub use cli::CoreCli;
pub use dns_bridge::DnsBridge;
pub use drive::{
    DownloadState, Drive, DriveAfter, DriveChange, DriveDeleted, DriveDeletedItem, DriveDownload, DriveDownloadBegun,
    DriveDownloadItem, DriveDownloadsBegun, DriveEntry, DriveLimits, DriveList, DriveMeasure, DriveRead, DriveSaved,
    DriveTree, DriveUpload, DriveUploadBegun, DriveUploadsBegun,
};
pub use drive_proxy::DriveProxy;
pub use drive_share::{
    DriveAccess, DriveAccessDevice, DriveShare, DriveShareChange, DriveSharePlan, DriveShares, Sharing,
};
pub use first_way::{ByeDpiAvailable, FirstWay};
pub use lan::{Lan, LanAddress, LanAddresses, LanOffer, LanState};
pub use listeners::{ListenerPort, Listeners};
pub use live::{Live, LiveNetwork};
pub use lock::{Lock, LockDevice, LockKey};
pub use managed::{
    Managed, ManagedChange, ManagedCode, ManagedDevice, ManagedElevateAsk, ManagedEnded, ManagedEvent, ManagedOffers,
    ManagedPage, ManagedRights, ManagedWindow,
};
pub use nettests::{Dns, DnsAnswer, DnsRecord, DnsRoute, DnsServer, Netcheck, Ping, Relay};
pub use node_options::{ExtraArgProblem, ExtraArgs, NetmapCache, NodeOptions};
pub use places::{DevicePlace, Location, Places};
pub use presets::{ProxyPreset, ProxyPresets};
pub use remote::{
    RemoteAdvertise, RemoteAsked, RemoteDevice, RemoteExitNode, RemoteFetch, RemoteFile, RemoteFiles, RemoteFolder,
    RemoteForget, RemoteList, RemoteOp, RemotePair, RemotePermission, RemoteProbe, RemoteReceive, RemoteRefusal,
    RemoteRoute, RemoteSavedFile, RemoteState, RemoteStatus, RemoteStorage, RemoteStorageEntry, RemoteStorageRoot,
    RemoteText,
};
pub use remote_change::{RemoteChanged, RemoteChoice, RemoteChoices, RemoteConfirmed, RemoteGuard, RemoteSetting};
pub use route_check::{
    RouteCheck, RouteDns, RouteDnsRule, RouteHop, RouteProxy, RouteResolver, RouteSource, RouteVerdict,
};
pub use serve::{
    ExposedNode, Exposure, HostedService, HostedServices, PausedServe, Serve, ServeChange, ServeEntry, ServeFunnel,
    ServePlan, ServeRef,
};
pub use speed::{History, HistoryEvent, SpeedBytes, SpeedReading};
pub use system_network::{SystemDns, SystemNetwork, SystemRoute};
pub use tailcat::{
    Tailcat, TailcatEvent, TailcatForward, TailcatLog, TailcatPlan, TailcatSettings, TailcatText, TailcatTunnel,
};
pub use taildrop::{Direction, IncomingFile, ReceivedFile, Send, SendState, Taildrop, TaildropEntry, TaildropHistory};
pub use tun::{TUN_PREVIEW, Tun, TunCommand, TunHev, TunStatus};
pub use tun_node::{TUN_TAILSCALE, TunExit, TunExitNode, TunNode};
pub use tv::{TvAsk, TvPlan, TvSend, TvStatus, TvTarget};
pub use updates::{Release, UpdateCheck, UpdateProxy, UpdateRoute};
pub use wake::Wake;
pub use webcheck::WebCheck;
pub use whois::{Service, WhoIs};

pub const VERSION: u32 = 1;
pub(crate) const MAX_MESSAGE: u64 = 64 << 20;

#[derive(Serialize)]
pub struct Request<'a> {
    pub id: u64,
    #[serde(flatten)]
    pub call: &'a Call,
}

/// Has no `Debug` on purpose: `Login` and `TunLogin` may hold an auth key,
/// `Add` the password of a proxy, and
/// `RemotePair` the code of a pairing. `AdminSecret` has a token,
/// `AdminSocksPassword` the password of a proxy, and those for
/// a TV have its code and a key. Those for backups have their password.
#[derive(Clone, Serialize)]
#[cfg_attr(test, derive(Deserialize))]
#[serde(tag = "method", content = "params")]
pub enum Call {
    #[serde(rename = "hello")]
    Hello {
        protocol: u32,
        client: String,
        events: bool,
        /// Leaves the accounts out of the answer.
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        brief: bool,
        /// This client shows [`Agents::questions`]. Only with events.
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        questions: bool,
    },
    /// Answers with the new [`Account`].
    #[serde(rename = "account.add")]
    Add {
        name: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        control_url: String,
        /// `None` is the system's proxy. Otherwise there is an account only
        /// with it.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        way: Option<FirstWay>,
    },
    /// Only a stopped account. Deletes its keys.
    #[serde(rename = "account.remove")]
    Remove { id: String },
    #[serde(rename = "account.start")]
    Start { id: String },
    #[serde(rename = "account.stop")]
    Stop { id: String },
    #[serde(rename = "account.trusted_network")]
    TrustedNetwork { id: String },
    #[serde(rename = "account.set_trusted_network")]
    SetTrustedNetwork {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        networks: Option<Vec<String>>,
    },
    /// Answers with [`DnsBridge`]. Only what is not `None` changes. The
    /// settings are saved before the bridge is changed, so an error can come
    /// with what is saved.
    #[serde(rename = "dns_bridge.set")]
    DnsBridgeSet {
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        account: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        address: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        port: Option<u16>,
    },
    #[serde(rename = "account.pac")]
    Pac { id: String },
    #[serde(rename = "account.set_pac")]
    SetPac {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        domains: Option<Vec<String>>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        cgnat: Option<bool>,
    },
    /// Without a key the link arrives as [`Account::login_url`].
    #[serde(rename = "account.login")]
    Login {
        id: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        auth_key: String,
    },
    /// Changes only what is not `None`. An empty `exit_node` selects none.
    #[serde(rename = "account.set")]
    Set {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        connected: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        exit_node: Option<String>,
    },
    /// Changes only what is not `None`, see [`Prefs`]. Only after a login. An
    /// empty `hostname` is the computer's own name.
    #[serde(rename = "account.prefs")]
    Prefs {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        hostname: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        accept_routes: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        shields_up: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        exit_node_lan: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        tailnet_dns_off: Option<bool>,
    },
    /// Changes the local name, in any state.
    #[serde(rename = "account.rename")]
    Rename { id: String, name: String },
    /// The account stays and needs a new [`Call::Login`]. Answers with [`LoggedOut`].
    #[serde(rename = "account.logout")]
    Logout { id: String },
    /// Changes only what is not `None`, see [`Options`]. Restarts a running
    /// tailscaled, which ends the connections through its proxies.
    #[serde(rename = "account.options")]
    Options {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        kill_switch: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        kill_switch_dns: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        kill_switch_cgnat: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        control_port_80: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        kill_switch_search: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        taildrop_watch: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        lan_auth_delay_off: Option<bool>,
        /// Turns the HTTP proxy off (true) or on. Restarts a running tailscaled.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        http_off: Option<bool>,
    },
    /// Reads or changes the password of the two proxies. A change restarts a
    /// running tailscaled.
    #[serde(rename = "account.proxy_auth")]
    ProxyAuth {
        id: String,
        action: ProxyAuthAction,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        user: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        password: String,
    },
    /// Answers with [`Traffic`]. It costs something, so only ask for it while
    /// it is shown.
    #[serde(rename = "account.traffic")]
    Traffic { id: String },
    /// Answers with [`Device`].
    #[serde(rename = "account.device")]
    Device { id: String, node: String },
    /// Answers with [`Suggestion`] and selects nothing.
    #[serde(rename = "account.suggest_exit_node")]
    Suggest { id: String },
    /// Selects an exit node only if it can be used right now. Otherwise the
    /// selection stays as it is.
    #[serde(rename = "account.use_exit_node")]
    UseExitNode { id: String, node: String },
    /// Selects none while the selected exit node `node` is gone, and the same
    /// one again when it is back. Refused while the kill switch is not
    /// certainly off. See [`ExitDirect`].
    #[serde(rename = "account.exit_direct")]
    ExitDirect { id: String, node: String },
    /// Ends [`ExitDirect`] and selects that node again now.
    #[serde(rename = "account.exit_return")]
    ExitReturn { id: String },
    /// Puts all of the files, which are full paths, into the queue, or none.
    #[serde(rename = "taildrop.send")]
    TaildropSend { id: String, node: String, files: Vec<String> },
    #[serde(rename = "taildrop.cancel")]
    TaildropCancel { id: String, send: String },
    /// Only one that failed or was canceled.
    #[serde(rename = "taildrop.retry")]
    TaildropRetry { id: String, send: String },
    /// An empty folder is the account's own one.
    #[serde(rename = "taildrop.folder")]
    TaildropFolder { id: String, folder: String },
    /// Tries at once to save the files that wait.
    #[serde(rename = "taildrop.save")]
    TaildropSave { id: String },
    /// Changes only what is not `None`, see [`Options`]. Restarts tailscaled
    /// too. `proxy` may have a name and a password. A new one drops the old
    /// password. An empty `password` removes it.
    #[serde(rename = "account.control")]
    Control {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        proxy: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        password: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        dns_servers: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        dns_rescue_off: Option<bool>,
        /// See [`Options::proxy_doh`]; empty is tailscaled's own resolver.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        proxy_doh: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        dns_without_control_proxy: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        no_system_proxy: Option<bool>,
    },
    /// Answers with [`crate::diagnostics::Logs`]: the newest part of a log,
    /// or the one before or after a place. An empty `id` is the layer's log.
    #[serde(rename = "diagnostics.logs")]
    Logs {
        #[serde(default, skip_serializing_if = "String::is_empty")]
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        before: Option<LogPos>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        after: Option<LogPos>,
        /// With `after`: wait some seconds for something new.
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        wait: bool,
    },
    /// Answers with [`crate::diagnostics::Checks`] after some seconds.
    #[serde(rename = "diagnostics.check")]
    Check {
        #[serde(default, skip_serializing_if = "String::is_empty")]
        client_version: String,
    },
    /// Answers with [`crate::diagnostics::Report`] after some seconds.
    #[serde(rename = "diagnostics.report")]
    Report {
        #[serde(default, skip_serializing_if = "String::is_empty")]
        client_version: String,
    },
    /// Answers with [`WebCheck`], after some seconds: opens the page of a
    /// device through the account's proxy, never directly.
    #[serde(rename = "account.web_check")]
    WebCheck { id: String, node: String },
    /// Answers with [`crate::networks::Networks`] and changes nothing.
    #[serde(rename = "account.networks")]
    Networks { id: String },
    /// Replaces [`Options::kill_switch_allow`]. Restarts a running tailscaled.
    #[serde(rename = "account.allow_networks")]
    AllowNetworks { id: String, networks: String },
    /// Answers with [`UpdateProxy`] and asks nobody.
    #[serde(rename = "update.proxy")]
    UpdateProxy {
        #[serde(default, skip_serializing_if = "Option::is_none")]
        route: Option<UpdateRoute>,
    },
    /// Answers with [`UpdateCheck`]. This asks GitHub, which then sees the
    /// address of this computer or of the proxy. `version` is the app's.
    #[serde(rename = "update.check")]
    UpdateCheck {
        version: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        betas: bool,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        route: Option<UpdateRoute>,
    },
    /// Changes only what is not `None`, see [`Settings`]. Restarts nothing.
    #[serde(rename = "account.settings")]
    Settings {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        restart_limit: Option<u32>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        open_socks: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        open_http: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        strict: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        open_ports: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        open_udp: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        stop_if_open: Option<bool>,
        /// `true` is refused while the kill switch is not certainly off.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        exit_direct_auto: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        managed_port_open: Option<bool>,
    },
    /// Answers with [`ProxyPresets`], like the next two.
    #[serde(rename = "proxy_presets.list")]
    ProxyPresets {},
    /// Copies the proxy that the account has stored, with its password. An
    /// empty `name` is the proxy's host and port.
    #[serde(rename = "proxy_presets.save")]
    SaveProxyPreset {
        id: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        name: String,
    },
    /// Changes no account.
    #[serde(rename = "proxy_presets.remove")]
    RemoveProxyPreset { preset: String },
    /// Gives an account a copy, with the password. Restarts tailscaled.
    #[serde(rename = "account.use_proxy_preset")]
    UseProxyPreset { id: String, preset: String },
    /// Changes only what is not `None`; 0 is a free port, chosen now. Answers
    /// with the [`Account`]. Restarts a running tailscaled once. After an
    /// error the new ports may be saved, see [`Account::socks_addr`].
    #[serde(rename = "account.ports")]
    Ports {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        socks: Option<u16>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        http: Option<u16>,
    },
    /// Answers with [`Tun`]. All four only with [`TUN_PREVIEW`].
    #[serde(rename = "tun.status")]
    TunStatus {},
    #[serde(rename = "tun.on")]
    TunOn {},
    /// Also ends the block, so ask the user first. It needs no status.
    #[serde(rename = "tun.off")]
    TunOff {},
    /// Changes only what is not `None`, see [`TunStatus`]. Ask the user first
    /// if this allows direct access.
    #[serde(rename = "tun.settings")]
    TunSettings {
        #[serde(default, skip_serializing_if = "Option::is_none")]
        kill_switch: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on_failure: Option<String>,
        /// Only if [`TunStatus::before_routes`] is there.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        before_routes: Option<bool>,
        /// Only if [`TunStatus::control_lookup`] is there.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        control_lookup: Option<bool>,
    },
    /// TUN via hev for this account, see [`TunHev`]. Only one mode of TUN can
    /// be on. It changes the network of the whole computer.
    #[serde(rename = "tun.hev_on")]
    TunHevOn {
        id: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        lan: bool,
    },
    /// Final; `tun.off` ends it too.
    #[serde(rename = "tun.hev_off")]
    TunHevOff {},
    /// Answers with [`TunNode`]. This and the following ones are about TUN's
    /// own tailscaled. They need [`TUN_PREVIEW`], the owner, and a TUN that
    /// runs.
    #[serde(rename = "tun.node")]
    TunNode {},
    /// The server is an address or [`TUN_TAILSCALE`], never empty. Without a
    /// key the link arrives in [`TunNode::login_url`]. A new one breaks the
    /// login under way, so ask the user first.
    #[serde(rename = "tun.login")]
    TunLogin {
        control_url: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        auth_key: String,
    },
    /// Ask the user before disconnecting: this may allow direct access.
    #[serde(rename = "tun.connect")]
    TunConnect { connected: bool },
    /// Changes only what is not `None`. An empty ID is no exit node. Ask the
    /// user before that, and before opening the local network.
    #[serde(rename = "tun.exit_node")]
    TunExitNode {
        #[serde(default, skip_serializing_if = "Option::is_none")]
        id: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        allow_lan: Option<bool>,
    },
    /// Answers with [`LoggedOut`]. It also ends the choice of the exit node,
    /// so ask the user first.
    #[serde(rename = "tun.logout")]
    TunLogout {},
    /// Answers with [`RemoteList`]. It asks no device.
    #[serde(rename = "remote.list")]
    RemoteList { id: String },
    /// Answers with [`RemoteProbe`]. Only after the user's click, like all
    /// that follow: each asks the device.
    #[serde(rename = "remote.probe")]
    RemoteProbe { id: String, node: String },
    /// Answers with [`RemotePair`]. The code is from the device's screen.
    #[serde(rename = "remote.pair")]
    RemotePair { id: String, node: String, code: String },
    /// Answers with [`RemoteForget`]. Ask the user first.
    #[serde(rename = "remote.forget")]
    RemoteForget { id: String, node: String },
    /// Answers with [`RemoteState`].
    #[serde(rename = "remote.status")]
    RemoteStatus { id: String, node: String },
    /// Answers with [`RemoteText`]: the log, or else the report.
    #[serde(rename = "remote.text")]
    RemoteText {
        id: String,
        node: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        log: bool,
    },
    /// Answers with [`RemoteFiles`]: waiting Taildrop files on the device.
    #[serde(rename = "remote.files")]
    RemoteFiles { id: String, node: String },
    /// Answers with [`RemoteStorage`]: storage volumes or one folder.
    #[serde(rename = "remote.storage")]
    RemoteStorage {
        id: String,
        node: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        path: String,
        #[serde(default, skip_serializing_if = "is_zero")]
        offset: u32,
    },
    /// Answers with [`RemoteChoices`].
    #[serde(rename = "remote.choices")]
    RemoteChoices { id: String, node: String },
    /// Answers with [`RemoteChanged`]. Ask the user first, with all of what is
    /// here: if it is not so any more, the layer sends nothing. `what` is
    /// "exit_node", "setting", "reconnect", "reconnect_relays", "identify",
    /// "permission", "elevate", "file_delete", "save_received",
    /// "receive_folder_default", "storage_send", "share_add" or "share_remove".
    #[serde(rename = "remote.change")]
    RemoteChange {
        id: String,
        node: String,
        what: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        key: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        value: String,
        /// The old value.
        #[serde(default, skip_serializing_if = "String::is_empty")]
        was: String,
        /// The device takes it back unless it is confirmed.
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        guarded: bool,
    },
    /// Answers with [`RemoteConfirmed`]. Only after the user's click. `guard`
    /// is [`RemoteGuard::id`].
    #[serde(rename = "remote.confirm")]
    RemoteConfirm { id: String, node: String, guard: String },
    /// Answers with [`Lock`] and changes nothing.
    #[serde(rename = "account.lock")]
    Lock { id: String },
    /// Signs a device of [`Lock::waiting`], which lets it into the tailnet, so
    /// ask the user first. `key` is the one that the user has seen.
    #[serde(rename = "account.lock_sign")]
    LockSign { id: String, node: String, key: String },
    /// Answers with [`WhoIs`]. `addr` is an IP address, or one with a port.
    #[serde(rename = "account.whois")]
    WhoIs { id: String, addr: String },
    /// Answers with [`DriveList`], after up to a minute. The path is a device,
    /// its share and the folders in it. An empty one lists the devices.
    #[serde(rename = "drive.list")]
    DriveList {
        id: String,
        path: Vec<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        after: Option<DriveAfter>,
    },
    /// Puts a file into the queue, or a folder with `tree`: what the user has
    /// agreed to, see [`Call::DriveMeasure`] and [`Account::drive`]. It never
    /// replaces another one. An empty `folder` is the one of Taildrop.
    #[serde(rename = "drive.download")]
    DriveDownload {
        id: String,
        path: Vec<String>,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        folder: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        tree: Option<DriveTree>,
    },
    #[serde(rename = "drive.cancel")]
    DriveCancel { id: String, download: String },
    /// Answers with [`DriveChange`]. The path ends with the new folder's name.
    #[serde(rename = "drive.mkdir")]
    DriveMkdir { id: String, path: Vec<String> },
    /// Answers with [`DriveChange`]. `to` is a whole path on the same device
    /// and share, so this also moves. It never replaces: "exists".
    #[serde(rename = "drive.rename")]
    DriveRename { id: String, path: Vec<String>, to: Vec<String> },
    /// Answers with [`DriveDeleted`]. A folder goes with everything in it. One
    /// that fails does not stop the others.
    #[serde(rename = "drive.delete")]
    DriveDelete { id: String, paths: Vec<Vec<String>> },
    /// Answers with [`DriveRead`]: the first `limit` bytes of a file, at most
    /// 4 MiB, for a preview.
    #[serde(rename = "drive.read")]
    DriveRead { id: String, path: Vec<String>, limit: u64 },
    /// Answers with [`DriveUploadsBegun`]. Each of `files` is a local file or
    /// folder, which goes into `folder` with its name. It never replaces.
    #[serde(rename = "drive.upload")]
    DriveUpload { id: String, folder: Vec<String>, files: Vec<String> },
    #[serde(rename = "drive.cancel_upload")]
    DriveCancelUpload { id: String, upload: String },
    /// Answers with [`Exposure`] and changes nothing. It asks tailscaled, so
    /// only ask for it while it is shown.
    #[serde(rename = "account.exposure")]
    Exposure { id: String },
    /// Answers with [`ServePlan`] and changes nothing.
    #[serde(rename = "account.serve_plan")]
    ServePlan(Box<ServeChange>),
    /// Only after the user has agreed to all risks of the plan. With the error
    /// "serve_changed" it has to be planned and asked again.
    #[serde(rename = "account.serve_apply")]
    ServeApply {
        change: Box<ServeChange>,
        etag: String,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        accept: Vec<String>,
    },
    /// Changes only what is not `None`, see [`Options`]. Restarts tailscaled
    /// too. `program` runs with the user's rights, so ask the user first.
    #[serde(rename = "account.byedpi")]
    ByeDpi {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        flags: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        no_ipv6: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        program: Option<String>,
    },
    /// Answers with [`Ping`] after up to 5 seconds. It sends only one.
    #[serde(rename = "account.ping")]
    Ping { id: String, node: String },
    /// Answers with [`Netcheck`] after some seconds. tailscaled measures its
    /// network now, as it does by itself from time to time.
    #[serde(rename = "account.netcheck")]
    Netcheck { id: String },
    /// Answers with [`Dns`] and asks no DNS server.
    #[serde(rename = "account.dns")]
    Dns { id: String },
    /// Answers with [`DnsAnswer`]. If that only has questions, ask the user
    /// and then call it again with all of them in `accept`.
    #[serde(rename = "account.dns_query")]
    DnsQuery {
        id: String,
        name: String,
        /// Such as "AAAA". Empty is "A".
        #[serde(default, rename = "type", skip_serializing_if = "String::is_empty")]
        kind: String,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        accept: Vec<String>,
    },
    /// Answers with [`NodeOptions`] and changes nothing.
    #[serde(rename = "account.node_options")]
    NodeOptions { id: String },
    /// Changes only what is not `None`, see [`NodeOptions`]. Ask the user
    /// before anything is turned on, and before changing `tags`, which can end
    /// the login. `routes` and `tags` are whole lists. An empty `relay` is off.
    #[serde(rename = "account.set_node_options")]
    SetNodeOptions {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        exit_node: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        routes: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        tags: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        app_connector: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        relay: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        posture: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        ssh: Option<bool>,
    },
    /// Answers with [`ExtraArgs`]. They are used once, and open nothing.
    #[serde(rename = "account.extra_args")]
    ExtraArgs { id: String, args: String },
    /// Answers with [`NetmapCache`] and changes nothing.
    #[serde(rename = "account.netmap_cache")]
    NetmapCache { id: String },
    /// Changes [`Options::netmap_cache_off`]. Restarts a running tailscaled.
    #[serde(rename = "account.set_netmap_cache")]
    SetNetmapCache { id: String, off: bool },
    /// tailscaled does not say whether its map is deleted.
    #[serde(rename = "account.clear_netmap_cache")]
    ClearNetmapCache { id: String },
    /// Answers with [`Places`]: routes and places of devices. Ask only while a
    /// map is shown, and again when the devices change.
    #[serde(rename = "account.places")]
    Places { id: String },
    /// Answers with [`Live`] after at most some seconds. Only while somebody
    /// sees it.
    #[serde(rename = "account.live")]
    Live { id: String },
    /// Answers with [`SystemNetwork`]. It is about the computer, sends nothing
    /// and changes nothing.
    #[serde(rename = "diagnostics.system_network")]
    SystemNetwork {},
    /// Answers with [`RouteCheck`]: where this computer really sends traffic
    /// and DNS. It runs the system's read-only tools, needs no account, sends
    /// nothing and changes nothing.
    #[serde(rename = "diagnostics.route_check")]
    RouteCheck {},
    /// Answers with [`admin::Profiles`], like the next four, and asks no server.
    #[serde(rename = "admin.profiles")]
    AdminProfiles {},
    #[serde(rename = "admin.profile_save")]
    AdminSave(admin::ProfileParams),
    #[serde(rename = "admin.profile_remove")]
    AdminRemove { profile: String },
    /// An empty one removes it. The layer never sends it back.
    #[serde(rename = "admin.secret")]
    AdminSecret {
        profile: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        secret: String,
    },
    /// The user's yes to [`admin::Profile::ask`] with this key.
    #[serde(rename = "admin.allow")]
    AdminAllow { profile: String, key: String },
    /// Answers with [`admin::Devices`]. Without `refresh` it can be an older
    /// list. The next two are the same.
    #[serde(rename = "admin.devices")]
    AdminDevices {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    #[serde(rename = "admin.users")]
    AdminUsers {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    #[serde(rename = "admin.keys")]
    AdminKeys {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`admin::Preview`] and changes nothing.
    #[serde(rename = "admin.preview")]
    AdminPreview(Box<admin::Change>),
    /// Only after the user's yes to the preview: changes its next target.
    /// Answers with [`admin::Applied`]. Never send it again after an error.
    #[serde(rename = "admin.apply")]
    AdminApply { profile: String, plan: String },
    /// Answers with [`admin::Journal`].
    #[serde(rename = "admin.journal")]
    AdminJournal {},
    /// Answers with [`admin::Version`], which may be empty.
    #[serde(rename = "account.version")]
    Version { id: String, node: String },
    /// Writes the certificate for `name` and its private key to a new file.
    /// Ask the user first, see [`ServeEntry::cert`]. It may take most of a
    /// minute.
    #[serde(rename = "account.serve_cert")]
    ServeCert { id: String, name: String, path: String },
    /// Adds a tunnel, or changes one that does not run. Starts nothing.
    #[serde(rename = "tailcat.save")]
    TailcatSave(TailcatSettings),
    /// Answers with [`TailcatSettings`], without the address.
    #[serde(rename = "tailcat.get")]
    TailcatGet { id: String },
    /// Answers with [`TailcatPlan`].
    #[serde(rename = "tailcat.ask")]
    TailcatAsk { id: String },
    /// Only after a yes to the plan with this token.
    #[serde(rename = "tailcat.start")]
    TailcatStart { id: String, token: String },
    #[serde(rename = "tailcat.stop")]
    TailcatStop { id: String },
    /// With its secrets. Only if it does not run.
    #[serde(rename = "tailcat.remove")]
    TailcatRemove { id: String },
    /// See [`TailcatTunnel::looked_up`]. Only if it does not run.
    #[serde(rename = "tailcat.forget_relay")]
    TailcatForget { id: String },
    /// Only after a click. `what` is "address", "key", "socks" or "command".
    /// For a QR code, `access` is what the user was told about the server, and
    /// the answer is an error if that has changed. Otherwise it is empty.
    /// Answers with [`TailcatText`].
    #[serde(rename = "tailcat.copy")]
    TailcatCopy {
        id: String,
        what: String,
        #[serde(default, rename = "for", skip_serializing_if = "String::is_empty")]
        access: String,
    },
    /// Gives a server a new address. It asks a site and its relays, so ask the
    /// user first. Only if the server does not run.
    #[serde(rename = "tailcat.create")]
    TailcatCreate { id: String },
    /// Answers with [`DriveMeasure`] after up to a minute, and downloads
    /// nothing. The path is a device, its share and the folders in it.
    #[serde(rename = "drive.measure")]
    DriveMeasure { id: String, path: Vec<String> },
    /// Answers with [`CoreCli`] and starts nothing.
    #[serde(rename = "account.cli")]
    CoreCli { id: String },
    /// Answers with [`admin_tailnet::Dns`]. The next two are like it.
    #[serde(rename = "admin.dns")]
    AdminDns {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    #[serde(rename = "admin.settings")]
    AdminSettings {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    #[serde(rename = "admin.webhooks")]
    AdminWebhooks {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`Listeners`] after at most some seconds. Only after a
    /// click.
    #[serde(rename = "account.listeners")]
    Listeners { id: String },
    /// Answers with [`admin_policy::Policy`], always from the server.
    #[serde(rename = "admin.policy")]
    AdminPolicy { profile: String },
    /// Answers with [`admin_policy::Lint`] and asks no server. A text for this
    /// and the next two must fit, see [`admin_policy::fits`].
    #[serde(rename = "admin.policy_lint")]
    AdminPolicyLint(admin_policy::PolicyParams),
    /// Answers with [`admin_policy::Review`]. It sends the text to the server
    /// for its check, and saves nothing.
    #[serde(rename = "admin.policy_review")]
    AdminPolicyReview(admin_policy::PolicyParams),
    /// Answers with [`admin_policy::Merged`] and asks no server.
    #[serde(rename = "admin.policy_merge")]
    AdminPolicyMerge(admin_policy::PolicyParams),
    /// Changes only what is not `None` or `false`, see [`DriveProxy`]. Ask the
    /// user before turning it on, letting it write, or allowing anything.
    /// `on` also tries again after it has failed.
    #[serde(rename = "account.drive_proxy")]
    DriveProxy {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        on: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        read_only: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        allow_redirects: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        allow_any_pages: Option<bool>,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        new_port: bool,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        new_password: bool,
    },
    /// Answers with [`ProxyAuth`]. Only when the user asks to copy it.
    #[serde(rename = "account.drive_proxy_login")]
    DriveProxyLogin { id: String },
    /// Answers with [`TvTarget`], and connects to nothing.
    #[serde(rename = "tv.read")]
    TvRead { code: String },
    /// Asks tailcat.dev for the relay. Only after a click that names it.
    /// Answers with [`TvTarget`].
    #[serde(rename = "tv.lookup")]
    TvLookup { code: String },
    /// Answers with [`TvPlan`], and sends nothing.
    #[serde(rename = "tv.ask")]
    TvAsk(TvAsk),
    /// Sends once. Only after a yes to the plan. Answers at once with
    /// [`TvStatus`]. An error of the layer means that nothing was sent.
    #[serde(rename = "tv.send")]
    TvSend(TvSend),
    /// Answers with [`TvStatus`] when it is newer, or after some seconds. Only
    /// call it while its page is open.
    #[serde(rename = "tv.wait")]
    TvWait { send: String, seen: u32 },
    #[serde(rename = "tv.stop")]
    TvStop { send: String },
    /// Answers with [`DriveShares`] and only looks.
    #[serde(rename = "drive.shares")]
    DriveShares { id: String },
    /// Answers with [`DriveSharePlan`] and does nothing. Ask about all that
    /// it opens.
    #[serde(rename = "drive.share_plan")]
    DriveSharePlan(DriveShareChange),
    /// Only after a yes to the plan with this token. "off" and "remove" need
    /// none: they open nothing.
    #[serde(rename = "drive.share_apply")]
    DriveShareApply {
        change: DriveShareChange,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        token: String,
    },
    /// Answers with [`LanAddresses`] and opens nothing.
    #[serde(rename = "account.lan_addresses")]
    LanAddresses { id: String },
    /// Opens exactly these addresses to the local network, so ask the user
    /// first. None of them turns it off. Restarts a running tailscaled.
    /// `close` only takes addresses away and is alone. An older layer answers
    /// it with an error.
    #[serde(rename = "account.lan")]
    SetLan {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        addresses: Option<Vec<LanAddress>>,
        #[serde(default, rename = "return", skip_serializing_if = "Option::is_none")]
        reopens: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        this_computer: Option<bool>,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        close: Vec<String>,
    },
    /// Answers with [`admin_pages::Attention`]. Without `refresh` it asks no
    /// server.
    #[serde(rename = "admin.attention")]
    AdminAttention {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`admin_pages::AuditLog`], which the layer does not keep.
    #[serde(rename = "admin.audit_log")]
    AdminAuditLog(admin_pages::LogParams),
    /// Answers with [`admin_pages::FlowLog`], which the layer does not keep.
    #[serde(rename = "admin.flow_log")]
    AdminFlowLog(admin_pages::LogParams),
    /// Answers with [`admin_pages::Services`].
    #[serde(rename = "admin.services")]
    AdminServices {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`admin_pages::ServiceHosts`]. The ID is the service's name.
    #[serde(rename = "admin.service_hosts")]
    AdminServiceHosts { profile: String, id: String },
    /// Answers with [`admin_access::Invites`].
    #[serde(rename = "admin.user_invites")]
    AdminInvites {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`admin_access::Shares`]. The ID is the device's.
    #[serde(rename = "admin.device_invites")]
    AdminShares { profile: String, id: String },
    /// Answers with [`admin_access::Posture`].
    #[serde(rename = "admin.posture")]
    AdminPosture {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    /// Answers with [`admin::Profiles`]. Turning the checks on is the user's
    /// yes to them, also again.
    #[serde(rename = "admin.checks")]
    AdminChecks { profile: String, on: bool },
    /// Answers with [`admin_policy_reach::Names`]. The text must fit, as for
    /// all calls about the policy.
    #[serde(rename = "admin.policy_names")]
    AdminPolicyNames(admin_policy::PolicyParams),
    /// Answers with [`admin_policy_reach::Reach`], only from the text.
    #[serde(rename = "admin.policy_reach")]
    AdminPolicyReach(admin_policy_reach::ReachParams),
    /// Answers with [`admin_policy_reach::Preview`], which is only what the
    /// server says. It sends the text there, so only after a click.
    #[serde(rename = "admin.policy_preview")]
    AdminPolicyPreview(admin_policy_reach::ReachParams),
    /// Answers with [`admin_policy_reach::Map`] and sends it nowhere.
    #[serde(rename = "admin.policy_map")]
    AdminPolicyMap(admin_policy_reach::MapParams),
    /// Answers with [`admin_policy_template::Templates`] and asks no server.
    #[serde(rename = "admin.policy_templates")]
    AdminPolicyTemplates {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        russian: bool,
    },
    /// Answers with [`admin_policy_template::Update`]. It downloads newer
    /// templates through the profile's own way, only when it is sent.
    #[serde(rename = "admin.policy_templates_update")]
    AdminPolicyTemplatesUpdate {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        russian: bool,
    },
    /// Answers with [`Wake`]: a node of the tailnet sends a Wake-on-LAN packet
    /// for `mac` into its own LAN, only when it is sent.
    #[serde(rename = "account.wake")]
    Wake { id: String, node: String, mac: String },
    /// Answers with [`admin_policy_template::Plan`] and changes nothing.
    #[serde(rename = "admin.policy_plan")]
    AdminPolicyPlan(admin_policy_template::PlanParams),
    /// Answers with [`admin_policy_model::Model`] and asks no server.
    #[serde(rename = "admin.policy_model")]
    AdminPolicyModel(admin_policy::PolicyParams),
    /// Answers with [`admin_policy_model::Edited`], which is only a text.
    #[serde(rename = "admin.policy_edit")]
    AdminPolicyEdit(admin_policy_model::EditParams),
    /// Answers with [`backup::BackupFile`] and changes nothing. `app` are the
    /// app's own settings.
    #[serde(rename = "backup.create")]
    BackupCreate {
        password: String,
        #[serde(default, skip_serializing_if = "serde_json::Map::is_empty")]
        app: serde_json::Map<String, serde_json::Value>,
    },
    /// Answers with [`backup::BackupContents`] and changes nothing. `targets`
    /// are the accounts that would get each one of the file, or "" for a new
    /// one.
    #[serde(rename = "backup.inspect")]
    BackupInspect {
        data: String,
        password: String,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        targets: Vec<String>,
    },
    /// Answers with [`backup::BackupRestored`]. Ask the user before it.
    #[serde(rename = "backup.restore")]
    BackupRestore(backup::BackupRestore),
    /// Answers with [`backup::BackupPresetsImported`]. Ask the user before it.
    #[serde(rename = "backup.proxy_presets")]
    BackupPresets(backup::BackupPresets),
    /// Whether this computer can be managed from the account's tailnet. Only
    /// the user's yes to the question may turn it on.
    #[serde(rename = "managed.set")]
    ManagedSet {
        id: String,
        on: bool,
        /// What the question has shown, from [`ManagedOffers::same`]. Without
        /// it paired devices may do no more than before.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        rights: Option<ManagedRights>,
    },
    /// Turns it off for all accounts and deletes their pairings, also if the
    /// answer is an error.
    #[serde(rename = "managed.end")]
    ManagedEnd {},
    /// Answers with [`ManagedPage`]. `code` is [`ManagedCode::id`] while the
    /// code is shown, and keeps it.
    #[serde(rename = "managed.page")]
    ManagedPage {
        id: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        code: String,
    },
    /// Answers with [`ManagedCode`]. Ask the user first. `rights` is as in
    /// [`Call::ManagedSet`].
    #[serde(rename = "managed.code")]
    ManagedCode {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        rights: Option<ManagedRights>,
    },
    #[serde(rename = "managed.hide")]
    ManagedHide { id: String, code: String },
    #[serde(rename = "managed.remove")]
    ManagedRemove { id: String, node: String },
    /// Exactly these events were shown and seen. An older layer takes all up
    /// to `last`, the highest one.
    #[serde(rename = "managed.seen")]
    ManagedSeen {
        id: String,
        last: i64,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        events: Vec<i64>,
    },
    /// Answers with [`AgentsPage`] and changes nothing.
    #[serde(rename = "agents.page")]
    AgentsPage {},
    /// Answers with [`AgentCreated`], the only place that has the token. It
    /// is for all accounts if there are none here. `lifetime` is in seconds
    /// from now, or 0 for no end.
    #[serde(rename = "agents.create")]
    AgentsCreate {
        name: String,
        level: String,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        accounts: Vec<String>,
        #[serde(default, skip_serializing_if = "is_zero_i64")]
        lifetime: i64,
        /// Needed for every level but "read". Ask the user first.
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        allow: bool,
    },
    /// Changes only what is not `None`. `allow` is needed if the token can do
    /// more afterwards, or for longer. Ask the user first about exactly that.
    #[serde(rename = "agents.change")]
    AgentsChange {
        id: String,
        rev: i64,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        name: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        level: Option<String>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        accounts: Option<Vec<String>>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        lifetime: Option<i64>,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        allow: bool,
    },
    /// The token ends at once, also if the answer is an error.
    #[serde(rename = "agents.revoke")]
    AgentsRevoke { id: String },
    /// The same for all of them. It also works if they cannot be read.
    #[serde(rename = "agents.end")]
    AgentsEnd {},
    /// To one of [`Agents::questions`]. Only after the user has seen all of it.
    #[serde(rename = "agents.answer")]
    AgentsAnswer { id: String, yes: bool },
    /// What paired devices may do: the one choice that changes, or only the
    /// user's yes to [`ManagedOffers::same`]. Allowing more needs the user's
    /// yes to the question that has shown `rights`.
    #[serde(rename = "managed.access")]
    ManagedAccess {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        guest_exit: Option<bool>,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        rights: Option<ManagedRights>,
        /// Full control.
        #[serde(default, skip_serializing_if = "Option::is_none")]
        full: Option<bool>,
    },
    /// Keeps an open change. With an empty `change` the user has looked at
    /// [`Managed::change_lost`].
    #[serde(rename = "managed.keep")]
    ManagedKeep { id: String, change: String },
    #[serde(rename = "managed.undo")]
    ManagedUndo { id: String, change: String },
    /// Gives a guest that has asked (see [`ManagedPage::elevate_asks`]) the
    /// rights of an owner for `seconds`, as its request said. The system must
    /// have confirmed the user first, see `confirm::needs`.
    #[serde(rename = "managed.elevate")]
    ManagedElevate { id: String, node: String, seconds: i64 },
    /// Refuses a request. `why` is "cancelled" or "failed" if the system did
    /// not confirm the user, and empty for the user's own no.
    #[serde(rename = "managed.elevate_no")]
    ManagedElevateNo {
        id: String,
        node: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        why: String,
    },
    /// Takes the rights back at once. It asks nothing.
    #[serde(rename = "managed.elevate_end")]
    ManagedElevateEnd { id: String, node: String },
    /// Answers with [`SpeedReading`], see [`Call::History`].
    #[serde(rename = "account.speed")]
    Speed { id: String },
    /// Answers with [`History`]. Both only look. Ask only while somebody sees
    /// the answer.
    #[serde(rename = "account.history")]
    History { id: String },
    /// Answers with [`TaildropHistory`], in any state of the account.
    #[serde(rename = "taildrop.history")]
    TaildropHistory { id: String },
    /// Answers with [`DriveDownloadsBegun`]: one that is refused does not stop
    /// the others. With the error "drive_save" nothing has begun, because
    /// files cannot be saved in `folder`. That is as in
    /// [`Call::DriveDownload`], which can have this error too.
    #[serde(rename = "drive.download_all")]
    DriveDownloadAll {
        id: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        folder: String,
        items: Vec<DriveDownloadItem>,
    },
    /// Changes only what is not `None` or 0, see [`Drive`]. An empty `folder`
    /// is the one of Taildrop, and there can be up to 4 at once.
    #[serde(rename = "drive.settings")]
    DriveSettings {
        id: String,
        #[serde(default, skip_serializing_if = "Option::is_none")]
        folder: Option<String>,
        #[serde(default, skip_serializing_if = "is_zero")]
        at_once: u32,
    },
    /// Answers with [`ByeDpiAvailable`]. It starts nothing.
    #[serde(rename = "byedpi.available")]
    ByeDpiAvailable {},
    /// Answers with [`admin_policy_server::Server`], once for each saved
    /// review. It sends the saved policy to the server, which the question
    /// about the save names, and changes nothing.
    #[serde(rename = "admin.policy_after")]
    AdminPolicyAfter { profile: String, review: String },
    /// Answers with [`admin_policy_model::Covers`], only from the text.
    #[serde(rename = "admin.policy_covers")]
    AdminPolicyCovers { profile: String, text: String, path: String },
    /// Answers with [`admin_policy_derp::Derp`]. Nothing is downloaded or
    /// measured for it.
    #[serde(rename = "admin.policy_derp")]
    AdminPolicyDerp(admin_policy::PolicyParams),
    /// Answers with [`admin_policy_model::Edited`], which is only a text. Ask
    /// the user before excluding a region.
    #[serde(rename = "admin.policy_region")]
    AdminPolicyRegion {
        profile: String,
        text: String,
        id: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        exclude: bool,
    },
    /// Answers with [`TailcatLog`]: what this layer has seen of a tunnel.
    #[serde(rename = "tailcat.log")]
    TailcatLog { id: String },
    /// Answers with [`admin_device::Network`]. The ID is the device's.
    #[serde(rename = "admin.device_network")]
    AdminDeviceNetwork { profile: String, id: String },
    /// Answers with [`admin_policy_tags::Tags`], from the server's policy.
    #[serde(rename = "admin.policy_tags")]
    AdminPolicyTags { profile: String },
    /// Answers with [`admin_scopes::Rights`]. Only for an OAuth client.
    #[serde(rename = "admin.rights")]
    AdminRights { profile: String },
    /// The password of the profile's own SOCKS5 proxy. An empty one removes
    /// it, and the layer never sends it back. The address and the user are
    /// those that were shown: for others, the layer does not keep it.
    #[serde(rename = "admin.socks_password")]
    AdminSocksPassword {
        profile: String,
        address: String,
        user: String,
        #[serde(default, skip_serializing_if = "String::is_empty")]
        password: String,
    },
    /// Answers with [`admin_hosted::Hosted`]. It asks servers, so it needs the
    /// user's click. The names are such as "svc:web".
    #[serde(rename = "admin.hosted")]
    AdminHosted {
        account: String,
        #[serde(default, skip_serializing_if = "Vec::is_empty")]
        names: Vec<String>,
    },
    /// Answers with [`admin_server::ServerKeys`]. Only for a Headscale.
    #[serde(rename = "admin.server_keys")]
    AdminServerKeys {
        profile: String,
        #[serde(default, skip_serializing_if = "std::ops::Not::not")]
        refresh: bool,
    },
    #[serde(rename = "shutdown")]
    Shutdown { stop_accounts: bool },
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize)]
#[cfg_attr(test, derive(Deserialize))]
#[serde(rename_all = "lowercase")]
pub enum ProxyAuthAction {
    /// Answers with [`ProxyAuth`]. Only when the user asks to see or copy it.
    Get,
    /// With a user name and a password.
    Set,
    /// A new random password. The user name may be empty.
    Generate,
    Clear,
}

/// Has no `Debug` on purpose, and is never in a [`Snapshot`].
#[derive(Clone, PartialEq, Deserialize)]
#[cfg_attr(test, derive(Serialize))]
pub struct ProxyAuth {
    pub user: String,
    pub password: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TrustedNetwork {
    pub on: bool,
    pub networks: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub key: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub source: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub fallback_reason: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub action_problem: String,
    pub trusted: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Pac {
    pub on: bool,
    pub domains: Vec<String>,
    pub cgnat: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

/// All devices that are not here are idle, and have sent and received nothing.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Traffic {
    pub devices: Vec<DeviceTraffic>,
    /// When the counters were read, without any of its own. Without `clock`
    /// and `run` that is not certain, and there is no speed.
    #[serde(default, skip_serializing_if = "SpeedReading::is_none")]
    pub read: SpeedReading,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DeviceTraffic {
    pub id: String,
    /// "idle", "direct", "relay", "peer_relay", or something else that is not
    /// known. See `Path*` in Go.
    pub path: String,
    /// An address, or the code of the region of a "relay".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub addr: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub rx: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub tx: i64,
    /// The name of that region, usually its city. Empty is not known. Show it
    /// only as text.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay_name: String,
    /// Only between two answers with the same one, which is not 0, nothing
    /// that was counted is lost.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub session: i64,
}

/// What else is known about a device. Empty is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Device {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub os_version: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub distro: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub model: String,
    /// Of its Tailscale.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub version: String,
    /// The login name. A device with tags has none.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    /// The public one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node_key: String,
    /// The networks behind it, without those of an exit node. The last entry
    /// of a list here that is too long says how many are missing.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<String>,
    /// The code of its home region, also if that is not used now.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub peer_api: Vec<String>,
    /// It says that it runs Tailscale SSH.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub ssh: bool,
    /// The names of what the control server gave it.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub capabilities: Vec<String>,
    /// The names of what the tailnet's rules let it do here.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub grants: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub services: Vec<Service>,
    /// These are Unix times, or 0 if they are not known.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub created: i64,
    /// When something was last sent to it.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_write: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_handshake: i64,
    /// Of `relay`, as in [`DeviceTraffic`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay_name: String,
}

/// An exit node that tailscaled suggests.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Suggestion {
    /// "found", "none", "not_ready", "unavailable", or something else that is
    /// not known. The rest is only there if it was found.
    pub status: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub city: String,
    /// How tailscaled compares: "nearest", "priority", or something else.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub rule: String,
}

fn is_zero_i64(n: &i64) -> bool {
    *n == 0
}

#[derive(Deserialize)]
pub struct Message {
    #[serde(default)]
    pub id: u64,
    pub result: Option<serde_json::Value>,
    pub error: Option<Error>,
    #[serde(default)]
    pub event: String,
    pub snapshot: Option<Snapshot>,
    /// Only with the error "protocol_mismatch", and not from an old layer.
    pub layer: Option<Build>,
}

#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
pub struct Error {
    /// What to do about it; see `Code*` in Go. The client's own errors have
    /// the code "client".
    pub code: String,
    /// The reason in words, to be shown.
    pub message: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason_code: String,
}

impl std::fmt::Display for Error {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        f.write_str(&self.message)
    }
}

impl std::error::Error for Error {}

#[derive(Deserialize)]
pub struct Hello {
    pub protocol: u32,
    pub version: String,
    pub snapshot: Snapshot,
    /// [`Build::time`]. Empty is not known.
    #[serde(default)]
    pub build: String,
    /// See [`crate::Backend::can`].
    #[serde(default)]
    pub capabilities: Vec<String>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Snapshot {
    pub seq: u64,
    pub accounts: Vec<Account>,
    /// `None` is an older layer, which has no tunnels.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tailcat: Option<Tailcat>,
    /// The admin profiles with checks in the background.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub admin: Vec<admin_checks::Found>,
    /// `None` is an older layer, which knows no tokens.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub agents: Option<Agents>,
    /// `None` is an older layer, which has no DNS bridge.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub dns_bridge: Option<DnsBridge>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Process {
    #[default]
    Stopped,
    Starting,
    Running,
    Waiting,
    Failed,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Account {
    pub id: String,
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub control_url: String,
    pub socks_addr: String,
    /// Empty while the HTTP proxy is off, see [`Options::http_off`].
    pub http_addr: String,
    /// The HTTP port, also while the proxy is off. 0 from an older layer.
    #[serde(default, skip_serializing_if = "is_zero_u16")]
    pub http_port: u16,
    pub process: Process,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub pid: u32,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// tailscaled's own state, such as "NeedsLogin" or "Running".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub login_url: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, rename = "self", skip_serializing_if = "Option::is_none")]
    pub node: Option<Node>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub exit_node: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub peers: Vec<Node>,
    /// `None` is "not known", for example while tailscaled does not run.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub prefs: Option<Prefs>,
    pub options: Options,
    /// `None` while the kill switch is off, and while its state is not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub kill_switch: Option<KillSwitch>,
    /// `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub taildrop: Option<Taildrop>,
    /// The proxy for the control server that tailscaled was started with, or
    /// will be, without a name. Empty is none, and `None` is "not known".
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub control_proxy_in_use: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub control_problem: Option<ControlProblem>,
    /// The warnings of tailscaled, the most severe first.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub health: Vec<Health>,
    /// Proxies of the environment that are our own, so tailscaled does not get
    /// them. Without names and passwords.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub control_proxy_ignored: Vec<String>,
    /// `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub settings: Option<Settings>,
    /// Only while tailscaled may not follow `settings` for the tailnet: the
    /// layer could not write them for it, and tries again by itself.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reach: Option<Reach>,
    /// Only in a stopped account that the layer has stopped by itself, see
    /// [`Settings::stop_if_open`].
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reach_stopped: Option<ReachStopped>,
    /// How many devices [`Call::RemoteList`] has.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub remote_paired: u32,
    /// `None` is an older layer, which has no Taildrive.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub drive: Option<Drive>,
    /// `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub byedpi: Option<ByeDpi>,
    /// `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub drive_proxy: Option<DriveProxy>,
    /// `None` is an older layer, which shares no folders.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub sharing: Option<Sharing>,
    /// `None` if the proxies are not open to the local network, but only with
    /// `lan_known`. Without it the layer is older, and nothing is known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub lan: Option<Lan>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub lan_known: bool,
    /// `None` is an older layer, which cannot be managed.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub managed: Option<Managed>,
    /// For `problem`, see `reasons.go`. Others may come.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem_code: String,
    /// While the layer waits for the exit node to come back, and none is
    /// selected. An older layer never sends it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit_direct: Option<ExitDirect>,
}

/// The layer has selected no exit node until this one is back, see
/// [`Call::ExitDirect`]. Meanwhile programs connect directly.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ExitDirect {
    /// The stable node ID that it waits for.
    pub node: String,
    /// Its name when it went away.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// [`Settings::exit_direct_auto`] did it, not a click.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub auto: bool,
    /// The node is to be selected again as soon as tailscaled answers.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub ending: bool,
    /// Why the last step failed.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

/// Why the layer has stopped an account by itself, until it is started.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ReachStopped {
    /// As in [`Reach`].
    pub reason: String,
    /// A code for [`Self::reason`], or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason_code: String,
    /// Why the stop is not recorded yet. The next layer may then start the
    /// account again.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub not_saved: String,
    /// A code for [`Self::not_saved`], or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub not_saved_code: String,
}

/// What tailscaled does while it does not have the settings for the tailnet.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Reach {
    /// "may_be_open": the earlier settings are in force and let the tailnet
    /// reach something that is shown as closed. "not_applied": they are in
    /// force, but only what was to be opened is missing. "all_closed":
    /// tailscaled lets the tailnet reach nothing on this computer. Any other
    /// value must be taken for "may_be_open".
    pub state: String,
    /// Why the settings could not be written, in the layer's words.
    pub reason: String,
    /// A code for [`Self::reason`], or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason_code: String,
}

/// Settings of an account that need no restart of tailscaled. Those for the
/// tailnet take effect after about a second, for new connections.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Settings {
    /// How often in a row tailscaled is started again, 0 for no limit.
    pub restart_limit: u32,
    /// The devices of the tailnet may use this account's proxy. It then does
    /// not connect to this computer itself.
    pub open_socks: bool,
    pub open_http: bool,
    /// The other ports are closed to the tailnet, except `open_ports`.
    pub strict: bool,
    /// For example "5555,udp:1234".
    pub open_ports: String,
    /// Turns off a protection: an open SOCKS5 proxy does not check from which
    /// device of its tailnet the UDP comes. `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub open_udp: Option<bool>,
    /// The layer stops the account if [`Account::reach`] has been
    /// "may_be_open" for about a minute. `None` is an older layer, which
    /// never does this.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub stop_if_open: Option<bool>,
    /// The layer goes direct by itself while the exit node is gone, only while
    /// the kill switch is certainly off. `None` is an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit_direct_auto: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub managed_port_open: Option<bool>,
}

/// What tailscaled's own warnings say about the kill switch.
#[derive(Clone, Copy, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct KillSwitch {
    /// The selected exit node has no route, and something was refused.
    pub blocking: bool,
    /// In the last minute public names were asked directly.
    pub direct_dns: bool,
}

/// tailscaled cannot reach the control server.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ControlProblem {
    /// tailscaled's error, or empty if it has none.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    /// Unix seconds.
    pub since: i64,
    /// It goes on with the last network map.
    pub network_works: bool,
}

/// Settings that tailscaled reads when it starts.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Options {
    /// Nothing goes around a selected exit node. The others need it.
    pub kill_switch: bool,
    /// Public names may be asked directly once every way through the exit
    /// node has failed.
    pub kill_switch_dns: bool,
    /// Other networks in 100.64.0.0/10 are allowed directly.
    pub kill_switch_cgnat: bool,
    /// The proxies need a password, see [`Call::ProxyAuth`].
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub proxy_auth: bool,
    /// Empty is the system's, "none" is none. Without its password.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub control_proxy: String,
    /// There is a password.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub control_proxy_password: bool,
    /// IP addresses with commas. Empty is the default.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub dns_servers: String,
    /// They are never asked instead of the tailnet's DNS.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub dns_rescue_off: bool,
    /// A DNS-over-HTTPS server for the names that programs give the proxies,
    /// except for the tailnet's. Empty: tailscaled's own resolver, as for
    /// 100.100.100.100. Never this computer's DNS.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy_doh: String,
    /// Networks with commas that are reached directly, around the exit node.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kill_switch_allow: String,
    /// Port 80 of an https:// control server is tried before port 443.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub control_port_80: bool,
    /// The system's search domains are added also to names that the kill
    /// switch may ask directly. It is a leak.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub kill_switch_search: bool,
    /// It is noticed sooner that the sender of a file is gone.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub taildrop_watch: bool,
    /// DNS servers are asked directly, and not through a SOCKS5 proxy for the
    /// control server.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub dns_without_control_proxy: bool,
    /// The system's proxy (WinHTTP on Windows) is not asked for the control
    /// server. A proxy set here or in HTTP(S)_PROXY still works.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub no_system_proxy: bool,
    /// ByeDPI is on, and `control_proxy` is kept but not used.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub byedpi: bool,
    /// As the user wrote them. Empty is the built-in profile.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub byedpi_flags: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub byedpi_no_ipv6: bool,
    /// The user's own program, or empty for the one of the package.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub byedpi_program: String,
    /// tailscaled does not start from a saved network map and saves none.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub netmap_cache_off: bool,
    /// Turns off the pause after a wrong proxy password from the local network.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub lan_auth_delay_off: bool,
    /// tailscaled runs without its HTTP proxy. SOCKS5 is always on.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub http_off: bool,
}

/// The settings as tailscaled has them. A logout resets them.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Prefs {
    /// Empty for the computer's own name.
    pub hostname: String,
    /// Reach the subnets behind other devices.
    pub accept_routes: bool,
    /// Refuse incoming connections.
    pub shields_up: bool,
    /// Only with the kill switch: without a way through the exit node, local
    /// addresses are reached directly.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub exit_node_lan: bool,
    /// 100.100.100.100 does not ask the DNS servers of the tailnet.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub tailnet_dns_off: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Node {
    pub id: String,
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub os: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
    pub online: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub exit_node_option: bool,
    /// Unix time, or 0 if it is online or that is not known.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_seen: i64,
    /// Unix time, or 0 for never.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub key_expiry: i64,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub expired: bool,
    /// Only if it is another user's.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub owner: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    /// "in" from another tailnet, "out" of somebody who may only connect to
    /// us, or something else that is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub shared: String,
    /// The program that it says it is. Not to be trusted.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub app: String,
    /// "available", or why it cannot receive files. Empty is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub taildrop: String,
    /// Where the device says it is, as people write it. Empty if it does not
    /// say. Only for showing and sorting.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country: String,
    /// ISO 3166-1 alpha-2.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country_code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub city: String,
    /// Tells cities of one name apart.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub city_code: String,
    /// The exit node of one place with the highest is the one to use first. 0
    /// is no preference. It comes from the control server.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub priority: i64,
}

fn is_zero_u16(n: &u16) -> bool {
    *n == 0
}

fn is_zero(n: &u32) -> bool {
    *n == 0
}

/// This computer has logged out: its key is gone.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct LoggedOut {
    /// Why the control server did not confirm it, or empty. Then it may still
    /// list the device.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub unconfirmed: String,
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::{Value, from_value, to_value};

    /// Everything that Go writes must survive reading and writing here. A
    /// field that only Go knows is lost on the way, so this fails.
    #[test]
    fn same_as_go() {
        let schema: Value = serde_json::from_str(include_str!("../../../schema/v1.json")).unwrap();
        assert_eq!(schema["version"], VERSION);

        let requests = schema["requests"].as_array().unwrap();
        assert!(requests.len() >= 16);
        for r in requests {
            let call: Call = from_value(r.clone()).unwrap();
            let request = Request { id: r["id"].as_u64().unwrap(), call: &call };
            assert_eq!(&to_value(request).unwrap(), r);
        }

        let hello: Message = from_value(schema["hello"].clone()).unwrap();
        let hello: Hello = from_value(hello.result.unwrap()).unwrap();
        assert_eq!((hello.protocol, hello.version.as_str()), (VERSION, "0.1.0"));
        assert_eq!(hello.build, "20261201021800");
        assert_eq!(hello.capabilities, [TUN_PREVIEW]);
        assert_eq!(to_value(&hello.snapshot).unwrap(), schema["hello"]["result"]["snapshot"]);

        let logout: Vec<LoggedOut> = from_value(schema["nodes"]["logout"].clone()).unwrap();
        assert_eq!(to_value(&logout).unwrap(), schema["nodes"]["logout"]);
        assert_eq!(logout[1].unconfirmed, "the reason");

        let (mut accounts, mut errors, mut snapshots, mut shutdowns) = (0, 0, 0, 0);
        for value in schema["messages"].as_array().unwrap() {
            let m: Message = from_value(value.clone()).unwrap();
            match (m.event.as_str(), m.error, m.snapshot) {
                ("snapshot", None, Some(s)) => {
                    assert_eq!(to_value(s).unwrap(), value["snapshot"]);
                    snapshots += 1;
                }
                ("shutdown", None, None) => shutdowns += 1,
                ("", Some(e), None) => {
                    assert_eq!(m.layer.map(|layer| to_value(layer).unwrap()).as_ref(), value.get("layer"));
                    assert_eq!(value.get("layer").is_some(), e.code == "protocol_mismatch");
                    assert_eq!(to_value(e).unwrap(), value["error"]);
                    errors += 1;
                }
                ("", None, None) if value["id"] == 362 => {
                    let pac: Pac = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(pac).unwrap(), value["result"]);
                }
                ("", None, None) if value["id"] == 363 => {
                    let bridge: DnsBridge = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(bridge).unwrap(), value["result"]);
                }
                ("", None, None) if value["id"] == 360 => {
                    let trusted: TrustedNetwork = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(trusted).unwrap(), value["result"]);
                }
                ("", None, None) if value["result"]["id"].is_string() => {
                    let account: Account = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(account).unwrap(), value["result"]);
                    accounts += 1;
                }
                ("", None, None) if value["result"]["password"].is_string() => {
                    let auth: ProxyAuth = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(auth).unwrap(), value["result"]);
                }
                // The app follows the files in the snapshot and needs no IDs.
                ("", None, None) if value["result"]["sends"].is_array() => {}
                ("", None, None) if value["result"]["lines"].is_array() => {
                    let logs: crate::diagnostics::Logs = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(logs).unwrap(), value["result"]);
                }
                ("", None, None) if value["result"]["checks"].is_array() => {
                    let checks: crate::diagnostics::Checks = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(checks).unwrap(), value["result"]);
                }
                ("", None, None) if value["result"]["found"].is_array() => {
                    let networks: crate::networks::Networks = from_value(m.result.unwrap()).unwrap();
                    assert_eq!(to_value(networks).unwrap(), value["result"]);
                }
                ("", None, None) => assert_eq!(m.result, Some(Value::Object(Default::default()))),
                _ => panic!("neither an answer nor a known event: {value}"),
            }
        }
        assert_eq!((accounts, errors, snapshots, shutdowns), (1, 3, 2, 1));

        fn same<T: Serialize + serde::de::DeserializeOwned>(value: &Value) {
            let read: T = from_value(value.clone()).unwrap();
            assert_eq!(&to_value(read).unwrap(), value);
        }
        same::<Traffic>(&schema["nodes"]["traffic"]);
        same::<Device>(&schema["nodes"]["device"]);
        same::<Suggestion>(&schema["nodes"]["suggestion"]);
        same::<Vec<WebCheck>>(&schema["nodes"]["web_check"]);
        same::<Vec<UpdateProxy>>(&schema["nodes"]["updates"]["proxy"]);
        same::<Vec<UpdateCheck>>(&schema["nodes"]["updates"]["check"]);
        same::<Vec<ProxyPresets>>(&schema["nodes"]["proxy_presets"]);
        same::<Vec<Tun>>(&schema["nodes"]["tun"]);
        same::<Vec<TunNode>>(&schema["nodes"]["tun_node"]);
        let remote = &schema["nodes"]["remote"];
        same::<Vec<RemoteList>>(&remote["list"]);
        same::<Vec<RemoteProbe>>(&remote["probe"]);
        same::<Vec<RemotePair>>(&remote["pair"]);
        same::<Vec<RemoteForget>>(&remote["forget"]);
        same::<Vec<RemoteState>>(&remote["status"]);
        same::<Vec<RemoteText>>(&remote["text"]);
        same::<Vec<RemoteChoices>>(&remote["choices"]);
        same::<Vec<RemoteChanged>>(&remote["changed"]);
        same::<Vec<RemoteConfirmed>>(&remote["confirmed"]);
        same::<Vec<RemoteFiles>>(&remote["files"]);
        same::<Vec<RemoteStorage>>(&remote["storage"]);
        same::<Vec<Lock>>(&schema["nodes"]["lock"]);
        same::<Vec<WhoIs>>(&schema["nodes"]["whois"]);
        same::<Vec<Wake>>(&schema["nodes"]["wake"]);
        same::<Vec<DriveList>>(&schema["nodes"]["drive"]);
        same::<Vec<Exposure>>(&schema["nodes"]["exposure"]);
        same::<Vec<ServePlan>>(&schema["nodes"]["serve_plan"]);
        same::<Vec<Ping>>(&schema["nodes"]["ping"]);
        same::<Vec<Netcheck>>(&schema["nodes"]["netcheck"]);
        same::<Vec<Dns>>(&schema["nodes"]["dns"]);
        same::<Vec<DnsAnswer>>(&schema["nodes"]["dns_answer"]);
        same::<Vec<NodeOptions>>(&schema["nodes"]["node_options"]);
        same::<Vec<ExtraArgs>>(&schema["nodes"]["extra_args"]);
        same::<Vec<NetmapCache>>(&schema["nodes"]["netmap_cache"]);
        same::<Places>(&schema["nodes"]["places"]);
        same::<Vec<Live>>(&schema["nodes"]["live"]);
        same::<Vec<SystemNetwork>>(&schema["nodes"]["system_network"]);
        same::<Vec<RouteCheck>>(&schema["nodes"]["route_check"]);
        let console = &schema["nodes"]["admin"];
        same::<Vec<admin::Profiles>>(&console["profiles"]);
        same::<admin::Devices>(&console["devices"]);
        same::<admin::Users>(&console["users"]);
        same::<admin::Keys>(&console["keys"]);
        same::<Vec<admin::Preview>>(&console["preview"]);
        same::<Vec<admin::Applied>>(&console["applied"]);
        same::<Vec<admin::Journal>>(&console["journal"]);
        same::<Vec<admin::Version>>(&console["version"]);
        same::<Vec<admin_tailnet::Dns>>(&console["dns"]);
        same::<admin_tailnet::Settings>(&console["settings"]);
        same::<admin_tailnet::Webhooks>(&console["webhooks"]);
        let pages = &console["pages"];
        same::<Vec<admin_pages::Attention>>(&pages["attention"]);
        same::<Vec<admin_pages::AuditLog>>(&pages["audit"]);
        same::<Vec<admin_pages::FlowLog>>(&pages["flows"]);
        same::<admin_pages::Services>(&pages["services"]);
        same::<Vec<admin_pages::ServiceHosts>>(&pages["hosts"]);
        same::<admin_access::Invites>(&pages["invites"]);
        same::<Vec<admin_access::Shares>>(&pages["shares"]);
        same::<admin_access::Posture>(&pages["posture"]);
        same::<Vec<admin_device::Network>>(&pages["network"]);
        same::<Vec<admin_policy_tags::Tags>>(&pages["tags"]);
        same::<Vec<admin_scopes::Rights>>(&pages["rights"]);
        let scopes = pages["scopes"].as_array().unwrap().iter();
        let scopes: Vec<_> = scopes.map(|s| (s["scope"].as_str().unwrap(), s["read_only"] == true)).collect();
        assert_eq!(scopes, admin_scopes::SCOPES);
        same::<Vec<TailcatPlan>>(&schema["nodes"]["tailcat_plan"]);
        same::<TailcatText>(&schema["nodes"]["tailcat_text"]);
        same::<Vec<DriveMeasure>>(&schema["nodes"]["drive_measure"]);
        same::<Vec<CoreCli>>(&schema["nodes"]["cli"]);
        same::<Vec<Listeners>>(&schema["nodes"]["listeners"]);
        let policy = &schema["nodes"]["admin_policy"];
        same::<Vec<admin_policy::Policy>>(&policy["policy"]);
        same::<Vec<admin_policy::Lint>>(&policy["lint"]);
        same::<Vec<admin_policy::Review>>(&policy["review"]);
        same::<Vec<admin_policy::Merged>>(&policy["merged"]);
        same::<Vec<TvTarget>>(&schema["nodes"]["tv_target"]);
        same::<Vec<TvPlan>>(&schema["nodes"]["tv_plan"]);
        same::<Vec<TvStatus>>(&schema["nodes"]["tv_status"]);
        same::<Vec<DriveShares>>(&schema["nodes"]["drive_shares"]);
        same::<Vec<DriveSharePlan>>(&schema["nodes"]["drive_share_plan"]);
        same::<Vec<LanAddresses>>(&schema["nodes"]["lan"]);
        same::<Vec<admin_policy_reach::Names>>(&policy["names"]);
        same::<Vec<admin_policy_reach::Reach>>(&policy["reach"]);
        same::<Vec<admin_policy_reach::Preview>>(&policy["preview"]);
        same::<Vec<admin_policy_reach::Map>>(&policy["map"]);
        same::<admin_policy_template::Templates>(&policy["templates"]);
        same::<Vec<admin_policy_template::Plan>>(&policy["plan"]);
        same::<Vec<admin_policy_template::Update>>(&policy["templates_update"]);
        same::<Vec<admin_policy_model::Model>>(&policy["model"]);
        same::<Vec<admin_policy_model::Edited>>(&policy["edited"]);
        same::<Vec<admin_policy_model::Covers>>(&policy["covers"]);
        same::<Vec<admin_policy_derp::Derp>>(&policy["derp"]);
        same::<backup::BackupFile>(&schema["nodes"]["backup_file"]);
        same::<backup::BackupContents>(&schema["nodes"]["backup"]);
        same::<backup::BackupRestored>(&schema["nodes"]["backup_restored"]);
        same::<backup::BackupPresetsImported>(&schema["nodes"]["backup_proxy_presets"]);
        same::<Vec<ManagedPage>>(&schema["nodes"]["managed"]["page"]);
        // It has no Debug.
        let code: ManagedCode = from_value(schema["nodes"]["managed"]["code"].clone()).unwrap();
        assert_eq!(to_value(&code).unwrap(), schema["nodes"]["managed"]["code"]);
        same::<Vec<AgentsPage>>(&schema["nodes"]["agents"]["page"]);
        let created: AgentCreated = from_value(schema["nodes"]["agents"]["created"].clone()).unwrap(); // the same
        assert_eq!(to_value(&created).unwrap(), schema["nodes"]["agents"]["created"]);
        same::<Vec<SpeedReading>>(&schema["nodes"]["speed"]);
        same::<Vec<History>>(&schema["nodes"]["history"]);
        same::<Vec<TaildropHistory>>(&schema["nodes"]["taildrop_history"]);
        same::<DriveDownloadsBegun>(&schema["nodes"]["drive_begun"]);
        same::<Vec<TailcatLog>>(&schema["nodes"]["tailcat_log"]);
        same::<Vec<admin_hosted::Hosted>>(&schema["nodes"]["admin_hosted"]);
        same::<Vec<admin_server::ServerKeys>>(&schema["nodes"]["admin_server_keys"]);
        same::<Vec<DriveChange>>(&schema["nodes"]["drive_change"]);
        same::<DriveDeleted>(&schema["nodes"]["drive_deleted"]);
        same::<Vec<DriveRead>>(&schema["nodes"]["drive_read"]);
        same::<DriveUploadsBegun>(&schema["nodes"]["drive_uploads_begun"]);
    }
}
