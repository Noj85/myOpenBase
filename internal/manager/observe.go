package manager

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"myopenbase/internal/notify"
	"myopenbase/internal/offsite"
	"myopenbase/internal/store"
)

type projectStats struct {
	at      time.Time
	size    int64
	backup  time.Time
	pending int
}

func (m *Manager) projectStats(slug string) projectStats {
	if v, ok := m.cache.Load(slug); ok {
		item := v.(projectStats)
		if time.Since(item.at) < 60*time.Second {
			return item
		}
	}
	dir := m.projectDir(slug)
	item := projectStats{
		at:      time.Now(),
		size:    dirSize(dir),
		backup:  newestBackup(filepath.Join(dir, "pb_data", "backups")),
		pending: countDrafts(filepath.Join(dir, "pb_migrations_draft")),
	}
	m.cache.Store(slug, item)
	return item
}

func newestBackup(dir string) time.Time {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}
	}
	var latest time.Time
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

func countDrafts(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".js") {
			n++
		}
	}
	return n
}

func colorOr(color string) string {
	switch color {
	case "blue", "moss", "rust", "plum", "ochre", "teal":
		return color
	default:
		return "ochre"
	}
}

func backupOverdue(cron string, last, created, now time.Time) bool {
	window := time.Duration(0)
	switch intervalForCron(strings.TrimSpace(cron)) {
	case "daily":
		window = 26 * time.Hour
	case "weekly":
		window = 8 * 24 * time.Hour
	case "two_weeks":
		window = 16 * 24 * time.Hour
	case "monthly":
		window = 32 * 24 * time.Hour
	case "three_months":
		window = 95 * 24 * time.Hour
	case "six_months":
		window = 190 * 24 * time.Hour
	case "yearly":
		window = 370 * 24 * time.Hour
	default:
		return false
	}
	if last.IsZero() {
		return now.Sub(created) > window
	}
	return now.Sub(last) > window
}

func diskTight(path string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return false
	}
	return uint64(st.Bavail)*100/uint64(st.Blocks) < 15
}

func (m *Manager) observeLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	m.observe(context.Background())
	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			m.observe(context.Background())
		}
	}
}

func (m *Manager) observe(ctx context.Context) {
	if diskTight(m.cfg.DataDir) {
		_ = m.notify(ctx, "disk", "Free disk space on this server is under 15 percent.")
	}
	projects, err := m.store.ListProjects()
	if err != nil {
		return
	}
	for _, p := range projects {
		info := m.sup.Info(p.Slug)
		if p.DesiredState == "running" && !info.Running {
			_ = m.notify(ctx, "stop:"+p.Slug, p.Name+" stopped by itself.")
		}
		if info.Problem {
			_ = m.notify(ctx, "problem:"+p.Slug, p.Name+" needs attention.")
		}
		stats := m.projectStats(p.Slug)
		if backupOverdue(p.BackupCron, stats.backup, p.CreatedAt, time.Now()) {
			_ = m.notify(ctx, "overdue:"+p.Slug, "An automatic copy of "+p.Name+" is overdue.")
		}
		checks, err := m.store.BackupChecks(p.Slug)
		if err == nil {
			for _, check := range checks {
				if !check.OK {
					_ = m.notify(ctx, "check:"+p.Slug, "A copy of "+p.Name+" could not be read.")
					break
				}
			}
		}
	}
	if err := m.syncOffsite(ctx); err != nil {
		_ = m.notify(ctx, "offsite", "An off-site copy failed: "+err.Error())
	}
}

func (m *Manager) notify(ctx context.Context, event, message string) error {
	raw, err := m.store.GetNotify()
	if err != nil {
		return err
	}
	settings := notify.Settings{Webhook: raw.Webhook, Host: raw.SMTPHost, Port: raw.SMTPPort, User: raw.SMTPUser, From: raw.SMTPFrom, To: raw.SMTPTo}
	if len(raw.SMTPPasswordEnc) > 0 {
		settings.Password, err = m.box.Decrypt(raw.SMTPPasswordEnc)
		if err != nil {
			return err
		}
	}
	return notify.Send(ctx, time.Now(), settings, event, message, m.store.NoticeAllowed, m.store.MarkNotice)
}

