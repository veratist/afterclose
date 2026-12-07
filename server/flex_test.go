package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func flexSend(t *testing.T, srv *httptest.Server, method, path,
	body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, b.String()
}

func TestFlexAPI(t *testing.T) {
	srv := newTest(t)
	const tok = "supersecret99"
	code, body := flexSend(t, srv, "POST", "/api/flex",
		`{"token":"`+tok+`","query_id":"12345"}`)
	if code != 201 || !strings.Contains(body, "••••et99") {
		t.Fatalf("add %d %s", code, body)
	}
	if strings.Contains(body, tok) {
		t.Error("raw token leaked in POST reply")
	}
	code, body = flexSend(t, srv, "GET", "/api/flex", "")
	if code != 200 || strings.Contains(body, tok) ||
		!strings.Contains(body, `"query_id":"12345"`) {
		t.Fatalf("list %d %s", code, body)
	}
	id := int64(1) // first insert in a fresh DB
	if code, body = flexSend(t, srv, "POST", "/api/flex",
		`{"token":"x","query_id":"abc"}`); code != 400 ||
		!strings.Contains(body, "digits") {
		t.Fatalf("bad query %d %s", code, body)
	}
	if code, _ = flexSend(t, srv, "PATCH", "/api/flex/99",
		`{"enabled":false}`); code != 404 {
		t.Fatalf("patch missing %d", code)
	}
	if code, body = flexSend(t, srv, "POST",
		"/api/flex/"+itoa(id)+"/pull", ""); code != 200 ||
		!strings.Contains(body, "queued") {
		t.Fatalf("pull %d %s", code, body)
	}
	if code, body = flexSend(t, srv, "GET", "/api/flex", ""); code != 200 ||
		!strings.Contains(body, `"last_status":"queued"`) {
		t.Fatalf("queued status not visible %d %s", code, body)
	}
	if code, _ = flexSend(t, srv, "DELETE", "/api/flex/"+itoa(id), ""); code != 200 {
		t.Fatalf("delete %d", code)
	}
	if code, _ = flexSend(t, srv, "DELETE", "/api/flex/"+itoa(id), ""); code != 404 {
		t.Fatalf("re-delete %d", code)
	}
}
