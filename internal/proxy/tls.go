package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"myopenbase/internal/config"

	"github.com/caddyserver/certmagic"
)

// Serve runs the dev HTTP server or the production HTTP and HTTPS servers.
func Serve(ctx context.Context, cfg config.Config, handler http.Handler, allow func(host string) error) error {
	if cfg.Dev {
		return DevServer(ctx.Done(), cfg.HTTPAddr, handler)
	}
	magic := certmagic.NewDefault()
	magic.Storage = &certmagic.FileStorage{Path: filepath.Join(cfg.DataDir, "certs")}
	magic.OnDemand = &certmagic.OnDemandConfig{
		DecisionFunc: func(ctx context.Context, name string) error {
			return allow(name)
		},
	}
	issuer := certmagic.NewACMEIssuer(magic, certmagic.ACMEIssuer{
		CA:     certmagic.LetsEncryptProductionCA,
		Email:  cfg.ACMEEmail,
		Agreed: true,
	})
	magic.Issuers = []certmagic.Issuer{issuer}
	tlsConfig := magic.TLSConfig()
	tlsConfig.NextProtos = append([]string{"h2", "http/1.1"}, tlsConfig.NextProtos...)

	httpsSrv := &http.Server{
		Addr:              ":443",
		Handler:           handler,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 10 * time.Second,
	}
	httpHandler := issuer.HTTPChallengeHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := hostname(r.Host)
		target := "https://" + host + r.URL.RequestURI()
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
	}))
	httpSrv := &http.Server{
		Addr:              ":80",
		Handler:           httpHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 2)
	go func() { errCh <- httpSrv.ListenAndServe() }()
	go func() {
		errCh <- httpsSrv.ListenAndServeTLS("", "")
	}()
	select {
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shut)
		_ = httpsSrv.Shutdown(shut)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// AllowHost is the on-demand TLS decision for studio and known project slugs.
func AllowHost(domain, studio string, known func(slug string) bool) func(string) error {
	return func(host string) error {
		host = hostname(host)
		if host == studio {
			return nil
		}
		slug, ok := projectSlug(host, domain)
		if !ok || !known(slug) {
			return fmt.Errorf("refusing certificate for %s", host)
		}
		return nil
	}
}
