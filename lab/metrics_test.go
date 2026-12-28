package lab

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	if n := TradingDays("2024-11-01", "2026-12-23"); n != 537 {
		t.Fatalf("window trading days %d, want 537", n)
	}
	closed := []string{
		"2024-01-15", // MLK
		"2024-02-19", // Presidents
		"2024-03-29", // Good Friday
		"2024-05-27", // Memorial
		"2024-06-19", // Juneteenth
		"2024-07-04", // Independence
		"2024-09-02", // Labor
		"2024-11-28", // Thanksgiving
		"2024-12-25", // Christmas
		"2025-01-01", // New Year
		"2025-01-09", // unscheduled
		"2018-12-05", // unscheduled
		"2021-12-24", // Christmas observed (Sat)
		"2021-12-31", // New Year 2022 observed (Sat)
		"2022-06-20", // Juneteenth observed (Sun)
		"2023-06-19", // Juneteenth
	}
	for _, d := range closed {
		tm, _ := time.Parse("2006-01-02", d)
		if IsTradingDay(tm) {
			t.Errorf("%s should be closed", d)
		}
	}
	open := []string{
		"2024-03-28", "2024-06-18", "2024-11-29", "2025-01-02",
		"2021-06-18", // Juneteenth not observed before 2022
		"2022-01-03", "2023-01-03",
	}
	for _, d := range open {
		tm, _ := time.Parse("2006-01-02", d)
		if !IsTradingDay(tm) {
			t.Errorf("%s should be open", d)
		}
	}
	if TradingDays("2026-01-09", "2026-01-05") != 0 {
		t.Error("reversed window should be 0")
	}
}

func iptr(v int) *int       { return &v }
func i64ptr(v int64) *int64 { return &v }
func sptr(v string) *string { return &v }

func newEp(sym, side, status string, realized, notional, comm string) Episode {
	return Episode{
		Account: "A", Symbol: sym, AssetCategory: "Stocks",
		Exchange: "SMART", Currency: "USD", Side: side, Status: status,
		Qty: dec("1"), EntryNotional: dec(notional), Realized: dec(realized),
		Commission: dec(comm), EntryOrderTypes: []string{},
		ExitOrderTypes: []string{}, Fills: []FillRef{},
	}
}

