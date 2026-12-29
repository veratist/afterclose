package store

// The overlay is the app's per-account report: one materialized merge of
// every done job's fragments (the import ledger stays the immutable
// source). Records travel as raw JSON literal slices — the series `rec`
// discipline — so exact decimals survive and nothing re-marshals numbers.

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/heshiming/afterclose/parse"
)

// lawKey is the settings row storing the overlay rule version.
// lawVersion identifies overlayLaw by content: any edit re-wipes and
// replays the overlay at boot.
const lawKey = "overlay_law"

var lawVersion = lawHash()

func lawHash() string {
	targets := make([]string, 0, len(overlayLaw))
	for t := range overlayLaw {
		targets = append(targets, t)
	}
	sort.Strings(targets)
	h := sha256.New()
	for _, t := range targets {
		l := overlayLaw[t]
		fmt.Fprintf(h, "%s\x1e%d\x1e%s\x1e%s\x1e%s\x1e%s\x1e%s\x1e%s\n",
			t, l.kind, l.list, l.freq, l.dim, l.date,
			strings.Join(l.extra, ","), strings.Join(l.probe, ","))
	}
	// Merge-gate semantics that live outside the merge-rule table
	// (flex-seed relaxes the wholeFragment isFlex veto; splitFragment
	// routes per-account blocks to member spaces; family spaces union
	// members and family-level sessions) must move the hash too.
	fmt.Fprint(h, "flex-seed-v1\nsplit-accounts-v1\nfamily-consolidation-v1\n")
	return hex.EncodeToString(h.Sum(nil))
}

// scalarKey holds a recordSet target's non-list fields (twr's chain,
// perf-summary's frequency…) as one companion row per (account,
// target), taken from the newest fragment that contributed records.
// scalarKey must stay distinct from any record mkey (those start with
// the account key) in SQL comparisons too, so it opens with RS, not NUL.
const (
	scalarKey = "\x1escalars"
	// mkeySep cannot appear inside a JSON string value (control char).
	mkeySep = "\x1f"
)

type lawKind int

const (
	// recordSet merges the fragment's list rows by mkey; the newest
	// import wins per key, and a fragment whose list is empty never
	// clears stored rows (absence never overwrites).
	recordSet lawKind = iota
	// wholeFragment keeps ONE fragment per account: a window aggregate
	// (a fills table, a FIFO view) cannot be row-merged across sessions
	// without re-doing parse math in Go, which AGENTS rule 3 forbids.
	wholeFragment
	// splitFragment is wholeFragment for a spanning session: the
	// fragment carries an accounts[] list of complete per-account
	// blocks. The stamp space keeps the whole fragment; each member
	// space named in it keeps its own block verbatim.
	splitFragment
)

// law names the merge machinery for one target: the list key to merge,
// the record fields feeding the merge key (mkey = account + frequency +
// dim + date + extras), and for wholeFragment/splitFragment the probe
// keys whose emptiness marks a stub fragment (any non-empty passes).
type law struct {
	kind  lawKind
	list  string
	freq  string   // "" | "rec" (in-record) | "top" (fragment-level)
	dim   string   // record field lifted into mkey
	date  string   // record date field (also the assembly order key)
	extra []string // record identity fields
	probe []string // whole/splitFragment: content-check keys
}

