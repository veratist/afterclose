package store

import (
	"database/sql"
	"errors"
	"log"
	"time"

	"github.com/heshiming/afterclose/parse"
)

// BackfillStatus describes the background re-parse that serve starts when
// jobs were parsed by a different statementkit version: done/total jobs
// swapped, re-parses that failed (those jobs keep their old reports), the
// linked library version everything is converging to, and the boot run id.
type BackfillStatus struct {
	Running bool   `json:"running"`
	Total   int    `json:"total"`
	Done    int    `json:"done"`
	Failed  int    `json:"failed"`
	Version string `json:"version"`
	Run     string `json:"run"`
}

// StartBackfill re-runs staleJobIDs in a background goroutine (see
// backfillJob for what counts as converged). Call it after store.Open:
// the user_version migrations are synchronous there, so the goroutine
// always parses against the post-migration schema. Each job swaps
// atomically on a successful re-parse, so a reader only ever sees the old
// report or the new one; failures are logged and leave the job's rows
// untouched. A restart mid-run is safe: the stale list is a pure function
// of the database, so the next start resumes where this one stopped.
// The status counters drive the rail's progress hint.
func (s *Store) StartBackfill() error {
	if err := s.syncSeriesLaw(); err != nil {
		return err
	}
	if err := s.ensureFills(); err != nil {
		return err
	}
	ids, err := s.staleJobIDs()
	if err != nil {
		return err
	}
	st := &BackfillStatus{Running: len(ids) > 0, Total: len(ids),
		Version: parse.Version(), Run: time.Now().UTC().Format(time.RFC3339Nano)}
	s.bfMu.Lock()
	s.bf = st
	s.bfMu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	go func() {
		for _, id := range ids {
			ok := s.backfillJob(id)
			s.bfMu.Lock()
			if ok {
				st.Done++
			} else {
				st.Failed++
			}
			s.bfMu.Unlock()
		}
		s.bfMu.Lock()
		st.Running = false
		s.bfMu.Unlock()
	}()
	return nil
}

// backfillJob re-parses one stale job; true = converged. A job deleted
// mid-run has nothing to swap, and a job a concurrent reparse converged
// first is a success, not a failure. Other failures are logged and leave
// the job's rows untouched; the next start retries.
func (s *Store) backfillJob(id int64) bool {
	switch err := s.reparse(id); {
	case err == nil:
		return true
	case errors.Is(err, sql.ErrNoRows):
		return true
	case !s.stillStale(id):
		return true
	default:
		log.Printf("library backfill: job %d re-parse failed: %v", id, err)
		return false
	}
}

// Backfill reports the current background re-parse status.
func (s *Store) Backfill() BackfillStatus {
	s.bfMu.Lock()
	defer s.bfMu.Unlock()
	if s.bf == nil {
		return BackfillStatus{Version: parse.Version()}
	}
	return *s.bf
}

// staleSQL is the done-job staleness predicate shared by the whole-list
// scan and the single-job re-check; bound args = the linked lib version
// and the current series-law stamp. A migration that changes the SHAPE of
// a rebuildable cache must leave affected jobs stale here (migration 5
// rebuilds `series` empty; migration 8 adds the stamp default, and
// syncSeriesLaw clears stamps on a law mismatch) — user_version DDL always
// completes inside store.Open, before StartBackfill lists jobs.
const staleSQL = `status='done' AND (sk_version <> ? OR series_law <> ?
  OR (meta LIKE '%"ibkr-portfolio-csv"%' AND NOT EXISTS (
    SELECT 1 FROM series WHERE job_id = jobs.id
      AND account = jobs.account_id AND target IN (
      'return-series','growth-series','perf-summary','allocation-series'))))`

// staleJobIDs lists done jobs whose stored reports/series need a re-parse;
// backfillLibrary documents the stale shapes.
func (s *Store) staleJobIDs() ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM jobs WHERE `+staleSQL,
		parse.Version(), seriesLawVersion)
	if err != nil {
		return nil, err
	}
	return queryIDs(rows)
}

// stillStale re-checks one job after a failed re-parse: a concurrent
// reparse (settings reconcile) may have converged it and lost this
// transaction to a snapshot conflict, which is a success, not a failure.
func (s *Store) stillStale(id int64) bool {
	var ok bool
	s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM jobs WHERE id=? AND `+
		staleSQL+`)`, id, parse.Version(), seriesLawVersion).Scan(&ok)
	return ok
}
