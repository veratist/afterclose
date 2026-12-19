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
			http.Error(w, `{"err":"method"}`, http.StatusMethodNotAllowed)
			return
		}
		target := strings.TrimPrefix(r.URL.Path, "/api/series/")
		if !knownTarget(target) {
			http.Error(w, `{"err":"unknown target"}`, http.StatusBadRequest)
			return
		}
		used, pts, err := st.Series(r.URL.Query().Get("account"), target)
		if err != nil {
			http.Error(w, `{"err":"`+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}
		// rec ships as an escaped STRING: JS JSON.parse would turn the
		// exact decimals into floats before any label could show them.
		out := make([]map[string]any, 0, len(pts))
		for _, p := range pts {
			pt := map[string]any{"frequency": p.Frequency,
				"period_from": p.PeriodFrom, "period_to": p.PeriodTo,
				"rec": string(p.Rec)}
			if p.Dim != "" {
				pt["dim"] = p.Dim
			}
			out = append(out, pt)
		}
		writeJSON(w, map[string]any{"target": target,
			"account_used": used, "points": out}, nil)
	})
}
