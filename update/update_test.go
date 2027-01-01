package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/veratist/afterclose/store"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"0.2.0", "0.1.0", true},
		{"v0.1.1", "0.1.0", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.2.0", false},
		{"1.0.0", "0.9.9", true},
		{"0.2.0-rc1", "0.1.0", true},
		{"0.2.0", "dev", false},
		{"", "0.1.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q,%q)=%v want %v", c.latest, c.current, got, c.want)
		}
	}
}

// makeArchive packs one executable named for the target OS.
func makeArchive(t *testing.T, goos, body string) []byte {
	t.Helper()
	bin := "afterclose"
	if goos == "windows" {
		bin = "afterclose.exe"
	}
	var buf bytes.Buffer
	if goos == "windows" {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create(bin)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: bin, Mode: 0o755, Size: int64(len(body))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	tw.Write([]byte(body))
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// releaseServer fakes the GitHub releases API with one asset + checksums.
func releaseServer(t *testing.T, tag, body string, badSum bool) *httptest.Server {
	t.Helper()
	ver := tag
	if len(ver) > 0 && ver[0] == 'v' {
		ver = ver[1:]
	}
	name := assetName(ver, runtime.GOOS, runtime.GOARCH)
	archive := makeArchive(t, runtime.GOOS, body)
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])
	if badSum {
		hexSum = "0000"
	}
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"assets": []map[string]string{
				{"name": name, "browser_download_url": srv.URL + "/asset"},
				{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/sums"},
			},
		})
	})
	mux.HandleFunc("/asset", func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(hexSum + "  " + name + "\n"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newUpdater(t *testing.T, version string) (*Updater, *store.Store, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	exe := filepath.Join(t.TempDir(), "afterclose")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := New(st, version)
	u.exePath = func() (string, error) { return exe, nil }
	u.restart = func(string) error { return nil }
	u.now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	return u, st, exe
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestAutoInstall(t *testing.T) {
	srv := releaseServer(t, "v0.2.0", "new-binary", false)
	u, st, exe := newUpdater(t, "0.1.0")
	u.base = srv.URL
	u.client = srv.Client()
	if !st.UpdateAuto() {
		t.Fatal("auto default must be on")
	}
	restarted := make(chan string, 1)
	u.restart = func(p string) error { restarted <- p; return nil }

	u.Run(context.Background())
	st0 := u.Status()
	if !st0.Available || st0.Latest != "0.2.0" || st0.State != stateDownloading {
		t.Fatalf("status after auto check: %+v", st0)
	}
	waitFor(t, "swap", func() bool {
		b, _ := os.ReadFile(exe)
		return string(b) == "new-binary"
	})
	select {
	case p := <-restarted:
		if p != exe {
			t.Fatalf("restart path %q, want %q", p, exe)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("restart was not called")
	}
	waitFor(t, "restarting state", func() bool { return u.Status().State == stateRestarting })
	if lc := st.LastUpdateCheck(); lc.IsZero() {
		t.Fatal("last check not stamped")
	}
	if entries, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "afterclose-*")); len(entries) != 0 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestAutoOffLeavesManualApply(t *testing.T) {
	srv := releaseServer(t, "v0.2.0", "new-binary", false)
	u, st, exe := newUpdater(t, "0.1.0")
	u.base = srv.URL
	u.client = srv.Client()
	st.SetUpdateAuto(false)

	u.Run(context.Background())
	s := u.Status()
	if !s.Available || s.Auto {
		t.Fatalf("status with auto off: %+v", s)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("auto-off check must not install")
	}
	if !u.StartApply() {
		t.Fatal("manual apply refused")
	}
	waitFor(t, "manual swap", func() bool {
		b, _ := os.ReadFile(exe)
		return string(b) == "new-binary"
	})
}

func TestChecksumMismatchStaysPut(t *testing.T) {
	srv := releaseServer(t, "v0.2.0", "new-binary", true)
	u, _, exe := newUpdater(t, "0.1.0")
	u.base = srv.URL
	u.client = srv.Client()

	u.Run(context.Background())
	waitFor(t, "error state", func() bool { return u.Status().State == stateError })
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("bad checksum must not replace the binary")
	}
	if st := u.Status(); st.Error == "" || !st.Available {
		t.Fatalf("status after checksum error: %+v", st)
	}
}

func TestNoReleaseYet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	u, st, _ := newUpdater(t, "0.1.0")
	u.base = srv.URL
	u.client = srv.Client()

	if err := u.Check(context.Background()); err != nil {
		t.Fatalf("404 must read as up to date: %v", err)
	}
	s := u.Status()
	if s.Available || s.Latest != "" || s.State != stateIdle || s.Error != "" {
		t.Fatalf("status after 404: %+v", s)
	}
	if st.LastUpdateCheck().IsZero() {
		t.Fatal("last check not stamped")
	}
}

func TestDevBuildNeverUpdates(t *testing.T) {
	u, st, _ := newUpdater(t, "dev")
	u.base = "http://127.0.0.1:1"
	u.Run(context.Background())
	if s := u.Status(); s.Available || s.State != stateIdle {
		t.Fatalf("dev status: %+v", s)
	}
	if !st.LastUpdateCheck().IsZero() {
		t.Fatal("dev build must not stamp a check")
	}
}
