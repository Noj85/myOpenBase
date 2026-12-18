package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

	"myopenbase/internal/auth"
	"myopenbase/internal/config"
	"myopenbase/internal/manager"
	"myopenbase/internal/releases"
	"myopenbase/internal/store"
	"myopenbase/internal/version"
)

const (
	sessionCookie = "myopenbase_session"
	csrfHeader    = "X-MyOpenBase-Request"
)

// Server is the studio HTTP API and embedded UI.
type Server struct {
	cfg    config.Config
	auth   *auth.Service
	mgr    *manager.Manager
	store  *store.Store
	files  fs.FS
	vite   *url.URL
	proxy  *httputil.ReverseProxy
	routes []routeKind
}

type Deps struct {
	Config  config.Config
	Auth    *auth.Service
	Manager *manager.Manager
	Store   *store.Store
	Files   fs.FS
	Vite    *url.URL
}

func New(d Deps) *Server {
	s := &Server{cfg: d.Config, auth: d.Auth, mgr: d.Manager, store: d.Store, files: d.Files, vite: d.Vite}
	if d.Vite != nil {
		s.proxy = httputil.NewSingleHostReverseProxy(d.Vite)
		s.proxy.FlushInterval = -1
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes = nil
	reg := func(kind, pattern string, fn http.HandlerFunc) {
		s.routes = append(s.routes, routeKind{Kind: kind, Pattern: pattern})
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if kind != "public" && !s.requireSession(w, r) {
				return
			}
			if kind == "mutating" && !csrf(w, r) {
				return
			}
			fn(w, r)
		})
	}
	reg("public", "GET /api/health", s.health)
	reg("public", "GET /api/setup/status", s.setupStatus)
	reg("public", "POST /api/setup", s.setup)
	reg("public", "POST /api/login", s.login)
	reg("mutating", "POST /api/logout", s.logout)
	reg("authed", "GET /api/me", s.me)
	reg("mutating", "POST /api/account/password", s.changePassword)
	reg("authed", "GET /api/account/sessions", s.sessionList)
	reg("mutating", "POST /api/account/sessions/logout", s.logoutAll)
	reg("mutating", "DELETE /api/account/sessions/{id}", s.sessionRevoke)
	reg("mutating", "POST /api/totp/begin", s.totpBegin)
	reg("mutating", "POST /api/totp/enable", s.totpEnable)
	reg("mutating", "POST /api/totp/disable", s.totpDisable)
	reg("authed", "GET /api/dns-check", s.dnsCheck)
	reg("authed", "GET /api/audit", s.audit)
	reg("authed", "GET /api/offsite", s.offsiteGet)
	reg("mutating", "PUT /api/offsite", s.offsiteSave)
	reg("mutating", "POST /api/offsite/test", s.offsiteTest)
	reg("authed", "GET /api/notify", s.notifyGet)
	reg("mutating", "PUT /api/notify", s.notifySave)
	reg("authed", "GET /api/releases", s.releaseList)
	reg("authed", "GET /api/projects", s.projectList)
	reg("mutating", "POST /api/projects", s.projectCreate)
	reg("authed", "GET /api/server", s.serverStatus)
	reg("authed", "GET /api/trash", s.trashList)
	reg("mutating", "POST /api/trash/{slug}/restore", s.trashRestore)
	reg("mutating", "DELETE /api/trash/{slug}", s.trashDelete)
	reg("authed", "GET /api/projects/{slug}", s.projectGet)
	reg("mutating", "POST /api/projects/{slug}/start", s.projectStart)
	reg("mutating", "POST /api/projects/{slug}/stop", s.projectStop)
	reg("mutating", "POST /api/projects/{slug}/restart", s.projectRestart)
	reg("mutating", "POST /api/projects/{slug}/delete", s.projectDelete)
	reg("mutating", "POST /api/projects/{slug}/clone", s.projectClone)
	reg("mutating", "POST /api/projects/{slug}/upgrade", s.projectUpgrade)
	reg("mutating", "POST /api/projects/{slug}/color", s.projectColor)
	reg("authed", "GET /api/projects/{slug}/credentials", s.credentials)
	reg("authed", "GET /api/projects/{slug}/logs", s.logs)
	reg("authed", "GET /api/projects/{slug}/logs/stream", s.logsStream)
	reg("authed", "GET /api/projects/{slug}/schema", s.schema)
	reg("mutating", "POST /api/projects/{slug}/sql", s.sqlQuery)
	reg("mutating", "POST /api/projects/{slug}/sql/exec", s.sqlExec)
	reg("authed", "GET /api/projects/{slug}/sql/history", s.sqlHistory)
	reg("authed", "GET /api/projects/{slug}/sql/saved", s.sqlSaved)
	reg("mutating", "POST /api/projects/{slug}/sql/saved", s.sqlSave)
	reg("mutating", "DELETE /api/projects/{slug}/sql/saved/{id}", s.sqlDeleteSaved)
	reg("authed", "GET /api/projects/{slug}/migrations", s.migrationList)
	reg("mutating", "POST /api/projects/{slug}/migrations", s.migrationCreate)
	reg("authed", "GET /api/projects/{slug}/migrations/{name}", s.migrationGet)
	reg("mutating", "PUT /api/projects/{slug}/migrations/{name}", s.migrationSave)
	reg("mutating", "DELETE /api/projects/{slug}/migrations/{name}", s.migrationDelete)
	reg("mutating", "POST /api/projects/{slug}/migrations/apply", s.migrationApply)
	reg("mutating", "POST /api/projects/{slug}/migrations/rollback", s.migrationRollback)
	reg("mutating", "POST /api/projects/{slug}/automigrate", s.automigrate)
	reg("authed", "GET /api/projects/{slug}/snapshots", s.snapshots)
	reg("mutating", "POST /api/projects/{slug}/snapshots/{id}/restore", s.snapshotRestore)
	reg("authed", "GET /api/projects/{slug}/backups", s.backupList)
	reg("mutating", "POST /api/projects/{slug}/backups", s.backupCreate)
	reg("mutating", "POST /api/projects/{slug}/backups/upload", s.backupUpload)
	reg("mutating", "DELETE /api/projects/{slug}/backups/{key}", s.backupDelete)
	reg("mutating", "POST /api/projects/{slug}/backups/{key}/restore", s.backupRestore)
	reg("authed", "GET /api/projects/{slug}/backups/{key}/download", s.backupDownload)
	reg("mutating", "POST /api/projects/{slug}/backups/{key}/fetch", s.backupFetch)
	reg("authed", "GET /api/projects/{slug}/backups/settings", s.backupSettings)
	reg("mutating", "PUT /api/projects/{slug}/backups/settings", s.backupSettingsSave)
	reg("public", "/", s.ui)
	return s.withSecurityHeaders(mux)
}

