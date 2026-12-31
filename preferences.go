package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"

	"os"
	"path/filepath"
	"runtime"

	"allnotes/internal/book"
	"allnotes/internal/update"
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

type updatePanel struct {
	cx                *c.Scope
	ctx               context.Context
	client            update.Client
	current, platform string
	busy              *c.Signal[bool]
	message           *c.Signal[updateMessage]
	progress          *c.Signal[int]
	packages          []update.Package
	cancel            context.CancelFunc
}

func newUpdatePanel(cx *c.Scope) *updatePanel {
	return &updatePanel{cx: cx, ctx: cx.Context(), current: c.App().Version, platform: runtime.GOOS + "/" + runtime.GOARCH,
		busy: c.NewSignal(cx, false), message: c.NewSignal(cx, updateMessage{key: "仅在点击时连接 GitHub，不发送笔记或同步配置。"}),
		progress: c.NewSignal(cx, -1)}
}

func (u *updatePanel) version() string {
	if u.current == "" {
		return tr(u.cx, "开发构建")
	}
	return "v" + u.current
}

func (u *updatePanel) view(t theme) c.Node {
	action := c.Dynamic(func(*c.Scope) c.Node {
		if u.busy.Get() {
			return ui.Button{Text: tr(u.cx, "取消"), TestID: "取消", Variant: ui.ButtonSecondary, OnPress: func() {
				if u.cancel != nil {
					u.cancel()
				}
			}}
		}
		return ui.Button{Text: tr(u.cx, "检查更新"), TestID: "检查更新", Variant: ui.ButtonSecondary, OnPress: u.check}
	})
	header := ui.FormRow{Title: "AllNotes", Detail: u.version(), TitleStyle: c.Style{FontSize: 18, FontWeight: c.FontWeightSemibold, LineHeight: 24},
		DetailStyle: c.Style{FontSize: 13, Color: t.muted}, MinHeight: 78, LeadingWidth: 48,
		Leading: c.Image{Source: c.ImageSource{Data: logo}, Style: c.Style{Width: c.Pt(48), Height: c.Pt(48)}}, Control: action}
	return settingsGroup(t, "", header, c.Dynamic(func(*c.Scope) c.Node {
		var rows []c.Node
		if u.busy.Get() {
			rows = append(rows, ui.Progress{Label: tr(u.cx, "更新进度"), Value: func() float32 { return float32(max(0, u.progress.Get())) }, Indeterminate: func() bool { return u.progress.Get() < 0 }})
		} else {
			for _, pkg := range u.packages {
				name := tr(u.cx, "下载更新 · ") + tr(u.cx, pkg.Label)
				rows = append(rows, ui.Button{Text: name, TestID: name, Variant: ui.ButtonTinted, Icon: l.Download, OnPress: func() { u.download(pkg) }})
			}
		}
		rows = append(rows, c.Text{ContentFunc: u.statusText, Style: c.Style{FontSize: 13, LineHeight: 19, Color: t.muted}})
		return c.VStack(c.Style{Gap: 8, Padding: c.Symmetric(10, 14)}, rows...)
	}))
}

// Use the workspace's context, not the button's transient Dynamic. Network
// work survives navigating back, but stops on disposal or explicit cancellation.
func (u *updatePanel) start(message, value string) context.Context {
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancel = cancel
	u.progress.Set(-1)
	u.message.Set(updateMessage{key: message, value: value})
	u.busy.Set(true)
	return ctx
}
func (u *updatePanel) finish(ctx context.Context, err error) bool {
	defer u.cancel()
	u.busy.Set(false)
	switch {
	case ctx.Err() != nil:
		u.message.Set(updateMessage{key: "已取消。"})
	case errors.Is(err, update.ErrIntegrity):
		u.message.Set(updateMessage{key: "校验失败，已丢弃下载内容。请重新检查更新。"})
	case err != nil:
		u.message.Set(updateMessage{key: "无法从 GitHub 获取更新，请检查网络后重试，或选择「下载与安装」。"})
	default:
		return true
	}
	return false
}
func (u *updatePanel) check() {
	if u.busy.GetUntracked() {
		return
	}
	u.packages = nil
	ctx := u.start("正在检查 GitHub 最新版本…", "")
	go func() {
		r, err := u.client.Check(ctx, u.platform)
		u.cx.Post(func() {
			if !u.finish(ctx, err) {
				return
			}
			switch {
			case u.current == "":
				u.message.Set(updateMessage{key: "最新发布：v%s。当前为开发构建，请到官网下载。", value: r.Version})
			case !r.NewerThan(u.current):
				u.message.Set(updateMessage{key: "已是最新版本，无需更新。"})
			case len(r.Packages) == 0:
				u.message.Set(updateMessage{key: "已发布 v%s，此设备暂无可直接安装的包。请查看官网。", value: r.Version})
			default:
				u.packages = r.Packages
				u.message.Set(updateMessage{key: "发现新版本 v%s。请选择安装包，升级前请先备份笔记。", value: r.Version})
			}
		})
	}()
}
func (u *updatePanel) download(pkg update.Package) {
	if u.busy.GetUntracked() {
		return
	}
	ctx := u.start("正在下载 %s", pkg.Name)
	go func() {
		data, err := u.client.Download(ctx, pkg, func(pct int) {
			u.cx.Post(func() {
				u.progress.Set(pct)
				u.message.Set(updateMessage{key: "正在下载 %s · %d%%", value: pkg.Label, percent: pct})
			})
		})
		u.cx.Post(func() {
			if !u.finish(ctx, err) {
				return
			}
			u.message.Set(updateMessage{key: "SHA-256 已核对。请选择保存位置。"})
			u.cx.SaveFile(c.SaveOptions{Name: pkg.Name, Data: data}, func(saved bool, _ string, err error) {
				switch {
				case err != nil:
					u.message.Set(updateMessage{key: "无法保存安装包，请检查空间与权限。"})
				case !saved:
					u.message.Set(updateMessage{key: "已取消保存。"})
				default:
					u.message.Set(updateMessage{key: "已保存 %s。请退出 AllNotes 后手动安装。", value: pkg.Name})
				}
			})
		})
	}()
}
