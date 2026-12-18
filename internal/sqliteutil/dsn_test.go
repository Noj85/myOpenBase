package sqliteutil

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestFileDSNRelativePath(t *testing.T) {
	dsn := FileDSN("data/meta.db", false)
	if strings.Contains(dsn, "://data") {
		t.Fatalf("relative path was parsed as a host: %s", dsn)
	}
	if strings.Contains(dsn, "://") || !strings.Contains(dsn, "/data/meta.db") {
		t.Fatalf("expected an absolute file URL, got %s", dsn)
	}
}

func TestOpenRelativeDataDir(t *testing.T) {
	root := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", FileDSN(filepath.Join("data", "meta.db"), false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := os.MkdirAll("data", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE probe (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
}