func (m *Manager) syncOffsite(ctx context.Context) error {
	settings, err := m.store.GetOffsite()
	if err != nil || settings.Endpoint == "" || settings.Bucket == "" || len(settings.SecretEnc) == 0 {
		return nil
	}
	secret, err := m.box.Decrypt(settings.SecretEnc)
	if err != nil {
		return err
	}
	bucket, err := offsite.NewS3(settings.Endpoint, settings.Region, settings.AccessKey, secret, settings.Bucket, settings.UseSSL)
	if err != nil {
		return err
	}
	return m.syncBucket(ctx, bucket, settings.Prefix)
}

func (m *Manager) syncBucket(ctx context.Context, bucket offsite.Bucket, prefix string) error {
	projects, err := m.store.ListProjects()
	if err != nil {
		return err
	}
	var locals []offsite.Local
	var remotes []offsite.Remote
	for _, p := range projects {
		checks, err := m.store.BackupChecks(p.Slug)
		if err != nil {
			return err
		}
		dir := filepath.Join(m.projectDir(p.Slug), "pb_data", "backups")
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, entry := range entries {
			check, ok := checks[entry.Name()]
			if !ok || !check.OK || entry.IsDir() {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			locals = append(locals, offsite.Local{Project: p.Slug, Key: entry.Name(), Path: filepath.Join(dir, entry.Name()), Mod: info.ModTime()})
		}
		copies, err := m.store.ListOffsiteCopies(p.Slug)
		if err != nil {
			return err
		}
		for _, copy := range copies {
			remotes = append(remotes, offsite.Remote{Project: copy.Project, Key: copy.Key, RemoteKey: copy.RemoteKey, Mod: copy.Uploaded})
		}
	}
	uploaded, removed, err := offsite.Sync(ctx, bucket, prefix, locals, remotes)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, item := range uploaded {
		if err := m.store.SaveOffsiteCopy(store.OffsiteCopy{Project: item.Project, Key: item.Key, RemoteKey: item.RemoteKey, OK: true, Uploaded: now}); err != nil {
			return err
		}
	}
	for _, item := range removed {
		if err := m.store.DeleteOffsiteCopy(item.Project, item.Key); err != nil {
			return err
		}
	}
	return nil
}

// OffsiteView is the bucket form. The secret itself is never returned.
type OffsiteView struct {
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	Prefix    string `json:"prefix"`
	AccessKey string `json:"accessKey"`
	Secret    string `json:"secret,omitempty"`
	SecretSet bool   `json:"secretSet"`
	UseSSL    bool   `json:"useSSL"`
}

func (m *Manager) Offsite() (OffsiteView, error) {
	item, err := m.store.GetOffsite()
	if err != nil {
		return OffsiteView{}, err
	}
	return OffsiteView{Endpoint: item.Endpoint, Bucket: item.Bucket, Region: item.Region, Prefix: item.Prefix, AccessKey: item.AccessKey, SecretSet: len(item.SecretEnc) > 0, UseSSL: item.UseSSL}, nil
}

func (m *Manager) SaveOffsite(in OffsiteView) error {
	current, err := m.store.GetOffsite()
	if err != nil {
		return err
	}
	secret := current.SecretEnc
	if strings.TrimSpace(in.Secret) != "" {
		secret, err = m.box.Encrypt(strings.TrimSpace(in.Secret))
		if err != nil {
			return err
		}
	}
	return m.store.SaveOffsite(store.OffsiteSettings{
		Endpoint: strings.TrimSpace(in.Endpoint), Bucket: strings.TrimSpace(in.Bucket), Region: strings.TrimSpace(in.Region),
		Prefix: strings.TrimSpace(in.Prefix), AccessKey: strings.TrimSpace(in.AccessKey), SecretEnc: secret, UseSSL: in.UseSSL,
	})
}

func (m *Manager) TestOffsite(ctx context.Context) error {
	settings, err := m.store.GetOffsite()
	if err != nil {
		return err
	}
	if settings.Endpoint == "" || settings.Bucket == "" || len(settings.SecretEnc) == 0 {
		return fail(400, "add the bucket address, name, and secret first")
	}
	secret, err := m.box.Decrypt(settings.SecretEnc)
	if err != nil {
		return err
	}
	bucket, err := offsite.NewS3(settings.Endpoint, settings.Region, settings.AccessKey, secret, settings.Bucket, settings.UseSSL)
	if err != nil {
		return fail(400, "%s", err.Error())
	}
	key := strings.Trim(settings.Prefix, "/") + "/myopenbase-test.txt"
	key = strings.TrimPrefix(key, "/")
	body := strings.NewReader("ok")
	if err := bucket.Put(ctx, key, body, 2); err != nil {
		return fail(502, "could not reach the bucket: %s", err.Error())
	}
	rc, err := bucket.Get(ctx, key)
	if err != nil {
		return fail(502, "could not read the test file back: %s", err.Error())
	}
	rc.Close()
	if err := bucket.Delete(ctx, key); err != nil {
		return fail(502, "the test file was written but could not be removed: %s", err.Error())
	}
	return nil
}

func (m *Manager) FetchOffsite(ctx context.Context, slug, key string) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	if err := safeKey(key); err != nil {
		return err
	}
	copies, err := m.store.ListOffsiteCopies(p.Slug)
	if err != nil {
		return err
	}
	var remote string
	for _, copy := range copies {
		if copy.Key == key && copy.OK {
			remote = copy.RemoteKey
		}
	}
	if remote == "" {
		return fail(404, "that copy is not off the server")
	}
	settings, err := m.store.GetOffsite()
	if err != nil {
		return err
	}
	secret, err := m.box.Decrypt(settings.SecretEnc)
	if err != nil {
		return err
	}
	bucket, err := offsite.NewS3(settings.Endpoint, settings.Region, settings.AccessKey, secret, settings.Bucket, settings.UseSSL)
	if err != nil {
		return err
	}
	rc, err := bucket.Get(ctx, remote)
	if err != nil {
		return fail(502, "%s", err.Error())
	}
	defer rc.Close()
	dir := filepath.Join(m.projectDir(p.Slug), "pb_data", "backups")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	dest := filepath.Join(dir, key)
	tmp := dest + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, rc)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	return m.recordCheck(p.Slug, key, dest)
}

