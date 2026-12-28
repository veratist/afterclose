package lab

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ratio holds a raw float and emits RatioText as a raw JSON number.
type Ratio struct{ v float64 }

func (r Ratio) MarshalJSON() ([]byte, error) { return []byte(RatioText(r.v)), nil }

func (r Ratio) String() string { return RatioText(r.v) }

func ratio(v float64) *Ratio { return &Ratio{v: v} }

// NavPoint is a closing NAV literal for default capital resolution.
type NavPoint struct {
	Account    string
	Date       string
	ClosingNav Dec
}

// ReportOpts configures one report build. From/To are the scope window;
// omitted bounds clamp to FirstFill/LastFill (the fills' exec-date span).
type ReportOpts struct {
	From, To       string
	FirstFill      string
	LastFill       string
	Capital        *Dec
	CapitalSource  string // nav | capital | none
	CapitalAsOf    string
	RF             float64
	PeriodsPerYear int
	Coverage       Coverage
}

// Report is the statement-backed trade report for one episode list:
// baseline and counterfactual share this single path.
type Report struct {
	Summary         Summary              `json:"summary"`
	Equity          Equity               `json:"equity"`
	PerTradeReturns PerTradeReturns      `json:"per_trade_returns"`
	ByDimension     map[string]DimResult `json:"by_dimension"`
	Basis           []string             `json:"basis"`
	Coverage        Coverage             `json:"coverage"`
}

type Summary struct {
	Trades         int    `json:"trades"`
	Realized       Dec    `json:"realized"`
	Commission     Dec    `json:"commission"`
	Wins           int    `json:"wins"`
	Losses         int    `json:"losses"`
	WinRate        *Ratio `json:"win_rate"`
	AvgWin         *Dec   `json:"avg_win"`
	AvgLoss        *Dec   `json:"avg_loss"`
	ProfitFactor   *Ratio `json:"profit_factor"`
	Expectancy     *Dec   `json:"expectancy"`
	Payoff         *Ratio `json:"payoff"`
	AvgHoldSeconds *Ratio `json:"avg_hold_seconds"`
	LongTrades     int    `json:"long_trades"`
	ShortTrades    int    `json:"short_trades"`
	LongShare      *Ratio `json:"long_share"`
	LongWinRate    *Ratio `json:"long_win_rate"`
	ShortWinRate   *Ratio `json:"short_win_rate"`
	TradesPerDay   *Ratio `json:"trades_per_day"`
	RuntimeDays    int    `json:"runtime_days"`
	BestTrade      *Dec   `json:"best_trade"`
	WorstTrade     *Dec   `json:"worst_trade"`
	Turnover       *Ratio `json:"turnover"`
}

type CapitalBase struct {
	Value  *Dec   `json:"value"`
	Source string `json:"source"`
	AsOf   string `json:"as_of,omitempty"`
}

type EquityPoint struct {
	Date   string `json:"date"`
	Equity Dec    `json:"equity"`
}

type Drawdown struct {
	MaxPct       *Ratio `json:"max_pct"`
	PeakDate     string `json:"peak_date,omitempty"`
	TroughDate   string `json:"trough_date,omitempty"`
	RecoveryDays *int   `json:"recovery_days"`
}

type MonthlyReturn struct {
	Year   int    `json:"year"`
	Month  int    `json:"month"`
	RetPct *Ratio `json:"ret_pct"`
}

type AnnualReturn struct {
	Year   int    `json:"year"`
	RetPct *Ratio `json:"ret_pct"`
}

type Equity struct {
	CapitalBase    CapitalBase     `json:"capital_base"`
	Points         []EquityPoint   `json:"points"`
	Drawdown       Drawdown        `json:"drawdown"`
	MonthlyReturns []MonthlyReturn `json:"monthly_returns"`
	AnnualReturns  []AnnualReturn  `json:"annual_returns"`
	CAGR           *Ratio          `json:"cagr"`
	VolAnnualized  *Ratio          `json:"vol_annualized"`
	Sharpe         *Ratio          `json:"sharpe"`
	Sortino        *Ratio          `json:"sortino"`
}

