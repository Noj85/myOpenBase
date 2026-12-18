package manager

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"myopenbase/internal/backup"
	"myopenbase/internal/migrations"
	"myopenbase/internal/sqliteutil"

	_ "modernc.org/sqlite"
)

func (m *Manager) Migrations(slug string) ([]migrations.Item, error) {
	p, err := m.must(slug)
	if err != nil {
		return nil, err
	}
	applied, err := m.appliedSet(p.Slug)
	if err != nil {
		return nil, fail(500, "could not read which migrations have run")
	}
	return migrations.List(m.projectDir(p.Slug), applied)
}

func (m *Manager) Migration(slug, name string) (migrations.Item, error) {
	p, err := m.must(slug)
	if err != nil {
		return migrations.Item{}, err
	}
	body, err := migrations.Read(m.projectDir(p.Slug), name)
	if err != nil {
		return migrations.Item{}, fail(404, "migration not found")
	}
	applied, err := m.appliedSet(p.Slug)
	if err != nil {
		return migrations.Item{}, fail(500, "could not read which migrations have run")
	}
	return migrations.Item{Name: name, Applied: applied[name], Body: body}, nil
}

func (m *Manager) CreateMigration(slug, title, kind, collection, field string) (migrations.Item, error) {
	p, err := m.must(slug)
	if err != nil {
		return migrations.Item{}, err
	}
	name := migrations.NewName(title)
	body := migrations.Template(kind, collection, field)
	if err := migrations.Write(m.projectDir(p.Slug), name, body); err != nil {
		return migrations.Item{}, err
	}
	m.audit("migration.create", p.Slug, name)
	return migrations.Item{Name: name, Body: body}, nil
}

func (m *Manager) SaveMigration(slug, name, body string) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	applied, err := m.appliedSet(p.Slug)
	if err != nil {
		return fail(500, "could not read which migrations have run")
	}
	if applied[name] {
		return fail(409, "this migration already ran. Create a new one instead of editing it")
	}
	if err := migrations.Write(m.projectDir(p.Slug), name, body); err != nil {
		return fail(400, "%s", err.Error())
	}
	return nil
}

func (m *Manager) DeleteMigration(slug, name string) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	applied, err := m.appliedSet(p.Slug)
	if err != nil {
		return fail(500, "could not read which migrations have run")
	}
	if applied[name] {
		return fail(409, "applied migrations stay on disk so the history stays honest")
	}
	if err := migrations.Remove(m.projectDir(p.Slug), name); err != nil {
		return fail(400, "%s", err.Error())
	}
	return nil
}

func (m *Manager) ApplyMigrations(ctx context.Context, slug string, saveCopy bool) (MigrateOutcome, error) {
	return m.migrate(ctx, slug, saveCopy, "migrate", "up")
}

func (m *Manager) RollbackMigration(ctx context.Context, slug string, saveCopy bool) (MigrateOutcome, error) {
	return m.migrate(ctx, slug, saveCopy, "rollback", "down", "1")
}

