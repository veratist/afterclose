package server

// rows.go: paged row windows for the heavy table cards (store/rows.go
// holds the law). JSON error bodies throughout (client r.json() law).

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/heshiming/tapehouse/store"
)

func rowsErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	writeJSON(w, map[string]string{"err": msg}, nil)
}

func rowsRoutes(m *http.ServeMux, st *store.Store) {
	handle := func(w http.ResponseWriter, r *http.Request, account string, jobID int64) {
		q := r.URL.Query()
		var rq store.RowsQuery
		rq.Q, rq.QCol = q.Get("q"), q.Get("qcol")
		rq.Sort, rq.Dir = q.Get("sort"), q.Get("dir")
		rq.From, rq.To = q.Get("from"), q.Get("to")
		if rq.Dir != "" && rq.Dir != "asc" && rq.Dir != "desc" {
			rowsErr(w, 400, "dir must be asc or desc")
			return
		}
		if rq.Q != "" && rq.QCol == "" {
			rowsErr(w, 400, "q requires qcol")
			return
		}
		var err error
		if rq.Offset, err = num(q.Get("offset")); err != nil {
			rowsErr(w, 400, "bad offset")
			return
		}
		if rq.Limit, err = num(q.Get("limit")); err != nil {
			rowsErr(w, 400, "bad limit")
			return
		}
		body, err := st.Rows(account, jobID, r.PathValue("target"), rq)
		if errors.Is(err, store.ErrNoRowsTarget) {
			rowsErr(w, 404, "unknown rows target")
			return
		}
		if err != nil {
			rowsErr(w, 500, err.Error())
			return
		}
		writeRaw(w, body)
	}
	m.HandleFunc("GET /api/accounts/{id}/rows/{target}", func(w http.ResponseWriter, r *http.Request) {
		handle(w, r, r.PathValue("id"), 0)
	})
	m.HandleFunc("GET /api/jobs/{id}/rows/{target}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			rowsErr(w, 400, "bad id")
			return
		}
		handle(w, r, "", id)
	})
}

func num(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, errors.New("bad number")
	}
	return n, nil
}
