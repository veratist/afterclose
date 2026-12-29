package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type seriesCfg struct {
	target, array, from, to, freq, dim string
}

// seriesTargets maps each chartable report to the dated array inside it:
// the array key, the period keys on each element, the frequency ("rec"
// means take the element's own "frequency" field), and the record key to
// lift into the dim column ("" for single-series targets). Shapes mirror
// statementkit's nav-series, the NAV carrier for both families —
// statement blocks and portfolio point records each carry "frequency",
// so the "rec" mode covers both shapes.
var seriesTargets = []seriesCfg{
	{"nav-series", "records", "period_from", "period_to", "rec", ""},
	{"twr", "records", "period_from", "period_to", "rec", ""},
	{"attribution", "records", "period_from", "period_to", "rec", ""},
	{"idle-cash", "months", "month", "month", "monthly", ""},
	{"income", "account_years", "year", "year", "annual", ""},
	{"subset-calendar", "weeks", "week_of", "week_of", "weekly", ""},
	// Portfolio-analysis timeseries: the entity-consolidated report
	// belongs to the job's own space — an entity PA job is stamped with
	// the consolidated account. Their records carry no frequency of their
	// own — "top" takes the report's (serialised before the array by the
	// library).
	{"return-series", "records", "period_from", "period_to", "top", ""},
	{"growth-series", "records", "period_from", "period_to", "top", ""},
	{"allocation-series", "records", "period_from", "period_to", "top", "class"},
	{"perf-summary", "records", "period_from", "period_to", "top", ""},
	// Per-symbol history for the Instruments page: one dim row per
	// position record; freq is the literal 'asof' — holdings are
	// point-in-time, not periods.
	{"holdings", "records", "as_of", "as_of", "asof", "symbol"},
}

// snapshots stores every dated record of the chartable targets inside the
// import's own transaction (one commit per import), under the job's own
// account space — an entity PA job stamped with the consolidated account
// feeds that account's charts, and the read fallback to 'all' stays a
// view-only semantic. Account-stamped records (spanning sessions) instead
// land in the member's own space, plus an attributed copy in the session
// space (dim = member id) wherever the dim column is free. rec holds the
// element's RAW bytes sliced from the report text — exact decimals survive;
// numbers are never decoded here.
func snapshots(tx *sql.Tx, jobID int64, account string, targets map[string]json.RawMessage) error {
	idx, err := loadFamilyIndex(tx)
	if err != nil {
		return err
	}
	fids, levels := jobFamilyRouting(targets["family"], idx, []string{account})
	var fam *familySnap
	if len(fids) > 0 {
		fam = &familySnap{idx: idx, fids: fids, levels: levels}
	}
	for _, cfg := range seriesTargets {
		raw, ok := targets[cfg.target]
		if !ok {
			continue
		}
		if err := snapshotArray(tx, jobID, account, cfg, raw, fam); err != nil {
			return err
		}
	}
	if raw, ok := targets["weights"]; ok {
		if err := snapshotWeights(tx, jobID, account, raw, fam); err != nil {
			return err
		}
	}
	return nil
}

// familySnap routes a job's dated records into its family's synthetic
// consolidated space: family-level sessions copy native (unattributed)
// series, member sessions add attributed copies (dim = member account)
// where the dim column is free.
type familySnap struct {
	idx    *familyIndex
	fids   []string
	levels map[string]bool
}

func (fs *familySnap) copySeries(tx *sql.Tx, jobID int64, account, own string,
	cfg seriesCfg, freq, dim, from, to string, rec []byte) error {
	if fs == nil {
		return nil
	}
	if own != "" {
		if cfg.dim != "" {
			return nil
		}
		fid := fs.idx.byAccount[own]
		if !fs.idx.space(fid) {
			return nil
		}
		return putSeries(tx, jobID, fid, cfg.target, freq, own, from, to, rec)
	}
	for _, fid := range fs.fids {
		sc := fs.idx.scopes[fid]
		if sc == nil || len(sc.accounts) < 2 {
			continue
		}
		if fs.levels[fid] {
			if err := putSeries(tx, jobID, fid, cfg.target, freq, dim, from, to, rec); err != nil {
				return err
			}
			continue
		}
		if cfg.dim != "" || !sc.accounts[account] {
			continue
		}
		if err := putSeries(tx, jobID, fid, cfg.target, freq, account, from, to, rec); err != nil {
			return err
		}
	}
	return nil
}

