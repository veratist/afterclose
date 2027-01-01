package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxAsset = 300 << 20

// assetName is the release-asset convention the release workflow uploads.
func assetName(version, goos, goarch string) string {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("afterclose_%s_%s_%s.%s", version, goos, goarch, ext)
}

// downloadBinary fetches the release asset, checks SHA256SUMS, extracts
// the executable into dir and returns the temp path ready to swap in.
func downloadBinary(ctx context.Context, c *http.Client, rel *release, version, goos, goarch, dir string) (string, error) {
	name := assetName(version, goos, goarch)
	assetURL := rel.assetURL(name)
	if assetURL == "" {
		return "", fmt.Errorf("release %s has no %s asset", version, name)
	}
	sumURL := rel.assetURL("SHA256SUMS")
	if sumURL == "" {
		return "", errors.New("release has no SHA256SUMS asset")
	}
	want, err := fetchSum(ctx, c, sumURL, name)
	if err != nil {
		return "", err
	}
	dl, err := os.CreateTemp(dir, "afterclose-dl-*")
	if err != nil {
		return "", err
	}
	dlPath := dl.Name()
	defer os.Remove(dlPath)
	if err := fetchFile(ctx, c, assetURL, dl); err != nil {
		dl.Close()
		return "", err
	}
	if err := dl.Close(); err != nil {
		return "", err
	}
	if got, err := fileSHA256(dlPath); err != nil {
		return "", err
	} else if !strings.EqualFold(got, want) {
		return "", fmt.Errorf("checksum mismatch for %s", name)
	}
	return extractBinary(dlPath, name, goos, dir)
}

func fetchSum(ctx context.Context, c *http.Client, url, asset string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "afterclose-updater")
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SHA256SUMS: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if strings.TrimPrefix(f[len(f)-1], "*") == asset {
			return f[0], nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS has no entry for %s", asset)
}

func fetchFile(ctx context.Context, c *http.Client, url string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "afterclose-updater")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	_, err = io.Copy(w, io.LimitReader(resp.Body, maxAsset+1))
	return err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractBinary lifts the executable out of the archive into a temp file
// beside dir's target (same filesystem for an atomic rename).
func extractBinary(archive, name, goos, dir string) (string, error) {
	bin := "afterclose"
	if goos == "windows" {
		bin = "afterclose.exe"
	}
	out, err := os.CreateTemp(dir, "afterclose-new-*")
	if err != nil {
		return "", err
	}
	outPath := out.Name()
	fail := func(err error) (string, error) {
		out.Close()
		os.Remove(outPath)
		return "", err
	}
	if strings.HasSuffix(name, ".zip") {
		err = copyFromZip(archive, bin, out)
	} else {
		err = copyFromTarGz(archive, bin, out)
	}
	if err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(outPath)
		return "", err
	}
	if err := os.Chmod(outPath, 0o755); err != nil {
		os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

func copyFromTarGz(path, bin string, w io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("archive has no %s", bin)
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == bin {
			_, err = io.Copy(w, tr)
			return err
		}
	}
}

func copyFromZip(path, bin string, w io.Writer) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if filepath.Base(f.Name) != bin {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(w, rc)
		rc.Close()
		return err
	}
	return fmt.Errorf("archive has no %s", bin)
}

// swapExecutable replaces exe with newPath. Unix rename is atomic over a
// running binary; Windows renames the running exe aside first.
func swapExecutable(exe, newPath string) error {
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
		if err := os.Rename(newPath, exe); err != nil {
			os.Rename(old, exe)
			return err
		}
		return nil
	}
	return os.Rename(newPath, exe)
}

// cleanupOld removes the previous binary left beside exe on Windows.
func cleanupOld(exe string) {
	if runtime.GOOS == "windows" {
		os.Remove(exe + ".old")
	}
}
