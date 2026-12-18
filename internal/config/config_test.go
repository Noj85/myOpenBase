package config

import (
	"path/filepath"
	"testing"
)

func TestDataDirIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := FromArgs([]string{"--dev", "--data-dir", "data"})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(cfg.DataDir) {
		t.Fatalf("data dir %q is relative", cfg.DataDir)
	}
}
