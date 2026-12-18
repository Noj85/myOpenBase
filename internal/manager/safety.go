package manager

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"myopenbase/internal/backup"
	"myopenbase/internal/migrations"
	"myopenbase/internal/store"
)

type job struct {
	Action          string   `json:"action"`
	Snapshot        string   `json:"snapshot"`
	PreviousVersion string   `json:"previousVersion"`
	Stage           string   `json:"stage"`
	Moved           []string `json:"moved"`
	Prerestore      string   `json:"prerestore"`
}

func jobPath(projectDir string) string {
	return filepath.Join(projectDir, "maintenance.json")
}

func writeJob(projectDir string, item job) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	tmp := jobPath(projectDir) + ".part"
	if err := os.WriteFile(tmp, raw, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, jobPath(projectDir))
}

func readJob(projectDir string) (job, error) {
	raw, err := os.ReadFile(jobPath(projectDir))
	if err != nil {
		return job{}, err
	}
	var item job
	if err := json.Unmarshal(raw, &item); err != nil {
		return job{}, err
	}
	return item, nil
}

func clearJob(projectDir string) {
	_ = os.Remove(jobPath(projectDir))
}

func (m *Manager) beginJob(p *store.Project, action string) error {
	p.DesiredState = "maintenance"
	if err := m.store.UpdateProject(*p); err != nil {
		return err
	}
	return writeJob(m.projectDir(p.Slug), job{Action: action, Stage: "begun"})
}

func (m *Manager) rememberJob(slug string, item job) {
	_ = writeJob(m.projectDir(slug), item)
}

func timeNowStamp() string {
	return time.Now().UTC().Format("20060102-150405")
}

func backupZip(projectDir, dest string) error {
	return backup.ZipData(projectDir, dest)
}

func (m *Manager) recordCheck(slug, key, path string) error {
	err := backup.CheckZip(path)
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	if serr := m.store.SaveBackupCheck(slug, key, err == nil, detail); serr != nil {
		return serr
	}
	if err != nil {
		return fail(422, "the copy could not be read: %s", err.Error())
	}
	return nil
}

func (m *Manager) upsertSuperuser(ctx context.Context, p store.Project) error {
	binary, err := m.rel.Ensure(ctx, p.Version)
	if err != nil {
		return err
	}
	password, err := m.box.Decrypt(p.SuperuserPasswordEnc)
	if err != nil {
		return err
	}
	out, err := m.runPB(ctx, binary, m.projectDir(p.Slug), "", "superuser", "upsert", p.SuperuserEmail, password)
	if err != nil {
		detail := out
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("%s", detail)
	}
	return nil
}

func (m *Manager) finishOrUndo(ctx context.Context, p store.Project) {
	unlock := m.lock(p.Slug)
	defer unlock()
	item, err := readJob(m.projectDir(p.Slug))
	if err != nil {
		p.DesiredState = "running"
		if uerr := m.store.UpdateProject(p); uerr != nil {
			m.log.Error("save project", "slug", p.Slug, "err", uerr)
		}
		_ = m.start(ctx, p, "", true)
		return
	}
	if item.Stage != "committed" {
		var problems []string
		if item.Snapshot != "" {
			if rerr := backup.Restore(m.projectDir(p.Slug), item.Snapshot); rerr != nil {
				problems = append(problems, rerr.Error())
			}
		}
		if item.Prerestore != "" {
			if rerr := moveDataBack(m.projectDir(p.Slug), item.Prerestore); rerr != nil {
				problems = append(problems, rerr.Error())
			}
		}
		for _, name := range item.Moved {
			if rerr := migrations.MoveToDraft(m.projectDir(p.Slug), name); rerr != nil {
				problems = append(problems, rerr.Error())
			}
		}
		if item.PreviousVersion != "" {
			p.Version = item.PreviousVersion
		}
		if len(problems) > 0 {
			clearJob(m.projectDir(p.Slug))
			p.DesiredState = "stopped"
			p.LastError = strings.Join(problems, "; ")
			if uerr := m.store.UpdateProject(p); uerr != nil {
				m.log.Error("save project", "slug", p.Slug, "err", uerr)
			}
			return
		}
	}
	clearJob(m.projectDir(p.Slug))
	p.DesiredState = "running"
	p.LastError = ""
	if uerr := m.store.UpdateProject(p); uerr != nil {
		m.log.Error("save project", "slug", p.Slug, "err", uerr)
		return
	}
	if err := m.start(ctx, p, "", true); err != nil {
		m.log.Error("resume maintenance", "slug", p.Slug, "err", err)
	}
}

