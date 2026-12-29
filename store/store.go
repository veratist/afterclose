// Package store persists import jobs, their statement files, and the
// statementkit reports they produced in one SQLite database.
package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/heshiming/afterclose/parse"
	_ "modernc.org/sqlite"
)

// migrations are ordered DDL batches; batch i lands PRAGMA user_version=i+1.
// Every statement stays IF NOT EXISTS so a pre-versioning database (version 0
// with the original four tables) replays batch 1 as a no-op and then upgrades.
// DDL here is synchronous inside Open and therefore predates every other
// writer; a batch that changes the SHAPE of a rebuildable cache rebuilds it
// and leaves the affected jobs stale (the series_law stamp clears or a new
// column defaults empty) so the async re-parse converges them.
var migrations = []string{
	`CREATE TABLE IF NOT EXISTS accounts(
  id TEXT PRIMARY KEY, first_seen TEXT);
CREATE TABLE IF NOT EXISTS jobs(
  id INTEGER PRIMARY KEY, account_id TEXT, created_at TEXT,
  targets TEXT, tickers TEXT, status TEXT, err TEXT);
CREATE TABLE IF NOT EXISTS files(
  id INTEGER PRIMARY KEY, job_id INTEGER, name TEXT, sha256 TEXT,
  bytes INTEGER, kind TEXT, period_start TEXT, period_end TEXT, blob BLOB);
CREATE TABLE IF NOT EXISTS reports(
  job_id INTEGER, target TEXT, report TEXT,
  PRIMARY KEY (job_id, target));`,
	`CREATE TABLE IF NOT EXISTS flex_configs(
  id INTEGER PRIMARY KEY, token TEXT, query_id TEXT,
  enabled INTEGER DEFAULT 1, created_at TEXT, last_attempt_at TEXT,
  last_ok_at TEXT, last_status TEXT DEFAULT '', last_error TEXT DEFAULT '',
  ref_code TEXT DEFAULT '', ref_since TEXT DEFAULT '');
CREATE TABLE IF NOT EXISTS flex_pulls(
  id INTEGER PRIMARY KEY, config_id INTEGER, at TEXT, outcome TEXT,
  err TEXT, sha256 TEXT, job_id INTEGER);
CREATE INDEX IF NOT EXISTS flex_pulls_sha
  ON flex_pulls(config_id, sha256);
CREATE TABLE IF NOT EXISTS series(
  job_id INTEGER, account TEXT, target TEXT, grain TEXT,
  period_from TEXT, period_to TEXT, rec TEXT,
  PRIMARY KEY (job_id, account, target, grain, period_from));`,
	`ALTER TABLE jobs ADD COLUMN meta TEXT NOT NULL DEFAULT '';
DELETE FROM accounts WHERE id='unknown';`,
	`ALTER TABLE jobs ADD COLUMN sk_version TEXT NOT NULL DEFAULT '';`,
	// series is a rebuildable cache: v2 renames grain->frequency and adds
	// dim (allocation-series carries two records per month) + as_of; the
	// table is rebuilt empty and refilled by the re-parse backfill.
	`CREATE TABLE series_new(
  job_id INTEGER, account TEXT, target TEXT, frequency TEXT, dim TEXT,
  period_from TEXT, period_to TEXT, as_of TEXT NOT NULL DEFAULT '', rec TEXT,
  PRIMARY KEY (job_id, account, target, frequency, dim, period_from));
DROP TABLE series;
ALTER TABLE series_new RENAME TO series;
CREATE INDEX IF NOT EXISTS series_lookup ON series(account, target);`,
`CREATE TABLE IF NOT EXISTS settings(
key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');`,
	// overlay (store/overlay.go) is a derived cache of the per-job
	// reports: law_version mismatch wipes and replays it, so the table
	// itself never needs data migration.
	`CREATE TABLE IF NOT EXISTS overlay(
  account TEXT, target TEXT, mkey TEXT, pdate TEXT NOT NULL DEFAULT '',
  rec TEXT NOT NULL, source_job INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT '', applied_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (account, target, mkey));
CREATE TABLE IF NOT EXISTS overlay_jobs(job_id INTEGER PRIMARY KEY);`,
	// A job with no dated records legitimately has zero series rows; the
	// per-job law stamp separates that from a cache that still needs filling.
	`ALTER TABLE jobs ADD COLUMN series_law TEXT NOT NULL DEFAULT '';`,
	// fills is the consolidated what-if snapshot (store/fills.go): exact
	// JSON literal text, rebuilt from the stored trades reports on every
	// job change; fills_meta carries the law hash, input signature and
	// merge counters.
	`CREATE TABLE IF NOT EXISTS fills(
  id INTEGER PRIMARY KEY,
  account TEXT NOT NULL,
  fill_key TEXT NOT NULL,
  src TEXT NOT NULL,
  job_id INTEGER NOT NULL,
  seq INTEGER NOT NULL,
  exec_ts TEXT NOT NULL,
  date TEXT NOT NULL,
  symbol TEXT NOT NULL,
  asset_category TEXT NOT NULL DEFAULT '',
  exchange TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL,
  forex INTEGER NOT NULL DEFAULT 0,
  side TEXT NOT NULL,
  qty TEXT NOT NULL,
  price TEXT NOT NULL DEFAULT '',
  close_price TEXT NOT NULL DEFAULT '',
  proceeds TEXT NOT NULL DEFAULT '',
  comm TEXT NOT NULL DEFAULT '',
  basis TEXT NOT NULL DEFAULT '',
  realized TEXT NOT NULL DEFAULT '',
  order_type TEXT NOT NULL DEFAULT '',
  multiplier TEXT NOT NULL DEFAULT '',
  trade_id TEXT NOT NULL DEFAULT '',
  exec_id TEXT NOT NULL DEFAULT '',
  order_id TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  underlying TEXT NOT NULL DEFAULT '',
  code TEXT NOT NULL DEFAULT '',
  UNIQUE(account, fill_key, src, job_id, seq));
CREATE INDEX IF NOT EXISTS fills_acct_date ON fills(account, date);
CREATE TABLE IF NOT EXISTS fills_meta(
  id INTEGER PRIMARY KEY CHECK (id = 1),
  law TEXT NOT NULL, sig TEXT NOT NULL, built_at TEXT NOT NULL,
  raw_rows INTEGER NOT NULL, prekit_skipped INTEGER NOT NULL,
  dup_dropped INTEGER NOT NULL, cross_dropped INTEGER NOT NULL);`,
}

