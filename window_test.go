package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func windowTest(t *testing.T, dir string, platform c.OS) *nsgotest.App {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("simulated desktop events")
	}
	return nsgotest.StartApp(t, func(root *c.Scope) {
		root.SetMainView(func(cx *c.Scope) c.Node { return openApp(cx, dir) })
	}, nsgotest.Size(1260, 800), nsgotest.Environment(c.Environment{OS: platform, Idiom: c.IdiomDesktop}), nsgotest.PendingAlerts())
}

func lastWindowCommand(t *testing.T, app *nsgotest.App, want nsgotest.WindowAction) {
	t.Helper()
	app.Settle()
	if n := len(app.Window); n == 0 || app.Window[n-1].Action != want {
		t.Fatalf("expected %s, commands: %v", want, app.Window)
	}
}

func TestMacWindowRestore(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("AppKit window lifecycle")
	}
	dir := t.TempDir()
	app := nsgotest.StartApp(t, func(root *c.Scope) {
		root.SetMainView(func(cx *c.Scope) c.Node {
			win := cx.CurrentWindow()
			return c.VStack(c.Style{FlexGrow: 1}, c.Text{ContentFunc: func() string {
				if !win.Visible() {
					return "hidden"
				}
				if cx.Env().Minimized() {
					return "minimized"
				}
				return "active"
			}}, openApp(cx, dir))
		})
	}, nsgotest.Size(1260, 800))
	wait := func(state string) {
		t.Helper()
		app.WaitUntil(5*time.Second, func() bool { return strings.Contains(strings.Join(app.Texts(), ""), state) })
	}
	app.Press("id:设置")
	app.Press("id:最小化窗口")
	wait("minimized")
	app.OpenLinks("allnotes://search")
	wait("active")
	app.Key("meta+w")
	wait("hidden")
	app.OpenLinks("allnotes://search")
	wait("active")
	app.Find("id:search")
}

func TestLoginLinkRestoresWindow(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("simulated login")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "startup.json"), []byte("true"), 0600); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.StartApp(t, func(root *c.Scope) {
		root.SetMainView(func(cx *c.Scope) c.Node { return openApp(cx, dir) })
	}, nsgotest.Size(1260, 800), nsgotest.Environment(c.Environment{OS: c.OSWindows, Idiom: c.IdiomDesktop, LaunchedAtLogin: true}),
		nsgotest.LaunchedWith(nsgotest.Launch{Links: []string{"allnotes://search"}}))
	app.Advance(time.Second)
	lastWindowCommand(t, app, nsgotest.WindowOrderFront)
}

func TestDesktopCloseDefaults(t *testing.T) {
	for _, platform := range []c.OS{c.OSWindows, c.OSLinux} {
		app := windowTest(t, t.TempDir(), platform)
		if len(app.Trays()) != 0 || !app.CloseWindow() || app.Quits != 1 {
			t.Fatalf("%v: expected normal exit without tray, quits=%d", platform, app.Quits)
		}
	}
	dir := t.TempDir()
	app := windowTest(t, dir, c.OSMacOS)
	app.Press("id:新建备忘录")
	app.Type("id:title", "仍在编辑")
	app.Key("meta+m")
	lastWindowCommand(t, app, nsgotest.WindowMinimize)
	app.Launch(nsgotest.Launch{})
	lastWindowCommand(t, app, nsgotest.WindowOrderFront)
	if app.CloseWindow() || len(app.Trays()) != 0 || app.Quits != 0 {
		t.Fatal("macOS close must keep the Dock app alive without adding a tray")
	}
	lastWindowCommand(t, app, nsgotest.WindowHide)
	app.Launch(nsgotest.Launch{})
	lastWindowCommand(t, app, nsgotest.WindowOrderFront)
	app.Find("id:仍在编辑")
	app.Press("id:设置")
	app.Press("id:关闭窗口后继续运行")
	if !app.CloseWindow() || app.Quits != 1 {
		t.Fatal("macOS exit on close was ignored")
	}
	if !windowTest(t, dir, c.OSMacOS).CloseWindow() {
		t.Fatal("close preference not persisted")
	}
}

