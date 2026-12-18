package app_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"myopenbase/internal/app"
	"myopenbase/internal/config"
)

func TestSetupAndLogin(t *testing.T) {
	cfg := config.Config{
		DataDir: t.TempDir(), Domain: "localhost", Dev: true,
		HTTPAddr: "127.0.0.1:8090", PortStart: 19000, PortEnd: 19020,
	}
	application, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()
	srv := httptest.NewServer(application.Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	res := do(t, client, srv.URL, http.MethodGet, "/api/setup/status", "")
	if !strings.Contains(res, `"needsSetup":true`) {
		t.Fatalf("status %s", res)
	}
	token := readToken(t, cfg.DataDir+"/setup.token")
	res = do(t, client, srv.URL, http.MethodPost, "/api/setup", `{"token":"`+token+`","email":"ada@example.com","password":"long-enough-password"}`)
	if !strings.Contains(res, `"ok":true`) {
		t.Fatalf("setup %s", res)
	}
	res = do(t, client, srv.URL, http.MethodGet, "/api/me", "")
	if !strings.Contains(res, "ada@example.com") {
		t.Fatalf("me %s", res)
	}
	res = do(t, client, srv.URL, http.MethodGet, "/api/projects", "")
	if strings.TrimSpace(res) != "[]" && !strings.Contains(res, "[") {
		t.Fatalf("projects %s", res)
	}
	blocked := raw(t, client, srv.URL, http.MethodPost, "/api/projects", `{}`, false)
	defer blocked.Body.Close()
	if blocked.StatusCode != 403 {
		t.Fatalf("csrf status %d", blocked.StatusCode)
	}
}

func TestSetupPageKeepsToken(t *testing.T) {
	cfg := config.Config{
		DataDir: t.TempDir(), Domain: "localhost", Dev: true,
		HTTPAddr: "127.0.0.1:8090", PortStart: 19000, PortEnd: 19020,
	}
	application, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer application.Close()
	srv := httptest.NewServer(application.Handler())
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for _, path := range []string{"/setup?token=abc", "/index.html", "/account"} {
		res, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s -> %d location %q", path, res.StatusCode, res.Header.Get("Location"))
		}
		if !strings.Contains(string(body), "myOpenBase") {
			t.Fatalf("%s did not serve the app", path)
		}
	}
}

func do(t *testing.T, client *http.Client, base, method, path, body string) string {
	t.Helper()
	res := raw(t, client, base, method, path, body, true)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		t.Fatalf("%s %s -> %d %s", method, path, res.StatusCode, b)
	}
	return string(b)
}

func raw(t *testing.T, client *http.Client, base, method, path, body string, csrf bool) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf {
		req.Header.Set("X-MyOpenBase-Request", "1")
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func readToken(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}
