package policy

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

const (
	derpText1 = "{\n\t// Helsinki is off\n\t\"derpMap\": {\n\t\t\"Regions\": {\n\t\t\t\"28\": null,\n\t\t},\n\t},\n\n\t// The rest.\n\t\"acls\": [],\n}\n"
	derpBare  = "{\n\t\"acls\": [],\n}\n"
	derpLine  = "\t\t\t\"28\": null,\n"
)

func setDERP(text, id string, exclude bool) (string, error) {
	op := EditIncludeRegion
	if exclude {
		op = EditExcludeRegion
	}
	return Apply(text, Edit{Op: op, Name: id})
}

func derp(t *testing.T, text string, exclude bool, ids ...string) string {
	t.Helper()
	for _, id := range ids {
		var err error
		if text, err = setDERP(text, id, exclude); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	return text
}

func sameText(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nnot\n%s", what, got, want)
	}
}

// These are the cases of Android's DerpRelaysTest.kt.
func TestARegionIsExcludedAndUsedAgain(t *testing.T) {
	both := derp(t, derpText1, true, "5", "30")
	sameText(t, "in the order of the numbers", both, strings.Replace(derpText1, derpLine, "\t\t\t\"5\": null,\n"+derpLine+"\t\t\t\"30\": null,\n", 1))
	sameText(t, "both again", derp(t, both, false, "5", "30"), derpText1)
	sameText(t, "twice", derp(t, derpText1, true, "28"), derpText1)
	sameText(t, "not excluded", derp(t, derpText1, false, "7"), derpText1)

	// The map stays, because its comment is about it.
	all := derp(t, derpText1, false, "28")
	sameText(t, "the last one", all, strings.Replace(derpText1, "{\n\t\t\"Regions\": {\n"+derpLine+"\t\t},\n\t}", "{}", 1))
	sameText(t, "and back", derp(t, all, true, "28"), derpText1)

	two := derp(t, derpBare, true, "2")
	if f := mustParse(t, two); f.DERP().Regions[0].ID != "2" || !strings.Contains(two, "\"2\": null") {
		t.Errorf("%s", two)
	}
	sameText(t, "a map that was not there", derp(t, two, false, "2"), derpBare)

	omit := strings.Replace(derpBare, "{\n", "{\n\t\"derpMap\": {\n\t\t\"OmitDefaultRegions\": false,\n\t},\n\n", 1)
	one := derp(t, omit, true, "1")
	if strings.Index(one, "\"Regions\"") > strings.Index(one, "\"OmitDefaultRegions\"") || !strings.Contains(one, "false") {
		t.Errorf("%s", one)
	}
	sameText(t, "next to another field", derp(t, one, false, "1"), omit)

	lower := strings.Replace(derpText1, "\"Regions\"", "\"regions\"", 1)
	five := derp(t, lower, true, "5")
	if strings.Contains(five, "\"Regions\"") || !strings.Contains(five, "\"regions\": {\n\t\t\t\"5\": null") {
		t.Errorf("%s", five)
	}
	sameText(t, "another case", derp(t, five, false, "5"), lower)

	headed := strings.Replace(derpText1, "\"Regions\": {\n", "\"Regions\": {\n\t\t\t// --- excluded ---\n\n", 1)
	if kept := derp(t, headed, false, "28"); !strings.Contains(kept, "// --- excluded ---") || !strings.Contains(kept, "\"Regions\"") {
		t.Errorf("%s", kept)
	}

	windows := strings.ReplaceAll(derpText1, "\n", "\r\n")
	got := derp(t, windows, true, "5")
	if regexp.MustCompile(`[^\r]\n`).MatchString(got) {
		t.Errorf("%q", got)
	}
	sameText(t, "Windows", got, strings.ReplaceAll(derp(t, derpText1, true, "5"), "\n", "\r\n"))
}

func TestRegionsThatAreNotClearStayAsTheyAre(t *testing.T) {
	own := strings.Replace(derpText1, derpLine, derpLine+"\t\t\t\"900\": {\"RegionID\": 900, \"RegionCode\": \"home\", \"Nodes\": [{}]},\n\t\t\t\"901\": 7,\n", 1)
	in := func(m string) string { return `{"derpMap": ` + m + `}` }
	for _, tc := range []struct {
		text, id string
		lock     DERPLock
		code     EditCode
	}{
		{own, "900", "", EditWrongType},
		{own, "901", "", EditWrongType},
		{derpText1, "", "", EditInvalid},
		{derpText1, "x", "", EditInvalid},
		{derpText1, "05", "", EditInvalid},
		{derpText1, "-1", "", EditInvalid},
		{derpText1, "0", "", EditInvalid},
		{strings.Replace(derpText1, "derpMap", "DERPMap", 1), "28", DERPSpelling, EditAmbiguous},
		{`{"derpMap": {}, "derpmap": {}}`, "1", DERPTwice, EditAmbiguous},
		{in(`true`), "1", DERPShape, EditAmbiguous},
		{in(`{"Regions": []}`), "1", DERPShape, EditAmbiguous},
		{in(`{"OmitDefaultRegions": "yes"}`), "1", DERPShape, EditAmbiguous},
		{in(`{"OmitDefaultRegions": false, "omitdefaultregions": true}`), "1", DERPTwice, EditAmbiguous},
		{in(`{"Regions": {}, "regions": {}}`), "1", DERPTwice, EditAmbiguous},
		{in(`{"Regions": {"28": null, "28": null}}`), "28", DERPTwice, EditAmbiguous},
	} {
		d := mustParse(t, tc.text).DERP()
		if d.Lock != tc.lock {
			t.Errorf("%s: %q", tc.text, d.Lock)
		}
		for _, exclude := range []bool{true, false} {
			var refused *EditError
			if got, err := setDERP(tc.text, tc.id, exclude); !errors.As(err, &refused) || refused.Code != tc.code {
				t.Errorf("%s of %s: %v\n%s", tc.id, tc.text, err, got)
			}
		}
	}
	// The others can still be changed.
	sameText(t, "next to others", derp(t, own, false, "28"), strings.Replace(own, derpLine, "", 1))
}

func TestWhatTheTextSaysAboutDERP(t *testing.T) {
	d := mustParse(t, `{"derpMap": {
		"omitDefaultRegions": true,
		"Regions": {
			"4": {"regioncode": "myfra", "RegionName": " My Frankfurt ", "Nodes": [{}, {}]},
			"28": null, "900": {"Nodes": []}, "901": "odd",
		},
	}}`).DERP()
	want := []DERPRegion{
		{"4", "myfra", "My Frankfurt", DERPOwn, 2, 4}, {ID: "28", Kind: DERPExcluded, Line: 5},
		{ID: "900", Kind: DERPOwn, Line: 5}, {ID: "901", Kind: DERPOther, Line: 5},
	}
	if len(d.Regions) != len(want) || !d.OmitDefault || d.Lock != "" || d.Line != 1 || d.OwnServing() != 1 {
		t.Fatalf("%+v", d)
	}
	for i, r := range d.Regions {
		if r != want[i] {
			t.Errorf("%+v, not %+v", r, want[i])
		}
	}
	if d := mustParse(t, derpBare).DERP(); d.Regions != nil || d.Line != 0 || d.Lock != "" || d.OmitDefault {
		t.Errorf("%+v", d)
	}
}
