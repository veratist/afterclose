package server

// instruments.go: server-side paging, filtering and sorting for the
// Instruments roster (store/instruments.go holds the rules).

import (
	"errors"
	"net/http"

	"github.com/heshiming/afterclose/store"
)

func instrumentsRoutes(m *http.ServeMux, st *store.Store) {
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
		body, err := st.Instruments(account, jobID, rq)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writeRaw(w, body)
	}
	m.HandleFunc("GET /api/accounts/{id}/instruments", func(w http.ResponseWriter, r *http.Request) {
		handle(w, r, r.PathValue("id"), 0)
	})
	m.HandleFunc("GET /api/jobs/{id}/instruments", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		handle(w, r, "", id)
	})
	m.HandleFunc("GET /api/accounts/{id}/instruments/values", func(w http.ResponseWriter, r *http.Request) {
		instrumentsValues(w, r, st, r.PathValue("id"), 0)
	})
	m.HandleFunc("GET /api/jobs/{id}/instruments/values", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		instrumentsValues(w, r, st, "", id)
	})
}

func instrumentsValues(w http.ResponseWriter, r *http.Request, st *store.Store, account string, jobID int64) {
	q := r.URL.Query()
	col := q.Get("col")
	if col == "" {
		jsonErr(w, 400, "col required")
		return
	}
	body, err := st.InstrumentValues(account, jobID, col, q.Get("from"), q.Get("to"), q.Get("q"))
	if errors.Is(err, store.ErrMaskedCol) {
		jsonErr(w, 400, "column not filterable")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeRaw(w, body)
}
