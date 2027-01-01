// Package update checks GitHub releases for a newer build, installs the
// release asset matching this OS/arch in place, and restarts into it.
// Dev builds (non-semver version) never update.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/veratist/afterclose/store"
)

const (
	defaultBase = "https://api.github.com/repos/veratist/afterclose/releases"

	stateIdle        = "idle"
	stateChecking    = "checking"
	stateDownloading = "downloading"
	stateRestarting  = "restarting"
	stateError       = "error"

	// Daily check: the menu asks for daily or two-day; 24h is the tighter.
	checkInterval = 24 * time.Hour
)

// Status is the JSON shape of GET /api/update.
type Status struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Auto      bool   `json:"auto"`
	LastCheck string `json:"last_check"`
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
}

type release struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r *release) assetURL(name string) string {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL
		}
	}
	return ""
}

// Updater holds the check state for one running binary. Check/apply
// operations serialise on op; mu guards the fields Status reads.
type Updater struct {
	st       *store.Store
	current  string
	base     string
	client   *http.Client
	interval time.Duration
	now      func() time.Time
	exePath  func() (string, error)
	restart  func(string) error

	op sync.Mutex
	mu sync.Mutex

	latest    string
	available bool
	state     string
	errMsg    string
}

// New builds the updater for the running app. AFTERCLOSE_UPDATE_URL
// overrides the GitHub releases API base (tests, local drills).
func New(st *store.Store, current string) *Updater {
	base := os.Getenv("AFTERCLOSE_UPDATE_URL")
	if base == "" {
		base = defaultBase
	}
	return &Updater{
		st:       st,
		current:  current,
		base:     base,
		client:   &http.Client{Timeout: 2 * time.Minute},
		interval: checkInterval,
		now:      time.Now,
		exePath:  os.Executable,
		restart:  restartProcess,
		state:    stateIdle,
	}
}

// Status reports the current update state.
func (u *Updater) Status() Status {
	u.mu.Lock()
	s := Status{
		Current:   u.current,
		Latest:    u.latest,
		Available: u.available,
		Auto:      u.st.UpdateAuto(),
		State:     u.state,
		Error:     u.errMsg,
	}
	u.mu.Unlock()
	if t := u.st.LastUpdateCheck(); !t.IsZero() {
		s.LastCheck = t.UTC().Format(time.RFC3339)
	}
	return s
}

// releaseBuild is true only for a parseable semver build; dev builds
// ("dev") never check or install.
func (u *Updater) releaseBuild() bool {
	_, ok := parseVersion(u.current)
	return ok
}

func (u *Updater) due() bool {
	last := u.st.LastUpdateCheck()
	return last.IsZero() || u.now().Sub(last) >= u.interval
}

// Loop runs the daily check on boot and hourly thereafter; when auto is
// on and a newer release exists, it installs and restarts.
func (u *Updater) Loop(ctx context.Context) {
	if !u.releaseBuild() {
		return
	}
	if exe, err := u.exePath(); err == nil {
		cleanupOld(exe)
	}
	if u.due() {
		u.Run(ctx)
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if u.due() {
				u.Run(ctx)
			}
		}
	}
}

// Check runs one release check. A missing release (404) reads as up to date.
func (u *Updater) Check(ctx context.Context) error {
	if !u.releaseBuild() {
		return nil
	}
	u.op.Lock()
	defer u.op.Unlock()
	return u.checkLocked(ctx)
}

// Run checks for a release and, when auto is on and one is available,
// starts installing it in the background.
func (u *Updater) Run(ctx context.Context) {
	if !u.releaseBuild() {
		return
	}
	u.op.Lock()
	u.checkLocked(ctx)
	u.op.Unlock()
	if u.autoInstall() {
		u.StartApply()
	}
}

func (u *Updater) autoInstall() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.available && u.st.UpdateAuto()
}

// StartApply begins installing the available update in the background.
// The server restarts onto the new binary a moment after the swap.
func (u *Updater) StartApply() bool {
	u.mu.Lock()
	if !u.available || u.latest == "" ||
		u.state == stateDownloading || u.state == stateRestarting {
		u.mu.Unlock()
		return false
	}
	u.state = stateDownloading
	u.errMsg = ""
	u.mu.Unlock()
	go func() {
		u.op.Lock()
		defer u.op.Unlock()
		u.applyLocked(context.Background())
	}()
	return true
}

func (u *Updater) checkLocked(ctx context.Context) error {
	u.mu.Lock()
	if u.state == stateDownloading || u.state == stateRestarting {
		u.mu.Unlock()
		return nil
	}
	u.state = stateChecking
	u.mu.Unlock()

	rel, err := fetchRelease(ctx, u.client, u.base)
	if errors.Is(err, errNoRelease) {
		u.mu.Lock()
		u.latest, u.available = "", false
		u.state, u.errMsg = stateIdle, ""
		u.mu.Unlock()
		u.st.SetLastUpdateCheck(u.now())
		return nil
	}
	if err != nil {
		u.fail(err)
		return err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	u.mu.Lock()
	u.latest = latest
	u.available = newerVersion(latest, u.current)
	u.state, u.errMsg = stateIdle, ""
	u.mu.Unlock()
	u.st.SetLastUpdateCheck(u.now())
	return nil
}

// applyLocked downloads, verifies and swaps the binary for the release
// named by u.latest. Caller holds op and has set state=downloading.
func (u *Updater) applyLocked(ctx context.Context) {
	exe, err := u.exePath()
	if err != nil {
		u.fail(err)
		return
	}
	rel, err := fetchRelease(ctx, u.client, u.base)
	if err != nil {
		u.fail(err)
		return
	}
	version := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if !newerVersion(version, u.current) {
		u.mu.Lock()
		u.latest, u.available, u.state = version, false, stateIdle
		u.mu.Unlock()
		return
	}
	newPath, err := downloadBinary(ctx, u.client, rel, version, runtime.GOOS, runtime.GOARCH, filepath.Dir(exe))
	if err != nil {
		u.fail(err)
		return
	}
	if err := swapExecutable(exe, newPath); err != nil {
		os.Remove(newPath)
		u.fail(err)
		return
	}
	u.mu.Lock()
	u.latest, u.available, u.state = version, false, stateRestarting
	u.mu.Unlock()
	go func() {
		// Let the HTTP reply reach the page before the process is replaced.
		time.Sleep(600 * time.Millisecond)
		if err := u.restart(exe); err != nil {
			u.fail(err)
		}
	}()
}

func (u *Updater) fail(err error) {
	u.mu.Lock()
	u.state, u.errMsg = stateError, err.Error()
	u.mu.Unlock()
}

var errNoRelease = errors.New("no release published yet")

func fetchRelease(ctx context.Context, c *http.Client, base string) (*release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "afterclose-updater")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check: HTTP %d", resp.StatusCode)
	}
	var rel release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, errors.New("release check: empty tag")
	}
	return &rel, nil
}

// parseVersion reads a numeric MAJOR.MINOR.PATCH (leading v, -/+ suffix ignored).
func parseVersion(s string) ([3]int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var v [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		v[i] = n
	}
	return v, true
}

func newerVersion(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}
