package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/heshiming/afterclose/parse"
)

func fixture(t *testing.T, names ...string) []File {
	t.Helper()
	var out []File
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join("..", "testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, File{Name: n, Data: b})
	}
	return out
}

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestImportAnnual(t *testing.T) {
	s := open(t)
	files := fixture(t, "U88611452_20220101_20221016.csv")
	job, err := s.Import(files, parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job status %s err %s", job.Status, job.Err)
	}
	if job.AccountID != "U88611452" {
		t.Errorf("account %q", job.AccountID)
	}
	accts, _ := s.Accounts()
	// Report meta names the statement account and its declared member
	// (U88611452-P) — both are parsed, so both are registered.
	if len(accts) != 2 || accts[0] != "U88611452" || accts[1] != "U88611452-P" {
		t.Errorf("accounts %v", accts)
	}
	view, err := s.View(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view) != len(parse.Targets) {
		t.Errorf("got %d target reports, want %d", len(view), len(parse.Targets))
	}
	q, err := s.Report(job.ID, "quality")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(q), "close_identity_rate") {
		t.Error("quality report missing checks")
	}
	// exact decimals survive verbatim: nav record carries a numeric literal
	nav, _ := s.Report(job.ID, "nav-series")
	if !strings.Contains(string(nav), "closing_nav") {
		t.Error("nav report missing closing_nav")
	}
	fs, _ := s.Files(job.ID)
	if len(fs) != 1 || fs[0].Kind != "range" {
		t.Errorf("files %+v", fs)
	}
}

func TestImportMonthlyFamily(t *testing.T) {
	s := open(t)
	files := fixture(t,
		"U63921102_202207_202207.csv", "U63921102_202208_202208.csv",
		"U63921102_202209_202209.csv")
	job, err := s.Import(files, parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job status %s err %s", job.Status, job.Err)
	}
	fs, _ := s.Files(job.ID)
	for _, f := range fs {
		if f.Kind != "monthly" {
			t.Errorf("%s kind %s", f.Name, f.Kind)
		}
	}
	nav, _ := s.Report(job.ID, "nav-series")
	var rec struct {
		Records []json.RawMessage `json:"records"`
	}
	json.Unmarshal(nav, &rec)
	if len(rec.Records) != 3 {
		t.Errorf("nav records %d, want 3 monthly blocks", len(rec.Records))
	}
	per, _ := s.Periods()
	if per["monthly"] != 3 {
		t.Errorf("periods %v", per)
	}
}

func TestImportDailyAndKnobs(t *testing.T) {
	s := open(t)
	files := fixture(t, "U63921102_20220803.csv", "U63921102_20220804.csv")
	targets := []string{"nav-series", "quality", "risk-ratios?rf=0.04",
		"tail-risk?rf=0.04&alpha=0.95&horizon=10"}
	job, err := s.Import(files, targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job status %s err %s", job.Status, job.Err)
	}
	fs, _ := s.Files(job.ID)
	if fs[0].Kind != "daily" {
		t.Errorf("kind %s", fs[0].Kind)
	}
	rr, err := s.Report(job.ID, "risk-ratios")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(rr) || !strings.Contains(string(rr), "rf") {
		t.Errorf("risk-ratios report %s", rr)
	}
	// deleting a job removes rows but nothing else
	if err := s.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Report(job.ID, "quality"); err == nil {
		t.Error("report survived delete")
	}
	fs, _ = s.Files(job.ID)
	if len(fs) != 0 {
		t.Error("files survived delete")
	}
}

func TestImportRejectsBadTarget(t *testing.T) {
	s := open(t)
	files := fixture(t, "U63921102_20220803.csv")
	if _, err := s.Import(files, []string{"nav-series; DROP"}, nil, ""); err == nil {
		t.Fatal("want error")
	}
}

