package proxy

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

// Router sends studio.<domain> to the manager and <slug>.<domain> to PocketBase.
type Router struct {
	Domain     string
	StudioHost string
	API        http.Handler
	Route      func(slug string) (upstream string, running bool, ok bool)
	Vite       *url.URL
}

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := hostname(r.Host)
	if slug, ok := projectSlug(host, rt.Domain); ok {
		if strings.HasPrefix(r.URL.Path, "/api/_studio/") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		upstream, running, found := rt.Route(slug)
		if !found {
			http.Error(w, "unknown project", http.StatusNotFound)
			return
		}
		if !running {
			http.Error(w, "This project is stopped. Start it from myOpenBase.", http.StatusServiceUnavailable)
			return
		}
		target, err := url.Parse(upstream)
		if err != nil {
			http.Error(w, "bad upstream", http.StatusBadGateway)
			return
		}
		proxy := &httputil.ReverseProxy{
			FlushInterval: -1,
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				http.Error(w, "project is not reachable", http.StatusBadGateway)
			},
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.Out.Host = pr.In.Host
				pr.SetXForwarded()
			},
		}
		proxy.ServeHTTP(w, r)
		return
	}
	if isStudio(host, rt.StudioHost) {
		rt.API.ServeHTTP(w, r)
		return
	}
	http.NotFound(w, r)
}

func hostname(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return strings.ToLower(hostport)
	}
	return strings.ToLower(host)
}

func isStudio(host, studio string) bool {
	return host == studio || host == "localhost" || host == "127.0.0.1"
}

func projectSlug(host, domain string) (string, bool) {
	suffix := "." + domain
	if !strings.HasSuffix(host, suffix) {
		return "", false
	}
	slug := strings.TrimSuffix(host, suffix)
	if slug == "" || slug == "studio" || strings.Contains(slug, ".") {
		return "", false
	}
	return slug, true
}

// DevServer runs plain HTTP until ctx is cancelled.
func DevServer(ctxDone <-chan struct{}, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	select {
	case <-ctxDone:
		shut, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		return nil
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}
