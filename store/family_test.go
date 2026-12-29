package store

import (
	"strings"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

func TestFamilyDirectoryAndConsolidation(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "pa_full_m1.csv"), parse.Targets, "")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	dir, err := s.AccountDirectory()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range dir.Accounts {
		got = append(got, a)
	}
	for _, want := range []string{"AAA0000001", "AAA0000002", "AAA0000003"} {
		if !strings.Contains(strings.Join(got, ","), want) {
			t.Errorf("accounts %v missing family member %s", got, want)
		}
	}
	p := dir.Profiles["AAA0000001"]
	if p.Name != "Acme Capital LLC" {
		t.Errorf("profile %+v", p)
	}
	if len(dir.Families) != 1 {
		t.Fatalf("families %+v", dir.Families)
	}
	fam := dir.Families[0]
	if fam.Label != "Acme Capital LLC" || len(fam.Members) != 3 {
		t.Errorf("family %+v", fam)
	}
	if !strings.HasPrefix(fam.ID, familyPrefix) {
		t.Errorf("family id %q", fam.ID)
	}
	targets, _, err := s.OverlayReport(fam.ID)
	if err != nil || len(targets) == 0 {
		t.Errorf("family overlay targets %d err %v", len(targets), err)
	}
	if len(targets["account-rollup"]) == 0 {
		t.Errorf("family overlay missing account-rollup")
	}
	used, pts, err := s.Series(fam.ID, "return-series")
	if err != nil || used != fam.ID || len(pts) == 0 {
		t.Errorf("family series used=%s pts=%d err=%v", used, len(pts), err)
	}
	used, pts, err = s.Series("AAA0000002", "return-series")
	if err != nil || used != fam.ID || len(pts) == 0 {
		t.Errorf("member series fallback used=%s pts=%d err=%v", used, len(pts), err)
	}
}

func TestFamilyProfileAliasAndDelete(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		parse.Targets, "")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	dir, err := s.AccountDirectory()
	if err != nil {
		t.Fatal(err)
	}
	p := dir.Profiles["U88611452"]
	if p.Alias != "Master Account" || p.Name != "Demo Master LLC" ||
		p.CustomerType != "Limited Liability Company" ||
		p.AccountType != "Institution Master" || p.BaseCurrency != "USD" {
		t.Errorf("profile %+v", p)
	}
	if len(dir.Families) != 1 {
		t.Fatalf("families %+v", dir.Families)
	}
	fid := dir.Families[0].ID
	if err := s.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	dir, err = s.AccountDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if len(dir.Accounts) != 0 || len(dir.Families) != 0 {
		t.Errorf("directory after delete %+v", dir)
	}
	targets, _, _ := s.OverlayReport(fid)
	if len(targets) != 0 {
		t.Errorf("family overlay survived delete: %d targets", len(targets))
	}
}

func TestFamilyOverlayMergesMembers(t *testing.T) {
	s := open(t)
	fam1 := `{"families":[{"account":"AAA0000001","name":"Acme Family","members":["AAA0000002"]}]}`
	fam2 := `{"families":[{"account":"AAA0000002","name":"Acme Family"}]}`
	fam3 := `{"families":[{"account":"BBB0000001","name":"Beta Family","members":["BBB0000002"]}]}`
	addJob(t, s, "AAA0000001", `{"files":[],"accounts":["AAA0000001","AAA0000002"]}`,
		map[string]string{
			"family":     fam1,
			"nav-series": `{"frequency":"monthly","records":[{"period_from":"2026-01-01","period_to":"2026-01-31","closing_nav":100.0000}]}`,
			"account-rollup": `{"records":[{"account":"AAA0000001","value":"1.00"}]}`,
		}, false)
	addJob(t, s, "AAA0000002", `{"files":[],"accounts":["AAA0000002"]}`,
		map[string]string{
			"family":     fam2,
			"nav-series": `{"frequency":"monthly","records":[{"period_from":"2026-02-01","period_to":"2026-02-28","closing_nav":50.1000}]}`,
			"account-rollup": `{"records":[{"account":"AAA0000002","value":"2.00"}]}`,
		}, false)
	addJob(t, s, "BBB0000001", `{"files":[],"accounts":["BBB0000001","BBB0000002"]}`,
		map[string]string{
			"family":     fam3,
			"nav-series": `{"frequency":"monthly","records":[{"period_from":"2026-01-01","period_to":"2026-01-31","closing_nav":7.0000}]}`,
		}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	fa, fb := familyKey("Acme Family"), familyKey("Beta Family")
	if got := overlayCount(t, s, fa, "nav-series"); got != 2 {
		t.Errorf("Acme family nav rows %d, want 2", got)
	}
	if got := overlayCount(t, s, fb, "nav-series"); got != 1 {
		t.Errorf("Beta family nav rows %d, want 1", got)
	}
	targets, _, err := s.OverlayReport(fa)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets["account-rollup"]) == 0 ||
		!strings.Contains(string(targets["account-rollup"]), "1.00") ||
		strings.Contains(string(targets["account-rollup"]), "2.00") {
		t.Errorf("family whole fragment %s", targets["account-rollup"])
	}
	nav := string(targets["nav-series"])
	if !strings.Contains(nav, "50.1000") ||
		!strings.Contains(nav, `"account":"AAA0000002"`) {
		t.Errorf("member nav attribution %s", nav)
	}
}
