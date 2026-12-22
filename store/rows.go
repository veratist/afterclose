package store

// rows.go serves one page of a heavy table list with server-side
// window/filter/sort: rows travel as raw JSON literal slices, so exact
// decimals survive and nothing re-marshals. The web twin of rowsLaw is
// web/src/lib/rows.js.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ErrNoRowsTarget: the endpoint serves only the heavy set below.
var ErrNoRowsTarget = errors.New("unknown rows target")

// ErrMaskedCol: masked columns answer no filter and no value list.
var ErrMaskedCol = errors.New("column not filterable")

// rowsLimitMax is the per-request cap (250).
const rowsLimitMax = 250

// valuesLimit caps the filter menu's distinct-value reply (top by count).
const valuesLimit = 300

type rowsSpec struct {
	list  string // the array key to page over
	whole bool   // source is one stored fragment, not overlay rows
}

// rowsLaw is the heavy-table set: the lists a single account space
// reaches thousands of rows on. Fixed-field tables filter in the
// browser and are absent here by design.
var rowsLaw = map[string]rowsSpec{
	"window-performance": {list: "records"},
	"holdings":           {list: "records"},
	"symbol-pnl":         {list: "records"},
}

// RowsQuery is one page request. From/To are the month-prefix bounds
// period.js windowOf produces; "" bounds stay open. The day pick never
// reaches the server (the client renders the empty state itself).
type RowsQuery struct {
	Q             string // substring match across the row's non-masked fields
	Sort, Dir     string // Dir ""|"asc"|"desc"
	From, To      string
	Offset, Limit int
}

