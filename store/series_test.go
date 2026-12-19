package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

func seriesRows(t *testing.T, s *Store, jobID int64, target string) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT rec FROM series WHERE job_id=? AND
	  target=?`, jobID, target)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var r string
		rows.Scan(&r)
		out = append(out, r)
	}
	return out
}

func count(t *testing.T, s *Store, jobID int64) int {
	t.Helper()
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM series WHERE job_id=?`,
		jobID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// datedCount is the independent mirror walk: plain unmarshal, counts only —
// no values are read back out, so exact decimals are not at stake here.
func datedCount(t *testing.T, report []byte, cfg seriesCfg) int {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(report, &m); err != nil {
		t.Fatal(err)
	}
	topFreq, _ := m["frequency"].(string)
	arr, _ := m[cfg.array].([]any)
	n := 0
	for _, e := range arr {
		o, _ := e.(map[string]any)
		from, _ := o[cfg.from].(string)
		to, _ := o[cfg.to].(string)
		if from == "" || to == "" || from == "????" || to == "????" {
			continue // matches the walker's skip policy (???? = undated)
		}
		if cfg.freq == "rec" {
			if g, _ := o["frequency"].(string); g == "" {
				continue
			}
		}
		if cfg.freq == "top" && topFreq == "" {
			continue
		}
		if cfg.dim != "" {
			if d, _ := o[cfg.dim].(string); d == "" {
				continue // unkeyable row: matches the walker's skip policy
			}
		}
		n++
	}
	return n
}

func TestSeriesSnapshotsMatchReport(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		parse.Targets, nil, "")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	view, err := s.View(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	total := snapMirror(t, s, job.ID, view)
	if total == 0 {
		t.Fatal("fixture produced no dated records")
	}
	// at least one long decimal survived exactly (float would rewrite it)
	nav := strings.Join(seriesRows(t, s, job.ID, "nav-series"), "\n")
	if !strings.Contains(nav, ".") {
		t.Error("nav-series rec lost its decimal point")
	}
}

// snapMirror checks every chartable target of a stored job: stored row
// count equals an independent mirror walk of the report, and every stored
// rec appears verbatim in the stored report text (no float round-trip).
func snapMirror(t *testing.T, s *Store, jobID int64, view map[string]json.RawMessage) int {
	t.Helper()
	total := 0
	for _, cfg := range seriesTargets {
		total += snapMirrorTarget(t, s, jobID, view, cfg)
	}
	return total
}

func snapMirrorTarget(t *testing.T, s *Store, jobID int64,
	view map[string]json.RawMessage, cfg seriesCfg) int {
	t.Helper()
	recs := seriesRows(t, s, jobID, cfg.target)
	if want := datedCount(t, view[cfg.target], cfg); len(recs) != want {
		t.Errorf("%s: %d rows, mirror walk %d", cfg.target, len(recs), want)
	}
	for _, r := range recs {
		if !strings.Contains(string(view[cfg.target]), r) {
			t.Errorf("%s record not verbatim: %s", cfg.target, r[:min(len(r), 80)])
		}
	}
	return len(recs)
}

func TestSeriesReimportAndDelete(t *testing.T) {
	s := open(t)
	files := fixture(t, "U88611452_20220101_20221016.csv")
	j1, err := s.Import(files, parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	n := count(t, s, j1.ID)
	j2, err := s.Import(files, parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if count(t, s, j2.ID) != n {
		t.Errorf("reimport snapshot differs")
	}
	if err := s.DeleteJob(j1.ID); err != nil {
		t.Fatal(err)
	}
	if count(t, s, j1.ID) != 0 {
		t.Error("DeleteJob left series rows")
	}
	if count(t, s, j2.ID) != n {
		t.Error("DeleteJob touched the other job's series")
	}
}

func TestSeriesFromFlexImport(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "flex_sample.xml"), parse.Targets, nil, "all")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	// The synthetic flex fixture is a spanning book: its stamped income
	// rows land in the member's space plus an attributed copy in the
	// session space (dim = member id) — P2 routing, not a duplicate.
	rows, err := s.db.Query(`SELECT account, dim, frequency FROM series
	  WHERE job_id=? AND target='income' ORDER BY account, dim`, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var a, d, f string
		if err := rows.Scan(&a, &d, &f); err != nil {
			t.Fatal(err)
		}
		if f != "annual" {
			t.Errorf("frequency %q", f)
		}
		got = append(got, a+"|"+d)
	}
	if len(got) != 2 || got[0] != "AAA0000001|" || got[1] != "all|AAA0000001" {
		t.Fatalf("income routing %v", got)
	}
}

