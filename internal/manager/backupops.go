package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"myopenbase/internal/backup"
	"myopenbase/internal/pbclient"
	"myopenbase/internal/releases"
)

// BackupInterval is one automatic backup window the studio offers.
type BackupInterval struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Cron   string `json:"cron"`
}

// BackupIntervals are the only schedules the studio writes. Times are 02:00 UTC.
// Two weeks is the 1st and the 15th, because PocketBase cron has no "every 14 days".
var BackupIntervals = []BackupInterval{
	{ID: "off", Label: "Off", Detail: "No automatic backups", Cron: ""},
	{ID: "daily", Label: "Daily", Detail: "Every day at 02:00 UTC", Cron: "0 2 * * *"},
	{ID: "weekly", Label: "Weekly", Detail: "Every Sunday at 02:00 UTC", Cron: "0 2 * * 0"},
	{ID: "two_weeks", Label: "Every two weeks", Detail: "1st and 15th of each month at 02:00 UTC", Cron: "0 2 1,15 * *"},
	{ID: "monthly", Label: "Monthly", Detail: "1st of each month at 02:00 UTC", Cron: "0 2 1 * *"},
	{ID: "three_months", Label: "Every 3 months", Detail: "1 January, April, July, and October at 02:00 UTC", Cron: "0 2 1 1,4,7,10 *"},
	{ID: "six_months", Label: "Every 6 months", Detail: "1 January and 1 July at 02:00 UTC", Cron: "0 2 1 1,7 *"},
	{ID: "yearly", Label: "Yearly", Detail: "1 January at 02:00 UTC", Cron: "0 2 1 1 *"},
}

type BackupSettings struct {
	Cron        string           `json:"cron"`
	CronMaxKeep int              `json:"cronMaxKeep"`
	Interval    string           `json:"interval"`
	Intervals   []BackupInterval `json:"intervals"`
}

func intervalByID(id string) (BackupInterval, bool) {
	for _, item := range BackupIntervals {
		if item.ID == id {
			return item, true
		}
	}
	return BackupInterval{}, false
}

