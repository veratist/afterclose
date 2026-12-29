package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Fill is one row of the consolidated fills snapshot. Numeric fields carry
// the report's exact JSON literal text; nothing is float-parsed here.
type Fill struct {
	Account       string
	FillKey       string
	Src           string
	JobID         int64
	Seq           int64
	ExecTS        string
	Date          string
	Symbol        string
	AssetCategory string
	Exchange      string
	Currency      string
	Role          string
	Forex         bool
	Side          string
	Qty           string
	Price         string
	ClosePrice    string
	Proceeds      string
	Comm          string
	Basis         string
	Realized      string
	OrderType     string
	Multiplier    string
	TradeID       string
	ExecID        string
	OrderID       string
	Model         string
	Underlying    string
	Code          string
}

// FillsCoverage is the snapshot's build counters plus the rows a read
// returned.
type FillsCoverage struct {
	RawRows       int    `json:"raw_rows"`
	DupDropped    int    `json:"dup_dropped"`
	CrossDropped  int    `json:"cross_dropped"`
	PrekitSkipped int    `json:"prekit_skipped"`
	Rows          int    `json:"rows"`
	BuiltAt       string `json:"built_at"`
}

// NavPoint is one nav-series closing NAV literal for default capital.
type NavPoint struct {
	Account    string `json:"account"`
	Date       string `json:"date"`
	ClosingNav string `json:"closing_nav"`
}

type fillJob struct {
	id   int64
	acct string
	ver  string
	flex bool
}

// fillsLawVersion hashes the lift routing and the consolidation laws, so an
// edit here rebuilds the snapshot from the stored reports (no re-parse).
var fillsLawVersion = fillsLaw()

func fillsLaw() string {
	h := sha256.New()
	fmt.Fprint(h, "lift:top-level-records-only;account=record-token-else-job-stamp\n")
	fmt.Fprint(h, "fields:stamp,quantity,price,close_price,proceeds,comm,basis,realized,multiplier,asset_category,currency,exchange,order_type,trade_id,exec_id,order_id,model,underlying,code,role,forex,fill_key\n")
	fmt.Fprint(h, "side:qty-sign-long-else-short\n")
	fmt.Fprint(h, "law1:family-newest-job-keeps-all-its-rows-per-account-fill-key\n")
	fmt.Fprint(h, "law2:flex-date-beats-upload-date\n")
	return hex.EncodeToString(h.Sum(nil))
}

// fillsSig fingerprints the snapshot's inputs: every done job's (id,
// sk_version, flex) in id order plus the law.
func fillsSig(jobs []fillJob) string {
	h := sha256.New()
	for _, j := range jobs {
		flex := "0"
		if j.flex {
			flex = "1"
		}
		fmt.Fprintf(h, "%d\x1e%s\x1e%s\n", j.id, j.ver, flex)
	}
	fmt.Fprint(h, fillsLawVersion)
	return hex.EncodeToString(h.Sum(nil))
}