func (m *Manager) migrate(ctx context.Context, slug string, saveCopy bool, action string, args ...string) (MigrateOutcome, error) {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return MigrateOutcome{}, err
	}
	wasRunning := m.sup.Info(p.Slug).Running
	if err := m.beginJob(&p, action); err != nil {
		return MigrateOutcome{}, err
	}
	if wasRunning {
		_ = m.sup.Stop(p.Slug)
	}
	failBack := func(msg string, outcome MigrateOutcome) (MigrateOutcome, error) {
		clearJob(m.projectDir(p.Slug))
		if wasRunning {
			p.DesiredState = "running"
			_ = m.start(ctx, p, "", true)
		} else {
			p.DesiredState = "stopped"
			if uerr := m.store.UpdateProject(p); uerr != nil {
				return outcome, uerr
			}
		}
		return outcome, fail(500, "%s", msg)
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(p.Slug), "pb_data")); err != nil {
		return failBack(err.Error(), MigrateOutcome{})
	}
	if saveCopy {
		if _, err := m.saveCopy(ctx, p.Slug, action); err != nil {
			return failBack(err.Error(), MigrateOutcome{})
		}
	}
	snap, err := backup.Snapshot(m.projectDir(p.Slug), action)
	if err != nil {
		return failBack("could not snapshot the database: "+err.Error(), MigrateOutcome{})
	}
	item := job{Action: action, Snapshot: snap, Stage: "begun"}
	var moved []string
	if action == "migrate" {
		pending, lerr := migrations.List(m.projectDir(p.Slug), map[string]bool{})
		if lerr != nil {
			return failBack(lerr.Error(), MigrateOutcome{})
		}
		for _, file := range pending {
			if file.Applied {
				continue
			}
			draft := filepath.Join(migrations.DraftDir(m.projectDir(p.Slug)), file.Name)
			if _, statErr := os.Stat(draft); statErr != nil {
				continue
			}
			if err := migrations.MoveToLive(m.projectDir(p.Slug), file.Name); err != nil {
				return failBack(err.Error(), MigrateOutcome{})
			}
			moved = append(moved, file.Name)
		}
		item.Moved = moved
	}
	m.rememberJob(p.Slug, item)
	binary, err := m.rel.Ensure(ctx, p.Version)
	if err != nil {
		for _, name := range moved {
			_ = migrations.MoveToDraft(m.projectDir(p.Slug), name)
		}
		return failBack(err.Error(), MigrateOutcome{})
	}
	secret, _ := m.box.Decrypt(p.HookSecretEnc)
	pbArgs := append([]string{"migrate"}, args...)
	output, runErr := m.runPB(ctx, binary, m.projectDir(p.Slug), secret, pbArgs...)
	if runErr == nil && strings.Contains(output, "The command has been cancelled") {
		runErr = fmt.Errorf("migration command was cancelled")
	}
	outcome := MigrateOutcome{Output: strings.TrimSpace(output), Snapshot: snap, OK: runErr == nil}
	if runErr != nil {
		if rerr := backup.Restore(m.projectDir(p.Slug), snap); rerr == nil {
			outcome.Restored = true
		}
		for _, name := range moved {
			_ = migrations.MoveToDraft(m.projectDir(p.Slug), name)
		}
		outcome.OK = false
		clearJob(m.projectDir(p.Slug))
		p.LastError = "migration failed"
		p.DesiredState = "running"
		if uerr := m.store.UpdateProject(p); uerr != nil {
			return outcome, uerr
		}
		if wasRunning || p.DesiredState == "running" {
			_ = m.start(ctx, p, "", true)
		}
		m.audit("migration."+action, p.Slug, "failed")
		return outcome, &Error{Status: 400, Msg: "Migration failed. The database was restored and the project is running again.", Output: outcome.Output, Snapshot: snap, Restored: outcome.Restored}
	}
	if action == "rollback" {
		after, aerr := m.appliedSet(p.Slug)
		if aerr != nil {
			_ = backup.Restore(m.projectDir(p.Slug), snap)
			outcome.Restored = true
			outcome.OK = false
			clearJob(m.projectDir(p.Slug))
			_ = m.start(ctx, p, "", true)
			return outcome, fail(500, "could not read which migrations have run")
		}
		live, _ := migrations.List(m.projectDir(p.Slug), after)
		for _, file := range live {
			if file.Applied {
				continue
			}
			livePath := filepath.Join(migrations.Dir(m.projectDir(p.Slug)), file.Name)
			if _, statErr := os.Stat(livePath); statErr != nil {
				continue
			}
			_ = migrations.MoveToDraft(m.projectDir(p.Slug), file.Name)
		}
	}
	item.Stage = "committed"
	m.rememberJob(p.Slug, item)
	if wasRunning || p.DesiredState == "running" || p.DesiredState == "maintenance" {
		p.DesiredState = "running"
		if err := m.start(ctx, p, "", true); err != nil {
			clearJob(m.projectDir(p.Slug))
			fresh, gerr := m.store.GetProject(p.Slug)
			if gerr == nil && fresh.DesiredState == "maintenance" {
				fresh.DesiredState = "stopped"
				fresh.LastError = err.Error()
				_ = m.store.UpdateProject(fresh)
			}
			return outcome, err
		}
	}
	clearJob(m.projectDir(p.Slug))
	m.audit("migration."+action, p.Slug, snap)
	return outcome, nil
}

func (m *Manager) SetAutomigrate(ctx context.Context, slug string, enabled bool) (View, error) {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return View{}, err
	}
	p.Automigrate = enabled
	if err := m.store.UpdateProject(p); err != nil {
		return View{}, err
	}
	if m.sup.Info(slug).Running {
		_ = m.sup.Stop(slug)
		if err := m.start(ctx, p, "", true); err != nil {
			return View{}, err
		}
	}
	m.audit("project.automigrate", slug, fmt.Sprintf("%v", enabled))
	p, _ = m.store.GetProject(slug)
	return m.view(p), nil
}

func (m *Manager) Snapshots(slug string) ([]string, error) {
	p, err := m.must(slug)
	if err != nil {
		return nil, err
	}
	return backup.List(m.projectDir(p.Slug))
}

func (m *Manager) RestoreSnapshot(ctx context.Context, slug, id string) error {
	unlock := m.lock(slug)
	defer unlock()
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	running := m.sup.Info(slug).Running
	if running {
		if err := m.beginJob(&p, "snapshot"); err != nil {
			return err
		}
		_ = m.sup.Stop(slug)
	}
	if err := m.guardDisk(filepath.Join(m.projectDir(p.Slug), "pb_data")); err != nil {
		clearJob(m.projectDir(p.Slug))
		if running {
			_ = m.start(ctx, p, "", true)
		}
		return err
	}
	if err := backup.Restore(m.projectDir(p.Slug), id); err != nil {
		clearJob(m.projectDir(p.Slug))
		if running {
			_ = m.start(ctx, p, "", true)
		}
		return fail(400, "%s", err.Error())
	}
	m.audit("migration.restore", slug, id)
	clearJob(m.projectDir(p.Slug))
	if running {
		return m.start(ctx, p, "", true)
	}
	p.DesiredState = "stopped"
	return m.store.UpdateProject(p)
}

func (m *Manager) appliedSet(slug string) (map[string]bool, error) {
	out := map[string]bool{}
	path := filepath.Join(m.projectDir(slug), "pb_data", "data.db")
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(path, false))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec(`PRAGMA wal_checkpoint(PASSIVE)`)
	rows, err := db.Query(`SELECT file FROM _migrations`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return out, err
		}
		out[file] = true
	}
	return out, rows.Err()
}
