package backup

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"myopenbase/internal/sqliteutil"

	_ "modernc.org/sqlite"
)

// ZipData writes a PocketBase-shaped copy of pb_data, leaving the backups folder out.
func ZipData(projectDir, dest string) error {
	src := filepath.Join(projectDir, "pb_data")
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	tmp := dest + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	walkErr := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == "backups" || strings.HasPrefix(rel, "backups"+string(os.PathSeparator)) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	closeZip := zw.Close()
	syncErr := out.Sync()
	closeErr := out.Close()
	if walkErr != nil {
		_ = os.Remove(tmp)
		return walkErr
	}
	if closeZip != nil {
		_ = os.Remove(tmp)
		return closeZip
	}
	if syncErr != nil {
		_ = os.Remove(tmp)
		return syncErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dest)
}

// CheckZip requires data.db and a successful PRAGMA quick_check.
func CheckZip(zipPath string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("could not open the copy: %s", err.Error())
	}
	defer r.Close()
	var data *zip.File
	for _, f := range r.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		name = strings.TrimPrefix(name, "pb_data/")
		if name == "data.db" {
			data = f
			break
		}
	}
	if data == nil {
		return fmt.Errorf("backup did not contain data.db")
	}
	tmp, err := os.MkdirTemp(filepath.Dir(zipPath), ".check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	target := filepath.Join(tmp, "data.db")
	rc, err := data.Open()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		rc.Close()
		return err
	}
	copyErr := copyCapped(out, rc)
	rc.Close()
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(target, true))
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA quick_check`).Scan(&result); err != nil {
		return fmt.Errorf("could not check the database: %s", err.Error())
	}
	result = strings.TrimSpace(result)
	if result != "ok" {
		return fmt.Errorf("quick_check: %s", result)
	}
	return nil
}
