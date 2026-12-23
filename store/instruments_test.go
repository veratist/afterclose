package store

import (
	"encoding/json"
	"strings"
	"testing"
)

type instTestReply struct {
	Rows     []json.RawMessage `json:"rows"`
	Total    int               `json:"total"`
	Matched  int               `json:"matched"`
	AllTotal int               `json:"all_total"`
	AsOf     string            `json:"as_of"`
	Counts   []struct {
		Instrument string `json:"instrument"`
		Count      int    `json:"count"`
	} `json:"counts"`
}

func instReply(t *testing.T, body []byte) instTestReply {
	t.Helper()
	var v instTestReply
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("body %.300s: %v", body, err)
	}
	return v
}

func TestInstrumentsRoster(t *testing.T) {
	s, jobID := imported(t)
	body, err := s.Instruments("U88611452", 0, RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	v := instReply(t, body)
	if v.Total == 0 || v.Matched != v.Total || len(v.Rows) != v.Total {
		t.Fatalf("total %d matched %d len %d", v.Total, v.Matched, len(v.Rows))
	}
	if v.AllTotal != v.Total {
		t.Errorf("all_total %d want %d", v.AllTotal, v.Total)
	}
	// default order is symbol ascending
	var prev, got struct {
		Symbol string `json:"symbol"`
	}
	for i, raw := range v.Rows {
		got.Symbol = ""
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got.Symbol == "" {
			t.Fatalf("row %d has no symbol: %.120s", i, raw)
		}
		if i > 0 && got.Symbol < prev.Symbol {
			t.Errorf("order %q < %q at %d", got.Symbol, prev.Symbol, i)
		}
		prev.Symbol = got.Symbol
	}
	// q filters server-side; column term uses the displayed key
	first := prev.Symbol
	q := `symbol:"` + first + `"`
	f, err := s.Instruments("U88611452", 0, RowsQuery{Q: q, Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	fv := instReply(t, f)
	if fv.Matched < 1 || fv.Matched > fv.Total || fv.Total != v.Total {
		t.Errorf("filter matched %d total %d", fv.Matched, fv.Total)
	}
	// paging composes
	p, err := s.Instruments("U88611452", 0, RowsQuery{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	pv := instReply(t, p)
	if len(pv.Rows) != 1 || pv.Total != v.Total {
		t.Errorf("page total %d len %d", pv.Total, len(pv.Rows))
	}
	// job surface reads the same roster from stored reports
	jobBody, err := s.Instruments("", jobID, RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if jv := instReply(t, jobBody); jv.Total == 0 {
		t.Error("job instruments empty")
	}
}

func TestInstrumentsRosterWindowAndLiteral(t *testing.T) {
	s, _ := imported(t)
	const acct = "TESTINST"
	injectRows(t, s, acct, "holdings", "h|AAA", "2024-01-31",
		`{"symbol":"AAA","description":"Alpha","instrument":"Stocks","sector":"Tech","currency":"USD","as_of":"2024-01-31","market_value":123.4500,"unrealized_pnl":-0.2500}`)
	injectRows(t, s, acct, "symbol-pnl", "s|AAA", "2024-01-31",
		`{"symbol":"AAA","description":"Alpha","instrument":"Stocks","sector":"Tech","currency":"USD","is_open":true,"period_from":"2024-01-01","period_to":"2024-01-31","realized":1.00}`)
	injectRows(t, s, acct, "symbol-pnl", "s|BBB", "2024-02-29",
		`{"symbol":"BBB","description":"Beta","instrument":"ETFs","sector":"Energy","currency":"USD","period_from":"2024-02-01","period_to":"2024-02-29"}`)
	injectRows(t, s, acct, "symbol-pnl", "s|CCC", "2024-01-01",
		`{"symbol":"CCC","description":"Cash","instrument":"Cash","period_from":"2024-01-01","period_to":"2024-01-31"}`)
	injectRows(t, s, acct, "weights", "w1", "2024-01-31",
		`{"date":"2024-01-31","symbols":[{"symbol":"DDD"}]}`)
	injectRows(t, s, acct, "trades", "", "",
		`{"records":[{"symbol":"EEE","period_from":"2024-01-01","period_to":"2024-01-31"}]}`)

	body, err := s.Instruments(acct, 0, RowsQuery{Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	v := instReply(t, body)
	if v.Total != 4 || len(v.Rows) != 4 || v.AllTotal != 4 {
		t.Fatalf("all total %d rows %d all_total %d: %.300s", v.Total, len(v.Rows), v.AllTotal, body)
	}
	if !strings.Contains(string(body), "123.4500") ||
		!strings.Contains(string(body), "-0.2500") {
		t.Errorf("market literals not byte-verbatim: %.300s", body)
	}
	for _, raw := range v.Rows {
		var r struct {
			Symbol string `json:"symbol"`
		}
		json.Unmarshal(raw, &r)
		if r.Symbol == "CCC" {
			t.Error("Cash instrument entered the roster")
		}
	}

	// January: symbol-pnl and trades need CONTAINMENT; weights snapshot date overlaps.
	jan, err := s.Instruments(acct, 0, RowsQuery{From: "2024-01", To: "2024-01", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	jv := instReply(t, jan)
	if jv.Total != 3 || jv.AllTotal != 4 {
		t.Errorf("jan total %d all_total %d", jv.Total, jv.AllTotal)
	}
	syms := map[string]string{}
	for _, raw := range jv.Rows {
		var r struct {
			Symbol string  `json:"symbol"`
			IsOpen *string `json:"is_open"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		open := ""
		if r.IsOpen != nil {
			open = *r.IsOpen
		}
		syms[r.Symbol] = open
	}
	if _, ok := syms["BBB"]; ok {
		t.Error("February only symbol entered January roster")
	}
	if _, ok := syms["AAA"]; !ok {
		t.Error("January symbol missing")
	}
	if _, ok := syms["DDD"]; !ok {
		t.Error("January weights snapshot missing")
	}
	if _, ok := syms["EEE"]; !ok {
		t.Error("January trade fill missing")
	}

	// February: BBB's own period is contained, status is closed (no holdings, no is_open).
	feb, err := s.Instruments(acct, 0, RowsQuery{From: "2024-02", To: "2024-02", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	fv := instReply(t, feb)
	if fv.Total != 1 || len(fv.Rows) != 1 {
		t.Fatalf("feb total %d len %d", fv.Total, len(fv.Rows))
	}
	var fr struct {
		Symbol string `json:"symbol"`
		IsOpen string `json:"is_open"`
	}
	if err := json.Unmarshal(fv.Rows[0], &fr); err != nil {
		t.Fatal(err)
	}
	if fr.Symbol != "BBB" || fr.IsOpen != "closed" {
		t.Errorf("feb row %+v", fr)
	}

	// q with column term + paging + sort
	q, err := s.Instruments(acct, 0, RowsQuery{Q: `symbol:"AAA"`, Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if qv := instReply(t, q); qv.Matched != 1 || qv.Total != 4 {
		t.Errorf("symbol filter matched %d total %d", qv.Matched, qv.Total)
	}
	desc, err := s.Instruments(acct, 0, RowsQuery{Sort: "symbol", Dir: "desc", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	dv := instReply(t, desc)
	var head struct{ Symbol string }
	json.Unmarshal(dv.Rows[0], &head)
	if head.Symbol != "EEE" {
		t.Errorf("desc head %q, want EEE", head.Symbol)
	}

	// filter-menu values see the window roster and respect q
	vals, err := s.InstrumentValues(acct, 0, "symbol", "2024-01", "2024-01", "ee")
	if err != nil {
		t.Fatal(err)
	}
	var vv struct {
		Values   []ValueCount `json:"values"`
		Distinct int          `json:"distinct"`
	}
	if err := json.Unmarshal(vals, &vv); err != nil {
		t.Fatal(err)
	}
	if vv.Distinct != 1 || len(vv.Values) != 1 || vv.Values[0].V != "EEE" {
		t.Errorf("values %+v", vv)
	}
}
