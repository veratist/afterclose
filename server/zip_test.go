package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"os"
	"testing"
)

// zipBytes builds a zip; entry data is the literal text unless it names a
// file in fixtureDir, which is inlined.
func zipBytes(t *testing.T, entries [][2]string, fixtureDir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		data := []byte(e[1])
		if st, err := os.Stat(fixtureDir + "/" + e[1]); e[1] != "" &&
			err == nil && !st.IsDir() {
			data, err = os.ReadFile(fixtureDir + "/" + e[1])
			if err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const fixtures = "../testdata"

func TestUnzipKeepsStatementsSkipsJunk(t *testing.T) {
	b := zipBytes(t, [][2]string{
		{"statements/", ""},
		{"statements/readme.txt", "hi"},
		{"__MACOSX/._U63921102_20220803.csv", "junk"},
		{"._U63921102_20220803.csv", "junk"},
		{"statements/U63921102_20220803.csv", "U63921102_20220803.csv"},
		{"flex_sample.xml", "flex_sample.xml"},
	}, fixtures)
	fs, err := unzip("bundle.zip", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Name != "U63921102_20220803.csv" || fs[1].Name != "flex_sample.xml" {
		var names []string
		for _, f := range fs {
			names = append(names, f.Name)
		}
		t.Fatalf("names %v", names)
	}
	want, _ := os.ReadFile(fixtures + "/U63921102_20220803.csv")
	if !bytes.Equal(fs[0].Data, want) {
		t.Fatal("entry bytes lost")
	}
}

func TestUnzipNoStatements(t *testing.T) {
	b := zipBytes(t, [][2]string{{"readme.txt", "hi"}}, fixtures)
	if _, err := unzip("bundle.zip", b); err == nil {
		t.Fatal("want error for CSV-less zip")
	}
}

type jobsReply struct {
	Jobs []struct {
		AccountID string `json:"account_id"`
		Status    string `json:"status"`
		FileCount int    `json:"file_count"`
	} `json:"jobs"`
}

func TestImportZip(t *testing.T) {
	srv := newTest(t)
	b := zipBytes(t, [][2]string{
		{"notes.txt", "junk"},
		{"4N_U63921102_A.csv", "U63921102_20220803.csv"},
		{"4N_U63921102_B.csv", "U63921102_20220804.csv"},
		{"4N_U88611452_A.csv", "U88611452_20220101_20221016.csv"},
	}, fixtures)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("files[]", "bundle.zip")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(b)
	mw.Close()
	resp, err := srv.Client().Post(srv.URL+"/api/import", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		txt, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d: %s", resp.StatusCode, txt)
	}
	var jr jobsReply
	if err := json.NewDecoder(resp.Body).Decode(&jr); err != nil {
		t.Fatal(err)
	}
	// two accounts -> two jobs; the account's two period files share one job
	if len(jr.Jobs) != 2 {
		t.Fatalf("jobs %+v", jr.Jobs)
	}
	want := map[string]int{"U63921102": 2, "U88611452": 1}
	for _, j := range jr.Jobs {
		if j.Status != "done" || j.FileCount != want[j.AccountID] {
			t.Fatalf("job %+v", j)
		}
	}
}