type ReturnBin struct {
	Lo    any `json:"lo"`
	Hi    any `json:"hi"`
	Count int `json:"count"`
}

type PerTradeReturns struct {
	Bins     []ReturnBin `json:"bins"`
	Excluded int         `json:"excluded"`
}

type DimRow struct {
	Name           string `json:"name"`
	Trades         int    `json:"trades"`
	Realized       Dec    `json:"realized"`
	WinRate        *Ratio `json:"win_rate"`
	Expectancy     *Dec   `json:"expectancy"`
	ProfitFactor   *Ratio `json:"profit_factor"`
	AvgHoldSeconds *Ratio `json:"avg_hold_seconds"`
}

type DimResult struct {
	Missing bool     `json:"missing,omitempty"`
	Rows    []DimRow `json:"rows"`
}

// ResolveCapital picks the report capital basis: an explicit literal wins;
// else the pass-through NAV points at or before from (member: its closing
// NAV; all: exact sum of member closing NAVs); else none.
func ResolveCapital(explicit *Dec, nav []NavPoint, from string) (Dec, string, string) {
	if explicit != nil {
		return *explicit, "capital", ""
	}
	sum := Dec{}
	asof := ""
	for _, p := range nav {
		if from != "" && p.Date > from {
			continue
		}
		sum = sum.Add(p.ClosingNav)
		if asof == "" || p.Date < asof {
			asof = p.Date
		}
	}
	if asof == "" {
		return Dec{}, "none", ""
	}
	return sum, "nav", asof
}

// agg accumulates one episode subset's statistics.
type agg struct {
	n, wins, losses int
	realized, comm  Dec
	notional        Dec
	winSum, lossSum Dec
	holdSum         int64
	holdN           int
}

func (a *agg) add(ep Episode) {
	a.n++
	a.realized = a.realized.Add(ep.Realized)
	a.comm = a.comm.Add(ep.Commission)
	a.notional = a.notional.Add(ep.EntryNotional)
	switch ep.Realized.Sign() {
	case 1:
		a.wins++
		a.winSum = a.winSum.Add(ep.Realized)
	case -1:
		a.losses++
		a.lossSum = a.lossSum.Add(ep.Realized)
	}
	if ep.HoldSeconds != nil {
		a.holdSum += *ep.HoldSeconds
		a.holdN++
	}
}

func (a *agg) winRate() *Ratio {
	d := a.wins + a.losses
	if d == 0 {
		return nil
	}
	return ratio(float64(a.wins) / float64(d))
}

func (a *agg) profitFactor() *Ratio {
	if a.losses == 0 || a.lossSum.IsZero() {
		return nil
	}
	return ratio(a.winSum.Float() / -a.lossSum.Float())
}

func (a *agg) avgWin() *Dec {
	if a.wins == 0 {
		return nil
	}
	v, err := a.winSum.Div(DecFromInt(int64(a.wins)))
	if err != nil {
		return nil
	}
	return &v
}

func (a *agg) avgLoss() *Dec {
	if a.losses == 0 {
		return nil
	}
	v, err := a.lossSum.Div(DecFromInt(int64(a.losses)))
	if err != nil {
		return nil
	}
	return &v
}

func (a *agg) expectancy() *Dec {
	if a.n == 0 {
		return nil
	}
	v, err := a.realized.Div(DecFromInt(int64(a.n)))
	if err != nil {
		return nil
	}
	return &v
}

func (a *agg) payoff() *Ratio {
	if a.wins == 0 || a.losses == 0 || a.lossSum.IsZero() {
		return nil
	}
	aw := a.winSum.Float() / float64(a.wins)
	al := -a.lossSum.Float() / float64(a.losses)
	if al <= 0 {
		return nil
	}
	return ratio(aw / al)
}

