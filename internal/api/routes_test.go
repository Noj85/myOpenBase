package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"myopenbase/internal/auth"
	"myopenbase/internal/config"
	"myopenbase/internal/secrets"
	"myopenbase/internal/store"
)

func TestEveryRouteChecksSessionAndOrigin(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir + "/meta.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	box, err := secrets.Open(dir + "/master.key")
	if err != nil {
		t.Fatal(err)
	}
	au := auth.New(st, box)
	token, err := au.IssueSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	session, err := au.Setup(token, "ada@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Deps{Config: config.Config{Dev: true, Domain: "localhost"}, Auth: au, Store: st})
	handler := srv.Handler()
	if len(srv.routes) < 40 {
		t.Fatalf("expected the route list, got %d", len(srv.routes))
	}
	for _, rt := range srv.routes {
		method, path, ok := strings.Cut(rt.Pattern, " ")
		if !ok {
			path = rt.Pattern
			method = http.MethodGet
		}
		path = strings.NewReplacer("{slug}", "demo", "{name}", "1_demo.js", "{id}", "abc", "{key}", "copy.zip").Replace(path)
		if rt.Kind == "public" {
			continue
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without a cookie: %d", rt.Pattern, rec.Code)
		}
		if rt.Kind != "mutating" {
			continue
		}
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Host = "studio.localhost"
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s without the header: %d", rt.Pattern, rec.Code)
		}
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Host = "studio.localhost"
		req.Header.Set(csrfHeader, "1")
		req.Header.Set("Origin", "https://evil.example")
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s foreign origin: %d", rt.Pattern, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	handler.ServeHTTP(rec, req)
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("headers %v", rec.Header())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("api responses must not be stored")
	}
}
