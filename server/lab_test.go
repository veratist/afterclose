package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/lab"
)

func postLab(t *testing.T, u, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(u, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func rawStringOrNum(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if strings.HasPrefix(s, `"`) {
		var v string
		if err := json.Unmarshal(raw, &v); err == nil {
			return v
		}
	}
	return s
}

func TestLabQueryBaselineAndRules(t *testing.T) {
	srv := newTest(t)
	jobs := importJobs(t, srv, "", fixture(t, "U63921102_202208_202208.csv"))
	if len(jobs) != 1 || jobs[0].Status != "done" {
		t.Fatalf("jobs %+v", jobs)
	}
	acct := jobs[0].AccountID
	queryURL := srv.URL + "/api/accounts/" + acct + "/lab/query"

	// Baseline sum equals the statementkit trades aggregate's realized total.
	code, body := getCode(t, srv.URL+"/api/jobs/"+itoa(jobs[0].ID)+"/report/trades")
	if code != 200 {
		t.Fatalf("report %d %.100s", code, body)
	}
	var rep struct {
		RealizedPnl struct {
			Total json.RawMessage `json:"total"`
		} `json:"realized_pnl"`
	}
	if err := json.Unmarshal([]byte(body), &rep); err != nil {
		t.Fatal(err)
	}
	wantTotal := rawStringOrNum(rep.RealizedPnl.Total)
	if wantTotal == "" || wantTotal == "null" {
		t.Fatalf("report realized total missing in %.200s", body)
	}

	code, body = postLab(t, queryURL,
		`{"scope":{},"capital":"250000.125"}`)
	if code != 200 {
		t.Fatalf("query %d %.200s", code, body)
	}
	var ans struct {
		Answerable bool     `json:"answerable"`
		Missing    []string `json:"missing"`
		Scope      struct {
			Account string `json:"account"`
		} `json:"scope"`
		Coverage struct {
			Snapshot struct {
				RawRows int `json:"raw_rows"`
			} `json:"snapshot"`
		} `json:"coverage"`
		Baseline struct {
			Summary struct {
				Trades   int             `json:"trades"`
				Realized json.RawMessage `json:"realized"`
			} `json:"summary"`
			Equity struct {
				CapitalBase struct {
					Value  json.RawMessage `json:"value"`
					Source string          `json:"source"`
				} `json:"capital_base"`
			} `json:"equity"`
		} `json:"baseline"`
	}
	if err := json.Unmarshal([]byte(body), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Scope.Account != acct || !ans.Answerable || ans.Baseline.Summary.Trades == 0 {
		t.Fatalf("answer shape %+v", ans)
	}
	gotTotal := rawStringOrNum(ans.Baseline.Summary.Realized)
	if gotTotal != wantTotal {
		t.Errorf("realized %s != report %s", gotTotal, wantTotal)
	}
	// Explicit capital literal reaches the reply verbatim, unquoted.
	if !strings.Contains(body, `"value":250000.125`) ||
		!strings.Contains(body, `"source":"capital"`) {
		t.Errorf("capital literal not exact: %.300s", body)
	}
	if ans.Coverage.Snapshot.RawRows == 0 {
		t.Errorf("snapshot counters missing")
	}

	// Entry-cutoff rule changes realized by exact delta.
	code, rbody := postLab(t, queryURL, `{
		"scope":{"from":"2018-08-02","to":"2018-08-31"},
		"rules":[{"op":"drop_episode","where":[
			{"field":"entry_min","lt":570}]}]}`)
	if code != 200 {
		t.Fatalf("rule query %d %.200s", code, rbody)
	}
	var ra struct {
		Baseline struct {
			Summary struct {
				Realized lab.Dec `json:"realized"`
			} `json:"summary"`
		} `json:"baseline"`
		Counterfactual struct {
			Summary struct {
				Realized lab.Dec `json:"realized"`
			} `json:"summary"`
		} `json:"counterfactual"`
		Delta struct {
			Realized lab.Dec `json:"realized"`
		} `json:"delta"`
		Affected struct {
			TradesDropped int     `json:"trades_dropped"`
			RealizedDrop  lab.Dec `json:"realized_dropped"`
		} `json:"affected"`
	}
	if err := json.Unmarshal([]byte(rbody), &ra); err != nil {
		t.Fatal(err)
	}
	if ok := func() bool {
		x := ra.Baseline.Summary.Realized.Add(ra.Delta.Realized)
		return x.Cmp(ra.Counterfactual.Summary.Realized) == 0
	}(); !ok {
		t.Errorf("delta realized does not reconcile: base+delta vs cf")
	}
	if ra.Affected.TradesDropped == 0 {
		t.Errorf("expected dropped episodes")
	}

	// Order-type rule is unanswerable on the CSV fixture (blank order_type).
	code, abody := postLab(t, queryURL, `{
		"rules":[{"op":"drop_episode","where":[
			{"field":"entry_order_types","includes":"market"}]}]}`)
	if code != 200 {
		t.Fatalf("order-type query %d %.200s", code, abody)
	}
	var oa struct {
		Answerable bool     `json:"answerable"`
		Missing    []string `json:"missing"`
	}
	json.Unmarshal([]byte(abody), &oa)
	if oa.Answerable || len(oa.Missing) == 0 || oa.Missing[0] != "order_type" {
		t.Errorf("expected answerable:false missing order_type, got %+v", oa)
	}
}

func TestLabAllUnionAndErrors(t *testing.T) {
	srv := newTest(t)
	importJobs(t, srv, "",
		fixture(t, "U63921102_202208_202208.csv"),
		fixture(t, "U88611452_20220101_20221016.csv"))

	tradesOf := func(acct string) int {
		code, body := postLab(t,
			srv.URL+"/api/accounts/"+acct+"/lab/query", `{}`)
		if code != 200 {
			t.Fatalf("%s query %d %.120s", acct, code, body)
		}
		var v struct {
			Baseline struct {
				Summary struct {
					Trades int `json:"trades"`
				} `json:"summary"`
			} `json:"baseline"`
		}
		json.Unmarshal([]byte(body), &v)
		return v.Baseline.Summary.Trades
	}
	a := tradesOf("U63921102")
	b := tradesOf("U88611452")
	all := tradesOf("all")
	if a == 0 || b == 0 || all != a+b {
		t.Errorf("union all=%d want %d+%d", all, a, b)
	}

	// Error shapes: JSON {"err":...} with 400 / 404 / 405.
	queryURL := srv.URL + "/api/accounts/U63921102/lab/query"
	bad := []struct {
		url, body string
		code      int
	}{
		{queryURL, `{"scope":{"bogus":1}}`, 400},
		{queryURL, `{"rules":[{"op":"drop_fill","where":[]}]}`, 400},
		{queryURL, `{"rules":[{"op":"drop_episode","where":` +
			`[{"field":"nope","op":"eq","value":1}]}]}`, 400},
		{queryURL, `{"scope":{"from":"2026-13-99"}}`, 400},
		{queryURL, `{"scope":{"from":"2026-02-02","to":"2026-01-01"}}`, 400},
		{srv.URL + "/api/accounts/nope/lab/facets", "", 404},
		{srv.URL + "/api/accounts/nope/lab/sweeps", "", 404},
		{srv.URL + "/api/accounts/nope/lab/episodes", "", 404},
		{srv.URL + "/api/accounts/U63921102/lab/facets?from=bad", "", 400},
		{srv.URL + "/api/accounts/U63921102/lab/sweeps?min_n=x", "", 400},
		{srv.URL + "/api/accounts/U63921102/lab/episodes?offset=-1", "", 400},
		{srv.URL + "/api/accounts/U63921102/lab/episodes?limit=x", "", 400},
	}
	for _, c := range bad {
		code, body := postLab(t, c.url, c.body)
		if c.body == "" {
			code, body = getCode(t, c.url)
		}
		if code != c.code || !strings.Contains(body, `"err"`) {
			t.Errorf("%s -> %d %.120s (want %d err)", c.url, code, body, c.code)
		}
	}
	if code, body := getCode(t, queryURL); code != 405 ||
		!strings.Contains(body, `"err"`) {
		t.Errorf("GET query -> %d %.80s", code, body)
	}
	resp, err := http.Post(srv.URL+"/api/accounts/U63921102/lab/facets",
		"application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	pb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 405 || !strings.Contains(string(pb), `"err"`) {
		t.Errorf("POST facets -> %d %.80s", resp.StatusCode, pb)
	}
}

func TestLabFacetsAndEpisodes(t *testing.T) {
	srv := newTest(t)
	importJobs(t, srv, "", fixture(t, "U63921102_202208_202208.csv"))
	base := srv.URL + "/api/accounts/U63921102/lab"

	code, body := getCode(t, base+"/facets")
	if code != 200 {
		t.Fatalf("facets %d %.200s", code, body)
	}
	var f struct {
		DateRange struct {
			First string `json:"first"`
			Last  string `json:"last"`
			Fills int    `json:"fills"`
		} `json:"date_range"`
		Instruments []struct {
			Symbol        string `json:"symbol"`
			AssetCategory string `json:"asset_category"`
			Exchange      string `json:"exchange"`
			Fills         int    `json:"fills"`
		} `json:"instruments"`
		AssetClasses []string `json:"asset_classes"`
		Dimensions   map[string][]struct {
			Value  string `json:"value"`
			Trades int    `json:"trades"`
		} `json:"dimensions"`
		Fields map[string]struct {
			Known int `json:"known"`
			Total int `json:"total"`
		} `json:"fields"`
		CapitalDefault struct {
			Value  *lab.Dec `json:"value"`
			Source string   `json:"source"`
			AsOf   string   `json:"as_of"`
		} `json:"capital_default"`
		Coverage struct {
			FillsTotal int `json:"fills_total"`
			Snapshot   struct {
				RawRows int `json:"raw_rows"`
			} `json:"snapshot"`
		} `json:"coverage"`
	}
	if err := json.Unmarshal([]byte(body), &f); err != nil {
		t.Fatal(err)
	}
	if f.DateRange.Fills == 0 || f.DateRange.First == "" ||
		f.DateRange.Last == "" || len(f.Instruments) == 0 {
		t.Errorf("facets date/instruments %+v", f)
	}
	sumFills := 0
	for _, in := range f.Instruments {
		sumFills += in.Fills
		if in.Symbol == "" || in.AssetCategory == "" {
			t.Errorf("instrument row %+v", in)
		}
	}
	if sumFills == 0 || len(f.AssetClasses) == 0 {
		t.Errorf("instrument fills %d classes %v", sumFills, f.AssetClasses)
	}
	if len(f.Fields) != 6 {
		t.Errorf("fields %+v", f.Fields)
	}
	if f.Fields["underlying"].Total != f.Coverage.FillsTotal {
		t.Errorf("underlying coverage %+v", f.Fields["underlying"])
	}
	ot := f.Fields["order_type"]
	if ot.Total == 0 || ot.Known != 0 {
		t.Errorf("CSV order_type coverage %+v", ot)
	}
	if len(f.Dimensions) != len(lab.DimensionNames()) {
		t.Errorf("dimensions %d", len(f.Dimensions))
	}
	if f.CapitalDefault.Source != "nav" && f.CapitalDefault.Source != "none" {
		t.Errorf("capital default %+v", f.CapitalDefault)
	}
	if f.Coverage.FillsTotal == 0 || f.Coverage.Snapshot.RawRows == 0 {
		t.Errorf("coverage %+v", f.Coverage)
	}

	// Episodes paging: total = window episodes, matched after instrument
	// filter, rows page, limit capped at 250.
	code, body = getCode(t, base+"/episodes?limit=2")
	if code != 200 {
		t.Fatalf("episodes %d %.200s", code, body)
	}
	var ep struct {
		Rows    []map[string]json.RawMessage `json:"rows"`
		Total   int                          `json:"total"`
		Matched int                          `json:"matched"`
	}
	if err := json.Unmarshal([]byte(body), &ep); err != nil {
		t.Fatal(err)
	}
	if ep.Total == 0 || ep.Total != ep.Matched || len(ep.Rows) != 2 {
		t.Fatalf("episodes total=%d matched=%d rows=%d",
			ep.Total, ep.Matched, len(ep.Rows))
	}
	// Money literals stay raw JSON numbers, never float-quoted strings.
	for _, k := range []string{"realized", "entry_notional"} {
		lit := strings.TrimSpace(string(ep.Rows[0][k]))
		if strings.HasPrefix(lit, `"`) || lit == "" {
			t.Errorf("%s not a raw literal: %s", k, lit)
		}
	}
	code, body2 := getCode(t, base+"/episodes?offset=1&limit=1")
	var ep2 struct {
		Rows    []map[string]json.RawMessage `json:"rows"`
		Total   int                          `json:"total"`
		Matched int                          `json:"matched"`
	}
	if err := json.Unmarshal([]byte(body2), &ep2); err != nil || code != 200 {
		t.Fatalf("page2 %d %v", code, err)
	}
	if len(ep2.Rows) != 1 || ep2.Total != ep.Total {
		t.Errorf("page2 rows=%d total=%d", len(ep2.Rows), ep2.Total)
	}
	if string(ep2.Rows[0]["entry_ts"]) == string(ep.Rows[0]["entry_ts"]) &&
		string(ep2.Rows[0]["symbol"]) == string(ep.Rows[0]["symbol"]) {
		// same ts could legitimately collide; entry_notional differentiates
		if string(ep2.Rows[0]["entry_notional"]) ==
			string(ep.Rows[0]["entry_notional"]) {
			t.Errorf("offset did not advance")
		}
	}
	sym := rawStringOrNum(ep.Rows[0]["symbol"])
	code, fbody := getCode(t, base+"/episodes?instrument="+url.QueryEscape(sym)+"&limit=250")
	var fe struct {
		Rows    []json.RawMessage `json:"rows"`
		Total   int               `json:"total"`
		Matched int               `json:"matched"`
	}
	if err := json.Unmarshal([]byte(fbody), &fe); err != nil || code != 200 {
		t.Fatalf("filtered %d %v", code, err)
	}
	if fe.Matched == 0 || fe.Matched > fe.Total || len(fe.Rows) > 250 {
		t.Errorf("filtered matched=%d total=%d rows=%d",
			fe.Matched, fe.Total, len(fe.Rows))
	}
	code, cbody := getCode(t, base+"/episodes?limit=999")
	var ce struct {
		Rows []json.RawMessage `json:"rows"`
	}
	json.Unmarshal([]byte(cbody), &ce)
	if code != 200 || len(ce.Rows) > 250 {
		t.Errorf("limit clamp code=%d rows=%d", code, len(ce.Rows))
	}
	// Sweeps endpoint envelope.
	code, sbody := getCode(t, base+"/sweeps?min_n=2")
	if code != 200 {
		t.Fatalf("sweeps %d %.200s", code, sbody)
	}
	var sw struct {
		Scope struct {
			Account string `json:"account"`
		} `json:"scope"`
		MinN int `json:"min_n"`
		Rows []struct {
			Dim    string `json:"dim"`
			Value  string `json:"value"`
			Trades int    `json:"trades"`
		} `json:"rows"`
		Fragility struct {
			Total lab.Dec `json:"total"`
			Rows  []struct {
				N int `json:"n"`
			} `json:"rows"`
		} `json:"fragility"`
	}
	if err := json.Unmarshal([]byte(sbody), &sw); err != nil {
		t.Fatal(err)
	}
	if sw.Scope.Account != "U63921102" || sw.MinN != 2 ||
		len(sw.Fragility.Rows) != 3 || sw.Fragility.Total.Text() == "" {
		t.Errorf("sweep envelope %+v", sw)
	}
}
