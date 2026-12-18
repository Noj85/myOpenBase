package manager

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"myopenbase/internal/config"
	"myopenbase/internal/hookfiles"
	"myopenbase/internal/instance"
	"myopenbase/internal/pbclient"
	"myopenbase/internal/releases"
	"myopenbase/internal/secrets"
	"myopenbase/internal/store"
)

// Error is a user-facing failure with an HTTP status.
type Error struct {
	Status   int
	Msg      string
	Output   string
	Snapshot string
	Restored bool
}

func (e *Error) Error() string { return e.Msg }

func fail(status int, format string, args ...any) *Error {
	return &Error{Status: status, Msg: fmt.Sprintf(format, args...)}
}

// View is the project payload returned to the UI.
type View struct {
	Slug              string    `json:"slug"`
	Name              string    `json:"name"`
	Environment       string    `json:"environment"`
	Version           string    `json:"version"`
	Port              int       `json:"port"`
	Status            string    `json:"status"`
	URL               string    `json:"url"`
	DashboardURL      string    `json:"dashboardUrl"`
	SuperuserEmail    string    `json:"superuserEmail"`
	Automigrate       bool      `json:"automigrate"`
	DiskBytes         int64     `json:"diskBytes"`
	CreatedAt         time.Time `json:"createdAt"`
	UptimeSeconds     int64     `json:"uptimeSeconds"`
	LastError         string    `json:"lastError,omitempty"`
	Healthy           bool      `json:"healthy"`
	PID               int       `json:"pid,omitempty"`
	TestedVersion     bool      `json:"testedVersion"`
	Color             string    `json:"color"`
	LastBackupAt      time.Time `json:"lastBackupAt,omitzero"`
	BackupOverdue     bool      `json:"backupOverdue"`
	Problem           bool      `json:"problem"`
	PendingMigrations int       `json:"pendingMigrations"`
}

// Credentials are revealed on demand.
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	URL      string `json:"url"`
}

// ExecOutcome is a write-mode SQL result.
type ExecOutcome struct {
	DryRun     bool     `json:"dryRun"`
	RolledBack bool     `json:"rolledBack"`
	Warnings   []string `json:"warnings"`
	Results    []struct {
		Index        int   `json:"index"`
		RowsAffected int64 `json:"rowsAffected"`
	} `json:"results"`
}

// MigrateOutcome is the result of apply or rollback.
type MigrateOutcome struct {
	Output   string `json:"output"`
	Snapshot string `json:"snapshot"`
	Restored bool   `json:"restored"`
	OK       bool   `json:"ok"`
}

// Manager owns project lifecycle.
type Manager struct {
	cfg      config.Config
	store    *store.Store
	box      *secrets.Box
	sup      *instance.Supervisor
	rel      *releases.Cache
	log      *slog.Logger
	locks    sync.Map
	cache    sync.Map
	stop     chan struct{}
	stopOnce sync.Once
}

func New(cfg config.Config, st *store.Store, box *secrets.Box, sup *instance.Supervisor, rel *releases.Cache) *Manager {
	m := &Manager{cfg: cfg, store: st, box: box, sup: sup, rel: rel, log: slog.Default(), stop: make(chan struct{})}
	go m.trashLoop()
	go m.observeLoop()
	return m
}

