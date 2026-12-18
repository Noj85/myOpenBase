package pbclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client talks to one PocketBase instance on loopback.
type Client struct {
	BaseURL  string
	Email    string
	Password string
	HTTP     *http.Client
	// Recover runs once when a request is still unauthorized after a fresh sign-in.
	Recover   func(context.Context) error
	token     string
	recovered bool
}

func New(base, email, password string) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(base, "/"),
		Email:    email,
		Password: password,
		HTTP:     &http.Client{Timeout: 60 * time.Second},
	}
}

type ExecResult struct {
	DryRun     bool `json:"dryRun"`
	RolledBack bool `json:"rolledBack"`
	Results    []struct {
		Index        int   `json:"index"`
		RowsAffected int64 `json:"rowsAffected"`
	} `json:"results"`
}

type Backup struct {
	Key         string `json:"key"`
	Size        int64  `json:"size"`
	Modified    string `json:"modified"`
	Checked     *bool  `json:"checked,omitempty"`
	CheckDetail string `json:"checkDetail,omitempty"`
}

func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/health", nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("health %s", res.Status)
	}
	return nil
}

func (c *Client) Token(ctx context.Context) (string, error) {
	if c.token != "" {
		return c.token, nil
	}
	body, _ := json.Marshal(map[string]string{"identity": c.Email, "password": c.Password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/collections/_superusers/auth-with-password", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("superuser auth failed: %s", strings.TrimSpace(string(raw)))
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	if payload.Token == "" {
		return "", fmt.Errorf("superuser auth returned no token")
	}
	c.token = payload.Token
	return c.token, nil
}

func (c *Client) GetSettings(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.do(ctx, http.MethodGet, "/api/settings", nil, &out)
	return out, err
}

func (c *Client) PatchSettings(ctx context.Context, body any) error {
	return c.do(ctx, http.MethodPatch, "/api/settings", body, nil)
}

func (c *Client) ExecSQL(ctx context.Context, hookSecret string, statements []string, dryRun bool) (ExecResult, error) {
	var out ExecResult
	err := c.doExtra(ctx, http.MethodPost, "/api/_studio/sql/exec", map[string]any{
		"statements": statements,
		"dryRun":     dryRun,
	}, &out, map[string]string{"X-Studio-Secret": hookSecret})
	return out, err
}

func (c *Client) ListBackups(ctx context.Context) ([]Backup, error) {
	var out []Backup
	err := c.do(ctx, http.MethodGet, "/api/backups", nil, &out)
	return out, err
}

func (c *Client) CreateBackup(ctx context.Context, name string) error {
	slow := *c
	slow.HTTP = &http.Client{Timeout: 30 * time.Minute}
	return slow.do(ctx, http.MethodPost, "/api/backups", map[string]string{"name": name}, nil)
}

func (c *Client) DeleteBackup(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodDelete, "/api/backups/"+key, nil, nil)
}

func (c *Client) RestoreBackup(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodPost, "/api/backups/"+key+"/restore", map[string]any{}, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body any, dest any) error {
	return c.doExtra(ctx, method, path, body, dest, nil)
}

func (c *Client) doExtra(ctx context.Context, method, path string, body any, dest any, extra map[string]string) error {
	token, err := c.Token(ctx)
	if err != nil {
		return err
	}
	err = c.doOnce(ctx, method, path, body, dest, token, extra)
	if err == nil || !isUnauthorized(err) {
		return err
	}
	c.token = ""
	token, err = c.Token(ctx)
	if err != nil {
		return err
	}
	err = c.doOnce(ctx, method, path, body, dest, token, extra)
	if err == nil || !isUnauthorized(err) || c.Recover == nil || c.recovered {
		return err
	}
	c.recovered = true
	if recErr := c.Recover(ctx); recErr != nil {
		return err
	}
	c.token = ""
	token, err = c.Token(ctx)
	if err != nil {
		return err
	}
	return c.doOnce(ctx, method, path, body, dest, token, extra)
}

func isUnauthorized(err error) bool {
	return err != nil && strings.Contains(err.Error(), "401")
}

func (c *Client) doOnce(ctx context.Context, method, path string, body any, dest any, token string, extra map[string]string) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("401 %s", strings.TrimSpace(string(raw)))
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", method, path, strings.TrimSpace(string(raw)))
	}
	if dest != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, dest); err != nil {
			return err
		}
	}
	return nil
}