// Two allocation-series records share one period and must coexist (PK
// carries dim); single-series legacy targets keep dim=” and stay a
// straight upsert.
func TestSeriesDimCoexistence(t *testing.T) {
	s := open(t)
	cfg := seriesCfg{target: "allocation-series", array: "records",
		from: "period_from", to: "period_to", freq: "rec", dim: "dim"}
	raw := []byte(`{"records":[
	 {"dim":"asset_class","frequency":"monthly","period_from":"2025-01-01",
	  "period_to":"2025-01-31","weight":1},
	 {"dim":"instrument","frequency":"monthly","period_from":"2025-01-01",
	  "period_to":"2025-01-31","weight":2}]}`)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshotArray(tx, 1, "all", cfg, raw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var dims []string
	rows, err := s.db.Query(`SELECT dim FROM series WHERE target=
	  'allocation-series' ORDER BY dim`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		rows.Scan(&d)
		dims = append(dims, d)
	}
	if len(dims) != 2 || dims[0] != "asset_class" || dims[1] != "instrument" {
		t.Fatalf("dims %v", dims)
	}
	used, pts, err := s.Series("all", "allocation-series")
	if err != nil || used != "all" || len(pts) != 2 ||
		pts[0].Dim != "asset_class" || pts[0].Frequency != "monthly" {
		t.Errorf("Series %s %+v %v", used, pts, err)
	}
}

// v0.6.0 NAV carrier: portfolio point records carry "frequency" in-record,
// so daily and monthly points for one job coexist under the PK and the
// exact closing_nav decimal survives verbatim.
func TestSeriesNavPointFrequencies(t *testing.T) {
	s := open(t)
	cfg := seriesCfg{target: "nav-series", array: "records",
		from: "period_from", to: "period_to", freq: "rec", dim: ""}
	raw := []byte(`{"records":[
	 {"period_from":"2026-01-19","period_to":"2026-01-19","frequency":"daily","closing_nav":1000200,"flows_net":0,"identity_exact":true},
	 {"period_from":"2026-02-01","period_to":"2026-02-28","frequency":"monthly","closing_nav":1000300.45,"flows_net":50,"identity_exact":false}]}`)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshotArray(tx, 1, "all", cfg, raw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var freqs []string
	rows, err := s.db.Query(`SELECT frequency FROM series WHERE target=
	  'nav-series' ORDER BY frequency`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var f string
		rows.Scan(&f)
		freqs = append(freqs, f)
	}
	if len(freqs) != 2 || freqs[0] != "daily" || freqs[1] != "monthly" {
		t.Fatalf("freqs %v", freqs)
	}
	recs := strings.Join(seriesRows(t, s, 1, "nav-series"), "\n")
	if !strings.Contains(recs, `"closing_nav":1000300.45`) {
		t.Errorf("closing_nav decimal not verbatim: %s", recs)
	}
}

// The full walker over a real v0.6.0 daily-cadence portfolio report:
// counts mirror the report, recs stay verbatim, nav-series points are
// daily, and allocation-series records no longer carry the nav key.
func TestSeriesPortfolioDailyPoints(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "pa_daily_m1.csv"), parse.Targets, nil, "")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	view, err := s.View(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapMirror(t, s, job.ID, view) == 0 {
		t.Fatal("daily PA fixture produced no dated records")
	}
	rows, err := s.db.Query(`SELECT DISTINCT frequency FROM series WHERE
	  job_id=? AND target='nav-series'`, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var freqs []string
	for rows.Next() {
		var f string
		rows.Scan(&f)
		freqs = append(freqs, f)
	}
	if len(freqs) != 1 || freqs[0] != "daily" {
		t.Fatalf("nav-series frequencies %v", freqs)
	}
	for _, r := range seriesRows(t, s, job.ID, "allocation-series") {
		if strings.Contains(r, `"nav"`) {
			t.Errorf("allocation-series rec still carries nav: %s", r[:min(len(r), 80)])
		}
	}
}

// Instruments history feed (D4): a PA book's holdings records snapshot as
// one dim row per symbol with the literal 'asof' frequency, rec verbatim.
func TestSeriesHoldingsSymbolDim(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "pa_full_m1.csv"), parse.Targets, nil, "")
	if err != nil || job.Status != "done" {
		t.Fatalf("import %v %+v", err, job)
	}
	view, err := s.View(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	// holdings only: pa_full is a spanning PA book, so income's account-
	// stamped same-year rows collapse on the PK — the known open P2 gap,
	// not this target's shape.
	var hcfg seriesCfg
	for _, c := range seriesTargets {
		if c.target == "holdings" {
			hcfg = c
		}
	}
	if snapMirrorTarget(t, s, job.ID, view, hcfg) == 0 {
		t.Fatal("fixture produced no holdings symbol rows")
	}
	rows, err := s.db.Query(`SELECT dim, frequency, period_from, rec FROM
	  series WHERE job_id=? AND target='holdings' ORDER BY dim, period_from`,
		job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var dim, freq, from, rec string
		if err := rows.Scan(&dim, &freq, &from, &rec); err != nil {
			t.Fatal(err)
		}
		if dim == "" || freq != "asof" || from == "" {
			t.Errorf("holdings row %s %s %s", dim, freq, from)
		}
		if !strings.Contains(string(view["holdings"]), rec) {
			t.Errorf("holdings rec not verbatim: %s", rec[:min(len(rec), 80)])
		}
		n++
	}
	if n == 0 {
		t.Fatal("fixture produced no holdings symbol rows")
	}
}

// The weights nested pass: per-symbol rows carry the parent snapshot's
// date as the period and keep the symbol element's decimals verbatim
// (weights vector shape: symbol/category/value_usd/weight).
func TestSeriesWeightsNestedSymbols(t *testing.T) {
	s := open(t)
	raw := []byte(`{"snapshots":[
	 {"date":"2026-09-08","nav":985500,"classes":[],"symbols":[
	  {"symbol":"EURX","category":"Stock","value_usd":5500,"weight":0.005581},
	  {"symbol":"SHORT1","category":"Stock","value_usd":-1200.345,"weight":-0.001218}]},
	 {"date":"2026-09-09","nav":986000,"symbols":[
	  {"symbol":"EURX","category":"Stock","value_usd":5501,"weight":0.005582}]}],"notes":[]}`)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshotWeights(tx, 1, "all", raw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var got []string
	rows, err := s.db.Query(`SELECT dim, frequency, period_from, rec FROM
	  series WHERE target='weights' ORDER BY period_from, dim`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var dim, freq, from, rec string
		if err := rows.Scan(&dim, &freq, &from, &rec); err != nil {
			t.Fatal(err)
		}
		if freq != "asof" {
			t.Errorf("freq %q", freq)
		}
		got = append(got, dim+"@"+from)
		if !strings.Contains(string(raw), rec) {
			t.Errorf("symbol rec not verbatim: %s", rec)
		}
	}
	want := []string{"EURX@2026-09-08", "SHORT1@2026-09-08", "EURX@2026-09-09"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows %v want %v", got, want)
	}
	used, pts, err := s.Series("all", "weights")
	if err != nil || used != "all" || len(pts) != 3 || pts[0].Dim != "EURX" {
		t.Errorf("Series %s %+v %v", used, pts, err)
	}
}

// D5: a series-law mismatch wipes the snapshot cache and every job is
// re-listed once (staleSQL's no-rows clause); the refill converges and a
// second listing is empty.
func TestSeriesLawWipeAndRefill(t *testing.T) {
	s := open(t)
	files := fixture(t, "pa_full_m1.csv")
	if _, err := s.Import(files, parse.Targets, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		parse.Targets, nil, ""); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM series`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("premise: series rows %d err %v", n, err)
	}
	if _, err := s.db.Exec(`UPDATE settings SET value='bogus' WHERE key='series_law'`); err != nil {
		t.Fatal(err)
	}
	if err := s.syncSeriesLaw(); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM series`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("wipe left %d rows err %v", n, err)
	}
	ids, err := s.staleJobIDs()
	if err != nil || len(ids) != 2 {
		t.Fatalf("wiped jobs listed %v err %v", ids, err)
	}
	if err := s.BackfillLibrary(); err != nil {
		t.Fatal(err)
	}
	var n2 int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM series`).Scan(&n2); err != nil || n2 == 0 {
		t.Fatalf("refill rows %d err %v", n2, err)
	}
	var v string
	s.db.QueryRow(`SELECT value FROM settings WHERE key='series_law'`).Scan(&v)
	if v != seriesLawVersion {
		t.Errorf("law hash not restamped: %s", v)
	}
	if ids, err := s.staleJobIDs(); err != nil || len(ids) != 0 {
		t.Fatalf("second listing %v err %v", ids, err)
	}
}

// Read law: a flex row beats an upload row on the same key regardless of
// recency (ChangeInNAV's dollar P&L must survive a later PA upload);
// within one provenance class the newest job still wins.
func TestSeriesFlexBeatsUpload(t *testing.T) {
	s := open(t)
	cfg := seriesCfg{target: "nav-series", array: "records",
		from: "period_from", to: "period_to", freq: "rec", dim: ""}
	rec := func(v string) []byte {
		return []byte(`{"records":[{"period_from":"2026-12-04","period_to":"2026-12-04",` +
			`"frequency":"daily","closing_nav":` + v + `}]}`)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range []string{"1.11", "2.22", "3.33", "4.44"} { // j1 flex, j2 up, j3 flex, j4 up
		if err := snapshotArray(tx, int64(i+1), "AAA0000001", cfg, rec(v)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, j := range []int{1, 3} {
		if _, err := s.db.Exec(`INSERT INTO flex_pulls(config_id, at, outcome, sha256, job_id)
		  VALUES(1,'2026-12-04','done','sha',?)`, j); err != nil {
			t.Fatal(err)
		}
	}
	_, pts, err := s.Series("AAA0000001", "nav-series")
	if err != nil || len(pts) != 1 {
		t.Fatalf("points %+v err %v", pts, err)
	}
	if !strings.Contains(string(pts[0].Rec), "3.33") {
		t.Errorf("winner %s, want newest flex (3.33)", pts[0].Rec)
	}
}

// P2 law: an account-stamped record routes to its own space and also lands
// in the session space as an attributed copy (dim = member id) while the
// dim column is free. Unstamped rows keep the old single write; a numeric
// junk token passes the gate check and stays unstamped; weights' parent
// stamp routes rows to the member but writes no attributed copy (symbol
// holds the dim).
func TestSeriesAccountRoutingAttributed(t *testing.T) {
	s := open(t)
	cfg := seriesCfg{target: "nav-series", array: "records",
		from: "period_from", to: "period_to", freq: "rec", dim: ""}
	raw := []byte(`{"records":[
	 {"account":"AAA0000001","period_from":"2026-12-14","period_to":"2026-12-14","frequency":"daily","closing_nav":100.25,"period_pnl":1.5},
	 {"account":"AAA0000002","period_from":"2026-12-14","period_to":"2026-12-14","frequency":"daily","closing_nav":200.5,"period_pnl":-2.5},
	 {"account":"AAA0000001","period_from":"2026-12-14","period_to":"2026-12-14","frequency":"daily","closing_nav":-0.3},
	 {"account":"-0.3","period_from":"2026-12-14","period_to":"2026-12-14","frequency":"daily","closing_nav":7}]}`)
	wraw := []byte(`{"snapshots":[{"account":"AAA0000002","date":"2026-12-14",
	 "symbols":[{"symbol":"ACME","value_usd":10.125,"weight":0.1}]}],"notes":[]}`)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshotArray(tx, 1, "all", cfg, raw); err != nil {
		t.Fatal(err)
	}
	if err := snapshotWeights(tx, 1, "all", wraw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// row 3 (AAA0000001 same period) replaces row 1 in both spaces;
	// the junk-token record stays unstamped in the session space.
	var got []string
	rows, err := s.db.Query(`SELECT account, target, dim, rec FROM series
	  ORDER BY account, target, dim`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a, tg, d, rec string
		if err := rows.Scan(&a, &tg, &d, &rec); err != nil {
			t.Fatal(err)
		}
		got = append(got, a+"|"+tg+"|"+d)
		switch {
		case a == "AAA0000001":
			if !strings.Contains(rec, `"closing_nav":-0.3`) {
				t.Errorf("own-space row not last-wins verbatim: %s", rec)
			}
		case a == "AAA0000002" && tg == "weights":
			if !strings.Contains(rec, `"value_usd":10.125`) {
				t.Errorf("weights rec not verbatim: %s", rec)
			}
		}
	}
	want := []string{
		"AAA0000001|nav-series|",
		"AAA0000002|nav-series|",
		"AAA0000002|weights|ACME",
		"all|nav-series|",
		"all|nav-series|AAA0000001",
		"all|nav-series|AAA0000002",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows %v want %v", got, want)
	}
	// reads: the member sees its own row only; 'all' shows entity-level +
	// attributed member rows.
	used, pts, err := s.Series("AAA0000001", "nav-series")
	if err != nil || used != "AAA0000001" || len(pts) != 1 || pts[0].Dim != "" {
		t.Errorf("member read %s %+v %v", used, pts, err)
	}
	used, pts, err = s.Series("all", "nav-series")
	if err != nil || used != "all" || len(pts) != 3 {
		t.Errorf("all read %s %+v %v", used, pts, err)
	}
	// weights has no attributed copy: the member row exists, 'all' falls
	// back for the weights target (no own rows).
	used, pts, err = s.Series("AAA0000002", "weights")
	if err != nil || used != "AAA0000002" || len(pts) != 1 || pts[0].Dim != "ACME" {
		t.Errorf("weights member read %s %+v %v", used, pts, err)
	}
}
