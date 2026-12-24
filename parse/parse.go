// Package parse runs one statementkit session over statement files and
// splits the report into per-target JSON.
package parse

import (
	"encoding/json"
	"fmt"

	sk "github.com/grossrisk/statementkit/bindings/go"
)

// Targets lists every named statementkit target (statementkit v0.7.10).
// Knob targets are requested with the session syntax, e.g.
// "risk-ratios?rf=0.04".
var Targets = []string{
	"nav-series", "attribution", "risk-series", "risk-ratios", "tail-risk",
	"twr", "xirr", "interest", "basis-recon", "borrow-fees", "leverage",
	"cash-books", "allocation", "weights", "trades", "quality",
	"realized-stlt", "symbol-pnl", "dividends", "stock-loan", "idle-cash",
	"fx-exposure", "wash-sales", "roll-yield", "flow-timing",
	"family", "ledger", "economics", "financing-legs", "ticker-map",
	"subset-calendar", "income",
	"perf-summary", "account-rollup", "return-series", "growth-series",
	"benchmark-series",
	"risk-measures", "allocation-series", "holdings", "concentration",
	"window-performance", "perf-attribution",
}

// Version returns the linked statementkit library version.
func Version() string { return sk.Version() }

// Retired maps target names statementkit has dropped to their successors,
// so jobs whose stored target list predates a retirement still reparse.
// v0.7.8 removed the PA twins; their content rides symbol-pnl's PA rows.
// v0.7.9 merged the family scanners and the three ledger targets.
var Retired = map[string]string{
	"cash-coverage":     "cash-books",
	"trade-summary":     "symbol-pnl",
	"contribution":      "symbol-pnl",
	"family-stated":     "family",
	"family-detected":   "family",
	"capital-base":      "ledger",
	"subaccount-ledger": "ledger",
	"subset-ledger":     "ledger",
}

// resolve swaps retired names and de-dupes, preserving order.
func resolve(targets []string) []string {
	out, seen := make([]string, 0, len(targets)), map[string]bool{}
	for _, t := range targets {
		if s, ok := Retired[t]; ok {
			t = s
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// Result is one session's report: the file count, each target's report
// JSON (keys without knob suffixes), and the meta block.
type Result struct {
	Files   int                        `json:"files"`
	Targets map[string]json.RawMessage `json:"targets"`
	Meta    Meta                       `json:"meta"`
}

// Meta is statementkit's report meta block: one entry per parsed unit
// (format, accounts, period) plus the accounts union across all units.
// Sources (byte/row counters) are not modeled — nothing displays them.
type Meta struct {
	Files    []MetaUnit `json:"files"`
	Accounts []string   `json:"accounts"`
}

// MetaUnit is one fed unit of the session. Format is decided upstream
// from the first content byte: "ibkr-stmt-csv" or "ibkr-flex-xml".
type MetaUnit struct {
	Index    int      `json:"index"`
	Format   string   `json:"format"`
	Accounts []string `json:"accounts"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
}

// Run streams files (each ended as one statement) through a single
// session. Numeric literals survive verbatim as raw JSON.
func Run(files [][]byte, targets, tickers []string) (*Result, error) {
	s, err := sk.NewSession(resolve(targets), tickers)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	for _, f := range files {
		if err := s.Feed(f); err != nil {
			return nil, fmt.Errorf("feed: %w", err)
		}
		if err := s.EndFile(); err != nil {
			return nil, fmt.Errorf("end file: %w", err)
		}
	}
	text, err := s.Report()
	if err != nil {
		return nil, err
	}
	var r Result
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return nil, fmt.Errorf("report decode: %w", err)
	}
	return &r, nil
}
