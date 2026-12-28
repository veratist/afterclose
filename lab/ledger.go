package lab

import (
	"sort"
	"strings"
	"time"
)

// FillRef identifies a fill inside the snapshot.
type FillRef struct {
	Key    string `json:"key"`
	JobID  int64  `json:"job_id"`
	Seq    int64  `json:"seq"`
	ExecTS string `json:"exec_ts"`
	Role   string `json:"role"`
}

// Episode is one flat-to-flat round trip per (account, symbol), built by
// signed-quantity accounting on the scoped fills. Nullable clocks stay
// nil where the statement does not print them (left-censored entries).
type Episode struct {
	Account         string    `json:"account"`
	Symbol          string    `json:"symbol"`
	Underlying      string    `json:"underlying,omitempty"`
	AssetCategory   string    `json:"asset_category"`
	Exchange        string    `json:"exchange"`
	Currency        string    `json:"currency"`
	Side            string    `json:"side"`
	Status          string    `json:"status"`
	EntryTS         *string   `json:"entry_ts"`
	ExitTS          *string   `json:"exit_ts"`
	EntryMin        *int      `json:"entry_min"`
	ExitMin         *int      `json:"exit_min"`
	EntryHour       *int      `json:"entry_hour"`
	ExitHour        *int      `json:"exit_hour"`
	EntryWeekday    *int      `json:"entry_weekday"`
	ExitWeekday     *int      `json:"exit_weekday"`
	HoldSeconds     *int64    `json:"hold_seconds"`
	Qty             Dec       `json:"qty"`
	EntryNotional   Dec       `json:"entry_notional"`
	Realized        Dec       `json:"realized"`
	RealizedKnown   bool      `json:"realized_known"`
	Commission      Dec       `json:"commission"`
	EntryFills      int       `json:"entry_fills"`
	ExitFills       int       `json:"exit_fills"`
	EntryOrderTypes []string  `json:"entry_order_types"`
	ExitOrderTypes  []string  `json:"exit_order_types"`
	Fills           []FillRef `json:"fills"`

	lastExit string // last exit fill stamp; used to book open-episode PnL
}

// Coverage counts what the ledger saw in scope.
type Coverage struct {
	FillsTotal        int            `json:"fills_total"`
	TransfersExcluded int            `json:"transfers_excluded"`
	Unclassified      int            `json:"unclassified"`
	Markers           int            `json:"markers"`
	ForexNoPnl        int            `json:"forex_no_pnl"`
	LeftCensored      int            `json:"left_censored"`
	OpenEpisodes      int            `json:"open_episodes"`
	MissingFields     map[string]int `json:"missing_fields"`
	FirstDate         string         `json:"first,omitempty"`
	LastDate          string         `json:"last,omitempty"`
	Symbols           int            `json:"symbols"`
}

// Ledger is one account space and window: the episode list plus coverage.
type Ledger struct {
	Episodes []Episode `json:"episodes"`
	Coverage Coverage  `json:"coverage"`
}