func (m *Manager) lock(slug string) func() {
	v, _ := m.locks.LoadOrStore(slug, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (m *Manager) projectDir(slug string) string {
	return filepath.Join(m.cfg.DataDir, "projects", slug)
}

func (m *Manager) audit(action, slug, detail string) {
	_ = m.store.AddAudit(action, slug, detail)
}

// Route resolves a public host slug to a loopback upstream.
func (m *Manager) Route(slug string) (upstream string, running bool, ok bool) {
	p, err := m.store.GetProject(slug)
	if err != nil || !p.DeletedAt.IsZero() {
		return "", false, false
	}
	info := m.sup.Info(slug)
	return fmt.Sprintf("http://127.0.0.1:%d", p.Port), info.Running, true
}

func (m *Manager) List(ctx context.Context) ([]View, error) {
	projects, err := m.store.ListProjects()
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(projects))
	for _, p := range projects {
		out = append(out, m.view(p))
	}
	return out, nil
}

func (m *Manager) Get(slug string) (View, error) {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	p, err := m.store.GetProject(slug)
	if err != nil || !p.DeletedAt.IsZero() {
		return View{}, fail(404, "project not found")
	}
	return m.view(p), nil
}

func (m *Manager) view(p store.Project) View {
	info := m.sup.Info(p.Slug)
	status := "stopped"
	switch {
	case info.Running && info.Healthy:
		status = "running"
	case info.Running:
		status = "starting"
	case p.DesiredState != "stopped" && p.LastError != "":
		status = "failed"
	}
	var uptime int64
	if info.Running && !info.StartedAt.IsZero() {
		uptime = int64(time.Since(info.StartedAt).Seconds())
	}
	tested := false
	for _, v := range releases.TestedVersions {
		if v == p.Version {
			tested = true
		}
	}
	stats := m.projectStats(p.Slug)
	return View{
		Slug: p.Slug, Name: p.Name, Environment: p.Environment, Version: p.Version, Port: p.Port,
		Status: status, URL: m.cfg.ProjectURL(p.Slug), DashboardURL: m.cfg.ProjectURL(p.Slug) + "/_/",
		SuperuserEmail: p.SuperuserEmail, Automigrate: p.Automigrate, DiskBytes: stats.size,
		CreatedAt: p.CreatedAt, UptimeSeconds: uptime, LastError: p.LastError, Healthy: info.Healthy,
		PID: info.PID, TestedVersion: tested, Color: colorOr(p.Color), Problem: info.Problem,
		LastBackupAt: stats.backup, PendingMigrations: stats.pending,
		BackupOverdue: backupOverdue(p.BackupCron, stats.backup, p.CreatedAt, time.Now()),
	}
}

func (m *Manager) SetColor(slug, color string) (View, error) {
	if _, err := m.must(slug); err != nil {
		return View{}, err
	}
	if err := m.store.SetColor(slug, color); err != nil {
		return View{}, err
	}
	return m.Get(slug)
}

func (m *Manager) Disk() (free uint64, tight bool) {
	free, _ = freeBytes(m.cfg.DataDir)
	return free, diskTight(m.cfg.DataDir)
}

type CreateInput struct {
	Name        string
	Slug        string
	Environment string
	Version     string
	Color       string
}

func (m *Manager) Create(ctx context.Context, in CreateInput) (View, error) {
	slug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	env, err := NormalizeEnv(in.Environment)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	version := in.Version
	if strings.TrimSpace(version) == "" {
		version = releases.DefaultVersion
	}
	version, err = NormalizeVersion(version)
	if err != nil {
		return View{}, fail(400, "%s", err.Error())
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 80 {
		return View{}, fail(400, "give the project a name")
	}
	if existing, err := m.store.GetProject(slug); err == nil {
		if !existing.DeletedAt.IsZero() {
			return View{}, fail(409, "%s is in Recently deleted. Bring it back or delete it forever before reusing the name", slug)
		}
		return View{}, fail(409, "a project named %s already exists", slug)
	}
	unlock := m.lock(slug)
	defer unlock()
	return m.createAt(ctx, slug, name, env, version, "", in.Color)
}

func (m *Manager) createAt(ctx context.Context, slug, name, env, version, copyFrom, color string) (View, error) {
	binary, err := m.rel.Ensure(ctx, version)
	if err != nil {
		return View{}, fail(502, "could not download PocketBase %s: %s", version, err.Error())
	}
	port, err := m.store.AllocatePort(m.cfg.PortStart, m.cfg.PortEnd)
	if err != nil {
		return View{}, fail(500, "%s", err.Error())
	}
	dir := m.projectDir(slug)
	for _, sub := range []string{"pb_data", "pb_hooks", "pb_migrations", "pb_migrations_draft", "pb_public", "snapshots"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			return View{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "pb_hooks", "_studio.pb.js"), []byte(hookfiles.StudioJS), 0o640); err != nil {
		return View{}, err
	}
	password, err := randomPassword()
	if err != nil {
		return View{}, err
	}
	secret, err := randomPassword()
	if err != nil {
		return View{}, err
	}
	email := fmt.Sprintf("admin+%s@example.com", slug)
	if copyFrom != "" {
		if err := copyTree(filepath.Join(m.projectDir(copyFrom), "pb_migrations"), filepath.Join(dir, "pb_migrations")); err != nil {
			return View{}, err
		}
		if err := copyTree(filepath.Join(m.projectDir(copyFrom), "pb_public"), filepath.Join(dir, "pb_public")); err != nil {
			return View{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, "pb_hooks", "_studio.pb.js"), []byte(hookfiles.StudioJS), 0o640); err != nil {
			return View{}, err
		}
	}
	passEnc, err := m.box.Encrypt(password)
	if err != nil {
		return View{}, err
	}
	secretEnc, err := m.box.Encrypt(secret)
	if err != nil {
		return View{}, err
	}
	now := time.Now().UTC()
	project := store.Project{
		Slug: slug, Name: name, Environment: env, Version: version, Port: port,
		SuperuserEmail: email, SuperuserPasswordEnc: passEnc, HookSecretEnc: secretEnc,
		DesiredState: "running", CreatedAt: now, UpdatedAt: now, Color: color,
	}
	if err := m.store.InsertProject(project); err != nil {
		os.RemoveAll(dir)
		return View{}, err
	}
	out, err := m.runPB(ctx, binary, dir, "", "superuser", "upsert", email, password)
	if err != nil {
		detail := strings.TrimSpace(out)
		if detail == "" {
			detail = err.Error()
		}
		project.LastError = detail
		project.DesiredState = "stopped"
		if uerr := m.store.UpdateProject(project); uerr != nil {
			return View{}, uerr
		}
		return View{}, fail(500, "could not create the superuser: %s", detail)
	}
	if err := m.start(ctx, project, secret, true); err != nil {
		return View{}, err
	}
	m.audit("project.create", slug, name)
	fresh, _ := m.store.GetProject(slug)
	return m.view(fresh), nil
}

func (m *Manager) start(ctx context.Context, project store.Project, secret string, wait bool) error {
	binary, err := m.rel.Ensure(ctx, project.Version)
	if err != nil {
		return fail(502, "could not download PocketBase %s: %s", project.Version, err.Error())
	}
	if secret == "" {
		secret, err = m.box.Decrypt(project.HookSecretEnc)
		if err != nil {
			return err
		}
	}
	_ = os.WriteFile(filepath.Join(m.projectDir(project.Slug), "pb_hooks", "_studio.pb.js"), []byte(hookfiles.StudioJS), 0o640)
	spec := instance.Spec{
		Slug: project.Slug, Binary: binary, Port: project.Port, ProjectDir: m.projectDir(project.Slug),
		HookSecret: secret, Automigrate: project.Automigrate, AutoRestart: true,
		OnGiveUp: func(err error) {
			p, e := m.store.GetProject(project.Slug)
			if e != nil {
				return
			}
			p.LastError = err.Error()
			if e := m.store.UpdateProject(p); e != nil {
				m.log.Error("save project", "slug", project.Slug, "err", e)
			}
		},
	}
	if err := m.sup.Start(spec); err != nil {
		return fail(500, "%s", err.Error())
	}
	project.DesiredState = "running"
	project.LastError = ""
	if err := m.store.UpdateProject(project); err != nil {
		return err
	}
	if !wait {
		return nil
	}
	if err := m.waitHealthy(ctx, project.Port); err != nil {
		_ = m.sup.Stop(project.Slug)
		project.DesiredState = "stopped"
		project.LastError = err.Error()
		if uerr := m.store.UpdateProject(project); uerr != nil {
			return uerr
		}
		logs := m.sup.Logs(project.Slug)
		tail := ""
		if len(logs) > 0 {
			tail = logs[len(logs)-1].Text
		}
		return fail(500, "PocketBase did not start. %s", tail)
	}
	if err := m.configure(ctx, project); err != nil {
		m.log.Warn("instance settings", "slug", project.Slug, "err", err)
		project.LastError = "running, but settings were not updated: " + err.Error()
		if uerr := m.store.UpdateProject(project); uerr != nil {
			return uerr
		}
	}
	return nil
}

func (m *Manager) configure(ctx context.Context, project store.Project) error {
	client, _, err := m.client(project)
	if err != nil {
		return err
	}
	settings, err := client.GetSettings(ctx)
	if err != nil {
		return err
	}
	meta, _ := settings["meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["appName"] = project.Name
	meta["appURL"] = m.cfg.ProjectURL(project.Slug)
	body := map[string]any{
		"meta": meta,
		"trustedProxy": map[string]any{
			"headers":       []string{"X-Forwarded-For"},
			"useLeftmostIP": false,
		},
	}
	return client.PatchSettings(ctx, body)
}

func (m *Manager) waitHealthy(ctx context.Context, port int) error {
	deadline := time.Now().Add(45 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d/api/health", port)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		res, err := client.Do(req)
		if err == nil && res.StatusCode < 300 {
			res.Body.Close()
			return nil
		}
		if res != nil {
			res.Body.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(350 * time.Millisecond):
		}
	}
	return errors.New("timed out waiting for PocketBase")
}

func (m *Manager) Start(ctx context.Context, slug string) (View, error) {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return View{}, err
	}
	if m.sup.Info(slug).Running {
		return m.view(p), nil
	}
	if err := m.start(ctx, p, "", true); err != nil {
		return View{}, err
	}
	m.audit("project.start", slug, "")
	p, _ = m.store.GetProject(slug)
	return m.view(p), nil
}

func (m *Manager) Stop(slug string) (View, error) {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return View{}, err
	}
	p.DesiredState = "stopped"
	if err := m.store.UpdateProject(p); err != nil {
		return View{}, err
	}
	if err := m.sup.Stop(slug); err != nil {
		return View{}, err
	}
	m.audit("project.stop", slug, "")
	return m.view(p), nil
}

func (m *Manager) Restart(ctx context.Context, slug string) (View, error) {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return View{}, err
	}
	_ = m.sup.Stop(slug)
	if err := m.start(ctx, p, "", true); err != nil {
		return View{}, err
	}
	m.audit("project.restart", slug, "")
	p, _ = m.store.GetProject(slug)
	return m.view(p), nil
}