type Store struct {
	db   *sql.DB
	bfMu sync.Mutex      // guards bf
	bf   *BackfillStatus // nil until StartBackfill runs
}

type File struct {
	Name string
	Data []byte
}

type Job struct {
	ID        int64    `json:"id"`
	AccountID string   `json:"account_id"`
	CreatedAt string   `json:"created_at"`
	Targets   []string `json:"targets"`
	Status    string   `json:"status"`
	Err       string   `json:"err,omitempty"`
	FileCount int      `json:"file_count"`
	Format    string   `json:"format,omitempty"` // portfolio | xml | csv
	Accounts  []string `json:"accounts"`         // ids parsed from report meta
	Source    string   `json:"source,omitempty"` // upload | flex (flex_pulls provenance)
	SkVersion string   `json:"sk_version,omitempty"`
}

// Open prepares the database (WAL) at path, creating parent dirs, and
// runs pending migrations. busy_timeout/synchronous are per-connection and
// ride the URI DSN (paths must not need URI-escaping; data paths here
// never do).
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + path +
		"?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	st := &Store{db: db}
	if err := st.ensureFills(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// migrate applies migrations[i:] for user_version i, each in one tx.
func migrate(db *sql.DB) error {
	var ver int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		return err
	}
	for i := ver; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version=%d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

var (
	acctRe   = regexp.MustCompile(`U\d{6,10}`)
	ymdRe    = regexp.MustCompile(`20\d\d\d\d\d\d`)
	ymRe     = regexp.MustCompile(`20\d\d0\d|20\d\d1[0-2]`)
	targetRe = regexp.MustCompile(`^[a-z-]+(\?[a-z0-9.,%&=-]+)?$`)
	// The portfolio accounts union can harvest numeric table values;
	// an account id always starts with a letter.
	idRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)
)