type routeKind struct {
	Kind    string
	Pattern string
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "version": version.Version})
}

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.auth.Status()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"needsSetup": st.NeedsSetup,
		"dev":        s.cfg.Dev,
		"domain":     s.cfg.Domain,
		"studioURL":  s.cfg.StudioURL(),
		"version":    version.Version,
	})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) {
		return
	}
	var body struct {
		Token    string `json:"token"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	raw, err := s.auth.Setup(body.Token, body.Email, body.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	_ = s.store.AddAudit("auth.setup", "", body.Email)
	s.setSession(w, raw)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) {
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	raw, err := s.auth.Login(clientIP(r), body.Email, body.Password, body.Code)
	if auth.IsTOTPRequired(err) {
		writeJSON(w, 401, map[string]any{"error": "Enter the authenticator code.", "code": "totp_required"})
		return
	}
	if err != nil {
		_ = s.store.AddAuditIP("auth.login.failed", "", err.Error(), clientIP(r))
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	_ = s.store.AddAuditIP("auth.login", "", "", clientIP(r))
	s.setSession(w, raw)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) {
		return
	}
	if raw := sessionValue(r); raw != "" {
		_ = s.auth.Logout(raw)
	}
	clearSessionCookies(w, !s.cfg.Dev)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.auth.ChangePassword(body.Current, body.Next); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	clearSessionCookies(w, !s.cfg.Dev)
	_ = s.store.AddAuditIP("auth.password", "", "", clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) sessionList(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSessions(sessionValue(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	if list == nil {
		list = []store.SessionInfo{}
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		out = append(out, map[string]any{"id": item.ID, "ip": item.IP, "createdAt": item.Created, "lastSeen": item.LastSeen, "current": item.Current})
	}
	writeJSON(w, 200, out)
}

func (s *Server) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.LogoutEverywhere(); err != nil {
		writeErr(w, err)
		return
	}
	clearSessionCookies(w, !s.cfg.Dev)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func clearSessionCookies(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure})
}

func (s *Server) sessionRevoke(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSessionID(r.PathValue("id")); err != nil {
		writeJSON(w, 404, map[string]any{"error": "session not found"})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !s.cfg.Dev {
			w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	st, err := s.auth.Status()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"email": st.Email, "totpEnabled": st.TOTP})
}

func (s *Server) totpBegin(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	secret, url, err := s.auth.BeginTOTP("myOpenBase")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"secret": secret, "url": url})
}

func (s *Server) totpEnable(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.auth.EnableTOTP(body.Code); err != nil {
		writeErr(w, err)
		return
	}
	_ = s.store.AddAudit("auth.totp", "", "enabled")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) totpDisable(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.auth.DisableTOTP(body.Password, body.Code); err != nil {
		writeErr(w, err)
		return
	}
	_ = s.store.AddAudit("auth.totp", "", "disabled")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) dnsCheck(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	host := "studio." + s.cfg.Domain
	probe := "dnsprobe." + s.cfg.Domain
	if s.cfg.Dev {
		writeJSON(w, 200, map[string]any{"ok": true, "dev": true, "host": host, "resolved": []string{"127.0.0.1"}, "serverIP": "127.0.0.1", "wildcard": "*." + s.cfg.Domain})
		return
	}
	resolved, err := net.LookupHost(host)
	wild, werr := net.LookupHost(probe)
	serverIP := outboundIP()
	studioProblem := dnsFailure(host, resolved, err, serverIP)
	wildProblem := dnsFailure(probe, wild, werr, serverIP)
	if err != nil {
		resolved = nil
	}
	payload := map[string]any{"ok": studioProblem == "" && wildProblem == "", "dev": false, "host": host, "resolved": resolved, "serverIP": serverIP, "wildcard": "*." + s.cfg.Domain}
	if problem := joinDNS(studioProblem, wildProblem); problem != "" {
		payload["error"] = problem
	}
	writeJSON(w, 200, payload)
}

// dnsFailure reports why one name does not point at this server. An empty
// result means the lookup returned the server address.
func dnsFailure(host string, resolved []string, err error, serverIP string) string {
	if err != nil {
		return err.Error()
	}
	if serverIP == "" {
		return "this server has no address to compare"
	}
	for _, ip := range resolved {
		if ip == serverIP {
			return ""
		}
	}
	return host + " does not point at this server"
}

func joinDNS(parts ...string) string {
	out := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if out != "" {
			out += "; "
		}
		out += part
	}
	return out
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	entries, err := s.store.ListAudit(r.URL.Query().Get("project"), 80)
	if err != nil {
		writeErr(w, err)
		return
	}
	if entries == nil {
		entries = []store.AuditEntry{}
	}
	writeJSON(w, 200, entries)
}

func (s *Server) releaseList(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	list, err := s.mgr.Releases(ctx)
	if err != nil {
		list = []releases.Release{{Version: releases.DefaultVersion, Tested: true}}
	}
	writeJSON(w, 200, map[string]any{"releases": list, "defaultVersion": releases.DefaultVersion})
}

func (s *Server) projectList(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.List(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) projectCreate(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Environment string `json:"environment"`
		Version     string `json:"version"`
		Color       string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	view, err := s.mgr.Create(ctx, manager.CreateInput{Name: body.Name, Slug: body.Slug, Environment: body.Environment, Version: body.Version, Color: body.Color})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, view)
}

func (s *Server) projectGet(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	view, err := s.mgr.Get(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) projectColor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Color string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	view, err := s.mgr.SetColor(r.PathValue("slug"), body.Color)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request) {
	free, tight := s.mgr.Disk()
	writeJSON(w, 200, map[string]any{"version": version.Version, "diskFree": free, "diskTight": tight})
}

func (s *Server) projectStart(w http.ResponseWriter, r *http.Request) {
	s.projectAction(w, r, func(ctx context.Context, slug string) (manager.View, error) {
		return s.mgr.Start(ctx, slug)
	})
}

func (s *Server) projectStop(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	view, err := s.mgr.Stop(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) projectRestart(w http.ResponseWriter, r *http.Request) {
	s.projectAction(w, r, func(ctx context.Context, slug string) (manager.View, error) {
		return s.mgr.Restart(ctx, slug)
	})
}

func (s *Server) projectAction(w http.ResponseWriter, r *http.Request, fn func(context.Context, string) (manager.View, error)) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	view, err := fn(ctx, r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) projectDelete(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.mgr.Delete(r.PathValue("slug"), body.Confirm); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) projectClone(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Environment string `json:"environment"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	view, err := s.mgr.Clone(ctx, r.PathValue("slug"), manager.CreateInput{Name: body.Name, Slug: body.Slug, Environment: body.Environment})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, view)
}

