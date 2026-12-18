package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"myopenbase/internal/sqliteutil"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS admin (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  email TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  totp_secret TEXT NOT NULL DEFAULT '',
  totp_pending TEXT NOT NULL DEFAULT '',
  totp_enabled INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS setup_tokens (
  token_hash TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  used_at TEXT
);

CREATE TABLE IF NOT EXISTS sessions (
  id_hash TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  last_seen TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
  slug TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  environment TEXT NOT NULL,
  version TEXT NOT NULL,
  port INTEGER NOT NULL UNIQUE,
  superuser_email TEXT NOT NULL,
  superuser_password_enc BLOB NOT NULL,
  hook_secret_enc BLOB NOT NULL,
  automigrate INTEGER NOT NULL DEFAULT 0,
  desired_state TEXT NOT NULL DEFAULT 'running',
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  at TEXT NOT NULL,
  action TEXT NOT NULL,
  project_slug TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS saved_queries (
  id TEXT PRIMARY KEY,
  project_slug TEXT NOT NULL,
  name TEXT NOT NULL,
  sql TEXT NOT NULL,
  database_name TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS query_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_slug TEXT NOT NULL,
  sql TEXT NOT NULL,
  database_name TEXT NOT NULL,
  ok INTEGER NOT NULL,
  message TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS login_attempts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ip TEXT NOT NULL,
  at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS backup_checks (
  project_slug TEXT NOT NULL,
  backup_key TEXT NOT NULL,
  ok INTEGER NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  checked_at TEXT NOT NULL,
  PRIMARY KEY (project_slug, backup_key)
);

CREATE TABLE IF NOT EXISTS offsite_settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  endpoint TEXT NOT NULL DEFAULT '',
  bucket TEXT NOT NULL DEFAULT '',
  region TEXT NOT NULL DEFAULT '',
  prefix TEXT NOT NULL DEFAULT '',
  access_key TEXT NOT NULL DEFAULT '',
  secret_enc BLOB NOT NULL DEFAULT X'',
  use_ssl INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS offsite_copies (
  project_slug TEXT NOT NULL,
  backup_key TEXT NOT NULL,
  remote_key TEXT NOT NULL,
  ok INTEGER NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  uploaded_at TEXT NOT NULL,
  PRIMARY KEY (project_slug, backup_key)
);

CREATE TABLE IF NOT EXISTS notify_settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  webhook TEXT NOT NULL DEFAULT '',
  smtp_host TEXT NOT NULL DEFAULT '',
  smtp_port INTEGER NOT NULL DEFAULT 587,
  smtp_user TEXT NOT NULL DEFAULT '',
  smtp_password_enc BLOB NOT NULL DEFAULT X'',
  smtp_from TEXT NOT NULL DEFAULT '',
  smtp_to TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS notices (
  event TEXT PRIMARY KEY,
  sent_at TEXT NOT NULL
);
`

// Admin is the single studio operator.
type Admin struct {
	Email        string
	PasswordHash string
	TOTPSecret   string
	TOTPPending  string
	TOTPEnabled  bool
	CreatedAt    time.Time
}

// Project is one PocketBase instance managed by the studio.
type Project struct {
	Slug                 string
	Name                 string
	Environment          string
	Version              string
	Port                 int
	SuperuserEmail       string
	SuperuserPasswordEnc []byte
	HookSecretEnc        []byte
	Automigrate          bool
	DesiredState         string
	LastError            string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            time.Time
	TrashPath            string
	Color                string
	BackupCron           string
}

// BackupCheck is the result of opening a copy and running PRAGMA quick_check.
type BackupCheck struct {
	Key       string
	OK        bool
	Detail    string
	CheckedAt time.Time
}

// AuditEntry is one recorded operator action.
type AuditEntry struct {
	ID          int64     `json:"id"`
	At          time.Time `json:"at"`
	Action      string    `json:"action"`
	ProjectSlug string    `json:"projectSlug"`
	Detail      string    `json:"detail"`
	IP          string    `json:"ip,omitempty"`
}

// SavedQuery is a named SQL statement.
type SavedQuery struct {
	ID        string    `json:"id"`
	Project   string    `json:"project"`
	Name      string    `json:"name"`
	SQL       string    `json:"sql"`
	Database  string    `json:"database"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryEntry is one executed statement.
type HistoryEntry struct {
	ID       int64     `json:"id"`
	Project  string    `json:"project"`
	SQL      string    `json:"sql"`
	Database string    `json:"database"`
	OK       bool      `json:"ok"`
	Message  string    `json:"message"`
	At       time.Time `json:"at"`
}

// Store is the manager metadata database.
type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(path, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "projects", "deleted_at", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "projects", "trash_path", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "projects", "color", "TEXT NOT NULL DEFAULT 'ochre'"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "projects", "backup_cron", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "sessions", "ip", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "sessions", "hard_expires", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "sessions", "public_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "audit_log", "ip", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "admin", "totp_last", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func ensureColumn(db *sql.DB, table, column, decl string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + decl)
	return err
}

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) HasAdmin() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM admin`).Scan(&n)
	return n > 0, err
}

func (s *Store) GetAdmin() (Admin, error) {
	var a Admin
	var created string
	var totp int
	err := s.db.QueryRow(`SELECT email, password_hash, totp_secret, totp_pending, totp_enabled, created_at FROM admin WHERE id = 1`).
		Scan(&a.Email, &a.PasswordHash, &a.TOTPSecret, &a.TOTPPending, &totp, &created)
	if err != nil {
		return Admin{}, err
	}
	a.TOTPEnabled = totp == 1
	a.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return a, nil
}

func (s *Store) CreateAdmin(email, passwordHash string) error {
	_, err := s.db.Exec(`INSERT INTO admin (id, email, password_hash, created_at) VALUES (1, ?, ?, ?)`,
		email, passwordHash, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) UpdateAdminPassword(hash string) error {
	_, err := s.db.Exec(`UPDATE admin SET password_hash = ? WHERE id = 1`, hash)
	return err
}

func (s *Store) UpdateAdminTOTP(secret, pending string, enabled bool) error {
	flag := 0
	if enabled {
		flag = 1
	}
	_, err := s.db.Exec(`UPDATE admin SET totp_secret = ?, totp_pending = ?, totp_enabled = ? WHERE id = 1`, secret, pending, flag)
	return err
}

func (s *Store) DeleteAdmin() error {
	_, err := s.db.Exec(`DELETE FROM admin`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM sessions`)
	return err
}

