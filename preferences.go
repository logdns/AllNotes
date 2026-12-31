package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

//go:embed LICENSE
var license string

var appearances = [...]struct {
	mode        c.Appearance
	code, title string
}{
	{c.AppearanceSystem, "system", "跟随系统"},
	{c.AppearanceLight, "light", "浅色"},
	{c.AppearanceDark, "dark", "深色"},
}

func readAppearance(dir string) c.Appearance {
	if dir != "" {
		data, err := os.ReadFile(filepath.Join(dir, "appearance.json"))
		var code string
		if err == nil && json.Unmarshal(data, &code) == nil {
			for _, it := range appearances {
				if it.code == code {
					return it.mode
				}
			}
		}
	}
	return c.AppearanceSystem
}

func (a *app) setAppearance(mode c.Appearance) {
	for _, it := range appearances {
		if it.mode != mode {
			continue
		}
		if a.dir != "" {
			if err := book.Save(filepath.Join(a.dir, "appearance.json"), it.code); err != nil {
				a.alert(a.tr("无法保存窗口偏好。"))
				return
			}
		}
		a.cx.SetAppearance(mode)
		return
	}
}

func (a *app) appearanceRow(t theme) c.Node {
	var options []ui.Option[c.Appearance]
	for _, it := range appearances {
		options = append(options, ui.Option[c.Appearance]{Value: it.mode, Label: a.tr(it.title), TestID: "theme-" + it.code})
	}
	title := a.tr("外观")
	row := settingRow(t, title, l.SunMoon, ui.Select[c.Appearance]{Label: title, TestID: "appearance", Options: options, Value: a.cx.Env().Appearance, OnChange: a.setAppearance, Style: c.Style{Width: c.Pt(144)}})
	row.MinHeight = 56
	return row
}

func minimizedOnLogin(dir string) bool {
	b, _ := os.ReadFile(filepath.Join(dir, "startup.json"))
	return bytes.Equal(bytes.TrimSpace(b), []byte("true"))
}

func minimizeButton(cx *c.Scope, t theme) c.Node {
	if !cx.Env().Desktop() {
		return nil
	}
	return tool(tr(cx, "最小化窗口"), l.Minus, t.muted, cx.MinimizeWindow)
}

func (a *app) startupSettings(cx *c.Scope, t theme) c.Node {
	if !cx.Env().Desktop() {
		return nil
	}
	on := c.NewSignal(cx, false)
	pending := c.NewSignal(cx, true)
	mini := c.NewSignal(cx, minimizedOnLogin(a.dir))
	// Always ask the OS. Login items may be disabled by policy or in system settings.
	desktop.LaunchAtLogin(cx, func(actual bool) { on.Set(actual); pending.Set(false) })
	toggle := func(name string, checked, disabled func() bool, change func(bool)) c.Node {
		return ui.Switch{Label: name, TestID: name, Checked: checked, Disabled: disabled, OnChange: change}
	}
	var background c.Node
	if w := a.window; w != nil {
		row := settingRow(t, a.tr("关闭窗口后继续运行"), l.PanelTop, toggle(a.tr("关闭窗口后继续运行"), w.keep.Get, nil, func(want bool) {
			if err := w.setKeep(want); err != nil {
				a.alert(a.tr("无法保存关闭窗口偏好，原设置未更改。"))
			}
		}))
		row.DetailFunc = w.hint
		background = row
	}
	login := settingRow(t, a.tr("开机自动启动"), l.Power, toggle(a.tr("开机自动启动"), on.Get, pending.Get, func(want bool) {
		if pending.GetUntracked() {
			return
		}
		pending.Set(true)
		desktop.SetLaunchAtLogin(cx, want)
		desktop.LaunchAtLogin(cx, func(actual bool) {
			on.Set(actual)
			pending.Set(false)
			if want != actual {
				a.alert(a.tr("系统未应用更改。请先将应用安装到固定位置，并在系统的登录项或启动应用设置中检查权限。"))
			}
		})
	}))
	miniRow := settingRow(t, a.tr("自动启动时最小化"), l.Minus, toggle(a.tr("自动启动时最小化"), mini.Get, func() bool { return pending.Get() || !on.Get() }, func(want bool) {
		if pending.GetUntracked() || !on.GetUntracked() {
			return
		}
		if err := book.Save(filepath.Join(a.dir, "startup.json"), want); err != nil {
			a.alert(a.tr("无法保存窗口偏好。"))
			return
		}
		mini.Set(want)
	}))
	miniRow.Detail = a.tr("手动打开仍显示主窗口。")
	return settingsGroup(t, a.tr("启动与窗口"), login, miniRow, background)
}
