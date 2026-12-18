package backup

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Snapshot copies the SQLite files while the instance is stopped.
func Snapshot(projectDir, reason string) (string, error) {
	id := fmt.Sprintf("%s_%s", time.Now().UTC().Format("20060102T150405Z"), sanitize(reason))
	dest := filepath.Join(projectDir, "snapshots", id)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return "", err
	}
	names := []string{"data.db", "data.db-wal", "data.db-shm", "auxiliary.db", "auxiliary.db-wal", "auxiliary.db-shm"}
	copied := 0
	for _, name := range names {
		src := filepath.Join(projectDir, "pb_data", name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := copyFile(src, filepath.Join(dest, name)); err != nil {
			return "", err
		}
		copied++
	}
	if copied == 0 {
		return "", fmt.Errorf("no database files to snapshot")
	}
	if err := Prune(projectDir, 10); err != nil {
		return "", err
	}
	return id, nil
}

// Restore replaces the live database files with a snapshot.
func Restore(projectDir, id string) error {
	if id != filepath.Base(id) || strings.Contains(id, "..") {
		return fmt.Errorf("invalid snapshot")
	}
	srcDir := filepath.Join(projectDir, "snapshots", id)
	st, err := os.Stat(srcDir)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("snapshot not found")
	}
	dataDir := filepath.Join(projectDir, "pb_data")
	for _, name := range []string{"data.db-wal", "data.db-shm", "auxiliary.db-wal", "auxiliary.db-shm"} {
		_ = os.Remove(filepath.Join(dataDir, name))
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := atomicCopy(filepath.Join(srcDir, entry.Name()), filepath.Join(dataDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Prune keeps the newest snapshot directories.
func Prune(projectDir string, keep int) error {
	names, err := List(projectDir)
	if err != nil || keep < 1 || len(names) <= keep {
		return err
	}
	sort.Strings(names)
	for _, name := range names[:len(names)-keep] {
		if err := os.RemoveAll(filepath.Join(projectDir, "snapshots", name)); err != nil {
			return err
		}
	}
	return nil
}

func List(projectDir string) ([]string, error) {
	dir := filepath.Join(projectDir, "snapshots")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			out = append(out, entry.Name())
		}
	}
	return out, nil
}

// ExtractData unzips a PocketBase backup into pb_data.
func ExtractData(zipPath, projectDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	dest := filepath.Join(projectDir, "pb_data")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	for _, f := range r.File {
		name := filepath.Clean(f.Name)
		if strings.HasPrefix(name, "..") || strings.Contains(name, ":") {
			return fmt.Errorf("backup contains an unsafe path")
		}
		rel := name
		rel = strings.TrimPrefix(rel, "pb_data/")
		rel = strings.TrimPrefix(rel, "pb_data\\")
		if rel == "backups" || strings.HasPrefix(rel, "backups/") || strings.HasPrefix(rel, "backups\\") {
			continue
		}
		target := filepath.Join(dest, rel)
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) && target != dest {
			return fmt.Errorf("backup contains an unsafe path")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			rc.Close()
			return err
		}
		err = copyCapped(out, rc)
		rc.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "data.db")); err != nil {
		return fmt.Errorf("backup did not contain data.db")
	}
	return nil
}

// maxZipEntry is the largest single file a backup may contain.
// A larger file is refused whole, rather than saved with the end cut off.
const maxZipEntry = 4 << 30

func copyCapped(dst io.Writer, src io.Reader) error {
	n, err := io.Copy(dst, io.LimitReader(src, maxZipEntry+1))
	if err != nil {
		return err
	}
	if n > maxZipEntry {
		return fmt.Errorf("a file in the copy is larger than 4 GB")
	}
	return nil
}

func atomicCopy(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	tmp := dest + ".part"
	if err := copyFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	f, err := os.Open(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	err = f.Sync()
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dest)
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sanitize(reason string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(reason) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "snap"
	}
	s := b.String()
	if len(s) > 24 {
		s = s[:24]
	}
	return s
}
