package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

// addJob plants a minimal done job with hand-written report fragments so
// the merge laws are tested against exact bytes.
func addJob(t *testing.T, s *Store, stamp, meta string, frags map[string]string, flex bool) int64 {
	t.Helper()
	var id int64
	err := s.db.QueryRow(`INSERT INTO jobs(account_id, status, meta)
	  VALUES(?,?,?) RETURNING id`, stamp, "done", meta).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	for target, report := range frags {
		if _, err := s.db.Exec(`INSERT INTO reports(job_id, target, report)
		  VALUES(?,?,?)`, id, target, report); err != nil {
			t.Fatal(err)
		}
	}
	if flex {
		if _, err := s.db.Exec(`INSERT INTO flex_pulls(config_id, at,
		  outcome, err, sha256, job_id) VALUES(1,'now','ok','','s',?)`,
			id); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func overlayCount(t *testing.T, s *Store, account, target string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM overlay WHERE account=?
	  AND target=? AND mkey<>'' AND mkey<>?`, account, target,
		scalarKey).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// setting reads one settings row (rule versions and the consolidated key).
func setting(t *testing.T, s *Store, key string) string {
	t.Helper()
	var v string
	s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return v
}

// reapplyOverlay swaps one job's contributions in its own tx, outside
// the re-parse path. Production re-merges inside the caller's tx
// (remergeJob via reparseJob); this exercises the merge on its own.
func (s *Store) reapplyOverlay(jobID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := remergeJob(tx, jobID); err != nil {
		return err
	}
	return tx.Commit()
}

// A stub fragment (empty list) never clears an account's rows.
func TestOverlayStubNeverClears(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"attribution": `{"records":[` +
			`{"account":"U88611452","frequency":"monthly","period_from":"2022-01-01","pnl":1.5},` +
			`{"account":"U88611452","frequency":"monthly","period_from":"2022-02-01","pnl":2.5}]}`}, false)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`,
		map[string]string{"attribution": `{"records":[]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "U88611452", "attribution"); n != 2 {
		t.Errorf("attribution rows %d, want 2 (stub must not clear)", n)
	}
	var src int
	s.db.QueryRow(`SELECT max(source_job) FROM overlay WHERE account=?
	  AND target='attribution'`, "U88611452").Scan(&src)
	if src != 1 {
		t.Errorf("source_job %d, want the surviving records' job 1", src)
	}
}

// The newest import wins per merge key; other periods are kept; exact
// decimals survive the whole store→assemble round trip verbatim.
func TestOverlayNewerReplacesSamePeriod(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"nav-series": `{"records":[` +
			`{"frequency":"monthly","period_from":"2022-01-01","closing_nav":111.220},` +
			`{"frequency":"monthly","period_from":"2022-02-01","closing_nav":222.33}]}`}, false)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"nav-series": `{"records":[` +
			`{"frequency":"monthly","period_from":"2022-01-01","closing_nav":999.550}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "U88611452", "nav-series"); n != 2 {
		t.Fatalf("nav rows %d, want 2", n)
	}
	targets, _, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	frag := string(targets["nav-series"])
	// 999.550 with its trailing zero proves nothing float-round-tripped.
	if !strings.Contains(frag, `"closing_nav":999.550`) {
		t.Errorf("newer record did not win: %s", frag)
	}
	if strings.Contains(frag, "111.220") {
		t.Errorf("replaced record survived: %s", frag)
	}
	if !strings.Contains(frag, `"closing_nav":222.33`) {
		t.Errorf("older period lost: %s", frag)
	}
}

// A Flex pull may refresh dated records but never replaces a
// wholeFragment target owned by an upload.
func TestOverlayFlexSparesWholeFragment(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":7,"blocks":[{"a":1}]}`}, false)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"trades":     `{"fills":9,"blocks":[{"a":2}]}`,
		"nav-series": `{"records":[{"frequency":"daily","period_from":"2022-03-01","closing_nav":5}]}`},
		true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	targets, sources, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(targets["trades"]); !strings.Contains(got, `"fills":7`) {
		t.Errorf("flex pull replaced an uploaded wholeFragment: %s", got)
	}
	if sources["trades"].Kind != "upload" || sources["trades"].Job != 1 {
		t.Errorf("trades source %+v, want upload job 1", sources["trades"])
	}
	if n := overlayCount(t, s, "U88611452", "nav-series"); n != 1 {
		t.Errorf("flex dated records %d, want 1 (flex still feeds record sets)", n)
	}
}

// flex-seed-v1: a Flex job seeds its own space's wholeFragment slot and
// the NEWEST flex refreshes it; an uploaded fragment then replaces the
// seed, and flex never overwrites an upload again.
func TestOverlayFlexSeedsWholeFragment(t *testing.T) {
	s := open(t)
	addJob(t, s, "all", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":5,"blocks":[{"a":1}]}`}, true)
	addJob(t, s, "all", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":8,"blocks":[{"a":2}]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.OverlayReport("all"); !strings.Contains(string(got["trades"]), `"fills":8`) {
		t.Fatalf("newest flex did not refresh its own seed: %s", got["trades"])
	}
	addJob(t, s, "all", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":3,"blocks":[{"a":3}]}`}, false)
	addJob(t, s, "all", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":9,"blocks":[{"a":4}]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "all", "trades"); n != 0 {
		t.Fatalf("trades mkey rows %d, want 0 (the seed is the mkey='' whole row)", n)
	}
	targets, sources, err := s.OverlayReport("all")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(targets["trades"]); !strings.Contains(got, `"fills":3`) {
		t.Errorf("post-upload flex pull overwrote the upload: %s", got)
	}
	if sources["trades"].Kind != "upload" || sources["trades"].Job != 3 {
		t.Errorf("trades source %+v, want upload job 3", sources["trades"])
	}
}

// Records from another session enter a member overlay only when
// they carry their own account key naming that member.
func TestOverlayKeyedCrossFeed(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":7,"blocks":[{"a":1}]}`}, false)
	addJob(t, s, "all", `{"files":[],"accounts":["U88611452"]}`, map[string]string{
		"nav-series": `{"records":[` +
			`{"frequency":"monthly","period_from":"2022-01-01","closing_nav":10},` +
			`{"account":"U88611452","frequency":"monthly","period_from":"2022-02-01","closing_nav":20}]}`,
		"trades": `{"fills":99,"blocks":[{"entity":1}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "all", "nav-series"); n != 2 {
		t.Errorf("consolidated rows %d, want both records in 'all'", n)
	}
	if n := overlayCount(t, s, "U88611452", "nav-series"); n != 1 {
		t.Errorf("member rows %d, want only the keyed record", n)
	}
	var pdate string
	s.db.QueryRow(`SELECT pdate FROM overlay WHERE account='U88611452'
	  AND target='nav-series' AND mkey<>''`).Scan(&pdate)
	if pdate != "2022-02-01" {
		t.Errorf("member got period %q, want the keyed record's 2022-02-01", pdate)
	}
	// Whole fragments: the entity session's aggregate stays in
	// 'all'; the member keeps its own upload's table.
	tg := func(acct string) string {
		targets, _, err := s.OverlayReport(acct)
		if err != nil {
			t.Fatal(err)
		}
		return string(targets["trades"])
	}
	if got := tg("U88611452"); !strings.Contains(got, `"fills":7`) {
		t.Errorf("entity whole fragment reached the member: %s", got)
	}
	if got := tg("all"); !strings.Contains(got, `"fills":99`) {
		t.Errorf("session whole fragment missing from its own space: %s", got)
	}
}

// A consolidated bundle feeds members by the RECORD's own
// account key only — unkeyed rows stay in 'all' — and on a same-key
// collision the member's own import wins exactly when it is newer
// (import order decides; upload-vs-flex provenance does not).
func TestOverlayBundleMemberWins(t *testing.T) {
	s := open(t)
	bundle := addJob(t, s, "all", `{"files":[],"accounts":["U88611452","U63921102"]}`,
		map[string]string{
			"attribution": `{"records":[` +
				`{"account":"U88611452","frequency":"monthly","period_from":"2022-01-01","mtm":1},` +
				`{"account":"U63921102","frequency":"monthly","period_from":"2022-01-01","mtm":2},` +
				`{"frequency":"monthly","period_from":"2022-01-01","mtm":3}]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "U88611452", "attribution"); n != 1 {
		t.Errorf("member A rows %d, want only its keyed record", n)
	}
	if n := overlayCount(t, s, "U63921102", "attribution"); n != 1 {
		t.Errorf("member B rows %d, want only its keyed record", n)
	}
	if n := overlayCount(t, s, "all", "attribution"); n != 3 {
		t.Errorf("'all' rows %d, want all three records", n)
	}
	rec := func(acct string) string {
		var r string
		s.db.QueryRow(`SELECT rec FROM overlay WHERE account=? AND target='attribution'
		  AND pdate='2022-01-01'`, acct).Scan(&r)
		return r
	}
	// Member A's own upload (newer job) replaces its keyed bundle row.
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"attribution": `{"records":[{"frequency":"monthly","period_from":"2022-01-01","mtm":11}]}`}, false)
	if err := s.BackfillOverlay(); err != nil { // applies the un-applied job
		t.Fatal(err)
	}
	// Replaying the older bundle must not revive its rows under the
	// member's newer import (the source_job guard).
	if err := s.reapplyOverlay(bundle); err != nil {
		t.Fatal(err)
	}
	if r := rec("U88611452"); !strings.Contains(r, `"mtm":11`) {
		t.Errorf("member row after own import: %s", r)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM overlay WHERE account='all'
	  AND target='attribution' AND rec LIKE '%"mtm":1}'`).Scan(&n)
	if n != 1 {
		t.Errorf("'all' lost the session's own view of the period: %d rows", n)
	}
}

// A recordSet target's non-list fields (chain, rf) ride the newest
// contributing fragment as a companion row and re-emit around the
// merged list; notes are dropped.
func TestOverlayScalarsRideAlong(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"twr": `{"notes":["stale note"],"chain":{"cum_twr":0.12},"rf":"0.04",` +
			`"records":[{"frequency":"monthly","period_from":"2022-01-01","twr":0.01}]}`}, false)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"twr": `{"chain":{"cum_twr":0.2},"rf":"0.04",` +
			`"records":[{"frequency":"monthly","period_from":"2022-02-01","twr":0.02}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	targets, sources, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	frag := string(targets["twr"])
	var f map[string]json.RawMessage
	if err := json.Unmarshal([]byte(frag), &f); err != nil {
		t.Fatalf("assembled fragment is not valid JSON: %v — %s", err, frag)
	}
	if string(f["chain"]) != `{"cum_twr":0.2}` {
		t.Errorf("chain %s, want the newest contributor's", f["chain"])
	}
	if _, ok := f["notes"]; ok {
		t.Error("notes must not ride the scalar row")
	}
	if n := overlayCount(t, s, "U88611452", "twr"); n != 2 {
		t.Errorf("twr records %d, want both months merged", n)
	}
	if sources["twr"].Job != 2 {
		t.Errorf("twr source job %d, want 2", sources["twr"].Job)
	}
}

// BackfillOverlay is incremental: jobs applied earlier keep their
// marker and only newcomers ride the second run.
func TestOverlayBackfillIncremental(t *testing.T) {
	s := open(t)
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"twr": `{"records":[{"frequency":"monthly","period_from":"2022-01-01","twr":0.01}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if v := setting(t, s, lawKey); v != lawVersion {
		t.Errorf("law %q, want %q", v, lawVersion)
	}
	j2 := addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"twr": `{"records":[{"frequency":"monthly","period_from":"2022-02-01","twr":0.02}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "U88611452", "twr"); n != 2 {
		t.Errorf("twr rows %d, want newcomer applied", n)
	}
	// reapplyOverlay (post-re-parse path): same job's rows swap in.
	if _, err := s.db.Exec(`DELETE FROM reports WHERE job_id=? AND target='twr'`, j2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO reports(job_id, target, report)
	  VALUES(?, 'twr', '{"records":[{"frequency":"monthly","period_from":"2022-02-01","twr":0.09}]}')`,
		j2); err != nil {
		t.Fatal(err)
	}
	if err := s.reapplyOverlay(j2); err != nil {
		t.Fatal(err)
	}
	targets, _, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(targets["twr"]), `"twr":0.09`) {
		t.Errorf("reapply left the old record: %s", targets["twr"])
	}
}

// The import commit is the overlay's clock: no BackfillOverlay call is
// needed after Import; DeleteJob then revives the older contribution in
// the slots the deleted job had overwritten.
func TestOverlayImportDeleteLifecycle(t *testing.T) {
	s := open(t)
	j1, err := s.Import(fixture(t, "U63921102_202208_202208.csv"),
		parse.Targets, nil, "U88611452")
	if err != nil || j1.Status != "done" {
		t.Fatalf("import %v %+v", err, j1)
	}
	if n := overlayCount(t, s, "U88611452", "nav-series"); n == 0 {
		t.Fatal("import did not feed the overlay synchronously")
	}
	j2, err := s.Import(fixture(t, "U63921102_202208_202208.csv"),
		parse.Targets, nil, "U88611452")
	if err != nil || j2.Status != "done" {
		t.Fatalf("import %v %+v", err, j2)
	}
	var src int64
	s.db.QueryRow(`SELECT max(source_job) FROM overlay WHERE account=?
	  AND target='nav-series'`, "U88611452").Scan(&src)
	if src != j2.ID {
		t.Fatalf("newer import did not take the slots: source %d, want %d", src, j2.ID)
	}
	if err := s.DeleteJob(j2.ID); err != nil {
		t.Fatal(err)
	}
	s.db.QueryRow(`SELECT max(source_job) FROM overlay WHERE account=?
	  AND target='nav-series'`, "U88611452").Scan(&src)
	if src != j1.ID {
		t.Errorf("after delete source %d, want %d revived", src, j1.ID)
	}
	var markers int
	s.db.QueryRow(`SELECT count(*) FROM overlay_jobs WHERE job_id=?`, j2.ID).Scan(&markers)
	if markers != 0 {
		t.Errorf("deleted job left an overlay marker")
	}
	// Re-applying the same overlay state twice must be idempotent.
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if n := overlayCount(t, s, "U88611452", "nav-series"); n == 0 {
		t.Error("idempotent backfill lost rows")
	}
}

// A row whose source job vanished (crash mid-DeleteJob) is swept at
// startup: the ghost space empties and the real space replays clean.
func TestOverlayOrphanSweep(t *testing.T) {
	s := open(t)
	addJob(t, s, "A", `{"files":[],"accounts":[]}`, map[string]string{
		"nav-series": `{"records":[{"frequency":"monthly",
		  "period_from":"2022-01-01","closing_nav":100.25}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	ghost := `INSERT INTO overlay(account,target,mkey,pdate,rec,source_job,source,applied_at)
	  VALUES(?,?,?,?,?,4242,'upload',0)`
	for _, a := range []string{"A", "GHOST"} {
		if _, err := s.db.Exec(ghost, a, "nav-series", "x", "2022-01-01", `{"orphan":1}`); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM overlay WHERE source_job=4242`).Scan(&n)
	if n != 0 {
		t.Errorf("orphan rows survive sweep: %d", n)
	}
	if n := overlayCount(t, s, "A", "nav-series"); n != 1 {
		t.Errorf("A rows after sweep %d, want the one real record", n)
	}
	s.db.QueryRow(`SELECT count(*) FROM overlay WHERE account='GHOST'`).Scan(&n)
	if n != 0 {
		t.Errorf("ghost space not emptied: %d", n)
	}
}

// A settings mismatch (or any edit to overlayLaw, which changes the
// stored content hash) forces wipe+replay: corrupted rows come back
// verbatim from the reports and the hash re-stamps.
func TestOverlayLawHashRebuild(t *testing.T) {
	s := open(t)
	addJob(t, s, "A", `{"files":[],"accounts":[]}`, map[string]string{
		"nav-series": `{"records":[{"frequency":"monthly",
		  "period_from":"2022-01-01","closing_nav":100.25}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	corrupt := []string{
		`UPDATE settings SET value='bogus' WHERE key='overlay_law'`,
		`UPDATE overlay SET rec='{"gone":1}' WHERE account='A'`}
	for _, q := range corrupt {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if v := setting(t, s, "overlay_law"); v != lawVersion {
		t.Errorf("law %q, want %q", v, lawVersion)
	}
	var rec string
	s.db.QueryRow(`SELECT rec FROM overlay WHERE account='A' AND target='nav-series'
	  AND mkey<>''`).Scan(&rec)
	if !strings.Contains(rec, `"closing_nav":100.25`) {
		t.Errorf("row not restored verbatim: %s", rec)
	}
}

// Real fixtures end to end: activity + PA forced into one stamp, then
// the assembled overlay — every stored record is a verbatim substring
// of a stored report and the account keeps both jobs' nav periods.
func TestOverlayFixturesRoundTrip(t *testing.T) {
	s := open(t)
	j1, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"),
		parse.Targets, nil, "U88611452")
	if err != nil || j1.Status != "done" {
		t.Fatalf("import %v %+v", err, j1)
	}
	j2, err := s.Import(fixture(t, "pa_full_m1.csv"),
		parse.Targets, nil, "U88611452")
	if err != nil || j2.Status != "done" {
		t.Fatalf("import %v %+v", err, j2)
	}
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	targets, sources, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) == 0 {
		t.Fatal("empty overlay for two imported jobs")
	}
	rows, err := s.db.Query(`SELECT mkey, rec FROM overlay WHERE account='U88611452'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var reports []string
	rrows, _ := s.db.Query(`SELECT report FROM reports`)
	for rrows.Next() {
		var r string
		rrows.Scan(&r)
		reports = append(reports, r)
	}
	rrows.Close()
	for rows.Next() {
		var mkey, rec string
		if err := rows.Scan(&mkey, &rec); err != nil {
			t.Fatal(err)
		}
		if mkey == scalarKey { // rebuilt projection: JSON, not a substring
			if !json.Valid([]byte(rec)) {
				t.Errorf("scalar row is not JSON: %.80s", rec)
			}
			continue
		}
		found := false
		for _, r := range reports {
			if strings.Contains(r, rec) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("stored record is not a verbatim report substring: %.80s", rec)
		}
	}
	if _, ok := targets["nav-series"]; !ok {
		t.Error("nav-series missing from overlay")
	}
	if sources["nav-series"].Window[0] == "" {
		t.Error("nav-series source window empty")
	}
	for target, frag := range targets {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(frag, &probe); err != nil {
			t.Errorf("target %s does not assemble to JSON: %v", target, err)
		}
	}
}

// splitFragment: a spanning session's accounts[] blocks land verbatim in
// the member spaces they name; the stamp space keeps the whole fragment;
// the flex-seed and newer-job guards hold for member blocks too.
func TestOverlaySplitFragmentFeedsMemberSpaces(t *testing.T) {
	s := open(t)
	meta := `{"files":[],"accounts":["U88611452","U63921102","U70000003"]}`
	blkA := `{"account":"U88611452","fills":2,"records":[{"account":"U88611452","symbol":"AAA"}]}`
	blkB := `{"account":"U63921102","fills":1,"records":[{"account":"U63921102","symbol":"ZZZ"}]}`
	frag := `{"fills":3,"records":[{"symbol":"AAA"}],"accounts":[` + blkA + `,` + blkB +
		`],"notes":["session note"]}`
	addJob(t, s, "all", meta, map[string]string{"trades": frag}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	tg := func(acct string) (string, OverlaySource) {
		targets, sources, err := s.OverlayReport(acct)
		if err != nil {
			t.Fatal(err)
		}
		return string(targets["trades"]), sources["trades"]
	}
	if got, _ := tg("all"); got != frag {
		t.Errorf("stamp space lost the whole fragment: %s", got)
	}
	gotA, srcA := tg("U88611452")
	if gotA != blkA {
		t.Errorf("member block not verbatim: %s", gotA)
	}
	if !srcA.Whole || srcA.Kind != "flex" || srcA.Job != 1 {
		t.Errorf("member source %+v, want flex job 1 whole", srcA)
	}
	if gotB, _ := tg("U63921102"); gotB != blkB {
		t.Errorf("second member block: %s", gotB)
	}
	if gotC, _ := tg("U70000003"); gotC != "" {
		t.Errorf("member without a block got one: %s", gotC)
	}
	// A member's own upload beats a newer flex block; a newer upload
	// spanning job then replaces the flex block.
	addJob(t, s, "U88611452", `{"files":[],"accounts":[]}`, map[string]string{
		"trades": `{"fills":70}`}, false)
	addJob(t, s, "all", meta, map[string]string{
		"trades": `{"fills":4,"accounts":[{"account":"U88611452","fills":4}]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if got, src := tg("U88611452"); !strings.Contains(got, `"fills":70`) || src.Kind != "upload" {
		t.Errorf("flex block replaced an uploaded fragment: %s (%+v)", got, src)
	}
	addJob(t, s, "all", meta, map[string]string{
		"trades": `{"fills":5,"accounts":[{"account":"U88611452","fills":5}]}`}, false)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if got, src := tg("U88611452"); !strings.Contains(got, `"fills":5`) || src.Kind != "upload" {
		t.Errorf("upload spanning fragment did not replace the flex block: %s (%+v)", got, src)
	}
}

// flow-timing: an empty events list is not a stub while dated_flows
// carries content — the probe is any-key-non-empty. A true stub still
// never overwrites.
func TestOverlayProbeListPassesDatedFlows(t *testing.T) {
	s := open(t)
	meta := `{"files":[],"accounts":["U88611452"]}`
	addJob(t, s, "all", meta, map[string]string{
		"flow-timing": `{"events":[],"dated_flows":[{"date":"2026-01-10","flow_usd":5}],` +
			`"accounts":[{"account":"U88611452","window":{"from":"2026-01-01","to":"2026-01-31","periods":1},` +
			`"events":[],"dated_flows":[{"date":"2026-01-10","flow_usd":5}]}]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	ft := func() string {
		targets, _, err := s.OverlayReport("U88611452")
		if err != nil {
			t.Fatal(err)
		}
		return string(targets["flow-timing"])
	}
	if got := ft(); !strings.Contains(got, `"dated_flows":[{"date":"2026-01-10"`) {
		t.Errorf("flow-timing probe missed dated_flows: %s", got)
	}
	addJob(t, s, "all", meta, map[string]string{
		"flow-timing": `{"events":[],"dated_flows":[]}`}, true)
	if err := s.BackfillOverlay(); err != nil {
		t.Fatal(err)
	}
	if got := ft(); !strings.Contains(got, `"dated_flows":[{"date":"2026-01-10"`) {
		t.Errorf("stub overwrote the populated flow-timing fragment: %s", got)
	}
}
