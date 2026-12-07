package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"strings"
)

type seriesCfg struct {
	target, array, from, to, grain string
}

// seriesTargets maps each chartable report to the dated array inside it:
// the array key, the period keys on each element, and the grain — "rec"
// means take the element's own "grain" field. Shapes mirror statementkit
// v0.4.0 (nav_series/twr/attribution/idle_cash/income/subset_calendar).
var seriesTargets = []seriesCfg{
	{"nav-series", "records", "period_from", "period_to", "rec"},
	{"twr", "records", "period_from", "period_to", "rec"},
	{"attribution", "records", "period_from", "period_to", "rec"},
	{"idle-cash", "months", "month", "month", "month"},
	{"income", "account_years", "year", "year", "year"},
	{"subset-calendar", "weeks", "week_of", "week_of", "week"},
}

// snapshots stores every dated record of the chartable targets inside the
// import's own transaction (one commit per import). rec holds the element's
// RAW bytes sliced from the report text — exact decimals survive (D6);
// numbers are never decoded here.
func snapshots(tx *sql.Tx, jobID int64, account string, targets map[string]json.RawMessage) error {
	for _, cfg := range seriesTargets {
		raw, ok := targets[cfg.target]
		if !ok {
			continue
		}
		if err := snapshotArray(tx, jobID, account, cfg, raw); err != nil {
			return err
		}
	}
	return nil
}

func snapshotArray(tx *sql.Tx, jobID int64, account string, cfg seriesCfg, raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	t, err := dec.Token()
	if d, ok := t.(json.Delim); err != nil || !ok || d != '{' {
		return nil // not an object report: nothing dated inside
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		if key == cfg.array {
			a, err := dec.Token()
			if d, ok := a.(json.Delim); err != nil || !ok || d != '[' {
				return nil
			}
			return snapshotElems(tx, jobID, account, cfg, raw, dec)
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}

func snapshotElems(tx *sql.Tx, jobID int64, account string, cfg seriesCfg, raw []byte, dec *json.Decoder) error {
	for dec.More() {
		open, err := dec.Token()
		if d, ok := open.(json.Delim); err != nil || !ok || d != '{' {
			return nil // array of non-objects: no dated records
		}
		start := dec.InputOffset() - 1
		for dec.More() {
			var v json.RawMessage
			if err := dec.Decode(&v); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil { // consume '}'
			return err
		}
		rec := raw[start:dec.InputOffset()]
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
		grain := cfg.grain
		if grain == "rec" {
			if grain = keyStr(fields["grain"]); grain == "" {
				continue
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO series(job_id, account,
		  target, grain, period_from, period_to, rec) VALUES(?,?,?,?,?,?,?)`,
			jobID, account, cfg.target, grain, from, to, string(rec)); err != nil {
			return err
		}
	}
	return nil
}

func keyStr(v json.RawMessage) string {
	s := string(v)
	return strings.Trim(s, `"`)
}
