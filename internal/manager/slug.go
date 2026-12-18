package manager

import (
	"fmt"
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var reserved = map[string]bool{
	"studio": true, "www": true, "api": true, "mail": true, "admin": true,
	"localhost": true, "myopenbase": true, "ftp": true, "smtp": true, "imap": true,
	"ns1": true, "ns2": true, "cdn": true, "static": true, "assets": true, "status": true,
}

func NormalizeSlug(slug string) (string, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !slugPattern.MatchString(slug) || strings.Contains(slug, "--") {
		return "", fmt.Errorf("use a short lowercase name, like habits or reading-list")
	}
	if reserved[slug] {
		return "", fmt.Errorf("%s is reserved", slug)
	}
	return slug, nil
}

func NormalizeEnv(env string) (string, error) {
	env = strings.ToLower(strings.TrimSpace(env))
	if env == "" {
		env = "dev"
	}
	switch env {
	case "dev", "staging", "prod":
		return env, nil
	default:
		return "", fmt.Errorf("environment must be dev, staging, or prod")
	}
}

func NormalizeVersion(version string) (string, error) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		return "", fmt.Errorf("version is required")
	}
	for _, part := range strings.Split(version, ".") {
		if part == "" {
			return "", fmt.Errorf("version %s is not valid", version)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("version %s is not valid", version)
			}
		}
	}
	if strings.Count(version, ".") != 2 {
		return "", fmt.Errorf("version %s is not valid", version)
	}
	return version, nil
}
