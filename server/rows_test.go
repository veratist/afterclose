package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRowsEndpoint(t *testing.T) {
	srv := newTest(t)
	jobs := importJobs(t, srv, "", fixture(t, "U88611452_20220101_20221016.csv"))
	id := jobs[0].ID
	base := srv.URL + "/api/accounts/U88611452/rows/"

	code, body := getCode(t, base+"symbol-pnl?limit=250")
	if code != 200 {
		t.Fatalf("code %d %.100s", code, body)
	}
	var v struct {
		Symbols []json.RawMessage `json:"symbols"`
		Total   int               `json:"total"`
		Matched int               `json:"matched"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	if v.Total == 0 || v.Matched != v.Total || len(v.Symbols) != v.Total {
		t.Fatalf("total %d matched %d len %d", v.Total, v.Matched, len(v.Symbols))
	}

	// raw wire bytes: a stored numeric literal survives verbatim.
	if !strings.Contains(body, "20642133.8409") {
		t.Error("realized literal not byte-verbatim in rows reply")
	}

	// paging composes to the same first row as the unpaginated read.
	code2, body2 := getCode(t, base+"symbol-pnl?offset=1&limit=1")
	if code2 != 200 || !strings.Contains(body2, string(v.Symbols[1][:min(40, len(v.Symbols[1]))])) {
		t.Errorf("offset page %.120s", body2)
	}

	// filter on a symbol prefix
	sym := struct {
		Symbol string `json:"symbol"`
	}{}
	json.Unmarshal(v.Symbols[0], &sym)
	code3, body3 := getCode(t, base+"symbol-pnl?qcol=symbol&q="+
		strings.Split(sym.Symbol, " ")[0])
	if code3 != 200 {
		t.Fatalf("filter code %d", code3)
	}
	var fv struct{ Matched, Total int }
	json.Unmarshal([]byte(body3), &fv)
	if fv.Matched < 1 || fv.Matched > fv.Total || fv.Total != v.Total {
		t.Errorf("filter total %d matched %d", fv.Total, fv.Matched)
	}

	for _, bad := range []struct {
		url  string
		code int
	}{
		{base + "twr", 404},
		{base + "symbol-pnl?dir=sideways", 400},
		{base + "symbol-pnl?q=abc", 400},
		{base + "symbol-pnl?limit=x", 400},
		{srv.URL + "/api/jobs/nope/rows/symbol-pnl", 400},
	} {
		if c, b := getCode(t, bad.url); c != bad.code || !strings.Contains(b, `"err"`) {
			t.Errorf("%s -> %d %.60s", bad.url, c, b)
		}
	}

	// job surface serves the same window
	code4, body4 := getCode(t, srv.URL+"/api/jobs/"+itoa(id)+"/rows/symbol-pnl?limit=1")
	if code4 != 200 || !strings.Contains(body4, `"total"`) {
		t.Errorf("job surface %d %.80s", code4, body4)
	}
}

func getCode(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}
