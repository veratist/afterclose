package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInstrumentsEndpoint(t *testing.T) {
	srv := newTest(t)
	jobs := importJobs(t, srv, "", fixture(t, "U88611452_20220101_20221016.csv"))
	id := jobs[0].ID
	base := srv.URL + "/api/accounts/U88611452/instruments"

	code, body := getCode(t, base+"?limit=250")
	if code != 200 {
		t.Fatalf("code %d %.100s", code, body)
	}
	var v struct {
		Rows     []json.RawMessage `json:"rows"`
		Total    int               `json:"total"`
		Matched  int               `json:"matched"`
		AllTotal int               `json:"all_total"`
		Counts   []struct {
			Instrument string `json:"instrument"`
			Count      int    `json:"count"`
		} `json:"counts"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	if v.Total == 0 || v.Matched != v.Total || len(v.Rows) != v.Total || v.AllTotal != v.Total {
		t.Fatalf("total %d matched %d len %d all_total %d", v.Total, v.Matched, len(v.Rows), v.AllTotal)
	}
	var first struct{ Symbol, Instrument string }
	if err := json.Unmarshal(v.Rows[0], &first); err != nil {
		t.Fatal(err)
	}
	if first.Symbol == "" || first.Instrument == "Cash" {
		t.Errorf("first row %+v", first)
	}

	// filter + paging compose server-side
	code, qb := getCode(t, base+"?q=symbol%3A%22"+first.Symbol+"%22&limit=10")
	if code != 200 || !strings.Contains(qb, `"matched":1`) || !strings.Contains(qb, `"total":`) {
		t.Errorf("filter %d %.100s", code, qb)
	}
	if v.Total > 1 {
		code, pb := getCode(t, base+"?offset=1&limit=1")
		var pv struct {
			Rows  []json.RawMessage `json:"rows"`
			Total int               `json:"total"`
		}
		json.Unmarshal([]byte(pb), &pv)
		if code != 200 || len(pv.Rows) != 1 || pv.Total != v.Total {
			t.Errorf("page %d len %d total %d", code, len(pv.Rows), pv.Total)
		}
	}

	// filter-menu values
	code, vb := getCode(t, base+"/values?col=symbol&q="+first.Symbol)
	if code != 200 || !strings.Contains(vb, `"values"`) || !strings.Contains(vb, `"distinct"`) {
		t.Errorf("values %d %.100s", code, vb)
	}

	// job surface mirrors the roster
	code, jb := getCode(t, srv.URL+"/api/jobs/"+itoa(id)+"/instruments?limit=5")
	if code != 200 || !strings.Contains(jb, `"total"`) {
		t.Errorf("job surface %d %.100s", code, jb)
	}
	code, jv := getCode(t, srv.URL+"/api/jobs/"+itoa(id)+"/instruments/values?col=symbol")
	if code != 200 || !strings.Contains(jv, `"values"`) {
		t.Errorf("job values %d %.100s", code, jv)
	}

	for _, bad := range []struct {
		url  string
		code int
	}{
		{base + "?dir=sideways", 400},
		{base + "?limit=x", 400},
		{base + "/values", 400},
		{base + "/values?col=account", 400},
		{srv.URL + "/api/jobs/nope/instruments", 400},
	} {
		if c, b := getCode(t, bad.url); c != bad.code || !strings.Contains(b, `"err"`) {
			t.Errorf("%s -> %d %.60s", bad.url, c, b)
		}
	}
}
