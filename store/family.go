package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// familyPrefix names the synthetic consolidated account space for one
// statementkit family. It cannot collide with an IBKR account id (family
// hashes are lower-case hex).
const familyPrefix = "fam-"

type familyRow struct {
	Account      string   `json:"account"`
	Alias        string   `json:"alias"`
	Name         string   `json:"name"`
	AccountType  string   `json:"account_type"`
	Capabilities string   `json:"capabilities"`
	CustomerType string   `json:"customer_type"`
	MasterName   string   `json:"master_name"`
	BaseCurrency string   `json:"base_currency"`
	Members      []string `json:"members"`
}

type familyDoc struct {
	Families []familyRow `json:"families"`
}

// AccountProfile is the statementkit account profile, keyed by account id.
type AccountProfile struct {
	Alias        string `json:"alias,omitempty"`
	Name         string `json:"name,omitempty"`
	AccountType  string `json:"account_type,omitempty"`
	Capabilities string `json:"capabilities,omitempty"`
	CustomerType string `json:"customer_type,omitempty"`
	MasterName   string `json:"master_name,omitempty"`
	BaseCurrency string `json:"base_currency,omitempty"`
}

// Family is one recognised account family and its member account ids.
type Family struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Members []string `json:"members"`
}

// AccountDirectory is the account picker payload: proven ids, profiles
// and family groups (single-account families stay out of the groups).
type AccountDirectory struct {
	Accounts []string                  `json:"accounts"`
	Profiles map[string]AccountProfile `json:"profiles"`
	Families []Family                  `json:"families"`
}

type familyScope struct {
	id       string
	label    string
	accounts map[string]bool
	order    []string
}

type familyIndex struct {
	scopes    map[string]*familyScope
	byAccount map[string]string
	profiles  map[string]AccountProfile
}

func familyLabel(f familyRow) string {
	for _, s := range []string{f.MasterName, f.Name} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	if s := strings.TrimSpace(f.Account); s != "" {
		return s
	}
	return ""
}

func familyKey(label string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(label), " "))
	sum := sha256.Sum256([]byte(norm))
	return familyPrefix + hex.EncodeToString(sum[:6])
}

func validMembers(f familyRow) []string {
	var out []string
	for _, m := range f.Members {
		m = strings.TrimSpace(m)
		if idRe.MatchString(m) {
			out = append(out, m)
		}
	}
	return out
}

func familyRowIDs(f familyRow) []string {
	seen := map[string]bool{}
	var out []string
	add := func(a string) {
		a = strings.TrimSpace(a)
		if !idRe.MatchString(a) || seen[a] {
			return
		}
		seen[a] = true
		out = append(out, a)
	}
	if s := strings.TrimSpace(f.Account); s != "" && idRe.MatchString(s) && s != "unknown" {
		add(s)
	}
	for _, m := range f.Members {
		if m != "unknown" {
			add(m)
		}
	}
	return out
}

func (idx *familyIndex) scope(fid, label string) *familyScope {
	fs := idx.scopes[fid]
	if fs == nil {
		fs = &familyScope{id: fid, label: label, accounts: map[string]bool{}}
		idx.scopes[fid] = fs
	}
	if fs.label == "" {
		fs.label = label
	}
	return fs
}

func (fs *familyScope) add(account string) {
	if !fs.accounts[account] {
		fs.accounts[account] = true
		fs.order = append(fs.order, account)
	}
}

func (fs *familyScope) members() []string {
	out := append([]string(nil), fs.order...)
	sort.Strings(out)
	return out
}

func (idx *familyIndex) space(fid string) bool {
	fs := idx.scopes[fid]
	return fs != nil && len(fs.accounts) >= 2
}

type familyQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func loadFamilyIndex(q familyQueryer) (*familyIndex, error) {
	rows, err := q.Query(`SELECT r.report FROM reports r
	  JOIN jobs j ON j.id = r.job_id
	  WHERE j.status IN ('done','pending') AND r.target = 'family'
	  ORDER BY j.id, r.job_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &familyIndex{
		scopes:    map[string]*familyScope{},
		byAccount: map[string]string{},
		profiles:  map[string]AccountProfile{},
	}
	var events []familyRow
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var doc familyDoc
		if json.Unmarshal([]byte(raw), &doc) != nil {
			continue
		}
		for _, f := range doc.Families {
			events = append(events, f)
			a := strings.TrimSpace(f.Account)
			if idRe.MatchString(a) && a != "unknown" {
				p := idx.profiles[a]
				if f.Alias != "" {
					p.Alias = f.Alias
				}
				if f.Name != "" {
					p.Name = f.Name
				}
				if f.AccountType != "" {
					p.AccountType = f.AccountType
				}
				if f.Capabilities != "" {
					p.Capabilities = f.Capabilities
				}
				if f.CustomerType != "" {
					p.CustomerType = f.CustomerType
				}
				if f.MasterName != "" {
					p.MasterName = f.MasterName
				}
				if f.BaseCurrency != "" {
					p.BaseCurrency = f.BaseCurrency
				}
				idx.profiles[a] = p
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	explicit := map[string]bool{}
	for _, f := range events {
		members := validMembers(f)
		if len(members) == 0 {
			continue
		}
		label := familyLabel(f)
		if label == "" {
			continue
		}
		fid := familyKey(label)
		fs := idx.scope(fid, label)
		for _, a := range familyRowIDs(f) {
			if explicit[a] && idx.byAccount[a] != fid {
				continue
			}
			explicit[a] = true
			idx.byAccount[a] = fid
			fs.add(a)
		}
	}
	for _, f := range events {
		a := strings.TrimSpace(f.Account)
		if !idRe.MatchString(a) || a == "unknown" || explicit[a] {
			continue
		}
		if _, ok := idx.byAccount[a]; ok {
			continue
		}
		label := familyLabel(f)
		if label == "" {
			label = a
		}
		fid := familyKey(label)
		fs := idx.scope(fid, label)
		fs.add(a)
		idx.byAccount[a] = fid
	}
	return idx, nil
}

// jobFamilyRouting maps one job's reports to family spaces it contributes
// to and flags families where the job is a family-level session (an
// entity or consolidated statement, not a single member's own file).
func jobFamilyRouting(raw []byte, idx *familyIndex, spaces []string) ([]string, map[string]bool) {
	seen := map[string]bool{}
	levels := map[string]bool{}
	var fids []string
	add := func(fid string) {
		if fid == "" || seen[fid] || !idx.space(fid) {
			return
		}
		seen[fid] = true
		fids = append(fids, fid)
	}
	for _, a := range spaces {
		add(idx.byAccount[a])
	}
	if len(raw) == 0 {
		return fids, levels
	}
	var doc familyDoc
	if json.Unmarshal(raw, &doc) != nil {
		return fids, levels
	}
	for _, f := range doc.Families {
		var rowFids []string
		for _, a := range familyRowIDs(f) {
			if fid := idx.byAccount[a]; fid != "" {
				add(fid)
				rowFids = append(rowFids, fid)
			}
		}
		if len(rowFids) == 0 {
			if label := familyLabel(f); label != "" {
				fid := familyKey(label)
				if idx.space(fid) {
					add(fid)
					rowFids = append(rowFids, fid)
				}
			}
		}
		account := strings.TrimSpace(f.Account)
		level := len(validMembers(f)) > 0 ||
			(account != "" && account != "unknown" && !idRe.MatchString(account))
		if level {
			for _, fid := range rowFids {
				levels[fid] = true
			}
		}
	}
	return fids, levels
}

func registerFamilyAccounts(tx *sql.Tx, raw []byte, now string) error {
	if len(raw) == 0 {
		return nil
	}
	var doc familyDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, f := range doc.Families {
		for _, a := range familyRowIDs(f) {
			if seen[a] {
				continue
			}
			seen[a] = true
			if _, err := tx.Exec(`INSERT INTO accounts(id, first_seen)
			  VALUES(?,?) ON CONFLICT(id) DO NOTHING`, a, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// jobFamilyRaw reads one job's stored family target, or "" when absent.
func (s *Store) jobFamilyRaw(jobID int64) (string, error) {
	var raw string
	err := s.db.QueryRow(`SELECT report FROM reports WHERE job_id=?
	  AND target='family'`, jobID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return raw, err
}

// AccountDirectory returns proven accounts with their family profiles and
// multi-account family groups. Deleted jobs' reports are gone, so the
// derived directory follows the same proof rule as Accounts().
func (s *Store) AccountDirectory() (AccountDirectory, error) {
	accs, err := s.Accounts()
	if err != nil {
		return AccountDirectory{}, err
	}
	idx, err := loadFamilyIndex(s.db)
	if err != nil {
		return AccountDirectory{}, err
	}
	out := AccountDirectory{Accounts: accs, Profiles: map[string]AccountProfile{}}
	for _, a := range accs {
		if p, ok := idx.profiles[a]; ok {
			out.Profiles[a] = p
		}
	}
	for fid, fs := range idx.scopes {
		if len(fs.accounts) < 2 {
			continue
		}
		out.Families = append(out.Families, Family{
			ID: fid, Label: fs.label, Members: fs.members(),
		})
	}
	sort.Slice(out.Families, func(i, j int) bool {
		if out.Families[i].Label == out.Families[j].Label {
			return out.Families[i].ID < out.Families[j].ID
		}
		return out.Families[i].Label < out.Families[j].Label
	})
	return out, nil
}

// FamilyMembers returns the sorted member accounts of a family space.
func (s *Store) FamilyMembers(id string) ([]string, error) {
	idx, err := loadFamilyIndex(s.db)
	if err != nil {
		return nil, err
	}
	if !idx.space(id) {
		return nil, nil
	}
	return idx.scopes[id].members(), nil
}

// IsFamily reports whether id names a non-empty family space.
func (s *Store) IsFamily(id string) bool {
	idx, err := loadFamilyIndex(s.db)
	if err != nil {
		return false
	}
	return idx.space(id)
}
