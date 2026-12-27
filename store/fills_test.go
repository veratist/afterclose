package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

const metaA = `{"accounts":["A"],"files":[{"format":"ibkr-flex-xml"}]}`

func tradesJSON(recs ...string) string {
	s := `{"records":[`
	for i, r := range recs {
		if i > 0 {
			s += ","
		}
		s += r
	}
	return s + `]}`
}

// fillRec is a minimal statementkit-shaped record; only the keys a test
// exercises are overridden through extra.
func fillRec(stamp, key, sym, qty, price, proceeds, comm, basis, realized, code, role, extra string) string {
	parts := []string{
		`"stamp":"` + stamp + `"`,
		`"fill_key":"` + key + `"`,
		`"symbol":"` + sym + `"`,
		`"quantity":` + qty,
		`"price":` + price,
		`"proceeds":` + proceeds,
		`"comm":` + comm,
		`"basis":` + basis,
		`"realized":` + realized,
		`"code":"` + code + `"`,
		`"role":"` + role + `"`,
		`"forex":false`,
	}
	if extra != "" {
		e := strings.Join(strings.Fields(extra), " ")
		parts = append(parts, e[1:len(e)-1])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestFillsLiftExactLiterals(t *testing.T) {
	s := open(t)
	rec := fillRec("2026-01-05T09:30:00", "A|EXE-1", "ACME", "2", "2.0075",
		"-401.50", "-1.00", "401.50", "0", "O", "entry",
		`{"asset_category":"Options","currency":"USD","exchange":"SMART",
		  "order_type":"LMT","multiplier":100,"close_price":3.1,
		  "trade_id":"TRD-1","exec_id":"EXE-1","order_id":"ORD-1",
		  "model":"M1","underlying":"ACME"}`)
	addJob(t, s, "A", metaA, map[string]string{"trades": tradesJSON(rec)}, true)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d fills, want 1", len(got))
	}
	f := got[0]
	if f.Account != "A" || f.Src != "flex" || f.Role != "entry" ||
		f.Side != "long" || f.Date != "2026-01-05" {
		t.Errorf("row %+v", f)
	}
	if f.Qty != "2" || f.Price != "2.0075" || f.Proceeds != "-401.50" ||
		f.Comm != "-1.00" || f.Basis != "401.50" || f.Realized != "0" ||
		f.Multiplier != "100" || f.ClosePrice != "3.1" {
		t.Errorf("literals altered: %+v", f)
	}
	if f.OrderType != "LMT" || f.AssetCategory != "Options" ||
		f.Exchange != "SMART" || f.TradeID != "TRD-1" ||
		f.ExecID != "EXE-1" || f.OrderID != "ORD-1" ||
		f.Model != "M1" || f.Underlying != "ACME" {
		t.Errorf("attrs lost: %+v", f)
	}
	if cov.RawRows != 1 || cov.Rows != 1 || cov.DupDropped != 0 ||
		cov.CrossDropped != 0 || cov.PrekitSkipped != 0 {
		t.Errorf("coverage %+v", cov)
	}
}

func TestFillsTopLevelRecordsOnly(t *testing.T) {
	s := open(t)
	rec := fillRec("2026-01-05T09:30:00", "A|E1", "ACME", "1", "10",
		"-10", "0", "10", "0", "O", "entry", `{"account":"A"}`)
	// accounts[].records[] repeats the fills of a spanning session; only
	// the top-level array is lifted.
	rep := `{"records":[` + rec + `],"accounts":[{"account":"A",` +
		`"records":[` + rec + `]}]}`
	addJob(t, s, "all", metaA, map[string]string{"trades": rep}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || cov.RawRows != 1 {
		t.Errorf("got %d fills raw %d", len(got), cov.RawRows)
	}
}

func TestFillsRecordAccountReroute(t *testing.T) {
	s := open(t)
	recB := fillRec("2026-01-05T09:30:00", "B|E1", "ACME", "1", "10",
		"-10", "0", "10", "0", "O", "entry", `{"account":"B"}`)
	recA := fillRec("2026-01-05T09:31:00", "A|E2", "ACME", "1", "11",
		"-11", "0", "11", "0", "O", "entry", "")
	addJob(t, s, "A", `{"accounts":["A","B"]}`,
		map[string]string{"trades": tradesJSON(recB, recA)}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Fills("B", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].FillKey != "B|E1" {
		t.Errorf("record stamp should reroute: %+v", got)
	}
	own, _, _ := s.Fills("A", "", "")
	if len(own) != 1 || own[0].FillKey != "A|E2" {
		t.Errorf("unstamped record should stay on the job stamp: %+v", own)
	}
}

func TestFillsFamilyDedupeKeepsNewestJob(t *testing.T) {
	s := open(t)
	old := fillRec("2026-01-05T09:30:00", "A|K1", "ACME", "1", "10",
		"-10", "0", "10", "0", "O", "entry", "")
	addJob(t, s, "A", metaA, map[string]string{"trades": tradesJSON(old)}, false)
	// Same job repeats the key with a distinct realized: a CSV/order-level
	// key can collide inside one statement and both rows are real fills.
	dup1 := fillRec("2026-01-05T10:00:00", "A|K2", "ACME", "-1", "12",
		"12", "-1", "-10", "1.50", "C", "exit", "")
	dup2 := fillRec("2026-01-05T10:00:00", "A|K2", "ACME", "-1", "12",
		"12", "-1", "-10", "1.75", "C", "exit", "")

	// A newer re-import shadows the old job's key but keeps its own two rows.
	newer := tradesJSON(
		fillRec("2026-01-05T09:30:00", "A|K1", "ACME", "1", "10",
			"-10", "0", "10", "0", "O", "entry", ""),
		dup1, dup2)
	addJob(t, s, "A", metaA, map[string]string{"trades": newer}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if cov.RawRows != 4 || cov.DupDropped != 1 || len(got) != 3 {
		t.Fatalf("coverage %+v rows %d", cov, len(got))
	}
	var realized []string
	for _, f := range got {
		if f.FillKey == "A|K2" {
			realized = append(realized, f.Realized)
		}
	}
	if len(realized) != 2 || realized[0] != "1.50" || realized[1] != "1.75" {
		t.Errorf("in-job duplicate rows lost: %v", realized)
	}
	if got[0].JobID <= 1 {
		t.Errorf("newest job should win: %+v", got[0])
	}
}

func TestFillsFlexDateBeatsUpload(t *testing.T) {
	s := open(t)
	up := tradesJSON(
		fillRec("2026-01-05T10:00:00", "U|1", "ACME", "1", "10",
			"-10", "0", "10", "0", "O", "entry", ""),
		fillRec("2026-01-06T10:00:00", "U|2", "ACME", "-1", "11",
			"11", "0", "-10", "1", "C", "exit", ""))
	addJob(t, s, "A", metaA, map[string]string{"trades": up}, false)
	fl := tradesJSON(fillRec("2026-01-05T09:31:00", "A|EXE-9", "ACME", "1",
		"10.5", "-10.5", "-1", "10.5", "0", "O", "entry", ""))
	flexID := addJob(t, s, "A", metaA, map[string]string{"trades": fl}, true)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if cov.CrossDropped != 1 || len(got) != 2 {
		t.Fatalf("coverage %+v rows %d", cov, len(got))
	}
	for _, f := range got {
		if f.Date == "2026-01-05" && f.Src != "flex" {
			t.Errorf("upload row on a Flex date kept: %+v", f)
		}
	}
	// Deleting the Flex job brings the shadowed upload row back.
	if err := s.DeleteJob(flexID); err != nil {
		t.Fatal(err)
	}
	got, cov, err = s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if cov.CrossDropped != 0 || len(got) != 2 {
		t.Fatalf("after delete: coverage %+v rows %d", cov, len(got))
	}
	for _, f := range got {
		if f.Src != "upload" {
			t.Errorf("stale flex row after delete: %+v", f)
		}
	}
}

func TestFillsRebuildsOnLawAndInputChange(t *testing.T) {
	s := open(t)
	rec := fillRec("2026-01-05T09:30:00", "A|E1", "ACME", "1", "10",
		"-10", "0", "10", "0", "O", "entry", "")
	addJob(t, s, "A", metaA, map[string]string{"trades": tradesJSON(rec)}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	// A tampered snapshot plus a stale law stamp re-lifts from the stored
	// reports with no re-parse.
	if _, err := s.db.Exec(`UPDATE fills SET realized='999'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE fills_meta SET law='old'`); err != nil {
		t.Fatal(err)
	}
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, _, _ := s.Fills("A", "", "")
	if len(got) != 1 || got[0].Realized != "0" {
		t.Fatalf("law change did not re-lift: %+v", got)
	}
	// A new done job changes the input signature even when the law holds.
	rec2 := fillRec("2026-01-07T09:30:00", "A|E2", "ACME", "1", "12",
		"-12", "0", "12", "0", "O", "entry", "")
	addJob(t, s, "A", metaA, map[string]string{"trades": tradesJSON(rec2)}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	if got, _, _ = s.Fills("A", "", ""); len(got) != 2 {
		t.Fatalf("new job not lifted: %d rows", len(got))
	}
}

func TestFillsPrekitAndNoTrades(t *testing.T) {
	s := open(t)
	pre := `{"symbol":"ACME","quantity":1,"proceeds":-10,"realized":0}`
	rec := fillRec("2026-01-05T09:30:00", "A|E1", "ACME", "1", "10",
		"-10", "0", "10", "0", "O", "entry", "")
	addJob(t, s, "A", metaA, map[string]string{"trades": tradesJSON(pre, rec)}, false)
	addJob(t, s, "A", metaA, map[string]string{"quality": `{"ok":true}`}, false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || cov.PrekitSkipped != 1 || cov.RawRows != 2 {
		t.Errorf("prekit handling: %d rows %+v", len(got), cov)
	}
}

func TestFillsAllUnionAndUnknown(t *testing.T) {
	s := open(t)
	addJob(t, s, "A", `{"accounts":["A","B"]}`, map[string]string{
		"trades": tradesJSON(fillRec("2026-01-05T09:30:00", "A|1",
			"ACME", "1", "10", "-10", "0", "10", "0", "O", "entry", ""))},
		false)
	addJob(t, s, "B", `{"accounts":["A","B"]}`, map[string]string{
		"trades": tradesJSON(fillRec("2026-01-05T09:31:00", "B|1",
			"ACME", "1", "10", "-10", "0", "10", "0", "O", "entry", ""))},
		false)
	addJob(t, s, "unknown", `{"accounts":["A","B"]}`, map[string]string{
		"trades": tradesJSON(fillRec("2026-01-05T09:32:00", "U|1",
			"ACME", "1", "10", "-10", "0", "10", "0", "O", "entry", ""))},
		false)
	if err := s.ensureFills(); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"A", "B"} {
		s.db.Exec(`INSERT INTO accounts(id, first_seen) VALUES(?, 'now')`, a)
	}
	got, _, err := s.Fills("all", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("all union got %d rows: %+v", len(got), got)
	}
	for _, f := range got {
		if f.Account != "A" && f.Account != "B" {
			t.Errorf("unknown leaked into all: %+v", f)
		}
	}
	if got, _, _ = s.Fills("unknown", "", ""); len(got) != 1 {
		t.Errorf("unknown own space: %d rows", len(got))
	}
}

func TestFillsWindowAndExactFixture(t *testing.T) {
	s := open(t)
	files := fixture(t, "U88611452_20220101_20221016.csv")
	job, err := s.Import(files, parse.Targets, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("import: %s", job.Err)
	}
	rep, err := s.Report(job.ID, "trades")
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Records []map[string]json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(rep, &parsed); err != nil {
		t.Fatal(err)
	}
	got, cov, err := s.Fills("U88611452", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(parsed.Records) || cov.PrekitSkipped != 0 {
		t.Fatalf("got %d fills, report has %d records, cov %+v",
			len(got), len(parsed.Records), cov)
	}
	// Exact literal survival: the row's realized is the report's own text.
	byKey := map[string]string{}
	for _, r := range parsed.Records {
		byKey[keyStr(r["fill_key"])] = lit(r["realized"])
	}
	for _, f := range got {
		if want := byKey[f.FillKey]; f.Realized != want {
			t.Fatalf("realized literal %q, report %q", f.Realized, want)
		}
	}
	// Window filter slices by fill date.
	first := got[0].Date
	sub, _, err := s.Fills("U88611452", first, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(sub) == 0 || len(sub) >= len(got) {
		t.Errorf("window filter gave %d of %d", len(sub), len(got))
	}
	for _, f := range sub {
		if f.Date != first {
			t.Errorf("out-of-window row %s", f.Date)
		}
	}
	// Delete empties the snapshot for this job's account.
	if err := s.DeleteJob(job.ID); err != nil {
		t.Fatal(err)
	}
	if got, _, _ = s.Fills("U88611452", "", ""); len(got) != 0 {
		t.Errorf("delete left %d fills", len(got))
	}
}

func TestNavPoints(t *testing.T) {
	s := open(t)
	upID := addJob(t, s, "A", metaA, nil, false)
	flexID := addJob(t, s, "A", metaA, nil, true) // newer upload, older flex
	addSeries := func(job int64, date, nav string) {
		rec := `{"closing_nav":` + nav + `,"frequency":"daily"}`
		if _, err := s.db.Exec(`INSERT INTO series(job_id, account, target,
		  frequency, dim, period_from, period_to, rec) VALUES(?,'A',
		  'nav-series','daily','',?,?,?)`, job, date, date, rec); err != nil {
			t.Fatal(err)
		}
	}
	addSeries(upID, "2026-01-02", "1000.50")
	addSeries(upID, "2026-01-05", "1100.00")
	// Flex rows beat upload rows on the same key regardless of job recency.
	addSeries(flexID, "2026-01-05", "1099.25")
	addJob(t, s, "B", `{"accounts":["A","B"]}`, nil, false)
	s.db.Exec(`INSERT INTO accounts(id, first_seen) VALUES('A','now'),('B','now')`)

	pts, err := s.NavPoints("A", "2026-01-04")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 1 || pts[0].Date != "2026-01-02" ||
		pts[0].ClosingNav != "1000.50" {
		t.Errorf("before window: %+v", pts)
	}
	pts, err = s.NavPoints("A", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 1 || pts[0].ClosingNav != "1099.25" {
		t.Errorf("flex should win same date: %+v", pts)
	}
	// all sums members (B has no series → omitted).
	pts, err = s.NavPoints("all", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 1 || pts[0].Account != "A" {
		t.Errorf("all nav points: %+v", pts)
	}
}
