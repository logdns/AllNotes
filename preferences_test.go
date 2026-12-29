package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func desktopTest(t *testing.T, dir string, login bool) *nsgotest.App {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("headless window requests only")
	}
	return nsgotest.StartApp(t, func(root *c.Scope) { root.SetMainView(func(cx *c.Scope) c.Node { return openApp(cx, dir) }) }, nsgotest.Size(1260, 800), nsgotest.Environment(c.Environment{OS: c.OSWindows, Idiom: c.IdiomDesktop, LaunchedAtLogin: login}))
}
func minRequests(app *nsgotest.App) int {
	n := 0
	for _, r := range app.Window {
		if r.Action == nsgotest.WindowMinimize {
			n++
		}
	}
	return n
}
func TestLoginWindowPreferences(t *testing.T) {
	dir := t.TempDir()
	t.Run("set", func(t *testing.T) {
		app := desktopTest(t, dir, false)
		app.Press("id:设置")
		if app.LaunchAtLogin || minimizedOnLogin(dir) {
			t.Fatal("opt in only")
		}
		app.Press("id:开机自动启动")
		if !app.LaunchAtLogin {
			t.Fatal("no OS registration")
		}
		app.Press("id:自动启动时最小化")
		if !minimizedOnLogin(dir) {
			t.Fatal("preference missing")
		}
		app.Press("id:最小化窗口")
		if minRequests(app) != 1 {
			t.Fatal("no minimize command")
		}
		app.Press("id:开机自动启动")
		if app.LaunchAtLogin {
			t.Fatal("OS registration remained")
		}
		app.RefuseLaunchAtLogin = true
		app.Press("id:开机自动启动")
		if app.LaunchAtLogin || len(app.Alerts()) == 0 {
			t.Fatal("did not surface OS refusal")
		}
	})
	t.Run("ordinary", func(t *testing.T) {
		app := desktopTest(t, dir, false)
		if minRequests(app) != 0 {
			t.Fatal("ordinary startup minimized")
		}
		app.Key("ctrl+m")
		if minRequests(app) != 1 {
			t.Fatal("shortcut missing")
		}
	})
	t.Run("login", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "startup.json"), []byte("true"), 0600); err != nil {
			t.Fatal(err)
		}
		app := desktopTest(t, dir, true)
		app.Advance(time.Second)
		app.Press("id:隐私演示")
		app.Press("id:退出演示")
		if minRequests(app) != 1 {
			t.Fatalf("expected one minimize: %v", app.Window)
		}
	})
}
func TestNoMobileLoginSettings(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("simulated OS")
	}
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(390, 844), nsgotest.Environment(c.Environment{OS: c.OSAndroid, Idiom: c.IdiomPhone}))
	app.Press("id:文件夹")
	app.Press("id:设置")
	app.Find("id:检查更新")
	if len(app.Query("id:开机自动启动"))+len(app.Query("id:最小化窗口"))+len(app.Query("id:关闭窗口后继续运行"))+len(app.Query("id:退出 AllNotes")) != 0 {
		t.Fatal("desktop controls on phone")
	}
}

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestUpdatePanel(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("simulated update server")
	}
	const payload = "test package"
	dir := t.TempDir()
	out := filepath.Join(dir, "package.zip")
	var panel *updatePanel
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node {
		panel = newUpdatePanel(cx)
		panel.current = "0.2.1"
		panel.platform = "windows/amd64"
		a := &app{cx: cx, dir: dir, updates: panel, screen: c.NewSignal(cx, "settings"), status: c.NewSignal(cx, local)}
		return a.settings(cx, palette(cx))
	}, nsgotest.Size(1260, 800), nsgotest.Environment(c.Environment{OS: c.OSWindows, Idiom: c.IdiomDesktop}))
	panel.client.Transport = updateTransport(func(req *http.Request) (*http.Response, error) {
		body := payload
		if strings.HasSuffix(req.URL.Path, "/SHA256SUMS") {
			body = fmt.Sprintf("%x  allnotes-0.3.0-windows-x64-portable.zip\n", sha256.Sum256([]byte(payload)))
		}
		return &http.Response{Body: io.NopCloser(strings.NewReader(body)), StatusCode: 200, ContentLength: int64(len(body))}, nil
	})
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("id:检查更新")
	app.WaitUntil(3*time.Second, func() bool { return len(app.Query("id:下载更新 · 免安装版")) == 1 })
	app.Press("id:下载更新 · 免安装版")
	app.WaitUntil(3*time.Second, func() bool { b, _ := os.ReadFile(out); return string(b) == payload })
	panel.current = "0.3.0"
	app.Press("id:检查更新")
	app.WaitUntil(3*time.Second, func() bool { return strings.Contains(strings.Join(app.Texts(), ""), "已是最新版本") })
	if len(app.Query("id:下载更新 · 免安装版")) != 0 {
		t.Fatal("stale offer")
	}
	panel.client.Transport = updateTransport(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	app.Press("id:检查更新")
	app.Press("id:取消")
	app.WaitUntil(3*time.Second, func() bool { return strings.Contains(strings.Join(app.Texts(), ""), "已取消") })
}