func (s *Server) projectUpgrade(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Version        string `json:"version"`
		Confirm        string `json:"confirm"`
		ConfirmVersion string `json:"confirmVersion"`
		SaveCopy       *bool  `json:"saveCopy"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	view, err := s.mgr.Upgrade(ctx, r.PathValue("slug"), body.Version, body.Confirm, body.ConfirmVersion, copyFlag(body.SaveCopy))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) credentials(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	creds, err := s.mgr.Credentials(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, creds)
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	lines, err := s.mgr.Logs(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, lines)
}

func (s *Server) logsStream(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", 500)
		return
	}
	existing, ch, cancel, err := s.mgr.SubscribeLogs(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	for _, line := range existing {
		writeEvent(w, line)
	}
	flusher.Flush()
	if ch == nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case line, ok := <-ch:
			if !ok {
				return
			}
			writeEvent(w, line)
			flusher.Flush()
		}
	}
}

func writeEvent(w http.ResponseWriter, line any) {
	raw, _ := json.Marshal(line)
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(raw)
	_, _ = w.Write([]byte("\n\n"))
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	schema, err := s.mgr.Schema(r.Context(), r.PathValue("slug"), r.URL.Query().Get("database"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, schema)
}

func (s *Server) sqlQuery(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		SQL      string `json:"sql"`
		Database string `json:"database"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	result, err := s.mgr.Query(r.Context(), r.PathValue("slug"), body.Database, body.SQL)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) sqlExec(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		SQL      string `json:"sql"`
		Commit   bool   `json:"commit"`
		SaveCopy *bool  `json:"saveCopy"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	result, err := s.mgr.Exec(r.Context(), r.PathValue("slug"), body.SQL, body.Commit, copyFlag(body.SaveCopy))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) sqlHistory(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.History(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if list == nil {
		list = []store.HistoryEntry{}
	}
	writeJSON(w, 200, list)
}

func (s *Server) sqlSaved(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.Saved(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if list == nil {
		list = []store.SavedQuery{}
	}
	writeJSON(w, 200, list)
}

func (s *Server) sqlSave(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Name     string `json:"name"`
		SQL      string `json:"sql"`
		Database string `json:"database"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	q, err := s.mgr.SaveQuery(r.PathValue("slug"), body.Name, body.Database, body.SQL)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, q)
}

