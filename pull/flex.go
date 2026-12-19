// Package pull fetches Flex Web Service XML for configured reports and
// hands the bytes to store.Import. Per the plan's D1 ruling it is
// fetch-only: it reads the protocol envelope (Status/ErrorCode/
// ReferenceCode) and the documented success marker, never report content.
package pull

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/heshiming/afterclose/parse"
	"github.com/heshiming/afterclose/store"
)

const (
	tickEvery   = 5 * time.Minute
	hourlyEvery = time.Hour
	stuckAfter  = time.Hour
	baseURL     = "https://ndcdyn.interactivebrokers.com/AccountManagement/FlexWebService/"
)

var ny, _ = time.LoadLocation("America/New_York")

// Error-code advice, live-verified (all failures answer HTTP 200; the
// code is the only verdict).
var codeErr = map[string]string{
	"1011": "IB service account is inactive — enable Flex Web Service in Client Portal",
	"1012": "IB token has expired — regenerate it in Client Portal (Flex Web Service Configuration)",
	"1013": "IB token is restricted to another IP address",
	"1015": "IB token is invalid — it was never issued or has been superseded",
	"1017": "IB reference code expired — a fresh request will be issued",
	"1018": "IB reference code is not completed yet",
}

const (
	stuckMsg    = "IB generation stuck over an hour — re-save the saved query in Client Portal to release it"
	successFrag = "<FlexStatement " // documented success marker (container is FlexStatements)
)

type Engine struct {
	st       *store.Store
	spool    string // staging dir: <data>/flex
	base     string // FlexWebService base, env-overridable for drills
	http     *http.Client
	ps       *pacer
	now      func() time.Time
	mu       sync.Mutex // one request per token at a time
	inflight map[string]bool
}

func New(st *store.Store, spoolDir string) *Engine {
	base := baseURL
	if v := os.Getenv("AFTERCLOSE_FLEX_URL"); v != "" {
		base = v
	}
	return &Engine{st: st, spool: spoolDir, base: base,
		http: &http.Client{Timeout: 30 * time.Second},
		ps:   newPacer(), now: time.Now, inflight: map[string]bool{}}
}

// Loop pulls on a five-minute tick: hourly cadence plus 1019 polls.
func (e *Engine) Loop(ctx context.Context) {
	e.Tick()
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.Tick()
		}
	}
}

// Tick runs one pass over all enabled setups.
func (e *Engine) Tick() {
	rows, err := e.st.FlexAuths()
	if err != nil {
		return
	}
	for _, a := range rows {
		e.do(a)
	}
}

func (e *Engine) do(a store.FlexAuth) {
	if f := e.staged(a.ID); f != "" {
		e.ingest(a, f) // a staged file must reach the database first
		return
	}
	if a.RefCode != "" {
		e.poll(a)
		return
	}
	if a.LastStatus != "queued" {
		if last := parseTime(a.LastAttemptAt); !last.IsZero() &&
			e.now().Sub(last) < hourlyEvery {
			return
		}
		if alreadyPulled(a.LastOKAt, e.now) {
			e.st.FlexLedger(a.ID, "already", "", "", 0)
			e.st.SetFlex(a.ID, map[string]any{
				"last_status": "ok", "last_attempt_at": e.stamp()})
			return
		}
	}
	e.send(a)
}

func (e *Engine) send(a store.FlexAuth) {
	body := e.get(a.Token, "SendRequest",
		url.Values{"t": {a.Token}, "q": {a.QueryID}, "v": {"3"}})
	code, msg, ref := envelope(body)
	if ref != "" {
		e.st.FlexLedger(a.ID, "sent", "", "", 0)
		e.st.SetFlex(a.ID, map[string]any{"ref_code": ref,
			"ref_since": e.stamp(), "last_attempt_at": e.stamp(),
			"last_status": "sent", "last_error": ""})
		return
	}
	e.fail(a, code, msg)
}

func (e *Engine) poll(a store.FlexAuth) {
	if e.now().Sub(parseTime(a.RefSince)) > stuckAfter {
		e.st.FlexLedger(a.ID, "stuck", stuckMsg, "", 0)
		// Clearing the ref lets the next hourly cycle re-send; IB
		// dedupes to the same reference until the owner re-saves.
		e.st.SetFlex(a.ID, map[string]any{"last_status": "stuck",
			"last_error": stuckMsg, "ref_code": "", "ref_since": "",
			"last_attempt_at": e.stamp()})
		return
	}
	body := e.get(a.Token, "GetStatement",
		url.Values{"t": {a.Token}, "q": {a.RefCode}, "v": {"3"}})
	if strings.Contains(body, successFrag) {
		f, err := e.stage(a.ID, body)
		if err != nil {
			e.st.SetFlex(a.ID, map[string]any{"last_status": "err",
				"last_error": "spool: " + err.Error()})
			return
		}
		e.ingest(a, f)
		return
	}
	code, msg, _ := envelope(body)
	if code == "1019" {
		e.st.SetFlex(a.ID, map[string]any{"last_status": "generating"})
		return
	}
	// dead or expired reference: drop it, let the next cycle re-send.
	e.st.SetFlex(a.ID, map[string]any{"ref_code": "", "ref_since": ""})
	e.fail(a, code, msg)
}

