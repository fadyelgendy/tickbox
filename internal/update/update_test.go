package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.12.0", "0.11.0", true},
		{"v0.11.1", "0.11.0", true},
		{"1.0.0", "0.99.99", true},
		{"0.11.0", "0.11.0", false},
		{"0.10.9", "0.11.0", false},
		{"0.12.0", "dev", false},
		{"0.12.0", "0.11.1-next", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	cases := []struct {
		program      Program
		goos, goarch string
		want         string
	}{
		{Terminal, "linux", "amd64", "tickbox_Linux_x86_64.tar.gz"},
		{Terminal, "darwin", "arm64", "tickbox_Darwin_arm64.tar.gz"},
		{Terminal, "windows", "amd64", "tickbox_Windows_x86_64.zip"},
		{Desktop, "linux", "arm64", "tickbox-gui_Linux_arm64.tar.gz"},
		{Desktop, "darwin", "amd64", "tickbox-gui_macOS.zip"},
		{Desktop, "windows", "amd64", "tickbox-gui_Windows_x86_64.zip"},
	}
	for _, c := range cases {
		got, err := assetName(c.program, c.goos, c.goarch)
		if err != nil || got != c.want {
			t.Errorf("assetName(%v, %s, %s) = %q, %v; want %q", c.program, c.goos, c.goarch, got, err, c.want)
		}
	}
	if _, err := assetName(Terminal, "windows", "arm64"); err == nil {
		t.Error("windows/arm64 should have no release")
	}
}

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func TestExtract(t *testing.T) {
	archive := tarGz(t, map[string]string{"LICENSE": "mit", "tickbox": "new binary"})
	got, err := extract(archive, "tickbox_Linux_x86_64.tar.gz", "tickbox")
	if err != nil || string(got) != "new binary" {
		t.Fatalf("extract tar.gz = %q, %v", got, err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("tickbox.app/Contents/MacOS/tickbox-gui")
	_, _ = w.Write([]byte("mac app"))
	_ = zw.Close()
	got, err = extract(buf.Bytes(), "tickbox-gui_macOS.zip", binaryPath(Desktop, "darwin"))
	if err != nil || string(got) != "mac app" {
		t.Fatalf("extract zip = %q, %v", got, err)
	}
	if _, err := extract(archive, "x.tar.gz", "missing"); err == nil {
		t.Fatal("missing member should fail")
	}
}

func TestLatestAndReplace(t *testing.T) {
	archive := tarGz(t, map[string]string{"tickbox": "v2"})
	sum := sha256.Sum256(archive)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name":"v9.0.0","html_url":"https://example/r","body":"notes",
				"assets":[{"name":"checksums.txt","browser_download_url":"%[1]s/sums"},
				{"name":"tickbox_Linux_x86_64.tar.gz","browser_download_url":"%[1]s/a"}]}`, server.URL)
		case "/sums":
			_, _ = fmt.Fprintf(w, "%s  tickbox_Linux_x86_64.tar.gz\n", hex.EncodeToString(sum[:]))
		case "/a":
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	apiBase = server.URL
	defer func() { apiBase = "https://api.github.com" }()

	release, err := Latest(context.Background())
	if err != nil || release.Version != "9.0.0" || release.Notes != "notes" {
		t.Fatalf("Latest = %+v, %v", release, err)
	}
	sums, err := download(context.Background(), release.assets["checksums.txt"], 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if checksumFor(sums, "tickbox_Linux_x86_64.tar.gz") != hex.EncodeToString(sum[:]) {
		t.Fatal("checksum not found")
	}

	exe := filepath.Join(t.TempDir(), "tickbox")
	if err := os.WriteFile(exe, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replace(exe, []byte("v2")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(exe)
	info, _ := os.Stat(exe)
	if string(data) != "v2" || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("replaced file = %q mode %v", data, info.Mode())
	}
}

func TestDisabledAndSkip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if !Disabled("dev") {
		t.Error("dev builds should not check")
	}
	if Disabled("0.11.0") {
		t.Error("releases should check")
	}
	t.Setenv("TICKBOX_UPDATES", "off")
	if !Disabled("0.11.0") {
		t.Error("TICKBOX_UPDATES=off should disable")
	}
	if err := Skip("1.2.3"); err != nil {
		t.Fatal(err)
	}
	if Skipped() != "1.2.3" {
		t.Errorf("Skipped = %q", Skipped())
	}
}

func TestManagedHint(t *testing.T) {
	if managedHint("/opt/homebrew/Caskroom/tickbox/0.11.0/tickbox") == "" {
		t.Error("brew installs should be managed")
	}
	if managedHint("/home/me/.local/bin/tickbox") != "" {
		t.Error("user installs should update in place")
	}
}
