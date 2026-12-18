package manager

import (
	"testing"
	"time"
)

func TestBackupOverdueUsesTheScheduleWindow(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	created := now.Add(-48 * time.Hour)
	if !backupOverdue("0 2 * * *", time.Time{}, created, now) {
		t.Fatal("a daily schedule with no copy should be overdue after the window")
	}
	if backupOverdue("0 2 * * *", now.Add(-2*time.Hour), created, now) {
		t.Fatal("a copy from two hours ago is not overdue")
	}
	if backupOverdue("", time.Time{}, created, now) {
		t.Fatal("no schedule is not overdue")
	}
}