func TestReportSummary(t *testing.T) {
	e1 := newEp("AAA", "long", "closed", "100", "1000", "-2")
	e1.HoldSeconds = i64ptr(3600)
	e1.EntryHour = iptr(9)
	e1.EntryWeekday = iptr(1)
	e1.EntryOrderTypes = []string{"market"}
	e2 := newEp("AAA", "long", "closed", "-50", "500", "-1")
	e2.HoldSeconds = i64ptr(1800)
	e2.EntryHour = iptr(9)
	e2.EntryWeekday = iptr(1)
	e2.EntryOrderTypes = []string{"limit"}
	e3 := newEp("BBB", "short", "open", "0", "200", "0")
	e3.EntryHour = iptr(10)
	e3.EntryWeekday = iptr(2)
	cap := dec("10000")
	rep := BuildReport([]Episode{e1, e2, e3}, ReportOpts{
		From: "2026-01-05", To: "2026-01-05",
		Capital: &cap, CapitalSource: "capital",
	})
	s := rep.Summary
	if s.Trades != 3 || s.Wins != 1 || s.Losses != 1 {
		t.Errorf("counts %+v", s)
	}
	if s.Realized.Text() != "50" || s.Commission.Text() != "-3" {
		t.Errorf("totals realized=%s comm=%s", s.Realized.Text(), s.Commission.Text())
	}
	if got := s.WinRate.String(); got != "0.5" {
		t.Errorf("win_rate %s", got)
	}
	if s.AvgWin == nil || s.AvgWin.Text() != "100" {
		t.Errorf("avg_win %v", s.AvgWin)
	}
	if s.AvgLoss == nil || s.AvgLoss.Text() != "-50" {
		t.Errorf("avg_loss %v", s.AvgLoss)
	}
	if s.ProfitFactor.String() != "2" || s.Payoff.String() != "2" {
		t.Errorf("pf=%v payoff=%v", s.ProfitFactor, s.Payoff)
	}
	if s.Expectancy == nil || s.Expectancy.Text() != "16.666666667" {
		t.Errorf("expectancy %v", s.Expectancy)
	}
	if s.AvgHoldSeconds.String() != "2700" {
		t.Errorf("avg hold %v", s.AvgHoldSeconds)
	}
	if s.LongTrades != 2 || s.ShortTrades != 1 || s.LongShare.String() != "0.666667" {
		t.Errorf("side counts %d %d share %v", s.LongTrades, s.ShortTrades, s.LongShare)
	}
	if s.LongWinRate.String() != "0.5" || s.ShortWinRate != nil {
		t.Errorf("side win rates %v %v", s.LongWinRate, s.ShortWinRate)
	}
	if s.RuntimeDays != 1 || s.TradesPerDay.String() != "3" {
		t.Errorf("runtime %d tpd %v", s.RuntimeDays, s.TradesPerDay)
	}
	if s.BestTrade == nil || s.BestTrade.Text() != "100" ||
		s.WorstTrade == nil || s.WorstTrade.Text() != "-50" {
		t.Errorf("extremes %v %v", s.BestTrade, s.WorstTrade)
	}
	if s.Turnover.String() != "0.17" {
		t.Errorf("turnover %v", s.Turnover)
	}
	if len(rep.Basis) != 6 ||
		rep.Basis[4] != "annualization 252; rf 0" ||
		rep.Basis[5] != "capital: explicit 10000" {
		t.Errorf("basis %v", rep.Basis)
	}
	// JSON: ratios raw numbers, exact money literals, nulls preserved.
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		`"win_rate":0.5`, `"realized":50`, `"expectancy":16.666666667`,
		`"profit_factor":2`, `"turnover":0.17`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("json missing %s: %.240s", want, js)
		}
	}
	// No losses -> null ratio fields, never 0-filled.
	onlyWin := newEp("AAA", "long", "closed", "10", "100", "0")
	rep2 := BuildReport([]Episode{onlyWin}, ReportOpts{From: "2026-01-05", To: "2026-01-05"})
	b2, _ := json.Marshal(rep2)
	if !strings.Contains(string(b2), `"profit_factor":null`) ||
		!strings.Contains(string(b2), `"avg_loss":null`) ||
		!strings.Contains(string(b2), `"win_rate":1`) {
		t.Errorf("nulls: %.200s", b2)
	}
	if rep2.Summary.Turnover != nil {
		t.Error("turnover should be null without capital")
	}
	if rep2.Equity.CapitalBase.Source != "none" || rep2.Equity.Points != nil {
		t.Errorf("unknown capital equity %+v", rep2.Equity)
	}
	if rep2.Equity.MonthlyReturns != nil || rep2.Equity.CAGR != nil {
		t.Errorf("unknown capital ratios should be null: %+v", rep2.Equity)
	}
}

func TestEquityMetrics(t *testing.T) {
	e1 := newEp("AAA", "long", "closed", "100", "1000", "0")
	e1.EntryTS = sptr("2026-01-05T09:30:00")
	e1.ExitTS = sptr("2026-01-06T10:00:00")
	e2 := newEp("AAA", "long", "closed", "-200", "1000", "0")
	e2.EntryTS = sptr("2026-01-07T09:30:00")
	e2.ExitTS = sptr("2026-01-08T11:00:00")
	cap := dec("1000")
	rep := BuildReport([]Episode{e1, e2}, ReportOpts{
		From: "2026-01-05", To: "2026-01-09",
		Capital: &cap, CapitalSource: "capital",
	})
	eq := rep.Equity
	if len(eq.Points) != 5 {
		t.Fatalf("points %d", len(eq.Points))
	}
	want := []string{"1000", "1100", "1100", "900", "900"}
	for i, p := range eq.Points {
		if p.Equity.Text() != want[i] {
			t.Errorf("point %d %s != %s", i, p.Equity.Text(), want[i])
		}
	}
	if got := eq.Drawdown.MaxPct.String(); got != "-18.181818" {
		t.Errorf("max dd %s", got)
	}
	if eq.Drawdown.PeakDate != "2026-01-06" || eq.Drawdown.TroughDate != "2026-01-08" {
		t.Errorf("dd dates %+v", eq.Drawdown)
	}
	if eq.Drawdown.RecoveryDays != nil {
		t.Errorf("should not have recovered: %v", *eq.Drawdown.RecoveryDays)
	}
	if len(eq.MonthlyReturns) != 1 || eq.MonthlyReturns[0].Year != 2026 ||
		eq.MonthlyReturns[0].Month != 1 || eq.MonthlyReturns[0].RetPct.String() != "-10" {
		t.Errorf("monthly %+v", eq.MonthlyReturns)
	}
	if len(eq.AnnualReturns) != 1 || eq.AnnualReturns[0].RetPct.String() != "-10" {
		t.Errorf("annual %+v", eq.AnnualReturns)
	}
	if eq.CAGR.String() != "-0.999546" || eq.VolAnnualized.String() != "1.621202" ||
		eq.Sharpe.String() != "-2.543567" || eq.Sortino.String() != "-3.194683" {
		t.Errorf("ratios cagr=%v vol=%v sharpe=%v sortino=%v",
			eq.CAGR, eq.VolAnnualized, eq.Sharpe, eq.Sortino)
	}
}

