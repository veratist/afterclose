package main

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/veratist/afterclose/native" // keys the link to the native lib stamp
	"github.com/veratist/afterclose/pull"
	"github.com/veratist/afterclose/server"
	"github.com/veratist/afterclose/store"
	"github.com/veratist/afterclose/update"
	"github.com/veratist/afterclose/web"
	sk "github.com/veratist/statementkit/bindings/go"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Static serves the embedded frontend with SPA fallback; /api is
// reserved for the mux. Dev traffic never reaches this: Vite owns 8171.
func static() http.Handler {
	dist, err := fs.Sub(web.Dist, "frontend_dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(dist, p); err != nil {
			http.ServeFileFS(w, r, dist, "index.html")
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func serve() error {
	dir := env("AFTERCLOSE_DATA_DIR", "data")
	st, err := store.Open(filepath.Join(dir, "afterclose.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	// The per-account overlay (store/overlay.go) is a derived cache too:
	// a law_version change or an unapplied job rebuilds it synchronously
	// from the stored reports — text plus SQL, no parsing.
	if err := st.BackfillOverlay(); err != nil {
		fmt.Fprintln(os.Stderr, "overlay backfill:", err)
	}
	// A re-pin (jobs' sk_version <> linked lib) re-parses the whole
	// library in the background; serve answers with the old reports until
	// each job's swap commits. Status rides GET /api/backfill.
	if err := st.StartBackfill(); err != nil {
		fmt.Fprintln(os.Stderr, "library backfill:", err)
	}
	up := update.New(st, version)
	m := server.New(st, up)
	// Daily release check + auto-install/restart (Loop no-ops for dev builds).
	go up.Loop(context.Background())
	if os.Getenv("AFTERCLOSE_FLEX_OFF") != "1" {
		go pull.New(st, filepath.Join(dir, "flex")).Loop(context.Background())
	}
	root := http.NewServeMux()
	root.Handle("/api/", m)
	root.Handle("/", static())
	bind := env("AFTERCLOSE_BIND", "127.0.0.1:8172")
	fmt.Println("afterclose serving", bind, "data:", dir, "lib:", sk.Version())
	return http.ListenAndServe(bind, root)
}

// version is stamped by -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("afterclose", version)
		fmt.Println("statementkit lib:", sk.Version())
		return
	}
	fmt.Fprintln(os.Stderr, "usage: afterclose version | serve")
	os.Exit(2)
}