// overlayLaw covers every target the app's import list ships. Date/
// identity keys mirror the upstream merge-key contract (statementkit
// docs/src/extractors.md "Merge keys").
var overlayLaw = map[string]law{
	// dated record sets — the same keying seriesCfg uses for charts
	"nav-series":        {recordSet, "records", "rec", "", "period_from", nil, nil},
	"twr":               {recordSet, "records", "rec", "", "period_from", nil, nil},
	"attribution":       {recordSet, "records", "rec", "", "period_from", nil, nil},
	"return-series":     {recordSet, "records", "top", "", "period_from", nil, nil},
	"growth-series":     {recordSet, "records", "top", "", "period_from", nil, nil},
	"perf-summary":      {wholeFragment, "", "", "", "", nil, []string{"records"}},
	"allocation-series": {recordSet, "records", "top", "class", "period_from", nil, nil},
	"xirr":              {recordSet, "records", "", "", "period_from", nil, nil},
	"idle-cash":         {recordSet, "months", "", "", "month", nil, nil},
	"income":            {recordSet, "account_years", "", "", "year", nil, nil},
	"realized-stlt":     {recordSet, "account_years", "", "", "year", nil, nil},
	"fx-exposure":       {recordSet, "months", "", "", "month", nil, nil},
	// snapshot sets (same machinery, date key)
	"weights":    {recordSet, "snapshots", "", "", "date", nil, nil},
	"cash-books": {recordSet, "books", "", "", "as_of", nil, nil},
	"leverage":   {recordSet, "snapshots", "", "", "period_end", nil, nil},
	"allocation": {recordSet, "snapshots", "", "", "period_end", nil, nil},
	// identity-keyed record sets
	"concentration":      {recordSet, "records", "", "", "as_of", []string{"dimension", "name"}, nil},
	"holdings":           {recordSet, "records", "", "", "as_of", []string{"symbol"}, nil},
	"risk-measures":      {recordSet, "records", "", "", "", []string{"measure"}, nil},
	"window-performance": {recordSet, "records", "", "", "", []string{"dimension", "name", "window"}, nil},
	// symbol-pnl v2: one dated row per symbol per unit per window. The
	// in-record window makes row-merge honest — mkey = account +
	// frequency + period_from + symbol + period_to, pdate = period_from.
	"symbol-pnl": {recordSet, "records", "rec", "", "period_from", []string{"symbol", "period_to"}, nil},
	// one leg per account, no date
	"financing-legs": {recordSet, "legs", "", "", "", nil, nil},
	// window aggregates: newest qualifying fragment replaces wholesale
	"wash-sales":       {wholeFragment, "", "", "", "", nil, []string{"symbols"}},
	"basis-recon":      {wholeFragment, "", "", "", "", nil, []string{"symbols"}},
	"economics":        {wholeFragment, "", "", "", "", nil, []string{"records"}},
	"borrow-fees":      {wholeFragment, "", "", "", "", nil, []string{"blocks"}},
	"quality":          {wholeFragment, "", "", "", "", nil, []string{"checks"}},
	"account-rollup":   {wholeFragment, "", "", "", "", nil, []string{"records"}},
	"risk-series":      {wholeFragment, "", "", "", "", nil, []string{"series"}},
	"risk-ratios":      {wholeFragment, "", "", "", "", nil, []string{"series"}},
	"tail-risk":        {wholeFragment, "", "", "", "", nil, []string{"series"}},
	"interest":         {wholeFragment, "", "", "", "", nil, []string{"rows"}},
	"dividends":        {wholeFragment, "", "", "", "", nil, []string{"symbols"}},
	"perf-attribution": {wholeFragment, "", "", "", "", nil, []string{"effects"}},
	"stock-loan":       {wholeFragment, "", "", "", "", nil, []string{"symbols"}},
	"ledger":           {wholeFragment, "", "", "", "", nil, []string{"legs"}},
	"family":           {wholeFragment, "", "", "", "", nil, []string{"families"}},
	"subset-calendar":  {wholeFragment, "", "", "", "", nil, []string{"calendar"}},
	"ticker-map":       {wholeFragment, "", "", "", "", nil, []string{"sections"}},
	// per-account aggregates: spanning sessions carry an accounts[] list
	// of complete per-account blocks; the stamp space keeps the whole
	// fragment, each named member space its own block verbatim.
	"trades":      {splitFragment, "accounts", "", "", "", nil, []string{"fills"}},
	"flow-timing": {splitFragment, "accounts", "", "", "", nil, []string{"events", "dated_flows"}},
	"roll-yield":  {splitFragment, "accounts", "", "", "", nil, []string{"rolls"}},
}

// accountSpaces are the overlay spaces one job touches: its own stamp
// plus every account id the report meta proves. 'all'-stamped sessions
// also reach members, gated per record inside applyJob.
func accountSpaces(stamp string, m parse.Meta) []string {
	out := []string{stamp}
	for _, a := range acctTokens(m.Accounts) {
		if a != stamp {
			out = append(out, a)
		}
	}
	return out
}

