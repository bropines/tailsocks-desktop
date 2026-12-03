package protocol

// remoteExamples are for TestSchema.
func remoteExamples() any {
	left := 4
	device := RemoteDevice{"nTV", "living-room-tv", RemoteGuest, "tv", 1790000000, 1790086400}
	refused := &RemoteRefusal{Code: RemoteUnauthorized}
	guard := &RemoteGuard{"g1", RemoteSetExitNode, 60, 5}
	return struct {
		List   []RemoteList   `json:"list"`
		Probe  []RemoteProbe  `json:"probe"`
		Pair   []RemotePair   `json:"pair"`
		Forget []RemoteForget `json:"forget"`
		Status []RemoteState  `json:"status"`
		Text   []RemoteText   `json:"text"`

		Choices   []RemoteChoices   `json:"choices"`
		Changed   []RemoteChanged   `json:"changed"`
		Confirmed []RemoteConfirmed `json:"confirmed"`
		Files     []RemoteFiles     `json:"files"`
		Storage   []RemoteStorage   `json:"storage"`
	}{
		[]RemoteList{
			{Devices: []RemoteDevice{device, {Node: "nPhone", Class: RemoteOwner}}},
			{[]RemoteDevice{}, "the reason"},
		},
		[]RemoteProbe{
			{Name: "living-room-tv", Kind: "tv", Pairing: true},
			{Refused: &RemoteRefusal{Code: RemoteClosed}},
		},
		[]RemotePair{
			{Device: &device},
			{Refused: &RemoteRefusal{Code: RemoteWrong}, AttemptsLeft: &left},
		},
		[]RemoteForget{
			{},
			{&RemoteRefusal{RemoteUnreachable, "the reason", 3, true}},
		},
		[]RemoteState{
			{Status: &RemoteStatus{
				State: "Running", Version: "1.104.1", AppVersion: "6.6.4",
				ExitNode: &RemoteExitNode{"nExit", "exit", "Berlin, Germany", true},
				Health:   []string{"a warning"}, Class: RemoteOwner,
				RightsLeft: 60, RightsFull: true, RightsNoFiles: true,
				Left: 3600, Level: "full", Files: "open",
				Ops:   []RemoteOp{{Op: RemoteOpExitNode}, {Op: RemoteOpPermission}, {Op: RemoteOpElevate, Denied: RemoteForbidden}, {RemoteOpLog, RemoteNeedsFull}},
				Caps:  []string{"report", "permissions", "relays", "diag", "identify", "elevate"},
				Model: "Example TV", Android: "14", Mode: "proxy", KeyExpiry: 1800000000,
				Advertise:   &RemoteAdvertise{true, true, []RemoteRoute{{"192.168.5.0/24", true}, {Network: "10.0.0.0/8"}}},
				Guard:       guard,
				Permissions: []RemotePermission{{ID: "storage", State: "missing", Ask: true}, {ID: "vpn", State: "na"}},
				Asked:       &RemoteAsked{ID: "storage", Result: "notified", Age: 42},
				Receive:     &RemoteReceive{State: "ready", Folder: "Download/Taildrop", Reset: false, Free: 1024, Waiting: 1},
				Saved:       []RemoteSavedFile{{Name: "a.txt", Size: 5, Time: 1790000000, Folder: "Download/Taildrop"}},
				Folders:     []RemoteFolder{{Name: "Downloads", Path: "/storage/emulated/0/Download"}},
				FolderCount: 1,
				Fetch:       &RemoteFetch{ID: "t1", Name: "film.mkv", Size: 1000, State: "sending"},
			}},
			{Status: &RemoteStatus{State: "Stopped", Class: RemoteGuest, Left: -1, Ops: []RemoteOp{}}},
			{Refused: refused},
		},
		[]RemoteText{
			{Lines: []string{"one", "two"}, Hidden: 17},
			{Refused: refused},
		},
		[]RemoteChoices{
			{
				Current:   &RemoteExitNode{ID: "nGone"},
				ExitNodes: []RemoteChoice{{RemoteExitNode{"nExit", "exit", "Berlin, Germany", true}, true}},
				Settings: []RemoteSetting{
					{Key: "advertise_routes", Kind: "cidrs", Value: "10.0.0.0/8", OneWay: true, ClearOnly: true},
					{Key: "accept_dns", Kind: "bool", Value: "true", Guarded: true},
					{Key: "tun_mode", Kind: "bool", Lock: RemoteLockUnknown},
				},
				Guarded: true,
			},
			{Refused: refused},
		},
		[]RemoteChanged{
			{},
			{Guard: guard, Refused: &RemoteRefusal{Code: RemotePending, Unknown: true}},
			{Unguarded: true},
			{Shown: "waiting"},
			{Fetch: &RemoteFetch{ID: "t1", Name: "film.mkv", Size: 1000, State: "sending"}},
		},
		[]RemoteConfirmed{{}, {&RemoteRefusal{Code: RemoteTooEarly, After: 5}}},
		[]RemoteFiles{
			{Files: []RemoteFile{{Name: "note.txt", Size: 12, ModTime: 1790000000}}},
			{Refused: refused},
		},
		[]RemoteStorage{
			{Roots: []RemoteStorageRoot{{Kind: "primary", Name: "Internal storage", Path: "/storage/emulated/0", Free: 1024, Total: 4096}}},
			{Path: "/storage/emulated/0", Parent: "", Entries: []RemoteStorageEntry{{Name: "Download", Dir: true}, {Name: "a.txt", Size: 5, Time: 1790000000}}, Offset: 0, Truncated: true, Limited: true},
			{Refused: refused},
		},
	}
}
