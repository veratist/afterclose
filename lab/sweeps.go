package lab

import (
	"fmt"
	"math"
	"sort"
)

type SweepDelta struct {
	Realized       Dec    `json:"realized"`
	WinRate        *Ratio `json:"win_rate"`
	ProfitFactor   *Ratio `json:"profit_factor"`
	Sharpe         *Ratio `json:"sharpe"`
	MaxDrawdownPct *Ratio `json:"max_drawdown_pct"`
}

type SweepRow struct {
	Dim           string     `json:"dim"`
	Value         string     `json:"value"`
	Trades        int        `json:"trades"`
	Realized      Dec        `json:"realized"`
	RealizedShare *Ratio     `json:"realized_share"`
	Delta         SweepDelta `json:"delta"`
}

type SweepDim struct {
	Missing bool       `json:"missing,omitempty"`
	Rows    []SweepRow `json:"rows"`
}

type FragilityRow struct {
	N           int        `json:"n"`
	Realized    Dec        `json:"realized"`
	SignedShare *Ratio     `json:"signed_share"`
	AbsShare    *Ratio     `json:"abs_share"`
	Delta       SweepDelta `json:"delta"`
}

type FragilityReport struct {
	Total Dec            `json:"total"`
	Rows  []FragilityRow `json:"rows"`
}

type SweepAnswer struct {
	Scope            AnswerScope         `json:"scope"`
	Answerable       bool                `json:"answerable"`
	Missing          []string            `json:"missing"`
	MinN             int                 `json:"min_n"`
	BaselineTrades   int                 `json:"baseline_trades"`
	BaselineRealized Dec                 `json:"baseline_realized"`
	Dimensions       map[string]SweepDim `json:"dimensions"`
	Rows             []SweepRow          `json:"rows"`
	Fragility        FragilityReport     `json:"fragility"`
	Coverage         AnswerCoverage      `json:"coverage"`
	Basis            []string            `json:"basis"`
}

func sweepDelta(d *Delta) SweepDelta {
	return SweepDelta{
		Realized:       d.Realized,
		WinRate:        d.WinRate,
		ProfitFactor:   d.ProfitFactor,
		Sharpe:         d.Sharpe,
		MaxDrawdownPct: d.MaxDrawdownPct,
	}
}

// Sweep runs leave-one-out drop_episode scenarios over the episode list:
// one counterfactual report per dimension value with at least minN trades.
// A dimension with no known values in scope is emitted missing:true.
func Sweep(fills []Fill, nav []NavPoint, base Query, dims []string,
	minN int) (SweepAnswer, error) {
	if len(dims) == 0 {
		dims = dimNames
	}
	for _, d := range dims {
		found := false
		for _, known := range dimNames {
			if d == known {
				found = true
				break
			}
		}
		if !found {
			return SweepAnswer{}, fmt.Errorf("unknown dimension %q", d)
		}
	}
	if minN <= 0 {
		minN = 5
	}
	q := base
	q.Rules = nil
	baseAns, err := Evaluate(fills, nav, q)
	if err != nil {
		return SweepAnswer{}, err
	}
	led := Build(FilterFills(fills, q.Scope.From, q.Scope.To,
		q.Scope.Instrument, q.Scope.AssetClass))
	eps := led.Episodes
	baseline := baseAns.Baseline
	cb := baseline.Equity.CapitalBase
	rf := 0.0
	if q.RF.Set {
		rf = q.RF.V.Float()
	}
	opts := ReportOpts{
		From: q.Scope.From, To: q.Scope.To,
		FirstFill: baseline.Coverage.FirstDate, LastFill: baseline.Coverage.LastDate,
		Capital: cb.Value, CapitalSource: cb.Source, CapitalAsOf: cb.AsOf,
		RF: rf, PeriodsPerYear: 252, Coverage: baseline.Coverage,
	}
	out := SweepAnswer{
		Scope:            baseAns.Scope,
		Answerable:       true,
		Missing:          []string{},
		MinN:             minN,
		BaselineTrades:   baseline.Summary.Trades,
		BaselineRealized: baseline.Summary.Realized,
		Dimensions:       map[string]SweepDim{},
		Rows:             []SweepRow{},
		Fragility:        fragility(eps, opts),
		Coverage:         baseAns.Coverage,
		Basis:            baseline.Basis,
	}
	for _, dim := range dims {
		groups := map[string][]int{}
		for i, ep := range eps {
			v, ok := dimValue(ep, dim)
			if !ok {
				continue
			}
			groups[v] = append(groups[v], i)
		}
		if len(groups) == 0 {
			out.Dimensions[dim] = SweepDim{Missing: true, Rows: []SweepRow{}}
			continue
		}
		rows := make([]SweepRow, 0, len(groups))
		for value, idxs := range groups {
			if len(idxs) < minN {
				continue
			}
			sliceReal := Dec{}
			drop := make(map[int]bool, len(idxs))
			for _, i := range idxs {
				sliceReal = sliceReal.Add(eps[i].Realized)
				drop[i] = true
			}
			cfEps := make([]Episode, 0, len(eps)-len(idxs))
			for i, ep := range eps {
				if !drop[i] {
					cfEps = append(cfEps, ep)
				}
			}
			cf := BuildReport(cfEps, opts)
			d := computeDelta(baseline, &cf)
			row := SweepRow{
				Dim: dim, Value: value, Trades: len(idxs), Realized: sliceReal,
				Delta: sweepDelta(d),
			}
			if baseline.Summary.Realized.Sign() != 0 {
				row.RealizedShare = ratio(sliceReal.Float() /
					baseline.Summary.Realized.Float())
			}
			rows = append(rows, row)
		}
		sort.Slice(rows, func(i, j int) bool {
			ai := math.Abs(rows[i].Delta.Realized.Float())
			aj := math.Abs(rows[j].Delta.Realized.Float())
			if ai != aj {
				return ai > aj
			}
			return rows[i].Value < rows[j].Value
		})
		out.Dimensions[dim] = SweepDim{Rows: rows}
		out.Rows = append(out.Rows, rows...)
	}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		ai := math.Abs(out.Rows[i].Delta.Realized.Float())
		aj := math.Abs(out.Rows[j].Delta.Realized.Float())
		if ai != aj {
			return ai > aj
		}
		if out.Rows[i].Dim != out.Rows[j].Dim {
			return out.Rows[i].Dim < out.Rows[j].Dim
		}
		return out.Rows[i].Value < out.Rows[j].Value
	})
	return out, nil
}