func (a *agg) avgHold() *Ratio {
	if a.holdN == 0 {
		return nil
	}
	return ratio(float64(a.holdSum) / float64(a.holdN))
}

// episodeSpan is the fill-date span of the scoped episodes.
func episodeSpan(eps []Episode) (first, last string) {
	add := func(ts string) {
		if len(ts) < 10 {
			return
		}
		d := ts[:10]
		if first == "" || d < first {
			first = d
		}
		if d > last {
			last = d
		}
	}
	for _, ep := range eps {
		if ep.EntryTS != nil {
			add(*ep.EntryTS)
		}
		if ep.ExitTS != nil {
			add(*ep.ExitTS)
		}
		add(ep.lastExit)
		for _, r := range ep.Fills {
			add(r.ExecTS)
		}
	}
	return first, last
}

// BuildReport builds one report over an episode list; money stays exact,
// ratios are RatioText, nulls stay null.
func BuildReport(eps []Episode, opts ReportOpts) Report {
	pfy := opts.PeriodsPerYear
	if pfy <= 0 {
		pfy = 252
	}
	start, end := opts.From, opts.To
	spanFirst, spanLast := episodeSpan(eps)
	if start == "" {
		start = opts.FirstFill
	}
	if start == "" {
		start = spanFirst
	}
	if end == "" {
		end = opts.LastFill
	}
	if end == "" {
		end = spanLast
	}
	runtimeDays := 0
	if start != "" && end != "" {
		runtimeDays = TradingDays(start, end)
	}

	var total agg
	var longA, shortA agg
	var best, worst *Dec
	for _, ep := range eps {
		total.add(ep)
		if ep.Side == "long" {
			longA.add(ep)
		} else if ep.Side == "short" {
			shortA.add(ep)
		}
		if best == nil || ep.Realized.Cmp(*best) > 0 {
			v := ep.Realized
			best = &v
		}
		if worst == nil || ep.Realized.Cmp(*worst) < 0 {
			v := ep.Realized
			worst = &v
		}
	}

	sum := Summary{
		Trades:         total.n,
		Realized:       total.realized,
		Commission:     total.comm,
		Wins:           total.wins,
		Losses:         total.losses,
		WinRate:        total.winRate(),
		AvgWin:         total.avgWin(),
		AvgLoss:        total.avgLoss(),
		ProfitFactor:   total.profitFactor(),
		Expectancy:     total.expectancy(),
		Payoff:         total.payoff(),
		AvgHoldSeconds: total.avgHold(),
		LongTrades:     longA.n,
		ShortTrades:    shortA.n,
		LongWinRate:    longA.winRate(),
		ShortWinRate:   shortA.winRate(),
		RuntimeDays:    runtimeDays,
		BestTrade:      best,
		WorstTrade:     worst,
	}
	if total.n > 0 {
		sum.LongShare = ratio(float64(longA.n) / float64(total.n))
	}
	if runtimeDays > 0 {
		sum.TradesPerDay = ratio(float64(total.n) / float64(runtimeDays))
	}

	eq := Equity{
		CapitalBase: CapitalBase{Source: opts.CapitalSource, AsOf: opts.CapitalAsOf},
	}
	if eq.CapitalBase.Source == "" {
		eq.CapitalBase.Source = "none"
	}
	hasCap := opts.Capital != nil && eq.CapitalBase.Source != "none"
	if hasCap {
		eq.CapitalBase.Value = opts.Capital
	}
	if hasCap && opts.Capital.Sign() > 0 && start != "" && end != "" {
		buildEquity(&eq, eps, *opts.Capital, start, end, opts.RF, pfy)
	}
	if hasCap {
		if total.n > 0 && opts.Capital.Sign() > 0 {
			sum.Turnover = ratio(total.notional.Float() / opts.Capital.Float())
		}
	}

	return Report{
		Summary:         sum,
		Equity:          eq,
		PerTradeReturns: perTradeReturns(eps),
		ByDimension:     buildDims(eps),
		Basis:           reportBasis(opts, pfy),
		Coverage:        opts.Coverage,
	}
}

