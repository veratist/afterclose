package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/heshiming/tapehouse/parse"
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
	if len(accts) != 1 || accts[0] != "U88611452" {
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
	// D1 degradation asserted honestly: no content was read, so the auto
	// account detector (U-ids) reports unknown and the name-based period
	// classifier reports unknown too.
	if job.AccountID != "unknown" {
		t.Errorf("account %q, want unknown", job.AccountID)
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
	// elements, reports empty) — tapehouse stays content-blind and stores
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
