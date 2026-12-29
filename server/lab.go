package server

// lab.go: history-lab routes. Server does no arithmetic: decode, read the
// snapshot, call lab, write JSON.

import (
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/heshiming/afterclose/lab"
	"github.com/heshiming/afterclose/store"
)

func labRoutes(m *http.ServeMux, st *store.Store) {
	m.HandleFunc("/api/accounts/{id}/lab/query", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			jsonErr(w, 405, "method not allowed")
			return
		}
		acct, ok := labSpace(w, st, r)
		if !ok {
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if err != nil {
			jsonErr(w, 400, "bad body")
			return
		}
		q, err := lab.ParseQuery(body)
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		fills, nav, cov, err := labLoad(st, acct, q.Scope.From, q.Scope.To)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		ans, err := lab.Evaluate(fills, nav, q)
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		ans.Scope.Account = acct
		ans.Coverage.Snapshot = labSnapshot(cov)
		writeJSON(w, ans, nil)
	})
	m.HandleFunc("/api/accounts/{id}/lab/facets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			jsonErr(w, 405, "method not allowed")
			return
		}
		acct, ok := labSpace(w, st, r)
		if !ok {
			return
		}
		qs := r.URL.Query()
		from, to := qs.Get("from"), qs.Get("to")
		if err := (lab.Query{Scope: lab.Scope{From: from, To: to}}).Validate(); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		fills, nav, cov, err := labLoad(st, acct, from, to)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		led := lab.Build(fills)
		fields := map[string]facetField{}
		for _, k := range []string{"order_type", "asset_category",
			"exchange", "multiplier", "price", "underlying"} {
			missing := led.Coverage.MissingFields[k]
			fields[k] = facetField{
				Known: led.Coverage.FillsTotal - missing,
				Total: led.Coverage.FillsTotal,
			}
		}
		dims := map[string][]lab.DimCount{}
		for _, d := range lab.DimensionNames() {
			counts := lab.DimCounts(led.Episodes, d)
			if counts == nil {
				counts = []lab.DimCount{}
			}
			dims[d] = counts
		}
		capVal, capSrc, capAsOf := lab.ResolveCapital(nil, nav, from)
		var capPtr *lab.Dec
		if capSrc != "none" {
			capPtr = &capVal
		}
		out := labFacets{
			DateRange: facetRange{
				First: led.Coverage.FirstDate, Last: led.Coverage.LastDate,
				Fills: led.Coverage.FillsTotal,
			},
			Instruments:  facetInstruments(fills),
			AssetClasses: facetClasses(fills),
			Dimensions:   dims,
			Fields:       fields,
			CapitalDefault: facetCapital{
				Value: capPtr, Source: capSrc, AsOf: capAsOf,
			},
			Coverage: lab.AnswerCoverage{
				Coverage: led.Coverage, Snapshot: labSnapshot(cov),
			},
		}
		writeJSON(w, out, nil)
	})
	m.HandleFunc("/api/accounts/{id}/lab/sweeps", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			jsonErr(w, 405, "method not allowed")
			return
		}
		acct, ok := labSpace(w, st, r)
		if !ok {
			return
		}
		qs := r.URL.Query()
		scope := lab.Scope{
			From: qs.Get("from"), To: qs.Get("to"),
			Instrument: qs.Get("instrument"), AssetClass: qs.Get("asset_class"),
		}
		base := lab.Query{Scope: scope}
		if err := base.Validate(); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		minN, err := queryInt(qs.Get("min_n"))
		if err != nil {
			jsonErr(w, 400, "bad min_n")
			return
		}
		fills, nav, cov, err := labLoad(st, acct, scope.From, scope.To)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		sw, err := lab.Sweep(fills, nav, base, nil, minN)
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		sw.Scope.Account = acct
		sw.Coverage.Snapshot = labSnapshot(cov)
		writeJSON(w, sw, nil)
	})
	m.HandleFunc("/api/accounts/{id}/lab/episodes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			jsonErr(w, 405, "method not allowed")
			return
		}
		acct, ok := labSpace(w, st, r)
		if !ok {
			return
		}
		qs := r.URL.Query()
		scope := lab.Scope{
			From: qs.Get("from"), To: qs.Get("to"),
			Instrument: qs.Get("instrument"), AssetClass: qs.Get("asset_class"),
		}
		if err := (lab.Query{Scope: scope}).Validate(); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		offset, err := queryInt(qs.Get("offset"))
		if err != nil {
			jsonErr(w, 400, "bad offset")
			return
		}
		limit, err := queryInt(qs.Get("limit"))
		if err != nil {
			jsonErr(w, 400, "bad limit")
			return
		}
		if limit == 0 {
			limit = 50
		}
		if limit > 250 {
			limit = 250
		}
		rows, _, err := st.Fills(acct, scope.From, scope.To)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		fills, err := mapFills(rows)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		total := len(lab.Build(fills).Episodes)
		matchedLed := lab.Build(lab.FilterFills(fills, scope.From, scope.To,
			scope.Instrument, scope.AssetClass))
		matched := len(matchedLed.Episodes)
		off := min(offset, matched)
		page := matchedLed.Episodes[off:min(off+limit, matched)]
		if page == nil {
			page = []lab.Episode{}
		}
		writeJSON(w, facetEpisodes{Rows: page, Total: total, Matched: matched}, nil)
	})
}

type facetInstrument struct {
	Symbol        string `json:"symbol"`
	AssetCategory string `json:"asset_category"`
	Exchange      string `json:"exchange"`
	Fills         int    `json:"fills"`
}

