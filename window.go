package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// One owner for the main window, even while switching demo workspaces.
type desktopWindow struct {
	cx           *c.Scope
	win          *desktop.Window
	mac          bool
	path         string
	keep         *c.Signal[bool]
	tray         *desktop.Tray
	loginPending bool
}

func initWindow(cx *c.Scope, dir string) *desktopWindow {
	if !cx.Env().Desktop() {
		return nil
	}
	w := &desktopWindow{cx: cx, win: desktop.CurrentWindow(cx), mac: cx.Env().OS() == c.OSMacOS, path: filepath.Join(dir, "background.json")}
	keep := w.mac
	if data, err := os.ReadFile(w.path); err == nil {
		_ = json.Unmarshal(data, &keep)
	}
	w.keep = c.NewSignal(cx, keep)
	keys := c.KeyOptions{When: c.KeyAlways}
	cx.OnKeyWith("mod+m", keys, cx.MinimizeWindow)
	cx.OnKeyWith("mod+w", keys, cx.CloseWindow)
	cx.OnKeyWith("mod+q", keys, cx.RequestQuit)
	desktop.OnReopen(cx, w.restore)
	w.win.OnClosing(cx, func(close *desktop.WindowClosing) {
		if close.Canceled() || !w.keep.GetUntracked() {
			return // Normal close goes through OnQuitRequest.
		}
		close.Cancel()
		if w.mac || w.tray.Visible() {
			w.win.Hide()
		} else {
			cx.MinimizeWindow()
		}
	})
	w.updateTray(keep)
	if !w.mac {
		// Explorer can restart and Linux desktops can lose their tray host.
		// Never leave an invisible window with no accessible restore action.
		cx.Effect(func() {
			if w.keep.Get() && !w.tray.Visible() && w.win != nil && !w.win.Visible() {
				w.win.Show()
				cx.MinimizeWindow()
			}
		})
	}
	if desktop.LaunchedAtLogin(cx) && minimizedOnLogin(dir) {
		w.loginPending = true
		cx.Post(func() {
			if w.loginPending {
				w.loginPending = false
				cx.MinimizeWindow()
			}
		})
	}
	return w
}

func (w *desktopWindow) restore() {
	w.loginPending = false // A launch link takes precedence over login minimization.
	if w.win != nil {
		w.win.Focus()
	} else {
		w.cx.OrderFront()
	}
}

func (w *desktopWindow) setKeep(on bool) error {
	if err := book.Save(w.path, on); err != nil {
		return err
	}
	w.updateTray(on)
	w.keep.Set(on)
	return nil
}

func (w *desktopWindow) updateTray(on bool) {
	if w.mac { // The Dock already provides a persistent reopen and quit menu.
		return
	}
	if !on {
		w.tray.Remove()
		w.tray = nil
	} else if w.tray == nil {
		w.tray = desktop.NewTray(w.cx, desktop.TrayOptions{
			Icon: logo, Tooltip: "AllNotes", OnClick: w.restore,
			Menu: func() []desktop.MenuItem {
				return []desktop.MenuItem{
					{Label: tr(w.cx, "显示 AllNotes"), OnSelect: w.restore},
					{Separator: true},
					{Label: tr(w.cx, "退出 AllNotes"), OnSelect: w.cx.RequestQuit},
				}
			},
		})
	}
}

func (w *desktopWindow) hint() string {
	switch {
	case !w.keep.Get():
		return tr(w.cx, "关闭窗口会退出 AllNotes。要继续运行，请使用最小化。")
	case w.mac:
		return tr(w.cx, "关窗后点 Dock 图标恢复。按 ⌘Q 退出 AllNotes。")
	case w.tray.Visible():
		return tr(w.cx, "关窗后点托盘图标恢复，右键可退出。按 Ctrl+Q 也可退出。")
	default:
		return tr(w.cx, "系统托盘不可用，关闭窗口将改为最小化。按 Ctrl+Q 退出。")
	}
}

func (a *app) confirmQuit(q *desktop.QuitRequest) {
	// Local edits are saved synchronously. Retry a failed write before asking
	// about discarding changes, including on a non-cancelable system shutdown.
	unsaved := a.saveError.GetUntracked() != "" && !a.persist()
	if q.Forced() {
		return
	}
	if a.installingUpdate() || a.scheduling {
		q.Cancel() // Do not interrupt an install or a partially scheduled series.
		return
	}
	var message string
	switch {
	case unsaved:
		message = a.tr("本机保存仍然失败。退出会丢失尚未保存的修改。")
	case a.busy || a.updates.busy.GetUntracked():
		message = a.tr("同步或更新正在进行，退出会中断当前任务。")
	default:
		return
	}
	answer := q.Defer()
	a.restoreWindow()
	a.cx.ShowAlert(c.AlertConfig{Title: a.tr("退出 AllNotes？"), Message: message, Cancelable: true,
		Actions: []c.AlertAction{{Label: a.tr("取消"), Role: c.AlertCancel}, {Label: a.tr("仍然退出"), Role: c.AlertDestructive}}}, func(i int) {
		// Sync can finish (and fail to save) while the prompt is open.
		answer(i == 1 && (unsaved || a.saveError.GetUntracked() == ""))
	})
}
