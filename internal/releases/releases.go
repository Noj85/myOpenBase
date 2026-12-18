package releases

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	DefaultVersion = "0.40.6"
	githubRepo     = "pocketbase/pocketbase"
)

// TestedVersions are the PocketBase versions this manager has been exercised against.
var TestedVersions = []string{DefaultVersion}

// Release is a downloadable PocketBase version.
type Release struct {
	Version string `json:"version"`
	Tested  bool   `json:"tested"`
}

// Source fetches PocketBase release metadata and archives.
type Source interface {
	List(ctx context.Context) ([]Release, error)
	Archive(ctx context.Context, version, goos, goarch string) (filename string, body io.ReadCloser, checksums string, err error)
}

// GitHub reads the public PocketBase GitHub releases.
// A second Source can be added when upstream publishes from its new host.
type GitHub struct {
	Client *http.Client
}

func (g GitHub) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (g GitHub) List(ctx context.Context) ([]Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+githubRepo+"/releases?per_page=20", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "myopenbase")
	res, err := g.client().Do(req)
	if err != nil {
		return testedFallback(), nil
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return testedFallback(), nil
	}
	var payload []struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return testedFallback(), nil
	}
	out := make([]Release, 0, len(payload))
	seen := map[string]bool{}
	for _, item := range payload {
		version := strings.TrimPrefix(item.TagName, "v")
		if version == "" || seen[version] {
			continue
		}
		seen[version] = true
		out = append(out, Release{Version: version, Tested: isTested(version)})
	}
	if len(out) == 0 {
		return testedFallback(), nil
	}
	return out, nil
}

func (g GitHub) Archive(ctx context.Context, version, goos, goarch string) (string, io.ReadCloser, string, error) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	name, err := assetName(version, goos, goarch)
	if err != nil {
		return "", nil, "", err
	}
	base := fmt.Sprintf("https://github.com/%s/releases/download/v%s/", githubRepo, version)
	body, err := g.get(ctx, base+name)
	if err != nil {
		return "", nil, "", err
	}
	sumRes, err := g.get(ctx, base+"checksums.txt")
	if err != nil {
		body.Close()
		return "", nil, "", err
	}
	defer sumRes.Close()
	raw, err := io.ReadAll(io.LimitReader(sumRes, 1<<20))
	if err != nil {
		body.Close()
		return "", nil, "", err
	}
	return name, body, string(raw), nil
}

func (g GitHub) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "myopenbase")
	res, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("download %s: %s", url, res.Status)
	}
	return res.Body, nil
}

func testedFallback() []Release {
	out := make([]Release, len(TestedVersions))
	for i, v := range TestedVersions {
		out[i] = Release{Version: v, Tested: true}
	}
	return out
}

func isTested(version string) bool {
	for _, v := range TestedVersions {
		if v == version {
			return true
		}
	}
	return false
}

func assetName(version, goos, goarch string) (string, error) {
	arch := goarch
	switch goarch {
	case "arm":
		arch = "armv7"
	case "amd64", "arm64", "ppc64le", "s390x":
	default:
		return "", fmt.Errorf("unsupported architecture %s", goarch)
	}
	switch goos {
	case "linux", "darwin", "windows":
	default:
		return "", fmt.Errorf("unsupported os %s", goos)
	}
	name := fmt.Sprintf("pocketbase_%s_%s_%s.zip", version, goos, arch)
	return name, nil
}

// VerifySHA256 compares a file to a hex digest.
func VerifySHA256(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	want = strings.ToLower(strings.TrimSpace(want))
	if got != want {
		return fmt.Errorf("checksum mismatch: got %s want %s", got, want)
	}
	return nil
}

func checksumFor(filename, checksums string) (string, error) {
	for _, line := range strings.Split(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if name == filename || strings.HasSuffix(name, "/"+filename) {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksum for %s not found", filename)
}

// Cache stores verified PocketBase binaries by version.
type Cache struct {
	dir    string
	source Source
	mu     sync.Mutex
	locks  map[string]*sync.Mutex
}

func NewCache(dir string, source Source) *Cache {
	if source == nil {
		source = GitHub{}
	}
	return &Cache{dir: dir, source: source}
}

func (c *Cache) List(ctx context.Context) ([]Release, error) {
	return c.source.List(ctx)
}

func (c *Cache) Binary(version string) string {
	version = strings.TrimPrefix(version, "v")
	return filepath.Join(c.dir, version, "pocketbase")
}

// Ensure downloads and verifies the binary when it is not cached.
func (c *Cache) Ensure(ctx context.Context, version string) (string, error) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		version = DefaultVersion
	}
	c.mu.Lock()
	if c.locks == nil {
		c.locks = map[string]*sync.Mutex{}
	}
	lock := c.locks[version]
	if lock == nil {
		lock = &sync.Mutex{}
		c.locks[version] = lock
	}
	c.mu.Unlock()
	lock.Lock()
	defer lock.Unlock()
	dest := c.Binary(version)
	if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() > 0 {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	filename, body, sums, err := c.source.Archive(ctx, version, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	defer body.Close()
	want, err := checksumFor(filename, sums)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), "pocketbase-*.download.zip")
	if err != nil {
		return "", err
	}
	tmpZip := tmp.Name()
	if _, err := io.Copy(tmp, body); err != nil {
		tmp.Close()
		os.Remove(tmpZip)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpZip)
		return "", err
	}
	if err := VerifySHA256(tmpZip, want); err != nil {
		os.Remove(tmpZip)
		return "", err
	}
	if err := extractBinary(tmpZip, dest); err != nil {
		os.Remove(tmpZip)
		return "", err
	}
	os.Remove(tmpZip)
	if runtime.GOOS == "darwin" {
		_ = exec.Command("xattr", "-d", "com.apple.quarantine", dest).Run()
	}
	return dest, nil
}

func extractBinary(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	var file *zip.File
	for _, f := range r.File {
		base := filepath.Base(f.Name)
		if base == "pocketbase" || base == "pocketbase.exe" {
			file = f
			break
		}
	}
	if file == nil {
		return errors.New("archive does not contain the pocketbase binary")
	}
	if file.FileInfo().IsDir() {
		return errors.New("pocketbase entry is a directory")
	}
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.CreateTemp(filepath.Dir(dest), "pocketbase-*.tmp")
	if err != nil {
		return err
	}
	tmp := out.Name()
	if err := out.Chmod(0o755); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(rc, 200<<20)); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}