type facetField struct {
	Known int `json:"known"`
	Total int `json:"total"`
}

type facetRange struct {
	First string `json:"first"`
	Last  string `json:"last"`
	Fills int    `json:"fills"`
}

type facetCapital struct {
	Value  *lab.Dec `json:"value"`
	Source string   `json:"source"`
	AsOf   string   `json:"as_of"`
}

type labFacets struct {
	DateRange      facetRange                `json:"date_range"`
	Instruments    []facetInstrument         `json:"instruments"`
	AssetClasses   []string                  `json:"asset_classes"`
	Dimensions     map[string][]lab.DimCount `json:"dimensions"`
	Fields         map[string]facetField     `json:"fields"`
	CapitalDefault facetCapital              `json:"capital_default"`
	Coverage       lab.AnswerCoverage        `json:"coverage"`
}

type facetEpisodes struct {
	Rows    []lab.Episode `json:"rows"`
	Total   int           `json:"total"`
	Matched int           `json:"matched"`
}

func labSpace(w http.ResponseWriter, st *store.Store, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if id == "all" || id == "unknown" {
		return id, true
	}
	accts, err := st.Accounts()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return "", false
	}
	for _, a := range accts {
		if a == id {
			return id, true
		}
	}
	if st.IsFamily(id) {
		return id, true
	}
	jsonErr(w, 404, "unknown account")
	return "", false
}

func labSnapshot(c store.FillsCoverage) lab.SnapshotCoverage {
	return lab.SnapshotCoverage{
		RawRows: c.RawRows, DupDropped: c.DupDropped,
		CrossDropped: c.CrossDropped, PrekitSkipped: c.PrekitSkipped,
	}
}

func mapFills(rows []store.Fill) ([]lab.Fill, error) {
	out := make([]lab.Fill, 0, len(rows))
	for _, r := range rows {
		f, err := lab.ParseFill(lab.FillRow{
			Account: r.Account, Key: r.FillKey, JobID: r.JobID, Seq: r.Seq,
			ExecTS: r.ExecTS, Date: r.Date, Symbol: r.Symbol,
			AssetCategory: r.AssetCategory, Exchange: r.Exchange,
			Currency: r.Currency, Role: r.Role, Forex: r.Forex,
			Side: r.Side, OrderType: r.OrderType, TradeID: r.TradeID,
			ExecID: r.ExecID, OrderID: r.OrderID, Model: r.Model,
			Underlying: r.Underlying, Code: r.Code, Qty: r.Qty,
			Price: r.Price, ClosePrice: r.ClosePrice, Proceeds: r.Proceeds,
			Comm: r.Comm, Basis: r.Basis, Realized: r.Realized,
			Multiplier: r.Multiplier,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func labLoad(st *store.Store, acct, from, to string) ([]lab.Fill, []lab.NavPoint, store.FillsCoverage, error) {
	rows, cov, err := st.Fills(acct, from, to)
	if err != nil {
		return nil, nil, cov, err
	}
	fills, err := mapFills(rows)
	if err != nil {
		return nil, nil, cov, err
	}
	if len(rows) == 0 {
		return fills, nil, cov, nil
	}
	before := from
	if before == "" {
		for _, r := range rows {
			if r.Date != "" && (before == "" || r.Date < before) {
				before = r.Date
			}
		}
	}
	nps, err := st.NavPoints(acct, before)
	if err != nil {
		return nil, nil, cov, err
	}
	nav := make([]lab.NavPoint, 0, len(nps))
	for _, p := range nps {
		v, err := lab.ParseDec(p.ClosingNav)
		if err != nil {
			return nil, nil, cov, err
		}
		nav = append(nav, lab.NavPoint{Account: p.Account, Date: p.Date, ClosingNav: v})
	}
	return fills, nav, cov, nil
}

func facetInstruments(fills []lab.Fill) []facetInstrument {
	type agg struct {
		fills     int
		classes   map[string]int
		exchanges map[string]int
	}
	by := map[string]*agg{}
	for _, f := range fills {
		if f.Symbol == "" {
			continue
		}
		a := by[f.Symbol]
		if a == nil {
			a = &agg{classes: map[string]int{}, exchanges: map[string]int{}}
			by[f.Symbol] = a
		}
		a.fills++
		if c := strings.TrimSpace(f.AssetCategory); c != "" {
			a.classes[c]++
		}
		if e := strings.TrimSpace(f.Exchange); e != "" {
			a.exchanges[e]++
		}
	}
	out := make([]facetInstrument, 0, len(by))
	for sym, a := range by {
		out = append(out, facetInstrument{
			Symbol: sym, AssetCategory: topKey(a.classes),
			Exchange: topKey(a.exchanges), Fills: a.fills,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fills != out[j].Fills {
			return out[i].Fills > out[j].Fills
		}
		return out[i].Symbol < out[j].Symbol
	})
	return out
}

func facetClasses(fills []lab.Fill) []string {
	counts := map[string]int{}
	for _, f := range fills {
		if c := strings.TrimSpace(f.AssetCategory); c != "" {
			counts[c]++
		}
	}
	out := make([]string, 0, len(counts))
	for c := range counts {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if counts[out[i]] != counts[out[j]] {
			return counts[out[i]] > counts[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}

func topKey(m map[string]int) string {
	best, bestN := "", 0
	for k, n := range m {
		if n > bestN || (n == bestN && (best == "" || k < best)) {
			best, bestN = k, n
		}
	}
	return best
}
