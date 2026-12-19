package pull

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/heshiming/afterclose/store"
)

// fixed clock: a Monday noon ET — weekday-stable for alreadyPulled.
var clock = time.Date(2026, 12, 7, 17, 0, 0, 0, time.UTC)

func ago(d time.Duration) string {
	return clock.Add(-d).UTC().Format(time.RFC3339)
}

type fakeIB struct {
	mu          sync.Mutex
	nSend, nGet int
	times       []time.Time
	sendBodies  []string // consumed in order, empty body when exhausted
	getBodies   []string
}

func (f *fakeIB) srv(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.times = append(f.times, time.Now())
			n, bodies := &f.nGet, &f.getBodies
			if strings.HasSuffix(r.URL.Path, "/SendRequest") {
				n, bodies = &f.nSend, &f.sendBodies
			}
			*n++
			if len(*bodies) > 0 {
				w.Write([]byte((*bodies)[0]))
				*bodies = (*bodies)[1:]
			}
		}))
}

func (f *fakeIB) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nSend, f.nGet
}

type env struct {
	t     *testing.T
	st    *store.Store
	e     *Engine
	f     *fakeIB
	db    string
	spool string
	srv   *httptest.Server
}

func harness(t *testing.T, f *fakeIB) *env {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "t.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ev := &env{t: t, st: st, f: f, db: db,
		spool: filepath.Join(dir, "flex"), srv: f.srv(t)}
	ev.e = ev.engine()
	return ev
}

// engine builds an engine over the env's store with fixed clock and base;
// a fresh call after a store reopen proves resume.
func (ev *env) engine() *Engine {
	e := New(ev.st, ev.spool)
	e.base = ev.srv.URL + "/"
	e.now = func() time.Time { return clock }
	return e
}

func (ev *env) cfg() int64 {
	ev.t.Helper()
	c, err := ev.st.AddFlex("tk1234", "777")
	if err != nil {
		ev.t.Fatal(err)
	}
	return c.ID
}

func (ev *env) status() store.FlexConfig {
	ev.t.Helper()
	rs, err := ev.st.ListFlex()
	if err != nil || len(rs) == 0 {
		ev.t.Fatalf("list %+v err %v", rs, err)
	}
	return rs[0]
}

func (ev *env) ledger(id int64) string {
	ev.t.Helper()
	os, err := ev.st.FlexLedgerOutcomes(id)
	if err != nil {
		ev.t.Fatal(err)
	}
	return strings.Join(os, ",")
}

func flexFixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "flex_sample.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const refOK = `<FlexStatementResponse><Status>Success</Status>` +
	`<ReferenceCode>REF1</ReferenceCode></FlexStatementResponse>`

func fail(code, msg string) string {
	return `<FlexStatementResponse><Status>Fail</Status><ErrorCode>` +
		code + `</ErrorCode><ErrorMessage>` + msg +
		`</ErrorMessage></FlexStatementResponse>`
}

func TestHappyTwoStepPull(t *testing.T) {
	fix := flexFixture(t)
	f := &fakeIB{sendBodies: []string{refOK},
		getBodies: []string{fail("1019", "in progress"), fix}}
	ev := harness(t, f)
	id := ev.cfg()
	ev.e.Tick()
	if s := ev.status(); s.LastStatus != "sent" {
		t.Fatalf("after send %+v", s)
	}
	ev.e.Tick()
	if s := ev.status(); s.LastStatus != "generating" {
		t.Fatalf("after 1019 %+v", s)
	}
	ev.e.Tick()
	s := ev.status()
	if s.LastStatus != "ok" || s.LastOKAt == "" || s.LastError != "" {
		t.Fatalf("after success %+v", s)
	}
	jobs, _ := ev.st.Jobs("")
	if len(jobs) != 1 || jobs[0].Status != "done" ||
		jobs[0].AccountID != "all" {
		t.Fatalf("jobs %+v", jobs)
	}
	tr, _ := ev.st.Report(jobs[0].ID, "trades")
	if !strings.Contains(string(tr), `"blocks":1`) {
		t.Errorf("trades %s", tr)
	}
	if fs, _ := os.ReadDir(filepath.Join(ev.spool, "1")); len(fs) != 0 {
		t.Errorf("spool survived import: %v", fs)
	}
	if n, _ := f.counts(); n != 1 {
		t.Errorf("sends %d", n)
	}
	// content-blind: the fixture account id lives only in the report;
	// pull state carries no hint of report content.
	if strings.Contains(s.LastStatus+"|"+s.LastError, "AAA0000001") {
		t.Error("account id leaked into pull state")
	}
	if l := ev.ledger(id); l != "sent,ok" {
		t.Errorf("ledger %s", l)
	}
}

func TestResumeAfterReopen(t *testing.T) {
	fix := flexFixture(t)
	f := &fakeIB{sendBodies: []string{refOK}, getBodies: []string{fix}}
	ev := harness(t, f)
	ev.cfg()
	ev.e.Tick()
	if s := ev.status(); s.LastStatus != "sent" {
		t.Fatal("send")
	}
	// process restart: close the store, reopen the same file, rebuild
	// the engine — it must resume polling the stored reference.
	ev.st.Close()
	st2, err := store.Open(ev.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st2.Close() })
	ev.st = st2
	ev.e = ev.engine()
	ev.e.Tick() // resumes polling, must not re-SendRequest
	jobs, _ := st2.Jobs("")
	if len(jobs) != 1 || jobs[0].Status != "done" {
		t.Fatalf("jobs after resume %+v", jobs)
	}
	if n, _ := f.counts(); n != 1 {
		t.Errorf("reopened engine re-sent: %d", n)
	}
}

