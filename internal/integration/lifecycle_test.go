//go:build integration

package integration

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myopenbase/internal/app"
	"myopenbase/internal/config"
)

func TestProjectLifecycle(t *testing.T) {
	start := 22000 + (os.Getpid()%300)*20
	cfg := config.Config{
		DataDir: t.TempDir(), Domain: "localhost", Dev: true,
		HTTPAddr: "127.0.0.1:8090", PortStart: start, PortEnd: start + 15,
	}
	application := openApp(t, cfg)
	srv := httptest.NewServer(application.Handler())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 3 * time.Minute}

	token := strings.TrimSpace(mustRead(t, filepath.Join(cfg.DataDir, "setup.token")))
	mustOK(t, client, srv.URL, http.MethodPost, "/api/setup", `{"token":"`+token+`","email":"ada@example.com","password":"long-enough-password"}`)
	body := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects", `{"name":"Habits","slug":"habits","environment":"dev","version":"0.40.6"}`)
	if !strings.Contains(body, `"status":"running"`) && !strings.Contains(body, `"slug":"habits"`) {
		t.Fatalf("create: %s", body)
	}
	waitStatus(t, client, srv.URL, "habits", "running")

	probe := `CREATE TABLE studio_probe (id INTEGER PRIMARY KEY, note TEXT)`
	dry := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/sql/exec", `{"sql":"`+probe+`","commit":false}`)
	if !strings.Contains(dry, `"dryRun":true`) {
		t.Fatalf("dry run: %s", dry)
	}
	seen := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/sql", `{"sql":"SELECT name FROM sqlite_master WHERE name = 'studio_probe'","database":"data"}`)
	if strings.Contains(seen, "studio_probe") {
		t.Fatalf("dry run was committed: %s", seen)
	}
	committed := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/sql/exec", `{"sql":"`+probe+`; INSERT INTO studio_probe (note) VALUES ('ok')","commit":true}`)
	if !strings.Contains(committed, `"dryRun":false`) {
		t.Fatalf("commit: %s", committed)
	}
	rows := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/sql", `{"sql":"SELECT note FROM studio_probe","database":"data"}`)
	if !strings.Contains(rows, "ok") {
		t.Fatalf("select: %s", rows)
	}

	migration := `{"title":"probe","kind":"sql"}`
	created := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/migrations", migration)
	name := between(created, `"name":"`, `"`)
	js := "/// <reference path=\"../pb_data/types.d.ts\" />\n\nmigrate((app) => {\n  app.db().newQuery(\"CREATE TABLE IF NOT EXISTS studio_mig (id INTEGER)\").execute()\n}, (app) => {\n  app.db().newQuery(\"DROP TABLE IF EXISTS studio_mig\").execute()\n})\n"
	mustOK(t, client, srv.URL, http.MethodPut, "/api/projects/habits/migrations/"+name, `{"body":`+jsonString(js)+`}`)
	applied := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/migrations/apply", `{}`)
	if strings.Contains(applied, `"ok":false`) {
		t.Fatalf("apply: %s", applied)
	}
	migRows := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/sql", `{"sql":"SELECT name FROM sqlite_master WHERE name = 'studio_mig'","database":"data"}`)
	if !strings.Contains(migRows, "studio_mig") {
		t.Fatalf("migration did not apply: %s output %s", migRows, applied)
	}

	badName := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/migrations", `{"title":"boom","kind":"sql"}`)
	bad := between(badName, `"name":"`, `"`)
	badJS := "migrate((app) => { throw new Error(\"boom\") }, (app) => {})\n"
	mustOK(t, client, srv.URL, http.MethodPut, "/api/projects/habits/migrations/"+bad, `{"body":`+jsonString(badJS)+`}`)
	failRes := raw(t, client, srv.URL, http.MethodPost, "/api/projects/habits/migrations/apply", `{}`)
	failBody, _ := io.ReadAll(failRes.Body)
	failRes.Body.Close()
	if failRes.StatusCode < 400 || !strings.Contains(string(failBody), "restored") {
		t.Fatalf("expected failed migration, got %d %s", failRes.StatusCode, failBody)
	}
	mustOK(t, client, srv.URL, http.MethodDelete, "/api/projects/habits/migrations/"+bad, "")
	mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/start", `{}`)
	waitStatus(t, client, srv.URL, "habits", "running")

	backupRes := raw(t, client, srv.URL, http.MethodPost, "/api/projects/habits/backups", `{"name":"probe.zip"}`)
	backupBody, _ := io.ReadAll(backupRes.Body)
	backupRes.Body.Close()
	if backupRes.StatusCode >= 300 {
		view, _ := application.Manager.Get("habits")
		logs, _ := application.Manager.Logs("habits")
		t.Fatalf("backup %d %s\nview=%+v\nlogs=%v", backupRes.StatusCode, backupBody, view, logs)
	}
	waitFile(t, filepath.Join(cfg.DataDir, "projects", "habits", "pb_data", "backups", "probe.zip"))
	cloned := mustOK(t, client, srv.URL, http.MethodPost, "/api/projects/habits/clone", `{"name":"Habits copy","slug":"habits-copy","environment":"staging"}`)
	if !strings.Contains(cloned, `"slug":"habits-copy"`) {
		t.Fatalf("clone: %s", cloned)
	}

	blocked := hostReq(t, client, srv.URL, "habits.localhost", http.MethodPost, "/api/_studio/sql/exec", `{}`)
	if blocked.StatusCode != http.StatusForbidden {
		b, _ := io.ReadAll(blocked.Body)
		t.Fatalf("studio route status %d %s", blocked.StatusCode, b)
	}
	blocked.Body.Close()
	health := hostReq(t, client, srv.URL, "habits.localhost", http.MethodGet, "/api/health", "")
	if health.StatusCode != 200 {
		b, _ := io.ReadAll(health.Body)
		t.Fatalf("proxied health %d %s", health.StatusCode, b)
	}
	health.Body.Close()
	large := hostReq(t, client, srv.URL, "habits.localhost", http.MethodPost, "/api/not-a-real-route", strings.Repeat("a", 2<<20))
	if large.StatusCode == http.StatusBadGateway {
		t.Fatal("proxy rejected a large body")
	}
	large.Body.Close()

	application.Close()
	revived := openApp(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	revived.Manager.Resume(ctx)
	deadline := time.Now().Add(40 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		view, err := revived.Manager.Get("habits")
		if err == nil && view.Status == "running" {
			return
		}
		if err == nil {
			last = view.Status + " " + view.LastError
		} else {
			last = err.Error()
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("project did not resume: %s", last)
}

func openApp(t *testing.T, cfg config.Config) *app.App {
	t.Helper()
	application, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.Close)
	return application
}

func mustOK(t *testing.T, client *http.Client, base, method, path, body string) string {
	t.Helper()
	res := raw(t, client, base, method, path, body)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		t.Fatalf("%s %s -> %d %s", method, path, res.StatusCode, b)
	}
	return string(b)
}

