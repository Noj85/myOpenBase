package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func freeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func (m *Manager) guardDisk(path string) error {
	if _, err := os.Stat(path); err != nil {
		path = filepath.Dir(path)
	}
	size := dirSize(path)
	if size < 1 {
		size = 1
	}
	free, err := freeBytes(path)
	if err != nil {
		return fail(500, "could not check free disk space")
	}
	if free < uint64(size)*2 {
		return fail(409, "not enough free disk space to copy this project safely")
	}
	return nil
}

func copyOn(flag *bool) bool {
	return flag == nil || *flag
}

func (m *Manager) saveCopy(ctx context.Context, slug, action string) (string, error) {
	name := fmt.Sprintf("before-%s-%s.zip", action, timeNowStamp())
	if m.sup.Info(slug).Running {
		return m.CreateBackup(ctx, slug, name)
	}
	dir := m.projectDir(slug)
	if err := m.guardDisk(filepath.Join(dir, "pb_data")); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "pb_data", "backups", name)
	if _, err := os.Stat(path); err == nil {
		name = fmt.Sprintf("before-%s-%s-2.zip", action, timeNowStamp())
		path = filepath.Join(dir, "pb_data", "backups", name)
	}
	if err := backupZip(dir, path); err != nil {
		return "", fail(500, "could not save a copy before %s: %s", action, err.Error())
	}
	if err := m.recordCheck(slug, name, path); err != nil {
		return "", err
	}
	m.audit("backup.create", slug, name)
	return name, nil
}
