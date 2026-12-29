package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDemoIsolation(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800))
	app.Press("id:新建备忘录")
	app.Type("id:title", "个人草稿")
	app.Type("role:textbox 正文", "第一版")
	app.Press("id:隐私演示")
	if len(app.Query("id:个人草稿")) != 0 {
		t.Fatal("真实笔记在演示中可见")
	}
	app.Press("id:新建备忘录")
	app.Type("id:title", "临时演示")
	app.Press("id:退出演示")
	if len(app.Query("id:个人草稿")) != 1 {
		t.Fatal("未恢复真实笔记")
	}
	data, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil || strings.Contains(string(data), "临时演示") || !strings.Contains(string(data), "第一版") {
		t.Error("演示内容泄漏或本地正文未保存")
	}
}
func TestAutoSync(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("virtual clock")
	}
	dir, remote := t.TempDir(), t.TempDir()
	if err := book.Save(filepath.Join(dir, "sync.json"), config{Provider: directory, Path: remote}); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800))
	_, device, err := book.Open(dir, seed)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(remote, "allnotes-"+device+".json")
	app.WaitUntil(3*time.Second, func() bool {
		for _, v := range app.Texts() {
			if strings.Contains(v, "已同步") {
				return true
			}
		}
		return false
	})
	app.Press("id:新建备忘录")
	app.Type("id:title", "本机草稿")
	app.Advance(2 * time.Second)
	if b, err := os.ReadFile(path); err != nil || strings.Contains(string(b), "本机草稿") {
		t.Fatal("提前上传")
	}
	app.Advance(2 * time.Second)
	app.WaitUntil(3*time.Second, func() bool { b, _ := os.ReadFile(path); return strings.Contains(string(b), "本机草稿") })
}
