package secrets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sec rets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "master.key")
	box, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := box.Encrypt("super-secret-value")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := again.Decrypt(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got != "super-secret-value" {
		t.Fatalf("got %q", got)
	}
	if _, err := again.Decrypt([]byte("nope")); err == nil {
		t.Fatal("expected decrypt error")
	}
}