// Fragility reports top-1/5/10 trade concentration on realized P&L
// (signed and absolute shares) plus leave-top-out delta rows; without
// report options only the options-free metrics populate.
func Fragility(eps []Episode) FragilityReport {
	return fragility(eps, ReportOpts{})
}

func fragility(eps []Episode, opts ReportOpts) FragilityReport {
	base := BuildReport(eps, opts)
	out := FragilityReport{Total: base.Summary.Realized, Rows: []FragilityRow{}}
	if len(eps) == 0 {
		return out
	}
	type ranked struct {
		idx int
		ep  Episode
		abs Dec
	}
	order := make([]ranked, len(eps))
	absTotal := Dec{}
	for i, ep := range eps {
		a := ep.Realized.Abs()
		absTotal = absTotal.Add(a)
		order[i] = ranked{idx: i, ep: ep, abs: a}
	}
	sort.SliceStable(order, func(i, j int) bool {
		if c := order[i].abs.Cmp(order[j].abs); c != 0 {
			return c > 0
		}
		if c := order[i].ep.Realized.Cmp(order[j].ep.Realized); c != 0 {
			return c > 0
		}
		return order[i].idx < order[j].idx
	})
	for _, n := range []int{1, 5, 10} {
		k := n
		if k > len(order) {
			k = len(order)
		}
		top := order[:k]
		topReal, topAbs := Dec{}, Dec{}
		drop := map[int]bool{}
		for _, r := range top {
			topReal = topReal.Add(r.ep.Realized)
			topAbs = topAbs.Add(r.abs)
			drop[r.idx] = true
		}
		rest := make([]Episode, 0, len(eps)-k)
		for i, ep := range eps {
			if !drop[i] {
				rest = append(rest, ep)
			}
		}
		cf := BuildReport(rest, opts)
		d := computeDelta(&base, &cf)
		row := FragilityRow{N: n, Realized: topReal, Delta: sweepDelta(d)}
		if base.Summary.Realized.Sign() != 0 {
			row.SignedShare = ratio(topReal.Float() / base.Summary.Realized.Float())
		}
		if absTotal.Sign() != 0 {
			row.AbsShare = ratio(topAbs.Float() / absTotal.Float())
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// DimCount is one dimension value with its episode count.
type DimCount struct {
	Value  string `json:"value"`
	Trades int    `json:"trades"`
}

// DimensionNames lists the built-in episode dimensions in display order.
func DimensionNames() []string {
	out := make([]string, len(dimNames))
	copy(out, dimNames)
	return out
}

// DimCounts counts episodes per dimension value in descending count order;
// a field absent across the episodes returns nil.
func DimCounts(eps []Episode, dim string) []DimCount {
	counts := map[string]int{}
	for _, ep := range eps {
		v, ok := dimValue(ep, dim)
		if !ok {
			continue
		}
		counts[v]++
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]DimCount, 0, len(counts))
	for v, c := range counts {
		out = append(out, DimCount{Value: v, Trades: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Trades != out[j].Trades {
			return out[i].Trades > out[j].Trades
		}
		return out[i].Value < out[j].Value
	})
	return out
}