func reportBasis(opts ReportOpts, pfy int) []string {
	rf := strconv.FormatFloat(opts.RF, 'f', -1, 64)
	capLine := "capital: none"
	if opts.Capital != nil && opts.CapitalSource != "none" {
		switch opts.CapitalSource {
		case "nav":
			capLine = "capital: statement NAV " + opts.Capital.Text()
			if opts.CapitalAsOf != "" {
				capLine += " as of " + opts.CapitalAsOf
			}
		default:
			capLine = "capital: explicit " + opts.Capital.Text()
		}
	}
	return []string{
		"realized-PnL basis; no mark-to-market",
		"period = fills executed in window",
		"money as printed; commissions included in realized",
		"timestamps on printed exchange clock",
		fmt.Sprintf("annualization %d; rf %s", pfy, rf),
		capLine,
	}
}

// buildEquity fills points, drawdown, returns and ratio metrics from the
// capital base and the realized booked on each episode's exit date.
func buildEquity(eq *Equity, eps []Episode, base Dec, start, end string, rf float64, pfy int) {
	t0, err0 := time.Parse("2006-01-02", start)
	t1, err1 := time.Parse("2006-01-02", end)
	if err0 != nil || err1 != nil || t1.Before(t0) {
		return
	}
	booked := map[string]Dec{}
	for _, ep := range eps {
		d := ""
		if ep.ExitTS != nil {
			d = (*ep.ExitTS)[:10]
		} else if len(ep.lastExit) >= 10 {
			d = ep.lastExit[:10]
		} else {
			// Open episode whose printed realized came from an opening
			// event: book on its last fill date.
			last := ""
			for _, r := range ep.Fills {
				if r.ExecTS > last {
					last = r.ExecTS
				}
			}
			if len(last) >= 10 {
				d = last[:10]
			}
		}
		if d == "" {
			continue
		}
		booked[d] = booked[d].Add(ep.Realized)
	}
	pts := []EquityPoint{}
	cur := base
	for d := t0; !d.After(t1); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		if v, ok := booked[ds]; ok {
			cur = cur.Add(v)
		}
		pts = append(pts, EquityPoint{Date: ds, Equity: cur})
	}
	eq.Points = pts
	if len(pts) == 0 {
		return
	}
	// Daily returns on the calendar grid: closed-market days carry 0.
	baseF := base.Float()
	prev := baseF
	ret := make([]float64, 0, len(pts))
	for _, p := range pts {
		cur := p.Equity.Float()
		r := 0.0
		if prev != 0 {
			r = (cur - prev) / prev
		}
		ret = append(ret, r)
		prev = cur
	}
	last := pts[len(pts)-1].Equity.Float()
	years := float64(len(pts)) / 365.25
	if years > 0 && baseF > 0 && last > 0 {
		eq.CAGR = ratio(math.Pow(last/baseF, 1/years) - 1)
	}
	if len(ret) >= 2 {
		mean := 0.0
		for _, r := range ret {
			mean += r
		}
		mean /= float64(len(ret))
		ss := 0.0
		for _, r := range ret {
			ss += (r - mean) * (r - mean)
		}
		std := math.Sqrt(ss / float64(len(ret)-1))
		eq.VolAnnualized = ratio(std * math.Sqrt(float64(pfy)))
		target := rf / float64(pfy)
		excess := mean - target
		if std > 0 {
			eq.Sharpe = ratio(excess / std * math.Sqrt(float64(pfy)))
		}
		down := 0.0
		for _, r := range ret {
			if r < target {
				down += (r - target) * (r - target)
			}
		}
		down = math.Sqrt(down / float64(len(ret)))
		if down > 0 {
			eq.Sortino = ratio(excess / down * math.Sqrt(float64(pfy)))
		}
	}
	eq.Drawdown = equityDrawdown(pts, base)
	eq.MonthlyReturns = monthlyReturns(pts, base)
	eq.AnnualReturns = annualReturns(pts, base)
}

