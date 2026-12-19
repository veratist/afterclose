package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/heshiming/afterclose/store"
)

const maxUnzip = 256 << 20 // summed unzipped bytes per archive

// isZip reports an upload as a zip by name or magic bytes.
func isZip(name string, b []byte) bool {
	return strings.HasSuffix(strings.ToLower(name), ".zip") ||
		bytes.HasPrefix(b, []byte("PK\x03\x04"))
}

// unzip pulls statement files out of a zip archive. statementkit reads
// only CSV/XML, so a bundle must be unpacked before import. macOS junk
// (._*, __MACOSX/) and everything that is not .csv/.xml is skipped.
func unzip(name string, b []byte) ([]store.File, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	var out []store.File
	var total int64
	for _, e := range zr.File {
		base := path.Base(e.Name)
		ext := strings.ToLower(path.Ext(base))
		if e.FileInfo().IsDir() || (ext != ".csv" && ext != ".xml") ||
			strings.HasPrefix(base, "._") ||
			strings.HasPrefix(e.Name, "__MACOSX/") {
			continue
		}
		if e.UncompressedSize64 > maxImport {
			return nil, fmt.Errorf("file too large: %s", base)
		}
		rc, err := e.Open()
		if err != nil {
			return nil, err
		}
		// +1 read detects a header that lied about its size.
		data, err := io.ReadAll(io.LimitReader(rc, maxImport+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %v", base, err)
		}
		if int64(len(data)) > maxImport {
			return nil, fmt.Errorf("file too large: %s", base)
		}
		total += int64(len(data))
		if total > maxUnzip {
			return nil, fmt.Errorf("zip too large: %s", name)
		}
		out = append(out, store.File{Name: base, Data: data})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no CSV or XML statements", name)
	}
	return out, nil
}
