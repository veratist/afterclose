package store

// instruments.go builds the Instruments tab roster on demand: one row
// per symbol unioned from the stored holding, weight, symbol-pnl and
// trade fragments, with the window, filter, sort and page applied
// server-side. Numeric cells are copied as raw JSON literals; nothing
// is recomputed here.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
)

type instRec struct {
	raw []byte
	f   map[string]json.RawMessage
	sym string
}

type instSnap struct {
	rec  instRec
	syms []instRec
}

type instIdentity struct {
	description string
	instrument  string
	sector      string
	currency    string
}

type instClassCount struct {
	Instrument string `json:"instrument"`
	Count      int    `json:"count"`
}

type instSource struct {
	holdings []instRec
	snaps    []instSnap
	symPnl   []instRec
	trades   []instRec
	ids      map[string]instIdentity
}

// Instruments serves the account or job instrument roster page. Reply:
// {rows, total, matched, counts, all_total, as_of}; the caller's Table
// reads rows/total/matched and Instruments.svelte reads the rest.
func (s *Store) Instruments(account string, jobID int64, q RowsQuery) ([]byte, error) {
	src, err := s.loadInstruments(account, jobID)
	if err != nil {
		return nil, err
	}
	items, counts, asOf := src.roster(q.From, q.To)
	total := len(items)
	allTotal := total
	if q.From != "" || q.To != "" {
		all, _, _ := src.roster("", "")
		allTotal = len(all)
	}
	kept := items
	if q.Q != "" {
		terms := parseQ(q.Q)
		hit := make([]*rowItem, 0, len(items))
		for _, it := range items {
			if instMatches(it.f, terms) {
				hit = append(hit, it)
			}
		}
		kept = hit
	}
	if q.Sort != "" {
		sortRows(kept, q.Sort, q.Dir == "desc")
	}
	matched := len(kept)
	off := min(max(q.Offset, 0), matched)
	limit := min(max(q.Limit, 1), rowsLimitMax)
	page := kept[off:min(off+limit, matched)]

	var out bytes.Buffer
	out.WriteString(`{"rows":[`)
	for i, it := range page {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(it.raw)
	}
	out.WriteString(`],"total":`)
	out.WriteString(strconv.Itoa(total))
	out.WriteString(`,"matched":`)
	out.WriteString(strconv.Itoa(matched))
	out.WriteString(`,"counts":`)
	cb, _ := json.Marshal(counts)
	out.Write(cb)
	out.WriteString(`,"all_total":`)
	out.WriteString(strconv.Itoa(allTotal))
	out.WriteString(`,"as_of":`)
	ab, _ := json.Marshal(asOf)
	out.Write(ab)
	out.WriteByte('}')
	return out.Bytes(), nil
}

// InstrumentValues lists distinct displayed values of one roster column
// for the filter menu: {values:[{v,n}], distinct}, top 300 by count.
func (s *Store) InstrumentValues(account string, jobID int64, col, from, to, q string) ([]byte, error) {
	if col == "" {
		return nil, errors.New("col required")
	}
	if maskedCol(col) {
		return nil, ErrMaskedCol
	}
	src, err := s.loadInstruments(account, jobID)
	if err != nil {
		return nil, err
	}
	items, _, _ := src.roster(from, to)
	needle := foldMatch(q)
	counts := map[string]*ValueCount{}
	for _, it := range items {
		txt := colText(fieldOf(it.f, col))
		k := foldMatch(txt)
		if needle != "" && !strings.Contains(k, needle) {
			continue
		}
		c, ok := counts[k]
		if !ok {
			c = &ValueCount{V: txt}
			counts[k] = c
		}
		c.N++
	}
	list := make([]ValueCount, 0, len(counts))
	for _, c := range counts {
		list = append(list, *c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].N != list[j].N {
			return list[i].N > list[j].N
		}
		x, y := foldMatch(list[i].V), foldMatch(list[j].V)
		if x != y {
			return x < y
		}
		return list[i].V < list[j].V
	})
	distinct := len(list)
	if len(list) > valuesLimit {
		list = list[:valuesLimit]
	}
	return json.Marshal(struct {
		Values   []ValueCount `json:"values"`
		Distinct int          `json:"distinct"`
	}{list, distinct})
}