// ingest is the redundancy gate (D3): same sha already imported for this
// setup → skip; otherwise Import commits and the spool copy dies.
func (e *Engine) ingest(a store.FlexAuth, path string) {
	// The reference has been spent either way; drop it so the next
	// cycle is a fresh hourly request.
	e.st.SetFlex(a.ID, map[string]any{"ref_code": "", "ref_since": ""})
	b, err := os.ReadFile(path)
	if err != nil {
		e.st.FlexLedger(a.ID, "fail", err.Error(), "", 0)
		return
	}
	sum := sha256.Sum256(b)
	sha := hex.EncodeToString(sum[:])
	if dup, err := e.st.FlexHasSHA(a.ID, sha); err == nil && dup {
		os.Remove(path)
		e.st.FlexLedger(a.ID, "skip_dup", "", sha, 0)
		return
	}
	job, err := e.st.Import([]store.File{{Name: filepath.Base(path),
		Data: b}}, parse.Targets, nil, "all")
	if err == nil && job.Status == "done" {
		os.Remove(path)
		e.st.FlexLedger(a.ID, "ok", "", sha, job.ID)
		e.st.SetFlex(a.ID, map[string]any{"last_status": "ok",
			"last_ok_at": e.stamp(), "last_attempt_at": e.stamp(),
			"last_error": ""})
		return
	}
	msg := fmt.Sprint(err)
	if err == nil {
		msg = job.Err
	}
	e.st.FlexLedger(a.ID, "fail", msg, sha, 0)
	e.st.SetFlex(a.ID, map[string]any{"last_status": "err",
		"last_error": "import: " + msg})
}

func (e *Engine) fail(a store.FlexAuth, code, msg string) {
	hint := codeErr[code]
	if hint == "" {
		hint = "IB error " + code + ": " + msg
	}
	e.st.FlexLedger(a.ID, "fail", hint, "", 0)
	e.st.SetFlex(a.ID, map[string]any{"last_status": "err",
		"last_error": hint, "last_attempt_at": e.stamp()})
}

// Spool: one directory per setup; files named from the pull clock only.
func (e *Engine) stage(cfgID int64, body string) (string, error) {
	dir := filepath.Join(e.spool, fmt.Sprint(cfgID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := "flex_" + e.now().UTC().Format("20060102-150405") + ".xml"
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// staged returns the oldest not-yet-imported spool file, if any.
func (e *Engine) staged(cfgID int64) string {
	fs, err := os.ReadDir(filepath.Join(e.spool, fmt.Sprint(cfgID)))
	if err != nil || len(fs) == 0 {
		return ""
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].Name() < fs[j].Name() })
	return filepath.Join(e.spool, fmt.Sprint(cfgID), fs[0].Name())
}

// get paces requests per token (1 req/s, 10 req/min — polls included)
// and never logs URL content.
func (e *Engine) get(token, path string, q url.Values) string {
	e.ps.wait(token)
	e.mu.Lock()
	for e.inflight[token] {
		e.mu.Unlock()
		time.Sleep(200 * time.Millisecond)
		e.mu.Lock()
	}
	e.inflight[token] = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.inflight, token)
		e.mu.Unlock()
	}()
	resp, err := e.http.Get(e.base + path + "?" + q.Encode())
	if err != nil {
		return "<FlexStatementResponse><Status>Fail</Status>" +
			"<ErrorCode>net</ErrorCode><ErrorMessage>" + err.Error() +
			"</ErrorMessage></FlexStatementResponse>"
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 1<<20)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return b.String()
}

func (e *Engine) stamp() string {
	return e.now().UTC().Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// envelope reads the protocol wrapper only (regex over three wrapper
// tags — never report content).
var (
	reErr = regexp.MustCompile(`(?s)<ErrorCode>\s*(\d+)\s*</ErrorCode>`)
	reMsg = regexp.MustCompile(`(?s)<ErrorMessage>(.*?)</ErrorMessage>`)
	reRef = regexp.MustCompile(`(?s)<ReferenceCode>\s*([^<\s]+)\s*</ReferenceCode>`)
)

func envelope(body string) (code, msg, ref string) {
	if m := reErr.FindStringSubmatch(body); m != nil {
		code = m[1]
	}
	if m := reMsg.FindStringSubmatch(body); m != nil {
		msg = strings.TrimSpace(m[1])
	}
	if m := reRef.FindStringSubmatch(body); m != nil {
		ref = m[1]
	}
	return
}

// alreadyPulled guards the daily template cheaply: same ET calendar date
// as the last success, or any weekend day (Sat/Sun re-serve Friday).
func alreadyPulled(lastOK string, now func() time.Time) bool {
	t := now().In(ny)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return true
	}
	lt, err := time.Parse(time.RFC3339, lastOK)
	if err != nil {
		return false
	}
	l := lt.In(ny)
	return t.Year() == l.Year() && t.YearDay() == l.YearDay()
}

// pacer: min 1s spacing and ≤10 requests per rolling minute per token.
type pacer struct {
	mu   sync.Mutex
	last map[string]time.Time
	hits map[string][]time.Time
}

func newPacer() *pacer {
	return &pacer{last: map[string]time.Time{}, hits: map[string][]time.Time{}}
}

func (p *pacer) wait(tok string) {
	for {
		p.mu.Lock()
		now := time.Now()
		sleep := time.Duration(0)
		if d := now.Sub(p.last[tok]); d < time.Second {
			sleep = time.Second - d
		}
		var live []time.Time
		for _, h := range p.hits[tok] {
			if now.Sub(h) < time.Minute {
				live = append(live, h)
			}
		}
		if len(live) >= 10 {
			sleep = time.Minute - now.Sub(live[0]) + time.Second
		}
		if sleep <= 0 {
			p.last[tok] = now
			p.hits[tok] = append(live, now)
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
		time.Sleep(sleep)
	}
}