func (s *Store) SaveSetupToken(raw string) error {
	_, err := s.db.Exec(`DELETE FROM setup_tokens WHERE used_at IS NULL`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO setup_tokens (token_hash, created_at) VALUES (?, ?)`,
		HashToken(raw), time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) ConsumeSetupToken(raw string) error {
	res, err := s.db.Exec(`UPDATE setup_tokens SET used_at = ? WHERE token_hash = ? AND used_at IS NULL`,
		time.Now().UTC().Format(time.RFC3339), HashToken(raw))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return errors.New("setup token is invalid")
	}
	return nil
}

func (s *Store) SetupTokenMatches(raw string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM setup_tokens WHERE token_hash = ? AND used_at IS NULL`, HashToken(raw)).Scan(&n)
	return n == 1, err
}

func (s *Store) CreateSession(raw, ip string, expires, hard time.Time) error {
	now := time.Now().UTC()
	id := hex.EncodeToString([]byte(raw))
	if len(id) > 12 {
		id = id[:12]
	}
	_, err := s.db.Exec(`INSERT INTO sessions (id_hash, created_at, expires_at, last_seen, ip, hard_expires, public_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		HashToken(raw), now.Format(time.RFC3339), expires.UTC().Format(time.RFC3339), now.Format(time.RFC3339), ip, hard.UTC().Format(time.RFC3339), id)
	return err
}

func (s *Store) SessionValid(raw string) (bool, error) {
	var expires, hard string
	err := s.db.QueryRow(`SELECT expires_at, hard_expires FROM sessions WHERE id_hash = ?`, HashToken(raw)).Scan(&expires, &hard)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	exp, err := time.Parse(time.RFC3339, expires)
	if err != nil || time.Now().After(exp) {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE id_hash = ?`, HashToken(raw))
		return false, nil
	}
	if hard != "" {
		hardAt, err := time.Parse(time.RFC3339, hard)
		if err == nil && time.Now().After(hardAt) {
			_, _ = s.db.Exec(`DELETE FROM sessions WHERE id_hash = ?`, HashToken(raw))
			return false, nil
		}
	}
	next := time.Now().Add(14 * 24 * time.Hour)
	if hard != "" {
		if hardAt, err := time.Parse(time.RFC3339, hard); err == nil && next.After(hardAt) {
			next = hardAt
		}
	}
	_, err = s.db.Exec(`UPDATE sessions SET last_seen = ?, expires_at = ? WHERE id_hash = ?`,
		time.Now().UTC().Format(time.RFC3339), next.UTC().Format(time.RFC3339), HashToken(raw))
	return true, err
}

