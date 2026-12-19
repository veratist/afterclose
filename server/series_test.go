package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/heshiming/afterclose/store"
)

func postAcct(t *testing.T, srv *httptest.Server, account string, files ...string) int {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, f := range files {
		p, err := mw.CreateFormFile("files[]", filepath.Base(f))
		if err != nil {
			t.Fatal(err)
		}
		b, err := readFile(f)
		if err != nil {
			t.Fatal(err)
		}
		p.Write(b)
	}
	mw.WriteField("account", account)
	mw.Close()
	resp, err := srv.Client().Post(srv.URL+"/api/import", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func getSeries(t *testing.T, srv *httptest.Server, url string) (
	int, string, []struct {
		Frequency  string `json:"frequency"`
		PeriodFrom string `json:"period_from"`
		Rec        string `json:"rec"`
	}) {
	t.Helper()
	resp, err := srv.Client().Get(srv.URL + url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		AccountUsed string `json:"account_used"`
		Points      []struct {
			Frequency  string `json:"frequency"`
			PeriodFrom string `json:"period_from"`
			Rec        string `json:"rec"`
		} `json:"points"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.AccountUsed, out.Points
}

func TestSeriesEndpoint(t *testing.T) {
	st, srv := openSrv(t)
	defer st.Close()
	csv := fixture(t, "U88611452_20220101_20221016.csv")
	xml := fixture(t, "flex_sample.xml")
	if c := postAcct(t, srv, "all", csv); c != 200 {
		t.Fatalf("import all %d", c)
	}
	code, used, pts := getSeries(t, srv, "/api/series/nav-series")
	if code != 200 || used != "all" || len(pts) != 1 ||
		pts[0].Frequency != "irregular" {
		t.Fatalf("nav %d %s %+v", code, used, pts)
	}
	// Decimal-identity: the series endpoint compacts the record (json
	// encoder strips the report's pretty whitespace, never digits), so
	// pin the numeric literal the report itself carries.
	report := getBody(t, srv, "/api/jobs/1/report/nav-series")
	m := regexp.MustCompile(`"closing_nav": *([0-9.]+)`).FindSubmatch(report)
	if m == nil || !strings.Contains(pts[0].Rec, string(m[1])) {
		t.Errorf("nav literal lost: report %s rec %s", m, pts[0].Rec)
	}
	// Re-import: newest job wins per period, no double points.
	postAcct(t, srv, "all", csv)
	_, _, pts2 := getSeries(t, srv, "/api/series/nav-series")
	if len(pts2) != 1 {
		t.Errorf("reimport doubled points: %d", len(pts2))
	}
	// Flex pull adds its dated income year (the csv fixture carries two
	// years — 2017 and 2018 — since the v0.7.x dev-train adoption).
	postAcct(t, srv, "all", xml)
	_, _, inc := getSeries(t, srv, "/api/series/income")
	if len(inc) != 3 {
		t.Errorf("income points %d, want 2017+2018+flex year", len(inc))
	}
	// The account's own space wins for its charts: job 4's auto-detected
	// U88611452 rows are used, never the consolidated 'all'.
	postAcct(t, srv, "", csv) // auto-detects U88611452
	_, used, pts = getSeries(t, srv, "/api/series/nav-series?account=U88611452")
	if used != "U88611452" || len(pts) != 1 {
		t.Errorf("account space %s %+v", used, pts)
	}
	// The flex pull's stamped rows now OWN the member space: AAA0000001
	// resolves to its routed income row even though it never imported a
	// file itself (P2 law), instead of hiding behind the 'all' fallback.
	_, usedA, incA := getSeries(t, srv, "/api/series/income?account=AAA0000001")
	if usedA != "AAA0000001" || len(incA) != 1 {
		t.Errorf("routed member read %s %+v", usedA, incA)
	}
	// Drop every job whose book stamped U88611452: the 'all' imports'
	// stamped rows were routed into the member's own space (P2 law), so
	// only after all of them are gone does the account fall back to the
	// consolidated space.
	for _, id := range []int64{4, 1, 2} {
		if err := st.DeleteJob(id); err != nil {
			t.Fatal(err)
		}
	}
	_, used, _ = getSeries(t, srv, "/api/series/nav-series?account=U88611452")
	if used != "all" {
		t.Errorf("fallback account_used %s, want 'all'", used)
	}
	// Unknown target: 400; empty result: 200 with [].
	if c, _, _ := getSeries(t, srv, "/api/series/nope"); c != 400 {
		t.Errorf("unknown target %d", c)
	}
	if c, _, p := getSeries(t, srv, "/api/series/weights"); c != 200 || len(p) != 0 {
		t.Errorf("empty %d %+v", c, p)
	}
}

// openSrv is newTest with the store handle kept (for DeleteJob).
func openSrv(t *testing.T) (*store.Store, *httptest.Server) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st))
	t.Cleanup(srv.Close)
	return st, srv
}

func readFile(p string) ([]byte, error) { return os.ReadFile(p) }

func getBody(t *testing.T, srv *httptest.Server, url string) []byte {
	t.Helper()
	resp, err := srv.Client().Get(srv.URL + url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