func (s *Store) loadInstruments(account string, jobID int64) (*instSource, error) {
	hItems, err := s.instElems(account, jobID, "holdings", "records")
	if err != nil {
		return nil, err
	}
	holdings, err := parseInstRecs(hItems)
	if err != nil {
		return nil, err
	}
	wItems, err := s.instElems(account, jobID, "weights", "snapshots")
	if err != nil {
		return nil, err
	}
	snaps := make([]instSnap, 0, len(wItems))
	for _, raw := range wItems {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		elems_, _ := elems(raw, "symbols")
		syms, err := parseInstRecs(elems_)
		if err != nil {
			return nil, err
		}
		snaps = append(snaps, instSnap{rec: instRec{raw: raw, f: f}, syms: syms})
	}
	sItems, err := s.instElems(account, jobID, "symbol-pnl", "records")
	if err != nil {
		return nil, err
	}
	symPnl, err := parseInstRecs(sItems)
	if err != nil {
		return nil, err
	}
	tItems, err := s.instElems(account, jobID, "trades", "records")
	if err != nil {
		return nil, err
	}
	trades, err := parseInstRecs(tItems)
	if err != nil {
		return nil, err
	}
	ids := map[string]instIdentity{}
	for _, r := range holdings {
		if r.sym != "" {
			if _, ok := ids[r.sym]; !ok {
				ids[r.sym] = idOf(r.f)
			}
		}
	}
	for _, r := range symPnl {
		if r.sym != "" {
			if _, ok := ids[r.sym]; !ok {
				ids[r.sym] = idOf(r.f)
			}
		}
	}
	return &instSource{holdings, snaps, symPnl, trades, ids}, nil
}