func (s *Store) DeleteSession(raw string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id_hash = ?`, HashToken(raw))
	return err
}

func (s *Store) DeleteAllSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions`)
	return err
}

type SessionInfo struct {
	ID       string
	IP       string
	Created  time.Time
	LastSeen time.Time
	Current  bool
}

func (s *Store) ListSessions(current string) ([]SessionInfo, error) {
	rows, err := s.db.Query(`SELECT public_id, ip, created_at, last_seen, id_hash FROM sessions ORDER BY last_seen DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionInfo
	currentHash := ""
	if current != "" {
		currentHash = HashToken(current)
	}
	for rows.Next() {
		var item SessionInfo
		var created, seen, hash string
		if err := rows.Scan(&item.ID, &item.IP, &created, &seen, &hash); err != nil {
			return nil, err
		}
		item.Created, _ = time.Parse(time.RFC3339, created)
		item.LastSeen, _ = time.Parse(time.RFC3339, seen)
		item.Current = hash == currentHash && currentHash != ""
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSessionID(id string) error {
	res, err := s.db.Exec(`DELETE FROM sessions WHERE public_id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("session not found")
	}
	return nil
}

func (s *Store) TOTPLast() (string, error) {
	var last string
	err := s.db.QueryRow(`SELECT totp_last FROM admin WHERE id = 1`).Scan(&last)
	return last, err
}

func (s *Store) SetTOTPLast(code string) error {
	_, err := s.db.Exec(`UPDATE admin SET totp_last = ? WHERE id = 1`, code)
	return err
}

func (s *Store) RecordLoginFailure(ip string) error {
	now := time.Now().UTC()
	_, err := s.db.Exec(`INSERT INTO login_attempts (ip, at) VALUES (?, ?)`, ip, now.Format(time.RFC3339))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM login_attempts WHERE at < ?`, now.Add(-24*time.Hour).Format(time.RFC3339))
	return err
}

func (s *Store) LoginFailureCount(ip string, window time.Duration) (int, error) {
	var n int
	since := time.Now().Add(-window).UTC().Format(time.RFC3339)
	err := s.db.QueryRow(`SELECT COUNT(*) FROM login_attempts WHERE ip = ? AND at >= ?`, ip, since).Scan(&n)
	return n, err
}

func (s *Store) ClearLoginFailures(ip string) error {
	_, err := s.db.Exec(`DELETE FROM login_attempts WHERE ip = ?`, ip)
	return err
}

func (s *Store) AllocatePort(start, end int) (int, error) {
	rows, err := s.db.Query(`SELECT port FROM projects`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	used := map[int]bool{}
	for rows.Next() {
		var p int
		if err := rows.Scan(&p); err != nil {
			return 0, err
		}
		used[p] = true
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for p := start; p <= end; p++ {
		if used[p] {
			continue
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return p, nil
	}
	return 0, errors.New("no free ports in the configured range")
}

func (s *Store) InsertProject(p Project) error {
	_, err := s.db.Exec(`INSERT INTO projects (
		slug, name, environment, version, port, superuser_email, superuser_password_enc, hook_secret_enc,
		automigrate, desired_state, last_error, created_at, updated_at, color
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Slug, p.Name, p.Environment, p.Version, p.Port, p.SuperuserEmail, p.SuperuserPasswordEnc, p.HookSecretEnc,
		boolInt(p.Automigrate), emptyState(p.DesiredState), p.LastError,
		p.CreatedAt.UTC().Format(time.RFC3339), p.UpdatedAt.UTC().Format(time.RFC3339), projectColor(p.Color))
	return err
}

func (s *Store) UpdateProject(p Project) error {
	_, err := s.db.Exec(`UPDATE projects SET
		name = ?, environment = ?, version = ?, superuser_email = ?, superuser_password_enc = ?, hook_secret_enc = ?,
		automigrate = ?, desired_state = ?, last_error = ?, updated_at = ?
		WHERE slug = ?`,
		p.Name, p.Environment, p.Version, p.SuperuserEmail, p.SuperuserPasswordEnc, p.HookSecretEnc,
		boolInt(p.Automigrate), emptyState(p.DesiredState), p.LastError, time.Now().UTC().Format(time.RFC3339), p.Slug)
	return err
}