func raw(t *testing.T, client *http.Client, base, method, path, body string) *http.Response {
	t.Helper()
	return hostReq(t, client, base, "", method, path, body)
}

func hostReq(t *testing.T, client *http.Client, base, host, method, path, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-MyOpenBase-Request", "1")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func waitStatus(t *testing.T, client *http.Client, base, slug, status string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		last = mustOK(t, client, base, http.MethodGet, "/api/projects/"+slug, "")
		if strings.Contains(last, `"status":"`+status+`"`) {
			return
		}
		time.Sleep(400 * time.Millisecond)
	}
	t.Fatalf("status did not become %s: %s", status, last)
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("missing %s", path)
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	s = s[i+len(start):]
	j := strings.Index(s, end)
	if j < 0 {
		return ""
	}
	return s[:j]
}

func jsonString(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + replacer.Replace(s) + `"`
}

func TestRestoreKeepsEarlierRowAndCopies(t *testing.T) {
	app, client, base, _ := bootProject(t, "restore-me", 24000)
	defer app.Close()
	sqlExec(t, client, base, "restore-me", `CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (body) VALUES ('row-a')`, true)
	mustOK(t, client, base, http.MethodPost, "/api/projects/restore-me/backups", `{"name":"before-row-b.zip"}`)
	sqlExec(t, client, base, "restore-me", `INSERT INTO notes (body) VALUES ('row-b')`, true)
	mustOK(t, client, base, http.MethodPost, "/api/projects/restore-me/backups/before-row-b.zip/restore", `{"confirm":"restore-me"}`)
	waitStatus(t, client, base, "restore-me", "running")
	rows := mustOK(t, client, base, http.MethodPost, "/api/projects/restore-me/sql", `{"sql":"SELECT body FROM notes ORDER BY id","database":"data"}`)
	if !strings.Contains(rows, "row-a") || strings.Contains(rows, "row-b") {
		t.Fatalf("restore did not return to the copy: %s", rows)
	}
	listed := mustOK(t, client, base, http.MethodGet, "/api/projects/restore-me/backups", "")
	if !strings.Contains(listed, "before-row-b.zip") {
		t.Fatalf("restore hid the copies: %s", listed)
	}
}

