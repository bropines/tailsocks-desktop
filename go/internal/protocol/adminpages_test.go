package protocol

// adminPages are more answers of the admin console.
func adminPages(list AdminListed) any {
	yes, no, two := true, false, 2
	log := AdminLogged{1780000000, 1790000000, 1, 2}
	return struct {
		Attention []AdminAttention    `json:"attention"`
		Audit     []AdminAuditLog     `json:"audit"`
		Flows     []AdminFlowLog      `json:"flows"`
		Services  AdminServices       `json:"services"`
		Hosts     []AdminServiceHosts `json:"hosts"`
		Invites   AdminInvites        `json:"invites"`
		Shares    []AdminShares       `json:"shares"`
		Posture   AdminPosture        `json:"posture"`

		Network []AdminDeviceNetwork `json:"network"`
		Tags    []AdminPolicyTags    `json:"tags"`
		Rights  []AdminRights        `json:"rights"`
		Scopes  []AdminScope         `json:"scopes"`
	}{
		[]AdminAttention{
			{
				[]AdminPart{
					{AdminPartDevices, 1790000000, 1790000900, []string{AdminUnsureFailed}, CodeAdminLimited, "the reason"},
					{Name: AdminPartUsers, Unknown: []string{AdminUnsureMissing}},
					{Name: AdminPartKeys, At: 1790000000},
				},
				[]AdminItem{
					{Kind: AdminWaitRefused, Part: AdminPartCredential},
					{AdminWaitExpiry, AdminPartDevices, "nA", "a", 1790000000, nil},
					{Kind: AdminWaitRoutes, Part: AdminPartDevices, ID: "nA", Name: "a", Routes: []string{"10.0.0.0/8"}},
				}, 3,
			},
			{Parts: []AdminPart{}, Items: []AdminItem{}},
		},
		[]AdminAuditLog{
			{log, []AdminEvent{
				{
					1790000000, "2026-09-21 15:06:40", "ADMIN_CONSOLE", "me@example.com", "USER", "UPDATE", "NODE", "a",
					"MACHINE_NAME", "details", "the reason", []AdminEventChange{{"a.b", "1", "2"}, {After: "3"}}, 2,
				},
				{},
			}},
			{AdminLogged{From: 1780000000, Until: 1790000000}, []AdminEvent{}},
		},
		[]AdminFlowLog{
			{log, []AdminFlow{
				{1790000000, "2026-09-21 15:06:40", "a", AdminFlowVirtual, 6, "100.64.0.1:22", "100.64.0.2:1000", 10, 20},
				{At: 1790000000, Local: "2026-09-21 15:06:40", Device: "a", Kind: AdminFlowExit},
			}, &no},
			{Log: log, Flows: []AdminFlow{}},
		},
		AdminServices{list, []AdminService{
			{"svc:web", "Web", "a comment", []string{"100.100.1.1"}, []string{"tcp:443"}, []string{"tag:web"}},
			{Name: "svc:db", Ports: []string{}, Tags: []string{}},
		}},
		[]AdminServiceHosts{
			{1790000000, 1, []AdminServiceHost{{"nA", "a", "approved:auto", &yes, "ready"}, {ID: "nB"}}},
			{Hosts: []AdminServiceHost{}},
		},
		AdminInvites{list, []AdminInvite{{"1", "bob@example.com", "member", 1780000000}, {ID: "2"}}},
		[]AdminShares{
			{1790000000, 1, []AdminShare{
				{"1", "bob@example.com", 1780000000, 1790000000, &yes, "bob@example.com", &no, &yes}, {ID: "2"},
			}},
			{Shares: []AdminShare{}},
		},
		AdminPosture{list, []AdminIntegration{
			{"1", AdminPostureParams{"intune", "global", "client", "tenant"}, 1780000000, 1790000000, "the reason", &two, &two},
			{ID: "2"},
		}},
		[]AdminDeviceNetwork{
			{
				1790000000, true, true, "Frankfurt", &two, true, &yes, &no, &yes, &no, &yes, &no,
				[]string{"192.0.2.1:41641"}, 3, &yes,
			},
			{At: 1790000000},
		},
		[]AdminPolicyTags{
			{At: 1790000000, Unclear: true, Tags: []string{"tag:web"}, More: 2},
			{At: 1790000000, Issue: &AdminPolicyIssue{"syntax", 1, 2, "x"}},
		},
		[]AdminRights{
			{At: 1790000000, Areas: []AdminRight{{"dns", AdminAccessWrite}}, Other: []string{"new"}, Tags: []string{"tag:ci"}},
			{At: 1790000000, Why: AdminRightsNoScopes},
		},
		AdminScopes(),
	}
}
