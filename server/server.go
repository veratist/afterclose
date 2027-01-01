// Package server exposes the store as a JSON API.
package server

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/veratist/afterclose/parse"
	"github.com/veratist/afterclose/store"
	"github.com/veratist/afterclose/update"
)

const maxImport = 64 << 20 // per file

// New routes every /api path; mux patterns require Go 1.22+. up carries
// the update/apply routes; nil disables them (tests without an updater).
func New(st *store.Store, up *update.Updater) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/accounts", func(w http.ResponseWriter, r *http.Request) {
		dir, err := st.AccountDirectory()
		if err != nil {
			writeJSON(w, nil, err)
			return
		}
		writeJSON(w, dir, nil)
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
	// ?full=1 ships complete lists. &targets=a,b slices to named targets.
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
			jsonErr(w, 500, err.Error())
			return
		}
		if raw := r.URL.Query().Get("targets"); raw != "" {
			keep := map[string]bool{}
			for _, name := range strings.Split(raw, ",") {
				if name = strings.TrimSpace(name); name != "" {
					keep[name] = true
				}
			}
			for name := range targets {
				if !keep[name] {
					delete(targets, name)
					delete(sources, name)
				}
			}
		}
		writeJSON(w, map[string]any{"account": acct,
			"targets": targets, "sources": sources}, nil)
	})
	m.HandleFunc("POST /api/import", func(w http.ResponseWriter, r *http.Request) {
		importHandler(w, r, st)
	})
	m.HandleFunc("GET /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		j, err := st.Job(id)
		if err != nil {
			jsonErr(w, 404, err.Error())
			return
		}
		fs, err := st.Files(id)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		per, err := st.Periods()
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"job": j, "files": fs,
			"periods": per}, nil)
	})
	m.HandleFunc("GET /api/jobs/{id}/report/{target}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		raw, err := st.Report(id, r.PathValue("target"))
		if err != nil {
			jsonErr(w, 404, err.Error())
			return
		}
		writeRaw(w, raw)
	})
	m.HandleFunc("GET /api/jobs/{id}/view", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		v, err := st.View(id)
		writeJSON(w, v, err)
	})
	m.HandleFunc("DELETE /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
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
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			jsonErr(w, 400, "bad request")
			return
		}
		if err := st.SetConsolidated(body.Consolidated); err != nil {
			jsonErr(w, 400, err.Error())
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
	instrumentsRoutes(m, st)
	labRoutes(m, st)
	if up != nil {
		updateRoutes(m, st, up)
	}
	return m
}

// updateRoutes: the settings page drives checks and installs; a check
// installs automatically only when the auto setting is on.
func updateRoutes(m *http.ServeMux, st *store.Store, up *update.Updater) {
	m.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, up.Status(), nil)
	})
	m.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		up.Run(r.Context())
		writeJSON(w, up.Status(), nil)
	})
	m.HandleFunc("POST /api/update/apply", func(w http.ResponseWriter, r *http.Request) {
		up.StartApply()
		writeJSON(w, up.Status(), nil)
	})
	m.HandleFunc("POST /api/update/auto", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Auto *bool `json:"auto"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body); err != nil || body.Auto == nil {
			jsonErr(w, 400, "bad request")
			return
		}
		if err := st.SetUpdateAuto(*body.Auto); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writeJSON(w, up.Status(), nil)
	})
}

// importHandler takes multipart files[] (a .zip part is unpacked into
// its CSV/XML members first) plus optional comma-separated targets
// (statementkit syntax, knobs inline) and account mode:
// "" or "auto" runs one session per detected account, "all" runs one
// consolidated session. The reply is always {"jobs":[…]}.
func importHandler(w http.ResponseWriter, r *http.Request, st *store.Store) {
	if err := r.ParseMultipartForm(maxImport); err != nil {
		jsonErr(w, 400, "bad form: "+err.Error())
		return
	}
	var files []store.File
	for _, fh := range r.MultipartForm.File["files[]"] {
		if fh.Size > maxImport {
			jsonErr(w, 400, "file too large: "+fh.Filename)
			return
		}
		f, err := fh.Open()
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		if isZip(fh.Filename, b) {
			zf, err := unzip(fh.Filename, b)
			if err != nil {
				jsonErr(w, 400, err.Error())
				return
			}
			files = append(files, zf...)
			continue
		}
		files = append(files, store.File{Name: fh.Filename, Data: b})
	}
	if len(files) == 0 {
		jsonErr(w, 400, "no files[] part")
		return
	}
	targets := parse.Targets
	if ts := r.FormValue("targets"); ts != "" {
		targets = splitCSV(ts)
	}
	var jobs []*store.Job
	if r.FormValue("account") == "all" {
		job, err := st.Import(files, targets, "all")
		if err != nil {
			jsonErr(w, 400, err.Error())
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
			job, err := st.Import(byAcct[a], targets, "")
			if err != nil {
				jsonErr(w, 400, err.Error())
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
		jsonErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// jsonErr is the one error shape: {"err":msg} with a JSON content type.
func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"err": msg})
}

// pathID parses {id}; bad input replies 400 and reports false.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, 400, "bad id")
		return 0, false
	}
	return id, true
}

func writeRaw(w http.ResponseWriter, raw json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}
