package sqliteutil

import (
	"net/url"
	"path/filepath"
	"strings"
)

// FileDSN builds a modernc sqlite URL that tolerates spaces and relative paths.
// A relative path such as "data/meta.db" must not become file://data/meta.db,
// because SQLite treats "data" as the URI host.
func FileDSN(path string, readOnly bool) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	slash := filepath.ToSlash(path)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	u := url.URL{Scheme: "file", OmitHost: true, Path: slash}
	q := url.Values{}
	q.Set("_pragma", "busy_timeout(5000)")
	if readOnly {
		q.Set("mode", "ro")
	}
	u.RawQuery = q.Encode()
	return u.String()
}