// findBounded returns matches of re that are not glued to surrounding
// digits (RE2 lacks lookarounds); isAlnum additionally guards account
// tokens against letter prefixes.
func findBounded(re *regexp.Regexp, s string, alnum bool) [][]string {
	var out [][]string
	for _, m := range re.FindAllStringIndex(s, -1) {
		okPre, okPost := true, true
		if m[0] > 0 {
			c := s[m[0]-1]
			okPre = c < '0' || c > '9'
			if alnum {
				okPre = okPre && !(('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z'))
			}
		}
		if m[1] < len(s) {
			c := s[m[1]]
			okPost = c < '0' || c > '9'
		}
		if okPre && okPost {
			out = append(out, []string{s[m[0]:m[1]]})
		}
	}
	return out
}

// acctFromHead finds an account id in a file's first 8 KiB (where
// Account Information lives). "" = none.
func acctFromHead(f File) string {
	head := f.Data
	if len(head) > 8192 {
		head = head[:8192]
	}
	if m := findBounded(acctRe, string(head), true); len(m) > 0 {
		return m[0][0]
	}
	return ""
}

// DetectAccountOne finds a single file's statement account id, file name
// first, else the contents head (where Account Information lives).
func DetectAccountOne(f File) string {
	if m := findBounded(acctRe, f.Name, true); len(m) > 0 {
		return m[0][0]
	}
	if a := acctFromHead(f); a != "" {
		return a
	}
	return "unknown"
}

// detectAccount finds the account id in file names, else file contents.
func detectAccount(files []File) string {
	for _, f := range files {
		if m := findBounded(acctRe, f.Name, true); len(m) > 0 {
			return m[0][0]
		}
	}
	for _, f := range files { // names beat contents across the whole set
		if a := acctFromHead(f); a != "" {
			return a
		}
	}
	return "unknown"
}

// periodFromName classifies the IBKR filename period:
// one yyyymmdd = daily, two = annual/range, yyyymm = monthly.
func periodFromName(name string) (kind, start, end string) {
	d := findBounded(ymdRe, name, false)
	m := findBounded(ymRe, name, false)
	switch {
	case len(d) >= 2:
		s, e := d[0][0], d[len(d)-1][0]
		dash := func(t string) string { return t[:4] + "-" + t[4:6] + "-" + t[6:] }
		sd, ed := dash(s), dash(e)
		if sd[:4] == ed[:4] && sd[5:] == "01-01" && ed[5:] == "12-31" {
			return "annual", sd, ed
		}
		return "range", sd, ed
	case len(d) == 1:
		t := d[0][0]
		s := t[:4] + "-" + t[4:6] + "-" + t[6:]
		return "daily", s, s
	case len(m) >= 1:
		dash := func(t string) string { return t[:4] + "-" + t[4:] + "-01" }
		return "monthly", dash(m[0][0]), dash(m[len(m)-1][0])
	}
	return "unknown", "", ""
}

// isXML routes on the first content byte (BOM/whitespace skipped): `<` is
// Flex XML — afterclose reads no XML content itself.
func isXML(b []byte) bool {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '	' || b[0] == '\r' ||
		b[0] == '\n') {
		b = b[1:]
	}
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	return len(b) > 0 && b[0] == '<'
}

