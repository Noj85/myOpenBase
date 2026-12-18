package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"myopenbase/internal/sqlconsole"
	"myopenbase/internal/store"
)

func (m *Manager) Schema(ctx context.Context, slug, database string) (sqlconsole.Schema, error) {
	p, err := m.must(slug)
	if err != nil {
		return sqlconsole.Schema{}, err
	}
	path, name, err := databasePath(m.projectDir(p.Slug), database)
	if err != nil {
		return sqlconsole.Schema{}, fail(400, "%s", err.Error())
	}
	if _, err := os.Stat(path); err != nil {
		return sqlconsole.Schema{Database: name, Tables: []sqlconsole.Table{}}, nil
	}
	return sqlconsole.LoadSchema(ctx, path, name)
}

func (m *Manager) Query(ctx context.Context, slug, database, script string) (sqlconsole.Result, error) {
	p, err := m.must(slug)
	if err != nil {
		return sqlconsole.Result{}, err
	}
	parts, err := sqlconsole.Split(script)
	if err != nil {
		return sqlconsole.Result{}, fail(400, "%s", err.Error())
	}
	if len(parts) != 1 {
		return sqlconsole.Result{}, fail(400, "run one statement at a time in read-only mode")
	}
	if !sqlconsole.IsReadOnly(parts[0]) {
		return sqlconsole.Result{}, fail(400, "that statement changes data. Turn on write mode to run it")
	}
	path, name, err := databasePath(m.projectDir(p.Slug), database)
	if err != nil {
		return sqlconsole.Result{}, fail(400, "%s", err.Error())
	}
	result, qerr := sqlconsole.Query(ctx, path, parts[0])
	msg := ""
	if qerr != nil {
		msg = qerr.Error()
	}
	_ = m.store.AddHistory(store.HistoryEntry{Project: p.Slug, SQL: parts[0], Database: name, OK: qerr == nil, Message: msg})
	if qerr != nil {
		return sqlconsole.Result{}, fail(400, "%s", qerr.Error())
	}
	return result, nil
}

func (m *Manager) Exec(ctx context.Context, slug, script string, commit, saveCopy bool) (ExecOutcome, error) {
	p, err := m.must(slug)
	if err != nil {
		return ExecOutcome{}, err
	}
	if !m.sup.Info(p.Slug).Running {
		return ExecOutcome{}, fail(409, "start the project before running write statements")
	}
	parts, err := sqlconsole.Split(script)
	if err != nil {
		return ExecOutcome{}, fail(400, "%s", err.Error())
	}
	if len(parts) == 0 {
		return ExecOutcome{}, fail(400, "enter a statement")
	}
	if len(parts) > 50 {
		return ExecOutcome{}, fail(400, "too many statements")
	}
	warnings := []string{}
	for _, part := range parts {
		if sqlconsole.Dangerous(part) {
			return ExecOutcome{}, fail(400, "that statement is not allowed from the studio")
		}
		if sqlconsole.DDL(part) {
			warnings = append(warnings, "Schema changes made with raw SQL are invisible to PocketBase. Use a migration so collections stay in sync.")
			break
		}
	}
	if commit && saveCopy {
		if _, err := m.saveCopy(ctx, p.Slug, "sql"); err != nil {
			return ExecOutcome{}, err
		}
	}
	client, secret, err := m.client(p)
	if err != nil {
		return ExecOutcome{}, err
	}
	res, err := client.ExecSQL(ctx, secret, parts, !commit)
	if err != nil {
		_ = m.store.AddHistory(store.HistoryEntry{Project: p.Slug, SQL: script, Database: "data", OK: false, Message: err.Error()})
		return ExecOutcome{}, fail(400, "%s", err.Error())
	}
	_ = m.store.AddHistory(store.HistoryEntry{Project: p.Slug, SQL: script, Database: "data", OK: true, Message: ""})
	if commit {
		m.audit("sql.exec", p.Slug, fmt.Sprintf("%d statements", len(parts)))
	}
	return ExecOutcome{DryRun: res.DryRun, RolledBack: res.RolledBack, Warnings: warnings, Results: res.Results}, nil
}

func (m *Manager) History(slug string) ([]store.HistoryEntry, error) {
	p, err := m.must(slug)
	if err != nil {
		return nil, err
	}
	return m.store.ListHistory(p.Slug)
}

func (m *Manager) Saved(slug string) ([]store.SavedQuery, error) {
	p, err := m.must(slug)
	if err != nil {
		return nil, err
	}
	return m.store.ListSaved(p.Slug)
}

func (m *Manager) SaveQuery(slug, name, database, script string) (store.SavedQuery, error) {
	p, err := m.must(slug)
	if err != nil {
		return store.SavedQuery{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return store.SavedQuery{}, fail(400, "name the query")
	}
	if _, _, err := databasePath(m.projectDir(p.Slug), database); err != nil {
		return store.SavedQuery{}, fail(400, "%s", err.Error())
	}
	id, err := randomPassword()
	if err != nil {
		return store.SavedQuery{}, err
	}
	q := store.SavedQuery{
		ID: id[:12], Project: p.Slug, Name: name, SQL: script,
		Database: databaseName(database), CreatedAt: time.Now().UTC(),
	}
	if err := m.store.SaveQuery(q); err != nil {
		return store.SavedQuery{}, err
	}
	return q, nil
}

func (m *Manager) DeleteSaved(slug, id string) error {
	p, err := m.must(slug)
	if err != nil {
		return err
	}
	if err := m.store.DeleteSaved(p.Slug, id); err != nil {
		return fail(404, "saved query not found")
	}
	return nil
}

func databasePath(projectDir, database string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(database)) {
	case "", "data":
		return projectDir + "/pb_data/data.db", "data", nil
	case "auxiliary", "logs":
		return projectDir + "/pb_data/auxiliary.db", "logs", nil
	default:
		return "", "", errors.New("choose the application database or the logs database")
	}
}

func databaseName(database string) string {
	switch strings.ToLower(strings.TrimSpace(database)) {
	case "auxiliary", "logs":
		return "logs"
	default:
		return "data"
	}
}
