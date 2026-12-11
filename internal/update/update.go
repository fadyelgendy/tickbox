// Package update finds newer tickbox releases on GitHub and installs them
// in place of the running program, for both the terminal program and the
// desktop app.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Repo is the GitHub repository releases are published to.
const Repo = "fadyelgendy/tickbox"

// apiBase is GitHub's API; tests point it at a local server.
var apiBase = "https://api.github.com"

// client fetches releases. Downloads can take a while on slow links, so the
// timeout is generous; callers pass contexts for anything shorter.
var client = &http.Client{Timeout: 5 * time.Minute}

// Program says which tickbox program is updating itself.
type Program int

const (
	// Terminal is the tickbox TUI.
	Terminal Program = iota
	// Desktop is tickbox-gui.
	Desktop
)

// Release is a published tickbox version.
type Release struct {
	Version string `json:"version"` // without the leading "v"
	URL     string `json:"url"`     // the release page
	Notes   string `json:"notes"`
	assets  map[string]string
}

// Disabled reports whether update checks are turned off, either because
// this is a development build or TICKBOX_UPDATES=off.
func Disabled(current string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TICKBOX_UPDATES"))) {
	case "off", "0", "false", "no":
		return true
	}
	_, ok := parseVersion(current)
	return !ok
}

// Check returns the latest release if it's newer than current, or nil.
func Check(ctx context.Context, current string) (*Release, error) {
	if Disabled(current) {
		return nil, nil
	}
	latest, err := Latest(ctx)
	if err != nil {
		return nil, err
	}
	if !Newer(latest.Version, current) || Skipped() == latest.Version {
		return nil, nil
	}
	return latest, nil
}

