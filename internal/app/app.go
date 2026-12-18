package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"myopenbase/internal/api"
	"myopenbase/internal/auth"
	"myopenbase/internal/config"
	"myopenbase/internal/instance"
	"myopenbase/internal/manager"
	"myopenbase/internal/proxy"
	"myopenbase/internal/releases"
	"myopenbase/internal/secrets"
	"myopenbase/internal/store"
	"myopenbase/web"
)

// App is the running studio manager.
type App struct {
	Config  config.Config
	Store   *store.Store
	Auth    *auth.Service
	Manager *manager.Manager
	handler http.Handler
}

func Open(cfg config.Config) (*App, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, err
	}
	box, err := secrets.Open(filepath.Join(cfg.DataDir, "master.key"))
	if err != nil {
		return nil, err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "meta.db"))
	if err != nil {
		return nil, err
	}
	au := auth.New(st, box)
	rel := releases.NewCache(filepath.Join(cfg.DataDir, "bin", "pocketbase"), releases.GitHub{})
	sup := instance.NewSupervisor()
	mgr := manager.New(cfg, st, box, sup, rel)
	files, err := webui.FS()
	if err != nil {
		st.Close()
		return nil, err
	}
	var vite *url.URL
	if cfg.ViteURL != "" {
		vite, err = url.Parse(cfg.ViteURL)
		if err != nil {
			st.Close()
			return nil, err
		}
	}
	apiServer := api.New(api.Deps{Config: cfg, Auth: au, Manager: mgr, Store: st, Files: files, Vite: vite})
	router := &proxy.Router{
		Domain: cfg.Domain, StudioHost: cfg.StudioHost(), API: apiServer.Handler(),
		Route: mgr.Route,
	}
	app := &App{Config: cfg, Store: st, Auth: au, Manager: mgr, handler: router}
	if err := app.ensureSetup(); err != nil {
		st.Close()
		return nil, err
	}
	return app, nil
}

func (a *App) Handler() http.Handler { return a.handler }

func (a *App) Serve(ctx context.Context) error {
	go a.Manager.Resume(ctx)
	allow := proxy.AllowHost(a.Config.Domain, a.Config.StudioHost(), func(slug string) bool {
		_, _, ok := a.Manager.Route(slug)
		return ok
	})
	return proxy.Serve(ctx, a.Config, a.handler, allow)
}

func (a *App) Close() {
	if a.Manager != nil {
		a.Manager.Shutdown()
	}
	if a.Store != nil {
		_ = a.Store.Close()
	}
}

func (a *App) ensureSetup() error {
	has, err := a.Store.HasAdmin()
	if err != nil {
		return err
	}
	path := filepath.Join(a.Config.DataDir, "setup.token")
	if has {
		_ = os.Remove(path)
		return nil
	}
	if b, err := os.ReadFile(path); err == nil {
		raw := strings.TrimSpace(string(b))
		ok, err := a.Auth.SetupTokenValid(raw)
		if err != nil {
			return err
		}
		if ok {
			a.printSetup(raw)
			return nil
		}
	}
	raw, err := a.Auth.IssueSetupToken()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(raw+"\n"), 0o600); err != nil {
		return err
	}
	a.printSetup(raw)
	return nil
}

func (a *App) printSetup(token string) {
	link := a.Config.StudioURL() + "/setup?token=" + token
	fmt.Println("myOpenBase needs an admin.")
	fmt.Println("Setup token:", token)
	fmt.Println("Open", link)
	slog.Info("setup required", "url", link)
}

// ResetAdmin clears the admin account and prints a new setup token.
func ResetAdmin(cfg config.Config) error {
	app, err := Open(cfg)
	if err != nil {
		return err
	}
	defer app.Close()
	raw, err := app.Auth.ResetAdmin()
	if err != nil {
		return err
	}
	path := filepath.Join(cfg.DataDir, "setup.token")
	if err := os.WriteFile(path, []byte(raw+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Println("Admin reset. Open", cfg.StudioURL()+"/setup?token="+raw)
	return nil
}
