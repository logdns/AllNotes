package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func savedNotes(t *testing.T, dir string) book.Snapshot {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := book.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSelectionViews(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800), nsgotest.PendingAlerts())
	app.Press("id:选择备忘录")
	app.Press("id:京都秋日旅行计划")
	app.Press("id:周末采购清单")
	app.Find("text:已选 2 项")
	app.Screenshot("selection")
	app.Press("id:批量删除")
	app.Answer(0)
	app.Find("text:已选 2 项")
	app.Press("id:批量删除")
	app.Answer(1)
	app.Press("id:最近删除")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Find("text:已选 2 项")
	app.Screenshot("trash-selection")
	app.Press("id:批量恢复")
	app.Press("id:全部备忘录")
	app.Find("id:京都秋日旅行计划")
	for _, n := range savedNotes(t, dir).Notes {
		if n.Deleted {
			t.Fatal("batch restore failed")
		}
	}
}

func TestCompactSelection(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(390, 844))
	app.Press("id:选择备忘录")
	app.Press("id:本周工作清单")
	app.Press("id:周末采购清单")
	app.Find("text:已选 2 项")
	app.Find("id:批量删除")
	app.Screenshot("compact-selection")
	app.Press("id:批量置顶")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Find("text:已选 9 项")
	app.Press("id:取消全选")
	app.Find("text:已选 0 项")
	app.Press("id:取消选择")
	app.Press("id:周末采购清单")
	app.Find("id:取消置顶")
}

func TestSelectionScopeAndPurge(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir, nsgotest.PendingAlerts())
	app.Press("id:生活")
	app.Press("id:选择备忘录")
	app.Key("ctrl+a")
	app.Find("text:已选 3 项")
	app.Press("id:工作")
	app.Find("id:选择备忘录")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Find("text:已选 2 项")
	app.Type("id:search", "原型")
	app.Find("id:选择备忘录")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Find("text:已选 1 项")
	app.Press("id:批量删除")
	app.Answer(1)
	app.Press("id:最近删除")
	app.LongPress("id:本周工作清单")
	app.Find("text:已选 1 项")
	app.Press("id:批量永久删除")
	app.Answer(0)
	before := savedNotes(t, dir)
	if len(before.Notes) != 9 {
		t.Fatal("cancel purged notes")
	}
	app.Press("id:批量永久删除")
	app.Answer(1)
	after := savedNotes(t, dir)
	if len(after.Notes) != 8 {
		t.Fatal("purge count")
	}
	after.Merge(before)
	if _, ok := after.Get("本周工作清单"); ok {
		t.Fatal("old snapshot resurrected purged note")
	}
	for _, n := range after.Notes {
		if n.Deleted {
			t.Fatal("deleted a hidden note")
		}
	}
}

func TestSelectionKeyboardAndMove(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir, nsgotest.PendingAlerts())
	app.PressWith("id:周末采购清单", c.Modifiers{Shift: true})
	app.Find("text:已选 3 项")
	app.PressWith("id:本周工作清单", c.Modifiers{Control: true})
	app.Find("text:已选 2 项")
	app.Press("id:批量移动")
	app.Answer(4)
	s := savedNotes(t, dir)
	for _, name := range []string{"京都秋日旅行计划", "周末采购清单"} {
		if n, ok := s.Get(name); !ok || n.Folder != "阅读" {
			t.Fatal("move failed", name)
		}
	}
	if n, _ := s.Get("本周工作清单"); n.Folder != "工作" {
		t.Fatal("moved unselected row")
	}
	app.Press("id:已置顶")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Press("id:批量取消置顶")
	app.Find("text:暂无备忘录")
	app.Press("id:全部备忘录")
	app.Press("id:选择备忘录")
	app.Key("escape")
	app.Find("id:新建备忘录")
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Key("delete")
	app.Answer(0)
	app.Find("text:已选 9 项")
}

func TestSelectionInvalidation(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir, nsgotest.PendingAlerts())
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	app.Press("id:批量删除")
	app.OpenLinks("allnotes://search")
	app.Answer(1)
	for _, n := range savedNotes(t, dir).Notes {
		if n.Deleted {
			t.Fatal("acted on stale confirmation")
		}
	}
}

func TestSelectionAfterRemoteEdit(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("simulated merge")
	}
	var workspace *app
	var pending *noteSelection
	ui := nsgotest.Start(t, func(cx *c.Scope) c.Node {
		workspace = &app{cx: cx, library: seed(), device: "test", rev: c.NewSignal(cx, 0), query: c.NewSignal(cx, ""), folder: c.NewSignal(cx, "工作"), selection: c.NewSignal[*noteSelection](cx, nil)}
		return btn("merge", func() {
			workspace.selectVisible()
			pending = workspace.selection.GetUntracked()
			peer := workspace.library.Clone()
			n, _ := peer.Get("本周工作清单")
			n.Title = "远端修改"
			peer.Put("peer", n)
			workspace.library.Merge(peer)
			workspace.reconcileSelection()
			workspace.applySelection(pending, book.Trash, "")
		}, rowStyle(44, 0), label("merge", 15, c.ColorText, false))
	})
	ui.Press("id:merge")
	next := workspace.selection.GetUntracked()
	if len(pending.ids) != 2 || len(next.ids) != 1 {
		t.Fatal("stale selection not pruned")
	}
	for _, n := range workspace.library.Notes {
		if n.Deleted || n.Title == "远端修改" && next.has(n) {
			t.Fatal("stale action touched a new revision")
		}
	}
}

func TestBatchFailureAndReminders(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir, nsgotest.PendingAlerts())
	app.Press("id:添加提醒")
	app.Press("id:10 分钟后")
	app.Press("id:保存提醒")
	app.Advance(time.Second)
	app.Press("id:选择备忘录")
	app.Press("id:全选")
	path := filepath.Join(dir, "library.json")
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	app.Press("id:批量删除")
	app.Answer(1)
	app.Answer(0)
	app.Find("text:已选 9 项")
	if len(app.PendingNotifications) != 1 {
		t.Fatal("failed write changed reminders")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	app.Press("id:批量删除")
	app.Answer(1)
	if len(app.PendingNotifications) != 0 {
		t.Fatal("stale reminder")
	}
	for _, n := range savedNotes(t, dir).Notes {
		if !n.Deleted || n.Pinned {
			t.Fatal("batch delete failed")
		}
	}
}
