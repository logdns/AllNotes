package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	"github.com/nsgo-dev/nsgo/base"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func nativeTest(t *testing.T, dir string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("test doubles only: never request notification permission or index real content in UI tests")
	}
	return nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, append(opts, nsgotest.Size(1260, 800), nsgotest.Environment(c.Environment{ScheduledNotifications: true}))...)
}
func TestReminderLifecycle(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir)
	app.Press("id:添加提醒")
	app.Press("id:10 分钟后")
	app.Press("id:保存提醒")
	if len(app.PendingNotifications) != 1 {
		t.Fatalf("pending %+v", app.PendingNotifications)
	}
	n := app.PendingNotifications[0]
	if strings.Contains(n.ID+n.Title+n.Body, "京都") {
		t.Fatal("title in notification")
	}
	app.Press("id:编辑提醒")
	app.Press("id:1 小时后")
	app.Press("id:保存提醒")
	if len(app.PendingNotifications) != 1 || !app.PendingNotifications[0].At.After(n.At) {
		t.Fatal("not replaced")
	}
	app.Press("id:本周工作清单")
	app.FastForward(time.Hour)
	app.PressNotification(n.ID)
	app.Press("id:编辑提醒")
	app.Press("id:取消提醒")
	app.Press("id:添加提醒")
	app.Press("id:保存提醒")
	app.Press("id:移到最近删除")
	if len(app.PendingNotifications) != 0 {
		t.Fatal("orphan alarm")
	}
	data, err := os.ReadFile(filepath.Join(dir, "reminders.json"))
	if err != nil || strings.TrimSpace(string(data)) != "{}" {
		t.Fatal("orphan on disk")
	}
}
func TestDenied(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir)
	app.NotificationAnswer = c.NotificationsDenied
	app.Press("id:添加提醒")
	app.Press("id:保存提醒")
	if len(app.PendingNotifications) > 0 {
		t.Error("permission denied")
	}
	if _, err := os.Stat(filepath.Join(dir, "reminders.json")); !os.IsNotExist(err) {
		t.Fatal("created a false reminder")
	}
}
func TestDeviceSearch(t *testing.T) {
	app := nativeTest(t, t.TempDir(), nsgotest.SearchIndex())
	if len(app.IndexedItems()) > 0 {
		t.Fatal("opted in by default")
	}
	app.Press("id:同步设置")
	app.Press("id:开启 Spotlight 标题搜索")
	app.WaitFor("text:已索引 9 个标题", 2*time.Second)
	for _, v := range app.IndexedItems() {
		if v.Subtitle != "" || len(v.Keywords) > 0 || strings.Contains(v.Link+v.ID, v.Title) {
			t.Fatal("extra metadata")
		}
	}
	app.OpenIndexedItem(systemID("京都秋日旅行计划"))
	app.Press("id:移到最近删除")
	app.Advance(time.Second)
	app.WaitUntil(time.Second, func() bool { return len(app.IndexedItems()) == 8 })
	app.Press("id:同步设置")
	app.Press("id:关闭并清除 Spotlight 索引")
	app.WaitFor("text:已清除系统索引", 2*time.Second)
	if len(app.IndexedItems()) != 0 {
		t.Fatal("index still populated")
	}
	app.OpenLinks("allnotes://search")
	app.Type("role:searchbox", "工作 原型")
	if len(app.Query("id:本周工作清单")) != 1 {
		t.Error("multi-field search")
	}
	app.OpenLinks("allnotes://reminders")
	if len(app.Query("id:本周工作清单")) > 0 {
		t.Error("did not apply reminder filter")
	}
}
func TestPickerTime(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 12, 31, 21, 45, 0, 0, loc)
	if got, ok := localTime(pickerDate(date), loc); !ok || !got.Equal(date) {
		t.Fatal(got)
	}
	if _, ok := localTime(base.DateValue{Start: time.Date(2026, 3, 8, 2, 30, 0, 0, time.UTC)}, loc); ok {
		t.Fatal("nonexistent time accepted")
	}
}
func TestRestorePendingOnly(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 1, 15, 30, 0, 0, time.UTC)
	if err := book.Save(filepath.Join(dir, "reminders.json"), map[string]time.Time{"本周工作清单": now.Add(time.Hour), "京都秋日旅行计划": now.Add(-time.Hour), "missing": now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	app := nativeTest(t, dir, nsgotest.WallTime(now), func(app *nsgotest.App) { app.NotificationPermission = c.NotificationsGranted })
	app.Settle()
	if len(app.PendingNotifications) != 1 || len(app.Notifications) != 0 {
		t.Fatalf("restored %+v", app.PendingNotifications)
	}
}
