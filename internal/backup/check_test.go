package backup

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"myopenbase/internal/sqliteutil"

	_ "modernc.org/sqlite"
)

func TestCheckZipRequiresAReadableDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "pb_data", "data.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(dbPath, false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE notes (body TEXT); INSERT INTO notes (body) VALUES ('row-a')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	zipPath := filepath.Join(dir, "copy.zip")
	if err := ZipData(dir, zipPath); err != nil {
		t.Fatal(err)
	}
	if err := CheckZip(zipPath); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.zip")
	if err := os.WriteFile(empty, []byte("not a zip"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := CheckZip(empty); err == nil {
		t.Fatal("expected a copy without a database to fail")
	}
}
