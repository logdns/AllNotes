package main

import (
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestWorkspace(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800), nsgotest.WallTime(time.Now()))
	app.Advance(time.Second)
	app.Screenshot("desktop")
	app.Press("id:新建备忘录")
	app.Type("id:title", "离线记录")
	app.Press("id:置顶")
	s, _, err := book.Open(dir, seed)
	if err != nil {
		t.Fatal(err)
	}
	n := s.Notes[len(s.Notes)-1]
	if n.Title != "离线记录" || !n.Pinned {
		t.Fatalf("本地保存失败：%q", n.Title)
	}
	app.Press("id:移到最近删除")
	app.Press("id:最近删除")
	app.Press("id:恢复备忘录")
	app.Type("id:search", "离线记录")
	if app.Find("id:离线记录") == nil {
		t.Fatal("未找到恢复的备忘录")
	}
}
func TestDesktopViews(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.StartApp(t, func(root *c.Scope) { root.SetMainView(func(cx *c.Scope) c.Node { return openApp(cx, dir) }) },
		nsgotest.Size(1260, 800), nsgotest.PendingAlerts())
	app.Press("id:阅读模式")
	app.Screenshot("reading")
	app.Press("id:退出阅读")
	app.Press("id:切换外观")
	app.Answer(2)
	app.Advance(time.Second)
	app.Screenshot("dark")
	app.Press("id:切换外观")
	app.Answer(0)
	app.Type("id:search", "工作")
	app.Press("id:本周工作清单")
	app.Screenshot("search")
	// The host may constrain the window below the three-column breakpoint.
	if len(app.Query("id:设置")) == 0 {
		app.Press("id:文件夹")
	}
	app.Press("id:设置")
	app.Find("id:检查更新")
	app.Screenshot("preferences")
	app.Press("id:关于")
	app.Find("id:下载与安装")
	app.Find("id:Buy Me a Coffee")
	app.Press("id:存储与同步")
	app.Screenshot("storage")
}

func TestCompact(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(390, 844), nsgotest.WallTime(time.Date(2027, 1, 3, 11, 0, 0, 0, time.Local)))
	app.Screenshot("list")
	app.Press("id:京都秋日旅行计划")
	app.Advance(time.Second)
	app.Screenshot("note")
	app.Press("id:添加提醒")
	app.Press("id:明早 9 点")
	app.Screenshot("reminder")
	app.Press("id:repeat")
	app.Press("id:每周")
	app.Press("id:hour")
	app.Press("id:hour-10")
	app.Press("id:周三")
	app.Press("id:周五")
	app.Advance(350 * time.Millisecond)
	app.Screenshot("weekly")
	app.Press("id:repeat")
	app.Press("id:每月")
	app.Find("id:month-day")
	app.Advance(350 * time.Millisecond)
	app.Screenshot("monthly")
	app.Press("id:返回笔记")
	app.Press("id:返回列表")
	app.Press("id:文件夹")
	app.Press("id:设置")
	app.Press("id:存储与同步")
	app.Press("id:同步方式")
	app.Press("id:WebDAV")
	app.Screenshot("settings")
}