func equityDrawdown(pts []EquityPoint, base Dec) Drawdown {
	peak := base
	peakDate := pts[0].Date
	maxDD, troughPeak := 0.0, 0.0
	trough, peakAt := -1, ""
	for i, p := range pts {
		eq := p.Equity.Float()
		if eq > peak.Float() {
			peak = p.Equity
			peakDate = p.Date
		}
		pf := peak.Float()
		if pf <= 0 {
			continue
		}
		dd := (eq - pf) / pf * 100
		if dd < maxDD {
			maxDD = dd
			trough = i
			troughPeak = pf
			peakAt = peakDate
		}
	}
	if trough < 0 {
		return Drawdown{MaxPct: ratio(0)}
	}
	dd := Drawdown{
		MaxPct:     ratio(maxDD),
		PeakDate:   peakAt,
		TroughDate: pts[trough].Date,
	}
	for j := trough + 1; j < len(pts); j++ {
		if pts[j].Equity.Float() >= troughPeak {
			d0, _ := time.Parse("2006-01-02", dd.TroughDate)
			d1, err := time.Parse("2006-01-02", pts[j].Date)
			if err == nil {
				days := int(d1.Sub(d0).Hours() / 24)
				dd.RecoveryDays = &days
			}
			break
		}
	}
	return dd
}

func monthlyReturns(pts []EquityPoint, base Dec) []MonthlyReturn {
	out := []MonthlyReturn{}
	prev := base.Float()
	cy, cm := 0, 0
	endEq := 0.0
	flush := func() {
		if cy == 0 {
			return
		}
		var rp *Ratio
		if prev > 0 {
			rp = ratio((endEq/prev - 1) * 100)
		}
		out = append(out, MonthlyReturn{Year: cy, Month: cm, RetPct: rp})
		prev = endEq
	}
	for _, p := range pts {
		t, err := time.Parse("2006-01-02", p.Date)
		if err != nil {
			continue
		}
		if cy == 0 {
			cy, cm = t.Year(), int(t.Month())
		} else if t.Year() != cy || int(t.Month()) != cm {
			flush()
			cy, cm = t.Year(), int(t.Month())
		}
		endEq = p.Equity.Float()
	}
	flush()
	return out
}

func annualReturns(pts []EquityPoint, base Dec) []AnnualReturn {
	out := []AnnualReturn{}
	prev := base.Float()
	cy := 0
	endEq := 0.0
	flush := func() {
		if cy == 0 {
			return
		}
		var rp *Ratio
		if prev > 0 {
			rp = ratio((endEq/prev - 1) * 100)
		}
		out = append(out, AnnualReturn{Year: cy, RetPct: rp})
		prev = endEq
	}
	for _, p := range pts {
		t, err := time.Parse("2006-01-02", p.Date)
		if err != nil {
			continue
		}
		if cy == 0 {
			cy = t.Year()
		} else if t.Year() != cy {
			flush()
			cy = t.Year()
		}
		endEq = p.Equity.Float()
	}
	flush()
	return out
}

func perTradeReturns(eps []Episode) PerTradeReturns {
	bins := []ReturnBin{
		{Lo: "≤-100", Hi: -100.0},
		{Lo: -100.0, Hi: -50.0},
		{Lo: -50.0, Hi: -25.0},
		{Lo: -25.0, Hi: -10.0},
		{Lo: -10.0, Hi: 0.0},
		{Lo: 0.0, Hi: 10.0},
		{Lo: 10.0, Hi: 25.0},
		{Lo: 25.0, Hi: 50.0},
		{Lo: 50.0, Hi: 100.0},
		{Lo: 100.0, Hi: ">100"},
	}
	excluded := 0
	for _, ep := range eps {
		if ep.EntryNotional.Sign() <= 0 {
			excluded++
			continue
		}
		p := ep.Realized.Float() / ep.EntryNotional.Float() * 100
		idx := 0
		switch {
		case p <= -100:
			idx = 0
		case p < -50:
			idx = 1
		case p < -25:
			idx = 2
		case p < -10:
			idx = 3
		case p < 0:
			idx = 4
		case p < 10:
			idx = 5
		case p < 25:
			idx = 6
		case p < 50:
			idx = 7
		case p <= 100:
			idx = 8
		default:
			idx = 9
		}
		bins[idx].Count++
	}
	return PerTradeReturns{Bins: bins, Excluded: excluded}
}

