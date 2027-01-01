package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/veratist/afterclose/store"
)

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(New(st, nil))
	t.Cleanup(srv.Close)
	return srv
}

func postImport(t *testing.T, srv *httptest.Server, files ...string) int {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, f := range files {
		part, err := mw.CreateFormFile("files[]", filepath.Base(f))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(b)
	}
	mw.Close()
	resp, err := srv.Client().Post(srv.URL+"/api/import",
		mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "testdata", name)
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func get(t *testing.T, url string, out any) int {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	} else {
		io.Copy(io.Discard, resp.Body)
	}
	return resp.StatusCode
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func del(srv *httptest.Server, id int64) error {
	req, _ := http.NewRequest("DELETE",
		srv.URL+"/api/jobs/"+itoa(id), nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return &statusError{resp.StatusCode}
	}
	return nil
}

type statusError struct{ code int }

func (e *statusError) Error() string { return "status " + itoa(int64(e.code)) }

func TestAPIFlow(t *testing.T) {
	srv := newTest(t)
	if c := postImport(t, srv, fixture(t, "U63921102_20220803.csv"),
		fixture(t, "U63921102_20220804.csv")); c != 200 {
		t.Fatalf("import status %d", c)
	}
	var acc struct {
		Accounts []string `json:"accounts"`
	}
	if get(t, srv.URL+"/api/accounts", &acc) != 200 ||
		len(acc.Accounts) != 2 { // statement account + its parsed member
		t.Fatalf("accounts %+v", acc)
	}
	var jl struct {
		Jobs []store.Job `json:"jobs"`
	}
	get(t, srv.URL+"/api/accounts/"+acc.Accounts[0]+"/jobs", &jl)
	if len(jl.Jobs) != 1 || jl.Jobs[0].Status != "done" {
		t.Fatalf("jobs %+v", jl)
	}
	id := jl.Jobs[0].ID
	var job struct {
		Files []store.FileMeta `json:"files"`
	}
	if get(t, srv.URL+"/api/jobs/"+itoa(id), &job) != 200 || len(job.Files) != 2 {
		t.Fatalf("job %+v", job)
	}
	if get(t, srv.URL+"/api/jobs/"+itoa(id)+"/report/quality", nil) != 200 {
		t.Fatal("report fetch")
	}
	if get(t, srv.URL+"/api/jobs/"+itoa(id)+"/report/nope", nil) != 404 {
		t.Fatal("want 404")
	}
	var view map[string]json.RawMessage
	if get(t, srv.URL+"/api/jobs/"+itoa(id)+"/view", &view) != 200 ||
		len(view) == 0 {
		t.Fatal("view")
	}
	// numeric literal survived: view is not lossy floats only
	if err := del(srv, id); err != nil {
		t.Fatal(err)
	}
	if get(t, srv.URL+"/api/jobs/"+itoa(id), nil) != 404 {
		t.Fatal("job survived delete")
	}
}

func TestImportRejectsGarbage(t *testing.T) {
	srv := newTest(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("files[]", "junk.csv")
	part.Write([]byte("not a statement"))
	mw.Close()
	resp, _ := srv.Client().Post(srv.URL+"/api/import",
		mw.FormDataContentType(), &body)
	if resp.StatusCode != 422 && resp.StatusCode != 400 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

// importJobs posts a drop with an optional account mode and returns
// the reply jobs.
func importJobs(t *testing.T, srv *httptest.Server, account string, files ...string) []store.Job {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, f := range files {
		part, err := mw.CreateFormFile("files[]", filepath.Base(f))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(b)
	}
	if account != "" {
		mw.WriteField("account", account)
	}
	mw.Close()
	resp, err := srv.Client().Post(srv.URL+"/api/import",
		mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("import status %d", resp.StatusCode)
	}
	var out struct {
		Jobs []store.Job `json:"jobs"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	return out.Jobs
}

// Flex XML rides the same POST; consolidated mode is the puller's path.
func TestImportFlexXML(t *testing.T) {
	srv := newTest(t)
	jobs := importJobs(t, srv, "all", fixture(t, "flex_sample.xml"))
	if len(jobs) != 1 || jobs[0].Status != "done" ||
		jobs[0].AccountID != "all" {
		t.Fatalf("flex jobs %+v", jobs)
	}
	if get(t, srv.URL+"/api/jobs/"+itoa(jobs[0].ID)+"/report/trades",
		nil) != 200 {
		t.Fatal("trades report missing")
	}
}

func TestImportPerAccountAndConsolidated(t *testing.T) {
	srv := newTest(t)
	f1 := fixture(t, "U63921102_20220803.csv")
	f2 := fixture(t, "U88611452_20220101_20221016.csv")
	jobs := importJobs(t, srv, "", f1, f2)
	if len(jobs) != 2 {
		t.Fatalf("want one job per account, got %+v", jobs)
	}
	got := map[string]bool{jobs[0].AccountID: true, jobs[1].AccountID: true}
	if !got["U63921102"] || !got["U88611452"] {
		t.Fatalf("accounts %v", got)
	}
	jobs = importJobs(t, srv, "all", f1, f2)
	if len(jobs) != 1 || jobs[0].AccountID != "all" {
		t.Fatalf("consolidated %+v", jobs)
	}
	var acc struct {
		Accounts []string `json:"accounts"`
	}
	get(t, srv.URL+"/api/accounts", &acc)
	for _, a := range acc.Accounts {
		if a == "all" {
			t.Fatal("'all' must not enter /api/accounts")
		}
	}
	var cov struct {
		Files    int    `json:"files"`
		Accounts int    `json:"accounts"`
		Through  string `json:"through"`
	}
	if get(t, srv.URL+"/api/coverage", &cov) != 200 || cov.Files != 4 ||
		cov.Accounts != 4 || cov.Through == "" { // two statements, each
		// declaring its account plus one parsed member
		t.Fatalf("coverage %+v", cov)
	}
}

func TestReportTargetsFilter(t *testing.T) {
	srv := newTest(t)
	importJobs(t, srv, "", fixture(t, "U63921102_20220803.csv"))
	var rep struct {
		Targets map[string]json.RawMessage `json:"targets"`
		Sources map[string]json.RawMessage `json:"sources"`
	}
	url := srv.URL + "/api/accounts/U63921102/report?full=1&targets=symbol-pnl"
	if get(t, url, &rep) != 200 {
		t.Fatal("filtered report fetch")
	}
	if len(rep.Targets) != 1 || len(rep.Sources) != 1 ||
		rep.Targets["symbol-pnl"] == nil {
		t.Fatalf("targets %v sources %v", rep.Targets, rep.Sources)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	srv := newTest(t)
	get := func() string {
		t.Helper()
		res, err := http.Get(srv.URL + "/api/settings")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m["consolidated"]
	}
	if v := get(); v != "" {
		t.Fatalf("initial consolidated %q", v)
	}
	post := func(body string) int {
		t.Helper()
		res, err := http.Post(srv.URL+"/api/settings", "application/json",
			strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if c := post(`{"consolidated":"MASTER001"}`); c != 200 {
		t.Fatalf("set consolidated: %d", c)
	}
	if v := get(); v != "MASTER001" {
		t.Errorf("stored consolidated %q", v)
	}
	if c := post(`{"consolidated":"0 bad id"}`); c != 400 {
		t.Errorf("bad id status %d, want 400", c)
	}
	if v := get(); v != "MASTER001" {
		t.Errorf("value changed by rejected post: %q", v)
	}
	if c := post(`{"consolidated":""}`); c != 200 {
		t.Fatalf("clear consolidated: %d", c)
	}
	if v := get(); v != "" {
		t.Errorf("cleared consolidated %q", v)
	}
}

func TestBackfillStatusAPI(t *testing.T) {
	srv := newTest(t)
	var st struct {
		Running bool
		Total   int
		Version string
	}
	if c := get(t, srv.URL+"/api/backfill", &st); c != 200 {
		t.Fatalf("status %d", c)
	}
	if st.Running || st.Total != 0 || st.Version == "" {
		t.Errorf("idle status %+v", st)
	}
}
