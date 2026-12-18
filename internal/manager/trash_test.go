package manager

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"myopenbase/internal/config"
	"myopenbase/internal/instance"
	"myopenbase/internal/releases"
	"myopenbase/internal/secrets"
	"myopenbase/internal/store"
)

func TestTrashSurvivesUntilSevenDays(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := secrets.Open(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	m := New(config.Config{DataDir: dir, Domain: "localhost", Dev: true, PortStart: 1, PortEnd: 3}, st, box, instance.NewSupervisor(), releases.NewCache(filepath.Join(dir, "bin"), releases.GitHub{}))
	t.Cleanup(m.Shutdown)

	now := time.Now().UTC()
	project := filepath.Join(dir, "projects", "old-one")
	if err := os.MkdirAll(project, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "marker"), []byte("keep"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertProject(store.Project{
		Slug: "old-one", Name: "Old", Environment: "dev", Version: "0.40.6", Port: 1,
		SuperuserEmail: "a@example.com", SuperuserPasswordEnc: []byte("x"), HookSecretEnc: []byte("y"),
		DesiredState: "running", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete("old-one", "old-one"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(project); !os.IsNotExist(err) {
		t.Fatal("delete removed the project immediately")
	}
	if err := m.PurgeExpiredTrash(time.Now()); err != nil {
		t.Fatal(err)
	}
	listed, err := m.ListTrash()
	if err != nil || len(listed) != 1 {
		t.Fatalf("trash = %+v %v", listed, err)
	}
	saved, err := st.GetProject("old-one")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MarkDeleted("old-one", saved.TrashPath, time.Now().Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := m.PurgeExpiredTrash(time.Now()); err != nil {
		t.Fatal(err)
	}
	listed, err = m.ListTrash()
	if err != nil || len(listed) != 0 {
		t.Fatalf("expected an empty trash, got %+v %v", listed, err)
	}
	if _, err := os.Stat(saved.TrashPath); !os.IsNotExist(err) {
		t.Fatal("expired folder was kept")
	}
}
