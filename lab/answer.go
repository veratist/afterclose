package lab

import "sort"

// AnswerScope echoes the resolved request scope.
type AnswerScope struct {
	Account    string `json:"account"`
	From       string `json:"from"`
	To         string `json:"to"`
	Instrument string `json:"instrument"`
	AssetClass string `json:"asset_class"`
}

type SnapshotCoverage struct {
	RawRows       int `json:"raw_rows"`
	DupDropped    int `json:"dup_dropped"`
	CrossDropped  int `json:"cross_dropped"`
	PrekitSkipped int `json:"prekit_skipped"`
}

type AnswerCoverage struct {
	Coverage
	Snapshot        SnapshotCoverage `json:"snapshot"`
	RuleUnknown     int              `json:"rule_unknown"`
	SequenceDropped int              `json:"sequence_dropped"`
}

// Delta is counterfactual − baseline; money exact, ratios raw-diff formatted.
type Delta struct {
	Realized       Dec    `json:"realized"`
	Trades         int    `json:"trades"`
	WinRate        *Ratio `json:"win_rate"`
	ProfitFactor   *Ratio `json:"profit_factor"`
	Expectancy     *Dec   `json:"expectancy"`
	AvgWin         *Dec   `json:"avg_win"`
	AvgLoss        *Dec   `json:"avg_loss"`
	Turnover       *Ratio `json:"turnover"`
	TradesPerDay   *Ratio `json:"trades_per_day"`
	Sharpe         *Ratio `json:"sharpe"`
	Sortino        *Ratio `json:"sortino"`
	VolAnnualized  *Ratio `json:"vol_annualized"`
	CAGR           *Ratio `json:"cagr"`
	MaxDrawdownPct *Ratio `json:"max_drawdown_pct"`
}

type Affected struct {
	TradesDropped           int    `json:"trades_dropped"`
	TradesChanged           int    `json:"trades_changed"`
	RealizedDropped         Dec    `json:"realized_dropped"`
	RealizedChanged         Dec    `json:"realized_changed"`
	ShareOfBaselineRealized *Ratio `json:"share_of_baseline_realized"`
}

// AffectedRow is one affected round trip: cf_realized is null when the
// episode was dropped, else its what-if realized.
type AffectedRow struct {
	EntryTS         *string  `json:"entry_ts"`
	ExitTS          *string  `json:"exit_ts"`
	Symbol          string   `json:"symbol"`
	AssetCategory   string   `json:"asset_category"`
	Exchange        string   `json:"exchange"`
	Side            string   `json:"side"`
	Status          string   `json:"status"`
	Qty             Dec      `json:"qty"`
	EntryNotional   Dec      `json:"entry_notional"`
	Realized        Dec      `json:"realized"`
	Commission      Dec      `json:"commission"`
	CfRealized      *Dec     `json:"cf_realized"`
	Change          Dec      `json:"change"`
	HoldSeconds     *int64   `json:"hold_seconds"`
	EntryFills      int      `json:"entry_fills"`
	ExitFills       int      `json:"exit_fills"`
	EntryOrderTypes []string `json:"entry_order_types"`
	ExitOrderTypes  []string `json:"exit_order_types"`
}

// Answer is the what-if envelope over one scoped ledger.
type Answer struct {
	Scope          AnswerScope    `json:"scope"`
	Answerable     bool           `json:"answerable"`
	Missing        []string       `json:"missing"`
	Basis          []string       `json:"basis"`
	Coverage       AnswerCoverage `json:"coverage"`
	Baseline       *Report        `json:"baseline"`
	Counterfactual *Report        `json:"counterfactual"`
	Delta          *Delta         `json:"delta"`
	Affected       Affected       `json:"affected"`
	AffectedRows   []AffectedRow  `json:"affected_rows"`
	Notes          []string       `json:"notes"`
}

type workEp struct {
	orig int
	ep   Episode
}