func (m *Manager) Delete(slug, confirm string) error {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return fail(400, "%s", err.Error())
	}
	if confirm != slug {
		return fail(400, "type the project name to confirm")
	}
	unlock := m.lock(slug)
	defer unlock()
	if _, err := m.must(slug); err != nil {
		return err
	}
	_ = m.sup.Stop(slug)
	stamp := time.Now().UTC().Format("20060102T150405Z")
	dest := filepath.Join(m.cfg.DataDir, "trash", slug+"-"+stamp)
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return err
	}
	if err := os.Rename(m.projectDir(slug), dest); err != nil {
		return err
	}
	if err := m.store.MarkDeleted(slug, dest, time.Now().UTC()); err != nil {
		return err
	}
	m.audit("project.delete", slug, dest)
	return nil
}

func (m *Manager) Resume(ctx context.Context) {
	projects, err := m.store.ListProjects()
	if err != nil {
		m.log.Error("resume", "err", err)
		return
	}
	sem := make(chan struct{}, 3)
	for _, p := range projects {
		if p.DesiredState == "stopped" {
			continue
		}
		p := p
		sem <- struct{}{}
		if p.DesiredState == "maintenance" {
			go func() {
				defer func() { <-sem }()
				m.finishOrUndo(ctx, p)
			}()
			continue
		}
		go func() {
			defer func() { <-sem }()
			unlock := m.lock(p.Slug)
			defer unlock()
			if err := m.start(ctx, p, "", true); err != nil {
				m.log.Error("resume project", "slug", p.Slug, "err", err)
			}
		}()
	}
}

