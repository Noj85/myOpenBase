package offsite

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Bucket is the storage a copy can leave the server on.
type Bucket interface {
	Put(ctx context.Context, key string, r io.Reader, size int64) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// FS is a filesystem stand-in for tests and for a bucket that is just a folder.
type FS struct {
	Dir string
}

func (f FS) Put(_ context.Context, key string, r io.Reader, _ int64) error {
	path, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, r)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (f FS) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := f.path(key)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (f FS) Delete(_ context.Context, key string) error {
	path, err := f.path(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (f FS) path(key string) (string, error) {
	key = strings.TrimPrefix(filepath.ToSlash(key), "/")
	if key == "" || strings.Contains(key, "..") {
		return "", os.ErrInvalid
	}
	path := filepath.Join(f.Dir, filepath.FromSlash(key))
	if !strings.HasPrefix(path, f.Dir+string(os.PathSeparator)) && path != f.Dir {
		return "", os.ErrInvalid
	}
	return path, nil
}

// Local is one checked copy on this server.
type Local struct {
	Project string
	Key     string
	Path    string
	Mod     time.Time
}

// Remote is one copy already stored off the server.
type Remote struct {
	Project   string
	Key       string
	RemoteKey string
	Mod       time.Time
}

// Sync uploads checked copies that are not off the server yet and keeps the newest 30 per project.
func Sync(ctx context.Context, bucket Bucket, prefix string, locals []Local, remotes []Remote) (uploaded []Remote, removed []Remote, err error) {
	have := map[string]bool{}
	for _, item := range remotes {
		have[item.Project+"/"+item.Key] = true
	}
	var failed error
	for _, item := range locals {
		if have[item.Project+"/"+item.Key] {
			continue
		}
		f, err := os.Open(item.Path)
		if err != nil {
			if failed == nil {
				failed = fmt.Errorf("%s: %w", item.Key, err)
			}
			continue
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			if failed == nil {
				failed = fmt.Errorf("%s: %w", item.Key, err)
			}
			continue
		}
		remoteKey := strings.Trim(prefix, "/") + "/" + item.Project + "/" + item.Key
		remoteKey = strings.TrimPrefix(remoteKey, "/")
		err = bucket.Put(ctx, remoteKey, f, st.Size())
		f.Close()
		if err != nil {
			if failed == nil {
				failed = fmt.Errorf("%s: %w", item.Key, err)
			}
			continue
		}
		uploaded = append(uploaded, Remote{Project: item.Project, Key: item.Key, RemoteKey: remoteKey, Mod: item.Mod})
		remotes = append(remotes, Remote{Project: item.Project, Key: item.Key, RemoteKey: remoteKey, Mod: item.Mod})
	}
	byProject := map[string][]Remote{}
	for _, item := range remotes {
		byProject[item.Project] = append(byProject[item.Project], item)
	}
	for _, list := range byProject {
		sort.Slice(list, func(i, j int) bool { return list[i].Mod.After(list[j].Mod) })
		if len(list) <= 30 {
			continue
		}
		for _, old := range list[30:] {
			if err := bucket.Delete(ctx, old.RemoteKey); err != nil {
				return uploaded, removed, err
			}
			removed = append(removed, old)
		}
	}
	return uploaded, removed, failed
}
