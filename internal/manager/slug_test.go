package manager

import "testing"

func TestSlug(t *testing.T) {
	if _, err := NormalizeSlug("Studio"); err == nil {
		t.Fatal("reserved")
	}
	if _, err := NormalizeSlug("-nope"); err == nil {
		t.Fatal("leading dash")
	}
	got, err := NormalizeSlug("Reading-List")
	if err != nil || got != "reading-list" {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := NormalizeVersion("0.40.6"); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeVersion("v1"); err == nil {
		t.Fatal("expected invalid version")
	}
	if env, err := NormalizeEnv(""); err != nil || env != "dev" {
		t.Fatal(env, err)
	}
}
