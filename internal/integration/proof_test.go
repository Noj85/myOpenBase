//go:build integration

package integration

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myopenbase/internal/offsite"
)

func TestFailedApplyLeavesTheProjectRunning(t *testing.T) {
	app, client, base, _ := bootProject(t, "still-up", 28000)
	defer app.Close()
	name := createMigration(t, client, base, "still-up", "boom", "migrate((app) => { throw new Error(\"boom\") }, (app) => {})\n")
	res := raw(t, client, base, http.MethodPost, "/api/projects/still-up/migrations/apply", `{}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode < 400 || !strings.Contains(string(body), "restored") {
		t.Fatalf("apply: %d %s", res.StatusCode, body)
	}
	view := mustOK(t, client, base, http.MethodGet, "/api/projects/still-up", "")
	if strings.Contains(view, `"status":"stopped"`) || strings.Contains(view, `"status":"failed"`) {
		t.Fatalf("project should still be running: %s", view)
	}
	waitStatus(t, client, base, "still-up", "running")
	draft := filepath.Join(app.Config.DataDir, "projects", "still-up", "pb_migrations_draft", name)
	if !fileExists(draft) {
		t.Fatal("failed migration should be back in drafts")
	}
}

func TestFailedVersionChangeKeepsTheProject(t *testing.T) {
	app, client, base, _ := bootProject(t, "stay-put", 30000)
	defer app.Close()
	down := raw(t, client, base, http.MethodPost, "/api/projects/stay-put/upgrade", `{"version":"0.22.0","confirm":"stay-put"}`)
	downBody, _ := io.ReadAll(down.Body)
	down.Body.Close()
	if down.StatusCode != http.StatusBadRequest || !strings.Contains(string(downBody), "downgrade") {
		t.Fatalf("downgrade: %d %s", down.StatusCode, downBody)
	}
	res := raw(t, client, base, http.MethodPost, "/api/projects/stay-put/upgrade", `{"version":"9.9.9","confirm":"stay-put","confirmVersion":"9.9.9"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode < 400 {
		t.Fatalf("bad version was accepted: %s", body)
	}
	view := mustOK(t, client, base, http.MethodGet, "/api/projects/stay-put", "")
	if !strings.Contains(view, `"version":"0.40.6"`) || !strings.Contains(view, `"status":"running"`) {
		t.Fatalf("project changed: %s", view)
	}
	_ = app
}

func TestUploadThenRestore(t *testing.T) {
	app, client, base, _ := bootProject(t, "upload-me", 32000)
	defer app.Close()
	sqlExec(t, client, base, "upload-me", `CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (body) VALUES ('row-a')`, true)
	mustOK(t, client, base, http.MethodPost, "/api/projects/upload-me/backups", `{"name":"before-row-b.zip"}`)
	zipPath := filepath.Join(app.Config.DataDir, "projects", "upload-me", "pb_data", "backups", "before-row-b.zip")
	waitFile(t, zipPath)
	payload, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/api/projects/upload-me/backups/upload?name=uploaded.zip", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-MyOpenBase-Request", "1")
	req.Header.Set("Content-Type", "application/zip")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode >= 300 {
		t.Fatalf("upload %d %s", res.StatusCode, resBody)
	}
	sqlExec(t, client, base, "upload-me", `INSERT INTO notes (body) VALUES ('row-b')`, true)
	mustOK(t, client, base, http.MethodPost, "/api/projects/upload-me/backups/uploaded.zip/restore", `{"confirm":"upload-me"}`)
	waitStatus(t, client, base, "upload-me", "running")
	rows := mustOK(t, client, base, http.MethodPost, "/api/projects/upload-me/sql", `{"sql":"SELECT body FROM notes ORDER BY id","database":"data"}`)
	if !strings.Contains(rows, "row-a") || strings.Contains(rows, "row-b") {
		t.Fatalf("uploaded copy did not restore: %s", rows)
	}
}

func TestOffsiteRoundTripUsesTheFake(t *testing.T) {
	app, client, base, _ := bootProject(t, "offsite-me", 34000)
	defer app.Close()
	mustOK(t, client, base, http.MethodPost, "/api/projects/offsite-me/backups", `{"name":"round-trip.zip"}`)
	zipPath := filepath.Join(app.Config.DataDir, "projects", "offsite-me", "pb_data", "backups", "round-trip.zip")
	waitFile(t, zipPath)
	payload, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	bucket := offsite.FS{Dir: t.TempDir()}
	key := "myopenbase/offsite-me/round-trip.zip"
	if err := bucket.Put(context.Background(), key, bytes.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	rc, err := bucket.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("fake bucket returned %d bytes, want %d", len(got), len(payload))
	}
}