// jobSpaces reads a stored job's spaces (meta verbatim from the ledger).
func jobSpaces(jobID int64, tx *sql.Tx) (string, []string, error) {
	var stamp, raw string
	if err := tx.QueryRow(`SELECT account_id, meta FROM jobs WHERE id=?`,
		jobID).Scan(&stamp, &raw); err != nil {
		return "", nil, err
	}
	var m parse.Meta
	json.Unmarshal([]byte(raw), &m)
	return stamp, accountSpaces(stamp, m), nil
}

// applyJob merges one job's stored reports into the overlay of every
// account space it touches (or one space, when only != ""). A row wins
// only against a strictly older source_job, so replaying jobs in id
// order and applying one new job converge on the same table: import
// order is the merge rules' clock.
func applyJob(tx *sql.Tx, jobID int64, only string) error {
	stamp, spaces, err := jobSpaces(jobID, tx)
	if err != nil {
		return err
	}
	var isFlex bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM flex_pulls
	  WHERE job_id=?)`, jobID).Scan(&isFlex); err != nil {
		return err
	}
	source := "upload"
	if isFlex {
		source = "flex"
	}
	rows, err := tx.Query(`SELECT target, report FROM reports WHERE job_id=?`, jobID)
	if err != nil {
		return err
	}
	frags := map[string][]byte{}
	for rows.Next() {
		var t string
		var r []byte
		if err := rows.Scan(&t, &r); err != nil {
			rows.Close()
			return err
		}
		frags[t] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	idx, err := loadFamilyIndex(tx)
	if err != nil {
		return err
	}
	fids, levels := jobFamilyRouting(frags["family"], idx, spaces)
	for _, acct := range spaces {
		if only != "" && acct != only {
			continue
		}
		for target, l := range overlayLaw {
			raw, ok := frags[target]
			if !ok {
				continue
			}
			if err := mergeFrag(tx, acct, stamp, target, l, raw,
				jobID, source, isFlex, now); err != nil {
				return err
			}
		}
	}
	for _, fid := range fids {
		if only != "" && fid != only {
			continue
		}
		sc := idx.scopes[fid]
		if sc == nil {
			continue
		}
		for target, l := range overlayLaw {
			raw, ok := frags[target]
			if !ok {
				continue
			}
			if err := mergeFamilyFrag(tx, fid, stamp, target, l, raw,
				jobID, source, isFlex, now, sc, levels[fid]); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeFamilyFrag merges one job's fragment into a family's synthetic
// consolidated space. Member sessions contribute records and attributed
// series/table rows; only family-level sessions (entity or consolidated
// statements) contribute whole fragments and scalars.
func mergeFamilyFrag(tx *sql.Tx, fid, stamp, target string, l law, raw []byte,
	jobID int64, source string, isFlex bool, now string,
	sc *familyScope, famLevel bool) error {
	if l.kind == wholeFragment || l.kind == splitFragment {
		if !famLevel || !probeNonEmpty(raw, l.probe) {
			return nil
		}
		return writeFragment(tx, fid, target, raw, jobID, source, isFlex, now)
	}
	items, topFreq := elems(raw, l.list)
	if len(items) == 0 {
		return nil
	}
	upsert := upsertOverlay + ` WHERE overlay.source_job < excluded.source_job`
	if famLevel {
		if sc := scalars(raw, l.list); sc != nil {
			if _, err := tx.Exec(upsert, fid, target, scalarKey, "", string(sc),
				jobID, source, now); err != nil {
				return err
			}
		}
	}
	for _, rec := range items {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(rec, &f); err != nil {
			return err
		}
		acctKey := keyStr(f["account"])
		out := rec
		if acctKey == "" {
			if famLevel {
				acctKey = fid
			} else {
				acctKey = stamp
				if !sc.accounts[stamp] {
					continue
				}
				out = spliceAccount(rec, stamp)
			}
		} else if !sc.accounts[acctKey] {
			continue
		}
		freq := ""
		switch l.freq {
		case "rec":
			freq = keyStr(f["frequency"])
		case "top":
			freq = topFreq
		}
		date := keyStr(f[l.date])
		parts := []string{acctKey, freq}
		if l.dim != "" {
			parts = append(parts, keyStr(f[l.dim]))
		}
		parts = append(parts, date)
		for _, k := range l.extra {
			parts = append(parts, keyStr(f[k]))
		}
		mkey := strings.Join(parts, mkeySep)
		if _, err := tx.Exec(upsert, fid, target, mkey, date, string(out),
			jobID, source, now); err != nil {
			return err
		}
	}
	return nil
}

// spliceAccount prepends an account field to a raw record without
// re-marshalling its numbers: exact decimals stay byte-for-byte.
func spliceAccount(rec []byte, account string) []byte {
	if len(rec) < 2 || rec[0] != '{' {
		return rec
	}
	q, _ := json.Marshal(account)
	body := rec[1:]
	out := make([]byte, 0, len(rec)+len(q)+12)
	out = append(out, '{')
	out = append(out, `"account":`...)
	out = append(out, q...)
	if len(body) > 1 {
		out = append(out, ',')
	}
	out = append(out, body...)
	return out
}

const upsertOverlay = `INSERT INTO overlay(account, target, mkey, pdate, rec,
  source_job, source, applied_at) VALUES(?,?,?,?,?,?,?,?)
  ON CONFLICT(account, target, mkey) DO UPDATE SET
  pdate=excluded.pdate, rec=excluded.rec,
  source_job=excluded.source_job, source=excluded.source,
  applied_at=excluded.applied_at`

func mergeFrag(tx *sql.Tx, acct, stamp, target string, l law, raw []byte,
	jobID int64, source string, isFlex bool, now string) error {
	upsert := upsertOverlay + ` WHERE overlay.source_job < excluded.source_job`
	if l.kind == wholeFragment || l.kind == splitFragment {
		if acct == stamp {
			// A stub never writes. The session aggregate lands in the
			// space the session is stamped for.
			if !probeNonEmpty(raw, l.probe) {
				return nil
			}
			return writeFragment(tx, acct, target, raw, jobID, source, isFlex, now)
		}
		if l.kind == splitFragment {
			// A spanning session ships one block per account; the
			// member space it names gets that block verbatim.
			if blk := accountBlock(raw, l.list, acct); blk != nil {
				return writeFragment(tx, acct, target, blk, jobID, source, isFlex, now)
			}
		}
		return nil
	}
	items, topFreq := elems(raw, l.list)
	if len(items) == 0 {
		return nil // a stub fragment never clears an account's rows
	}
	// The session's own scalars (chain, measure, frequency…) ride the
	// newest contributing fragment — only its own space reads them.
	if acct == stamp {
		if sc := scalars(raw, l.list); sc != nil {
			if _, err := tx.Exec(upsert, acct, target, scalarKey, "", string(sc),
				jobID, source, now); err != nil {
				return err
			}
		}
	}
	for _, rec := range items {
		var f map[string]json.RawMessage
		if err := json.Unmarshal(rec, &f); err != nil {
			return err
		}
		acctKey := keyStr(f["account"])
		if acctKey == "" {
			acctKey = stamp
		}
		// A record from another session enters this overlay
		// only when it carries its own account key naming the account.
		if acct != stamp && acctKey != acct {
			continue
		}
		freq := ""
		switch l.freq {
		case "rec":
			freq = keyStr(f["frequency"])
		case "top":
			freq = topFreq
		}
		date := keyStr(f[l.date])
		parts := []string{acctKey, freq}
		if l.dim != "" {
			parts = append(parts, keyStr(f[l.dim]))
		}
		parts = append(parts, date)
		for _, k := range l.extra {
			parts = append(parts, keyStr(f[k]))
		}
		mkey := strings.Join(parts, mkeySep)
		if _, err := tx.Exec(upsert, acct, target, mkey, date, string(rec),
			jobID, source, now); err != nil {
			return err
		}
	}
	return nil
}

// probeNonEmpty reports whether a whole/split fragment carries content:
// any probe key non-empty passes; a stub (empty list / null / zero
// count) must never overwrite.
func probeNonEmpty(raw []byte, keys []string) bool {
	var f map[string]json.RawMessage
	if json.Unmarshal(raw, &f) != nil {
		return false
	}
	for _, key := range keys {
		v, ok := f[key]
		if !ok {
			continue
		}
		var x any
		if json.Unmarshal(v, &x) != nil {
			return true
		}
		switch t := x.(type) {
		case nil:
		case []any:
			if len(t) > 0 {
				return true
			}
		case map[string]any:
			if len(t) > 0 {
				return true
			}
		case bool:
			if t {
				return true
			}
		case string:
			if t != "" {
				return true
			}
		case float64:
			if t != 0 {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// writeFragment stores one whole fragment at the space's whole-fragment
// row (empty mkey). flex-seed-v1: a Flex pull may seed or refresh its
// own space's aggregate — newest flex wins — but never replaces an
// uploaded fragment (an upload is explicit user intent; it may replace
// a flex seed).
func writeFragment(tx *sql.Tx, acct, target string, raw []byte,
	jobID int64, source string, isFlex bool, now string) error {
	guard := "overlay.source_job < excluded.source_job"
	if isFlex {
		guard = "overlay.source <> 'upload' AND " + guard
	}
	_, err := tx.Exec(upsertOverlay+" WHERE "+guard,
		acct, target, "", "", string(raw), jobID, source, now)
	return err
}

// accountBlock returns the split fragment's accounts[] element naming
// acct, verbatim; nil when the session carried no block for it.
func accountBlock(raw []byte, list, acct string) []byte {
	items, _ := elems(raw, list)
	for _, item := range items {
		var m map[string]json.RawMessage
		if json.Unmarshal(item, &m) != nil {
			continue
		}
		if keyStr(m["account"]) == acct {
			return item
		}
	}
	return nil
}

// scalars returns the fragment without its merged list and notes, as
// hand-written JSON: keys and raw value bytes verbatim (numbers never
// re-marshal), ordered as they appear. nil when nothing scalar is left.
func scalars(raw []byte, list string) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	t, err := dec.Token()
	if d, ok := t.(json.Delim); err != nil || !ok || d != '{' {
		return nil
	}
	var out []byte
	opened := false
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			break
		}
		k, _ := kt.(string)
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			break
		}
		if k == list || k == "notes" {
			continue
		}
		if !opened {
			out = append(out, '{')
			opened = true
		} else {
			out = append(out, ',')
		}
		kb, _ := json.Marshal(k)
		out = append(out, kb...)
		out = append(out, ':')
		out = append(out, v...)
	}
	if !opened {
		return nil
	}
	return append(out, '}')
}

// accountJobs lists the done jobs whose spaces include account: the
// stamp, any account quoted in the job's report meta, or any job routed
// to a family space.
func accountJobs(tx *sql.Tx, account string) ([]int64, error) {
	if strings.HasPrefix(account, familyPrefix) {
		idx, err := loadFamilyIndex(tx)
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(`SELECT id, account_id, meta,
		  COALESCE((SELECT report FROM reports r WHERE r.job_id=jobs.id
		    AND r.target='family'), '') FROM jobs
		  WHERE status='done' ORDER BY id`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			var stamp, meta, fam string
			if err := rows.Scan(&id, &stamp, &meta, &fam); err != nil {
				return nil, err
			}
			var m parse.Meta
			json.Unmarshal([]byte(meta), &m)
			spaces := accountSpaces(stamp, m)
			fids, _ := jobFamilyRouting([]byte(fam), idx, spaces)
			for _, fid := range fids {
				if fid == account {
					out = append(out, id)
					break
				}
			}
		}
		return out, rows.Err()
	}
	rows, err := tx.Query(`SELECT id FROM jobs WHERE status='done'
	  AND (account_id=? OR INSTR(meta, '"' || ? || '"') > 0) ORDER BY id`,
		account, account)
	if err != nil {
		return nil, err
	}
	return queryIDs(rows)
}

// rebuildOverlay replays a space: delete it, apply its done jobs in id
// order. Callers own the tx.
func rebuildOverlay(tx *sql.Tx, account string) error {
	ids, err := accountJobs(tx, account)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM overlay WHERE account=?`, account); err != nil {
		return err
	}
	for _, id := range ids {
		if err := applyJob(tx, id, account); err != nil {
			return err
		}
	}
	return nil
}

