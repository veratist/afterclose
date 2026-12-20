package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

func imported(t *testing.T) (*Store, int64) {
	t.Helper()
	s := open(t)
	job, err := s.Import(fixture(t, "U88611452_20220101_20221016.csv"), parse.Targets, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" {
		t.Fatalf("job %s: %s", job.Status, job.Err)
	}
	return s, job.ID
}

func rowsAll(t *testing.T, body []byte, list string) ([]json.RawMessage, int, int) {
	t.Helper()
	var v struct {
		Rows    []json.RawMessage `json:"records"`
		Symbols []json.RawMessage `json:"symbols"`
		Total   int               `json:"total"`
		Matched int               `json:"matched"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("body %.200s: %v", body, err)
	}
	if list == "symbols" {
		return v.Symbols, v.Total, v.Matched
	}
	return v.Rows, v.Total, v.Matched
}

func mustReport(t *testing.T, s *Store, jobID int64, target string) []byte {
	t.Helper()
	raw, err := s.Report(jobID, target)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRowsUnknownTarget(t *testing.T) {
	s, jobID := imported(t)
	if _, err := s.Rows("U88611452", 0, "twr", RowsQuery{Limit: 10}); err != ErrNoRowsTarget {
		t.Errorf("account surface: %v", err)
	}
	if _, err := s.Rows("", jobID, "twr", RowsQuery{Limit: 10}); err != ErrNoRowsTarget {
		t.Errorf("job surface: %v", err)
	}
}

// A space that never produced the target answers empty, not 500.
func TestRowsMissingSpaceIsEmpty(t *testing.T) {
	s, _ := imported(t)
	if _, err := s.db.Exec(`DELETE FROM overlay WHERE target='symbol-pnl'`); err != nil {
		t.Fatal(err)
	}
	body, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	rows, total, _ := rowsAll(t, body, "symbols")
	if len(rows) != 0 || total != 0 {
		t.Errorf("want empty window, got %d rows total %d", len(rows), total)
	}
}

// Light and full agree byte-for-byte on every non-heavy target; the
// stripped lists carry an honest rows_count.
func TestLightOverlayReport(t *testing.T) {
	s, _ := imported(t)
	full, fsrc, err := s.OverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	light, lsrc, err := s.LightOverlayReport("U88611452")
	if err != nil {
		t.Fatal(err)
	}
	if len(full) == 0 {
		t.Fatal("fixture produced no fragments")
	}
	for target, raw := range full {
		spec, heavy := rowsLaw[target]
		if !heavy {
			if !bytes.Equal(raw, light[target]) {
				t.Errorf("%s: light differs from full", target)
			}
			continue
		}
		items, _ := elems(raw, spec.list)
		var m map[string]json.RawMessage
		if err := json.Unmarshal(light[target], &m); err != nil {
			t.Fatalf("%s light: %v", target, err)
		}
		if got := string(m["rows_count"]); got != strconv.Itoa(len(items)) {
			t.Errorf("%s rows_count %s, want %d", target, got, len(items))
		}
		var list []json.RawMessage
		if err := json.Unmarshal(m[spec.list], &list); err != nil || len(list) != 0 {
			t.Errorf("%s list not emptied: %.40s", target, m[spec.list])
		}
	}
	if len(fsrc) != len(lsrc) {
		t.Errorf("sources %d vs %d", len(fsrc), len(lsrc))
	}
	for target, src := range fsrc {
		body, _ := json.Marshal(src)
		lb, _ := json.Marshal(lsrc[target])
		if string(body) != string(lb) {
			t.Errorf("%s provenance differs", target)
		}
	}
}

func TestRowsPagingAndRawBytes(t *testing.T) {
	s, jobID := imported(t)
	full, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	rows, total, matched := rowsAll(t, full, "symbols")
	if total == 0 || matched != total || len(rows) != total {
		t.Fatalf("total %d matched %d len %d", total, matched, len(rows))
	}
	// raw-byte rule: every served row is a substring of the stored report.
	report := string(mustReport(t, s, jobID, "symbol-pnl"))
	for _, r := range rows {
		if !strings.Contains(report, string(r)) {
			t.Errorf("row %.60s not verbatim in stored report", r)
		}
	}
	// paging: two pages join to the full list in order.
	half := total/2 + 1
	p1, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: half})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Offset: half, Limit: half})
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := rowsAll(t, p1, "symbols")
	b, t2, _ := rowsAll(t, p2, "symbols")
	if t2 != total || len(a)+len(b) != total {
		t.Fatalf("pages %d+%d of %d", len(a), len(b), total)
	}
	for i, r := range append(append([]json.RawMessage{}, a...), b...) {
		if string(r) != string(rows[i]) {
			t.Errorf("page join differs at %d", i)
		}
	}
	// limit clamp (250 max).
	clamped, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := rowsAll(t, clamped, "symbols"); len(got) != min(total, rowsLimitMax) {
		t.Errorf("clamp len %d, want %d", len(got), min(total, rowsLimitMax))
	}
}

func TestRowsJobSurfaceEqualsOverlay(t *testing.T) {
	s, jobID := imported(t)
	a, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Rows("", jobID, "symbol-pnl", RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Error("single-job overlay and job report disagree byte-for-byte")
	}
}

func TestRowsFilterSort(t *testing.T) {
	s, _ := imported(t)
	full, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	rows, total, _ := rowsAll(t, full, "symbols")
	var first struct {
		Symbol   string  `json:"symbol"`
		Realized float64 `json:"realized"`
	}
	if err := json.Unmarshal(rows[0], &first); err != nil {
		t.Fatal(err)
	}
	// text filter, case-folded substring (cross-column, symbol hit)
	body, err := s.Rows("U88611452", 0, "symbol-pnl",
		RowsQuery{Q: strings.ToUpper(first.Symbol[:4]), Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	_, _, matched := rowsAll(t, body, "symbols")
	var want int
	for _, r := range rows {
		var f struct{ Symbol string }
		json.Unmarshal(r, &f)
		if strings.Contains(strings.ToLower(f.Symbol), strings.ToLower(first.Symbol[:4])) {
			want++
		}
	}
	if matched != want || matched > total {
		t.Errorf("matched %d want %d (total %d)", matched, want, total)
	}
	// numeric sort desc: the head is the max realized.
	desc, err := s.Rows("U88611452", 0, "symbol-pnl", RowsQuery{Sort: "realized", Dir: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := rowsAll(t, desc, "symbols")
	var maxV float64 = -1e18
	var firstV float64
	if err := json.Unmarshal(head[0], &struct {
		Realized *float64 `json:"realized"`
	}{&firstV}); err != nil {
		t.Fatal(err)
	}
	maxV = firstV
	for _, r := range rows {
		var f struct {
			Realized *float64 `json:"realized"`
		}
		json.Unmarshal(r, &f)
		if f.Realized != nil && *f.Realized > maxV {
			maxV = *f.Realized
		}
	}
	if firstV < maxV {
		t.Errorf("desc head realized %v < max %v", firstV, maxV)
	}
}

// Nested columns sort by dot path (bought.quantity), the flattened card
// columns' stored home; a filter needle reaches into them too.
func TestRowsNestedPaths(t *testing.T) {
	s, _ := imported(t)
	injectRows(t, s, "U88611452", "trade-summary", "n|AAA", "", `{"symbol":"AAA","bought":{"quantity":3,"proceeds_base":-1969755.49}}`)
	injectRows(t, s, "U88611452", "trade-summary", "n|BBB", "", `{"symbol":"BBB","bought":{"quantity":12,"proceeds_base":-5.01}}`)
	injectRows(t, s, "U88611452", "trade-summary", "n|CCC", "", `{"symbol":"CCC"}`)
	body, err := s.Rows("U88611452", 0, "trade-summary", RowsQuery{Sort: "bought.quantity", Dir: "desc", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := rowsAll(t, body, "records")
	var head struct{ Symbol string }
	if json.Unmarshal(rows[0], &head) != nil || head.Symbol != "BBB" {
		t.Errorf("desc head %s, want BBB", rows[0])
	}
	var tail struct{ Symbol string }
	if json.Unmarshal(rows[len(rows)-1], &tail) != nil || tail.Symbol != "CCC" {
		t.Errorf("desc tail %s, want CCC (no bought field last)", rows[len(rows)-1])
	}
	body, err = s.Rows("U88611452", 0, "trade-summary", RowsQuery{Q: "1969755", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, matched := rowsAll(t, body, "records")
	var hitAAA bool
	for _, r := range rows {
		var f struct{ Symbol string }
		json.Unmarshal(r, &f)
		hitAAA = hitAAA || f.Symbol == "AAA"
	}
	if matched < 1 || !hitAAA {
		t.Errorf("nested filter matched %d without AAA", matched)
	}
}

// A single needle matches any non-masked field, nested or flat; masked
// keys never take part, so an id probe returns nothing.
func TestRowsFilterAcrossColumns(t *testing.T) {
	s, _ := imported(t)
	injectRows(t, s, "Xprobe", "holdings", "h|1", "",
		`{"symbol":"ABC","account":"SECRET1","sector":"Technology","members":["SECRET2"]}`)
	injectRows(t, s, "Xprobe", "holdings", "h|2", "",
		`{"symbol":"DEF","sector":"Health","bought":{"quantity":3}}`)
	for _, tc := range []struct {
		q    string
		want int
	}{
		{"tech", 1},    // sector, not the primary column
		{"def", 1},     // symbol still works
		{"3", 1},       // number inside a nested object
		{"SECRET1", 0}, // masked top-level key
		{"SECRET2", 0}, // masked key one level in an array
	} {
		body, err := s.Rows("Xprobe", 0, "holdings", RowsQuery{Q: tc.q, Limit: 10})
		if err != nil {
			t.Fatalf("q %s: %v", tc.q, err)
		}
		_, _, matched := rowsAll(t, body, "records")
		if matched != tc.want {
			t.Errorf("q %q matched %d, want %d", tc.q, matched, tc.want)
		}
	}
}

// injectRows seeds an overlay space directly: recordSet paths of the merge rules
// (window, stable ties, missing-last) run on synthetic dated rows.
func injectRows(t *testing.T, s *Store, acct, target, mkey, pdate, rec string) {
	t.Helper()
	_, err := s.db.Exec(`INSERT INTO overlay(account,target,mkey,pdate,rec,source_job)
	  VALUES(?,?,?,?,?,999999)`, acct, target, mkey, pdate, rec)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRowsRecordSetLaw(t *testing.T) {
	s, _ := imported(t)
	const acct = "TESTROWS"
	rec := func(sym, asof string, px any) string {
		p := "null"
		if px != nil {
			p = fmt.Sprint(px)
		}
		return fmt.Sprintf(`{"symbol":%q,"as_of":%q,"px":%s}`, sym, asof, p)
	}
	injectRows(t, s, acct, "trade-summary", "r1", "2023-05-01", rec("AAA", "2023-05-01", 10))
	injectRows(t, s, acct, "trade-summary", "r2", "2024-01-01", rec("BBB", "2024-01-01", 2.5))
	injectRows(t, s, acct, "trade-summary", "s|CCC", "2024-07-01", rec("CCC", "2024-07-01", nil))
	injectRows(t, s, acct, "trade-summary", "s|ccc2", "2024-07-01", rec("ccc2", "2024-07-01", 7))

	// window: 2024 only (windowOf year bounds as the client sends them).
	w, err := s.Rows(acct, 0, "trade-summary", RowsQuery{From: "2024-01", To: "2024-12", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	rows, total, matched := rowsAll(t, w, "records")
	if total != 3 || matched != 3 || len(rows) != 3 {
		t.Fatalf("window total %d matched %d len %d", total, matched, len(rows))
	}
	// single q spans columns: "bb" hits only symbol BBB (folded).
	f, err := s.Rows(acct, 0, "trade-summary", RowsQuery{Q: "bb", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	_, _, m := rowsAll(t, f, "records")
	if m != 1 {
		t.Errorf("matched %d want 1", m)
	}
	f2, err := s.Rows(acct, 0, "trade-summary", RowsQuery{Q: "CC", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, m := rowsAll(t, f2, "records"); m != 2 {
		t.Errorf("matched %d want 2", m)
	}
	// sort asc with null px last in BOTH directions.
	for _, dir := range []string{"asc", "desc"} {
		b, err := s.Rows(acct, 0, "trade-summary", RowsQuery{Sort: "px", Dir: dir, Limit: 250})
		if err != nil {
			t.Fatal(err)
		}
		rows, _, _ := rowsAll(t, b, "records")
		var last struct {
			Px *float64 `json:"px"`
		}
		json.Unmarshal(rows[len(rows)-1], &last)
		if last.Px != nil {
			t.Errorf("dir %s: null px not last", dir)
		}
		if dir == "asc" {
			var head struct{ Symbol string }
			json.Unmarshal(rows[0], &head)
			if head.Symbol != "BBB" { // 2.5 is the smallest px
				t.Errorf("asc head %s want BBB", head.Symbol)
			}
		}
	}
	// ties keep pdate/mkey document order: sort by as_of.
	b, err := s.Rows(acct, 0, "trade-summary", RowsQuery{Sort: "as_of", Dir: "asc", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ = rowsAll(t, b, "records")
	var syms []string
	for _, r := range rows {
		var f struct{ Symbol string }
		json.Unmarshal(r, &f)
		syms = append(syms, f.Symbol)
	}
	if strings.Join(syms, ",") != "AAA,BBB,CCC,ccc2" {
		t.Errorf("tie order %v", syms)
	}
}

func TestSpanOfParity(t *testing.T) {
	cases := []struct {
		json     string
		from, to string
		ok       bool
	}{
		{`{"period_from":"2023-05-01","period_to":"2023-05-31"}`, "2023-05", "2023-05", true},
		{`{"period_from":"2023-05-01"}`, "2023-05", "2023-05", true},
		{`{"period_to":"2023-05-01"}`, "", "2023-05", true},
		{`{"from":"2023-05-01","to":"2024-02-01"}`, "2023-05", "2024-02", true},
		{`{"from":"2023-05-01"}`, "2023-05", "2023-05", true},
		{`{"from":"May 2023"}`, "", "", false}, // from must match ^\d{4}-\d{2}
		{`{"month":"2023-05"}`, "2023-05", "2023-05", true},
		{`{"pay_month":"2023-05-15"}`, "2023-05", "2023-05", true},
		{`{"date":"2023-05-15"}`, "2023-05", "2023-05", true},
		{`{"period_end":"2023-05-31"}`, "2023-05", "2023-05", true},
		{`{"as_of":"2023-05-15"}`, "2023-05", "2023-05", true},
		{`{"start":"2023-05-15"}`, "2023-05", "2023-05", true},
		{`{"year":2023}`, "2023-01", "2023-12", true},
		{`{"year":"2023"}`, "2023-01", "2023-12", true},
		{`{"year":"20x3"}`, "", "", false},
		{`{"symbol":"AAA"}`, "", "", false},
		{`{}`, "", "", false},
	}
	for _, c := range cases {
		var f map[string]json.RawMessage
		if err := json.Unmarshal([]byte(c.json), &f); err != nil {
			t.Fatal(err)
		}
		from, to, ok := spanOf(f)
		if ok != c.ok || from != c.from || to != c.to {
			t.Errorf("spanOf(%s) = %q,%q,%v want %q,%q,%v", c.json, from, to, ok, c.from, c.to, c.ok)
		}
	}
}
