package manager

import "testing"

func TestBackupIntervals(t *testing.T) {
	if intervalForCron("") != "off" {
		t.Fatal(intervalForCron(""))
	}
	if intervalForCron("0 2 * * *") != "daily" {
		t.Fatal("daily")
	}
	if intervalForCron("0 2 1,15 * *") != "two_weeks" {
		t.Fatal("two weeks")
	}
	if intervalForCron("0 2 1 1 *") != "yearly" {
		t.Fatal("yearly")
	}
	if intervalForCron("1 1 1 1 1") != "custom" {
		t.Fatal("custom")
	}
	item, ok := intervalByID("six_months")
	if !ok || item.Cron != "0 2 1 1,7 *" {
		t.Fatalf("%+v", item)
	}
	resolved, err := resolveBackupInterval(BackupSettings{Interval: "weekly", CronMaxKeep: 3})
	if err != nil || resolved.Cron != "0 2 * * 0" {
		t.Fatalf("%+v %v", resolved, err)
	}
}
