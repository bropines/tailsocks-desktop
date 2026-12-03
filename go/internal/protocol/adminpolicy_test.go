package protocol

// policyExamples are the answers about the policy for the schema. Every field
// is there at least once.
func policyExamples() any {
	current := AdminPolicy{"{}", "r1", 1790000000, AdminPolicyDatabase, AdminPolicyLockedNoETag, true, true, "0.29.4"}
	note := AdminPolicyNote{"error", "bad_address", "x", 2}
	issue := AdminPolicyIssue{"missing_colon", 2, 5, "x"}
	device, missing := AdminPolicyDevice{"nA", "a.example.ts.net"}, []AdminPolicyNote{{Code: "users", Detail: "the reason"}}
	return struct {
		Policy []AdminPolicy       `json:"policy"`
		Lint   []AdminPolicyLint   `json:"lint"`
		Review []AdminPolicyReview `json:"review"`
		Merged []AdminPolicyMerged `json:"merged"`

		Names   []AdminPolicyNames   `json:"names"`
		Reach   []AdminPolicyReach   `json:"reach"`
		Preview []AdminPolicyPreview `json:"preview"`
		Map     []AdminPolicyMap     `json:"map"`

		Templates AdminPolicyTemplates         `json:"templates"`
		Plan      []AdminPolicyPlan            `json:"plan"`
		Update    []AdminPolicyTemplatesUpdate `json:"templates_update"`

		Model  []AdminPolicyModel  `json:"model"`
		Edited []AdminPolicyEdited `json:"edited"`

		Covers []AdminPolicyCovers `json:"covers"`
		DERP   []AdminPolicyDERP   `json:"derp"`
	}{
		[]AdminPolicy{current, {Text: "{}", Rev: "r2", At: 1790000000, Place: AdminPolicyTailscale}},
		[]AdminPolicyLint{{Findings: []AdminPolicyNote{note}, More: true}, {Issue: &issue}, {}},
		[]AdminPolicyReview{
			{
				Review: "review", Same: true, Risks: []AdminPolicyNote{{Code: "all_allowed"}},
				Changes:      []AdminPolicyChange{{"changed", "acls", "name", 4, true, []string{"+ src: x"}}, {Kind: "removed", Section: "hosts"}},
				Unclear:      []AdminPolicyNote{{Code: "server_version", Detail: "the reason"}},
				NotEvaluated: []string{"nodeAttrs"},
				Lines: []AdminPolicyLine{
					{Kind: "removed", Old: 1, Text: "{}"}, {Kind: "added", New: 1, Text: "{ }"}, {Kind: "skipped", Skipped: 9},
				},
				Added: 1, Removed: 1,
				Lint: &AdminPolicyLint{},
				Lockout: &AdminPolicyLockout{
					"unknown", []AdminPolicyWay{{"Home", "port", "22", "lost", []AdminPolicyNote{{Code: "account"}}}},
					[]AdminPolicyNote{{Code: "account", Detail: "Work"}},
				},
				Check: &AdminPolicyCheck{AdminPolicyCheckRefused, []string{"the reason"}},
				Server: &AdminPolicyServer{
					AdminPolicyServerLost, []AdminPolicyNote{{Code: AdminPolicyWhyLimit, Detail: "2"}},
					[]AdminPolicyServerAsk{
						{
							"Home", AdminPolicyAskIPPort, "100.64.0.2:22", AdminPolicyServerLost, "",
							&AdminPolicyServerReach{[]AdminPolicyServerDevice{{"nas", "22", "80"}}, []string{"svc:x"}, "22", 3},
							&AdminPolicyServerReach{Words: []string{"svc:y"}}, true,
						},
						{Account: "Home", Ask: AdminPolicyAskUser, Result: AdminPolicyServerUnknown, Error: "the reason"},
					}, "r2",
				},
			},
			{Newer: &current},
			{Issue: &issue},
		},
		[]AdminPolicyMerged{{Text: "{}"}, {Conflicts: []AdminPolicyRange{{6, 7}}}},

		[]AdminPolicyNames{
			{
				nil, []AdminPolicyDevice{device}, []string{"bob@example.com"}, []string{"group:a"}, []string{"tag:a"},
				[]string{"nas"}, []string{"ipset:a"}, []string{"posture:a"}, missing, true,
			},
			{Issue: &issue},
		},
		[]AdminPolicyReach{
			{
				Answers: []AdminPolicyAnswer{
					{
						Device: &device, Answer: "yes", Rules: []AdminPolicyRule{{"acls", 4, "unknown", []AdminPolicyNote{note}}},
						SSHCheck: true, More: true,
					},
					{Answer: "unknown", Reasons: []AdminPolicyNote{note}},
				},
				Unlisted: 3, Missing: missing, NotEvaluated: []string{"device_state"},
			},
			{Unknown: true, NotEvaluated: []string{}},
		},
		[]AdminPolicyPreview{
			{AdminPolicyAskUser, "bob@example.com", []AdminPolicyMatch{{[]string{"*"}, []string{"*:22"}, 4}}, true},
			{Ask: AdminPolicyAskIPPort, For: "100.64.0.2:22"},
		},
		[]AdminPolicyMap{{"# Map", missing}, {Text: "# Map"}},

		AdminPolicyTemplates{
			[]AdminPolicyTemplate{{"tailsocks-remote", "remote-management", "Title", "More", true, 3, true, "the note", []AdminPolicyTemplateParam{
				{
					"managers", "selector", "Who", "More", true, true, []string{"group:a"}, true, []string{"group"},
					[]string{"autogroup:member"}, []AdminPolicyTemplateOption{{"ro", "Read"}},
				},
				{ID: "on", Kind: "bool", Label: "On"},
			}}}, 2, &AdminPolicyTemplatesRemote{"https://example.com/index.json", 1790000000, 1780000000, "the reason", 1},
		},
		[]AdminPolicyPlan{
			{
				Hints: []AdminPolicyProblem{{Code: "undefined", Param: "managers", Value: "group:a"}},
				Noted: []AdminPolicyNoted{{"It is open", []int{4}, []AdminPolicyNote{{Code: "too_old", Detail: "nas"}}, []string{"*"}}},
				Kept:  1, Text: "{}", Diff: &AdminPolicyReview{Same: true}, Missing: missing,
			},
			{Problems: []AdminPolicyProblem{{"conflict", "host", "10.0.0.1", "10.0.0.2"}}},
		},
		[]AdminPolicyTemplatesUpdate{
			{1, 2, []AdminPolicyTemplateSkip{{"bad.json", "the reason"}}, "the reason"},
			{},
		},

		[]AdminPolicyModel{
			{
				Unclear: []string{"ACLs"},
				Forms: []AdminPolicyForm{
					{
						"groups", true, true, true, "group:",
						[]AdminPolicyField{{"values", true, true, []string{"user"}, []string{"autogroup:member"}, []string{"tcp"}}, {Key: "proto"}},
						[]AdminPolicyItem{
							{
								"/groups/group:a", 3, "group:a", "the note", []AdminPolicyFieldValue{{"values", []string{"bob@example.com"}}},
								[]string{"app"}, []string{"not_a_list"}, 2, []string{"ip"},
							},
							{Path: "/acls/1"},
						}, 1, []AdminPolicySuggested{{"faster-start", true, "Title", "Заголовок"}},
					},
					{Section: "acls", Fields: []AdminPolicyField{}},
				},
				Rest: []AdminPolicyOther{{"derpMap", 9}},
			},
			{Issue: &issue},
		},
		[]AdminPolicyEdited{
			{Text: "{}", Path: "/acls/1", Diff: &AdminPolicyReview{Same: true}},
			{Refused: &note},
		},

		[]AdminPolicyCovers{
			{
				Sides:      []AdminPolicyCover{{"src", 2, []string{"nas"}, []string{"autogroup:admin"}, 3}, {Key: "dst"}},
				Conditions: []string{"srcPosture"}, Missing: missing,
				Out: []AdminPolicyNote{{Code: "too_old", Detail: "nas"}}, OutMore: 2, Broad: []string{"*"},
			},
			{Unknown: true},
		},
		[]AdminPolicyDERP{
			{
				Line: 3, Account: "Home",
				Regions: []AdminPolicyRegion{
					{
						ID: "4", Code: "fra", Name: "Frankfurt", Servers: 2, Known: true, Left: AdminPolicyRegionOwn,
						Homes: []string{"nas"}, HomesMore: 3,
					},
					{ID: "28", Excluded: true, Line: 5},
				},
				Own: []AdminPolicyRegion{{ID: "900", Odd: true, Line: 6}},
			},
			{Lock: "spelling", Omit: true, Why: &AdminPolicyNote{Code: AdminPolicyDERPAccount, Detail: "the reason"}},
			{Issue: &issue},
		},
	}
}