// instElems reads one target's list for the account overlay or a job's
// stored report. The account overlay stores record-set rows per record
// and split/whole fragments (trades) as one block at mkey="".
func (s *Store) instElems(account string, jobID int64, target, list string) ([][]byte, error) {
	if jobID != 0 {
		var raw []byte
		err := s.db.QueryRow(`SELECT report FROM reports WHERE job_id=? AND target=?`,
			jobID, target).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		items, _ := elems(raw, list)
		return items, nil
	}
	if target == "trades" {
		var raw []byte
		err := s.db.QueryRow(`SELECT rec FROM overlay WHERE account=? AND target='trades' AND mkey=''`,
			account).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		items, _ := elems(raw, "records")
		return items, nil
	}
	rows, err := s.db.Query(`SELECT rec FROM overlay WHERE account=? AND target=?
	  AND mkey<>? ORDER BY pdate, mkey`, account, target, scalarKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items [][]byte
	for rows.Next() {
		var rec []byte
		if err := rows.Scan(&rec); err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func parseInstRecs(items [][]byte) ([]instRec, error) {
	out := make([]instRec, 0, len(items))
	for _, raw := range items {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		sym, _ := jstrOf(f["symbol"])
		out = append(out, instRec{raw: raw, f: f, sym: sym})
	}
	return out, nil
}

func idOf(f map[string]json.RawMessage) instIdentity {
	get := func(k string) string {
		s, _ := jstrOf(f[k])
		return s
	}
	return instIdentity{get("description"), get("instrument"), get("sector"), get("currency")}
}

func instStr(f map[string]json.RawMessage, k string) string {
	s, _ := jstrOf(f[k])
	return s
}

func containedSpan(f map[string]json.RawMessage, from, to string) bool {
	sf, st, ok := spanOf(f)
	if !ok {
		return false
	}
	lo, hi := pref7(from), pref7(to)
	if lo == "" {
		lo = "0000-01"
	}
	if hi == "" {
		hi = "9999-12"
	}
	return sf >= lo && st <= hi
}

func rawOrNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage("null")
	}
	return raw
}

func mustRawStr(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

func instRowRaw(f map[string]json.RawMessage) []byte {
	var b bytes.Buffer
	b.WriteString(`{"symbol":`)
	b.Write(f["symbol"])
	b.WriteString(`,"description":`)
	b.Write(f["description"])
	b.WriteString(`,"instrument":`)
	b.Write(f["instrument"])
	b.WriteString(`,"sector":`)
	b.Write(f["sector"])
	b.WriteString(`,"currency":`)
	b.Write(f["currency"])
	b.WriteString(`,"is_open":`)
	b.Write(f["is_open"])
	b.WriteString(`,"market_value":`)
	b.Write(f["market_value"])
	b.WriteString(`,"unrealized_pnl":`)
	b.Write(f["unrealized_pnl"])
	b.WriteByte('}')
	return b.Bytes()
}

func classRank(c string) int {
	for i, x := range []string{"Stocks", "ETFs", "Options", "Futures"} {
		if c == x {
			return i
		}
	}
	if c == "" {
		return 99
	}
	return 4
}

func (src *instSource) roster(from, to string) ([]*rowItem, []instClassCount, string) {
	ev := map[string]bool{}
	for _, r := range src.holdings {
		if r.sym != "" && windowKeeps(r.f, from, to) {
			ev[r.sym] = true
		}
	}
	for _, sn := range src.snaps {
		if windowKeeps(sn.rec.f, from, to) {
			for _, sr := range sn.syms {
				if sr.sym != "" {
					ev[sr.sym] = true
				}
			}
		}
	}
	windowed := from != "" || to != ""
	for _, r := range src.symPnl {
		if r.sym != "" && (!windowed || containedSpan(r.f, from, to)) {
			ev[r.sym] = true
		}
	}
	for _, r := range src.trades {
		if r.sym != "" && (!windowed || containedSpan(r.f, from, to)) {
			ev[r.sym] = true
		}
	}

	holdBy := map[string]instRec{}
	for _, r := range src.holdings {
		if r.sym == "" || !windowKeeps(r.f, from, to) {
			continue
		}
		prev, ok := holdBy[r.sym]
		if !ok || instStr(r.f, "as_of") > instStr(prev.f, "as_of") {
			holdBy[r.sym] = r
		}
	}
	openSp := map[string]instRec{}
	for _, r := range src.symPnl {
		if r.sym != "" && windowKeeps(r.f, from, to) {
			openSp[r.sym] = r // last row wins, document order
		}
	}

	syms := make([]string, 0, len(ev))
	for sym := range ev {
		if src.ids[sym].instrument != "Cash" {
			syms = append(syms, sym)
		}
	}
	sort.Strings(syms)

	items := make([]*rowItem, 0, len(syms))
	cc := map[string]int{}
	asOf := ""
	for _, sym := range syms {
		id := src.ids[sym]
		f := map[string]json.RawMessage{
			"symbol":      mustRawStr(sym),
			"description": mustRawStr(id.description),
			"instrument":  mustRawStr(id.instrument),
			"sector":      mustRawStr(id.sector),
			"currency":    mustRawStr(id.currency),
		}
		status := json.RawMessage("null")
		mv, up := json.RawMessage("null"), json.RawMessage("null")
		if r, ok := holdBy[sym]; ok {
			status = json.RawMessage(`"open"`)
			mv = rawOrNull(r.f["market_value"])
			up = rawOrNull(r.f["unrealized_pnl"])
			if a := instStr(r.f, "as_of"); a > asOf {
				asOf = a
			}
		} else if p, ok := openSp[sym]; ok {
			var open bool
			if err := json.Unmarshal(p.f["is_open"], &open); err == nil && open {
				status = json.RawMessage(`"open"`)
			} else {
				status = json.RawMessage(`"closed"`)
			}
		}
		f["is_open"] = status
		f["market_value"] = mv
		f["unrealized_pnl"] = up
		items = append(items, &rowItem{f: f, raw: instRowRaw(f)})
		cc[id.instrument]++
	}
	counts := make([]instClassCount, 0, len(cc))
	for k, n := range cc {
		counts = append(counts, instClassCount{Instrument: k, Count: n})
	}
	sort.Slice(counts, func(i, j int) bool {
		ri, rj := classRank(counts[i].Instrument), classRank(counts[j].Instrument)
		if ri != rj {
			return ri < rj
		}
		return counts[i].Instrument < counts[j].Instrument
	})
	return items, counts, asOf
}

var instSearchCols = []string{
	"symbol", "description", "sector", "currency",
	"is_open", "market_value", "unrealized_pnl",
}

func instMatches(f map[string]json.RawMessage, t qTerms) bool {
	for _, b := range t.bare {
		hit := false
		for _, col := range instSearchCols {
			if strings.Contains(foldMatch(colText(f[col])), b) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	for col, vals := range t.cols {
		if maskedCol(col) {
			return false
		}
		raw := fieldOf(f, col)
		txt := foldMatch(colText(raw))
		hit := false
		for _, v := range vals {
			if txt == v || (v == "(blank)" && isBlankCol(raw)) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}
