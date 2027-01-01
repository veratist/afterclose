package store

import "time"

// Settings keys for the updater. Auto is on unless explicitly turned off;
// the check stamp throttles network checks to one per interval.
const (
	updateAutoKey  = "update.auto"
	updateCheckKey = "update.last_check"
)

// UpdateAuto reports whether updates install automatically (default true).
func (s *Store) UpdateAuto() bool {
	v, _ := getSetting(s.db, updateAutoKey)
	return v != "0"
}

// SetUpdateAuto stores the auto-install preference.
func (s *Store) SetUpdateAuto(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return putSetting(s.db, updateAutoKey, v)
}

// LastUpdateCheck is the last completed release check (zero = never).
func (s *Store) LastUpdateCheck() time.Time {
	v, _ := getSetting(s.db, updateCheckKey)
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

// SetLastUpdateCheck stamps a completed release check.
func (s *Store) SetLastUpdateCheck(t time.Time) error {
	return putSetting(s.db, updateCheckKey, t.UTC().Format(time.RFC3339))
}
