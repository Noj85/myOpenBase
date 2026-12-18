package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"myopenbase/internal/store"
)

func TestOneMessagePerEventPerHour(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(204)
	}))
	defer srv.Close()
	dir := t.TempDir()
	st, err := store.Open(dir + "/meta.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	settings := Settings{Webhook: srv.URL}
	now := time.Now().UTC()
	if err := Send(context.Background(), now, settings, "disk", "low", st.NoticeAllowed, st.MarkNotice); err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), now.Add(time.Minute), settings, "disk", "low", st.NoticeAllowed, st.MarkNotice); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("hits %d", hits)
	}
	if err := Send(context.Background(), now.Add(2*time.Hour), settings, "disk", "low", st.NoticeAllowed, st.MarkNotice); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Fatalf("hits after an hour %d", hits)
	}
}