func TestEquityRecoveryAndOpenBooking(t *testing.T) {
	e1 := newEp("AAA", "long", "closed", "100", "1000", "0")
	e1.ExitTS = sptr("2026-01-06T10:00:00")
	e2 := newEp("AAA", "long", "closed", "-200", "1000", "0")
	e2.ExitTS = sptr("2026-01-07T10:00:00")
	e3 := newEp("AAA", "long", "closed", "250", "1000", "0")
	e3.ExitTS = sptr("2026-01-08T10:00:00")
	cap := dec("1000")
	rep := BuildReport([]Episode{e1, e2, e3}, ReportOpts{
		From: "2026-01-05", To: "2026-01-09",
		Capital: &cap, CapitalSource: "capital",
	})
	dd := rep.Equity.Drawdown
	if dd.RecoveryDays == nil || *dd.RecoveryDays != 1 {
		t.Errorf("recovery %+v", dd)
	}
	// Open episode with a partial exit books at its last exit fill date.
	op := newEp("BBB", "long", "open", "40", "400", "0")
	op.lastExit = "2026-01-08T12:00:00"
	op.ExitTS = nil
	// Open episode whose realized came from an opening event has no last
	// exit; it books on its last fill date.
	op2 := newEp("CCC", "long", "open", "15", "300", "0")
	op2.Fills = []FillRef{{ExecTS: "2026-01-08T09:30:00", Role: "unclassified"}}
	rep2 := BuildReport([]Episode{op, op2}, ReportOpts{
		From: "2026-01-07", To: "2026-01-09",
		Capital: &cap, CapitalSource: "capital",
	})
	pts := rep2.Equity.Points
	if len(pts) != 3 || pts[0].Equity.Text() != "1000" ||
		pts[1].Equity.Text() != "1055" || pts[2].Equity.Text() != "1055" {
		t.Errorf("open booking %+v", pts)
	}
}

func TestPerTradeReturns(t *testing.T) {
	eps := []Episode{
		newEp("A", "long", "closed", "100", "1000", "0"), // +10%
		newEp("A", "long", "closed", "-50", "500", "0"),  // -10%
		newEp("A", "long", "closed", "0", "200", "0"),    // 0%
		newEp("A", "long", "closed", "200", "100", "0"),  // +200%
		newEp("A", "long", "closed", "-150", "100", "0"), // -150%
		newEp("A", "long", "closed", "30", "0", "0"),     // excluded
	}
	ptr := perTradeReturns(eps)
	if ptr.Excluded != 1 || len(ptr.Bins) != 10 {
		t.Fatalf("ptr %+v", ptr)
	}
	want := []int{1, 0, 0, 0, 1, 1, 1, 0, 0, 1}
	for i, b := range ptr.Bins {
		if b.Count != want[i] {
			t.Errorf("bin %d count %d want %d", i, b.Count, want[i])
		}
	}
	b, _ := json.Marshal(ptr)
	var decoded struct {
		Bins []struct {
			Lo    any `json:"lo"`
			Hi    any `json:"hi"`
			Count int `json:"count"`
		} `json:"bins"`
		Excluded int `json:"excluded"`
	}
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	last := decoded.Bins[len(decoded.Bins)-1]
	if decoded.Bins[0].Lo != "≤-100" || decoded.Bins[0].Hi != float64(-100) ||
		last.Lo != float64(100) || last.Hi != ">100" {
		t.Errorf("bins json %s", b)
	}
}

