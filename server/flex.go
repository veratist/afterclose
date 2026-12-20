package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/heshiming/afterclose/store"
)

// flexRoutes exposes Flex report setups. Token is write-only: every reply
// carries only the masked hint, and errors are JSON per client rule.
func flexRoutes(m *http.ServeMux, st *store.Store) {
	m.HandleFunc("GET /api/flex", func(w http.ResponseWriter, r *http.Request) {
		rs, err := st.ListFlex()
		writeJSON(w, map[string]any{"reports": rs}, err)
	})
	m.HandleFunc("POST /api/flex", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Token   string `json:"token"`
			QueryID string `json:"query_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			flexErr(w, err)
			return
		}
		c, err := st.AddFlex(in.Token, in.QueryID)
		if err != nil {
			flexErr(w, err)
			return
		}
		w.WriteHeader(201)
		writeJSON(w, map[string]any{"report": c}, nil)
	})
	m.HandleFunc("PATCH /api/flex/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in struct {
			Token   string `json:"token"`
			QueryID string `json:"query_id"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			flexErr(w, err)
			return
		}
		c, err := st.UpdateFlex(id, in.Token, in.QueryID, in.Enabled)
		if err != nil {
			flexErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"report": c}, nil)
	})
	m.HandleFunc("DELETE /api/flex/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := st.DeleteFlex(id); err != nil {
			flexErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"deleted": true}, nil)
	})
	m.HandleFunc("POST /api/flex/{id}/pull", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := st.QueueFlex(id); err != nil {
			flexErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"queued": true}, nil)
	})
}

// flexErr maps missing setups to 404 and input problems to 400;
// everything else is a 500.
func flexErr(w http.ResponseWriter, err error) {
	code := 500
	var js *json.SyntaxError
	switch {
	case errors.Is(err, store.ErrNoFlex):
		code = 404
	case errors.Is(err, store.ErrBadFlex):
		code = 400
	case errors.As(err, &js) || errors.Is(err, io.EOF):
		code = 400
	}
	jsonErr(w, code, err.Error())
}