var backupName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,80}\.zip$`)

func intervalForCron(cron string) string {
	cron = strings.TrimSpace(cron)
	for _, item := range BackupIntervals {
		if item.Cron == cron {
			return item.ID
		}
	}
	if cron == "" {
		return "off"
	}
	return "custom"
}

func resolveBackupInterval(in BackupSettings) (BackupSettings, error) {
	in.Interval = strings.TrimSpace(in.Interval)
	in.Cron = strings.TrimSpace(in.Cron)
	if in.Interval == "" {
		in.Interval = intervalForCron(in.Cron)
	}
	if in.Interval == "custom" {
		if in.Cron == "" {
			return in, fail(400, "choose a backup window")
		}
		return in, nil
	}
	item, ok := intervalByID(in.Interval)
	if !ok {
		return in, fail(400, "choose a backup window")
	}
	in.Cron = item.Cron
	return in, nil
}

func (m *Manager) Backups(ctx context.Context, slug string) ([]pbclient.Backup, error) {
	p, err := m.must(slug)
	if err != nil {
		return nil, err
	}
	if m.sup.Info(slug).Running {
		client, _, err := m.client(p)
		if err != nil {
			return nil, err
		}
		list, err := client.ListBackups(ctx)
		if err != nil {
			return nil, fail(502, "%s", err.Error())
		}
		if list == nil {
			list = []pbclient.Backup{}
		}
		return m.withChecks(slug, list), nil
	}
	entries, err := os.ReadDir(filepath.Join(m.projectDir(slug), "pb_data", "backups"))
	if err != nil {
		if os.IsNotExist(err) {
			return []pbclient.Backup{}, nil
		}
		return nil, err
	}
	var out []pbclient.Backup
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, pbclient.Backup{Key: entry.Name(), Size: info.Size(), Modified: info.ModTime().UTC().Format(time.RFC3339)})
	}
	if out == nil {
		out = []pbclient.Backup{}
	}
	return m.withChecks(slug, out), nil
}

func (m *Manager) CreateBackup(ctx context.Context, slug, name string) (string, error) {
	p, err := m.must(slug)
	if err != nil {
		return "", err
	}
	if !m.sup.Info(slug).Running {
		return "", fail(409, "start the project before creating a backup")
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(slug), "pb_data")); err != nil {
		return "", err
	}
	name = sanitizeBackupName(name)
	client, _, err := m.client(p)
	if err != nil {
		return "", err
	}
	if err := client.CreateBackup(ctx, name); err != nil {
		return "", fail(502, "%s", err.Error())
	}
	if _, err := m.waitBackup(ctx, slug, name); err != nil {
		return "", fail(502, "backup was requested but the file was not ready: %s", err.Error())
	}
	if err := m.recordCheck(slug, name, filepath.Join(m.projectDir(slug), "pb_data", "backups", name)); err != nil {
		return "", err
	}
	m.audit("backup.create", slug, name)
	return name, nil
}

func (m *Manager) DeleteBackup(ctx context.Context, slug, key string) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	if err := safeKey(key); err != nil {
		return err
	}
	if m.sup.Info(slug).Running {
		client, _, err := m.client(p)
		if err != nil {
			return err
		}
		if err := client.DeleteBackup(ctx, key); err != nil {
			return fail(502, "%s", err.Error())
		}
	} else if err := os.Remove(filepath.Join(m.projectDir(slug), "pb_data", "backups", key)); err != nil {
		return fail(404, "backup not found")
	}
	m.audit("backup.delete", slug, key)
	return nil
}

func (m *Manager) BackupPath(slug, key string) (string, error) {
	if _, err := m.must(slug); err != nil {
		return "", err
	}
	if err := safeKey(key); err != nil {
		return "", err
	}
	path := filepath.Join(m.projectDir(slug), "pb_data", "backups", key)
	if _, err := os.Stat(path); err != nil {
		return "", fail(404, "backup not found")
	}
	return path, nil
}

func (m *Manager) RestoreBackup(ctx context.Context, slug, key, confirm string, saveCopy bool) error {
	if confirm != slug {
		return fail(400, "type the project name to confirm")
	}
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	if err := safeKey(key); err != nil {
		return err
	}
	zipPath := filepath.Join(m.projectDir(slug), "pb_data", "backups", key)
	if _, err := os.Stat(zipPath); err != nil {
		return fail(404, "backup not found")
	}
	if err := backup.CheckZip(zipPath); err != nil {
		_ = m.store.SaveBackupCheck(slug, key, false, err.Error())
		return fail(400, "the copy could not be read: %s", err.Error())
	}
	_ = m.store.SaveBackupCheck(slug, key, true, "")
	wasRunning := m.sup.Info(slug).Running
	if err := m.beginJob(&p, "restore"); err != nil {
		return err
	}
	if wasRunning {
		_ = m.sup.Stop(slug)
	}
	undo := func(cause error) error {
		if p.LastError == "" {
			p.LastError = cause.Error()
		}
		clearJob(m.projectDir(slug))
		p.DesiredState = "stopped"
		if wasRunning {
			p.DesiredState = "running"
			_ = m.start(ctx, p, "", false)
		} else if uerr := m.store.UpdateProject(p); uerr != nil {
			return uerr
		}
		return cause
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(slug), "pb_data")); err != nil {
		return undo(err)
	}
	if saveCopy {
		if _, err := m.saveCopy(ctx, slug, "restore"); err != nil {
			return undo(err)
		}
	}
	pre := time.Now().UTC().Format("20060102T150405Z") + "_prerestore"
	if err := moveDataAside(m.projectDir(slug), pre); err != nil {
		_ = moveDataBack(m.projectDir(slug), pre)
		return undo(fail(500, "could not move the current database aside: %s", err.Error()))
	}
	m.rememberJob(slug, job{Action: "restore", Stage: "begun", Prerestore: pre})
	if err := backup.ExtractData(zipPath, m.projectDir(slug)); err != nil {
		_ = moveDataBack(m.projectDir(slug), pre)
		return undo(fail(500, "could not read the backup: %s", err.Error()))
	}
	if err := m.upsertSuperuser(ctx, p); err != nil {
		_ = moveDataBack(m.projectDir(slug), pre)
		return undo(fail(500, "backup restored, but the studio password could not be synced"))
	}
	m.rememberJob(slug, job{Action: "restore", Stage: "committed", Prerestore: pre})
	if err := m.start(ctx, p, "", true); err != nil {
		_ = m.sup.Stop(slug)
		if backErr := moveDataBack(m.projectDir(slug), pre); backErr != nil {
			return undo(err)
		}
		_ = m.start(ctx, p, "", false)
		return undo(fail(500, "restore failed and the previous database was put back: %s", err.Error()))
	}
	clearJob(m.projectDir(slug))
	_ = os.RemoveAll(filepath.Join(m.projectDir(slug), "snapshots", pre))
	m.audit("backup.restore", slug, key)
	return nil
}

func (m *Manager) BackupSettings(ctx context.Context, slug string) (BackupSettings, error) {
	p, err := m.must(slug)
	if err != nil {
		return BackupSettings{}, err
	}
	if !m.sup.Info(slug).Running {
		return BackupSettings{}, fail(409, "start the project to read backup settings")
	}
	client, _, err := m.client(p)
	if err != nil {
		return BackupSettings{}, err
	}
	settings, err := client.GetSettings(ctx)
	if err != nil {
		return BackupSettings{}, fail(502, "%s", err.Error())
	}
	raw, _ := settings["backups"].(map[string]any)
	out := BackupSettings{Intervals: BackupIntervals}
	if raw != nil {
		if cron, ok := raw["cron"].(string); ok {
			out.Cron = cron
		}
		switch n := raw["cronMaxKeep"].(type) {
		case float64:
			out.CronMaxKeep = int(n)
		}
	}
	out.Interval = intervalForCron(out.Cron)
	return out, nil
}

func (m *Manager) UpdateBackupSettings(ctx context.Context, slug string, in BackupSettings) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	if !m.sup.Info(slug).Running {
		return fail(409, "start the project to change backup settings")
	}
	if in.CronMaxKeep < 0 || in.CronMaxKeep > 100 {
		return fail(400, "keep between 0 and 100 backups")
	}
	resolved, err := resolveBackupInterval(in)
	if err != nil {
		return err
	}
	in = resolved
	client, _, err := m.client(p)
	if err != nil {
		return err
	}
	settings, err := client.GetSettings(ctx)
	if err != nil {
		return fail(502, "%s", err.Error())
	}
	backups, _ := settings["backups"].(map[string]any)
	if backups == nil {
		backups = map[string]any{}
	}
	backups["cron"] = strings.TrimSpace(in.Cron)
	backups["cronMaxKeep"] = in.CronMaxKeep
	if err := client.PatchSettings(ctx, map[string]any{"backups": backups}); err != nil {
		return fail(400, "%s", err.Error())
	}
	_ = m.store.SetBackupCron(slug, strings.TrimSpace(in.Cron))
	m.audit("backup.settings", slug, in.Cron)
	return nil
}

func (m *Manager) Clone(ctx context.Context, slug string, in CreateInput) (View, error) {
	sourceSlug, err := NormalizeSlug(slug)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	newSlug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	env, err := NormalizeEnv(in.Environment)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return View{}, fail(400, "give the copy a name")
	}
	if _, err := m.store.GetProject(newSlug); err == nil {
		return View{}, fail(409, "a project named %s already exists", newSlug)
	}
	unlockSource := m.lock(sourceSlug)
	defer unlockSource()
	source, err := m.must(sourceSlug)
	if err != nil {
		return View{}, err
	}
	if !m.sup.Info(sourceSlug).Running {
		return View{}, fail(409, "start the source project before cloning it")
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(sourceSlug), "pb_data")); err != nil {
		return View{}, err
	}
	client, _, err := m.client(source)
	if err != nil {
		return View{}, err
	}
	backupName := fmt.Sprintf("myopenbase-clone-%d.zip", time.Now().Unix())
	if err := client.CreateBackup(ctx, backupName); err != nil {
		return View{}, fail(502, "%s", err.Error())
	}
	zipPath, err := m.waitBackup(ctx, sourceSlug, backupName)
	if err != nil {
		return View{}, fail(504, "the backup did not finish: %s", err.Error())
	}
	unlockNew := m.lock(newSlug)
	defer unlockNew()
	color := in.Color
	if color == "" {
		color = source.Color
	}
	if _, err := m.createAt(ctx, newSlug, name, env, source.Version, sourceSlug, color); err != nil {
		return View{}, err
	}
	// createAt already started a blank database. Replace it with the backup.
	_ = m.sup.Stop(newSlug)
	if err := os.RemoveAll(filepath.Join(m.projectDir(newSlug), "pb_data")); err != nil {
		return View{}, err
	}
	if err := os.MkdirAll(filepath.Join(m.projectDir(newSlug), "pb_data"), 0o750); err != nil {
		return View{}, err
	}
	if err := backup.ExtractData(zipPath, m.projectDir(newSlug)); err != nil {
		return View{}, fail(500, "could not read the backup: %s", err.Error())
	}
	fresh, err := m.store.GetProject(newSlug)
	if err != nil {
		return View{}, err
	}
	binary, err := m.rel.Ensure(ctx, fresh.Version)
	if err != nil {
		return View{}, err
	}
	password, err := m.box.Decrypt(fresh.SuperuserPasswordEnc)
	if err != nil {
		return View{}, err
	}
	if _, err := m.runPB(ctx, binary, m.projectDir(newSlug), "", "superuser", "upsert", fresh.SuperuserEmail, password); err != nil {
		return View{}, fail(500, "cloned the data, but could not set the studio password")
	}
	if err := m.start(ctx, fresh, "", true); err != nil {
		return View{}, err
	}
	m.audit("project.clone", newSlug, "from "+sourceSlug)
	fresh, _ = m.store.GetProject(newSlug)
	return m.view(fresh), nil
}

func (m *Manager) Upgrade(ctx context.Context, slug, version, confirm, typedVersion string, saveCopy bool) (View, error) {
	if confirm != slug {
		return View{}, fail(400, "type the project name to confirm")
	}
	version, err := NormalizeVersion(version)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return View{}, err
	}
	if p.Version == version {
		return m.view(p), nil
	}
	if versionOlder(version, p.Version) {
		return View{}, fail(400, "downgrades are blocked")
	}
	tested := false
	for _, item := range releases.TestedVersions {
		if item == version {
			tested = true
		}
	}
	if !tested {
		if typedVersion != version {
			return View{}, fail(400, "type the version name to use an untested PocketBase")
		}
		saveCopy = true
	}
	if _, err := m.rel.Ensure(ctx, version); err != nil {
		return View{}, fail(502, "could not download PocketBase %s: %s", version, err.Error())
	}
	running := m.sup.Info(slug).Running
	if err := m.beginJob(&p, "upgrade"); err != nil {
		return View{}, err
	}
	if running {
		_ = m.sup.Stop(slug)
	}
	abort := func(msg string) (View, error) {
		clearJob(m.projectDir(slug))
		if running {
			p.DesiredState = "running"
			_ = m.start(ctx, p, "", true)
		}
		return View{}, fail(500, "%s", msg)
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(slug), "pb_data")); err != nil {
		return abort(err.Error())
	}
	if saveCopy {
		if _, err := m.saveCopy(ctx, slug, "upgrade"); err != nil {
			return abort(err.Error())
		}
	}
	snap, err := backup.Snapshot(m.projectDir(slug), "upgrade")
	if err != nil {
		return abort("could not snapshot before upgrade: " + err.Error())
	}
	previous := p.Version
	m.rememberJob(slug, job{Action: "upgrade", Snapshot: snap, PreviousVersion: previous, Stage: "begun"})
	p.Version = version
	if err := m.store.UpdateProject(p); err != nil {
		return View{}, err
	}
	m.rememberJob(slug, job{Action: "upgrade", Snapshot: snap, PreviousVersion: previous, Stage: "committed"})
	if err := m.start(ctx, p, "", true); err != nil {
		_ = m.sup.Stop(slug)
		_ = backup.Restore(m.projectDir(slug), snap)
		p.Version = previous
		p.DesiredState = "running"
		if uerr := m.store.UpdateProject(p); uerr != nil {
			return View{}, uerr
		}
		clearJob(m.projectDir(slug))
		_ = m.start(ctx, p, "", false)
		return View{}, fail(500, "upgrade failed and the previous version was restored: %s", err.Error())
	}
	clearJob(m.projectDir(slug))
	m.audit("project.upgrade", slug, previous+" -> "+version)
	p, _ = m.store.GetProject(slug)
	return m.view(p), nil
}

func (m *Manager) Releases(ctx context.Context) ([]releases.Release, error) {
	return m.rel.List(ctx)
}

func (m *Manager) waitBackup(ctx context.Context, slug, name string) (string, error) {
	path := filepath.Join(m.projectDir(slug), "pb_data", "backups", name)
	deadline := time.Now().Add(30 * time.Minute)
	var last int64 = -1
	var stable time.Time
	for time.Now().Before(deadline) {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			if st.Size() == last {
				if stable.IsZero() {
					stable = time.Now()
				}
				if time.Since(stable) >= time.Second {
					return path, nil
				}
			} else {
				last = st.Size()
				stable = time.Time{}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("timed out waiting for %s", name)
}

func sanitizeBackupName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.TrimSuffix(name, ".zip")
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	name = strings.Trim(b.String(), "-_")
	if name == "" {
		name = "myopenbase-" + time.Now().UTC().Format("20060102-150405")
	}
	if len(name) > 70 {
		name = name[:70]
	}
	name += ".zip"
	if !backupName.MatchString(name) {
		name = "myopenbase-" + time.Now().UTC().Format("20060102-150405") + ".zip"
	}
	return name
}

func (m *Manager) withChecks(slug string, list []pbclient.Backup) []pbclient.Backup {
	checks, err := m.store.BackupChecks(slug)
	if err != nil || len(checks) == 0 {
		return list
	}
	for i := range list {
		if item, ok := checks[list[i].Key]; ok {
			good := item.OK
			list[i].Checked = &good
			list[i].CheckDetail = item.Detail
		}
	}
	return list
}

func safeKey(key string) error {
	if key == "" || key != filepath.Base(key) || strings.Contains(key, "..") {
		return fail(400, "invalid backup name")
	}
	return nil
}

func versionOlder(next, current string) bool {
	left := versionParts(next)
	right := versionParts(current)
	n := len(left)
	if len(right) > n {
		n = len(right)
	}
	for i := 0; i < n; i++ {
		a, b := 0, 0
		if i < len(left) {
			a = left[i]
		}
		if i < len(right) {
			b = right[i]
		}
		if a < b {
			return true
		}
		if a > b {
			return false
		}
	}
	return false
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out []int
	for _, part := range strings.Split(v, ".") {
		n := 0
		for _, r := range part {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out
}
