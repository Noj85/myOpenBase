package proxy

import "testing"

func TestProjectSlug(t *testing.T) {
	slug, ok := projectSlug("habits.localhost", "localhost")
	if !ok || slug != "habits" {
		t.Fatalf("%s %v", slug, ok)
	}
	if _, ok := projectSlug("studio.localhost", "localhost"); ok {
		t.Fatal("studio is not a project")
	}
	if _, ok := projectSlug("a.b.localhost", "localhost"); ok {
		t.Fatal("nested host")
	}
	if !isStudio("127.0.0.1", "studio.localhost") {
		t.Fatal("loopback should reach the studio")
	}
}
