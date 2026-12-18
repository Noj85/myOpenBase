package auth

import (
	"testing"

	"myopenbase/internal/store"
)

func TestPasswordCheckAllowsTwo(t *testing.T) {
	release, err := acquirePasswordCheck()
	if err != nil {
		t.Fatal(err)
	}
	second, err := acquirePasswordCheck()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquirePasswordCheck(); err == nil {
		t.Fatal("a third password check should wait its turn")
	}
	release()
	second()
	third, err := acquirePasswordCheck()
	if err != nil {
		t.Fatal(err)
	}
	third()
}

func TestPasswordAndSetup(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/meta db/meta.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st, nil)
	status, err := svc.Status()
	if err != nil || !status.NeedsSetup {
		t.Fatalf("status %+v err %v", status, err)
	}
	token, err := svc.IssueSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Setup("nope", "a@b.co", "long-enough-password"); err == nil {
		t.Fatal("expected bad token")
	}
	session, err := svc.Setup(token, "Ada@Example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := svc.SessionOK(session)
	if err != nil || !ok {
		t.Fatalf("session ok=%v err=%v", ok, err)
	}
	if _, err := svc.Login("127.0.0.1", "ada@example.com", "wrong-password-1", ""); err == nil {
		t.Fatal("expected bad password")
	}
	got, err := svc.Login("127.0.0.1", "ada@example.com", "long-enough-password", "")
	if err != nil || got == "" {
		t.Fatal(err)
	}
}