// Rows pages one target's rows for one surface: the account's overlay
// space (account != "") or one job's stored report (jobID != 0). The
// reply body is fragment-shaped — {"<list>":[raw…],"total":N,"matched":M}
// — assembled by byte splice; total counts windowed rows, matched
// counts filtered rows.
func (s *Store) Rows(account string, jobID int64, target string, q RowsQuery) ([]byte, error) {
	spec, ok := rowsLaw[target]
	if !ok {
		return nil, ErrNoRowsTarget
	}
	items, err := s.rowsSource(account, jobID, target, spec)
	if err != nil {
		return nil, err
	}
	var kept []*rowItem
	for _, raw := range items {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		it := &rowItem{f: f, raw: raw}
		if windowKeeps(f, q.From, q.To) {
			kept = append(kept, it)
		}
	}
	total := len(kept)
	if q.Q != "" {
		terms := parseQ(q.Q)
		var hit []*rowItem
		for _, it := range kept {
			if rowMatchesTerms(it.f, terms) {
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
	out.WriteString(`{"`)
	out.WriteString(spec.list)
	out.WriteString(`":[`)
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
	out.WriteString(`}`)
	return out.Bytes(), nil
}

type rowItem struct {
	f   map[string]json.RawMessage
	raw []byte
}

func (s *Store) rowsSource(account string, jobID int64, target string, spec rowsSpec) ([][]byte, error) {
	if spec.whole || jobID != 0 {
		var raw []byte
		var err error
		if jobID != 0 {
			err = s.db.QueryRow(`SELECT report FROM reports WHERE job_id=? AND target=?`,
				jobID, target).Scan(&raw)
		} else {
			err = s.db.QueryRow(`SELECT rec FROM overlay WHERE account=? AND target=? AND mkey=''`,
				account, target).Scan(&raw)
		}
		if err != nil {
			// A space without this target is an empty list, not an error
			// (the key simply is not in the fragment).
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			return nil, err
		}
		items, _ := elems(raw, spec.list)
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

// windowKeeps mirrors period.js per(): undated rows survive any window,
// dated rows need [from,to] to overlap the month bounds; "" bounds open.
func windowKeeps(f map[string]json.RawMessage, from, to string) bool {
	if from == "" && to == "" {
		return true
	}
	sf, st, ok := spanOf(f)
	if !ok {
		return true
	}
	return sf <= to && st >= from
}

var spanYMD = regexp.MustCompile(`^\d{4}-\d{2}`)
var spanYear = regexp.MustCompile(`^\d{4}$`)

// spanOf is the Go port of period.js span(): the row's month bounds from
// whichever date keys it carries; ok=false means undated.
func spanOf(f map[string]json.RawMessage) (from, to string, ok bool) {
	pf, pfStr := jstrOf(f["period_from"])
	pt, ptStr := jstrOf(f["period_to"])
	if pfStr || ptStr {
		s := pt
		if !ptStr {
			s = pf
		}
		return pref7(pf), pref7(s), true
	}
	if fr, isStr := jstrOf(f["from"]); isStr && spanYMD.MatchString(fr) {
		t := fr
		if tt, ok := jstrOf(f["to"]); ok {
			t = tt
		}
		return pref7(fr), pref7(t), true
	}
	for _, k := range []string{"month", "pay_month", "date", "period_end", "as_of", "start", "flat_date"} {
		if v, isStr := jstrOf(f[k]); isStr && spanYMD.MatchString(v) {
			return pref7(v), pref7(v), true
		}
	}
	// year reads like JS String(r.year ?? ''): a string or number token.
	if y, ok := tokenText(f["year"]); ok && spanYear.MatchString(y) {
		return y + "-01", y + "-12", true
	}
	return "", "", false
}

func pref7(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

// jstrOf returns the unescaped value of a JSON string token.
func jstrOf(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// maskedKeys never take part in a search, at any depth: probing them
// would reveal whether an id exists (the client-side rule: these columns
// get no input and print masked).
var maskedKeys = map[string]bool{"account": true, "members": true}

// rowMatches reports whether any non-masked value of the row folds to
// text containing the needle. The web twin is Table.svelte's folded
// substring match across the card's non-masked columns (cell() text or
// raw value text), one term of the query grammar below.
func rowMatches(f map[string]json.RawMessage, needle string) bool {
	for k, raw := range f {
		if maskedKeys[k] {
			continue
		}
		if strings.Contains(foldMatch(valueText(raw)), needle) {
			return true
		}
	}
	return false
}

// valueText flattens one JSON value to searchable text: strings
// unescaped, arrays comma-joined, objects recursed, numbers/bools/null
// verbatim.
func valueText(raw json.RawMessage) string {
	if s, ok := jstrOf(raw); ok {
		return s
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		parts := make([]string, len(arr))
		for i, e := range arr {
			parts[i] = valueText(e)
		}
		return strings.Join(parts, ",")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		var parts []string
		for k, v := range obj {
			if !maskedKeys[k] {
				parts = append(parts, valueText(v))
			}
		}
		return strings.Join(parts, ",")
	}
	return string(raw)
}

func tokenText(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	if s, ok := jstrOf(raw); ok {
		return s, true
	}
	return string(raw), true
}

// foldMatch: case-fold, strip commas.
func foldMatch(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), ",", "")
}

// sortRows: numeric columns compare by parsed value (compare KEY only —
// displayed bytes never pass through a float), text columns case-fold;
// missing/null values sort last in either direction; ties keep the
// source order (document order).
func sortRows(items []*rowItem, col string, desc bool) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := fieldOf(items[i].f, col), fieldOf(items[j].f, col)
		ma, mb := missingCol(a), missingCol(b)
		if ma || mb {
			return !ma && mb // missing sinks to the tail either way
		}
		less, tie := cmpCol(a, b)
		return !tie && less != desc
	})
}

// fieldOf resolves a column key, dotted for nested records
// (bought.proceeds_base); the web twin maps flattened card columns
// back to stored paths (web/src/lib/rows.js).
func fieldOf(f map[string]json.RawMessage, col string) json.RawMessage {
	if raw, ok := f[col]; ok || !strings.Contains(col, ".") {
		return raw
	}
	cur := f
	segs := strings.Split(col, ".")
	for _, seg := range segs[:len(segs)-1] {
		raw, ok := cur[seg]
		if !ok {
			return nil
		}
		var next map[string]json.RawMessage
		if json.Unmarshal(raw, &next) != nil {
			return nil
		}
		cur = next
	}
	return cur[segs[len(segs)-1]]
}

func missingCol(raw json.RawMessage) bool {
	t := string(raw)
	return len(raw) == 0 || t == "null"
}

func cmpCol(a, b json.RawMessage) (less, tie bool) {
	as, _ := tokenText(a)
	bs, _ := tokenText(b)
	if av, err := strconv.ParseFloat(as, 64); err == nil {
		if bv, err := strconv.ParseFloat(bs, 64); err == nil {
			return av < bv, av == bv
		}
	}
	x, y := foldMatch(as), foldMatch(bs)
	return x < y, x == y
}

// --- query grammar (mirror of web/src/lib/query.js) -------------------
//
// q is whitespace-separated terms; "..." quotes a term or value, \" and \\
// escape. A bare word or quoted phrase is a folded substring match across
// the row's non-masked values (rowMatches); bare terms AND together. A
// col:value term (col = stored path, dotted for nested records) requires
// the column's cell text to equal value folded (commas stripped); repeated
// terms for one column OR, different columns AND. "(blank)" matches
// missing/null/empty cells. Masked columns never match.

type qTerms struct {
	bare []string            // folded substrings
	cols map[string][]string // stored path -> folded values (OR)
}

func parseQ(q string) qTerms {
	t := qTerms{cols: map[string][]string{}}
	n := len(q)
	i := 0
	quoted := func() string {
		var b strings.Builder
		j := i + 1
		for j < n && q[j] != '"' {
			if q[j] == '\\' && j+1 < n {
				b.WriteByte(q[j+1])
				j += 2
			} else {
				b.WriteByte(q[j])
				j++
			}
		}
		i = min(j+1, n)
		return b.String()
	}
	until := func(stop string) string {
		st := i
		for i < n && strings.IndexByte(stop, q[i]) < 0 {
			i++
		}
		return q[st:i]
	}
	for i < n {
		for i < n && strings.IndexByte(" 	\r\n", q[i]) >= 0 {
			i++
		}
		if i >= n {
			break
		}
		var key string
		if q[i] == '"' {
			key = quoted()
		} else {
			key = until(" 	\r\n\":")
		}
		if i < n && q[i] == ':' {
			i++
			var val string
			if i < n && q[i] == '"' {
				val = quoted()
			} else {
				val = until(" 	\r\n")
			}
			if val == "" {
				continue
			}
			v := foldMatch(val)
			dup := false
			for _, x := range t.cols[key] {
				if x == v {
					dup = true
					break
				}
			}
			if !dup {
				t.cols[key] = append(t.cols[key], v)
			}
		} else if key != "" {
			t.bare = append(t.bare, foldMatch(key))
		}
	}
	return t
}

func rowMatchesTerms(f map[string]json.RawMessage, t qTerms) bool {
	for _, b := range t.bare {
		if !rowMatches(f, b) {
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

// maskedCol reports whether a dotted column path touches a masked key.
func maskedCol(col string) bool {
	for _, seg := range strings.Split(col, ".") {
		if maskedKeys[seg] {
			return true
		}
	}
	return false
}

// colText is the filter twin of fmt.js cell() for text columns:
// missing/null print "n/a", strings pass through, arrays join ", ".
func colText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "n/a"
	}
	if s, ok := jstrOf(raw); ok {
		return s
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		parts := make([]string, len(arr))
		for i, e := range arr {
			parts[i] = colText(e)
		}
		return strings.Join(parts, ", ")
	}
	return string(raw)
}

func isBlankCol(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	s := string(raw)
	return s == "null" || s == `""`
}

// ValueCount is one distinct value of a column filter menu.
type ValueCount struct {
	V string `json:"v"`
	N int    `json:"n"`
}

// RowValues lists the distinct displayed cell texts (with row counts) of
// one heavy-list column over a window, top valuesLimit by count; q filters
// the value list by folded substring. Distinct counts the matches before
// the cap. col is a stored path (rows.js maps card keys through ROWS_LAW).
func (s *Store) RowValues(account, target, col, from, to, q string) ([]byte, error) {
	spec, ok := rowsLaw[target]
	if !ok {
		return nil, ErrNoRowsTarget
	}
	if col == "" {
		return nil, errors.New("col required")
	}
	if maskedCol(col) {
		return nil, ErrMaskedCol
	}
	items, err := s.rowsSource(account, 0, target, spec)
	if err != nil {
		return nil, err
	}
	needle := foldMatch(q)
	type vc struct {
		v string
		n int
	}
	counts := map[string]*vc{}
	for _, raw := range items {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		if !windowKeeps(f, from, to) {
			continue
		}
		txt := colText(fieldOf(f, col))
		k := foldMatch(txt)
		if needle != "" && !strings.Contains(k, needle) {
			continue
		}
		c, ok := counts[k]
		if !ok {
			c = &vc{v: txt}
			counts[k] = c
		}
		c.n++
	}
	list := make([]ValueCount, 0, len(counts))
	for _, c := range counts {
		list = append(list, ValueCount{V: c.v, N: c.n})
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
