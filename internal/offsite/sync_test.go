package offsite

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyncUploadsAndKeepsThirty(t *testing.T) {
	dir := t.TempDir()
	bucket := FS{Dir: filepath.Join(dir, "bucket")}
	local := filepath.Join(dir, "copy.zip")
	if err := os.WriteFile(local, []byte("zip-bytes"), 0o640); err != nil {
		t.Fatal(err)
	}
	var remotes []Remote
	for i := 0; i < 31; i++ {
		remotes = append(remotes, Remote{Project: "demo", Key: string(rune('a'+i%26)) + string(rune('0'+i)), RemoteKey: "demo/old", Mod: time.Now().Add(-time.Duration(i) * time.Hour)})
	}
	uploaded, removed, err := Sync(context.Background(), bucket, "myopenbase", []Local{{
		Project: "demo", Key: "fresh.zip", Path: local, Mod: time.Now(),
	}}, remotes)
	if err != nil {
		t.Fatal(err)
	}
	if len(uploaded) != 1 || uploaded[0].RemoteKey != "myopenbase/demo/fresh.zip" {
		t.Fatalf("uploaded %+v", uploaded)
	}
	got, err := bucket.Get(context.Background(), "myopenbase/demo/fresh.zip")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := ioReadAll(got)
	got.Close()
	if string(body) != "zip-bytes" {
		t.Fatalf("fetched %q", body)
	}
	if len(removed) == 0 {
		t.Fatal("expected old copies to be removed")
	}
}

func ioReadAll(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	return ioRead(r)
}

func ioRead(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	buf := make([]byte, 0, 32)
	tmp := make([]byte, 16)
	for {
		n, err := r.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return buf, err
		}
	}
}

type rejectKey struct {
	FS
	key string
}

func (b rejectKey) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	if strings.Contains(key, b.key) {
		return os.ErrPermission
	}
	return b.FS.Put(ctx, key, r, size)
}

func TestSyncContinuesAfterOneFailure(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "copy.zip")
	if err := os.WriteFile(local, []byte("zip-bytes"), 0o640); err != nil {
		t.Fatal(err)
	}
	bucket := rejectKey{FS: FS{Dir: filepath.Join(dir, "bucket")}, key: "bad.zip"}
	uploaded, _, err := Sync(context.Background(), bucket, "myopenbase", []Local{
		{Project: "demo", Key: "bad.zip", Path: local, Mod: time.Now()},
		{Project: "demo", Key: "good.zip", Path: local, Mod: time.Now()},
	}, nil)
	if err == nil {
		t.Fatal("expected the failed copy to be reported")
	}
	if len(uploaded) != 1 || uploaded[0].Key != "good.zip" {
		t.Fatalf("uploaded %+v", uploaded)
	}
}

func TestFetchRoundTrip(t *testing.T) {
	dir := t.TempDir()
	bucket := FS{Dir: dir}
	payload := []byte("database-copy")
	if err := bucket.Put(context.Background(), "myopenbase/demo/copy.zip", bytes.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	rc, err := bucket.Get(context.Background(), "myopenbase/demo/copy.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	body, err := ioRead(rc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, payload) {
		t.Fatalf("got %q", body)
	}
}
