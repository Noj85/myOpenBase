package instance

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMin(t *testing.T) {
	if min(3, 1) != 1 || min(1, 4) != 1 {
		t.Fatal(min(3, 1))
	}
}

func TestCommandFindsRelativeBinary(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "projects", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "bin", "pocketbase")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	cmd, err := command(Spec{
		Binary: "bin/pocketbase", ProjectDir: "projects/demo", Port: 9, HookSecret: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestCrashLoopGivesUp(t *testing.T) {
	restartAfter = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { restartAfter = defaultRestartAfter })
	dir := t.TempDir()
	script := filepath.Join(dir, "pocketbase")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sup := NewSupervisor()
	gave := make(chan error, 1)
	err := sup.Start(Spec{
		Slug: "demo", Binary: script, Port: 1, ProjectDir: dir, AutoRestart: true,
		OnGiveUp: func(err error) { gave <- err },
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-gave:
	case <-time.After(5 * time.Second):
		t.Fatal("a crashing process was still being restarted")
	}
	time.Sleep(30 * time.Millisecond)
	info := sup.Info("demo")
	if info.Running {
		t.Fatal("process is still running after give up")
	}
	if !info.Problem {
		t.Fatal("expected the project to need attention")
	}
	if info.Restarts < 6 {
		t.Fatalf("restarts %d, want at least 6", info.Restarts)
	}
}

func TestCleanExitDoesNotRestart(t *testing.T) {
	restartAfter = func(int) time.Duration { return time.Hour }
	t.Cleanup(func() { restartAfter = defaultRestartAfter })
	dir := t.TempDir()
	script := filepath.Join(dir, "pocketbase")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sup := NewSupervisor()
	gave := make(chan error, 1)
	if err := sup.Start(Spec{
		Slug: "demo", Binary: script, Port: 1, ProjectDir: dir, AutoRestart: true,
		OnGiveUp: func(err error) { gave <- err },
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-gave:
		if err == nil {
			t.Fatal("missing error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a clean exit was treated as a crash")
	}
	if sup.Info("demo").Running {
		t.Fatal("process was restarted after a clean exit")
	}
}
