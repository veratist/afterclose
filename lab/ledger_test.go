package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/heshiming/afterclose/parse"
)

func dec(s string) Dec {
	d, err := ParseDec(s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestDecArithmetic(t *testing.T) {
	if got := dec("-401.50").Text(); got != "-401.5" {
		t.Errorf("text %q", got)
	}
	if got := dec("2.0075").Mul(dec("0.25")).Text(); got != "0.501875" {
		t.Errorf("mul %q", got)
	}
	div := func(a, b string) Dec {
		d, err := dec(a).Div(dec(b))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if got := div("1", "3"); got.Text() != "0.333333333" {
		t.Errorf("div %q", got.Text())
	}
	if got := div("2", "3"); got.Text() != "0.666666667" {
		t.Errorf("div round %q", got.Text())
	}
	if got := div("-2", "3"); got.Text() != "-0.666666667" {
		t.Errorf("div sign %q", got.Text())
	}
	// half away from zero at 1e-9
	if got := dec("0.000000003").Mul(dec("0.5")); got.Text() != "0.000000002" {
		t.Errorf("mul round %q", got.Text())
	}
	if got := dec("-0.000000003").Mul(dec("0.5")); got.Text() != "-0.000000002" {
		t.Errorf("mul round neg %q", got.Text())
	}
	if got := RatioText(0.5); got != "0.5" {
		t.Errorf("ratio %q", got)
	}
	if got := RatioText(1.0 / 3.0); got != "0.333333" {
		t.Errorf("ratio %q", got)
	}
	if got := RatioText(12); got != "12" {
		t.Errorf("ratio %q", got)
	}
	if _, err := ParseDec("1e3"); err == nil {
		t.Error("exponent should be rejected")
	}
	var d Dec
	if err := json.Unmarshal([]byte(`"12.50"`), &d); err != nil || d.Text() != "12.5" {
		t.Errorf("unmarshal %q %v", d.Text(), err)
	}
}

func mk(acct, sym, ts, role, code string, qty, proceeds, comm, realized string) Fill {
	f := Fill{Account: acct, Symbol: sym, ExecTS: ts, Date: ts[:10],
		Role: role, Code: code, AssetCategory: "Stocks", Exchange: "SMART",
		Currency: "USD", OrderType: "LMT"}
	set := func(dst *Dec, has *bool, s string) {
		if s == "" {
			return
		}
		*dst, *has = dec(s), true
	}
	set(&f.Qty, &f.HasQty, qty)
	set(&f.Proceeds, &f.HasProceeds, proceeds)
	set(&f.Comm, &f.HasComm, comm)
	set(&f.Basis, &f.HasBasis, "100")
	set(&f.Realized, &f.HasRealized, realized)
	set(&f.Price, &f.HasPrice, "10")
	set(&f.Mult, &f.HasMult, "1")
	f.Key = acct + "|" + ts
	return f
}

func TestEpisodeUnderlying(t *testing.T) {
	e := mk("A", "ACME 18SEP26 650 C", "2026-01-05T09:31:00", "entry", "O", "1", "-20", "-1", "0")
	x := mk("A", "ACME 18SEP26 650 C", "2026-01-05T10:15:00", "exit", "C", "-1", "30", "-1", "9")
	z := mk("A", "BETA", "2026-01-05T09:31:00", "entry", "O", "1", "-20", "-1", "0")
	zz := mk("A", "BETA", "2026-01-05T10:15:00", "exit", "C", "-1", "30", "-1", "9")
	for _, f := range []*Fill{&e, &x} {
		f.Underlying, f.AssetCategory = "ACME", "Options"
	}
	l := Build([]Fill{e, x, z, zz})
	if l.Episodes[0].Underlying != "ACME" || l.Episodes[1].Underlying != "" {
		t.Errorf("episode underlying %q %q",
			l.Episodes[0].Underlying, l.Episodes[1].Underlying)
	}
	if l.Coverage.MissingFields["underlying"] != 2 {
		t.Errorf("missing underlying %d", l.Coverage.MissingFields["underlying"])
	}
}

func TestEpisodeScaleInAndClose(t *testing.T) {
	l := Build([]Fill{
		mk("A", "ACME", "2026-01-05T09:31:00", "entry", "O", "2", "-20", "-1", "0"),
		mk("A", "ACME", "2026-01-05T09:45:00", "entry", "O", "3", "-31", "-1", "0"),
		mk("A", "ACME", "2026-01-05T10:15:00", "exit", "C", "-5", "60", "-1", "7.5"),
	})
	if len(l.Episodes) != 1 {
		t.Fatalf("episodes %d", len(l.Episodes))
	}
	ep := l.Episodes[0]
	if ep.Status != "closed" || ep.Side != "long" ||
		ep.EntryFills != 2 || ep.ExitFills != 1 {
		t.Errorf("episode %+v", ep)
	}
	// qty = entry-side abs sum, notional = Σ|proceeds| on entries.
	if ep.Qty.Text() != "5" || ep.EntryNotional.Text() != "51" ||
		ep.Realized.Text() != "7.5" || ep.Commission.Text() != "-3" {
		t.Errorf("numbers qty=%s notional=%s realized=%s comm=%s",
			ep.Qty.Text(), ep.EntryNotional.Text(), ep.Realized.Text(),
			ep.Commission.Text())
	}
	if !ep.RealizedKnown {
		t.Error("realized should be known")
	}
	// 2026-01-05 is a Monday; 09:31 = minute 571, hour 9.
	if ep.EntryMin == nil || *ep.EntryMin != 571 || ep.EntryHour == nil ||
		*ep.EntryHour != 9 || ep.EntryWeekday == nil || *ep.EntryWeekday != 1 {
		t.Errorf("entry clock %+v", ep)
	}
	if ep.ExitMin == nil || *ep.ExitMin != 615 {
		t.Errorf("exit min %v", ep.ExitMin)
	}
	if ep.HoldSeconds == nil || *ep.HoldSeconds != 44*60 {
		t.Errorf("hold %v", ep.HoldSeconds)
	}
}

func TestEpisodePartialExitMarkerAndOpen(t *testing.T) {
	l := Build([]Fill{
		mk("A", "ACME", "2026-01-05T09:30:00", "entry", "O", "4", "-40", "-1", "0"),
		mk("A", "ACME", "2026-01-05T10:00:00", "exit", "C", "-1", "10", "-1", "1"),
		mk("A", "ACME", "2026-01-06T10:00:00", "marker", "A;C", "-3", "30", "-1", "3"),
		mk("A", "ACME", "2026-01-07T09:30:00", "entry", "O", "1", "-10", "0", "0"),
	})
	if len(l.Episodes) != 2 {
		t.Fatalf("episodes %d", len(l.Episodes))
	}
	closed, open := l.Episodes[0], l.Episodes[1]
	if closed.Status != "closed" || closed.ExitFills != 2 ||
		closed.Realized.Text() != "4" || closed.Commission.Text() != "-3" {
		t.Errorf("closed %+v", closed)
	}
	if open.Status != "open" || open.ExitTS != nil || open.HoldSeconds != nil ||
		open.RealizedKnown {
		t.Errorf("open %+v", open)
	}
	if l.Coverage.Markers != 1 || l.Coverage.OpenEpisodes != 1 {
		t.Errorf("coverage %+v", l.Coverage)
	}
}

func TestEpisodeFlipAndLeftCensored(t *testing.T) {
	l := Build([]Fill{
		mk("A", "ACME", "2026-01-05T09:30:00", "entry", "O", "2", "-20", "-1", "0"),
		// Sell 3 closes the long 2 and opens a short 1; its printed realized
		// belongs to the closed long episode, its commission too.
		mk("A", "ACME", "2026-01-05T10:00:00", "exit", "C", "-3", "33", "-2", "10"),
		// Sell with no open lot: closes a carried-in long, left-censored.
		mk("B", "BETA", "2026-01-05T11:00:00", "exit", "C", "-5", "55", "-1", "4"),
		// Transfer is excluded and counted.
		mk("A", "ACME", "2026-01-06T09:30:00", "transfer", "IA", "1", "0", "0", "0"),
	})
	var long, short, censored *Episode
	for i := range l.Episodes {
		ep := &l.Episodes[i]
		switch ep.Account + ":" + ep.Status {
		case "A:closed":
			long = ep
		case "A:open":
			short = ep
		case "B:left_censored":
			censored = ep
		}
	}
	if long == nil || short == nil || censored == nil {
		t.Fatalf("episodes %+v", l.Episodes)
	}
	if long.Realized.Text() != "10" || long.Commission.Text() != "-3" {
		t.Errorf("flip closer %+v", long)
	}
	if short.Side != "short" || short.Qty.Text() != "1" ||
		short.Commission.Text() != "0" || short.Realized.Text() != "0" {
		t.Errorf("flip opener %+v", short)
	}
	if censored.Side != "long" || censored.EntryTS != nil ||
		censored.EntryMin != nil || censored.HoldSeconds != nil ||
		censored.Realized.Text() != "4" || !censored.RealizedKnown ||
		censored.Qty.Text() != "5" {
		t.Errorf("censored %+v", censored)
	}
	if l.Coverage.TransfersExcluded != 1 {
		t.Errorf("transfer count %+v", l.Coverage)
	}
	if l.Coverage.LeftCensored != 1 {
		t.Errorf("coverage %+v", l.Coverage)
	}
}

func TestFilterFills(t *testing.T) {
	fs := []Fill{
		{Date: "2026-01-05", Symbol: "A", AssetCategory: "Stocks"},
		{Date: "2026-01-06", Symbol: "B", AssetCategory: "Options"},
		{Date: "2026-01-07", Symbol: "A", AssetCategory: "Stocks"},
	}
	got := FilterFills(fs, "2026-01-05", "2026-01-06", "A", "Stocks")
	if len(got) != 1 || got[0].Date != "2026-01-05" {
		t.Errorf("filter %+v", got)
	}
	if got := FilterFills(fs, "", "", "B", ""); len(got) != 1 || got[0].Symbol != "B" {
		t.Errorf("symbol filter %+v", got)
	}
}

// fillsFromReport lifts a report's top-level records[] into lab fills the
// way the server does, so the reconciliation gate runs on real fixtures.
func fillsFromReport(t *testing.T, rep []byte) []Fill {
	t.Helper()
	var doc struct {
		Records []map[string]json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(rep, &doc); err != nil {
		t.Fatal(err)
	}
	text := func(m map[string]json.RawMessage, k string) string {
		v := m[k]
		if len(v) == 0 || string(v) == "null" {
			return ""
		}
		if v[0] == '"' {
			var s string
			json.Unmarshal(v, &s)
			return s
		}
		return string(v)
	}
	var out []Fill
	for i, r := range doc.Records {
		ts := text(r, "stamp")
		row := FillRow{
			Account: text(r, "account"), Key: text(r, "fill_key"),
			JobID: 1, Seq: int64(i), ExecTS: ts,
			Symbol: text(r, "symbol"), AssetCategory: text(r, "asset_category"),
			Exchange: text(r, "exchange"), Currency: text(r, "currency"),
			Role: text(r, "role"), Forex: text(r, "forex") == "true",
			OrderType: text(r, "order_type"), TradeID: text(r, "trade_id"),
			ExecID: text(r, "exec_id"), OrderID: text(r, "order_id"),
			Model: text(r, "model"), Underlying: text(r, "underlying"),
			Code: text(r, "code"),
			Qty:  text(r, "quantity"), Price: text(r, "price"),
			ClosePrice: text(r, "close_price"), Proceeds: text(r, "proceeds"),
			Comm: text(r, "comm"), Basis: text(r, "basis"),
			Realized: text(r, "realized"), Multiplier: text(r, "multiplier"),
		}
		if len(ts) >= 10 {
			row.Date = ts[:10]
		}
		f, err := ParseFill(row)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func TestReconcileFixtures(t *testing.T) {
	for _, name := range []string{
		"U63921102_202208_202208.csv",
		"U88611452_20220101_20221016.csv",
		"flex_sample.xml",
	} {
		b, err := os.ReadFile(filepath.Join("..", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		res, err := parse.Run([][]byte{b}, []string{"trades"})
		if err != nil {
			t.Fatal(err)
		}
		rep := res.Targets["trades"]
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(rep, &doc); err != nil {
			t.Fatal(err)
		}
		var rp struct {
			Total     json.RawMessage `json:"total"`
			CloseRows int             `json:"close_rows"`
		}
		if err := json.Unmarshal(doc["realized_pnl"], &rp); err != nil {
			t.Fatal(err)
		}
		var transfers, unclassified int
		json.Unmarshal(doc["transfers"], &transfers)
		json.Unmarshal(doc["unclassified_fills"], &unclassified)

		fills := fillsFromReport(t, rep)
		led := Build(fills)
		sum := Dec{}
		closed := 0
		for _, ep := range led.Episodes {
			sum = sum.Add(ep.Realized)
		}
		for _, f := range fills {
			if _, ok := printedRev(f); ok {
				closed++
			}
		}
		want := dec(string(rp.Total))
		if sum.Cmp(want) != 0 {
			t.Errorf("%s: realized %s != report %s", name, sum.Text(), want.Text())
		}
		if closed != rp.CloseRows {
			t.Errorf("%s: close rows %d != %d", name, closed, rp.CloseRows)
		}
		if led.Coverage.TransfersExcluded != transfers {
			t.Errorf("%s: transfers %d != %d", name,
				led.Coverage.TransfersExcluded, transfers)
		}
		if led.Coverage.Unclassified != unclassified {
			t.Errorf("%s: unclassified %d != %d", name,
				led.Coverage.Unclassified, unclassified)
		}
	}
}
