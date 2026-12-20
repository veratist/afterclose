package server

import (
	"net/http"
	"strings"

	"github.com/heshiming/afterclose/parse"
	"github.com/heshiming/afterclose/store"
)

func knownTarget(t string) bool {
	for _, x := range parse.Targets {
		if x == t {
			return true
		}
	}
	return false
}

// seriesRoutes serves chart data: stored snapshots, verbatim records,
// newest-job-wins merge done in SQL.
func seriesRoutes(m *http.ServeMux, st *store.Store) {
	m.HandleFunc("/api/series/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			jsonErr(w, http.StatusMethodNotAllowed, "method")
			return
		}
		target := strings.TrimPrefix(r.URL.Path, "/api/series/")
		if !knownTarget(target) {
			jsonErr(w, http.StatusBadRequest, "unknown target")
			return
		}
		used, pts, err := st.Series(r.URL.Query().Get("account"), target)
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out := make([]seriesPoint, 0, len(pts))
		for _, p := range pts {
			out = append(out, seriesPoint{p.Frequency, p.Dim,
				p.PeriodFrom, p.PeriodTo, string(p.Rec)})
		}
		writeJSON(w, map[string]any{"target": target,
			"account_used": used, "points": out}, nil)
	})
}

// seriesPoint is the wire shape of a snapshot; field order is the
// response key order.
type seriesPoint struct {
	Frequency  string `json:"frequency"`
	Dim        string `json:"dim,omitempty"`
	PeriodFrom string `json:"period_from"`
	PeriodTo   string `json:"period_to"`
	// Rec ships as an escaped STRING: JS JSON.parse would turn the
	// exact decimals into floats before any label could show them.
	Rec string `json:"rec"`
}