func (m *Manager) Shutdown() {
	m.stopOnce.Do(func() { close(m.stop) })
	m.sup.StopAll()
}

func (m *Manager) Credentials(slug string) (Credentials, error) {
	p, err := m.must(slug)
	if err != nil {
		return Credentials{}, err
	}
	password, err := m.box.Decrypt(p.SuperuserPasswordEnc)
	if err != nil {
		return Credentials{}, err
	}
	m.audit("project.credentials", slug, "revealed")
	return Credentials{Email: p.SuperuserEmail, Password: password, URL: m.cfg.ProjectURL(p.Slug)}, nil
}

func (m *Manager) Logs(slug string) ([]instance.Line, error) {
	if _, err := m.must(slug); err != nil {
		return nil, err
	}
	lines := m.sup.Logs(slug)
	if len(lines) == 0 {
		lines = instance.ReadTail(filepath.Join(m.projectDir(slug), "logs", "pocketbase.log"), 1000)
	}
	if lines == nil {
		lines = []instance.Line{}
	}
	return lines, nil
}

func (m *Manager) SubscribeLogs(slug string) ([]instance.Line, <-chan instance.Line, func(), error) {
	if _, err := m.must(slug); err != nil {
		return nil, nil, nil, err
	}
	existing, ch, cancel, ok := m.sup.Subscribe(slug)
	if !ok {
		if existing == nil {
			existing = []instance.Line{}
		}
		return existing, nil, func() {}, nil
	}
	return existing, ch, cancel, nil
}