func TestRollbackIsNotReappliedOnStart(t *testing.T) {
	app, client, base, _ := bootProject(t, "rollback-me", 25000)
	defer app.Close()
	name := createMigration(t, client, base, "rollback-me", "probe", "migrate((app) => {\n  app.db().newQuery(\"CREATE TABLE IF NOT EXISTS rolled (id INTEGER)\").execute()\n}, (app) => {\n  app.db().newQuery(\"DROP TABLE IF EXISTS rolled\").execute()\n})\n")
	mustOK(t, client, base, http.MethodPost, "/api/projects/rollback-me/migrations/apply", `{}`)
	rolled := mustOK(t, client, base, http.MethodPost, "/api/projects/rollback-me/migrations/rollback", `{}`)
	if !strings.Contains(rolled, "Reverted") && !strings.Contains(rolled, name) {
		t.Fatalf("rollback output: %s", rolled)
	}
	waitStatus(t, client, base, "rollback-me", "running")
	draft := filepath.Join(app.Config.DataDir, "projects", "rollback-me", "pb_migrations_draft", name)
	live := filepath.Join(app.Config.DataDir, "projects", "rollback-me", "pb_migrations", name)
	rows := mustOK(t, client, base, http.MethodPost, "/api/projects/rollback-me/sql", `{"sql":"SELECT name FROM sqlite_master WHERE name = 'rolled'","database":"data"}`)
	if strings.Contains(rows, "rolled") {
		t.Fatalf("rollback was reapplied, file %s draft=%v live=%v: %s", name, fileExists(draft), fileExists(live), rows)
	}
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("rolled-back file should be a draft, live exists=%v", fileExists(live))
	}
	if fileExists(live) {
		t.Fatalf("rolled-back file is still in pb_migrations")
	}
}

func bootProject(t *testing.T, slug string, portBase int) (*app.App, *http.Client, string, config.Config) {
	t.Helper()
	start := portBase + (os.Getpid()%200)*10
	cfg := config.Config{
		DataDir: t.TempDir(), Domain: "localhost", Dev: true,
		HTTPAddr: "127.0.0.1:8090", PortStart: start, PortEnd: start + 8,
	}
	application := openApp(t, cfg)
	srv := httptest.NewServer(application.Handler())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 3 * time.Minute}
	token := strings.TrimSpace(mustRead(t, filepath.Join(cfg.DataDir, "setup.token")))
	mustOK(t, client, srv.URL, http.MethodPost, "/api/setup", `{"token":"`+token+`","email":"ada@example.com","password":"long-enough-password"}`)
	mustOK(t, client, srv.URL, http.MethodPost, "/api/projects", `{"name":"`+slug+`","slug":"`+slug+`","environment":"dev","version":"0.40.6"}`)
	waitStatus(t, client, srv.URL, slug, "running")
	return application, client, srv.URL, cfg
}

func sqlExec(t *testing.T, client *http.Client, base, slug, script string, commit bool) {
	t.Helper()
	flag := "false"
	if commit {
		flag = "true"
	}
	mustOK(t, client, base, http.MethodPost, "/api/projects/"+slug+"/sql/exec", `{"sql":`+jsonString(script)+`,"commit":`+flag+`}`)
}

func createMigration(t *testing.T, client *http.Client, base, slug, title, js string) string {
	t.Helper()
	created := mustOK(t, client, base, http.MethodPost, "/api/projects/"+slug+"/migrations", `{"title":"`+title+`","kind":"sql"}`)
	name := between(created, `"name":"`, `"`)
	mustOK(t, client, base, http.MethodPut, "/api/projects/"+slug+"/migrations/"+name, `{"body":`+jsonString(js)+`}`)
	return name
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDraftIsNotAppliedOnRestart(t *testing.T) {
	app, client, base, _ := bootProject(t, "draft-me", 26000)
	defer app.Close()
	name := createMigration(t, client, base, "draft-me", "drafted", "migrate((app) => {\n  app.db().newQuery(\"CREATE TABLE IF NOT EXISTS drafted (id INTEGER)\").execute()\n}, (app) => {})\n")
	draft := filepath.Join(app.Config.DataDir, "projects", "draft-me", "pb_migrations_draft", name)
	live := filepath.Join(app.Config.DataDir, "projects", "draft-me", "pb_migrations", name)
	if !fileExists(draft) || fileExists(live) {
		t.Fatalf("draft=%v live=%v", fileExists(draft), fileExists(live))
	}
	mustOK(t, client, base, http.MethodPost, "/api/projects/draft-me/restart", `{}`)
	waitStatus(t, client, base, "draft-me", "running")
	rows := mustOK(t, client, base, http.MethodPost, "/api/projects/draft-me/sql", `{"sql":"SELECT name FROM sqlite_master WHERE name = 'drafted'","database":"data"}`)
	if strings.Contains(rows, "drafted") {
		t.Fatalf("a draft ran on restart: %s", rows)
	}
}

func TestDeleteMovesToTrashAndComesBack(t *testing.T) {
	app, client, base, _ := bootProject(t, "trash-me", 27000)
	defer app.Close()
	mustOK(t, client, base, http.MethodPost, "/api/projects/trash-me/delete", `{"confirm":"trash-me"}`)
	res := raw(t, client, base, http.MethodGet, "/api/projects/trash-me", "")
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted project still visible: %d", res.StatusCode)
	}
	listed := mustOK(t, client, base, http.MethodGet, "/api/trash", "")
	if !strings.Contains(listed, "trash-me") {
		t.Fatalf("trash: %s", listed)
	}
	mustOK(t, client, base, http.MethodPost, "/api/trash/trash-me/restore", `{}`)
	mustOK(t, client, base, http.MethodPost, "/api/projects/trash-me/start", `{}`)
	waitStatus(t, client, base, "trash-me", "running")
}