func TestByDimension(t *testing.T) {
	e1 := newEp("AAA", "long", "closed", "10", "5000", "0")
	e1.Underlying = "AAA"
	e1.Exchange = ""
	e1.EntryHour = iptr(9)
	e1.EntryWeekday = iptr(1)
	e1.HoldSeconds = i64ptr(600)
	e1.EntryOrderTypes = []string{"limit", "market"}
	e2 := newEp("BBB", "long", "closed", "-5", "60000", "0")
	e2.Underlying = "AAA"
	e2.Exchange = ""
	e2.EntryHour = iptr(9)
	e2.EntryWeekday = iptr(1)
	e2.HoldSeconds = i64ptr(7200)
	e2.EntryOrderTypes = []string{"limit"}
	e3 := newEp("BBB", "short", "left_censored", "3", "0", "0")
	e3.Exchange = ""
	dims := buildDims([]Episode{e1, e2, e3})
	if len(dims) != len(dimNames) {
		t.Fatalf("dims %d", len(dims))
	}
	if !dims["exchange"].Missing || len(dims["exchange"].Rows) != 0 {
		t.Errorf("exchange should be missing: %+v", dims["exchange"])
	}
	sym := dims["symbol"].Rows
	if len(sym) != 2 || sym[0].Name != "AAA" || sym[0].Realized.Text() != "10" ||
		sym[1].Name != "BBB" || sym[1].Realized.Text() != "-2" {
		t.Errorf("symbol rows %+v", sym)
	}
	if rows := dims["entry_hour"].Rows; len(rows) != 1 ||
		rows[0].Name != "09:00" || rows[0].Trades != 2 {
		t.Errorf("entry_hour %+v", dims["entry_hour"])
	}
	if rows := dims["entry_weekday"].Rows; len(rows) != 1 || rows[0].Name != "Mon" {
		t.Errorf("weekday %+v", dims["entry_weekday"])
	}
	hb := dims["hold_bucket"].Rows
	if len(hb) != 2 {
		t.Errorf("hold rows %+v", hb)
	}
	sb := dims["size_bucket"].Rows
	if len(sb) != 2 || sb[0].Name != "<10k" || sb[1].Name != "50-150k" {
		t.Errorf("size rows %+v", sb)
	}
	ot := dims["order_type_entry"].Rows
	if len(ot) != 2 || ot[0].Name != "limit,market" ||
		ot[1].Name != "limit" || ot[1].Realized.Text() != "-5" {
		t.Errorf("order types %+v", ot)
	}
	if rows := dims["side"].Rows; len(rows) != 2 {
		t.Errorf("side rows %+v", rows)
	}
	if rows := dims["underlying"].Rows; len(rows) != 1 ||
		rows[0].Name != "AAA" || rows[0].Trades != 2 ||
		rows[0].Realized.Text() != "5" {
		t.Errorf("underlying rows %+v", rows)
	}
}

func TestResolveCapital(t *testing.T) {
	explicit := dec("250")
	v, src, asof := ResolveCapital(&explicit, []NavPoint{
		{Account: "A", Date: "2026-01-02", ClosingNav: dec("500.5")},
	}, "2026-01-05")
	if v.Text() != "250" || src != "capital" || asof != "" {
		t.Errorf("explicit %s %s %s", v.Text(), src, asof)
	}
	nav := []NavPoint{
		{Account: "A", Date: "2026-01-02", ClosingNav: dec("500.5")},
		{Account: "A", Date: "2026-01-05", ClosingNav: dec("300.25")},
		{Account: "B", Date: "2026-01-05", ClosingNav: dec("100")},
	}
	v, src, asof = ResolveCapital(nil, nav, "2026-01-06")
	if v.Text() != "900.75" || src != "nav" || asof != "2026-01-02" {
		t.Errorf("nav sum %s %s %s", v.Text(), src, asof)
	}
	v, src, asof = ResolveCapital(nil, nav, "2026-01-03")
	if v.Text() != "500.5" || src != "nav" || asof != "2026-01-02" {
		t.Errorf("nav before %s %s %s", v.Text(), src, asof)
	}
	v, src, _ = ResolveCapital(nil, nil, "2026-01-05")
	if v.Sign() != 0 || src != "none" {
		t.Errorf("none %s %s", v.Text(), src)
	}
}
