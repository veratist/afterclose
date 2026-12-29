package server

import (
	"encoding/json"
	"testing"
)

func TestAPIFamilyDirectory(t *testing.T) {
	srv := newTest(t)
	if c := postImport(t, srv, fixture(t, "pa_full_m1.csv")); c != 200 {
		t.Fatalf("import status %d", c)
	}
	var dir struct {
		Accounts []string `json:"accounts"`
		Profiles map[string]struct {
			Name string `json:"name"`
		} `json:"profiles"`
		Families []struct {
			ID      string   `json:"id"`
			Label   string   `json:"label"`
			Members []string `json:"members"`
		} `json:"families"`
	}
	if get(t, srv.URL+"/api/accounts", &dir) != 200 || len(dir.Families) != 1 {
		t.Fatalf("directory %+v", dir)
	}
	fam := dir.Families[0]
	if fam.Label != "Acme Capital LLC" || len(fam.Members) != 3 ||
		dir.Profiles["AAA0000001"].Name != "Acme Capital LLC" {
		t.Fatalf("family %+v profile %+v", fam, dir.Profiles)
	}
	var rep struct {
		Targets map[string]json.RawMessage `json:"targets"`
	}
	if get(t, srv.URL+"/api/accounts/"+fam.ID+"/report?targets=account-rollup", &rep) != 200 ||
		len(rep.Targets["account-rollup"]) == 0 {
		t.Fatalf("family report %+v", rep)
	}
}
