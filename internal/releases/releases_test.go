package releases

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyAndChecksumParse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pocketbase_0.0.1_linux_amd64.zip")
	if err := os.WriteFile(path, []byte("hello-archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256Hex(t, path)
	text := h + "  pocketbase_0.0.1_linux_amd64.zip\n"
	got, err := checksumFor("pocketbase_0.0.1_linux_amd64.zip", text)
	if err != nil || got != h {
		t.Fatalf("checksum %s err %v", got, err)
	}
	if err := VerifySHA256(path, h); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(path, "deadbeef"); err == nil {
		t.Fatal("expected mismatch")
	}
}

func sha256Hex(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
