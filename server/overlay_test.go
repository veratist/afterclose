package server

import (
	"bytes"
	"encoding/json"
	"regexp"
	"testing"
)

// Endpoint-level exact-decimal proof: a number literal taken from the
// job's stored report endpoint appears byte-equal inside the account's
// overlay report, and sources name the contributing jobs.
func TestAccountReportEndpoint(t *testing.T) {
	srv := newTest(t)
	if code := postImport(t, srv, fixture(t, "U63921102_202208_202208.csv")); code != 200 {
		t.Fatalf("import %d", code)
	}
	if code := postImport(t, srv, fixture(t, "pa_full_m1.csv")); code != 200 {
		t.Fatalf("import %d", code)
	}
	var jr struct {
		Jobs []struct {
			ID        int64    `json:"id"`
			AccountID string   `json:"account_id"`
			Accounts  []string `json:"accounts"`
		} `json:"jobs"`
	}
	if code := get(t, srv.URL+"/api/jobs", &jr); code != 200 || len(jr.Jobs) != 2 {
		t.Fatalf("jobs %d %+v", code, jr.Jobs)
	}
	act, pa := jr.Jobs[0], jr.Jobs[1] // import order is id order
	if act.ID > pa.ID {
		act, pa = pa, act
	}
	if act.AccountID == pa.AccountID {
		t.Fatalf("expected distinct spaces, got %q twice", act.AccountID)
	}

	literal := regexp.MustCompile(`"closing_nav":-?[0-9.]+`).
		Find(getBody(t, srv, "/api/jobs/"+itoa(act.ID)+"/report/nav-series"))
	if literal == nil {
		t.Fatal("activity job nav-series has no closing_nav literal")
	}
	body := getBody(t, srv, "/api/accounts/"+act.AccountID+"/report")
	if !bytes.Contains(body, literal) {
		t.Errorf("report literal %s not byte-equal in overlay response", literal)
	}
	var ov struct {
		Account string            `json:"account"`
		Targets map[string]any    `json:"targets"`
		Sources map[string]struct {
			Job    int64    `json:"job"`
			Kind   string   `json:"kind"`
			Window []string `json:"window"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(body, &ov); err != nil {
		t.Fatalf("overlay body: %v", err)
	}
	if ov.Account != act.AccountID {
		t.Errorf("account %q", ov.Account)
	}
	if ov.Sources["attribution"].Job != act.ID {
		t.Errorf("attribution source %+v, want the activity job %d",
			ov.Sources["attribution"], act.ID)
	}
	if len(ov.Sources["attribution"].Window) != 2 ||
		ov.Sources["attribution"].Window[0] == "" {
		t.Errorf("attribution window %+v, want dated bounds", ov.Sources["attribution"])
	}
	if ov.Sources["attribution"].Kind != "upload" {
		t.Errorf("attribution kind %q", ov.Sources["attribution"].Kind)
	}
	// The PA job's space proves the perf-summary source is its own.
	paBody := getBody(t, srv, "/api/accounts/"+pa.AccountID+"/report")
	if err := json.Unmarshal(paBody, &ov); err != nil {
		t.Fatal(err)
	}
	if ov.Sources["perf-summary"].Job != pa.ID {
		t.Errorf("perf-summary source %+v, want the PA job %d",
			ov.Sources["perf-summary"], pa.ID)
	}
	if !json.Valid([]byte(mustTarget(t, ov.Targets["perf-summary"]))) {
		t.Error("perf-summary target not JSON")
	}
}

func mustTarget(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