func TestImportFlexXML(t *testing.T) {
	s := open(t)
	files := fixture(t, "flex_sample.xml")
	job, err := s.Import(files, parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job status %s err %s", job.Status, job.Err)
	}
	// The auto detector (U-ids, filename/head) sees nothing in this XML,
	// but the report meta names the parsed account, and a successful
	// parse re-stamps the unknown job with it.
	if job.AccountID != "AAA0000001" {
		t.Errorf("account %q, want AAA0000001", job.AccountID)
	}
	if len(job.Accounts) != 1 || job.Accounts[0] != "AAA0000001" {
		t.Errorf("parsed accounts %v", job.Accounts)
	}
	accts, _ := s.Accounts()
	if len(accts) != 1 || accts[0] != "AAA0000001" {
		t.Errorf("accounts table %v", accts)
	}
	fs, _ := s.Files(job.ID)
	if len(fs) != 1 || fs[0].Kind != "unknown" {
		t.Errorf("files %+v", fs)
	}
	tr, err := s.Report(job.ID, "trades")
	if err != nil {
		t.Fatal(err)
	}
	// pinned by statementkit's own flex vector (flex_stream.json)
	if !strings.Contains(string(tr), `"blocks":1`) {
		t.Errorf("trades report %s", tr)
	}
	// malformed XML inside: statementkit's FSM tolerates it (counts bad
	// elements, reports empty) — afterclose stays content-blind and stores
	// the honest empty report rather than rejecting.
	bad := []File{{Name: "broken.xml", Data: []byte("<x not xml")}}
	bj, err := s.Import(bad, []string{"trades"}, nil, "all")
	if err != nil {
		t.Fatal(err)
	}
	if bj.Status != "done" {
		t.Errorf("broken xml job %+v", bj)
	}
	btr, _ := s.Report(bj.ID, "trades")
	if !strings.Contains(string(btr), `"blocks":0`) {
		t.Errorf("broken xml trades %s", btr)
	}
}