type NotifyView struct {
	Webhook     string `json:"webhook"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Password    string `json:"password,omitempty"`
	PasswordSet bool   `json:"passwordSet"`
	From        string `json:"from"`
	To          string `json:"to"`
}

func (m *Manager) NotifySettings() (NotifyView, error) {
	item, err := m.store.GetNotify()
	if err != nil {
		return NotifyView{}, err
	}
	if item.SMTPPort == 0 {
		item.SMTPPort = 587
	}
	return NotifyView{Webhook: item.Webhook, Host: item.SMTPHost, Port: item.SMTPPort, User: item.SMTPUser, PasswordSet: len(item.SMTPPasswordEnc) > 0, From: item.SMTPFrom, To: item.SMTPTo}, nil
}

func (m *Manager) SaveNotify(in NotifyView) error {
	current, err := m.store.GetNotify()
	if err != nil {
		return err
	}
	secret := current.SMTPPasswordEnc
	if strings.TrimSpace(in.Password) != "" {
		secret, err = m.box.Encrypt(strings.TrimSpace(in.Password))
		if err != nil {
			return err
		}
	}
	port := in.Port
	if port == 0 {
		port = 587
	}
	return m.store.SaveNotify(store.NotifySettings{
		Webhook: strings.TrimSpace(in.Webhook), SMTPHost: strings.TrimSpace(in.Host), SMTPPort: port,
		SMTPUser: strings.TrimSpace(in.User), SMTPPasswordEnc: secret, SMTPFrom: strings.TrimSpace(in.From), SMTPTo: strings.TrimSpace(in.To),
	})
}
