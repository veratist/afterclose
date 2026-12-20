package store

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ErrNoFlex marks operations against a missing report setup.
var ErrNoFlex = errors.New("no such report setup")

// ErrBadFlex marks invalid report setup input.
var ErrBadFlex = errors.New("bad report setup")

// FlexConfig is the API-visible (masked) view of one Flex Web Service
// report setup. The raw token never leaves the database through this type.
type FlexConfig struct {
	ID            int64  `json:"id"`
	QueryID       string `json:"query_id"`
	TokenHint     string `json:"token_hint"`
	Enabled       bool   `json:"enabled"`
	CreatedAt     string `json:"created_at"`
	LastAttemptAt string `json:"last_attempt_at,omitempty"`
	LastOKAt      string `json:"last_ok_at,omitempty"`
	LastStatus    string `json:"last_status,omitempty"`
	LastError     string `json:"last_error,omitempty"`
}

// FlexAuth is the puller-only full row. It carries the raw token and the
// in-flight reference code; it must never be marshaled into an API reply.
type FlexAuth struct {
	ID            int64
	Token         string
	QueryID       string
	RefCode       string
	RefSince      string
	LastAttemptAt string
	LastStatus    string
	LastOKAt      string
}

var queryIDRe = regexp.MustCompile(`^\d+$`)

func tokenHint(tok string) string {
	if len(tok) <= 4 {
		return "••••"
	}
	return "••••" + tok[len(tok)-4:]
}

// AddFlex stores one report setup and returns its masked view.
func (s *Store) AddFlex(token, queryID string) (*FlexConfig, error) {
	if token == "" {
		return nil, fmt.Errorf("%w: token is required", ErrBadFlex)
	}
	if !queryIDRe.MatchString(queryID) {
		return nil, fmt.Errorf("%w: query id must be digits", ErrBadFlex)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`INSERT INTO flex_configs(token, query_id,
	  created_at) VALUES(?,?,?)`, token, queryID, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.flexConfig(id)
}

// ListFlex returns all report setups, tokens masked, in one query.
func (s *Store) ListFlex() ([]FlexConfig, error) {
	rows, err := s.db.Query(`SELECT ` + flexCols + ` FROM flex_configs
	  ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FlexConfig
	for rows.Next() {
		c, err := scanFlex(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

const flexCols = `id, query_id, token, enabled, created_at,
  COALESCE(last_attempt_at,''), COALESCE(last_ok_at,''), last_status,
  last_error`

// scannable covers both *sql.Row and *sql.Rows for scanFlex.
type scannable interface{ Scan(dest ...any) error }

func scanFlex(r scannable) (*FlexConfig, error) {
	var c FlexConfig
	var tok string
	var enabled int
	if err := r.Scan(&c.ID, &c.QueryID, &tok, &enabled, &c.CreatedAt,
		&c.LastAttemptAt, &c.LastOKAt, &c.LastStatus, &c.LastError); err != nil {
		return nil, err
	}
	c.TokenHint = tokenHint(tok)
	c.Enabled = enabled == 1
	return &c, nil
}

func (s *Store) flexConfig(id int64) (*FlexConfig, error) {
	c, err := scanFlex(s.db.QueryRow(`SELECT `+flexCols+`
	  FROM flex_configs WHERE id=?`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoFlex
		}
		return nil, err
	}
	return c, nil
}

// UpdateFlex patches present fields: empty token/query keep stored values,
// nil enabled leaves the flag. Returns the masked view.
func (s *Store) UpdateFlex(id int64, token, queryID string, enabled *bool) (*FlexConfig, error) {
	if queryID != "" && !queryIDRe.MatchString(queryID) {
		return nil, fmt.Errorf("%w: query id must be digits", ErrBadFlex)
	}
	if token != "" {
		if _, err := s.db.Exec(`UPDATE flex_configs SET token=? WHERE id=?`,
			token, id); err != nil {
			return nil, err
		}
	}
	if queryID != "" {
		if _, err := s.db.Exec(`UPDATE flex_configs SET query_id=? WHERE id=?`,
			queryID, id); err != nil {
			return nil, err
		}
	}
	if enabled != nil {
		v := 0
		if *enabled {
			v = 1
		}
		if _, err := s.db.Exec(`UPDATE flex_configs SET enabled=? WHERE id=?`,
			v, id); err != nil {
			return nil, err
		}
	}
	return s.flexConfig(id)
}

// DeleteFlex drops a setup and its pull ledger rows.
func (s *Store) DeleteFlex(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM flex_pulls WHERE config_id=?`, id); err != nil {
		return err
	}
	res, err := s.db.Exec(`DELETE FROM flex_configs WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoFlex
	}
	return nil
}

// QueueFlex marks a setup due for its next pull ("pull now" from the UI);
// the puller claims it on the next tick.
func (s *Store) QueueFlex(id int64) error {
	res, err := s.db.Exec(`UPDATE flex_configs SET last_status='queued',
	  last_error='' WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoFlex
	}
	return nil
}

// FlexAuths lists enabled rows for the puller (raw token in hand).
func (s *Store) FlexAuths() ([]FlexAuth, error) {
	rows, err := s.db.Query(`SELECT id, token, query_id, ref_code, ref_since,
	  COALESCE(last_attempt_at,''), last_status, COALESCE(last_ok_at,'')
	  FROM flex_configs WHERE enabled=1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FlexAuth
	for rows.Next() {
		var a FlexAuth
		if err := rows.Scan(&a.ID, &a.Token, &a.QueryID, &a.RefCode,
			&a.RefSince, &a.LastAttemptAt, &a.LastStatus, &a.LastOKAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetFlex writes puller state columns; keys must be column names fixed
// in code (never user input).
func (s *Store) SetFlex(id int64, sets map[string]any) error {
	cols := make([]string, 0, len(sets))
	for k := range sets {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	var args []any
	for _, k := range cols {
		args = append(args, sets[k])
	}
	args = append(args, id)
	_, err := s.db.Exec(`UPDATE flex_configs SET `+
		strings.Join(cols, `=?,`)+`=? WHERE id=?`, args...)
	return err
}

// FlexLedger appends one pull outcome; the ledger is a ring of the last
// 500 rows per setup (disk-writes discipline).
func (s *Store) FlexLedger(cfgID int64, outcome, perr, sha string,
	jobID int64) error {
	if _, err := s.db.Exec(`INSERT INTO flex_pulls(config_id, at, outcome,
	  err, sha256, job_id) VALUES(?,?,?,?,?,?)`, cfgID,
		time.Now().UTC().Format(time.RFC3339), outcome, perr, sha,
		jobID); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM flex_pulls WHERE config_id=? AND
	  id NOT IN (SELECT id FROM flex_pulls WHERE config_id=?
	             ORDER BY id DESC LIMIT 500)`, cfgID, cfgID)
	return err
}

// FlexHasSHA reports whether a body with this hash was already imported
// for the setup (the D3 redundancy memory lives in the ledger).
func (s *Store) FlexHasSHA(cfgID int64, sha string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM flex_pulls WHERE
	  config_id=? AND sha256=? AND outcome='ok'`, cfgID, sha).Scan(&n)
	return n > 0, err
}

// FlexLedgerOutcomes lists ledger outcomes oldest-first.
func (s *Store) FlexLedgerOutcomes(cfgID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT outcome FROM flex_pulls WHERE
	  config_id=? ORDER BY id`, cfgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