func TestImportPortfolioCSV(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "pa_full_m1.csv"), parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job status %s err %s", job.Status, job.Err)
	}
	if job.AccountID != "all" {
		t.Errorf("stamp %q, want all (entity-consolidated)", job.AccountID)
	}
	for _, a := range job.Accounts {
		if a == "-0.3" || a == "1.5" {
			t.Errorf("import reply carries junk account %q", a)
		}
	}
	for _, tgt := range []string{"perf-summary", "account-rollup",
		"return-series", "growth-series", "risk-measures",
		"allocation-series", "holdings", "concentration",
		"window-performance", "perf-attribution"} {
		r, err := s.Report(job.ID, tgt)
		if err != nil || len(r) == 0 {
			t.Errorf("report %s: len %d err %v", tgt, len(r), err)
		}
	}
	rs, _ := s.Report(job.ID, "return-series")
	if !strings.Contains(string(rs), `"frequency":"monthly"`) ||
		!strings.Contains(string(rs), `"records":`) {
		t.Errorf("return-series %s", rs)
	}
	// v0.7.2: the analysis export states the same period-return fact —
	// twr carries monthly stated_series records (ISO-month period echo).
	twr, _ := s.Report(job.ID, "twr")
	if !strings.Contains(string(twr), `"period":"2026-01"`) ||
		!strings.Contains(string(twr), `"source":"stated_series"`) {
		t.Errorf("twr on portfolio file %s", twr)
	}
	var meta, ver string
	if err := s.db.QueryRow(`SELECT meta, sk_version FROM jobs
	  WHERE id=?`, job.ID).Scan(&meta, &ver); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(meta, `"ibkr-portfolio-csv"`) {
		t.Errorf("meta %s lacks ibkr-portfolio-csv", meta)
	}
	if ver != parse.Version() {
		t.Errorf("sk_version %q want %q", ver, parse.Version())
	}
	// Chart cache: the four portfolio timeseries snapshot to 'all';
	// stored rec literals must be byte-present in the report.
	used, pts, err := s.Series("all", "return-series")
	if err != nil || used != "all" || len(pts) == 0 {
		t.Fatalf("return-series %s %d %v", used, len(pts), err)
	}
	rep := getReport(t, s, job.ID, "return-series")
	for _, p := range pts {
		if p.Frequency != "monthly" || !strings.Contains(rep, string(p.Rec)) {
			t.Errorf("return-series point lost: %+v", p)
		}
	}
	_, apts, err := s.Series("all", "allocation-series")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range apts {
		seen[p.PeriodFrom+"|"+p.Dim] = true
	}
	for _, m := range []string{"2026-01-01", "2026-02-01"} {
		if !seen[m+"|asset_class"] || !seen[m+"|instrument"] {
			t.Errorf("month %s missing a dim: %v", m, seen)
		}
	}
	// Format + coverage: the Jobs row names the family, and the files
	// row carries the meta session window (PA names have no period).
	jobs, _ := s.Jobs("")
	var kind, ps, pe string
	if err := s.db.QueryRow(`SELECT kind, period_start, period_end
	  FROM files WHERE job_id=?`, job.ID).Scan(&kind, &ps, &pe); err != nil {
		t.Fatal(err)
	}
	if kind != "range" || ps == "" || pe == "" {
		t.Errorf("files row period %s %s..%s", kind, ps, pe)
	}
	for _, j := range jobs {
		if j.ID == job.ID && j.Format != "portfolio" {
			t.Errorf("format %q, want portfolio", j.Format)
		}
	}
	ajob, err := s.Import(fixture(t, "U63921102_20220803.csv"),
		[]string{"quality"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	jobs, _ = s.Jobs("")
	for _, j := range jobs {
		if j.ID == ajob.ID && j.Format != "csv" {
			t.Errorf("activity format %q, want csv", j.Format)
		}
	}
	// Dropdown hygiene: numeric harvest tokens and the entity name are
	// never account ids — neither registered nor listed on a job row.
	accts, _ := s.Accounts()
	for _, a := range accts {
		if !idRe.MatchString(a) {
			t.Errorf("junk account registered: %q", a)
		}
	}
	for _, j := range jobs {
		for _, a := range j.Accounts {
			if !idRe.MatchString(a) {
				t.Errorf("jobs row carries junk account %q", a)
			}
		}
	}
}

func TestJobMetaAndSource(t *testing.T) {
	s := open(t)
	files := fixture(t, "U63921102_20220803.csv",
		"U88611452_20220101_20221016.csv", "flex_sample.xml")
	job, err := s.Import(files, []string{"quality"}, nil, "all")
	if err != nil {
		t.Fatal(err)
	}
	// The consolidated session keeps its 'all' stamp, but report meta
	// names every account it parsed across formats.
	if job.AccountID != "all" {
		t.Errorf("stamp %q, want all", job.AccountID)
	}
	seen := map[string]bool{}
	for _, a := range job.Accounts {
		seen[a] = true
	}
	for _, a := range []string{"U63921102", "U88611452", "AAA0000001"} {
		if !seen[a] {
			t.Errorf("parsed accounts %v missing %s", job.Accounts, a)
		}
	}
	var meta string
	s.db.QueryRow(`SELECT meta FROM jobs WHERE id=?`, job.ID).Scan(&meta)
	for _, f := range []string{`"ibkr-stmt-csv"`, `"ibkr-flex-xml"`} {
		if !strings.Contains(meta, f) {
			t.Errorf("meta %s lacks %s", meta, f)
		}
	}
	accts, _ := s.Accounts()
	for _, a := range accts {
		if a == "all" || a == "unknown" {
			t.Errorf("junk account %q registered", a)
		}
	}
	jobs, err := s.Jobs("")
	if err != nil {
		t.Fatal(err)
	}
	if jobs[0].Source != "upload" {
		t.Errorf("source %q, want upload", jobs[0].Source)
	}
	// A flex_pulls ledger row is the provenance: the same job reads as flex.
	if _, err := s.db.Exec(`INSERT INTO flex_pulls(config_id, at, outcome,
	  err, sha256, job_id) VALUES(1,'now','ok','','sha',?)`, job.ID); err != nil {
		t.Fatal(err)
	}
	jobs, _ = s.Jobs("")
	if jobs[0].Source != "flex" {
		t.Errorf("source %q, want flex", jobs[0].Source)
	}
	// Deleting the only job unproves every account: the dropdown must
	// not keep entries no job can resolve ("No statements yet").
	if err := s.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	if accts, _ := s.Accounts(); len(accts) != 0 {
		t.Errorf("accounts after delete %v, want empty", accts)
	}
	if cov, _ := s.Coverage(); cov.Accounts != 0 {
		t.Errorf("coverage accounts %d, want 0", cov.Accounts)
	}
}

// waitBackfill blocks until the background re-parse settles (the goroutine
// itself is asserted; the wait replaces per-test polling).
func waitBackfill(s *Store) {
	deadline := time.Now().Add(30 * time.Second)
	for s.Backfill().Running && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
}

func TestBackfillLibrary(t *testing.T) {
	s := open(t)
	// v0.4-era CSV job: report text speaks grain, series cache is empty,
	// no version stamp.
	cjob, err := s.Import(fixture(t, "U63921102_202208_202208.csv"),
		[]string{"nav-series"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET sk_version='' WHERE id=?`,
		cjob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE reports SET
	  report=replace(report, '"frequency":"monthly"', '"grain":"range"')
	  WHERE job_id=?`, cjob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM series WHERE job_id=?`,
		cjob.ID); err != nil {
		t.Fatal(err)
	}
	// v0.4-era flex job whose accounts the row no longer proves.
	fjob, err := s.Import(fixture(t, "flex_sample.xml"),
		[]string{"trades"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET sk_version='',
	  account_id='unknown' WHERE id=?`, fjob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM accounts`); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillLibrary(); err != nil {
		t.Fatal(err)
	}
	rep := getReport(t, s, cjob.ID, "nav-series")
	if !strings.Contains(rep, `"frequency":"monthly"`) ||
		strings.Contains(rep, `"grain"`) {
		t.Errorf("report after backfill %s", rep)
	}
	var freq, dim string
	if err := s.db.QueryRow(`SELECT frequency, dim FROM series
	  WHERE job_id=? AND target='nav-series'`, cjob.ID).
		Scan(&freq, &dim); err != nil || freq != "monthly" || dim != "" {
		t.Errorf("series refill %q %q err %v", freq, dim, err)
	}
	var ver string
	s.db.QueryRow(`SELECT sk_version FROM jobs WHERE id=?`, cjob.ID).
		Scan(&ver)
	if ver != parse.Version() {
		t.Errorf("sk_version %q want %q", ver, parse.Version())
	}
	jobs, _ := s.Jobs("")
	for _, j := range jobs {
		if j.ID == fjob.ID && (j.AccountID != "AAA0000001" ||
			len(j.Accounts) != 1 || j.Accounts[0] != "AAA0000001") {
			t.Errorf("flex re-stamp %+v", j)
		}
	}
	// Second pass: version-matched jobs with cached rows are left alone.
	before := getReport(t, s, cjob.ID, "nav-series")
	if err := s.backfillLibrary(); err != nil {
		t.Fatal(err)
	}
	if getReport(t, s, cjob.ID, "nav-series") != before {
		t.Errorf("second pass rewrote a current job")
	}
	// A done job whose stored targets no longer parse must not lend its
	// accounts to the dropdown: unproven stays hidden (U88611452 is only
	// named by this broken job; the healthy jobs' accounts survive).
	ujob, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		[]string{"trades"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET meta='', targets='["gone"]',
	  sk_version='' WHERE id=?`, ujob.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillLibrary(); err != nil {
		t.Fatal(err)
	}
	accts, _ := s.Accounts()
	for _, a := range accts {
		if a == "U88611452" {
			t.Errorf("unproven account surfaced: %v", accts)
		}
	}
	if len(accts) != 3 {
		t.Errorf("proven accounts %v, want 3", accts)
	}
}

func TestStartBackfill(t *testing.T) {
	s := open(t)
	if st := s.Backfill(); st.Running || st.Total != 0 {
		t.Errorf("fresh store status %+v, want idle", st)
	}
	job, err := s.Import(fixture(t, "U63921102_202208_202208.csv"),
		[]string{"nav-series"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET sk_version='' WHERE id=?`,
		job.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.StartBackfill(); err != nil {
		t.Fatal(err)
	}
	if st := s.Backfill(); !st.Running || st.Total != 1 {
		t.Fatalf("status %+v, want running with total 1", st)
	}
	waitBackfill(s)
	st := s.Backfill()
	if st.Running || st.Done != 1 || st.Failed != 0 ||
		st.Version != parse.Version() {
		t.Fatalf("final status %+v, want done 1", st)
	}
	var ver string
	s.db.QueryRow(`SELECT sk_version FROM jobs WHERE id=?`, job.ID).Scan(&ver)
	if ver != parse.Version() {
		t.Errorf("sk_version %q want %q", ver, parse.Version())
	}
}

func TestBackfillAfterCacheRebuild(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "U63921102_202208_202208.csv"),
		[]string{"nav-series"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.stillStale(job.ID) {
		t.Fatal("fresh job listed stale")
	}
	// Migration-5 pattern: the series cache is rebuilt empty and the law
	// stamp cleared while sk_version stays current — the stale predicate
	// must still see the job and the async backfill must refill it.
	if _, err := s.db.Exec(`DELETE FROM series`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE jobs SET series_law='' WHERE id=?`,
		job.ID); err != nil {
		t.Fatal(err)
	}
	if !s.stillStale(job.ID) {
		t.Fatal("cache rebuild left the job fresh")
	}
	if err := s.StartBackfill(); err != nil {
		t.Fatal(err)
	}
	waitBackfill(s)
	if st := s.Backfill(); st.Running || st.Done != 1 || st.Failed != 0 {
		t.Fatalf("refill status %+v, want done 1", st)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM series WHERE job_id=?`, job.ID).Scan(&n)
	if n == 0 {
		t.Fatal("series cache not refilled after rebuild")
	}
	if err := s.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	if s.stillStale(job.ID) {
		t.Fatal("deleted job still counts stale")
	}
}

// A job whose reports legitimately carry no dated records has zero series
// rows; its law stamp keeps it out of every boot's stale list.
func TestBackfillNoSeriesJobConverges(t *testing.T) {
	s := open(t)
	job, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		[]string{"trades"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM series WHERE job_id=?`, job.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("premise: series rows %d, want 0", n)
	}
	if s.stillStale(job.ID) {
		t.Fatal("fresh zero-series job listed stale")
	}
	if err := s.backfillLibrary(); err != nil {
		t.Fatal(err)
	}
	if s.stillStale(job.ID) {
		t.Fatal("zero-series job stayed stale after backfill")
	}
}

func getReport(t *testing.T, s *Store, jobID int64, target string) string {
	t.Helper()
	var r string
	if err := s.db.QueryRow(`SELECT report FROM reports WHERE job_id=?
	  AND target=?`, jobID, target).Scan(&r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var ver int
	s.db.QueryRow(`PRAGMA user_version`).Scan(&ver)
	if ver != len(migrations) {
		t.Errorf("user_version %d, want %d", ver, len(migrations))
	}
	for _, obj := range []string{"flex_configs", "flex_pulls", "series",
		"flex_pulls_sha"} {
		var n int
		s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name=?`,
			obj).Scan(&n)
		if n != 1 {
			t.Errorf("%s missing", obj)
		}
	}
	var busy, sync int
	var mode string
	s.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busy)
	s.db.QueryRow(`PRAGMA synchronous`).Scan(&sync)
	s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
	if busy != 5000 || sync != 1 || mode != "wal" {
		t.Errorf("pragmas busy=%d sync=%d mode=%s", busy, sync, mode)
	}
	s.Close()

	// A pre-versioning DB (tables at user_version 0) upgrades in place.
	legacy := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(migrations[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO jobs(account_id, created_at, targets,
	  tickers, status, err) VALUES('U1','now','[]','[]','done','')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s2, err := Open(legacy)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	s2.db.QueryRow(`PRAGMA user_version`).Scan(&ver)
	if ver != len(migrations) {
		t.Errorf("legacy user_version %d", ver)
	}
	jobs, err := s2.Jobs("")
	if err != nil || len(jobs) != 1 {
		t.Errorf("legacy jobs %v err %v", jobs, err)
	}
}

// entityFile is pa_full_m1 with its Introduction.Account cell replaced by
// the entity name — the spelling real entity rollups print, so the meta
// union holds no account id (the consolidated setting must carry it).
func entityFile(t *testing.T) File {
	t.Helper()
	f := fixture(t, "pa_full_m1.csv")[0]
	f.Data = []byte(strings.Replace(string(f.Data),
		"Introduction,Data,Acme Capital LLC,AAA0000001,",
		"Introduction,Data,Acme Capital LLC,Acme Capital LLC,", 1))
	f.Name = "flex_pa_entity.csv"
	return f
}

func TestConsolidatedEntityPA(t *testing.T) {
	s := open(t)
	if err := s.SetConsolidated("MASTER001"); err != nil {
		t.Fatal(err)
	}
	targets := []string{"return-series", "growth-series", "perf-summary",
		"allocation-series", "account-rollup"}
	job, err := s.Import([]File{entityFile(t)}, targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" || job.AccountID != "MASTER001" {
		t.Fatalf("entity PA stamp %q status %s, want the consolidated account",
			job.AccountID, job.Status)
	}
	used, pts, err := s.Series("MASTER001", "return-series")
	if err != nil || used != "MASTER001" || len(pts) == 0 {
		t.Errorf("series used=%s pts=%d err=%v", used, len(pts), err)
	}
	accts, _ := s.Accounts()
	var hasMaster, hasMember bool
	for _, a := range accts {
		hasMaster = hasMaster || a == "MASTER001"
		hasMember = hasMember || a == "AAA0000001"
	}
	if !hasMaster {
		t.Errorf("consolidated account missing from dropdown: %v", accts)
	}
	if hasMember {
		t.Errorf("PA row token registered as account: %v", accts)
	}
	// Clearing the setting falls back to 'all', not a member stamp.
	if err := s.SetConsolidated(""); err != nil {
		t.Fatal(err)
	}
	job2, err := s.Import([]File{entityFile(t)}, targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job2.AccountID != "all" {
		t.Errorf("unset consolidated stamp %q, want all", job2.AccountID)
	}
}

func TestReconcileConsolidated(t *testing.T) {
	s := open(t)
	targets := []string{"return-series", "growth-series", "perf-summary"}
	job, err := s.Import([]File{entityFile(t)}, targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.AccountID != "all" {
		t.Fatalf("stamp %q before the setting, want all", job.AccountID)
	}
	if err := s.SetConsolidated("MASTER001"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileConsolidated(); err != nil {
		t.Fatal(err)
	}
	jobs, _ := s.Jobs("MASTER001")
	if len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Fatalf("after reconcile, consolidated space jobs %v", jobs)
	}
	used, pts, _ := s.Series("MASTER001", "return-series")
	if used != "MASTER001" || len(pts) == 0 {
		t.Errorf("reconciled series used=%s pts=%d", used, len(pts))
	}
	if err := s.SetConsolidated(""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileConsolidated(); err != nil {
		t.Fatal(err)
	}
	jobs, _ = s.Jobs("all")
	if len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Errorf("after clearing, all-space jobs %v", jobs)
	}
	// The unknown-account path: pa_full's meta union holds AAA0000001,
	// so the import stamps 'all' — and that job must follow the setting
	// too. It reverts on re-import, not on clearing (token-bearing).
	job2, err := s.Import(fixture(t, "pa_full_m1.csv"), targets, nil, "unknown")
	if err != nil {
		t.Fatal(err)
	}
	if job2.AccountID != "all" {
		t.Fatalf("unknown-account PA stamp %q, want all", job2.AccountID)
	}
	if err := s.SetConsolidated("MASTER001"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileConsolidated(); err != nil {
		t.Fatal(err)
	}
	jobs, _ = s.Jobs("MASTER001")
	if len(jobs) != 2 {
		t.Errorf("after the setting, consolidated-space jobs %v, want both", jobs)
	}
	if err := s.SetConsolidated(""); err != nil {
		t.Fatal(err)
	}
	if err := s.ReconcileConsolidated(); err != nil {
		t.Fatal(err)
	}
	jobs, _ = s.Jobs("all")
	if len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Errorf("token-bearing job reverted: %v, want only %d back", jobs, job.ID)
	}
}

func TestBackfillRestampsDriftedPA(t *testing.T) {
	s := open(t)
	if err := s.SetConsolidated("MASTER001"); err != nil {
		t.Fatal(err)
	}
	targets := []string{"return-series", "growth-series", "perf-summary"}
	job, err := s.Import([]File{entityFile(t)}, targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the pre-setting stamp hole: member stamp, rows elsewhere.
	if _, err := s.db.Exec(`UPDATE jobs SET account_id='U99999999' WHERE id=?`,
		job.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillLibrary(); err != nil {
		t.Fatal(err)
	}
	jobs, _ := s.Jobs("MASTER001")
	if len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Fatalf("gate left stamp drifted: %v", jobs)
	}
	used, pts, _ := s.Series("MASTER001", "return-series")
	if used != "MASTER001" || len(pts) == 0 {
		t.Errorf("refilled series used=%s pts=%d", used, len(pts))
	}
}
