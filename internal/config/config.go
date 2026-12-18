package config

import (
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the process configuration for the studio manager.
type Config struct {
	DataDir   string
	Domain    string
	Dev       bool
	HTTPAddr  string
	ACMEEmail string
	ViteURL   string
	PortStart int
	PortEnd   int
}

func (c Config) StudioHost() string {
	return "studio." + c.Domain
}

func (c Config) ProjectHost(slug string) string {
	return slug + "." + c.Domain
}

func (c Config) listenPort() string {
	_, port, err := net.SplitHostPort(c.HTTPAddr)
	if err != nil || port == "" {
		return ""
	}
	return port
}

// PublicBase is the browser origin for a host, including the dev port.
func (c Config) PublicBase(host string) string {
	if c.Dev {
		port := c.listenPort()
		if port == "" || port == "80" {
			return "http://" + host
		}
		return "http://" + host + ":" + port
	}
	return "https://" + host
}

func (c Config) StudioURL() string {
	return c.PublicBase(c.StudioHost())
}

func (c Config) ProjectURL(slug string) string {
	return c.PublicBase(c.ProjectHost(slug))
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.DataDir) == "" {
		return fmt.Errorf("data dir is required")
	}
	if strings.TrimSpace(c.Domain) == "" {
		return fmt.Errorf("domain is required")
	}
	if !c.Dev && (c.Domain == "localhost" || strings.HasSuffix(c.Domain, ".localhost")) {
		return fmt.Errorf("production mode needs a real domain, not %s", c.Domain)
	}
	if c.PortStart <= 0 || c.PortEnd < c.PortStart {
		return fmt.Errorf("invalid port range")
	}
	return nil
}

// FromArgs loads configuration from environment variables and flags.
// The env vars are MYOPENBASE_DATA_DIR, MYOPENBASE_DOMAIN, MYOPENBASE_DEV,
// MYOPENBASE_HTTP, MYOPENBASE_ACME_EMAIL, and MYOPENBASE_VITE.
func FromArgs(args []string) (Config, error) {
	devDefault := true
	if v, ok := lookupEnv("DEV"); ok {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("MYOPENBASE_DEV: %w", err)
		}
		devDefault = parsed
	}
	domainDefault := envOr("DOMAIN", "localhost")
	if !devDefault && !envPresent("DOMAIN") {
		domainDefault = ""
	}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	cfg := Config{}
	fs.StringVar(&cfg.DataDir, "data-dir", envOr("DATA_DIR", "data"), "directory for metadata, binaries, and projects")
	fs.StringVar(&cfg.Domain, "domain", domainDefault, "base domain (studio.<domain> and <project>.<domain>)")
	fs.BoolVar(&cfg.Dev, "dev", devDefault, "serve plain HTTP for *.localhost")
	fs.StringVar(&cfg.HTTPAddr, "http", envOr("HTTP", "127.0.0.1:8090"), "dev listen address")
	fs.StringVar(&cfg.ACMEEmail, "acme-email", envOr("ACME_EMAIL", ""), "Let's Encrypt contact email")
	fs.StringVar(&cfg.ViteURL, "vite", envOr("VITE", ""), "optional Vite dev server URL")
	fs.IntVar(&cfg.PortStart, "port-start", 19000, "first loopback port for PocketBase instances")
	fs.IntVar(&cfg.PortEnd, "port-end", 19999, "last loopback port for PocketBase instances")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	cfg.Domain = strings.TrimSpace(strings.TrimPrefix(cfg.Domain, "."))
	abs, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return Config{}, err
	}
	cfg.DataDir = abs
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func lookupEnv(suffix string) (string, bool) {
	v, ok := os.LookupEnv("MYOPENBASE_" + suffix)
	return v, ok
}

func envPresent(suffix string) bool {
	return strings.TrimSpace(os.Getenv("MYOPENBASE_"+suffix)) != ""
}

func envOr(suffix, fallback string) string {
	if v, ok := lookupEnv(suffix); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}