// Evaluate builds the scoped ledger, baseline report, applies rules in listed
// order and returns the answer envelope. The baseline and counterfactual use
// the same BuildReport path; no fill is ever removed or re-matched.
func Evaluate(fills []Fill, nav []NavPoint, q Query) (Answer, error) {
	if err := q.Validate(); err != nil {
		return Answer{}, err
	}
	led := Build(FilterFills(fills, q.Scope.From, q.Scope.To,
		q.Scope.Instrument, q.Scope.AssetClass))

	navFrom := q.Scope.From
	if navFrom == "" {
		navFrom = led.Coverage.FirstDate
	}
	var explicit *Dec
	if q.Capital.Set {
		explicit = &q.Capital.V
	}
	base, src, asof := ResolveCapital(explicit, nav, navFrom)
	rf := 0.0
	if q.RF.Set {
		rf = q.RF.V.Float()
	}
	opts := ReportOpts{
		From: q.Scope.From, To: q.Scope.To,
		FirstFill: led.Coverage.FirstDate, LastFill: led.Coverage.LastDate,
		Capital: &base, CapitalSource: src, CapitalAsOf: asof,
		RF: rf, PeriodsPerYear: 252, Coverage: led.Coverage,
	}
	baseline := BuildReport(led.Episodes, opts)
	ans := Answer{
		Scope: AnswerScope{
			From: q.Scope.From, To: q.Scope.To,
			Instrument: q.Scope.Instrument, AssetClass: q.Scope.AssetClass,
		},
		Answerable:   true,
		Missing:      []string{},
		Basis:        baseline.Basis,
		Coverage:     AnswerCoverage{Coverage: led.Coverage},
		Baseline:     &baseline,
		AffectedRows: []AffectedRow{},
		Notes:        []string{},
	}

	missing := []string{}
	seen := map[string]bool{}
	for _, r := range q.Rules {
		for _, c := range r.Where {
			src := sourceField(c.Field)
			if seen[src] {
				continue
			}
			if !scopeHasField(led.Episodes, c.Field) {
				seen[src] = true
				missing = append(missing, src)
			}
		}
	}
	if len(missing) > 0 {
		ans.Answerable = false
		ans.Missing = missing
		return ans, nil
	}
	if len(q.Rules) == 0 {
		return ans, nil
	}

	work := make([]workEp, len(led.Episodes))
	for i, ep := range led.Episodes {
		work[i] = workEp{orig: i, ep: ep}
	}
	ruleUnknown := 0
	seqDropped := 0
	for _, r := range q.Rules {
		if isSequence(r.Op) {
			var dropped int
			work, dropped = applySequence(r, work)
			seqDropped += dropped
			continue
		}
		ccs := make([]*compiledCond, len(r.Where))
		for i, c := range r.Where {
			cc, err := compileCond(c)
			if err != nil {
				return Answer{}, err
			}
			ccs[i] = cc
		}
		next := make([]workEp, 0, len(work))
		for _, w := range work {
			match, unknown := matchAll(ccs, w.ep)
			if unknown {
				ruleUnknown++
				next = append(next, w)
				continue
			}
			if !match {
				next = append(next, w)
				continue
			}
			switch r.Op {
			case "drop_episode":
				// whole episode removed
			case "scale":
				scaleEp(&w.ep, *r.Factor, r.Fees)
				next = append(next, w)
			case "flip":
				flipEp(&w.ep)
				next = append(next, w)
			}
		}
		work = next
	}

	cfEps := make([]Episode, len(work))
	for i, w := range work {
		cfEps[i] = w.ep
	}
	cf := BuildReport(cfEps, opts)
	delta := computeDelta(&baseline, &cf)
	ans.Counterfactual = &cf
	ans.Delta = delta
	ans.Coverage.RuleUnknown = ruleUnknown
	ans.Coverage.SequenceDropped = seqDropped
	ans.Affected, ans.AffectedRows = computeAffected(led.Episodes, work,
		baseline.Summary.Realized, delta.Realized)
	return ans, nil
}

func ratioDelta(cf, base *Ratio) *Ratio {
	if cf == nil || base == nil {
		return nil
	}
	return ratio(cf.v - base.v)
}

func decDelta(cf, base *Dec) *Dec {
	if cf == nil || base == nil {
		return nil
	}
	v := cf.Sub(*base)
	return &v
}