var dimNames = []string{
	"symbol", "underlying", "asset_category", "exchange", "side",
	"entry_hour", "entry_weekday", "hold_bucket", "size_bucket",
	"order_type_entry",
}

func buildDims(eps []Episode) map[string]DimResult {
	out := make(map[string]DimResult, len(dimNames))
	for _, dim := range dimNames {
		groups := map[string]*agg{}
		for _, ep := range eps {
			v, ok := dimValue(ep, dim)
			if !ok {
				continue
			}
			g := groups[v]
			if g == nil {
				g = &agg{}
				groups[v] = g
			}
			g.add(ep)
		}
		if len(groups) == 0 {
			out[dim] = DimResult{Missing: true, Rows: []DimRow{}}
			continue
		}
		rows := make([]DimRow, 0, len(groups))
		for name, g := range groups {
			rows = append(rows, DimRow{
				Name:           name,
				Trades:         g.n,
				Realized:       g.realized,
				WinRate:        g.winRate(),
				Expectancy:     g.expectancy(),
				ProfitFactor:   g.profitFactor(),
				AvgHoldSeconds: g.avgHold(),
			})
		}
		sort.Slice(rows, func(i, j int) bool {
			if c := rows[i].Realized.Cmp(rows[j].Realized); c != 0 {
				return c > 0
			}
			if rows[i].Trades != rows[j].Trades {
				return rows[i].Trades > rows[j].Trades
			}
			return rows[i].Name < rows[j].Name
		})
		out[dim] = DimResult{Rows: rows}
	}
	return out
}

func dimValue(ep Episode, dim string) (string, bool) {
	switch dim {
	case "symbol":
		return ep.Symbol, ep.Symbol != ""
	case "underlying":
		return ep.Underlying, ep.Underlying != ""
	case "asset_category":
		return ep.AssetCategory, ep.AssetCategory != ""
	case "exchange":
		return ep.Exchange, ep.Exchange != ""
	case "side":
		return ep.Side, ep.Side != ""
	case "entry_hour":
		if ep.EntryHour == nil {
			return "", false
		}
		return fmt.Sprintf("%02d:00", *ep.EntryHour), true
	case "entry_weekday":
		if ep.EntryWeekday == nil {
			return "", false
		}
		return weekdayName(*ep.EntryWeekday), true
	case "hold_bucket":
		if ep.HoldSeconds == nil {
			return "", false
		}
		return holdBucket(*ep.HoldSeconds), true
	case "size_bucket":
		if ep.EntryNotional.Sign() <= 0 {
			return "", false
		}
		return sizeBucket(ep.EntryNotional), true
	case "order_type_entry":
		if len(ep.EntryOrderTypes) == 0 {
			return "", false
		}
		return strings.Join(ep.EntryOrderTypes, ","), true
	}
	return "", false
}

func weekdayName(wd int) string {
	names := [...]string{"", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	if wd < 1 || wd > 7 {
		return ""
	}
	return names[wd]
}

func holdBucket(sec int64) string {
	switch {
	case sec < 900:
		return "<15m"
	case sec < 3600:
		return "15m-1h"
	case sec < 14400:
		return "1-4h"
	case sec < 86400:
		return "4h-1d"
	}
	return "1d+"
}

func sizeBucket(v Dec) string {
	f := v.Float()
	switch {
	case f < 10000:
		return "<10k"
	case f < 50000:
		return "10-50k"
	case f < 150000:
		return "50-150k"
	case f < 500000:
		return "150-500k"
	}
	return "500k+"
}
