package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCalendarRules(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		r          reminder
		from, want string
	}{
		{reminder{Repeat: weekdays, Minute: 540}, "2026-12-25 09:00", "2026-12-28 09:00"},
		{reminder{Repeat: weekends, Minute: 540}, "2026-12-27 09:00", "2027-01-02 09:00"},
		{reminder{Repeat: weekly, Days: 1<<1 | 1<<5, Minute: 540}, "2026-12-28 09:00", "2027-01-01 09:00"},
		{reminder{Repeat: weekly, Days: 1, Minute: 545}, "2026-12-27 09:00", "2026-12-27 09:05"},
		{reminder{Repeat: monthly, Day: 31}, "2026-01-31 00:00", "2026-03-31 00:00"},
		{reminder{Repeat: monthly, Day: 29}, "2027-02-01 00:00", "2027-03-29 00:00"},
		{reminder{Repeat: monthly}, "2028-02-01 00:00", "2028-02-29 00:00"},
		{reminder{Repeat: monthly}, "2027-02-01 00:00", "2027-02-28 00:00"},
		{reminder{Repeat: daily, Minute: 150}, "2026-03-07 02:30", "2026-03-09 02:30"},
		{reminder{Repeat: monthly, Day: 8, Minute: 150}, "2026-03-01 02:30", "2026-04-08 02:30"},
		{reminder{Repeat: daily, Minute: 540}, "2026-10-31 09:00", "2026-11-01 09:00"},
	} {
		const format = "2006-01-02 15:04"
		from, err := time.ParseInLocation(format, tc.from, ny)
		if err != nil {
			t.Fatal(err)
		}
		if got := tc.r.next(from).Format(format); got != tc.want {
			t.Errorf("%+v after %s: %s want %s", tc.r, tc.from, got, tc.want)
		}
	}
	r := reminder{Repeat: daily, Minute: 540}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, loc := range []*time.Location{ny, time.UTC, time.FixedZone("east", 8*3600)} {
		if got := r.next(now.In(loc)); got.Location() != loc || got.Hour() != 9 || !got.After(now) {
			t.Fatal(got)
		}
	}
}
func TestReminderFormat(t *testing.T) {
	const legacy = `"2026-12-31T23:00:00+08:00"`
	var r reminder
	if err := json.Unmarshal([]byte(legacy), &r); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(r); string(b) != legacy {
		t.Fatal(string(b))
	}
	for _, bad := range []string{`null`, `{}`, `"broken"`, `{"repeat":"monthly","day":32,"minute":15}`, `{"repeat":"weekly","days":128,"minute":30}`, `{"repeat":"weekly","minute":0}`, `{"repeat":"daily","minute":1440}`, `{"repeat":"daily"}`, `{"repeat":"other","minute":30}`} {
		if json.Unmarshal([]byte(bad), &r) == nil {
			t.Error(bad)
		}
	}
}
func TestWeeklyReminder(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 4, 8, 30, 0, 0, time.Local)
	app := nativeTest(t, dir, nsgotest.WallTime(now))
	press := func(names ...string) {
		for _, s := range names {
			app.Press("id:" + s)
		}
	}
	press("添加提醒", "repeat", "每周", "周一", "保存提醒")
	if len(app.PendingNotifications) != 0 {
		t.Fatal("accepted empty week")
	}
	press("周一", "周三", "周五", "hour", "hour-10", "minute", "minute-1", "保存提醒")
	if len(app.PendingNotifications) != 3 {
		t.Fatalf("%+v", app.PendingNotifications)
	}
	for _, n := range app.PendingNotifications {
		if n.Repeat != c.NotificationWeekly || n.At.Hour() != 10 || n.At.Minute() != 1 || strings.Contains(n.ID+n.Body, "京都") {
			t.Fatal(n)
		}
	}
	n := app.PendingNotifications[0]
	press("本周工作清单")
	app.FastForward(2 * time.Hour)
	app.PressNotification(n.ID)
	press("编辑提醒", "repeat", "工作日（周一至周五）", "保存提醒")
	if len(app.PendingNotifications) != 5 {
		t.Fatal(app.PendingNotifications)
	}
	press("编辑提醒", "repeat", "周末", "保存提醒")
	if len(app.PendingNotifications) != 2 {
		t.Fatal(app.PendingNotifications)
	}
	press("编辑提醒", "repeat", "每天", "保存提醒")
	if len(app.PendingNotifications) != 1 || app.PendingNotifications[0].Repeat != c.NotificationDaily {
		t.Fatal(app.PendingNotifications)
	}
	press("编辑提醒", "repeat", "不重复", "明早 9 点", "保存提醒")
	if len(app.PendingNotifications) != 1 || app.PendingNotifications[0].Repeat != c.NotificationOnce {
		t.Fatal(app.PendingNotifications)
	}
	press("编辑提醒", "取消提醒")
	if len(app.PendingNotifications) != 0 {
		t.Fatal("orphan")
	}
}
func TestMonthlyWindow(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 2, 8, 30, 0, 0, time.Local)
	app := nativeTest(t, dir, nsgotest.WallTime(now))
	for _, s := range []string{"添加提醒", "repeat", "每月", "month-day", "month-last", "保存提醒"} {
		app.Press("id:" + s)
	}
	check := func(app *nsgotest.App, first time.Month) {
		t.Helper()
		if len(app.PendingNotifications) != monthWindow {
			t.Fatalf("window: %+v", app.PendingNotifications)
		}
		seen := map[time.Month]bool{}
		for _, n := range app.PendingNotifications {
			if n.Repeat != c.NotificationOnce || n.At.AddDate(0, 0, 1).Day() != 1 || n.At.Hour() != 9 {
				t.Fatal(n)
			}
			seen[n.At.Month()] = true
		}
		for i := range monthWindow {
			if !seen[first+time.Month(i)] {
				t.Fatal(seen)
			}
		}
	}
	check(app, time.January)
	app.FastForward(30 * 24 * time.Hour)
	check(app, time.February)
	reboot := nativeTest(t, dir, nsgotest.WallTime(now.AddDate(0, 3, 0)), func(app *nsgotest.App) { app.NotificationPermission = c.NotificationsGranted })
	reboot.Settle()
	check(reboot, time.April)
	reboot.Press("id:编辑提醒")
	reboot.Press("id:取消提醒")
	if len(reboot.PendingNotifications) > 0 {
		t.Fatal("orphan monthly slots")
	}
	app.Press("id:移到最近删除")
	if len(app.PendingNotifications) > 0 {
		t.Fatal("deleted with monthly reminders")
	}
}
func TestUnreadableRemindersPreserved(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "reminders.json")
	for _, data := range []string{"null", `{"k":{"repeat":"weekly","days":0,"minute":0}}`} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		app := nativeTest(t, dir)
		app.Press("id:添加提醒")
		app.Press("id:保存提醒")
		got, err := os.ReadFile(file)
		if err != nil || string(got) != data || len(app.PendingNotifications) != 0 {
			t.Fatal("damaged file overwritten")
		}
	}
}
func TestReminderWriteFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "reminders.json")
	old := reminder{Repeat: weekends, Minute: 540}
	if err := book.Save(file, map[string]reminder{"京都秋日旅行计划": old}); err != nil {
		t.Fatal(err)
	}
	app := nativeTest(t, dir, func(app *nsgotest.App) { app.NotificationPermission = c.NotificationsGranted })
	app.Settle()
	if err := os.Rename(file, file+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"编辑提醒", "repeat", "每月", "保存提醒"} {
		app.Press("id:" + s)
	}
	if len(app.PendingNotifications) != 2 {
		t.Fatal(app.PendingNotifications)
	}
	for _, n := range app.PendingNotifications {
		if n.Repeat != c.NotificationWeekly {
			t.Fatal(n)
		}
	}
}