// FilterFills applies the scope laws: fill-date window, exact symbol and
// exact asset class.
func FilterFills(fills []Fill, from, to, symbol, class string) []Fill {
	out := make([]Fill, 0, len(fills))
	for _, f := range fills {
		if from != "" && f.Date < from {
			continue
		}
		if to != "" && f.Date > to {
			continue
		}
		if symbol != "" && f.Symbol != symbol {
			continue
		}
		if class != "" && !strings.EqualFold(strings.TrimSpace(f.AssetCategory),
			strings.TrimSpace(class)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// printedRev is the printed-realized law mirrored from statementkit's
// trades aggregate: a fill contributes its Realized only when the
// proceeds/comm/basis/realized quartet is present, the row is not forex,
// and its code carries a close or marker token (an unclassified C;O row
// still prints realized).
func printedRev(f Fill) (Dec, bool) {
	if f.Forex || !f.HasProceeds || !f.HasComm || !f.HasBasis ||
		!f.HasRealized {
		return Dec{}, false
	}
	if !closeish(f.Role, f.Code) {
		return Dec{}, false
	}
	return f.Realized, true
}

func closeish(role, code string) bool {
	if role == "exit" || role == "marker" {
		return true
	}
	if role != "unclassified" {
		return false
	}
	for _, t := range strings.Split(code, ";") {
		switch strings.TrimSpace(t) {
		case "C", "A", "Ep", "Ex":
			return true
		}
	}
	return false
}

func parseStamp(ts string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02T15:04:05", ts)
	return t, err == nil
}

// normOrderType maps Flex order-type codes to the lowercase names rules
// and presets use; other values pass through lowercased.
func normOrderType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "MKT":
		return "market"
	case "LMT":
		return "limit"
	case "STP", "STOP":
		return "stop"
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

func clockParts(ts string) (min, hour, weekday int, ok bool) {
	t, ok := parseStamp(ts)
	if !ok {
		return 0, 0, 0, false
	}
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return t.Hour()*60 + t.Minute(), t.Hour(), wd, true
}

// entryNotional is |proceeds| for an entry fill (proportional on a flip
// remainder), falling back to |price × qty × multiplier|.
func entryNotional(f Fill, qty Dec) Dec {
	if qty.IsZero() {
		return Dec{}
	}
	if f.HasProceeds {
		aq := f.Qty.Abs()
		if aq.IsZero() {
			return f.Proceeds.Abs()
		}
		if aq.Cmp(qty) == 0 {
			return f.Proceeds.Abs()
		}
		if v, err := f.Proceeds.Abs().Mul(qty).Div(aq); err == nil {
			return v
		}
	}
	if f.HasPrice {
		v := f.Price.Abs().Mul(qty)
		if f.HasMult {
			return v.Mul(f.Mult.Abs())
		}
		return v
	}
	return Dec{}
}

type posState struct {
	ep                     *Episode
	pos                    Dec
	entryOT, exitOT        map[string]bool
	lastExit               string
	closeRows, exitPrinted int
}

type builder struct {
	ledger *Ledger
	states map[string]*posState
	syms   map[string]bool
}

func (b *builder) state(acct, sym string) *posState {
	key := acct + "\x1f" + sym
	st := b.states[key]
	if st == nil {
		st = &posState{}
		b.states[key] = st
	}
	return st
}

func (b *builder) newEpisode(st *posState, f Fill, side, status string) *Episode {
	ep := &Episode{
		Account: f.Account, Symbol: f.Symbol, Underlying: f.Underlying,
		AssetCategory: f.AssetCategory, Exchange: f.Exchange,
		Currency: f.Currency, Side: side, Status: status,
		EntryOrderTypes: []string{}, ExitOrderTypes: []string{},
		Fills: []FillRef{},
	}
	if status != "left_censored" {
		ts := f.ExecTS
		ep.EntryTS = &ts
		if mn, hr, wd, ok := clockParts(f.ExecTS); ok {
			ep.EntryMin, ep.EntryHour, ep.EntryWeekday = &mn, &hr, &wd
		}
	}
	st.entryOT, st.exitOT = map[string]bool{}, map[string]bool{}
	st.closeRows, st.exitPrinted, st.lastExit = 0, 0, ""
	st.ep = ep
	return ep
}

func (st *posState) entryEvent(ep *Episode, f Fill, qty Dec, comm bool, rev bool, ref FillRef) {
	ep.Qty = ep.Qty.Add(qty)
	ep.EntryNotional = ep.EntryNotional.Add(entryNotional(f, qty))
	if comm && f.HasComm {
		ep.Commission = ep.Commission.Add(f.Comm)
	}
	ep.EntryFills++
	if f.OrderType != "" {
		st.entryOT[normOrderType(f.OrderType)] = true
	}
	if rev {
		if v, ok := printedRev(f); ok {
			ep.Realized = ep.Realized.Add(v)
		}
	}
	ep.Fills = append(ep.Fills, ref)
}

func (st *posState) exitEvent(ep *Episode, f Fill, ref FillRef) {
	ep.ExitFills++
	if f.OrderType != "" {
		st.exitOT[normOrderType(f.OrderType)] = true
	}
	if f.HasComm {
		ep.Commission = ep.Commission.Add(f.Comm)
	}
	if v, ok := printedRev(f); ok {
		ep.Realized = ep.Realized.Add(v)
		st.exitPrinted++
	}
	st.closeRows++
	st.lastExit = f.ExecTS
	ep.Fills = append(ep.Fills, ref)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// closeEpisode stamps the episode's end state (open residues keep null
// exit clocks) and appends it to the ledger.
func (b *builder) closeEpisode(st *posState, status string) {
	ep := st.ep
	ep.Status = status
	if status != "open" && st.lastExit != "" {
		ts := st.lastExit
		ep.ExitTS = &ts
		if mn, hr, wd, ok := clockParts(ts); ok {
			ep.ExitMin, ep.ExitHour, ep.ExitWeekday = &mn, &hr, &wd
		}
	}
	if ep.EntryTS != nil && ep.ExitTS != nil {
		t0, ok0 := parseStamp(*ep.EntryTS)
		t1, ok1 := parseStamp(*ep.ExitTS)
		if ok0 && ok1 {
			sec := int64(t1.Sub(t0) / time.Second)
			ep.HoldSeconds = &sec
		}
	}
	ep.RealizedKnown = status != "open" && st.closeRows > 0 &&
		st.exitPrinted == st.closeRows
	ep.EntryOrderTypes = sortedKeys(st.entryOT)
	ep.ExitOrderTypes = sortedKeys(st.exitOT)
	ep.lastExit = st.lastExit
	b.ledger.Episodes = append(b.ledger.Episodes, *ep)
	st.ep = nil
	st.pos = Dec{}
}

func (b *builder) applyFill(st *posState, f Fill) {
	q := f.Qty
	absq := q.Abs()
	ref := FillRef{Key: f.Key, JobID: f.JobID, Seq: f.Seq,
		ExecTS: f.ExecTS, Role: f.Role}
	if st.ep == nil {
		// A close fill with no open lot closes a position carried in from
		// before the window: left-censored (hold unknown, realized counted).
		if f.Role == "exit" || f.Role == "marker" {
			side := "long"
			if q.Sign() > 0 {
				side = "short"
			}
			ep := b.newEpisode(st, f, side, "left_censored")
			ep.Qty = absq
			st.exitEvent(ep, f, ref)
			b.closeEpisode(st, "left_censored")
			return
		}
		side := "long"
		if q.Sign() < 0 {
			side = "short"
		}
		ep := b.newEpisode(st, f, side, "closed")
		st.entryEvent(ep, f, absq, true, true, ref)
		st.pos = q
		return
	}
	ep := st.ep
	sideSign := 1
	if ep.Side == "short" {
		sideSign = -1
	}
	if q.Sign() == sideSign {
		st.entryEvent(ep, f, absq, true, true, ref)
		st.pos = st.pos.Add(q)
		return
	}
	// Opposite direction: reduces the open episode; overflow flips it.
	st.exitEvent(ep, f, ref)
	st.pos = st.pos.Add(q)
	if st.pos.IsZero() {
		b.closeEpisode(st, "closed")
		return
	}
	if st.pos.Sign() != sideSign {
		rem := st.pos
		b.closeEpisode(st, "closed")
		side := "long"
		if rem.Sign() < 0 {
			side = "short"
		}
		// The flip fill is the new episode's entry, but its commission and
		// printed realized stay on the episode it closed.
		nep := b.newEpisode(st, f, side, "closed")
		st.entryEvent(nep, f, rem.Abs(), false, false, ref)
		st.pos = rem
	}
}

// Build orders the scoped fills and turns them into episodes + coverage.
func Build(fills []Fill) *Ledger {
	fs := make([]Fill, len(fills))
	copy(fs, fills)
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].ExecTS != fs[j].ExecTS {
			return fs[i].ExecTS < fs[j].ExecTS
		}
		if fs[i].JobID != fs[j].JobID {
			return fs[i].JobID < fs[j].JobID
		}
		return fs[i].Seq < fs[j].Seq
	})
	l := &Ledger{Episodes: []Episode{}}
	l.Coverage.MissingFields = map[string]int{
		"order_type": 0, "asset_category": 0, "exchange": 0,
		"multiplier": 0, "price": 0, "underlying": 0,
	}
	b := &builder{ledger: l, states: map[string]*posState{},
		syms: map[string]bool{}}
	cov := &l.Coverage
	for _, f := range fs {
		cov.FillsTotal++
		if f.Role == "unclassified" {
			cov.Unclassified++
		}
		if f.Role == "marker" {
			cov.Markers++
		}
		if f.Forex && closeish(f.Role, f.Code) && f.HasProceeds &&
			f.HasComm && f.HasBasis && f.HasRealized {
			cov.ForexNoPnl++
		}
		if f.OrderType == "" {
			cov.MissingFields["order_type"]++
		}
		if f.AssetCategory == "" {
			cov.MissingFields["asset_category"]++
		}
		if f.Exchange == "" {
			cov.MissingFields["exchange"]++
		}
		if !f.HasMult {
			cov.MissingFields["multiplier"]++
		}
		if !f.HasPrice {
			cov.MissingFields["price"]++
		}
		if f.Underlying == "" {
			cov.MissingFields["underlying"]++
		}
		if f.Date != "" {
			if cov.FirstDate == "" || f.Date < cov.FirstDate {
				cov.FirstDate = f.Date
			}
			if f.Date > cov.LastDate {
				cov.LastDate = f.Date
			}
		}
		b.syms[f.Symbol] = true
		if f.Role == "transfer" {
			cov.TransfersExcluded++
			continue
		}
		if !f.HasQty || f.Qty.IsZero() {
			continue
		}
		b.applyFill(b.state(f.Account, f.Symbol), f)
	}
	for _, st := range b.states {
		if st.ep != nil {
			b.closeEpisode(st, "open")
		}
	}
	eps := l.Episodes
	start := func(e Episode) string {
		if e.EntryTS != nil {
			return *e.EntryTS
		}
		if e.ExitTS != nil {
			return *e.ExitTS
		}
		return ""
	}
	sort.SliceStable(eps, func(i, j int) bool {
		a, c := eps[i], eps[j]
		if start(a) != start(c) {
			return start(a) < start(c)
		}
		if a.Account != c.Account {
			return a.Account < c.Account
		}
		if a.Symbol != c.Symbol {
			return a.Symbol < c.Symbol
		}
		ae, ce := "", ""
		if a.ExitTS != nil {
			ae = *a.ExitTS
		}
		if c.ExitTS != nil {
			ce = *c.ExitTS
		}
		return ae < ce
	})
	for _, ep := range eps {
		switch ep.Status {
		case "left_censored":
			cov.LeftCensored++
		case "open":
			cov.OpenEpisodes++
		}
	}
	cov.Symbols = len(b.syms)
	return l
}