// elems slices the raw bytes of every element of the top-level array
// under key out of the report text — exact decimals survive, nothing
// re-marshals (the InputOffset trick both series snapshots and the
// overlay merge store) — plus the report-level "frequency" for the
// "top" freq mode. A missing key or a non-array value yields no items.
func elems(raw []byte, key string) (items [][]byte, topFreq string) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	t, err := dec.Token()
	if d, ok := t.(json.Delim); err != nil || !ok || d != '{' {
		return nil, ""
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return items, topFreq
		}
		if k == key {
			a, err := dec.Token()
			if d, ok := a.(json.Delim); err != nil || !ok || d != '[' {
				return items, topFreq
			}
			for dec.More() {
				open, err := dec.Token()
				if d, ok := open.(json.Delim); err != nil || !ok || d != '{' {
					return items, topFreq // array of non-objects
				}
				start := dec.InputOffset() - 1
				for dec.More() {
					var v json.RawMessage
					if dec.Decode(&v) != nil {
						return items, topFreq
					}
				}
				if _, err := dec.Token(); err != nil { // consume '}'
					return items, topFreq
				}
				items = append(items, raw[start:dec.InputOffset()])
			}
			if _, err := dec.Token(); err != nil { // consume ']'
				return items, topFreq
			}
			continue
		}
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return items, topFreq
		}
		if k == "frequency" {
			topFreq = keyStr(skip)
		}
	}
	return items, topFreq
}

func snapshotArray(tx *sql.Tx, jobID int64, account string, cfg seriesCfg, raw []byte, fam ...*familySnap) error {
	var fs *familySnap
	if len(fam) > 0 {
		fs = fam[0]
	}
	items, topFreq := elems(raw, cfg.array)
	for _, rec := range items {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(rec, &fields); err != nil {
			return err
		}
		from, to := keyStr(fields[cfg.from]), keyStr(fields[cfg.to])
		// "????" is statementkit's unparseable-date marker: undated
		// records are skips, not errors.
		if from == "" || to == "" || from == "????" || to == "????" {
			continue
		}
		freq := cfg.freq
		switch freq {
		case "rec":
			if freq = keyStr(fields["frequency"]); freq == "" {
				continue
			}
		case "top":
			if freq = topFreq; freq == "" {
				continue
			}
		}
		dim := ""
		if cfg.dim != "" {
			dim = keyStr(fields[cfg.dim])
			if dim == "" {
				continue // dim-keyed rows without an identity are unkeyable
			}
		}
		own := recordAccount(fields, account)
		if own == "" {
			if err := putSeries(tx, jobID, account, cfg.target, freq, dim, from, to, rec); err != nil {
				return err
			}
			if err := fs.copySeries(tx, jobID, account, "", cfg, freq, dim, from, to, rec); err != nil {
				return err
			}
			continue
		}
		// A stamped record belongs to its own account's space; last-wins
		// inside the session space would silently land one arbitrary
		// member's book on every other member's chart.
		if err := putSeries(tx, jobID, own, cfg.target, freq, dim, from, to, rec); err != nil {
			return err
		}
		// Where the dim column is free, the session space also gets an
		// attributed copy (dim = member id): consolidated reads show
		// member cells with account attribution (per-account-keyed
		// rows in 'all').
		if cfg.dim == "" {
			if err := putSeries(tx, jobID, account, cfg.target, freq, own, from, to, rec); err != nil {
				return err
			}
		}
		if err := fs.copySeries(tx, jobID, account, own, cfg, freq, dim, from, to, rec); err != nil {
			return err
		}
	}
	return nil
}

// recordAccount is the per-record account stamp statementkit prepends only
// when a session spans more than one scope. "" means unstamped, or stamped
// equal to the session space (a member's own book — no routing needed).
func recordAccount(fields map[string]json.RawMessage, account string) string {
	a := acctTokens([]string{keyStr(fields["account"])})
	if len(a) == 1 && a[0] != account {
		return a[0]
	}
	return ""
}

func putSeries(tx *sql.Tx, jobID int64, account, target, freq, dim, from, to string, rec []byte) error {
	_, err := tx.Exec(`INSERT OR REPLACE INTO series(job_id, account,
	  target, frequency, dim, period_from, period_to, rec)
	  VALUES(?,?,?,?,?,?,?,?)`,
		jobID, account, target, freq, dim, from, to, string(rec))
	return err
}

// keyStr turns a fragment scalar into its key: quotes are trimmed, so
// an unquoted number (a year token) reads the same as its quoted form.
func keyStr(v json.RawMessage) string {
	s := string(v)
	return strings.Trim(s, `"`)
}