// Import runs one statementkit session over files and stores every
// target report. A failed parse is stored as an error job. account
// overrides the detected id ("all" marks a consolidated import).
// Accounts are registered from the report meta only after a successful
// parse — that is what proves the statement was actually read.
func (s *Store) Import(files []File, targets []string, account string) (*Job, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("no files")
	}
	for _, f := range files {
		if !isXML(f.Data) && !bytes.Contains(f.Data, []byte(",Data,")) {
			return nil, fmt.Errorf("%s is not an IBKR statement (CSV or Flex XML)", f.Name)
		}
	}
	for _, t := range targets {
		if !targetRe.MatchString(t) {
			return nil, fmt.Errorf("bad target: %s", t)
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	acct := account
	if acct == "" {
		acct = detectAccount(files)
	}
	tj, _ := json.Marshal(targets)
	res, err := tx.Exec(`INSERT INTO jobs(account_id, created_at, targets,
	  status, err) VALUES(?,?,?, 'pending','')`,
		acct, now, tj)
	if err != nil {
		return nil, err
	}
	job := &Job{CreatedAt: now, AccountID: acct, Targets: targets,
		Status: "pending", FileCount: len(files)}
	if job.ID, err = res.LastInsertId(); err != nil {
		return nil, err
	}
	for _, f := range files {
		kind, start, end := periodFromName(f.Name)
		sum := sha256.Sum256(f.Data)
		if _, err := tx.Exec(`INSERT INTO files(job_id, name, sha256, bytes,
		  kind, period_start, period_end, blob) VALUES(?,?,?,?,?,?,?,?)`,
			job.ID, filepath.Base(f.Name), hex.EncodeToString(sum[:]),
			len(f.Data), kind, start, end, f.Data); err != nil {
			return nil, err
		}
	}
	res2, perr := parse.Run(filesToBytes(files), targets)
	if perr != nil {
		job.Status, job.Err = "error", perr.Error()
		if _, err := tx.Exec(`UPDATE jobs SET status='error', err=? WHERE id=?`,
			job.Err, job.ID); err != nil {
			return nil, err
		}
		return job, tx.Commit()
	}
	acct, err = s.writeSession(tx, job.ID, acct, res2, now)
	if err != nil {
		return nil, err
	}
	job.AccountID, job.Status = acct, "done"
	job.Accounts = acctTokens(res2.Meta.Accounts)
	return job, tx.Commit()
}

// writeSession lands a parse result as a job's current session: reports
// replaced, account/meta re-stamped, series snapshots refilled, overlay
// merged — in the caller's tx, returning the stamped account. The import
// is the overlay's clock: the merge rides the same commit as the reports,
// so no reader ever sees one library generation's overlay under the
// other's reports.
func (s *Store) writeSession(tx *sql.Tx, jobID int64, acct string,
	res *parse.Result, now string) (string, error) {
	if _, err := tx.Exec(`DELETE FROM reports WHERE job_id=?`, jobID); err != nil {
		return "", err
	}
	for target, raw := range res.Targets {
		if _, err := tx.Exec(`INSERT INTO reports(job_id, target, report)
		  VALUES(?,?,?)`, jobID, target, string(raw)); err != nil {
			return "", err
		}
	}
	if err := registerFamilyAccounts(tx, res.Targets["family"], now); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM series WHERE job_id=?`, jobID); err != nil {
		return "", err
	}
	var err error
	if acct, err = applyMeta(tx, jobID, acct, res.Meta, now,
		s.Consolidated()); err != nil {
		return "", err
	}
	if err := seedFilePeriods(tx, jobID, res.Meta); err != nil {
		return "", err
	}
	meta, err := json.Marshal(res.Meta)
	if err != nil {
		return "", err
	}
	if err := snapshots(tx, jobID, acct, res.Targets); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE jobs SET status='done', meta=?,
  sk_version=?, series_law=? WHERE id=?`, string(meta), parse.Version(),
		seriesLawVersion, jobID); err != nil {
		return "", err
	}
	if err := remergeJob(tx, jobID); err != nil {
		return "", err
	}
	if err := rebuildFills(tx); err != nil {
		return "", err
	}
	return acct, nil
}

func filesToBytes(fs []File) [][]byte {
	out := make([][]byte, len(fs))
	for i, f := range fs {
		out[i] = f.Data
	}
	return out
}