// Latest fetches the newest published release.
func Latest(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tickbox-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checking for updates: %s", resp.Status)
	}
	var body struct {
		Tag    string `json:"tag_name"`
		URL    string `json:"html_url"`
		Body   string `json:"body"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("checking for updates: %w", err)
	}
	release := &Release{
		Version: strings.TrimPrefix(body.Tag, "v"),
		URL:     body.URL,
		Notes:   strings.TrimSpace(body.Body),
		assets:  map[string]string{},
	}
	for _, asset := range body.Assets {
		release.assets[asset.Name] = asset.URL
	}
	return release, nil
}

// Newer reports whether version a is later than b. Versions that don't
// parse are never newer.
func Newer(a, b string) bool {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// parseVersion reads "1.2.3" or "v1.2.3". Pre-releases and snapshots
// ("1.2.3-next") don't count, so local builds never offer updates.
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// assetName is the release archive holding program for this platform.
func assetName(program Program, goos, goarch string) (string, error) {
	arch := goarch
	if arch == "amd64" {
		arch = "x86_64"
	}
	osName := map[string]string{"linux": "Linux", "darwin": "Darwin", "windows": "Windows"}[goos]
	if osName == "" || (goarch != "amd64" && goarch != "arm64") {
		return "", fmt.Errorf("no release is built for %s/%s", goos, goarch)
	}
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	switch program {
	case Desktop:
		if goos == "darwin" {
			return "tickbox-gui_macOS.zip", nil
		}
		if goos == "windows" && goarch != "amd64" {
			return "", fmt.Errorf("no desktop release is built for %s/%s", goos, goarch)
		}
		return "tickbox-gui_" + osName + "_" + arch + ext, nil
	default:
		if goos == "windows" && goarch != "amd64" {
			return "", fmt.Errorf("no release is built for %s/%s", goos, goarch)
		}
		return "tickbox_" + osName + "_" + arch + ext, nil
	}
}

// binaryPath is where the program sits inside its archive.
func binaryPath(program Program, goos string) string {
	name := "tickbox"
	if program == Desktop {
		name = "tickbox-gui"
		if goos == "darwin" {
			return "tickbox.app/Contents/MacOS/tickbox-gui"
		}
	}
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// ErrManaged means a package manager installed the program, so it should
// update it too.
var ErrManaged = errors.New("installed by a package manager")

// managedHint returns how to update a program installed by a package
// manager at exe, or "".
func managedHint(exe string) string {
	switch {
	case strings.Contains(exe, "/Caskroom/") || strings.Contains(exe, "/Cellar/") || strings.Contains(exe, "/homebrew/"):
		return "run: brew upgrade --cask tickbox (or tickbox-desktop)"
	case strings.HasPrefix(exe, "/usr/bin/") || strings.HasPrefix(exe, "/usr/sbin/"):
		return "update it with your system's package manager (e.g. yay -Syu tickbox-bin)"
	}
	return ""
}

// Executable is the running program's real path.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// Apply downloads release for program, checks it against the release's
// checksums and puts it in place of the running executable. The new
// version runs the next time the program starts.
func Apply(ctx context.Context, release *Release, program Program) error {
	exe, err := Executable()
	if err != nil {
		return err
	}
	if hint := managedHint(exe); hint != "" {
		return fmt.Errorf("%w: %s", ErrManaged, hint)
	}
	name, err := assetName(program, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	url := release.assets[name]
	if url == "" {
		return fmt.Errorf("release v%s has no %s", release.Version, name)
	}
	sumsURL := release.assets["checksums.txt"]
	if sumsURL == "" {
		return fmt.Errorf("release v%s has no checksums.txt", release.Version)
	}
	sums, err := download(ctx, sumsURL, 1<<20)
	if err != nil {
		return err
	}
	want := checksumFor(sums, name)
	if want == "" {
		return fmt.Errorf("checksums.txt doesn't list %s", name)
	}
	archive, err := download(ctx, url, 512<<20)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("%s doesn't match its checksum; not installed", name)
	}
	binary, err := extract(archive, name, binaryPath(program, runtime.GOOS))
	if err != nil {
		return err
	}
	return replace(exe, binary)
}

func download(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "tickbox-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", path.Base(url), resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("downloading %s: too large", path.Base(url))
	}
	return data, nil
}

// checksumFor finds name's sha256 in a checksums.txt.
func checksumFor(sums []byte, name string) string {
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

// extract pulls the file at member out of a .tar.gz or .zip archive.
func extract(archive []byte, name, member string) ([]byte, error) {
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Clean(f.Name) == member {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer func() { _ = rc.Close() }()
				return io.ReadAll(io.LimitReader(rc, 512<<20))
			}
		}
		return nil, fmt.Errorf("%s isn't in %s", member, name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s isn't in %s", member, name)
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && path.Clean(header.Name) == member {
			return io.ReadAll(io.LimitReader(tr, 512<<20))
		}
	}
}

// replace swaps exe for binary. The new file is written beside exe and
// renamed over it, so a failure leaves the old program working. Windows
// can't overwrite a running program but can rename it, so the old one is
// moved aside first and removed on the next start (see Cleanup).
func replace(exe string, binary []byte) error {
	dir := filepath.Dir(exe)
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tickbox-update-*")
	if err != nil {
		return notWritable(dir, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(binary); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()|0o111); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return notWritable(dir, err)
		}
		if err := os.Rename(tmpName, exe); err != nil {
			_ = os.Rename(old, exe)
			return err
		}
		return nil
	}
	if err := os.Rename(tmpName, exe); err != nil {
		return notWritable(dir, err)
	}
	return nil
}

func notWritable(dir string, err error) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("can't write to %s; reinstall from the release page or run the update with more rights", dir)
	}
	return err
}

// Cleanup removes the program a Windows update moved aside.
func Cleanup() {
	if runtime.GOOS != "windows" {
		return
	}
	if exe, err := Executable(); err == nil {
		_ = os.Remove(exe + ".old")
	}
}

// skipFile remembers the release the user chose to skip.
func skipFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "tickbox", "skip-update")
}

// Skipped is the version the user chose not to be told about again.
func Skipped() string {
	file := skipFile()
	if file == "" {
		return ""
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// Skip stops the update prompt for version; a later release prompts again.
func Skip(version string) error {
	file := skipFile()
	if file == "" {
		return errors.New("no config folder to remember the choice in")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(version+"\n"), 0o644)
}