// TrashItem is a project waiting out the 7 day window.
type TrashItem struct {
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	DeletedAt time.Time `json:"deletedAt"`
	PurgeAt   time.Time `json:"purgeAt"`
}

func (m *Manager) ListTrash() ([]TrashItem, error) {
	rows, err := m.store.ListDeleted()
	if err != nil {
		return nil, err
	}
	out := make([]TrashItem, 0, len(rows))
	for _, p := range rows {
		out = append(out, TrashItem{Slug: p.Slug, Name: p.Name, DeletedAt: p.DeletedAt, PurgeAt: p.DeletedAt.Add(7 * 24 * time.Hour)})
	}
	return out, nil
}

func (m *Manager) RestoreDeleted(slug string) (View, error) {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	p, err := m.store.GetProject(slug)
	if err != nil || p.DeletedAt.IsZero() {
		return View{}, fail(404, "project not found")
	}
	if _, err := os.Stat(m.projectDir(slug)); err == nil {
		return View{}, fail(409, "a project folder with that name already exists")
	}
	if err := os.MkdirAll(filepath.Dir(m.projectDir(slug)), 0o750); err != nil {
		return View{}, err
	}
	if err := os.Rename(p.TrashPath, m.projectDir(slug)); err != nil {
		return View{}, err
	}
	if err := m.store.ClearDeleted(slug); err != nil {
		return View{}, err
	}
	p.DeletedAt = time.Time{}
	p.TrashPath = ""
	p.DesiredState = "stopped"
	m.audit("project.restore", slug, "")
	return m.view(p), nil
}

func (m *Manager) DeleteForever(slug string) error {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return fail(400, "%s", err.Error())
	}
	p, err := m.store.GetProject(slug)
	if err != nil || p.DeletedAt.IsZero() {
		return fail(404, "project not found")
	}
	if p.TrashPath != "" {
		if err := os.RemoveAll(p.TrashPath); err != nil {
			return err
		}
	}
	if err := m.store.DeleteProject(slug); err != nil {
		return err
	}
	m.audit("project.delete.forever", slug, "")
	return nil
}

func (m *Manager) PurgeExpiredTrash(now time.Time) error {
	rows, err := m.store.ListDeleted()
	if err != nil {
		return err
	}
	for _, p := range rows {
		if p.DeletedAt.IsZero() || now.Sub(p.DeletedAt) < 7*24*time.Hour {
			continue
		}
		if p.TrashPath != "" {
			if err := os.RemoveAll(p.TrashPath); err != nil {
				return err
			}
		}
		if err := m.store.DeleteProject(p.Slug); err != nil {
			return err
		}
		m.audit("project.purge", p.Slug, "")
	}
	return nil
}

func (m *Manager) trashLoop() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	_ = m.PurgeExpiredTrash(time.Now())
	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			_ = m.PurgeExpiredTrash(time.Now())
		}
	}
}

func (m *Manager) UploadBackup(slug, name string, r io.Reader) (string, error) {
	p, err := m.must(slug)
	if err != nil {
		return "", err
	}
	name = sanitizeBackupName(name)
	dir := filepath.Join(m.projectDir(p.Slug), "pb_data", "backups")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(p.Slug), "pb_data")); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*.part")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	n, copyErr := io.Copy(tmp, io.LimitReader(r, (10<<30)+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpName)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpName)
		return "", closeErr
	}
	if n > 10<<30 {
		_ = os.Remove(tmpName)
		return "", fail(413, "a copy must be 10 GB or smaller")
	}
	if err := backup.CheckZip(tmpName); err != nil {
		_ = os.Remove(tmpName)
		_ = m.store.SaveBackupCheck(p.Slug, name, false, err.Error())
		return "", fail(400, "the copy could not be read: %s", err.Error())
	}
	dest := filepath.Join(dir, name)
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := m.store.SaveBackupCheck(p.Slug, name, true, ""); err != nil {
		return "", err
	}
	m.audit("backup.upload", p.Slug, name)
	return name, nil
}

func moveDataAside(projectDir, id string) error {
	src := filepath.Join(projectDir, "pb_data")
	dest := filepath.Join(projectDir, "snapshots", id)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "backups" {
			continue
		}
		if err := os.Rename(filepath.Join(src, entry.Name()), filepath.Join(dest, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func moveDataBack(projectDir, id string) error {
	src := filepath.Join(projectDir, "snapshots", id)
	dest := filepath.Join(projectDir, "pb_data")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "backups" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dest, entry.Name())); err != nil {
			return err
		}
	}
	saved, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range saved {
		if err := os.Rename(filepath.Join(src, entry.Name()), filepath.Join(dest, entry.Name())); err != nil {
			return err
		}
	}
	return os.RemoveAll(src)
}