func (s *Store) GetProject(slug string) (Project, error) {
	row := s.db.QueryRow(`SELECT slug, name, environment, version, port, superuser_email, superuser_password_enc, hook_secret_enc,
		automigrate, desired_state, last_error, created_at, updated_at, deleted_at, trash_path, color, backup_cron FROM projects WHERE slug = ?`, slug)
	return scanProject(row)
}

func (s *Store) ListProjects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT slug, name, environment, version, port, superuser_email, superuser_password_enc, hook_secret_enc,
		automigrate, desired_state, last_error, created_at, updated_at, deleted_at, trash_path, color, backup_cron FROM projects WHERE deleted_at = '' ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListDeleted() ([]Project, error) {
	rows, err := s.db.Query(`SELECT slug, name, environment, version, port, superuser_email, superuser_password_enc, hook_secret_enc,
		automigrate, desired_state, last_error, created_at, updated_at, deleted_at, trash_path, color, backup_cron FROM projects WHERE deleted_at != '' ORDER BY deleted_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) MarkDeleted(slug, trashPath string, at time.Time) error {
	_, err := s.db.Exec(`UPDATE projects SET deleted_at = ?, trash_path = ?, desired_state = 'stopped', updated_at = ? WHERE slug = ?`,
		at.UTC().Format(time.RFC3339), trashPath, time.Now().UTC().Format(time.RFC3339), slug)
	return err
}

func (s *Store) ClearDeleted(slug string) error {
	_, err := s.db.Exec(`UPDATE projects SET deleted_at = '', trash_path = '', updated_at = ? WHERE slug = ?`,
		time.Now().UTC().Format(time.RFC3339), slug)
	return err
}

func (s *Store) DeleteProject(slug string) error {
	_, err := s.db.Exec(`DELETE FROM projects WHERE slug = ?`, slug)
	if err != nil {
		return err
	}
	_, _ = s.db.Exec(`DELETE FROM saved_queries WHERE project_slug = ?`, slug)
	_, _ = s.db.Exec(`DELETE FROM query_history WHERE project_slug = ?`, slug)
	_, _ = s.db.Exec(`DELETE FROM backup_checks WHERE project_slug = ?`, slug)
	return nil
}

func (s *Store) SaveBackupCheck(slug, key string, ok bool, detail string) error {
	flag := 0
	if ok {
		flag = 1
	}
	_, err := s.db.Exec(`INSERT INTO backup_checks (project_slug, backup_key, ok, detail, checked_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (project_slug, backup_key) DO UPDATE SET ok = excluded.ok, detail = excluded.detail, checked_at = excluded.checked_at`,
		slug, key, flag, detail, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) BackupChecks(slug string) (map[string]BackupCheck, error) {
	rows, err := s.db.Query(`SELECT backup_key, ok, detail, checked_at FROM backup_checks WHERE project_slug = ?`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]BackupCheck{}
	for rows.Next() {
		var item BackupCheck
		var ok int
		var at string
		if err := rows.Scan(&item.Key, &ok, &item.Detail, &at); err != nil {
			return nil, err
		}
		item.OK = ok == 1
		item.CheckedAt, _ = time.Parse(time.RFC3339, at)
		out[item.Key] = item
	}
	return out, rows.Err()
}

// OffsiteSettings is the optional bucket. Secret is stored encrypted.
type OffsiteSettings struct {
	Endpoint  string
	Bucket    string
	Region    string
	Prefix    string
	AccessKey string
	SecretEnc []byte
	UseSSL    bool
}

type OffsiteCopy struct {
	Project   string
	Key       string
	RemoteKey string
	OK        bool
	Detail    string
	Uploaded  time.Time
}

func (s *Store) GetOffsite() (OffsiteSettings, error) {
	var item OffsiteSettings
	var ssl int
	err := s.db.QueryRow(`SELECT endpoint, bucket, region, prefix, access_key, secret_enc, use_ssl FROM offsite_settings WHERE id = 1`).
		Scan(&item.Endpoint, &item.Bucket, &item.Region, &item.Prefix, &item.AccessKey, &item.SecretEnc, &ssl)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteSettings{UseSSL: true}, nil
	}
	item.UseSSL = ssl == 1
	return item, err
}

func (s *Store) SaveOffsite(item OffsiteSettings) error {
	ssl := 0
	if item.UseSSL {
		ssl = 1
	}
	_, err := s.db.Exec(`INSERT INTO offsite_settings (id, endpoint, bucket, region, prefix, access_key, secret_enc, use_ssl)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET endpoint = excluded.endpoint, bucket = excluded.bucket, region = excluded.region,
		prefix = excluded.prefix, access_key = excluded.access_key, secret_enc = excluded.secret_enc, use_ssl = excluded.use_ssl`,
		item.Endpoint, item.Bucket, item.Region, item.Prefix, item.AccessKey, item.SecretEnc, ssl)
	return err
}

func (s *Store) SaveOffsiteCopy(item OffsiteCopy) error {
	flag := 0
	if item.OK {
		flag = 1
	}
	_, err := s.db.Exec(`INSERT INTO offsite_copies (project_slug, backup_key, remote_key, ok, detail, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (project_slug, backup_key) DO UPDATE SET remote_key = excluded.remote_key, ok = excluded.ok, detail = excluded.detail, uploaded_at = excluded.uploaded_at`,
		item.Project, item.Key, item.RemoteKey, flag, item.Detail, item.Uploaded.UTC().Format(time.RFC3339))
	return err
}

func (s *Store) ListOffsiteCopies(slug string) ([]OffsiteCopy, error) {
	rows, err := s.db.Query(`SELECT project_slug, backup_key, remote_key, ok, detail, uploaded_at FROM offsite_copies WHERE project_slug = ? ORDER BY uploaded_at`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OffsiteCopy
	for rows.Next() {
		var item OffsiteCopy
		var ok int
		var at string
		if err := rows.Scan(&item.Project, &item.Key, &item.RemoteKey, &ok, &item.Detail, &at); err != nil {
			return nil, err
		}
		item.OK = ok == 1
		item.Uploaded, _ = time.Parse(time.RFC3339, at)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) DeleteOffsiteCopy(slug, key string) error {
	_, err := s.db.Exec(`DELETE FROM offsite_copies WHERE project_slug = ? AND backup_key = ?`, slug, key)
	return err
}

type NotifySettings struct {
	Webhook         string
	SMTPHost        string
	SMTPPort        int
	SMTPUser        string
	SMTPPasswordEnc []byte
	SMTPFrom        string
	SMTPTo          string
}

func (s *Store) GetNotify() (NotifySettings, error) {
	var item NotifySettings
	err := s.db.QueryRow(`SELECT webhook, smtp_host, smtp_port, smtp_user, smtp_password_enc, smtp_from, smtp_to FROM notify_settings WHERE id = 1`).
		Scan(&item.Webhook, &item.SMTPHost, &item.SMTPPort, &item.SMTPUser, &item.SMTPPasswordEnc, &item.SMTPFrom, &item.SMTPTo)
	if errors.Is(err, sql.ErrNoRows) {
		return NotifySettings{SMTPPort: 587}, nil
	}
	return item, err
}

func (s *Store) SaveNotify(item NotifySettings) error {
	if item.SMTPPort == 0 {
		item.SMTPPort = 587
	}
	_, err := s.db.Exec(`INSERT INTO notify_settings (id, webhook, smtp_host, smtp_port, smtp_user, smtp_password_enc, smtp_from, smtp_to)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET webhook = excluded.webhook, smtp_host = excluded.smtp_host, smtp_port = excluded.smtp_port,
		smtp_user = excluded.smtp_user, smtp_password_enc = excluded.smtp_password_enc, smtp_from = excluded.smtp_from, smtp_to = excluded.smtp_to`,
		item.Webhook, item.SMTPHost, item.SMTPPort, item.SMTPUser, item.SMTPPasswordEnc, item.SMTPFrom, item.SMTPTo)
	return err
}

func (s *Store) NoticeAllowed(event string, now time.Time) (bool, error) {
	var at string
	err := s.db.QueryRow(`SELECT sent_at FROM notices WHERE event = ?`, event).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	sent, _ := time.Parse(time.RFC3339, at)
	return now.Sub(sent) >= time.Hour, nil
}

func (s *Store) MarkNotice(event string, now time.Time) error {
	_, err := s.db.Exec(`INSERT INTO notices (event, sent_at) VALUES (?, ?)
		ON CONFLICT (event) DO UPDATE SET sent_at = excluded.sent_at`, event, now.UTC().Format(time.RFC3339))
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanProject(sc scanner) (Project, error) {
	var p Project
	var auto int
	var created, updated, deleted string
	err := sc.Scan(&p.Slug, &p.Name, &p.Environment, &p.Version, &p.Port, &p.SuperuserEmail, &p.SuperuserPasswordEnc, &p.HookSecretEnc,
		&auto, &p.DesiredState, &p.LastError, &created, &updated, &deleted, &p.TrashPath, &p.Color, &p.BackupCron)
	if err != nil {
		return Project{}, err
	}
	p.Automigrate = auto == 1
	p.CreatedAt, _ = time.Parse(time.RFC3339, created)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	if deleted != "" {
		p.DeletedAt, _ = time.Parse(time.RFC3339, deleted)
	}
	if p.Color == "" {
		p.Color = "ochre"
	}
	return p, nil
}

func projectColor(color string) string {
	switch color {
	case "blue", "moss", "rust", "plum", "ochre", "teal":
		return color
	default:
		return "ochre"
	}
}

func (s *Store) SetColor(slug, color string) error {
	_, err := s.db.Exec(`UPDATE projects SET color = ?, updated_at = ? WHERE slug = ? AND deleted_at = ''`, projectColor(color), time.Now().UTC().Format(time.RFC3339), slug)
	return err
}

func (s *Store) SetBackupCron(slug, cron string) error {
	_, err := s.db.Exec(`UPDATE projects SET backup_cron = ?, updated_at = ? WHERE slug = ?`, cron, time.Now().UTC().Format(time.RFC3339), slug)
	return err
}

func (s *Store) AddAudit(action, slug, detail string) error {
	return s.AddAuditIP(action, slug, detail, "")
}

func (s *Store) AddAuditIP(action, slug, detail, ip string) error {
	_, err := s.db.Exec(`INSERT INTO audit_log (at, action, project_slug, detail, ip) VALUES (?, ?, ?, ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), action, slug, detail, ip)
	return err
}

func (s *Store) ListAudit(slug string, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT id, at, action, project_slug, detail, ip FROM audit_log`
	args := []any{}
	if slug != "" {
		q += ` WHERE project_slug = ?`
		args = append(args, slug)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Action, &e.ProjectSlug, &e.Detail, &e.IP); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) SaveQuery(q SavedQuery) error {
	_, err := s.db.Exec(`INSERT INTO saved_queries (id, project_slug, name, sql, database_name, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		q.ID, q.Project, q.Name, q.SQL, q.Database, q.CreatedAt.UTC().Format(time.RFC3339))
	return err
}

func (s *Store) ListSaved(project string) ([]SavedQuery, error) {
	rows, err := s.db.Query(`SELECT id, project_slug, name, sql, database_name, created_at FROM saved_queries WHERE project_slug = ? ORDER BY name COLLATE NOCASE`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedQuery
	for rows.Next() {
		var q SavedQuery
		var at string
		if err := rows.Scan(&q.ID, &q.Project, &q.Name, &q.SQL, &q.Database, &at); err != nil {
			return nil, err
		}
		q.CreatedAt, _ = time.Parse(time.RFC3339, at)
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSaved(project, id string) error {
	res, err := s.db.Exec(`DELETE FROM saved_queries WHERE project_slug = ? AND id = ?`, project, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) AddHistory(h HistoryEntry) error {
	_, err := s.db.Exec(`INSERT INTO query_history (project_slug, sql, database_name, ok, message, at) VALUES (?, ?, ?, ?, ?, ?)`,
		h.Project, h.SQL, h.Database, boolInt(h.OK), h.Message, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM query_history WHERE project_slug = ? AND id NOT IN (
		SELECT id FROM query_history WHERE project_slug = ? ORDER BY id DESC LIMIT 100
	)`, h.Project, h.Project)
	return err
}

func (s *Store) ListHistory(project string) ([]HistoryEntry, error) {
	rows, err := s.db.Query(`SELECT id, project_slug, sql, database_name, ok, message, at FROM query_history WHERE project_slug = ? ORDER BY id DESC LIMIT 100`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		var ok int
		var at string
		if err := rows.Scan(&h.ID, &h.Project, &h.SQL, &h.Database, &ok, &h.Message, &at); err != nil {
			return nil, err
		}
		h.OK = ok == 1
		h.At, _ = time.Parse(time.RFC3339, at)
		out = append(out, h)
	}
	return out, rows.Err()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func emptyState(v string) string {
	if strings.TrimSpace(v) == "" {
		return "running"
	}
	return v
}