func (m *Manager) must(slug string) (store.Project, error) {
	normalized, err := NormalizeSlug(slug)
	if err != nil {
		return store.Project{}, fail(400, "%s", err.Error())
	}
	p, err := m.store.GetProject(normalized)
	if err != nil || !p.DeletedAt.IsZero() {
		return store.Project{}, fail(404, "project not found")
	}
	return p, nil
}

func (m *Manager) runPB(ctx context.Context, binary, projectDir, secret string, args ...string) (string, error) {
	base := []string{
		"--dir", filepath.Join(projectDir, "pb_data"),
		"--hooksDir", filepath.Join(projectDir, "pb_hooks"),
		"--migrationsDir", filepath.Join(projectDir, "pb_migrations"),
		"--publicDir", filepath.Join(projectDir, "pb_public"),
	}
	// PocketBase is started with Dir set to the project folder. A relative
	// binary path would then be resolved inside that folder and fail.
	if abs, err := filepath.Abs(binary); err == nil {
		binary = abs
	}
	cmd := exec.CommandContext(ctx, binary, append(base, args...)...)
	cmd.Dir = projectDir
	if len(args) >= 2 && args[0] == "migrate" && args[1] == "down" {
		cmd.Stdin = strings.NewReader("y\n")
	}
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"TMPDIR=" + os.TempDir(),
	}
	if secret != "" {
		cmd.Env = append(cmd.Env, "MYOPENBASE_HOOK_SECRET="+secret)
	}
	out, err := cmd.CombinedOutput()
	text := string(out)
	if len(text) > 16000 {
		text = text[len(text)-16000:]
	}
	return text, err
}

func (m *Manager) client(p store.Project) (*pbclient.Client, string, error) {
	password, err := m.box.Decrypt(p.SuperuserPasswordEnc)
	if err != nil {
		return nil, "", err
	}
	secret, err := m.box.Decrypt(p.HookSecretEnc)
	if err != nil {
		return nil, "", err
	}
	c := pbclient.New(fmt.Sprintf("http://127.0.0.1:%d", p.Port), p.SuperuserEmail, password)
	project := p
	c.Recover = func(ctx context.Context) error {
		return m.upsertSuperuser(ctx, project)
	}
	return c, secret, nil
}

func randomPassword() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func dirSize(root string) int64 {
	var n int64
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			n += info.Size()
		}
		return nil
	})
	return n
}

func copyTree(src, dest string) error {
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(dest, 0o750)
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", src)
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}