func TestTokenExpired(t *testing.T) {
	f := &fakeIB{sendBodies: []string{fail("1012", "Token has expired.")}}
	ev := harness(t, f)
	ev.cfg()
	ev.e.Tick()
	s := ev.status()
	if s.LastStatus != "err" ||
		!strings.Contains(s.LastError, "Client Portal") {
		t.Fatalf("expired %+v", s)
	}
	if !s.Enabled {
		t.Error("setup must stay enabled for retry")
	}
}

func TestAlreadySameDay(t *testing.T) {
	f := &fakeIB{sendBodies: []string{refOK}}
	ev := harness(t, f)
	id := ev.cfg()
	if err := ev.st.SetFlex(id, map[string]any{
		"last_ok_at":      ago(2 * time.Hour),
		"last_attempt_at": ago(2 * time.Hour), "last_status": "ok"}); err != nil {
		t.Fatal(err)
	}
	ev.e.Tick() // hourly due, but today's report is on hand
	if n, g := f.counts(); n+g != 0 {
		t.Errorf("must not request, got %d/%d", n, g)
	}
	if l := ev.ledger(id); l != "already" {
		t.Errorf("ledger %s", l)
	}
}

func TestStuckReference(t *testing.T) {
	f := &fakeIB{getBodies: []string{fail("1019", "in progress")}}
	ev := harness(t, f)
	id := ev.cfg()
	if err := ev.st.SetFlex(id, map[string]any{"ref_code": "REF1",
		"ref_since":   ago(2 * time.Hour),
		"last_status": "generating"}); err != nil {
		t.Fatal(err)
	}
	ev.e.Tick()
	s := ev.status()
	if s.LastStatus != "stuck" || !strings.Contains(s.LastError, "re-save") {
		t.Fatalf("stuck %+v", s)
	}
	auths, _ := ev.st.FlexAuths()
	if auths[0].RefCode != "" {
		t.Error("stuck must clear the dead reference")
	}
	if _, g := f.counts(); g != 0 {
		t.Errorf("stuck path polls nothing after marking, gets=%d", g)
	}
}

func TestSpoolDedupAndRetry(t *testing.T) {
	fix := flexFixture(t)
	f := &fakeIB{}
	ev := harness(t, f)
	id := ev.cfg()
	dir := filepath.Join(ev.spool, "1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name),
			[]byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// staged file imports with zero HTTP requests
	write("flex_20261207-100000.xml", fix)
	ev.e.Tick()
	jobs, _ := ev.st.Jobs("")
	if len(jobs) != 1 || jobs[0].Status != "done" {
		t.Fatalf("staged import %+v", jobs)
	}
	if n, g := f.counts(); n+g != 0 {
		t.Errorf("staged import must not hit IB: %d/%d", n, g)
	}
	// same bytes staged again -> skip_dup, no second job, file consumed
	write("flex_20261207-110000.xml", fix)
	ev.e.Tick()
	if jobs, _ := ev.st.Jobs(""); len(jobs) != 1 {
		t.Fatalf("dedup failed: %+v", jobs)
	}
	if fs, _ := os.ReadDir(dir); len(fs) != 0 {
		t.Errorf("skip_dup must consume the spool file: %v", fs)
	}
	// unparseable staged file: honest fail, file kept for retry
	write("flex_20261207-120000.xml", "junk, not xml")
	ev.e.Tick()
	if s := ev.status(); s.LastStatus != "err" ||
		!strings.Contains(s.LastError, "import:") {
		t.Fatalf("bad staged %+v", s)
	}
	if fs, _ := os.ReadDir(dir); len(fs) != 1 {
		t.Errorf("failed import keeps the spool file: %v", fs)
	}
	ev.e.Tick() // retry from spool, still no IB traffic
	if n, g := f.counts(); n+g != 0 {
		t.Errorf("retry must not hit IB: %d/%d", n, g)
	}
	if l := ev.ledger(id); !strings.Contains(l, "fail") {
		t.Errorf("ledger %s", l)
	}
}

func TestPacingPerToken(t *testing.T) {
	f := &fakeIB{} // empty bodies -> "IB error" path, harmless
	ev := harness(t, f)
	for i := 0; i < 6; i++ {
		if _, err := ev.st.AddFlex("onetoken", "777"); err != nil {
			t.Fatal(err)
		}
	}
	ev.e.Tick()
	f.mu.Lock()
	times := f.times
	f.mu.Unlock()
	if len(times) != 6 {
		t.Fatalf("requests %d, want 6", len(times))
	}
	for i := 1; i < len(times); i++ {
		if d := times[i].Sub(times[i-1]); d < 950*time.Millisecond {
			t.Fatalf("spacing %v < 1s", d)
		}
	}
}