// applyMeta registers every account the report meta proves and re-stamps
// an "unknown" job whose single-account session parsed one. An
// entity-scoped portfolio session (meta names the entity, never an id)
// carries the consolidated account: a PA entity file enumerates
// every member inside, so any member stamp on it is a detection artifact.
// 'all' stays the fallback while no consolidated account is set.
// It returns the job's account stamp.
func applyMeta(tx *sql.Tx, jobID int64, acct string, m parse.Meta, now, consolidated string) (string, error) {
	ids := acctTokens(m.Accounts)
	// The entity namespace (unknown/all/no tokens) carries the
	// consolidated stamp; a PA job stamped with a concrete account
	// stays with that account.
	if allPortfolio(m) && (len(ids) == 0 || acct == "unknown" || acct == "all") {
		acct = "all"
		if idRe.MatchString(consolidated) {
			acct = consolidated
		}
	} else if acct == "unknown" && len(ids) == 1 {
		acct = ids[0]
	}
	if acct != "" {
		if _, err := tx.Exec(`UPDATE jobs SET account_id=? WHERE id=?`,
			acct, jobID); err != nil {
			return "", err
		}
	}
	for _, a := range append(ids, acct) {
		if a == "" || a == "unknown" || a == "all" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO accounts(id, first_seen)
		  VALUES(?,?) ON CONFLICT(id) DO NOTHING`, a, now); err != nil {
			return "", err
		}
	}
	return acct, nil
}

// consolidKey is the settings row naming the entity's consolidated
// account. PA entity exports state the entity name, never its id, so
// which id carries them is user configuration.
const consolidKey = "consolidated"

// execer covers both *sql.DB and *sql.Tx for the settings helpers.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

// getSetting reads one settings key; unset reads as "".
func getSetting(ex execer, key string) (string, error) {
	var v string
	err := ex.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// putSetting upserts one settings key.
func putSetting(ex execer, key, value string) error {
	_, err := ex.Exec(`INSERT INTO settings(key, value) VALUES(?,?)
	  ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// Consolidated returns the configured consolidated account ('' = unset).
func (s *Store) Consolidated() string {
	v, _ := getSetting(s.db, consolidKey)
	return v
}

// SetConsolidated stores the consolidated account ('' clears to 'all').
func (s *Store) SetConsolidated(id string) error {
	if id != "" && !idRe.MatchString(id) {
		return fmt.Errorf("bad consolidated account")
	}
	return putSetting(s.db, consolidKey, id)
}

// acctTokens keeps only meta account tokens that can be account ids:
// the portfolio union harvests numeric table values as well.
func acctTokens(ids []string) []string {
	var out []string
	for _, a := range ids {
		if idRe.MatchString(a) {
			out = append(out, a)
		}
	}
	return out
}

// allPortfolio is true when every meta unit is a PortfolioAnalyst file.
func allPortfolio(m parse.Meta) bool {
	if len(m.Files) == 0 {
		return false
	}
	for _, u := range m.Files {
		if u.Format != "ibkr-portfolio-csv" {
			return false
		}
	}
	return true
}

// seedFilePeriods gives the job's files without a filename period the
// session window from the report meta: PortfolioAnalyst names carry no
// period tokens, and the coverage rail reads files, not meta. Only
// portfolio jobs qualify — a stray periodless non-PA file stays honestly
// undated.
func seedFilePeriods(tx *sql.Tx, jobID int64, m parse.Meta) error {
	if !allPortfolio(m) {
		return nil
	}
	from, to := "", ""
	for _, u := range m.Files {
		if u.From != "" && (from == "" || u.From < from) {
			from = u.From
		}
		if u.To != "" && u.To > to {
			to = u.To
		}
	}
	if from == "" || to == "" {
		return nil
	}
	_, err := tx.Exec(`UPDATE files SET kind='range', period_start=?,
	  period_end=? WHERE job_id=? AND period_start=''`, from, to, jobID)
	return err
}

// metaFormat names the input family of the first meta unit: the Jobs
// card's Format column.
func metaFormat(m parse.Meta) string {
	if len(m.Files) == 0 {
		return ""
	}
	switch m.Files[0].Format {
	case "ibkr-portfolio-csv":
		return "portfolio"
	case "ibkr-flex-xml":
		return "xml"
	case "ibkr-stmt-csv":
		return "csv"
	}
	return ""
}

// queryIDs collects a single int64 column from rows and closes them.
func queryIDs(rows *sql.Rows) ([]int64, error) {
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// backfillLibrary re-runs statementkit over the stored files of done jobs
// whose reports were parsed by a different library version: reports, meta
// and the series cache are rebuildable, so a re-parse rewrites every job
// in the current vocabulary. Done jobs left without series rows (the
// schema v2 rebuild emptied the table) are refilled by the same path, as
// are portfolio jobs whose dated rows sit in another account space (the
// re-attribution moved theirs). A failed re-parse leaves the job's
// rows untouched and retries next start; a job whose reports genuinely
// carry no dated records re-parses every start — one cheap session over
// its own blobs, nothing to cache. serve uses the async StartBackfill
// wrapper instead of blocking on this.
func (s *Store) backfillLibrary() error {
	ids, err := s.staleJobIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.backfillJob(id)
	}
	return nil
}

// ReconcileConsolidated re-parses entity-scoped portfolio jobs whose
// stamp differs from the current consolidated account, so setting or
// clearing it converges existing jobs without a restart.
func (s *Store) ReconcileConsolidated() error {
	desired := "all"
	if con := s.Consolidated(); idRe.MatchString(con) {
		desired = con
	}
	rows, err := s.db.Query(`SELECT id, account_id, meta FROM jobs
	  WHERE status='done' AND account_id <> ?
	    AND meta LIKE '%"ibkr-portfolio-csv"%'`, desired)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var acct, raw string
		if err := rows.Scan(&id, &acct, &raw); err != nil {
			rows.Close()
			return err
		}
		var m parse.Meta
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		// Entity-namespace stamps: no id tokens anywhere, or the job
		// sits in the consolidated space ('all') even though its meta
		// harvested member numbers (an unknown-account import).
		if allPortfolio(m) && (len(acctTokens(m.Accounts)) == 0 || acct == "all") {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.reparse(id); err != nil {
			log.Printf("consolidated reconcile: job %d re-parse failed: %v", id, err)
		}
	}
	return nil
}

// reparse re-runs one done job's stored files through the current
// library and rewrites its reports, meta, stamp and series cache in one
// tx (the same path the import took).
func (s *Store) reparse(id int64) error {
	var acct, tj string
	if err := s.db.QueryRow(`SELECT account_id, targets
	  FROM jobs WHERE id=?`, id).Scan(&acct, &tj); err != nil {
		return err
	}
	var targets []string
	json.Unmarshal([]byte(tj), &targets)
	fs, err := s.jobFiles(id)
	if err != nil {
		return err
	}
	res, err := parse.Run(filesToBytes(fs), targets)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The job may have been deleted since it was listed (the backfill now
	// runs while users browse); ErrNoRows keeps the caller from counting
	// it and prevents orphan reports from the INSERTs below.
	var alive bool
	if err := tx.QueryRow(`SELECT EXISTS(
	  SELECT 1 FROM jobs WHERE id=?)`, id).Scan(&alive); err != nil {
		return err
	}
	if !alive {
		return fmt.Errorf("job %d: %w", id, sql.ErrNoRows)
	}
	if _, err := s.writeSession(tx, id, acct, res,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// jobFiles returns a job's stored statement bytes, in import order.
func (s *Store) jobFiles(jobID int64) ([]File, error) {
	rows, err := s.db.Query(`SELECT name, blob FROM files WHERE job_id=?
	  ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []File
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.Name, &f.Data); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// metaProves is true for an accounts row some done job's report meta or
// family report names, or the consolidated account itself (its PA jobs
// prove it while no other family names it). Quoted INSTR cannot
// prefix-match: "U1" never matches inside "U1-P".
const metaProves = `(EXISTS (SELECT 1 FROM jobs j WHERE j.status = 'done'
  AND j.meta <> '' AND INSTR(j.meta, '"' || accounts.id || '"') > 0)
  OR EXISTS (SELECT 1 FROM reports r JOIN jobs j ON j.id = r.job_id
    WHERE j.status = 'done' AND j.meta <> '' AND r.target = 'family'
      AND INSTR(r.report, '"' || accounts.id || '"') > 0)
  OR id = COALESCE((SELECT value FROM settings WHERE key='consolidated'
    AND value <> ''), ''))`

// Accounts lists account ids proven by a successful parse (report meta
// or family membership). Rows from deleted or unparsed jobs stay hidden
// until a job proves them.
func (s *Store) Accounts() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM accounts WHERE ` + metaProves + `
	  ORDER BY first_seen`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// jobsSQL is the shared job projection (the list and the single read).
const jobsSQL = `SELECT id, account_id, created_at, targets, status, err,
        (SELECT COUNT(*) FROM files f WHERE f.job_id = jobs.id),
        meta,
        EXISTS(SELECT 1 FROM flex_pulls fp WHERE fp.job_id = jobs.id),
        sk_version FROM jobs`

// scanJob lands one jobsSQL row: meta is unmarshalled for account
// tokens and format, and the flex_pulls probe sets Source.
func scanJob(r scannable) (Job, error) {
	var j Job
	var tj, meta string
	var isFlex bool
	if err := r.Scan(&j.ID, &j.AccountID, &j.CreatedAt, &tj,
		&j.Status, &j.Err, &j.FileCount, &meta, &isFlex, &j.SkVersion); err != nil {
		return Job{}, err
	}
	json.Unmarshal([]byte(tj), &j.Targets)
	var m parse.Meta
	json.Unmarshal([]byte(meta), &m)
	j.Accounts = acctTokens(m.Accounts)
	j.Format = metaFormat(m)
	j.Source = "upload"
	if isFlex {
		j.Source = "flex"
	}
	return j, nil
}

// Jobs lists import jobs, newest first; empty account lists all.
func (s *Store) Jobs(account string) ([]Job, error) {
	q := jobsSQL
	args := []any{}
	if account != "" {
		q += ` WHERE account_id=?`
		args = append(args, account)
	}
	q += ` ORDER BY id DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Job returns one import job by id.
func (s *Store) Job(id int64) (*Job, error) {
	j, err := scanJob(s.db.QueryRow(jobsSQL+` WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("no such job")
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// FileMeta describes one stored file of a job.
type FileMeta struct {
	Name        string `json:"name"`
	Sha256      string `json:"sha256"`
	Bytes       int    `json:"bytes"`
	Kind        string `json:"kind"`
	PeriodStart string `json:"period_start,omitempty"`
	PeriodEnd   string `json:"period_end,omitempty"`
}

// Files lists stored file metadata for a job (revisions share a name).
func (s *Store) Files(jobID int64) ([]FileMeta, error) {
	rows, err := s.db.Query(`SELECT name, sha256, bytes, kind, period_start,
	  period_end FROM files WHERE job_id=? ORDER BY id`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileMeta
	for rows.Next() {
		var f FileMeta
		if err := rows.Scan(&f.Name, &f.Sha256, &f.Bytes, &f.Kind,
			&f.PeriodStart, &f.PeriodEnd); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Report returns one target's stored report JSON.
func (s *Store) Report(jobID int64, target string) (json.RawMessage, error) {
	var raw string
	err := s.db.QueryRow(`SELECT report FROM reports WHERE job_id=? AND
	  target=?`, jobID, target).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("no report %q for job %d", target, jobID)
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// View joins all stored reports of a job into {target: report}.
func (s *Store) View(jobID int64) (map[string]json.RawMessage, error) {
	rows, err := s.db.Query(`SELECT target, report FROM reports WHERE job_id=?`,
		jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var t, r string
		if err := rows.Scan(&t, &r); err != nil {
			return nil, err
		}
		out[t] = json.RawMessage(r)
	}
	return out, rows.Err()
}

// DeleteJob drops a job's rows (and its stored statement bytes), plus
// account ids no other done job's meta still proves, then recomputes
// every overlay space it touched: slots the deleted job overwrote revive
// from the older contributing jobs.
func (s *Store) DeleteJob(jobID int64) error {
	var spaces []string
	var stamp, raw string
	if s.db.QueryRow(`SELECT account_id, meta FROM jobs WHERE id=?`,
		jobID).Scan(&stamp, &raw) == nil {
		var m parse.Meta
		json.Unmarshal([]byte(raw), &m)
		spaces = accountSpaces(stamp, m)
		if fam, err := s.jobFamilyRaw(jobID); err == nil && fam != "" {
			idx, ierr := loadFamilyIndex(s.db)
			if ierr == nil {
				fids, _ := jobFamilyRouting([]byte(fam), idx, spaces)
				spaces = append(spaces, fids...)
			}
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM reports WHERE job_id=?`,
		`DELETE FROM series WHERE job_id=?`,
		`DELETE FROM files WHERE job_id=?`,
		`DELETE FROM overlay_jobs WHERE job_id=?`,
		`DELETE FROM jobs WHERE id=?`} {
		if _, err := tx.Exec(q, jobID); err != nil {
			return err
		}
	}
	// The snapshot rebuilds in the same tx: the job's unique fills leave
	// and any upload rows it shadowed come back.
	if err := rebuildFills(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM accounts WHERE NOT ` + metaProves); err != nil {
		return err
	}
	for _, a := range spaces {
		if err := s.BuildOverlay(a); err != nil {
			return err
		}
	}
	return nil
}

// Periods counts stored files by period kind for the Coverage card.
func (s *Store) Periods() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT kind, COUNT(*) FROM files GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// Coverage is the rail's coverage line: files stored, distinct accounts,
// and the latest file period end.
type Coverage struct {
	Files    int    `json:"files"`
	Accounts int    `json:"accounts"`
	Through  string `json:"through,omitempty"`
}

func (s *Store) Coverage() (Coverage, error) {
	var c Coverage
	var through *string
	if err := s.db.QueryRow(`SELECT COUNT(*), MAX(period_end) FROM files`).
		Scan(&c.Files, &through); err != nil {
		return c, err
	}
	if through != nil {
		c.Through = *through
	}
	err := s.db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE ` + metaProves).
		Scan(&c.Accounts)
	return c, err
}
