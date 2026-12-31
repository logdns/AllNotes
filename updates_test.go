package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func testUpdater(t *testing.T, platform c.OS, managed c.UpdaterManaged) (*nsgotest.App, *app) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("simulated update service")
	}
	var a *app
	dir := t.TempDir()
	host := nsgotest.Start(t, func(cx *c.Scope) c.Node {
		a = &app{cx: cx, dir: dir, updates: newUpdatePanel(cx), screen: c.NewSignal(cx, "settings"), status: c.NewSignal(cx, local), saveError: c.NewSignal(cx, "")}
		a.updates.current = "0.6.0"
		a.updates.ready = a.readyForUpdate
		if cx.Env().Desktop() {
			cx.OnQuitRequest(a.confirmQuit)
		}
		return a.settings(cx)
	}, nsgotest.Size(1024, 800), nsgotest.Environment(c.Environment{OS: platform, Idiom: c.IdiomDesktop}), nsgotest.UpdaterState(c.UpdaterState{Managed: managed, ReadsManifest: true}))
	host.Update = func(bool) c.UpdateCheck {
		return c.UpdateCheck{Current: "0.6.0", Version: "0.7.0", Managed: managed, Size: 123, Download: "https://github.com/logdns/AllNotes/releases/download/v0.7.0/test.exe"}
	}
	host.DownloadUpdate = func(_ context.Context, _ c.UpdateCheck, report func(int64, int64)) error {
		report(123, 123)
		return nil
	}
	host.SaveFile = func(nsgotest.FileSave) string { t.Fatal("unexpected save dialog"); return "" }
	if len(host.UpdateChecks) != 0 {
		t.Fatal("unexpected background check")
	}
	return host, a
}

func TestUpdatePanel(t *testing.T) {
	for _, platform := range []c.OS{c.OSWindows, c.OSLinux, c.OSMacOS, c.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			h, a := testUpdater(t, platform, c.UpdaterSelf)
			h.Press("id:检查更新")
			if len(h.Installs) != 0 || len(h.UpdateChecks) != 1 || h.UpdateChecks[0] {
				t.Fatal("check must not install")
			}
			h.Press("id:安装更新")
			h.WaitUntil(3*time.Second, func() bool { return !a.updates.busy.GetUntracked() })
			if len(h.Installs) != 1 {
				t.Fatal(h.Texts())
			}
			if platform == c.OSAndroid {
				if h.Restarts != 0 || !strings.Contains(a.updates.statusText(), "系统安装") {
					t.Fatal("Android must ask for confirmation")
				}
			} else if h.Restarts != 1 || len(h.Alerts()) != 0 {
				t.Fatalf("restart=%d, alerts=%v", h.Restarts, h.Alerts())
			}
		})
	}
}

func TestUpdateRefusals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sys     c.OS
		managed c.UpdaterManaged
		answer  c.UpdateCheck
	}{
		{"ios", c.OSIOS, c.UpdaterSelf, c.UpdateCheck{Version: "1.0.0"}},
		{"managed", c.OSWindows, c.UpdaterStore, c.UpdateCheck{Version: "1.0.0"}},
		{"readonly", c.OSMacOS, c.UpdaterPage, c.UpdateCheck{Version: "1.0.0", Download: "https://example.invalid/", Size: 123}},
		{"latest", c.OSLinux, c.UpdaterSelf, c.UpdateCheck{}},
		{"older", c.OSLinux, c.UpdaterSelf, c.UpdateCheck{Version: "0.5.0", Download: "https://example.invalid/", Size: 123}},
		{"preview", c.OSLinux, c.UpdaterSelf, c.UpdateCheck{Version: "0.9.0-beta", Download: "https://example.invalid/", Size: 123}},
		{"invalid", c.OSWindows, c.UpdaterSelf, c.UpdateCheck{Err: errors.New("signature invalid")}},
		{"too large", c.OSWindows, c.UpdaterSelf, c.UpdateCheck{Version: "1.0.0", Download: "https://example.invalid/", Size: 65 << 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, a := testUpdater(t, tc.sys, tc.managed)
			h.Update = func(bool) c.UpdateCheck { return tc.answer }
			h.Press("id:检查更新")
			if a.updates.busy.GetUntracked() || len(h.Query("id:安装更新")) != 0 || len(h.Installs) != 0 {
				t.Fatal(h.Texts())
			}
		})
	}
}

func TestUpdateInterrupted(t *testing.T) {
	for _, reason := range []string{"cancel", "sync", "unsaved", "draft", "integrity", "installer", "left"} {
		t.Run(reason, func(t *testing.T) {
			h, a := testUpdater(t, c.OSWindows, c.UpdaterSelf)
			done := make(chan struct{})
			h.DownloadUpdate = func(ctx context.Context, _ c.UpdateCheck, progress func(int64, int64)) error {
				progress(42, 100)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-done:
				}
				if reason == "integrity" {
					return errors.New("bad checksum")
				}
				return nil
			}
			h.Press("id:检查更新")
			h.Press("id:安装更新")
			h.WaitUntil(3*time.Second, func() bool { return strings.Contains(a.updates.statusText(), "42%") })
			switch reason {
			case "cancel":
				h.Press("id:取消")
			case "sync":
				a.busy = true
			case "unsaved":
				a.saveError.Set("disk full")
			case "draft":
				h.Press("id:存储与同步")
				h.Press("id:同步方式")
				h.Press("id:WebDAV")
				h.Press("id:通用")
				if !a.updates.dirty() {
					t.Fatal("sync draft not detected")
				}
			case "left":
				a.screen.Set("list")
			case "installer":
				h.InstallPackage = func(string) error {
					if !a.installingUpdate() {
						t.Error("not guarded")
					}
					return errors.New("denied")
				}
			}
			close(done)
			h.WaitUntil(3*time.Second, func() bool { return !a.updates.busy.GetUntracked() })
			if a.installingUpdate() || h.Restarts != 0 || h.Quits != 0 {
				t.Fatal("unexpected restart")
			}
			if reason == "installer" {
				if len(h.Installs) != 1 || !strings.Contains(a.updates.statusText(), "安装未完成") {
					t.Fatal(h.Texts())
				}
			} else if len(h.Installs) != 0 {
				t.Fatal("unexpected install")
			}
			if reason == "cancel" && !strings.Contains(a.updates.statusText(), "已取消") {
				t.Fatal(h.Texts())
			}
		})
	}
}
