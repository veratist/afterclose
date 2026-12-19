// Package server exposes the store as a JSON API.
package server

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/heshiming/afterclose/parse"
	"github.com/heshiming/afterclose/store"
)

const maxImport = 64 << 20 // per file

// New routes every /api path; mux patterns require Go 1.22+.
func New(st *store.Store) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/accounts", func(w http.ResponseWriter, r *http.Request) {
		accs, err := st.Accounts()
		writeJSON(w, map[string]any{"accounts": accs}, err)
	})
	m.HandleFunc("GET /api/coverage", func(w http.ResponseWriter, r *http.Request) {
		cov, err := st.Coverage()
		writeJSON(w, cov, err)
	})
	m.HandleFunc("GET /api/backfill", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.Backfill(), nil)
	})
	m.HandleFunc("GET /api/jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := st.Jobs("")
		writeJSON(w, map[string]any{"jobs": jobs}, err)
	})
	m.HandleFunc("GET /api/accounts/{id}/jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := st.Jobs(r.PathValue("id"))
		writeJSON(w, map[string]any{"jobs": jobs}, err)
	})
	// The account's merged report (store/overlay.go): fragments in the
	// same shapes as /api/jobs/{id}/view, plus per-target provenance.
	// Default is the LIGHT variant (rowsLaw lists stripped + rows_count);
	// ?full=1 (Instruments tab) ships the complete lists.
	m.HandleFunc("GET /api/accounts/{id}/report", func(w http.ResponseWriter, r *http.Request) {
		acct := r.PathValue("id")
		var targets map[string]json.RawMessage
		var sources map[string]store.OverlaySource
		var err error
		if r.URL.Query().Get("full") == "1" {
			targets, sources, err = st.OverlayReport(acct)
		} else {
			targets, sources, err = st.LightOverlayReport(acct)
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"account": acct,
			"targets": targets, "sources": sources}, nil)
	})
	m.HandleFunc("POST /api/import", func(w http.ResponseWriter, r *http.Request) {
		importHandler(w, r, st)
	})
	m.HandleFunc("GET /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", 400)
			return
		}
		jobs, err := st.Jobs("")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		for _, j := range jobs {
			if j.ID == id {
				fs, _ := st.Files(id)
				per, _ := st.Periods()
				writeJSON(w, map[string]any{"job": j, "files": fs,
					"periods": per}, nil)
				return
			}
		}
		http.Error(w, "no such job", 404)
	})
	m.HandleFunc("GET /api/jobs/{id}/report/{target}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", 400)
			return
		}
		raw, err := st.Report(id, r.PathValue("target"))
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		writeRaw(w, raw)
	})
	m.HandleFunc("GET /api/jobs/{id}/view", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", 400)
			return
		}
		v, err := st.View(id)
		writeJSON(w, v, err)
	})
	m.HandleFunc("DELETE /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", 400)
			return
		}
		writeJSON(w, map[string]bool{"deleted": true}, st.DeleteJob(id))
	})
	m.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"consolidated": st.Consolidated()}, nil)
	})
	m.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Consolidated string `json:"consolidated"`
		}
		errJSON := func(code int, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]string{"err": msg})
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			errJSON(400, "bad request")
			return
		}
		if err := st.SetConsolidated(body.Consolidated); err != nil {
			errJSON(400, err.Error())
			return
		}
		// Entity PA jobs converge to the new stamp immediately.
		if err := st.ReconcileConsolidated(); err != nil {
			log.Printf("consolidated reconcile: %v", err)
		}
		writeJSON(w, map[string]string{"consolidated": body.Consolidated}, nil)
	})
	flexRoutes(m, st)
	seriesRoutes(m, st)
	rowsRoutes(m, st)
	return m
}

// importHandler takes multipart files[] (a .zip part is unpacked into
// its CSV/XML members first) plus optional comma-separated targets
// (statementkit syntax, knobs inline), tickers, and account mode:
// "" or "auto" runs one session per detected account, "all" runs one
// consolidated session. The reply is always {"jobs":[…]}.
func importHandler(w http.ResponseWriter, r *http.Request, st *store.Store) {
	if err := r.ParseMultipartForm(maxImport); err != nil {
		http.Error(w, "bad form: "+err.Error(), 400)
		return
	}
	var files []store.File
	for _, fh := range r.MultipartForm.File["files[]"] {
		if fh.Size > maxImport {
			http.Error(w, "file too large: "+fh.Filename, 400)
			return
		}
		f, err := fh.Open()
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if isZip(fh.Filename, b) {
			zf, err := unzip(fh.Filename, b)
			if err != nil {
				importErr(w, err)
				return
			}
			files = append(files, zf...)
			continue
		}
		files = append(files, store.File{Name: fh.Filename, Data: b})
	}
	if len(files) == 0 {
		http.Error(w, "no files[] part", 400)
		return
	}
	targets := parse.Targets
	if ts := r.FormValue("targets"); ts != "" {
		targets = splitCSV(ts)
	}
	var tickers []string
	if tk := r.FormValue("tickers"); tk != "" {
		tickers = splitCSV(tk)
	}
	var jobs []*store.Job
	if r.FormValue("account") == "all" {
		job, err := st.Import(files, targets, tickers, "all")
		if err != nil {
			importErr(w, err)
			return
		}
		jobs = []*store.Job{job}
	} else {
		byAcct := map[string][]store.File{}
		var order []string
		for _, f := range files {
			a := store.DetectAccountOne(f)
			if _, ok := byAcct[a]; !ok {
				order = append(order, a)
			}
			byAcct[a] = append(byAcct[a], f)
		}
		for _, a := range order {
			job, err := st.Import(byAcct[a], targets, tickers, "")
			if err != nil {
				importErr(w, err)
				return
			}
			jobs = append(jobs, job)
		}
	}
	code := 200
	for _, j := range jobs {
		if j.Status == "error" {
			code = 422
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"jobs": jobs})
}

func importErr(w http.ResponseWriter, err error) {
	w.WriteHeader(400)
	writeJSON(w, map[string]string{"err": err.Error()}, nil)
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeRaw(w http.ResponseWriter, raw json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}