func computeDelta(base, cf *Report) *Delta {
	return &Delta{
		Realized:       cf.Summary.Realized.Sub(base.Summary.Realized),
		Trades:         cf.Summary.Trades - base.Summary.Trades,
		WinRate:        ratioDelta(cf.Summary.WinRate, base.Summary.WinRate),
		ProfitFactor:   ratioDelta(cf.Summary.ProfitFactor, base.Summary.ProfitFactor),
		Expectancy:     decDelta(cf.Summary.Expectancy, base.Summary.Expectancy),
		AvgWin:         decDelta(cf.Summary.AvgWin, base.Summary.AvgWin),
		AvgLoss:        decDelta(cf.Summary.AvgLoss, base.Summary.AvgLoss),
		Turnover:       ratioDelta(cf.Summary.Turnover, base.Summary.Turnover),
		TradesPerDay:   ratioDelta(cf.Summary.TradesPerDay, base.Summary.TradesPerDay),
		Sharpe:         ratioDelta(cf.Equity.Sharpe, base.Equity.Sharpe),
		Sortino:        ratioDelta(cf.Equity.Sortino, base.Equity.Sortino),
		VolAnnualized:  ratioDelta(cf.Equity.VolAnnualized, base.Equity.VolAnnualized),
		CAGR:           ratioDelta(cf.Equity.CAGR, base.Equity.CAGR),
		MaxDrawdownPct: ratioDelta(cf.Equity.Drawdown.MaxPct, base.Equity.Drawdown.MaxPct),
	}
}

func epChanged(a, b Episode) bool {
	return a.Realized.Cmp(b.Realized) != 0 ||
		a.Commission.Cmp(b.Commission) != 0 ||
		a.Side != b.Side || a.Qty.Cmp(b.Qty) != 0 ||
		a.EntryNotional.Cmp(b.EntryNotional) != 0
}

func computeAffected(baseEps []Episode, work []workEp,
	baseRealized, deltaRealized Dec) (Affected, []AffectedRow) {
	var a Affected
	rows := []AffectedRow{}
	final := make(map[int]Episode, len(work))
	for _, w := range work {
		final[w.orig] = w.ep
	}
	for i, ep := range baseEps {
		f, kept := final[i]
		if !kept {
			a.TradesDropped++
			a.RealizedDropped = a.RealizedDropped.Add(ep.Realized)
			rows = append(rows, affectedRow(ep, nil, ep.Realized.Neg()))
			continue
		}
		if epChanged(f, ep) {
			a.TradesChanged++
			chg := f.Realized.Sub(ep.Realized)
			a.RealizedChanged = a.RealizedChanged.Add(chg)
			v := f.Realized
			rows = append(rows, affectedRow(ep, &v, chg))
		}
	}
	if baseRealized.Sign() != 0 {
		a.ShareOfBaselineRealized = ratio(deltaRealized.Float() / baseRealized.Float())
	}
	sort.SliceStable(rows, func(i, j int) bool {
		c := rows[i].Realized.Abs().Cmp(rows[j].Realized.Abs())
		if c != 0 {
			return c > 0
		}
		return rows[i].Realized.Cmp(rows[j].Realized) > 0
	})
	return a, rows
}

func affectedRow(ep Episode, cf *Dec, chg Dec) AffectedRow {
	return AffectedRow{
		EntryTS: ep.EntryTS, ExitTS: ep.ExitTS,
		Symbol: ep.Symbol, AssetCategory: ep.AssetCategory,
		Exchange: ep.Exchange, Side: ep.Side, Status: ep.Status,
		Qty: ep.Qty, EntryNotional: ep.EntryNotional,
		Realized: ep.Realized, Commission: ep.Commission,
		CfRealized: cf, Change: chg, HoldSeconds: ep.HoldSeconds,
		EntryFills: ep.EntryFills, ExitFills: ep.ExitFills,
		EntryOrderTypes: ep.EntryOrderTypes,
		ExitOrderTypes:  ep.ExitOrderTypes,
	}
}