// snapshotWeights lifts the per-symbol rows out of weights' nested
// snapshots: rec = the symbol element's raw bytes, dim = its symbol,
// period = the parent snapshot's date. Same raw-bytes rule as
// snapshotArray — nothing re-marshals.
func snapshotWeights(tx *sql.Tx, jobID int64, account string, raw []byte, fam ...*familySnap) error {
	var fs *familySnap
	if len(fam) > 0 {
		fs = fam[0]
	}
	snaps, _ := elems(raw, "snapshots")
	for _, snap := range snaps {
		var top map[string]json.RawMessage
		if err := json.Unmarshal(snap, &top); err != nil {
			return err
		}
		date := keyStr(top["date"])
		if date == "" || date == "????" {
			continue
		}
		syms, _ := elems(snap, "symbols")
		// Same routing rule as snapshotArray; the dim column is taken by
		// the symbol, so a spanning book's rows go to the member's space
		// and the session space keeps an honest gap instead of a
		// last-wins lie.
		own := recordAccount(top, account)
		space := account
		if own != "" {
			space = own
		}
		for _, rec := range syms {
			var f map[string]json.RawMessage
			if err := json.Unmarshal(rec, &f); err != nil {
				return err
			}
			sym := keyStr(f["symbol"])
			if sym == "" {
				continue
			}
			if err := putSeries(tx, jobID, space, "weights", "asof", sym, date, date, rec); err != nil {
				return err
			}
			if fs != nil && own == "" {
				for _, fid := range fs.fids {
					sc := fs.idx.scopes[fid]
					if sc == nil || len(sc.accounts) < 2 || !fs.levels[fid] {
						continue
					}
					if err := putSeries(tx, jobID, fid, "weights", "asof", sym, date, date, rec); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// seriesLawKey/seriesLawVersion identify the snapshot law BY CONTENT:
// any edit to seriesTargets or the weights nested pass changes the hash,
// so already-materialized DBs get their series wiped and refilled at the
// next boot instead of sitting half-shaped under a stale constant.
const seriesLawKey = "series_law"

var seriesLawVersion = seriesLawHash()

func seriesLawHash() string {
	h := sha256.New()
	for _, c := range seriesTargets {
		fmt.Fprintf(h, "%s\x1e%s\x1e%s\x1e%s\x1e%s\x1e%s\n",
			c.target, c.array, c.from, c.to, c.freq, c.dim)
	}
	fmt.Fprint(h, "weights-nested-v1\n")
	fmt.Fprint(h, "route:account-space+attributed-dim-v1\n")
	fmt.Fprint(h, "implied-pnl-v1\n")
	fmt.Fprint(h, "flex-dw-title-v1\n")
	fmt.Fprint(h, "unified-period-pnl-v1\n")
	fmt.Fprint(h, "family-spaces-v1\n")
	return hex.EncodeToString(h.Sum(nil))
}

// syncSeriesLaw wipes the snapshot cache when the rule hash changed. Wiped jobs
// lose their law stamp and match staleSQL's stamp clause, so the backfill
// pass re-lists and re-parses every done job through the existing
// one-tx-per-job path; a crash mid-run resumes because wiped jobs stay stale.
func (s *Store) syncSeriesLaw() error {
	v, err := getSetting(s.db, seriesLawKey)
	if err != nil {
		return err
	}
	if v == seriesLawVersion {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM series`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE jobs SET series_law=''`); err != nil {
		return err
	}
	if err := putSetting(tx, seriesLawKey, seriesLawVersion); err != nil {
		return err
	}
	return tx.Commit()
}

type SeriesPoint struct {
	Frequency  string          `json:"frequency"`
	Dim        string          `json:"dim,omitempty"`
	PeriodFrom string          `json:"period_from"`
	PeriodTo   string          `json:"period_to"`
	Rec        json.RawMessage `json:"rec"`
}

// Series returns chart points for one account space, newest job winning
// per (frequency, dim, period). The account's own rows win; the
// consolidated 'all' space is the fallback only when the account has
// none. One space per read, never a mix: combining U-account rows and
// 'all' pull rows would double-count a period.
func (s *Store) Series(account, target string) (string, []SeriesPoint, error) {
	used := account
	if strings.HasPrefix(account, familyPrefix) {
		used = account
	} else if used == "" || used == "all" {
		used = "all"
	} else {
		var one int
		err := s.db.QueryRow(`SELECT 1 FROM series WHERE account=? AND
		  target=? LIMIT 1`, account, target).Scan(&one)
		if err != nil {
			used = "all"
			if idx, ierr := loadFamilyIndex(s.db); ierr == nil {
				if fid := idx.byAccount[account]; fid != "" && idx.space(fid) {
					used = fid
				}
			}
		}
	}
	rows, err := s.db.Query(`SELECT frequency, dim, period_from, period_to, rec
	  FROM series s WHERE account=? AND target=? AND NOT EXISTS (
	    SELECT 1 FROM series x WHERE x.account=s.account AND
	      x.target=s.target AND x.frequency=s.frequency AND
	      x.dim=s.dim AND x.period_from=s.period_from AND (
	        -- A flex row beats an upload row on the same key regardless of
	        -- recency: ChangeInNAV carries the dollar P&L and opening NAV a
	        -- PA point lacks, so a newer PA upload must not drop them (the
	        -- overlay's "flex refreshes records" rule, mirrored for reads).
	        -- Same provenance: newest job wins.
	        ((SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=x.job_id)) = 1 AND
	         (SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=s.job_id)) = 0)
	        OR ((SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=x.job_id)) =
	            (SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=s.job_id)) AND
	            x.job_id > s.job_id)))
	  ORDER BY frequency, dim, period_from`, used, target)
	if err != nil {
		return used, nil, err
	}
	defer rows.Close()
	pts := []SeriesPoint{}
	for rows.Next() {
		var p SeriesPoint
		var rec string
		if err := rows.Scan(&p.Frequency, &p.Dim, &p.PeriodFrom,
			&p.PeriodTo, &rec); err != nil {
			return used, nil, err
		}
		p.Rec = json.RawMessage(rec)
		pts = append(pts, p)
	}
	return used, pts, rows.Err()
}