// BuildOverlay rebuilds one account space from scratch: every done job
// that touches it, oldest→newest (the same replay applyJob powers at
// import; DeleteJob re-computes through here).
func (s *Store) BuildOverlay(account string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := rebuildOverlay(tx, account); err != nil {
		return err
	}
	return tx.Commit()
}

// sweepOrphans rebuilds spaces holding rows whose source job no longer
// exists — the crash window between DeleteJob removing a marker and the
// space rebuilds finishing. It reports how many spaces it rebuilt.
func sweepOrphans(tx *sql.Tx) (int, error) {
	var orph []string
	rows, err := tx.Query(`SELECT DISTINCT o.account FROM overlay o
	  LEFT JOIN jobs j ON j.id = o.source_job WHERE j.id IS NULL`)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			rows.Close()
			return 0, err
		}
		orph = append(orph, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, a := range orph {
		if err := rebuildOverlay(tx, a); err != nil {
			return 0, err
		}
	}
	return len(orph), nil
}

// BackfillOverlay is the startup materialization (a backfillLibrary
// sibling): a law_version mismatch wipes the derived
// cache and replays every done job, and any job never yet applied rides
// the same replay. No parsing — stored report text plus SQL, ms-scale.
// overlay_jobs marks applied jobs so an up-to-date database skips all
// work.
func (s *Store) BackfillOverlay() error {
	v, err := getSetting(s.db, lawKey)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	swept := 0
	if v != lawVersion {
		if _, err := tx.Exec(`DELETE FROM overlay`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM overlay_jobs`); err != nil {
			return err
		}
	} else if swept, err = sweepOrphans(tx); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id FROM jobs WHERE status='done'
	  AND NOT EXISTS(SELECT 1 FROM overlay_jobs WHERE job_id=jobs.id)
	  ORDER BY id`)
	if err != nil {
		return err
	}
	ids, err := queryIDs(rows)
	if err != nil {
		return err
	}
	if len(ids) == 0 && v == lawVersion && swept == 0 {
		return nil
	}
	for _, id := range ids {
		if err := applyJob(tx, id, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO overlay_jobs(job_id) VALUES(?)
		  ON CONFLICT(job_id) DO NOTHING`, id); err != nil {
			return err
		}
	}
	if err := putSetting(tx, lawKey, lawVersion); err != nil {
		return err
	}
	return tx.Commit()
}

// remergeJob drops one job's overlay contributions and re-merges them
// from its currently stored reports, inside the caller's tx. Used by the
// re-parse swap (reports rewritten under the same source_job id).
func remergeJob(tx *sql.Tx, jobID int64) error {
	if _, err := tx.Exec(`DELETE FROM overlay WHERE source_job=?`, jobID); err != nil {
		return err
	}
	if err := applyJob(tx, jobID, ""); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO overlay_jobs(job_id) VALUES(?)
	  ON CONFLICT(job_id) DO NOTHING`, jobID)
	return err
}

// OverlaySource names where an overlaid target currently comes from:
// the newest contributing job, its provenance, and the window it
// covers (record dates, or the job's file period when undated).
type OverlaySource struct {
	Job    int64    `json:"job"`
	Kind   string   `json:"kind"`
	Window []string `json:"window"`
	// Whole marks a window aggregate (law wholeFragment): its card
	// cannot be period-filtered, so it prints the window instead.
	Whole bool `json:"whole,omitempty"`
}

// OverlayReport assembles the account's overlay into per-target
// fragments. recordSet targets re-emit {scalars…, list: [raw rec
// literals in period order]}; wholeFragment targets emit the stored
// fragment verbatim. Rec bytes are never re-marshaled.
func (s *Store) OverlayReport(account string) (map[string]json.RawMessage,
	map[string]OverlaySource, error) {
	rows, err := s.db.Query(`SELECT target, mkey, pdate, rec, source_job,
	  source FROM overlay WHERE account=? ORDER BY target, pdate, mkey`, account)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	type merged struct {
		scalars string
		recs    []string
		job     int64
		kind    string
		pmin    string
		pmax    string
	}
	byTarget := map[string]*merged{}
	var order []string
	for rows.Next() {
		var target, mkey, pdate, rec, kind string
		var job int64
		if err := rows.Scan(&target, &mkey, &pdate, &rec, &job, &kind); err != nil {
			return nil, nil, err
		}
		m := byTarget[target]
		if m == nil {
			m = &merged{}
			byTarget[target] = m
			order = append(order, target)
		}
		if mkey == scalarKey {
			m.scalars = rec
		} else {
			m.recs = append(m.recs, rec)
			if pdate != "" {
				if m.pmin == "" || pdate < m.pmin {
					m.pmin = pdate
				}
				if pdate > m.pmax {
					m.pmax = pdate
				}
			}
		}
		if job >= m.job { // scalars win ties: the scalar row rides the newest contributor
			m.job, m.kind = job, kind
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	targets := map[string]json.RawMessage{}
	sources := map[string]OverlaySource{}
	for _, target := range order {
		m := byTarget[target]
		l, known := overlayLaw[target]
		whole := !known || l.kind == wholeFragment || l.kind == splitFragment
		src := OverlaySource{Job: m.job, Kind: m.kind, Whole: whole}
		switch {
		case m.pmin != "":
			src.Window = []string{m.pmin, m.pmax}
		default:
			var a, b string
			s.db.QueryRow(`SELECT MIN(period_start), MAX(period_end)
			  FROM files WHERE job_id=?`, m.job).Scan(&a, &b)
			src.Window = []string{a, b}
		}
		if len(m.recs) == 0 {
			continue // scalars only (rows deleted under us): no fragment
		}
		if whole {
			targets[target] = json.RawMessage(m.recs[0])
		} else {
			frag := `{"` + l.list + `":[` + strings.Join(m.recs, ",") + "]}"
			if m.scalars != "" {
				frag = m.scalars[:len(m.scalars)-1] + `,"` + l.list + `":[` +
					strings.Join(m.recs, ",") + "]}"
			}
			targets[target] = json.RawMessage(frag)
		}
		sources[target] = src
	}
	return targets, sources, nil
}

// LightOverlayReport is OverlayReport with the rowsLaw lists stripped:
// each heavy list key stays as [] and gains a "rows_count" sibling, so
// consumers never see undefined and the payload loses the MB-scale
// arrays. Read-path only — the overlay table keeps every row for the
// /rows endpoint. Raw bytes: only the stripped fragment is re-marshaled,
// and every surviving value keeps its stored bytes (map[string]
// json.RawMessage).
func (s *Store) LightOverlayReport(account string) (map[string]json.RawMessage,
	map[string]OverlaySource, error) {
	targets, sources, err := s.OverlayReport(account)
	if err != nil {
		return nil, nil, err
	}
	for target, spec := range rowsLaw {
		if frag, ok := targets[target]; ok {
			targets[target] = stripHeavyList(frag, spec.list)
		}
	}
	return targets, sources, nil
}

func stripHeavyList(frag json.RawMessage, list string) json.RawMessage {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(frag, &m); err != nil {
		return frag
	}
	items, _ := elems(frag, list)
	m[list] = json.RawMessage("[]")
	m["rows_count"] = json.RawMessage(strconv.Itoa(len(items)))
	// The holdings card title reads as_of; the newest stripped record's
	// value carries over as a scalar (other targets simply have none).
	if as := maxAsOf(items); len(as) > 0 {
		m["as_of"] = as
	}
	out, err := json.Marshal(m)
	if err != nil {
		return frag
	}
	return out
}

// maxAsOf returns the newest "as_of" string literal among raw record
// slices, or nil. Values keep their stored bytes.
func maxAsOf(items [][]byte) json.RawMessage {
	var best json.RawMessage
	for _, it := range items {
		var m map[string]json.RawMessage
		if json.Unmarshal(it, &m) != nil {
			continue
		}
		if a := m["as_of"]; len(a) > 0 && (best == nil || string(a) > string(best)) {
			best = a
		}
	}
	return best
}
