package server

// rows.go: paged row windows for the heavy table cards (store/rows.go
// holds the rules). JSON error bodies throughout: the client parses
// every response with r.json().

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/heshiming/afterclose/store"
)

func rowsRoutes(m *http.ServeMux, st *store.Store) {
	handle := func(w http.ResponseWriter, r *http.Request, account string, jobID int64) {
		q := r.URL.Query()
		var rq store.RowsQuery
		rq.Q = q.Get("q")
		rq.Sort, rq.Dir = q.Get("sort"), q.Get("dir")
		rq.From, rq.To = q.Get("from"), q.Get("to")
		if rq.Dir != "" && rq.Dir != "asc" && rq.Dir != "desc" {
			jsonErr(w, 400, "dir must be asc or desc")
			return
		}
		var err error
		if rq.Offset, err = queryInt(q.Get("offset")); err != nil {
			jsonErr(w, 400, "bad offset")
			return
		}
		if rq.Limit, err = queryInt(q.Get("limit")); err != nil {
			jsonErr(w, 400, "bad limit")
			return
		}
		body, err := st.Rows(account, jobID, r.PathValue("target"), rq)
		if errors.Is(err, store.ErrNoRowsTarget) {
			jsonErr(w, 404, "unknown rows target")
			return
		}
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writeRaw(w, body)
	}
	m.HandleFunc("GET /api/accounts/{id}/rows/{target}", func(w http.ResponseWriter, r *http.Request) {
		handle(w, r, r.PathValue("id"), 0)
	})
	m.HandleFunc("GET /api/jobs/{id}/rows/{target}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		handle(w, r, "", id)
	})
	// Column filter menu: distinct displayed values of one heavy-list
	// column over a window; q searches the value list.
	m.HandleFunc("GET /api/accounts/{id}/rows/{target}/values", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		col := q.Get("col")
		if col == "" {
			jsonErr(w, 400, "col required")
			return
		}
		body, err := st.RowValues(r.PathValue("id"), r.PathValue("target"), col, q.Get("from"), q.Get("to"), q.Get("q"))
		if errors.Is(err, store.ErrNoRowsTarget) {
			jsonErr(w, 404, "unknown rows target")
			return
		}
		if errors.Is(err, store.ErrMaskedCol) {
			jsonErr(w, 400, "column not filterable")
			return
		}
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writeRaw(w, body)
	})
}

// queryInt parses a non-negative query int (empty = 0).
func queryInt(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, errors.New("bad number")
	}
	return n, nil
}
