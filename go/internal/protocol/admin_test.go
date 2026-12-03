package protocol

// adminExamples are the answers of the admin console for the schema. Every
// field is in one of them.
func adminExamples() any {
	yes, no, two := true, false, 2
	routes, none := []string{"10.0.0.0/8", "0.0.0.0/0"}, []string{}
	list := AdminListed{1790000000, 1, 2, "0.29.4", []string{AdminDeviceDelete}, true}
	return struct {
		Profiles []AdminProfiles `json:"profiles"`
		Devices  AdminDevices    `json:"devices"`
		Users    AdminUsers      `json:"users"`
		Keys     AdminKeys       `json:"keys"`
		Preview  []AdminPreview  `json:"preview"`
		Applied  []AdminApplied  `json:"applied"`
		Journal  []AdminJournal  `json:"journal"`
		Version  []AdminVersion  `json:"version"`
		DNS      []AdminDNS      `json:"dns"`
		Settings AdminSettings   `json:"settings"`
		Webhooks AdminWebhooks   `json:"webhooks"`
		Pages    any             `json:"pages"`
	}{
		[]AdminProfiles{
			{Profiles: []AdminProfile{
				{ID: "p1", Name: "Work", Kind: AdminOAuth, Tailnet: "T123CNTRL", ClientID: "kCLIENT", Writable: true, Secret: true, Proxy: "http://proxy.lan:3128",
					Checks: &AdminChecks{AdminStopErrors, 1790000000, 1780000000, 2, []string{AdminPartKeys}, "the reason"}},
				{ID: "p2", Name: "Home", Kind: AdminHeadscale, URL: "http://headscale.example", Via: "0123456789ab", Problem: "the reason", Checks: &AdminChecks{}},
				{ID: "p3", Name: "Test", Kind: AdminToken, Ask: &AdminAsk{"k1", []AdminGuard{{"0123456789ab", "Home"}}, true}},
				{
					ID: "p4", Name: "Proxy", Kind: AdminToken, Via: AdminViaSocks, Proxy: "socks5://proxy.lan:1080",
					SocksAddress: "proxy.lan:1080", SocksUser: "me", SocksPassword: true,
				},
			}},
			{Profiles: []AdminProfile{}, Lasting: true},
		},
		AdminDevices{list, []AdminDevice{
			{
				"nA", "a.example.ts.net", "a", []string{"100.64.0.1"}, "me@example.com", "linux", "1.104.0", true, 1780000000,
				&yes, 1790000000, 1800000000, true, &no, true, true, true, "the reason", []string{"tag:a"}, &routes, &none, "Home", "Work",
			},
			{ID: "2", Name: "b"},
		}},
		AdminUsers{AdminListed{At: 1790000000, Actions: []string{}}, []AdminUser{
			{"u1", "me@example.com", "Me", "admin", "active", "member", &two, 1790000000, &yes, true},
			{ID: "2", Login: "bob"},
		}},
		AdminKeys{list, []AdminKey{
			{
				"k1", "auth", "ci", "u1", 1780000000, 1800000000, 1790000000, true, true, true, true,
				[]string{"tag:a"}, []string{"all:read"}, true,
			},
			{ID: "k2"},
		}},
		[]AdminPreview{
			{"plan", AdminDeviceAddTags, []AdminPlanned{
				{"nA", "a", []string{"tag:a"}, []string{"tag:a", "tag:b"}, "", []AdminWarning{{AdminWarnSelf, "Home", 0}, {Code: AdminWarnDevices, Count: 2}}, nil},
				{ID: "nB", Name: "b", Skip: AdminSkipUnchanged},
			}},
			{Action: AdminUserCreate, Targets: []AdminPlanned{{Name: "carol"}}},
			{"plan", AdminDeviceRegister, []AdminPlanned{{
				Name: "http://headscale.lan:8080", After: []string{"carol"}, Warnings: []AdminWarning{{Code: AdminWarnOtherServer}},
				Register: &AdminRegistering{"http://headscale.lan:8080", "https://hs.example.com", "…2yw0qr00", "carol"},
			}}},
		},
		[]AdminApplied{
			{[]AdminResult{{"nA", "a", AdminDone, true, "", "", "a, 100.64.0.3"}, {ID: "nB", Name: "b", Result: AdminUnknown, Code: CodeAdminNoAnswer, Error: "the reason"}}, 1, ""},
			{Results: []AdminResult{{Name: "ci", Result: AdminDone}}, Secret: "tskey-auth-example"},
		},
		[]AdminJournal{
			{[]AdminEntry{
				{1790000000, "Work", AdminDeviceRename, "a", "nA", "a", "b", AdminFailed, "the reason", "req-1"},
				{At: 1780000000, Profile: "Home", Action: AdminUserCreate, Target: "carol", Result: AdminDone},
			}, "the reason"},
			{Entries: []AdminEntry{}},
		},
		[]AdminVersion{{"1.104.0", 1790000000, "Work"}, {}},
		[]AdminDNS{
			{list, AdminDNSAll{
				[]AdminResolver{{"1.1.1.1", &yes}, {Address: "9.9.9.9"}},
				[]AdminSplit{{"corp.example", []AdminResolver{{Address: "10.0.0.53"}}}}, []string{"corp.example"}, &yes, &no,
			}},
			{list, AdminDNSAll{Servers: []AdminResolver{}, Split: []AdminSplit{}, Search: []string{}}},
		},
		AdminSettings{list, []AdminSetting{{"devicesApprovalOn", "true"}}},
		AdminWebhooks{list, []AdminWebhook{
			{"12345", "hooks.example.com", "slack", "me@example.com", 1780000000, []string{"nodeCreated"}},
			{ID: "2", Events: []string{}},
		}},
		adminPages(list),
	}
}
