package protocol

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "write schema/v1.json")

// TestSchema keeps schema/v1.json equal to what the Go types make. The Rust
// tests read the same file, so the two sides cannot drift apart unnoticed. A
// change that an old client would misread needs a new Version.
func TestSchema(t *testing.T) {
	raw := func(v any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	yes, no, node, host, ownHost := true, false, "nExit", "pc", ""
	account := Account{
		ID: "0123456789ab", Name: "Home", ControlURL: "http://headscale.lan:8080",
		SocksAddr: "127.0.0.1:1055", HTTPAddr: "127.0.0.1:1056",
		Process: ProcessRunning, PID: 42, State: "Running", User: "user@example.com", ExitNode: node,
		Self:  &Node{ID: "nSelf", Name: "pc.example.ts.net", OS: "windows", IPs: []string{"100.64.0.1", "fd7a:115c:a1e0::1"}, Online: true},
		Peers: []Node{{ID: node, Name: "exit.example.ts.net", ExitNodeOption: true}},
		Prefs: &Prefs{Hostname: host, ShieldsUp: true},
	}
	account.Options = Options{KillSwitch: true, KillSwitchDNS: true, ProxyAuth: true}
	account.KillSwitch = &KillSwitch{Blocking: true}
	account.Peers = append(account.Peers, Node{
		ID: "nShared", Name: "phone.other.ts.net", OS: "android", LastSeen: 1790000000, KeyExpiry: 1800000000,
		Expired: true, Owner: "bob@example.com", Tags: []string{"tag:server"}, Shared: SharedIn, App: "tailsocks",
	})
	account.Health = []Health{
		{Code: "no-derp-home", Severity: SeverityMedium, Title: "No home relay server", Text: "The reason.", Since: 1790000000, Connectivity: true},
		{Code: "control-health.1", Severity: SeverityLow, Title: "A message", Text: ""},
	}
	stopped := Account{
		ID: "ba9876543210", Name: "Work", SocksAddr: "127.0.0.1:1057", HTTPAddr: "127.0.0.1:1058",
		Process: ProcessFailed, Problem: "the reason", LoginURL: "https://login.example.com/a/1",
	}
	account.Peers[0].Taildrop = TaildropAvailable
	account.Taildrop = &Taildrop{
		Folder: "/home/me/Downloads/TailSocks/Home-012345", OwnFolder: true,
		Problem: "the reason", Waiting: 1,
		Incoming: []IncomingFile{{Name: "a.iso", From: "phone", Size: 1000, Received: 500, Speed: 100, Stalled: true}},
		Received: []ReceivedFile{
			{ID: "R2", Name: "b.txt", Path: "/home/me/b (1).txt", From: "phone", Size: 5, At: 1790000000, Note: "the note"},
			{ID: "R1", Name: "c.txt", At: 1780000000, Error: "the reason"},
		},
		Sends: []Send{{ID: "S1", Node: node, NodeName: "exit", Name: "d.txt", Size: 9, Sent: 4, Speed: 2, State: SendFailed, Error: "the reason", Busy: true, Reason: SendReasonBusy}},
	}
	controlProxy, proxyPassword, dnsServers, direct := "http://me@proxy.lan:3128", "example", "192.168.1.1,9.9.9.9", ""
	account.Options.ControlProxy, account.Options.ControlProxyPassword = controlProxy, true
	account.Options.DNSServers, account.Options.DNSRescueOff = dnsServers, true
	account.ControlProxyInUse, stopped.ControlProxyInUse = &direct, &controlProxy
	account.ControlProblem = &ControlProblem{Reason: "connection refused", Since: 1796064738, NetworkWorks: true}
	account.Options.KillSwitchAllow = "198.18.0.0/24,fd00:1::/64"
	account.ControlProxyIgnored = []string{"http://127.0.0.1:1056"}
	account.Options.ControlPort80 = true
	account.Prefs.ExitNodeLAN, account.Prefs.TailnetDNSOff = true, true
	openPorts, restarts := "5555,udp:1234", 0
	account.Settings = &Settings{RestartLimit: 5, OpenSocks: true, Strict: true, OpenPorts: openPorts, OpenUDP: true, ExitDirectAuto: true}
	stopped.Reach = &Reach{ReachMayBeOpen, "the reason", ReasonDisk}
	account.Settings.StopIfOpen = true
	stopped.ReachStopped = &ReachStopped{"the reason", ReasonReachWrite, "no space", ReasonDisk}
	socksPort, autoPort := 1080, 0
	onFailure := "direct"
	latency := 12.5
	tunServer, lanServer, none := TUNTailscale, "http://headscale.lan:8080", ""
	serveAdd := ServeChange{
		ID: "0123456789ab", Action: ServeAdd, Port: 443, Path: "/app", Listen: ServeHTTPS, Target: "localhost:3000", Funnel: true,
	}
	serveEntry := ServeEntry{
		Address: "https://pc.example.ts.net/app", Listen: ServeHTTPS, Kind: ServeProxy, Target: "http://localhost:3000",
		Port: 443, Host: "pc.example.ts.net", Path: "/app",
		Internet: true, Unused: true, OtherName: true, OwnProxy: true, Fixed: ServeForeground,
	}
	account.Options.KillSwitchSearch, account.Options.TaildropWatch = true, true
	account.Options.DNSWithoutControlProxy, account.Options.NoSystemProxy = true, true
	account.Options.HTTPOff, account.HTTPPort = true, 8080
	account.RemotePaired = 1
	account.ProblemCode, account.Taildrop.ProblemCode = ReasonPort, ReasonFolder
	account.Taildrop.Received = append(account.Taildrop.Received, ReceivedFile{
		ID: "R9", Name: "half.txt", Size: 9, At: 1790000000, Error: "the transfer stopped after 4 bytes", Reason: ReasonIncomplete,
	})
	account.Peers = append(account.Peers, Node{
		ID: "nMullvad", Name: "se-got-wg-001.mullvad.ts.net", ExitNodeOption: true, Online: true,
		Country: "Sweden", CountryCode: "SE", City: "Gothenburg", CityCode: "GOT", Priority: 70,
	})
	account.Taildrop.Sends = append(account.Taildrop.Sends, Send{ID: "S2", Node: node, NodeName: "exit", Name: "e.txt", Size: 3, Sent: 3, State: SendDone, At: 1790000100},
		Send{ID: "S3", Node: node, NodeName: "exit", Name: "f.txt", Size: 3, Sent: 3, State: SendFailed, Error: "the reason", At: 1790000100, Unsure: true})
	shared := []string{"nas", "docs", "a.txt"}
	account.Drive, stopped.Drive = &Drive{[]DriveDownload{
		{"D1", shared, "/home/me", 9, 4, 2, DownloadFailed, "/home/me/a.txt", "the note", DriveBroken, "the reason", nil},
		{ID: "D2", Path: shared, Size: -1, State: DownloadQueued},
	}, "/home/me", 3, nil}, &Drive{}
	byeDPIFlags, byeDPIProgram := "-s1 -d3+s", "/home/me/ciadpi"
	account.Options.ByeDPI, account.Options.ByeDPINoIPv6 = true, true
	account.Options.ByeDPIFlags, account.Options.ByeDPIProgram = byeDPIFlags, byeDPIProgram
	account.ByeDPI = &ByeDPI{State: ByeDPIRunning, Addr: "127.0.0.1:20001", BuiltIn: true, Ignored: []string{"-i", "0.0.0.0"}}
	stopped.ByeDPI = &ByeDPI{State: ByeDPIFailed, Problem: "the reason", ProblemCode: ReasonByeDPIStart, Bundled: true}
	account.Options.NetmapCacheOff = true
	offered, tags, relayPort := "10.0.0.0/8, fd00::/8", "tag:server", uint16(40000)
	relay := "40000"
	account.Drive.Downloads = append(account.Drive.Downloads, DriveDownload{
		ID: "D3", Path: shared[:2], Size: 9, Loaded: 4, State: DownloadCanceled, Saved: "/home/me/docs",
		Tree: &DriveSaved{AllFiles: 5, AllFolders: 2, Files: 1, Folders: 2, Skipped: 1, Failed: 2, Unlisted: 1},
	})
	account.Drive.Uploads = []DriveUpload{
		{"U1", shared, "/home/me/a.txt", 9, 4, 2, DownloadFailed, DriveExists, "the reason", "the error", nil},
		{ID: "U2", Path: shared[:2], Local: "/home/me/docs", Size: -1, State: DownloadQueued, Tree: &DriveSaved{AllFiles: 5, AllFolders: 2, Files: 1, Folders: 2, Skipped: 1, Failed: 1, Unlisted: 1}},
	}
	account.DriveProxy = &DriveProxy{true, true, DriveProxyFailed, "127.0.0.1:20002", "the reason", true, true}
	stopped.DriveProxy = &DriveProxy{State: DriveProxyOff}
	pausedEntry := ServeEntry{
		Address: "pc.example.ts.net:5432", Listen: ServeTLS, Kind: ServeForward, Target: "localhost:5432", Port: 5432,
		ProxyProtocol: 2, Short: true, Cert: "pc.example.ts.net", Service: "svc:web", Group: 1,
	}
	serveRef := &ServeRef{Port: 443, Host: "pc.example.ts.net", Path: "/app"}
	account.LAN = &LAN{[]LANState{
		{LANAddress{"en0", "192.168.1.5"}, LANOpen, "", ""},
		{LANAddress{"en0", "fd12::5"}, LANClosed, LANWhyAddress, "the reason"},
	}, true, true, "the reason"}
	managedEvents := []ManagedEvent{
		{2, 1790000100, "nShared", "phone", RemoteGuest, ManagedDenied, "wrong_token", false, 0},
		{1, 1790000000, node, "phone", RemoteOwner, ManagedIdentify, "", true, 3},
	}
	managedRights := ManagedRights{[]string{"status", "exit_node.set"}, []string{"status"}}
	managedChange := ManagedChange{"g1", ManagedExitNodeKey, "auto:any", node, "nPhone", "phone", RemoteGuest, 60, true, "the reason", ManagedReasonProtected}
	account.Managed = &Managed{
		true, ManagedFailed, "the reason", 1, true, "no space", managedEvents[1:], &managedChange, "damaged", true, true, 1,
	}
	stopped.Managed = &Managed{State: ManagedOff}
	account.LANKnown = true
	account.ExitDirect = &ExitDirect{node, "amsterdam", true, true, "the reason"}
	account.Options.LANAuthDelayOff = true
	forwards := []TailcatForward{{"127.0.0.1:8080", "80", false}, {"127.0.0.1:5353", "53", true}}
	serves := TailcatServes{[]string{"127.0.0.1:22"}, []string{"127.0.0.1:53"}, TailcatListed, 1}
	account.Sharing = &Sharing{On: true, Served: 1, Problem: DriveShareFailed, Reason: "the reason"}
	sharedFolder := DriveShare{
		Name: "docs", Path: "/home/me", Real: "/data/me", State: DriveShareServed, Reason: "the reason",
		ReadOnly: true, Data: true, Home: true, System: true,
		Access: &DriveAccess{Read: 1, Write: 1, Unchecked: 2, Devices: []DriveAccessDevice{
			{"phone.example.ts.net", "bob@example.com", true}, {Name: "nas.example.ts.net"},
		}},
	}
	snap := Snapshot{Seq: 7, Accounts: []Account{account, stopped}, Tailcat: &Tailcat{[]TailcatTunnel{{
		ID: "0123456789cd", Name: "Server", Kind: TailcatClient, State: TailcatConnected, Problem: "the reason",
		Path: TailcatDirect, LatencyMS: 12, Active: 3, Forwards: forwards, Socks: "127.0.0.1:1080",
		Relays: []string{"derp.lan:8443 (192.168.1.2)"}, LookedUp: true,
	}, {
		ID: "0123456789ce", Name: "This computer", Kind: TailcatServer, State: TailcatServing, Address: true, Served: 9, TailcatServes: serves,
		Active: 3, Clients: 2,
	}}, "the reason"}, Admin: []AdminFound{{"p1", "Work", 3, 2}, {Profile: "p2", Name: "Home"}}}
	accountID, bridgeAddress, bridgePort := "0123456789ab", "127.0.0.1", 1053
	snap.DNSBridge = &DNSBridge{
		On: true, Account: accountID, Address: bridgeAddress, Port: bridgePort, State: DNSBridgeOn, Listen: "127.0.0.1:1053",
		Problem: "the account is stopped", Queries: 12, Failures: 3,
	}
	snap.Agents = &Agents{2, "the reason", "what may come back", []AgentQuestion{{
		"q1", "Claude Code", "select_exit_node", AgentClassRisky, "0123456789ab", "Home",
		[]AgentDetail{{"exit_node", "exit.example.ts.net"}}, 1790000120,
	}, {ID: "q2", Agent: "Codex", Tool: "check_network", Class: AgentClassNormal, Until: 1790000120}}}
	agentLevel, agentAccounts, agentTime := AgentRead, []string{}, int64(3600)
	agentCall := AgentEvent{1790000100, "t1", "Claude Code", "get_health", "0123456789ab", AgentDone, 3}
	got, err := json.MarshalIndent(struct {
		Version  int       `json:"version"`
		Requests []Request `json:"requests"`
		Hello    Message   `json:"hello"`
		Messages []Message `json:"messages"`
		Nodes    any       `json:"nodes"`
	}{
		Version,
		[]Request{
			{1, MethodHello, raw(HelloParams{Protocol: Version, Client: "app", Events: true})},
			{2, MethodAccountAdd, raw(AddParams{"Home", "http://headscale.lan:8080", nil})},
			{3, MethodAccountAdd, raw(AddParams{Name: "Work"})},
			{4, MethodAccountRemove, raw(AccountParams{"0123456789ab"})},
			{5, MethodAccountStart, raw(AccountParams{"0123456789ab"})},
			{6, MethodAccountStop, raw(AccountParams{"0123456789ab"})},
			{7, MethodAccountLogin, raw(LoginParams{ID: "0123456789ab"})},
			{8, MethodAccountLogin, raw(LoginParams{"0123456789ab", "tskey-auth-example"})},
			{9, MethodAccountSet, raw(SetParams{ID: "0123456789ab", Connected: &yes})},
			{10, MethodAccountSet, raw(SetParams{ID: "0123456789ab", ExitNode: &node})},
			{11, MethodShutdown, raw(ShutdownParams{StopAccounts: true})},
			{12, MethodAccountPrefs, raw(PrefsParams{ID: "0123456789ab", Hostname: &host, AcceptRoutes: &yes})},
			{13, MethodAccountPrefs, raw(PrefsParams{ID: "0123456789ab", Hostname: &ownHost})},
			{14, MethodAccountPrefs, raw(PrefsParams{ID: "0123456789ab", ShieldsUp: &no})},
			{15, MethodAccountRename, raw(RenameParams{"0123456789ab", "Home"})},
			{16, MethodAccountLogout, raw(AccountParams{"0123456789ab"})},
			{17, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", KillSwitch: &yes})},
			{18, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", KillSwitchDNS: &yes, KillSwitchCGNAT: &no})},
			{19, MethodAccountProxyAuth, raw(ProxyAuthParams{ID: "0123456789ab", Action: ProxyAuthGet})},
			{20, MethodAccountProxyAuth, raw(ProxyAuthParams{"0123456789ab", ProxyAuthSet, "user", "a:b"})},
			{21, MethodAccountProxyAuth, raw(ProxyAuthParams{ID: "0123456789ab", Action: ProxyAuthGenerate, User: "user"})},
			{22, MethodAccountProxyAuth, raw(ProxyAuthParams{ID: "0123456789ab", Action: ProxyAuthClear})},
			{23, MethodHello, raw(HelloParams{Protocol: Version, Client: "app", Brief: true})},
			{24, MethodAccountTraffic, raw(AccountParams{"0123456789ab"})},
			{25, MethodAccountDevice, raw(DeviceParams{"0123456789ab", node})},
			{26, MethodAccountSuggest, raw(AccountParams{"0123456789ab"})},
			{27, MethodAccountUseExitNode, raw(DeviceParams{"0123456789ab", node})},
			{28, MethodTaildropSend, raw(TaildropSendParams{"0123456789ab", node, []string{"/home/me/d.txt"}})},
			{29, MethodTaildropCancel, raw(TaildropSendID{"0123456789ab", "S1"})},
			{30, MethodTaildropRetry, raw(TaildropSendID{"0123456789ab", "S1"})},
			{31, MethodTaildropFolder, raw(TaildropFolderParams{"0123456789ab", "/home/me"})},
			{32, MethodTaildropSave, raw(AccountParams{"0123456789ab"})},
			{33, MethodAccountControl, raw(ControlParams{ID: "0123456789ab", Proxy: &controlProxy, Password: &proxyPassword})},
			{34, MethodAccountControl, raw(ControlParams{ID: "0123456789ab", DNSServers: &dnsServers, DNSRescueOff: &yes})},
			{35, MethodLogs, raw(LogsParams{})},
			{36, MethodLogs, raw(LogsParams{ID: "0123456789ab", Before: &LogPos{"f1", 42}})},
			{37, MethodLogs, raw(LogsParams{After: &LogPos{}, Wait: true})},
			{38, MethodCheck, raw(CheckParams{ClientVersion: "0.1.0"})},
			{39, MethodReport, raw(CheckParams{})},
			{40, MethodAccountWebCheck, raw(DeviceParams{"0123456789ab", node})},
			{41, MethodAccountNetworks, raw(AccountParams{"0123456789ab"})},
			{42, MethodAccountAllow, raw(AllowParams{"0123456789ab", "198.18.0.0/24, fd00:1::/64"})},
			{43, MethodAccountAllow, raw(AllowParams{ID: "0123456789ab"})},
			{44, MethodUpdateProxy, raw(UpdateProxyParams{})},
			{45, MethodUpdateCheck, raw(UpdateParams{Version: "0.1.0"})},
			{46, MethodUpdateCheck, raw(UpdateParams{Version: "0.1.0-beta.1", Betas: true})},
			{47, MethodAccountPrefs, raw(PrefsParams{ID: "0123456789ab", ExitNodeLAN: &yes, TailnetDNSOff: &no})},
			{48, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", ControlPort80: &yes})},
			{49, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", RestartLimit: &restarts, OpenSocks: &yes, OpenHTTP: &no})},
			{50, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", Strict: &yes, OpenPorts: &openPorts})},
			{51, MethodProxyPresets, raw(struct{}{})},
			{52, MethodProxyPresetSave, raw(ProxyPresetSaveParams{ID: "0123456789ab"})},
			{53, MethodProxyPresetSave, raw(ProxyPresetSaveParams{"0123456789ab", "Work"})},
			{54, MethodProxyPresetRemove, raw(ProxyPresetParams{"p1"})},
			{55, MethodProxyPresetUse, raw(ProxyPresetUseParams{"0123456789ab", "p1"})},
			{56, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", OpenUDP: &yes})},
			{57, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", StopIfOpen: &yes})},
			{58, MethodAccountPorts, raw(PortsParams{ID: "0123456789ab", Socks: &socksPort, HTTP: &autoPort})},
			{59, MethodAccountPorts, raw(PortsParams{ID: "0123456789ab", HTTP: &socksPort})},
			{60, MethodTUNStatus, raw(struct{}{})},
			{61, MethodTUNOn, raw(struct{}{})},
			{62, MethodTUNOff, raw(struct{}{})},
			{63, MethodTUNSettings, raw(TUNSettingsParams{KillSwitch: &no})},
			{64, MethodTUNSettings, raw(TUNSettingsParams{OnFailure: &onFailure})},
			{65, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", KillSwitchSearch: &yes, TaildropWatch: &no, HTTPOff: &yes})},
			{66, MethodTUNSettings, raw(TUNSettingsParams{BeforeRoutes: &yes})},
			{67, MethodTUNSettings, raw(TUNSettingsParams{ControlLookup: &yes})},
			{68, MethodAccountControl, raw(ControlParams{ID: "0123456789ab", DNSWithoutControlProxy: &yes})},
			{69, MethodTUNNode, raw(struct{}{})},
			{70, MethodTUNLogin, raw(TUNLoginParams{ControlURL: &tunServer})},
			{71, MethodTUNLogin, raw(TUNLoginParams{&lanServer, "tskey-auth-example"})},
			{72, MethodTUNConnect, raw(TUNConnectParams{&no})},
			{73, MethodTUNExitNode, raw(TUNExitNodeParams{&node, &yes})},
			{74, MethodTUNExitNode, raw(TUNExitNodeParams{ID: &none})},
			{75, MethodTUNLogout, raw(struct{}{})},
			{76, MethodAccountLock, raw(AccountParams{"0123456789ab"})},
			{77, MethodAccountLockSign, raw(LockSignParams{"0123456789ab", node, "nodekey:0102"})},
			{78, MethodAccountWhoIs, raw(WhoIsParams{"0123456789ab", "127.0.0.1:50123"})},
			{79, MethodDriveList, raw(DriveListParams{ID: "0123456789ab", Path: []string{}})},
			{80, MethodDriveList, raw(DriveListParams{"0123456789ab", shared[:2], &DriveAfter{"old", true}})},
			{81, MethodDriveDownload, raw(DriveDownloadParams{ID: "0123456789ab", Path: shared})},
			{82, MethodDriveDownload, raw(DriveDownloadParams{"0123456789ab", shared, "/home/me", nil})},
			{83, MethodDriveCancel, raw(DriveDownloadID{"0123456789ab", "D1"})},
			{84, MethodAccountExposure, raw(AccountParams{"0123456789ab"})},
			{85, MethodAccountServePlan, raw(serveAdd)},
			{86, MethodAccountServePlan, raw(ServeChange{ID: "0123456789ab", Action: ServeAdd, Port: 80, Listen: ServeHTTP, Text: "hello"})},
			{87, MethodAccountServeApply, raw(ServeApplyParams{serveAdd, "etag", []string{ServeRiskInternet, ServeRiskTailnet}})},
			{88, MethodAccountServeApply, raw(ServeApplyParams{
				Change: ServeChange{ID: "0123456789ab", Action: ServeRemove, Port: 443, Host: "pc.example.ts.net", Path: "/app"}, ETag: "etag",
			})},
			{89, MethodAccountServePlan, raw(ServeChange{ID: "0123456789ab", Action: ServeRemoveAll})},
			{90, MethodAccountByeDPI, raw(ByeDPIParams{ID: "0123456789ab", On: &yes, Flags: &byeDPIFlags})},
			{91, MethodAccountByeDPI, raw(ByeDPIParams{ID: "0123456789ab", NoIPv6: &no, Program: &byeDPIProgram})},
			{92, MethodAccountPing, raw(DeviceParams{"0123456789ab", node})},
			{93, MethodAccountNetcheck, raw(AccountParams{"0123456789ab"})},
			{94, MethodAccountDNS, raw(AccountParams{"0123456789ab"})},
			{95, MethodAccountDNSQuery, raw(DNSQueryParams{ID: "0123456789ab", Name: "site.example"})},
			{96, MethodAccountDNSQuery, raw(DNSQueryParams{"0123456789ab", "site.example", "TXT", []string{DNSLeavesNoExit}})},
			{97, MethodNodeOptions, raw(AccountParams{"0123456789ab"})},
			{98, MethodSetNodeOptions, raw(NodeOptionsParams{ID: "0123456789ab", ExitNode: &yes, Routes: &offered, AppConnector: &no})},
			{99, MethodSetNodeOptions, raw(NodeOptionsParams{ID: "0123456789ab", Tags: &tags, Relay: &relay, Posture: &yes, SSH: &no})},
			{100, MethodExtraArgs, raw(ExtraArgsParams{"0123456789ab", "--shields-up --no-ssh"})},
			{101, MethodNetmapCache, raw(AccountParams{"0123456789ab"})},
			{102, MethodSetNetmapCache, raw(NetmapCacheParams{"0123456789ab", &yes})},
			{103, MethodClearNetmapCache, raw(AccountParams{"0123456789ab"})},
			{104, MethodAccountPlaces, raw(AccountParams{"0123456789ab"})},
			{105, MethodAccountLive, raw(AccountParams{"0123456789ab"})},
			{106, MethodSystemNetwork, raw(struct{}{})},
			{107, MethodRemoteList, raw(AccountParams{"0123456789ab"})},
			{108, MethodRemoteProbe, raw(DeviceParams{"0123456789ab", node})},
			{109, MethodRemotePair, raw(RemotePairParams{"0123456789ab", node, "123456"})},
			{110, MethodRemoteForget, raw(DeviceParams{"0123456789ab", node})},
			{111, MethodRemoteStatus, raw(DeviceParams{"0123456789ab", node})},
			{112, MethodRemoteText, raw(RemoteTextParams{ID: "0123456789ab", Node: node})},
			{113, MethodRemoteText, raw(RemoteTextParams{"0123456789ab", node, true})},
			{114, MethodRemoteChoices, raw(DeviceParams{"0123456789ab", node})},
			{115, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteReconnect})},
			{116, MethodRemoteChange, raw(RemoteChangeParams{"0123456789ab", node, RemoteSetSetting, "accept_dns", "true", "false", true})},
			{117, MethodRemoteConfirm, raw(RemoteConfirmParams{"0123456789ab", node, "g1"})},
			{118, MethodAdminProfiles, raw(struct{}{})},
			{119, MethodAdminProfileSave, raw(AdminProfileParams{"p1", "Work", AdminOAuth, "", "T123CNTRL", "kCLIENT", true, "0123456789ab", "", "", nil})},
			{120, MethodAdminProfileSave, raw(AdminProfileParams{Name: "Home", Kind: AdminHeadscale, URL: "http://headscale.lan:8080"})},
			{121, MethodAdminProfileRemove, raw(AdminParams{"p1"})},
			{122, MethodAdminSecret, raw(AdminSecretParams{"p1", "tskey-api-example"})},
			{123, MethodAdminSecret, raw(AdminSecretParams{Profile: "p1"})},
			{124, MethodAdminAllow, raw(AdminAllowParams{"p1", "k1"})},
			{125, MethodAdminDevices, raw(AdminListParams{"p1", true})},
			{126, MethodAdminUsers, raw(AdminListParams{Profile: "p1"})},
			{127, MethodAdminKeys, raw(AdminListParams{Profile: "p1"})},
			{128, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminDeviceSetTags, Targets: []string{node}, Values: []string{"tag:a"}})},
			{129, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminDeviceRename, Targets: []string{node}, Value: "a"})},
			{130, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminKeyCreate, Key: &AdminNewKey{"ci", 7, true, true, true, []string{"tag:a"}, "u1"}})},
			{131, MethodAdminApply, raw(AdminApplyParams{"p1", "plan"})},
			{132, MethodAdminJournal, raw(struct{}{})},
			{133, MethodAccountVersion, raw(DeviceParams{"0123456789ab", node})},
			{134, MethodAccountServePlan, raw(ServeChange{
				ID: "0123456789ab", Action: ServeEdit, Port: 443, Path: "/new", Listen: ServeHTTPS, Redirect: "301:https://example.com", From: serveRef,
			})},
			{135, MethodAccountServePlan, raw(ServeChange{
				ID: "0123456789ab", Action: ServeEdit, Port: 5432, Listen: ServeTLS, ProxyProtocol: 2, From: &ServeRef{Paused: "P1"},
			})},
			{136, MethodAccountServePlan, raw(ServeChange{ID: "0123456789ab", Action: ServeResume, Paused: "P1"})},
			{137, MethodAccountServeCert, raw(ServeCertParams{"0123456789ab", "pc.example.ts.net", "/home/me/pc.pem"})},
			{138, MethodAccountServePlan, raw(ServeChange{
				ID: "0123456789ab", Action: ServeEdit, Port: 80, Listen: ServeHTTP, Text: "hello", Service: "svc:web",
				From: &ServeRef{Port: 81, Host: "web.example.ts.net", Path: "/", Service: "svc:web"},
			})},
			{139, MethodAccountServePlan, raw(ServeChange{ID: "0123456789ab", Action: ServeServiceOn, Service: "svc:web"})},
			{140, MethodTailcatSave, raw(TailcatSettings{Name: "Server", Kind: TailcatClient, Address: "tc-example", Forwards: "8080:80", Socks: 1080})},
			{141, MethodTailcatGet, raw(TailcatParams{"0123456789cd"})},
			{142, MethodTailcatAsk, raw(TailcatParams{"0123456789cd"})},
			{143, MethodTailcatStart, raw(TailcatStartParams{"0123456789cd", "token"})},
			{144, MethodTailcatStop, raw(TailcatParams{"0123456789cd"})},
			{145, MethodTailcatRemove, raw(TailcatParams{"0123456789cd"})},
			{146, MethodTailcatForget, raw(TailcatParams{"0123456789cd"})},
			{147, MethodTailcatCopy, raw(TailcatCopyParams{ID: "0123456789cd", What: TailcatCopySocks})},
			{148, MethodTailcatCreate, raw(TailcatParams{"0123456789ce"})},
			{149, MethodTailcatSave, raw(TailcatSettings{
				ID: "0123456789ce", Name: "This computer", Kind: TailcatServer, Ports: "22", Access: TailcatListed, Allow: "nodekey:example",
			})},
			{150, MethodDriveMeasure, raw(DriveMeasureParams{"0123456789ab", shared[:2]})},
			{151, MethodDriveDownload, raw(DriveDownloadParams{ID: "0123456789ab", Path: shared[:2], Tree: &DriveTree{5, 2, 9, 0, 1}})},
			{152, MethodAccountCLI, raw(AccountParams{"0123456789ab"})},
			{153, MethodAdminDNS, raw(AdminListParams{"p1", true})},
			{154, MethodAdminSettings, raw(AdminListParams{Profile: "p1"})},
			{155, MethodAdminWebhooks, raw(AdminListParams{Profile: "p1"})},
			{156, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminDNSServers, Targets: []string{AdminTailnet},
				Resolvers: []AdminResolver{{"1.1.1.1", new(true)}, {Address: "9.9.9.9"}},
			})},
			{157, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminWebhookCreate, Value: "https://hooks.example.com/x", Values: []string{"nodeCreated"}, Provider: "slack",
			})},
			{158, MethodAccountListeners, raw(AccountParams{"0123456789ab"})},
			{159, MethodAdminPolicyRead, raw(AdminParams{"p1"})},
			{160, MethodAdminPolicyLint, raw(AdminPolicyParams{Profile: "p1", Text: "{}"})},
			{161, MethodAdminPolicyReview, raw(AdminPolicyParams{Profile: "p1", Text: "{}", Rev: "r1"})},
			{162, MethodAdminPolicyMerge, raw(AdminPolicyParams{"p1", "{}", "r1", "r2"})},
			{163, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminPolicySave, Targets: []string{AdminPolicyTarget}, Value: "review"})},
			{164, MethodDriveProxy, raw(DriveProxyParams{ID: "0123456789ab", On: &yes, ReadOnly: &no})},
			{165, MethodDriveProxy, raw(DriveProxyParams{ID: "0123456789ab", NewPort: true, NewPassword: true})},
			{166, MethodDriveProxyLogin, raw(AccountParams{"0123456789ab"})},
			{167, MethodDriveProxy, raw(DriveProxyParams{ID: "0123456789ab", AllowRedirects: &yes, AllowAnyPages: &no})},
			{168, MethodDriveProxy, raw(DriveProxyParams{ID: "0123456789ab", AllowRedirects: &no, AllowAnyPages: &yes})},
			{169, MethodTVRead, raw(TVCode{"TSP2:EXAMPLE"})},
			{170, MethodTVLookup, raw(TVCode{"TSP2:EXAMPLE"})},
			{171, MethodTVAsk, raw(TVAskParams{"TSP2:EXAMPLE", "http://headscale.lan:8080", true})},
			{172, MethodTVSend, raw(TVSendParams{TVAskParams{Code: "TSP2:EXAMPLE"}, "token", "example"})},
			{173, MethodTVWait, raw(TVWaitParams{"0123456789cf", 3})},
			{174, MethodTVStop, raw(TVStopParams{"0123456789cf"})},
			{175, MethodDriveShares, raw(AccountParams{"0123456789ab"})},
			{176, MethodDriveSharePlan, raw(DriveShareChange{ID: "0123456789ab", Action: DriveShareAdd, Name: "docs", Folder: "/home/me/docs"})},
			{177, MethodDriveSharePlan, raw(DriveShareChange{ID: "0123456789ab", Action: DriveShareOn})},
			{178, MethodDriveShareApply, raw(DriveShareApplyParams{
				DriveShareChange{ID: "0123456789ab", Action: DriveShareRename, Name: "docs", NewName: "papers"}, "token",
			})},
			{179, MethodDriveShareApply, raw(DriveShareApplyParams{Change: DriveShareChange{ID: "0123456789ab", Action: DriveShareTurnOff}})},
			{180, MethodLANAddresses, raw(AccountParams{"0123456789ab"})},
			{181, MethodAccountLAN, raw(LANParams{ID: "0123456789ab", Addresses: &[]LANAddress{{"en0", "192.168.1.5"}}, Return: &yes, ThisComputer: &no})},
			{182, MethodAccountLAN, raw(LANParams{ID: "0123456789ab", Addresses: &[]LANAddress{}})},
			{183, MethodAdminAttention, raw(AdminListParams{"p1", true})},
			{184, MethodAdminAuditLog, raw(AdminLogParams{"p1", 1790000000, 1790003600, "bob", "nas", "NODE.UPDATE"})},
			{185, MethodAdminFlowLog, raw(AdminLogParams{Profile: "p1", From: 1790000000})},
			{186, MethodAdminServices, raw(AdminListParams{Profile: "p1"})},
			{187, MethodAdminServiceHosts, raw(AdminOneParams{"p1", "svc:web"})},
			{188, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminServiceCreate, Value: "svc:web",
				Service: &AdminServiceParams{"Web", "a comment", []string{"tcp:443"}, []string{"tag:web"}, "100.100.1.1"},
			})},
			{189, MethodAdminInvites, raw(AdminListParams{Profile: "p1"})},
			{190, MethodAdminShares, raw(AdminOneParams{"p1", "nA"})},
			{191, MethodAdminPosture, raw(AdminListParams{"p1", true})},
			{192, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminPostureCreate, Secret: "secret",
				Posture: &AdminPostureParams{"intune", "global", "client", "tenant"},
			})},
			{193, MethodAdminChecks, raw(AdminChecksParams{"p1", true})},
			{194, MethodAdminPolicyNames, raw(AdminPolicyParams{Profile: "p1", Text: "{}"})},
			{195, MethodAdminPolicyReach, raw(AdminPolicyReachParams{
				Profile: "p1", Text: "{}", From: &AdminPolicyEnd{AdminPolicyEndUser, "bob@example.com"},
				To: AdminPolicyEnd{Kind: AdminPolicyEndInternet}, Port: 22, Proto: "tcp", SSHUser: "root",
			})},
			{196, MethodAdminPolicyPreview, raw(AdminPolicyReachParams{
				Profile: "p1", Text: "{}", To: AdminPolicyEnd{AdminPolicyEndAddress, "100.64.0.2"}, Port: 22, Ask: AdminPolicyAskIPPort,
			})},
			{197, MethodAdminPolicyMap, raw(AdminPolicyMapParams{
				"p1", "{}", AdminPolicyDatabase, true, true, true, true, true, true, AdminPolicyShown, AdminPolicyReplaced, true,
			})},
			{198, MethodAdminPolicyTemplates, raw(AdminPolicyTemplatesParams{"p1", true})},
			{199, MethodAdminPolicyPlan, raw(AdminPolicyPlanParams{
				"p1", "{}", "tailsocks-remote", []AdminPolicyValue{{Param: "managers", Items: []string{"group:a"}}, {Param: "on", On: true}}, true,
			})},
			{200, MethodAdminPolicyModel, raw(AdminPolicyParams{Profile: "p1", Text: "{}"})},
			{201, MethodAdminPolicyEdit, raw(AdminPolicyEditParams{
				"p1", "{}", AdminPolicyChangeOp, "groups", "/groups/group:a", "group:b", &none,
				[]AdminPolicyFieldValue{{"values", []string{"bob@example.com"}}, {Key: "none"}},
			})},
			{202, MethodAdminPolicyEdit, raw(AdminPolicyEditParams{Profile: "p1", Text: "{}", Op: AdminPolicyUp, Section: "acls", Path: "/acls/1"})},
			{203, MethodBackupCreate, raw(BackupCreateParams{"example", map[string]json.RawMessage{"theme": raw("dark")}})},
			{204, MethodBackupInspect, raw(BackupInspectParams{[]byte("file"), "example", []string{"", "0123456789ab"}})},
			{205, MethodBackupRestore, raw(BackupRestoreParams{
				Data: []byte("file"), Password: "example", Hash: "hash", Account: 1, Target: "0123456789ab", Plan: "plan",
				Allow: []string{"open_socks"}, Keep: []string{"strict"},
			})},
			// Managing this computer.
			{206, MethodManagedSet, raw(ManagedSetParams{ID: "0123456789ab", On: true})},
			{207, MethodManagedEnd, raw(struct{}{})},
			{208, MethodManagedPage, raw(ManagedPageParams{"0123456789ab", "W1"})},
			{209, MethodManagedPage, raw(ManagedPageParams{ID: "0123456789ab"})},
			{210, MethodManagedCode, raw(ManagedNewCodeParams{ID: "0123456789ab"})},
			{211, MethodManagedHide, raw(ManagedCodeParams{"0123456789ab", "W1"})},
			{212, MethodManagedRemove, raw(DeviceParams{"0123456789ab", node})},
			{213, MethodManagedSeen, raw(ManagedSeenParams{ID: "0123456789ab", Last: 2})},
			{214, MethodAccountLAN, raw(LANParams{ID: "0123456789ab", Close: []string{"192.168.1.5", "fd12::5"}})},
			// What paired devices may do, and their changes.
			{215, MethodManagedSet, raw(ManagedSetParams{"0123456789ab", true, &managedRights})},
			{216, MethodManagedCode, raw(ManagedNewCodeParams{"0123456789ab", &managedRights})},
			{217, MethodManagedAccess, raw(ManagedAccessParams{ID: "0123456789ab", Rights: &managedRights})},
			{218, MethodManagedAccess, raw(ManagedAccessParams{ID: "0123456789ab", GuestExit: new(true), Rights: &managedRights})},
			{219, MethodManagedAccess, raw(ManagedAccessParams{ID: "0123456789ab", GuestExit: new(false)})},
			{220, MethodManagedKeep, raw(ManagedChangeParams{"0123456789ab", "g1"})},
			{221, MethodManagedUndo, raw(ManagedChangeParams{"0123456789ab", "g1"})},
			{222, MethodManagedAccess, raw(ManagedAccessParams{ID: "0123456789ab", Full: new(true), Rights: &managedRights})},
			// The speed and the history.
			{223, MethodAccountSpeed, raw(AccountParams{"0123456789ab"})},
			{224, MethodAccountHistory, raw(AccountParams{"0123456789ab"})},
			// Files.
			{225, MethodTaildropHistory, raw(AccountParams{"0123456789ab"})},
			{226, MethodDriveDownloadAll, raw(DriveDownloadAllParams{"0123456789ab", "/home/me", []DriveDownloadItem{
				{Path: shared}, {shared[:2], &DriveTree{5, 2, 9, 0, 1}},
			}})},
			{227, MethodDriveSettings, raw(DriveSettingsParams{ID: "0123456789ab", Folder: &shared[0]})},
			{228, MethodDriveSettings, raw(DriveSettingsParams{ID: "0123456789ab", AtOnce: 4})},
			// The way to the control server of a new account.
			{229, MethodAccountAdd, raw(AddParams{Name: "Work", Way: &FirstWay{ByeDPI: true}})},
			{230, MethodAccountAdd, raw(AddParams{Name: "Work", Way: &FirstWay{Proxy: "http://me@h:1", Password: "secret"}})},
			{231, MethodAccountAdd, raw(AddParams{Name: "Work", Way: &FirstWay{Preset: "p1"}})},
			{232, MethodByeDPIAvailable, raw(struct{}{})},
			// The policy: the server's answers after a save, the devices of a
			// rule, and DERP.
			{233, MethodAdminPolicyAfter, raw(AdminPolicyAfterParams{"p1", "review"})},
			{234, MethodAdminPolicyCovers, raw(AdminPolicyCoversParams{"p1", "{}", "/acls/1"})},
			{235, MethodAdminPolicyDERP, raw(AdminPolicyParams{Profile: "p1", Text: "{}"})},
			{236, MethodAdminPolicyRegion, raw(AdminPolicyRegionParams{"p1", "{}", "4", true})},
			// More of TailCat.
			{237, MethodTailcatCopy, raw(TailcatCopyParams{"0123456789ce", TailcatCopyAddress, TailcatAnyone})},
			{238, MethodTailcatLog, raw(TailcatParams{"0123456789cd"})},
			{239, MethodManagedSeen, raw(ManagedSeenParams{"0123456789ab", 9, []int64{9, 7}})},
			// AI agents: what the user does, and not what an agent calls.
			{240, MethodAgentsPage, raw(struct{}{})},
			{241, MethodAgentsCreate, raw(AgentCreateParams{"Claude Code", AgentAsk, []string{"0123456789ab"}, 3600, true})},
			{242, MethodAgentsChange, raw(AgentChangeParams{
				ID: "t1", Rev: 2, Name: &host, Level: &agentLevel, Accounts: &agentAccounts, Lifetime: &agentTime, Allow: true,
			})},
			{243, MethodAgentsChange, raw(AgentChangeParams{ID: "t1", Rev: 3, Name: &host})},
			{244, MethodAgentsRevoke, raw(AgentRevokeParams{"t1"})},
			{245, MethodAgentsEnd, raw(struct{}{})},
			{246, MethodAgentsAnswer, raw(AgentAnswerParams{"q1", true})},
			{247, MethodAgentsAnswer, raw(AgentAnswerParams{ID: "q2"})},
			{248, MethodHello, raw(HelloParams{Protocol: Version, Client: "app", Events: true, Questions: true})},
			// The rest of the admin console.
			{249, MethodAdminDeviceNetwork, raw(AdminOneParams{"p1", "nA"})},
			{250, MethodAdminPolicyTags, raw(AdminParams{"p1"})},
			{251, MethodAdminRights, raw(AdminParams{"p1"})},
			{252, MethodAdminProfileSave, raw(AdminProfileParams{
				Name: "Work", Kind: AdminToken, Via: AdminViaSocks, SocksAddress: "proxy.lan:1080", SocksUser: "me",
			})},
			{253, MethodAdminSocksPassword, raw(AdminSocksPasswordParams{"p1", "proxy.lan:1080", "me", "secret"})},
			{254, MethodAdminSocksPassword, raw(AdminSocksPasswordParams{Profile: "p1", Address: "proxy.lan:1080", User: "me"})},
			{255, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminClientCreate, Client: &AdminNewClient{
				"ci", []string{"auth_keys", "dns:read"}, []string{"tag:ci"},
			}})},
			{256, MethodAccountServePlan, raw(ServeChange{
				ID: "0123456789ab", Action: ServeEdit, Port: 5432, Listen: ServeTCP, Target: "5432",
				From: &ServeRef{Port: 5432}, Ports: []uint16{5433}, Also: []ServeRef{{Port: 5434}},
			})},
			{257, MethodAdminHosted, raw(AdminHostedParams{"0123456789ab", []string{"svc:web"}})},
			{258, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminServiceApprove, Targets: []string{"svc:web"}, Value: "nSelf", Account: "0123456789ab",
			})},
			// What only a Headscale has.
			{259, MethodAdminPreview, raw(AdminChangeParams{
				Profile: "p1", Action: AdminDeviceRegister,
				Register: &AdminRegister{"https://hs.example.com/register/hskey-authreq-example", "4"},
			})},
			{260, MethodAdminServerKeys, raw(AdminListParams{"p1", true})},
			{261, MethodAdminPreview, raw(AdminChangeParams{Profile: "p1", Action: AdminServerKeyCreate, Days: 30})},
			{262, MethodBackupPresets, raw(BackupPresetsParams{[]byte("file"), "example", "hash", "plan", []int{1}})},
			{263, MethodAccountExitDirect, raw(ExitDirectParams{"0123456789ab", node})},
			{264, MethodAccountExitReturn, raw(AccountParams{"0123456789ab"})},
			{265, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", ExitDirectAuto: &yes})},
			{266, MethodAdminPolicyTemplatesUpdate, raw(AdminPolicyTemplatesParams{"p1", true})},
			{267, MethodAccountWake, raw(WakeParams{"0123456789ab", node, "00:11:22:33:44:55"})},
			// Remote management additions (320+).
			{268, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteReconnectRelays})},
			{269, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteAskPermission, Key: "storage"})},
			{270, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteAskFullRights, Value: "3600"})},
			{271, MethodRemoteFiles, raw(DeviceParams{"0123456789ab", node})},
			{272, MethodRemoteStorage, raw(RemoteStorageParams{ID: "0123456789ab", Node: node})},
			{273, MethodRemoteStorage, raw(RemoteStorageParams{"0123456789ab", node, "/storage/emulated/0", 500})},
			{274, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteDeleteFile, Key: "note.txt"})},
			{275, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteSaveReceived})},
			{276, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteResetReceive})},
			{277, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteFetchFile, Key: "/storage/emulated/0/a.txt"})},
			{278, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteAddShare, Key: "Docs", Value: "/storage/emulated/0/Docs"})},
			{279, MethodRemoteChange, raw(RemoteChangeParams{ID: "0123456789ab", Node: node, What: RemoteRemoveShare, Key: "Docs"})},
			{280, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", LANAuthDelayOff: &no})},
			{281, MethodAdminProfileSave, raw(AdminProfileParams{Profile: "p1", Name: "Work", Kind: AdminToken, KeepSecret: &yes})},
			{282, MethodTailcatSave, raw(TailcatSettings{Name: "DNS", Kind: TailcatClient, Address: "tc-example", UDPForwards: "5353:53", Socks: 1080})},
			{283, MethodTailcatSave, raw(TailcatSettings{
				ID: "0123456789ce", Name: "This computer", Kind: TailcatServer, UDPPorts: "53, 51820", Access: TailcatListed, Allow: "nodekey:example",
			})},
			{284, MethodAccountOptions, raw(OptionsParams{ID: "0123456789ab", LANAuthDelayOff: &no})},
			{285, MethodAccountSettings, raw(SettingsParams{ID: "0123456789ab", ManagedPortOpen: &no})},
			{286, MethodDriveShareApply, raw(DriveShareApplyParams{Change: DriveShareChange{ID: "0123456789ab", Action: DriveShareReadOnly, Name: "docs", ReadOnly: &no}})},
			{287, MethodTrustedNetwork, raw(AccountParams{"0123456789ab"})},
			{288, MethodSetTrustedNetwork, raw(TrustedNetworkParams{ID: "0123456789ab", On: &yes})},
			{289, MethodPAC, raw(AccountParams{"0123456789ab"})},
			{290, MethodSetPAC, raw(PACParams{ID: "0123456789ab", On: &yes})},
			// The rights of an owner for a while, given to a guest that asked.
			{291, MethodManagedElevate, raw(ManagedElevateParams{"0123456789ab", node, 3600})},
			{292, MethodManagedElevateNo, raw(ManagedElevateNoParams{"0123456789ab", node, "cancelled"})},
			{293, MethodManagedElevateEnd, raw(ManagedElevateEndParams{"0123456789ab", node})},
			{294, MethodAccountControl, raw(ControlParams{ID: "0123456789ab", NoSystemProxy: &yes})},
			{295, MethodUpdateProxy, raw(UpdateProxyParams{Route: &UpdateRoute{Mode: UpdateRouteCustom, Address: "socks5h://proxy.lan:1080"}})},
			{296, MethodUpdateCheck, raw(UpdateParams{Version: "0.1.0", Route: &UpdateRoute{Mode: UpdateRouteAccount, Account: "0123456789ab"}})},
			{297, MethodDNSBridgeSet, raw(DNSBridgeParams{On: &yes, Account: &accountID, Address: &bridgeAddress, Port: &bridgePort})},
			{298, MethodDNSBridgeSet, raw(DNSBridgeParams{On: &no})},
			{299, MethodRouteCheck, raw(struct{}{})},
			{300, MethodTUNHevOn, raw(TUNHevParams{"0123456789ab", true})},
			{301, MethodTUNHevOff, raw(struct{}{})},
			// Changes of another device's share.
			{302, MethodDriveMkdir, raw(DriveMkdirParams{"0123456789ab", []string{"nas", "docs", "new"}})},
			{303, MethodDriveRename, raw(DriveRenameParams{"0123456789ab", shared, []string{"nas", "docs", "old", "b.txt"}})},
			{304, MethodDriveDelete, raw(DriveDeleteParams{"0123456789ab", [][]string{shared, {"nas", "docs", "old"}}})},
			{305, MethodDriveRead, raw(DriveReadParams{"0123456789ab", shared, DriveMaxRead})},
			{306, MethodDriveUpload, raw(DriveUploadParams{"0123456789ab", shared[:2], []string{"/home/me/a.txt", "/home/me/docs"}})},
			{307, MethodDriveCancelUpload, raw(DriveUploadID{"0123456789ab", "U1"})},
		},
		Message{ID: 1, Result: raw(HelloResult{Version, "0.1.0", snap, "20261201021800", []string{CapabilityTUN}})},
		[]Message{
			{ID: 363, Result: raw(*snap.DNSBridge)},
			{ID: 362, Result: raw(PAC{On: true, Domains: []string{"example.test"}, URL: "http://127.0.0.1:20001/proxy.pac", State: "open"})},
			{ID: 360, Result: raw(TrustedNetwork{On: true, Networks: []string{"ssid:home"}, Key: "ssid:home", Name: "home", Source: "wifi", Trusted: true})},
			{ID: 2, Result: raw(stopped)},
			{ID: 4, Result: raw(struct{}{})},
			{ID: 5, Error: &Error{Code: CodeNotFound, Message: "there is no account"}},
			{Event: EventSnapshot, Snapshot: &snap},
			{Event: EventSnapshot, Snapshot: &Snapshot{Seq: 8, Accounts: []Account{}}},
			{Event: EventShutdown},
			{ID: 19, Result: raw(ProxyAuth{"user", "a:b"})},
			{ID: 28, Result: raw(TaildropSendResult{[]string{"S1"}})},
			{ID: 36, Result: raw(LogsResult{
				Lines:      []LogLine{{"from bob@example.com", "from [email]"}, {Text: "up"}},
				Unfinished: &LogLine{Text: "half a l"},
				Start:      LogPos{"f1", 7}, End: LogPos{"f1", 42}, More: true, Gap: true,
			})},
			{ID: 37, Result: raw(LogsResult{Lines: []LogLine{}})},
			{ID: 38, Result: raw(CheckResult{[]Check{
				{Name: "layer", State: CheckOK, Code: "layer-ok", Text: "It fits."},
				{"ports", CheckProblem, "0123456789ab", "port-busy", map[string]string{"port": "1055"}, "It is busy.", "Stop it."},
			}})},
			{ID: 40, Result: raw(Networks{
				Found:      []Network{{"100.90.0.0/16", "wt0", "NetBird", []string{"nas.example.ts.net"}, false, nil}},
				FoundError: "the reason",
				Allowed:    []Network{{Network: "198.18.0.0/24", Public: true, DNS: []string{"198.18.0.53"}}},
			})},
			{ID: 40, Result: raw(Networks{Found: []Network{}, Allowed: []Network{}, TailnetUnknown: true})},
			{ID: 6, Error: &Error{Code: CodeFailed, Message: "the reason", ReasonCode: ManagedReasonKeepUnknown}},
			{ID: 1, Error: &Error{Code: CodeProtocol, Message: "the reason"}, Layer: &Layer{"0.2.0", "20261201021800"}},
		},
		struct {
			Traffic    Traffic    `json:"traffic"`
			Device     Device     `json:"device"`
			Suggestion Suggestion `json:"suggestion"`
			WebCheck   []WebCheck `json:"web_check"`
			Updates    any        `json:"updates"`

			ProxyPresets []ProxyPresets `json:"proxy_presets"`
			TUN          []TUN          `json:"tun"`
			Logout       []LogoutResult `json:"logout"`
			TUNNode      []TUNNode      `json:"tun_node"`
			Remote       any            `json:"remote"`
			Lock         []Lock         `json:"lock"`
			WhoIs        []WhoIs        `json:"whois"`
			Wake         []WakeResult   `json:"wake"`
			Drive        []DriveList    `json:"drive"`
			Exposure     []Exposure     `json:"exposure"`
			ServePlan    []ServePlan    `json:"serve_plan"`
			Ping         []Ping         `json:"ping"`
			Netcheck     []Netcheck     `json:"netcheck"`
			DNS          []DNS          `json:"dns"`
			DNSAnswer    []DNSAnswer    `json:"dns_answer"`

			NodeOptions []NodeOptions     `json:"node_options"`
			ExtraArgs   []ExtraArgsResult `json:"extra_args"`
			NetmapCache []NetmapCache     `json:"netmap_cache"`
			Places      Places            `json:"places"`

			Live          []Live          `json:"live"`
			SystemNetwork []SystemNetwork `json:"system_network"`
			RouteCheck    []RouteCheck    `json:"route_check"`
			Admin         any             `json:"admin"`
			TailcatPlan   []TailcatPlan   `json:"tailcat_plan"`
			TailcatText   TailcatSecret   `json:"tailcat_text"`
			DriveMeasure  []DriveMeasure  `json:"drive_measure"`
			CLI           []CLI           `json:"cli"`
			Listeners     []Listeners     `json:"listeners"`
			AdminPolicy   any             `json:"admin_policy"`
			TVTarget      []TVTarget      `json:"tv_target"`
			TVPlan        []TVPlan        `json:"tv_plan"`
			TVStatus      []TVStatus      `json:"tv_status"`

			DriveShares    []DriveShares         `json:"drive_shares"`
			DriveSharePlan []DriveSharePlan      `json:"drive_share_plan"`
			LAN            []LANAddresses        `json:"lan"`
			BackupFile     BackupFile            `json:"backup_file"`
			Backup         BackupContents        `json:"backup"`
			BackupRestored BackupRestored        `json:"backup_restored"`
			BackupPresets  BackupPresetsImported `json:"backup_proxy_presets"`
			Managed        any                   `json:"managed"`
			Speed          []SpeedReading        `json:"speed"`
			History        []History             `json:"history"`

			TaildropHistory []TaildropHistory      `json:"taildrop_history"`
			DriveBegun      DriveDownloadAllResult `json:"drive_begun"`
			TailcatLog      []TailcatLog           `json:"tailcat_log"`
			Agents          any                    `json:"agents"`
			AdminHosted     []AdminHosted          `json:"admin_hosted"`
			ServerKeys      []AdminServerKeys      `json:"admin_server_keys"`

			DriveChange   []DriveChange     `json:"drive_change"`
			DriveDeleted  DriveDeleted      `json:"drive_deleted"`
			DriveRead     []DriveRead       `json:"drive_read"`
			DriveUploaded DriveUploadsBegun `json:"drive_uploads_begun"`
		}{
			Traffic{[]DeviceTraffic{
				{node, PathDirect, "192.0.2.1:41641", 1, 2, "", 1790000000000000001}, {ID: "nShared", Path: PathIdle, Rx: 3},
				{ID: "nPhone", Path: PathRelay, Addr: "fra", RelayName: "Frankfurt"},
			}, SpeedReading{Clock: "clock", Run: "1 2 3", At: 5, Within: 1, Unix: 1790000000000000, Sleeps: 1}},
			Device{
				OSVersion: "6.1.0", Distro: "debian 12", Model: "Example 1", Version: "1.90.0",
				User: "bob@example.com", NodeKey: "nodekey:0102", Routes: []string{"192.0.2.0/24"}, Relay: "fra",
				PeerAPI: []string{"http://100.64.0.2:1234"}, SSH: true,
				Capabilities: []string{"funnel"}, Grants: []string{"example.com/cap/drive"},
				Services: []Service{{443, ""}, {8080, "nginx"}},
				Created:  1790000000, LastWrite: 1790000001, LastHandshake: 1790000002,
				RelayName: "Frankfurt",
			},
			Suggestion{SuggestFound, node, "exit.example.ts.net", "Germany", "Berlin", RuleNearest},
			[]WebCheck{
				{URL: "http://exit.example.ts.net/", Result: WebAnswered, Status: 302, Redirect: "/login"},
				{URL: "http://100.64.0.2/", Result: WebRefused, Error: "the reason"},
			},
			struct {
				Proxy []UpdateProxy `json:"proxy"`
				Check []UpdateCheck `json:"check"`
			}{
				[]UpdateProxy{{}, {Proxy: "socks5h://proxy.lan:1080", Source: UpdateSourceEnv}, {Error: "the reason"}},
				[]UpdateCheck{
					{Result: UpdateAvailable, Release: &Release{
						"v0.2.0-beta.1", true, "TailSocks v0.2.0-beta.1", "- one\n- two",
						"https://github.com/bropines/tailsocks-desktop/releases/tag/v0.2.0-beta.1",
					}},
					{Result: UpdateLimited, Status: 403, RetryAt: 1800000000, Proxy: "http://proxy.lan:3128", Source: UpdateSourceSystem},
					{Result: UpdateFailed, Error: "the reason"},
				},
			},
			[]ProxyPresets{
				{Presets: []ProxyPreset{
					{"p1", "Work", "http://me@proxy.lan:3128", true},
					{ID: "p2", Name: "127.0.0.1:1080", Proxy: "socks5://127.0.0.1:1080"},
				}},
				{[]ProxyPreset{}, "the reason"},
			},
			[]TUN{
				{Service: TUNAnswers, You: "1000", Owner: TUNOwnerYou, Status: &TUNStatus{
					"waiting", true, "1000", "the owner's note", "the reason", "the warning", "exit_node_lost", true,
					true, onFailure, "unknown", true, "the block's note", "other_program", []string{"noticed_late"}, &no, &no, "the last lookup", "2026-12-01T10:00:00Z",
					&TUNHev{true, "a1b2c3d4e5f6", "Home", 1080, true, "running", "the reason", "the warning", "on"},
				}, Commands: []TUNCommand{{TUNTake, []string{"sudo tailsocks-service take 1000"}}}},
				{Service: TUNAbsent, Problem: "the reason", Installed: &yes},
			},
			[]LogoutResult{{}, {"the reason"}},
			[]TUNNode{
				{
					State: "Running", Profile: TUNProfileSaved, ControlURL: &none, User: "me@example.com", Tailnet: "example.com",
					Self:      &Node{ID: "nSelf", Name: "pc.example.ts.net", IPs: []string{"100.64.0.1"}, Online: true, KeyExpiry: 1800000000},
					Exit:      TUNExit{TUNExitSelected, node, "exit.example.ts.net", TUNPeerOnline, &no},
					ExitNodes: &[]TUNExitNode{{node, "exit.example.ts.net", true, true}},
					Health:    &[]string{"a warning"},
				},
				{
					State: "NeedsLogin", LoginURL: "https://login.example/a", Profile: TUNProfileNone, ControlURL: &lanServer,
					Exit: TUNExit{Status: TUNExitNone, AllowLAN: &yes}, Health: &[]string{},
				},
				{Profile: TUNUnknown, Exit: TUNExit{Status: TUNUnknown}, Problem: "the reason"},
			},
			remoteExamples(),
			[]Lock{
				{
					State: LockOn, Key: "tlpub:0304", NodeKey: "nodekey:0506", Signed: true, Trusted: true,
					Keys:    []LockKey{{Key: "tlpub:0304", Votes: 1, Own: true}, {Key: "tlpub:0708", Votes: 2, Auth: true}},
					Waiting: []LockDevice{{node, "new.example.ts.net", []string{"100.64.0.7"}, "nodekey:0102"}},
					Refused: []LockDevice{{ID: "nOld", Name: "old.example.ts.net", Key: "nodekey:090a"}},
					More:    3,
				},
				{State: LockOff, Key: "tlpub:0304", NodeKey: "nodekey:0506"},
				{State: LockUnavailable},
			},
			[]WhoIs{
				{},
				{
					Found: true, Node: node, Name: "exit.example.ts.net", IPs: []string{"100.64.0.2"},
					User: "bob@example.com", Tags: []string{"tag:a"}, Grants: []string{"example.com/cap/drive"},
				},
			},
			[]WakeResult{
				{WakeSent, []string{"eth0"}, []string{"the reason"}, ""},
				{State: WakeRefused, Detail: "no WoL access"},
			},
			[]DriveList{
				{Entries: []DriveEntry{{"old", true, -1, 1790000000}, {Name: "a.txt", Size: 9}}, More: true, Skipped: 1},
				{Entries: []DriveEntry{}, Problem: DriveNotAllowed, Reason: "the reason"},
			},
			[]Exposure{
				{
					Serve: &Serve{
						"pc.example.ts.net", true, []ServeEntry{serveEntry, {Address: "web.example.ts.net:443", Listen: ServeTCP, Kind: ServeForward, Port: 443, Fixed: ServeService}},
						ServeFunnel{[]uint16{443}, ""}, ServeFixedUnknown,
						[]PausedServe{{"P1", pausedEntry}}, "",
						&HostedServices{ServicesUntagged, []HostedService{
							{"svc:web", "web.example.ts.net", true, true, &yes, []string{"100.100.4.20"}},
							{Name: "svc:db", Approved: &no}, {Name: "svc:new"},
						}},
						true,
					},
					Node: &ExposedNode{true, []string{"10.0.0.0/8"}, []string{"10.0.0.0/8"}, true, true, true, true, []string{ExposedWebClient}},
				},
				{Serve: &Serve{Entries: []ServeEntry{}, Funnel: ServeFunnel{Blocked: FunnelServer}, PausedProblem: "the reason"}, NodeProblem: "the reason"},
				{ServeProblem: "the reason", Node: &ExposedNode{}},
			},
			[]ServePlan{
				{"etag", []ServeEntry{serveEntry}, []ServeEntry{serveEntry}, []string{ServeRiskInternet, ServeRiskProxy}, "socks5://proxy.lan:1080", []string{"svc:web"}, []string{"svc:db"}},
				{ETag: "etag"},
			},
			[]Ping{
				{Status: PingAnswered, Path: PathRelay, Addr: "fra", LatencyMS: 12.5, RelayName: "Frankfurt"},
				{Status: PingRefused, Error: "the reason"},
			},
			[]Netcheck{
				{
					NetcheckDone, 1800000000, &yes, &yes, &no, &yes, &no, "UPnP, PCP", "192.0.2.7", "2001:db8::7",
					[]NetcheckRelay{{4, "fra", "Frankfurt", &latency, true}, {ID: 900}}, "eth0", 1280, 1340,
				},
				{Status: NetcheckNoReport, At: 1800000000, Relays: []NetcheckRelay{}},
			},
			[]DNS{
				{
					true, true, "example.ts.net", []DNSServer{{"192.0.2.53", true}},
					[]DNSRoute{{"corp.example", []DNSServer{{Addr: "10.0.0.53"}}}, {Domain: "a.example"}},
					[]string{"example.ts.net"}, 2, true, ProxyDNSTailscaled, []string{"1.1.1.1"}, "",
				},
				{Proxies: ProxyDNSDoH, DoH: "https://dns.example/dns-query"},
			},
			[]DNSAnswer{
				{Ask: []string{DNSLeavesDirect, DNSLeavesNetworks}},
				{
					Code: "NOERROR", Records: []DNSAnswerRecord{{"site.example.", "A", 60, "192.0.2.7"}}, Cut: true,
					Servers: []DNSServer{{Addr: "192.0.2.53"}}, LatencyMS: 12.5, At: 1800000000,
				},
			},
			[]NodeOptions{
				{
					Profile: true, ExitNode: true, Routes: []string{"10.0.0.0/8"}, Learned: 2, AppConnector: true, Tags: []string{tags},
					Relay: &relayPort, RelayAddresses: []string{"203.0.113.7:40000"}, Posture: true, SSH: true,
					CanSSH: true, SSHUser: "me", CanPosture: true, Known: true, ExitNodeWaiting: true,
					RoutesWaiting: []string{"10.0.0.0/8"}, TagsNow: []string{"tag:old"}, RelayRefused: true, SSHRefused: true,
				},
				{Routes: []string{}, Tags: []string{}},
			},
			[]ExtraArgsResult{
				{[]string{"--shields-up"}, []ExtraArgProblem{{"--ssh", ExtraElsewhere, PlaceOffers}, {Code: ExtraNotFlag, Detail: "3"}}},
				{[]string{}, []ExtraArgProblem{{Code: ExtraSecret}}},
			},
			[]NetmapCache{{true, true, true, "the reason"}, {}},
			Places{[]DevicePlace{
				{ID: node, Routes: []string{"192.168.1.0/24", "10.0.0.0/8"}, RoutesMore: 3},
				{ID: "nBerlin", Location: &Location{"Germany", "DE", "Berlin", "BER", 52.52, 13.405, 100}},
			}},
			[]Live{
				{1800000000, true, ProcessRunning, "Running", 1790000000, &LiveNetwork{"fra", 1, 2, 3, 4, 5, 6, "Frankfurt"}, "the reason"},
				{Process: ProcessStopped},
			},
			[]SystemNetwork{
				{
					[]SystemRoute{{"ipv4", RouteMixed, []string{"utun4", "en0"}, ""}, {Family: "ipv6", State: RouteUnknown, Problem: "the reason"}},
					[]SystemDNS{{"/etc/resolv.conf", []string{"192.0.2.53"}}, {"wt0", []string{}}}, DNSFromFile, "the reason",
				},
				{Routes: []SystemRoute{}, DNS: []SystemDNS{}, DNSFrom: DNSFromAdapters},
			},
			[]RouteCheck{
				{
					OS: "darwin",
					Routes: []RouteHop{
						{Kind: RouteKindDefault, Dest: "0.0.0.0/0", State: HopOK, Interface: "en0", Gateway: "192.168.1.1"},
						{Kind: RouteKindDefault, Dest: "0.0.0.0/0", State: HopOK, Interface: "utun4", Tailscale: true, Scoped: true},
						{Kind: RouteKindPublic, Dest: "1.1.1.1", State: HopOK, Interface: "utun4", Tailscale: true},
						{Kind: RouteKindRange, Dest: "100.64.0.0/10", Probe: "100.127.255.254", State: HopNone},
						{Kind: RouteKindPeer, Dest: "100.64.0.7", State: HopUnknown, Problem: "the reason"},
						{Kind: RouteKindResolver, Dest: "192.0.2.53", State: HopOK, Interface: "ppp0", VPN: true},
					},
					Tailscale: []string{"utun4"},
					Rules:     []string{"100: from all lookup 100"},
					DNS: RouteDNS{
						Resolvers: []RouteResolver{{"192.0.2.53", "en0"}},
						Rules:     []RouteDNSRule{{"ts.net", []string{"100.100.100.100"}, "utun4"}},
						Search:    []string{"example.test"},
						MagicDNS:  MagicSplit,
						Problem:   "the reason",
					},
					Proxy:    []RouteProxy{{"system", "http", "192.0.2.8:3128"}},
					Verdicts: []RouteVerdict{{VerdictDNSLeak, "192.0.2.53", "the reason"}, {Code: VerdictAllTUN}},
					Sources:  []RouteSource{{"route", SourceOK, ""}, {"scutil --dns", SourceFailed, "the reason"}},
				},
				{Routes: []RouteHop{}, Tailscale: []string{}, DNS: RouteDNS{Resolvers: []RouteResolver{}, Rules: []RouteDNSRule{}, Search: []string{}, MagicDNS: MagicUnknown}, Proxy: []RouteProxy{}, Verdicts: []RouteVerdict{}, Sources: []RouteSource{}},
			},
			adminExamples(),
			[]TailcatPlan{
				{
					ID: "0123456789cd", Token: "token", Name: "Server", Kind: TailcatClient, Forwards: forwards, Socks: "127.0.0.1:1080",
					Relays: []string{"derp.lan"}, Insecure: true, Protected: []string{"Home"}, Proxy: "http://proxy.lan:3128",
				},
				{ID: "0123456789cd", Token: "token", Name: "Server", Kind: TailcatClient, Site: TailcatSite},
				{ID: "0123456789ce", Token: "token", Name: "This computer", Kind: TailcatServer, Relays: []string{"derp.lan"}, TailcatServes: serves},
			},
			TailcatSecret{"example"},
			[]DriveMeasure{
				{Tree: DriveTree{5, 2, 9, 1, 1}, Limits: DriveLimits{20, 5000, 100 << 30}, Over: DriveOverSize},
				{Limits: DriveLimits{20, 5000, 100 << 30}, Problem: DriveOffline, Reason: "the reason"},
			},
			[]CLI{{Program: "/opt/tailsocks/tailscale", Socket: "/run/user/1000/tailsocks-0102/0123456789ab.sock"}, {Problem: CLIWindows}},
			[]Listeners{
				{[]ListenerPort{{22, "", ListenerOpen, false}, {1055, "tailscaled", ListenerClosed, true}}, true, 3},
				{Ports: []ListenerPort{}},
			},
			policyExamples(),
			[]TVTarget{
				{"", "K7Q2M", []string{"192.168.1.50:51234"}, 303, []string{"derp.lan"}},
				{Error: TVMalformed},
			},
			[]TVPlan{
				{"token", "K7Q2M", []string{"192.168.1.50:51234"}, []string{"derp.lan"}, true, "http://proxy.lan:3128", "http://headscale.lan:8080", "laptop", []string{"Home"}},
				{Token: "token", ID: "K7Q2M"},
			},
			[]TVStatus{
				{"0123456789cf", 3, TVAwaiting, "", TVPathLAN, "192.168.1.50:51234", "012345", false, ""},
				{"0123456789cf", 4, TVRelayDown, TVNotSent, TVPathRelay, "", "", true, "the reason"},
			},
			[]DriveShares{
				{On: true, Known: true, Shares: []DriveShare{sharedFolder, {Name: "old", Path: "/media/usb", State: DriveShareGone}}, ShieldsUp: true},
				{On: true, Shares: []DriveShare{}, Problem: DriveNotConnected, Reason: "the reason"},
			},
			[]DriveSharePlan{
				{Token: "token", Name: "docs", Opens: []DriveShare{sharedFolder}, ShieldsUp: true},
				{Token: "token", Opens: []DriveShare{{Name: "docs", Path: "/home/me/docs", State: DriveShareServed, Access: &DriveAccess{Problem: "the reason"}}}},
			},
			[]LANAddresses{{[]LANOffer{{LANAddress{"en0", "192.168.1.5"}, LANPhysical}, {LANAddress{"bridge100", "192.168.64.1"}, LANVirtual}}}, {[]LANOffer{}}},
			BackupFile{[]byte("file"), "hash", []string{"Work"}, true},
			BackupContents{"hash", "0.2.0", map[string]json.RawMessage{"theme": raw("dark")}, []BackupAccount{
				{
					Name: "Home", ControlURL: "http://headscale.lan:8080", Plan: "plan", Changes: []BackupChange{
						{Key: "kill_switch", Now: raw(false), New: raw(true)},
						{Key: "control_proxy", Now: raw(""), New: raw("socks5://proxy.lan:1080"), Weaker: true, Login: true},
						{Key: "open_socks", Now: raw(false), New: raw(true), Weaker: true, Blocked: BackupNeedsPassword},
						{Key: "open_ports", Now: raw(""), New: raw("1055"), Weaker: true, Blocked: BackupPort, Reason: "the reason"},
						{Key: "shields_up", New: raw(false), Weaker: true},
						{Key: "proxy_password", Now: raw(true), New: raw(true), Weaker: true, Login: true, ClosesLAN: true},
					},
				},
				{Name: "Work", Target: "0123456789ab", Problem: "the reason", Changes: []BackupChange{}},
			}, []BackupPreset{
				{Name: "home", Proxy: "socks5://proxy.lan:1080", Action: BackupPresetAdd},
				{"work", "http://proxy.lan:3128", true, BackupPresetReplace, "other", "http://old.lan:3128"},
			}, "plan", "the reason"},
			BackupRestored{"0123456789ab", "the reason"},
			BackupPresetsImported{1, 2, "the reason"},
			struct {
				Page []ManagedPage `json:"page"`
				Code ManagedCode   `json:"code"`
			}{
				[]ManagedPage{
					{
						Managed{On: true, State: ManagedOpen, Paired: 1, Code: true},
						[]ManagedDevice{{node, "phone", "me@example.com", RemoteGuest, 1790000000, 1790000100, 3600, 1800}},
						managedEvents, &ManagedWindow{600, 4, "tv"}, &ManagedEnded{ManagedCodePaired, "phone", RemoteGuest}, "the reason",
						ManagedRights{[]string{"status", "unpair"}, []string{"status"}},
						&ManagedOffers{managedRights, managedRights, true, managedRights},
						[]ManagedElevateAsk{{node, "tv", 3600, 240}},
					},
					{Managed: Managed{State: ManagedOff}, Devices: []ManagedDevice{}, Events: []ManagedEvent{}, Rights: ManagedRights{[]string{}, []string{}}},
				},
				ManagedCode{"W1", "012345", "tsremote:1?c=012345&n=nSelf", 600},
			},
			[]SpeedReading{
				{"", "CLOCK", "42 1790000000", 5000000, 120, 1790000000000000, 1, SpeedBytes{1, 2, 3, 4}, SpeedBytes{Relay: 5}},
				{Problem: SpeedNotConnected},
			},
			[]History{
				{1790000060000, []HistoryEvent{
					{1790000000000, HistoryConnected, true, node},
					{1790000030000, HistoryUnknown, false, ""},
				}},
				{1790000060000, []HistoryEvent{}},
			},
			[]TaildropHistory{
				{Entries: []TaildropEntry{
					{"S1", TaildropSent, "d.txt", "exit", 3, 1790000100, TaildropUnknown, "the reason", SendReasonMaybeThere},
					{ID: "R1", Direction: TaildropReceived, Name: "a.txt", Size: -1, State: SendDone},
				}, Limit: 500},
				{Entries: []TaildropEntry{}, Limit: 500, Problem: "the reason"},
			},
			DriveDownloadAllResult{[]DriveDownloadBegun{{Download: "D4"}, {Error: "the reason"}}},
			[]TailcatLog{
				{[]TailcatEvent{{At: 1790000000, State: TailcatStarting}, {1790000001, TailcatConnected, "the reason", TailcatDirect}}},
				{[]TailcatEvent{}},
			},
			struct {
				Page    []AgentsPage `json:"page"`
				Created AgentCreated `json:"created"`
				Tools   AgentTools   `json:"tools"`
				Result  AgentResult  `json:"result"`
			}{
				[]AgentsPage{
					{
						Agents{Tokens: 2},
						[]AgentToken{
							{"t1", 2, "Claude Code", AgentRead, []string{"0123456789ab"}, 1790000000, 1790003600, true, &agentCall},
							{ID: "t2", Rev: 1, Name: "Codex", Level: AgentRead, Created: 1790000000},
						},
						[]AgentEvent{{At: 1790000200, Tool: "unknown", Result: AgentRefused, Count: 1}, agentCall}, "the reason",
					},
					{Agents: Agents{Problem: "the reason"}, Tokens: []AgentToken{}, Events: []AgentEvent{}},
				},
				AgentCreated{"t1", AgentTokenPrefix + "example"},
				AgentTools{"Claude Code", AgentRead, []string{"0123456789ab"}, 1790003600, raw([]string{})},
				AgentResult{`{"error":{}}`, true, AgentRead},
			},
			[]AdminHosted{
				{
					"p1", "Work", true, 1790000000, "nSelf", []string{"svc:web"},
					[]AdminHostedService{
						{"svc:web", AdminHostedApproved, true, &AdminService{Name: "svc:web", Ports: []string{"tcp:443"}, Tags: []string{}}, ""},
						{Name: "svc:db", Error: "the reason"},
					},
					[]AdminHostedProblem{{"Home", "the reason"}},
				},
				{},
			},
			[]AdminServerKeys{
				{
					AdminListed{At: 1790000000, Actions: []string{AdminServerKeyEnd}},
					[]AdminServerKey{{"AbCd-EfGh123", 1790000000, 1797776000, 1790000100, true}, {Prefix: "abcdefg"}}, true,
				},
				{AdminListed{Actions: []string{}}, []AdminServerKey{}, false},
			},
			[]DriveChange{{}, {DriveExists, "the reason"}},
			DriveDeleted{[]DriveDeletedItem{{Path: shared}, {shared[:2], DriveDenied, "the reason"}}},
			[]DriveRead{{[]byte("the file"), 9, true, "", ""}, {Size: 0}, {Size: -1, Problem: DriveNotFile, Reason: "the reason"}},
			DriveUploadsBegun{[]DriveUploadBegun{{Upload: "U3"}, {Error: "the reason"}}},
		},
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("..", "..", "..", "schema", "v1.json")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s differs from the Go types. If the change is right: go test ./internal/protocol -update", path)
	}
}
