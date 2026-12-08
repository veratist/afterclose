package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/heshiming/tapehouse/parse"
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
	total := 0
	for _, cfg := range seriesTargets {
		recs := seriesRows(t, s, job.ID, cfg.target)
		if want := datedCount(t, view[cfg.target], cfg); len(recs) != want {
			t.Errorf("%s: %d rows, mirror walk %d", cfg.target, len(recs), want)
		}
		total += len(recs)
		// Byte-identity (D6): every stored record must appear verbatim in
		// the stored report text — no float round-trip, no re-slicing.
		for _, r := range recs {
			if !strings.Contains(string(view[cfg.target]), r) {
				t.Errorf("%s record not verbatim: %s", cfg.target, r[:min(len(r), 80)])
			}
		}
	}
	if total == 0 {
		t.Fatal("fixture produced no dated records")
	}
	// at least one long decimal survived exactly (float would rewrite it)
	nav := strings.Join(seriesRows(t, s, job.ID, "nav-series"), "\n")
	if !strings.Contains(nav, ".") {
		t.Error("nav-series rec lost its decimal point")
	}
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
	// The synthetic flex fixture carries one dated income row; every pull
	// of a real daily report would likewise add its records.
	rows := seriesRows(t, s, job.ID, "income")
	if len(rows) != 1 || !strings.Contains(rows[0], `"year"`) {
		t.Fatalf("flex income series %+v", rows)
	}
	var freq string
	if err := s.db.QueryRow(`SELECT frequency FROM series WHERE job_id=? AND
	  target='income'`, job.ID).Scan(&freq); err != nil || freq != "annual" {
		t.Errorf("frequency %q err %v", freq, err)
	}
}

// Two allocation-series records share one period and must coexist (PK
// carries dim); single-series legacy targets keep dim='' and stay a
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
