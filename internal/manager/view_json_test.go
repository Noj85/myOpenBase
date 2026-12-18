package manager

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestUnsetBackupTimeIsOmitted(t *testing.T) {
	raw, err := json.Marshal(View{
		Slug:      "proof",
		CreatedAt: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "lastBackupAt") {
		t.Fatalf("unset backup time should be omitted: %s", raw)
	}
}