func (s *Server) sqlDeleteSaved(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	if err := s.mgr.DeleteSaved(r.PathValue("slug"), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) migrationList(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.Migrations(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) migrationCreate(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Title      string `json:"title"`
		Kind       string `json:"kind"`
		Collection string `json:"collection"`
		Field      string `json:"field"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := s.mgr.CreateMigration(r.PathValue("slug"), body.Title, body.Kind, body.Collection, body.Field)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, item)
}

func (s *Server) migrationGet(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	item, err := s.mgr.Migration(r.PathValue("slug"), r.PathValue("name"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, item)
}

func (s *Server) migrationSave(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.mgr.SaveMigration(r.PathValue("slug"), r.PathValue("name"), body.Body); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) migrationDelete(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	if err := s.mgr.DeleteMigration(r.PathValue("slug"), r.PathValue("name")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) migrationApply(w http.ResponseWriter, r *http.Request) {
	s.migrateAction(w, r, s.mgr.ApplyMigrations)
}

func (s *Server) migrationRollback(w http.ResponseWriter, r *http.Request) {
	s.migrateAction(w, r, s.mgr.RollbackMigration)
}

func (s *Server) migrateAction(w http.ResponseWriter, r *http.Request, fn func(context.Context, string, bool) (manager.MigrateOutcome, error)) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		SaveCopy *bool `json:"saveCopy"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	outcome, err := fn(ctx, r.PathValue("slug"), copyFlag(body.SaveCopy))
	if err != nil {
		var op *manager.Error
		if errors.As(err, &op) && op.Output != "" {
			writeJSON(w, op.Status, map[string]any{"error": op.Msg, "output": op.Output, "snapshot": op.Snapshot, "ok": false, "restored": op.Restored})
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, outcome)
}

func (s *Server) automigrate(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	view, err := s.mgr.SetAutomigrate(ctx, r.PathValue("slug"), body.Enabled)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) snapshots(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.Snapshots(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) snapshotRestore(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := s.mgr.RestoreSnapshot(ctx, r.PathValue("slug"), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) backupList(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.Backups(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) backupCreate(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	key, err := s.mgr.CreateBackup(ctx, r.PathValue("slug"), body.Name)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "key": key})
}

func (s *Server) backupDelete(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	if err := s.mgr.DeleteBackup(r.Context(), r.PathValue("slug"), r.PathValue("key")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) backupRestore(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body struct {
		Confirm  string `json:"confirm"`
		SaveCopy *bool  `json:"saveCopy"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	if err := s.mgr.RestoreBackup(ctx, r.PathValue("slug"), r.PathValue("key"), body.Confirm, copyFlag(body.SaveCopy)); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) backupDownload(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	path, err := s.mgr.BackupPath(r.PathValue("slug"), r.PathValue("key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=\""+r.PathValue("key")+"\"")
	http.ServeFile(w, r, path)
}

func (s *Server) backupUpload(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (10<<30)+4096)
	name := r.URL.Query().Get("name")
	var reader io.Reader
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		mr, err := r.MultipartReader()
		if err != nil {
			writeErr(w, err)
			return
		}
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				writeErr(w, err)
				return
			}
			if part.FormName() == "file" || part.FileName() != "" {
				reader = part
				if name == "" {
					name = part.FileName()
				}
				break
			}
		}
	} else {
		reader = r.Body
	}
	if reader == nil {
		writeJSON(w, 400, map[string]any{"error": "choose a zip file"})
		return
	}
	key, err := s.mgr.UploadBackup(r.PathValue("slug"), name, reader)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "key": key})
}

func (s *Server) trashList(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	list, err := s.mgr.ListTrash()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) trashRestore(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	view, err := s.mgr.RestoreDeleted(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) trashDelete(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	if err := s.mgr.DeleteForever(r.PathValue("slug")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func copyFlag(flag *bool) bool {
	return flag == nil || *flag
}

func (s *Server) offsiteGet(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	view, err := s.mgr.Offsite()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) offsiteSave(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body manager.OffsiteView
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.mgr.SaveOffsite(body); err != nil {
		writeErr(w, err)
		return
	}
	view, err := s.mgr.Offsite()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) offsiteTest(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	if err := s.mgr.TestOffsite(ctx); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) notifyGet(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	view, err := s.mgr.NotifySettings()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) notifySave(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body manager.NotifyView
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.mgr.SaveNotify(body); err != nil {
		writeErr(w, err)
		return
	}
	view, err := s.mgr.NotifySettings()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) backupFetch(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	if err := s.mgr.FetchOffsite(ctx, r.PathValue("slug"), r.PathValue("key")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) backupSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r) {
		return
	}
	settings, err := s.mgr.BackupSettings(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, settings)
}

func (s *Server) backupSettingsSave(w http.ResponseWriter, r *http.Request) {
	if !csrf(w, r) || !s.requireSession(w, r) {
		return
	}
	var body manager.BackupSettings
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.mgr.UpdateBackupSettings(r.Context(), r.PathValue("slug"), body); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if s.proxy != nil {
		s.proxy.ServeHTTP(w, r)
		return
	}
	if s.files == nil {
		http.Error(w, "UI is not built. Run make build, or start with --vite.", 500)
		return
	}
	rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if rel == "." || rel == "" || rel == "index.html" || !s.hasFile(rel) {
		// Serve the file bytes directly. FileServer redirects any URL ending
		// in /index.html to ./, which drops the SPA route and the setup token.
		s.serveIndex(w, r)
		return
	}
	http.FileServer(http.FS(s.files)).ServeHTTP(w, r)
}

func (s *Server) hasFile(rel string) bool {
	info, err := fs.Stat(s.files, rel)
	return err == nil && !info.IsDir()
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	f, err := s.files.Open("index.html")
	if err != nil {
		http.Error(w, "UI is not built. Run make build, or start with --vite.", 500)
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "UI is not built. Run make build, or start with --vite.", 500)
		return
	}
	info, err := f.Stat()
	if err != nil {
		http.Error(w, "UI is not built. Run make build, or start with --vite.", 500)
		return
	}
	http.ServeContent(w, r, "index.html", info.ModTime(), rs)
}

func (s *Server) requireSession(w http.ResponseWriter, r *http.Request) bool {
	raw := sessionValue(r)
	if raw == "" {
		writeJSON(w, 401, map[string]any{"error": "Sign in to continue."})
		return false
	}
	ok, err := s.auth.SessionOK(raw)
	if err != nil || !ok {
		writeJSON(w, 401, map[string]any{"error": "Sign in to continue."})
		return false
	}
	return true
}

func sessionValue(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return ""
	}
	return c.Value
}

func (s *Server) setSession(w http.ResponseWriter, raw string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: raw, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: !s.cfg.Dev, MaxAge: 14 * 24 * 3600,
	})
}

func csrf(w http.ResponseWriter, r *http.Request) bool {
	if !csrfOK(r) {
		writeJSON(w, 403, map[string]any{"error": "missing studio request header"})
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
			writeJSON(w, 403, map[string]any{"error": "this request came from another site"})
			return false
		}
	}
	return true
}

func csrfOK(r *http.Request) bool {
	return r.Header.Get(csrfHeader) == "1"
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dest); err != nil {
		writeJSON(w, 400, map[string]any{"error": "the request body is not valid JSON"})
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, err error) {
	var op *manager.Error
	if errors.As(err, &op) {
		writeJSON(w, op.Status, map[string]any{"error": op.Msg, "output": op.Output, "snapshot": op.Snapshot})
		return
	}
	slog.Error("request failed", "err", err)
	writeJSON(w, 500, map[string]any{"error": "Something went wrong."})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func outboundIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer conn.Close()
	addr, _ := conn.LocalAddr().(*net.UDPAddr)
	if addr == nil {
		return ""
	}
	return addr.IP.String()
}