func TestDesktopTrayLifecycle(t *testing.T) {
	for _, platform := range []c.OS{c.OSWindows, c.OSLinux} {
		dir := t.TempDir()
		app := windowTest(t, dir, platform)
		app.Press("id:设置")
		app.Press("id:关闭窗口后继续运行")
		app.Press("id:返回")
		app.Press("id:隐私演示")
		if len(app.Trays()) != 1 || app.CloseWindow() || app.Quits != 0 {
			t.Fatalf("%v: expected a single persistent tray", platform)
		}
		lastWindowCommand(t, app, nsgotest.WindowHide)
		app.ClickTrayIndex(0, c.MouseButtonLeft)
		lastWindowCommand(t, app, nsgotest.WindowOrderFront)
		app.Find("id:退出演示")
		app.Press("id:退出演示")
		app.Press("id:更多操作")
		app.Answer(4)
		// The headless host records CloseWindow but does not deliver the native event.
		lastWindowCommand(t, app, nsgotest.WindowClose)
		app.CloseWindow()
		lastWindowCommand(t, app, nsgotest.WindowHide)
		app.SetTrayVisible("index:0", false)
		lastWindowCommand(t, app, nsgotest.WindowMinimize)
		if app.Window[len(app.Window)-2].Action != nsgotest.WindowShow {
			t.Fatal("lost tray left window hidden")
		}
		app.Launch(nsgotest.Launch{})
		if app.CloseWindow() || minRequests(app) != 2 {
			t.Fatal("no tray fallback")
		}
		app.SetTrayVisible("index:0", true)
		app.Launch(nsgotest.Launch{})
		app.Key("ctrl+w")
		lastWindowCommand(t, app, nsgotest.WindowClose)
		app.CloseWindow()
		lastWindowCommand(t, app, nsgotest.WindowHide)
		app.Launch(nsgotest.Launch{Links: []string{"allnotes://search"}})
		lastWindowCommand(t, app, nsgotest.WindowOrderFront)
		app.Press("id:设置")
		app.Press("id:关闭窗口后继续运行")
		if len(app.Trays()) != 0 {
			t.Fatal("stale tray after switching off")
		}
		app.Press("id:关闭窗口后继续运行")
		app.CloseWindow()
		app.ClickTrayIndex(0, c.MouseButtonRight)
		app.ChoosePopup("退出 AllNotes")
		if app.Quits != 1 {
			t.Fatal("explicit tray quit was swallowed")
		}
	}
}

func TestQuitWithFailedSave(t *testing.T) {
	dir := t.TempDir()
	app := windowTest(t, dir, c.OSLinux)
	path := filepath.Join(dir, "library.json")
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	app.Press("id:新建备忘录")
	app.Type("id:title", "待重试")
	if app.CloseWindow() || len(app.Alerts()) != 1 {
		t.Fatal("missing data loss prompt")
	}
	app.Answer(0)
	if app.Quits != 0 {
		t.Fatal("cancel quit ignored")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	app.Key("ctrl+q")
	app.Settle()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "待重试") || app.Quits != 1 {
		t.Fatalf("save before quit: %v quits=%d", err, app.Quits)
	}
}

func TestQuitDuringUpdate(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless only")
	}
	for _, forced := range []bool{false, true} {
		app := nsgotest.StartApp(t, func(root *c.Scope) {
			root.SetMainView(func(cx *c.Scope) c.Node {
				a := &app{cx: cx, updates: newUpdatePanel(cx), saveError: c.NewSignal(cx, "")}
				a.updates.start("下载中", "")
				cx.OnQuitRequest(a.confirmQuit)
				return c.Text{Content: "test"}
			})
		}, nsgotest.Environment(c.Environment{OS: c.OSWindows, Idiom: c.IdiomDesktop}), nsgotest.PendingAlerts())
		app.RequestQuit(forced)
		if !forced {
			if app.Quits != 0 || len(app.Alerts()) != 1 {
				t.Fatal("busy quit not deferred")
			}
			app.Answer(1)
			app.Advance(time.Millisecond)
		} else if len(app.Alerts()) != 0 {
			t.Fatal("blocked shutdown")
		}
		if app.Quits != 1 {
			t.Fatal("quit did not finish")
		}
	}
}