func doneJobs(tx *sql.Tx) ([]fillJob, error) {
	rows, err := tx.Query(`SELECT j.id, j.account_id, j.sk_version,
	  EXISTS(SELECT 1 FROM flex_pulls fp WHERE fp.job_id = j.id)
	  FROM jobs j WHERE j.status='done' ORDER BY j.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fillJob
	for rows.Next() {
		var j fillJob
		var flex int
		if err := rows.Scan(&j.id, &j.acct, &j.ver, &flex); err != nil {
			return nil, err
		}
		j.flex = flex == 1
		out = append(out, j)
	}
	return out, rows.Err()
}

// ensureFills rebuilds the snapshot when fills_meta is missing, or its law
// or input signature moved: a migrated DB and law edits heal from the
// stored reports without re-parsing a job.
func (s *Store) ensureFills() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	jobs, err := doneJobs(tx)
	if err != nil {
		return err
	}
	var law, sig string
	err = tx.QueryRow(`SELECT law, sig FROM fills_meta WHERE id=1`).Scan(&law, &sig)
	if err == nil && law == fillsLawVersion && sig == fillsSig(jobs) {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := rebuildFills(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// rebuildFills wipes and re-lifts the snapshot inside tx — one
// deterministic build per job change, never a query-time merge.
func rebuildFills(tx *sql.Tx) error {
	jobs, err := doneJobs(tx)
	if err != nil {
		return err
	}
	fills, cov, err := liftFills(tx, jobs)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM fills`); err != nil {
		return err
	}
	for _, f := range fills {
		forex := 0
		if f.Forex {
			forex = 1
		}
		if _, err := tx.Exec(`INSERT INTO fills(account, fill_key, src,
		  job_id, seq, exec_ts, date, symbol, asset_category, exchange,
		  currency, role, forex, side, qty, price, close_price, proceeds,
		  comm, basis, realized, order_type, multiplier, trade_id, exec_id,
		  order_id, model, underlying, code)
		  VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			f.Account, f.FillKey, f.Src, f.JobID, f.Seq, f.ExecTS, f.Date,
			f.Symbol, f.AssetCategory, f.Exchange, f.Currency, f.Role,
			forex, f.Side, f.Qty, f.Price, f.ClosePrice, f.Proceeds,
			f.Comm, f.Basis, f.Realized, f.OrderType, f.Multiplier,
			f.TradeID, f.ExecID, f.OrderID, f.Model, f.Underlying,
			f.Code); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`INSERT OR REPLACE INTO fills_meta(id, law, sig,
	  built_at, raw_rows, prekit_skipped, dup_dropped, cross_dropped)
	  VALUES(1,?,?,?,?,?,?,?)`, fillsLawVersion, fillsSig(jobs),
		time.Now().UTC().Format(time.RFC3339),
		cov.RawRows, cov.PrekitSkipped, cov.DupDropped, cov.CrossDropped)
	return err
}

// liftFills reads the top-level records[] of every done job's trades report
// (never accounts[].records[] — spanning sessions repeat fills there) and
// consolidates families and cross-family dates.
func liftFills(tx *sql.Tx, jobs []fillJob) ([]Fill, FillsCoverage, error) {
	var cov FillsCoverage
	var rows []Fill
	for _, j := range jobs {
		rep, ok, err := tradesReport(tx, j.id)
		if err != nil {
			return nil, cov, err
		}
		if !ok {
			continue
		}
		items, _ := elems(rep, "records")
		for seq, rec := range items {
			cov.RawRows++
			var f map[string]json.RawMessage
			if err := json.Unmarshal(rec, &f); err != nil {
				return nil, cov, err
			}
			stamp, role, key := keyStr(f["stamp"]), keyStr(f["role"]),
				keyStr(f["fill_key"])
			if len(stamp) < 10 || role == "" || key == "" {
				cov.PrekitSkipped++
				continue
			}
			acct := j.acct
			if t := acctTokens([]string{keyStr(f["account"])}); len(t) == 1 {
				acct = t[0]
			}
			src := "upload"
			if j.flex {
				src = "flex"
			}
			qty := lit(f["quantity"])
			rows = append(rows, Fill{
				Account: acct, FillKey: key, Src: src, JobID: j.id,
				Seq: int64(seq), ExecTS: stamp, Date: stamp[:10],
				Symbol:        keyStr(f["symbol"]),
				AssetCategory: keyStr(f["asset_category"]),
				Exchange:      keyStr(f["exchange"]),
				Currency:      keyStr(f["currency"]),
				Role:          role, Forex: lit(f["forex"]) == "true",
				Side:          side(qty), Qty: qty,
				Price:      lit(f["price"]),
				ClosePrice: lit(f["close_price"]),
				Proceeds:   lit(f["proceeds"]),
				Comm:       lit(f["comm"]),
				Basis:      lit(f["basis"]),
				Realized:   lit(f["realized"]),
				OrderType:  keyStr(f["order_type"]),
				Multiplier: lit(f["multiplier"]),
				TradeID:    keyStr(f["trade_id"]),
				ExecID:     keyStr(f["exec_id"]),
				OrderID:    keyStr(f["order_id"]),
				Model:      keyStr(f["model"]),
				Underlying: keyStr(f["underlying"]),
				Code:       keyStr(f["code"]),
			})
		}
	}
	out, cov := consolidate(rows, cov)
	return out, cov, nil
}

// consolidate applies the snapshot laws: per (account, fill_key, src) the
// newest job keeps all its rows for the key (the CSV key can collide inside
// one statement); upload rows on a Flex-covered date are dropped.
func consolidate(rows []Fill, cov FillsCoverage) ([]Fill, FillsCoverage) {
	key := func(f Fill) string {
		return f.Account + "\x1f" + f.FillKey + "\x1f" + f.Src
	}
	newest := map[string]int64{}
	for _, f := range rows {
		if k := key(f); f.JobID > newest[k] {
			newest[k] = f.JobID
		}
	}
	flexDate := map[string]bool{}
	var kept []Fill
	for _, f := range rows {
		if f.JobID != newest[key(f)] {
			cov.DupDropped++
			continue
		}
		if f.Src == "flex" {
			flexDate[f.Account+"\x1f"+f.Date] = true
		}
		kept = append(kept, f)
	}
	out := make([]Fill, 0, len(kept))
	for _, f := range kept {
		if f.Src == "upload" && flexDate[f.Account+"\x1f"+f.Date] {
			cov.CrossDropped++
			continue
		}
		out = append(out, f)
	}
	return out, cov
}

func tradesReport(tx *sql.Tx, jobID int64) ([]byte, bool, error) {
	var raw string
	err := tx.QueryRow(`SELECT report FROM reports WHERE job_id=?
	  AND target='trades'`, jobID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return []byte(raw), true, nil
}

// lit returns a raw JSON literal's text ("" for absent or null).
func lit(v json.RawMessage) string {
	s := string(v)
	if s == "null" {
		return ""
	}
	return s
}

// side reads the quantity literal's sign.
func side(q string) string {
	if q == "" || strings.HasPrefix(q, "-") {
		return "short"
	}
	return "long"
}

// Fills reads the snapshot for one account space and fill-date window, in
// execution-clock order. all = union over proven member accounts.
func (s *Store) Fills(account, from, to string) ([]Fill, FillsCoverage, error) {
	q := `SELECT account, fill_key, src, job_id, seq, exec_ts, date, symbol,
	  asset_category, exchange, currency, role, forex, side, qty, price,
	  close_price, proceeds, comm, basis, realized, order_type, multiplier,
	  trade_id, exec_id, order_id, model, underlying, code FROM fills`
	var where []string
	var args []any
	if strings.HasPrefix(account, familyPrefix) {
		members, err := s.FamilyMembers(account)
		if err != nil {
			return nil, FillsCoverage{}, err
		}
		if len(members) == 0 {
			return []Fill{}, FillsCoverage{}, nil
		}
		ph := strings.TrimSuffix(strings.Repeat("?,", len(members)), ",")
		where = append(where, `account IN (`+ph+`)`)
		for _, m := range members {
			args = append(args, m)
		}
	} else if account == "all" {
		where = append(where, `account IN (SELECT id FROM accounts WHERE `+metaProves+`)`)
	} else {
		where = append(where, `account = ?`)
		args = append(args, account)
	}
	if from != "" {
		where = append(where, `date >= ?`)
		args = append(args, from)
	}
	if to != "" {
		where = append(where, `date <= ?`)
		args = append(args, to)
	}
	q += ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY exec_ts, job_id, seq`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, FillsCoverage{}, err
	}
	defer rows.Close()
	out := []Fill{}
	for rows.Next() {
		var f Fill
		var forex int
		if err := rows.Scan(&f.Account, &f.FillKey, &f.Src, &f.JobID,
			&f.Seq, &f.ExecTS, &f.Date, &f.Symbol, &f.AssetCategory,
			&f.Exchange, &f.Currency, &f.Role, &forex, &f.Side, &f.Qty,
			&f.Price, &f.ClosePrice, &f.Proceeds, &f.Comm, &f.Basis,
			&f.Realized, &f.OrderType, &f.Multiplier, &f.TradeID,
			&f.ExecID, &f.OrderID, &f.Model, &f.Underlying,
			&f.Code); err != nil {
			return nil, FillsCoverage{}, err
		}
		f.Forex = forex == 1
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, FillsCoverage{}, err
	}
	cov, err := s.fillsCoverage(len(out))
	return out, cov, err
}

func (s *Store) fillsCoverage(n int) (FillsCoverage, error) {
	c := FillsCoverage{Rows: n}
	err := s.db.QueryRow(`SELECT raw_rows, prekit_skipped, dup_dropped,
	  cross_dropped, built_at FROM fills_meta WHERE id=1`).Scan(
		&c.RawRows, &c.PrekitSkipped, &c.DupDropped, &c.CrossDropped,
		&c.BuiltAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	return c, err
}

// NavPoints returns the newest nav-series closing NAV per read space at or
// before before ("" = latest); the engine sums members in exact Dec.
func (s *Store) NavPoints(account, before string) ([]NavPoint, error) {
	spaces := []string{account}
	if strings.HasPrefix(account, familyPrefix) {
		p, ok, err := s.navPoint(account, before)
		if err != nil {
			return nil, err
		}
		if ok {
			return []NavPoint{p}, nil
		}
		spaces, err = s.FamilyMembers(account)
		if err != nil {
			return nil, err
		}
	} else if account == "all" {
		var err error
		if spaces, err = s.Accounts(); err != nil {
			return nil, err
		}
	}
	var out []NavPoint
	for _, a := range spaces {
		p, ok, err := s.navPoint(a, before)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// navPoint picks the latest nav-series row at or before before with the
// same dedupe law as Series reads (flex beats upload, newest job wins).
func (s *Store) navPoint(account, before string) (NavPoint, bool, error) {
	var from, rec string
	err := s.db.QueryRow(`SELECT period_from, rec FROM series s
	  WHERE account=? AND target='nav-series' AND dim=''
	    AND (? = '' OR period_from <= ?)
	    AND NOT EXISTS (SELECT 1 FROM series x WHERE x.account=s.account
	      AND x.target=s.target AND x.frequency=s.frequency AND
	      x.dim=s.dim AND x.period_from=s.period_from AND (
	        ((SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=x.job_id)) = 1 AND
	         (SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=s.job_id)) = 0)
	        OR ((SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=x.job_id)) =
	            (SELECT EXISTS(SELECT 1 FROM flex_pulls WHERE job_id=s.job_id)) AND
	            x.job_id > s.job_id)))
	  ORDER BY period_from DESC, frequency, dim LIMIT 1`,
		account, before, before).Scan(&from, &rec)
	if errors.Is(err, sql.ErrNoRows) {
		return NavPoint{}, false, nil
	}
	if err != nil {
		return NavPoint{}, false, err
	}
	var f map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rec), &f); err != nil {
		return NavPoint{}, false, err
	}
	nav := lit(f["closing_nav"])
	if nav == "" {
		return NavPoint{}, false, nil
	}
	return NavPoint{Account: account, Date: from, ClosingNav: nav}, true, nil
}
