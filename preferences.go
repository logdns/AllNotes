package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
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

func minimizedOnLogin(dir string) bool {
	b, _ := os.ReadFile(filepath.Join(dir, "startup.json"))
	return bytes.Equal(bytes.TrimSpace(b), []byte("true"))
}

func minimizeButton(cx *c.Scope, t theme) c.Node {
	if !cx.Env().Desktop() {
		return nil
	}
	return tool("最小化窗口", l.Minus, t.muted, cx.MinimizeWindow)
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
		row := settingRow(t, "关闭窗口后继续运行", l.PanelTop, toggle("关闭窗口后继续运行", w.keep.Get, nil, func(want bool) {
			if err := w.setKeep(want); err != nil {
				a.alert("无法保存关闭窗口偏好，原设置未更改。")
			}
		}))
		row.DetailFunc = w.hint
		background = row
	}
	login := settingRow(t, "开机自动启动", l.Power, toggle("开机自动启动", on.Get, pending.Get, func(want bool) {
		if pending.GetUntracked() {
			return
		}
		pending.Set(true)
		desktop.SetLaunchAtLogin(cx, want)
		desktop.LaunchAtLogin(cx, func(actual bool) {
			on.Set(actual)
			pending.Set(false)
			if want != actual {
				a.alert("系统未应用更改。请先将应用安装到固定位置，并在系统的登录项或启动应用设置中检查权限。")
			}
		})
	}))
	miniRow := settingRow(t, "自动启动时最小化", l.Minus, toggle("自动启动时最小化", mini.Get, func() bool { return pending.Get() || !on.Get() }, func(want bool) {
		if pending.GetUntracked() || !on.GetUntracked() {
			return
		}
		if err := book.Save(filepath.Join(a.dir, "startup.json"), want); err != nil {
			a.alert("无法保存窗口偏好。")
			return
		}
		mini.Set(want)
	}))
	miniRow.Detail = "手动打开仍显示主窗口。"
	return settingsGroup(t, "启动与窗口", login, miniRow, background)
}

type updatePanel struct {
	cx                *c.Scope
	ctx               context.Context
	client            update.Client
	current, platform string
	busy              *c.Signal[bool]
	message           *c.Signal[string]
	progress          *c.Signal[int]
	packages          []update.Package
	cancel            context.CancelFunc
}

func newUpdatePanel(cx *c.Scope) *updatePanel {
	return &updatePanel{cx: cx, ctx: cx.Context(), current: c.App().Version, platform: runtime.GOOS + "/" + runtime.GOARCH,
		busy: c.NewSignal(cx, false), message: c.NewSignal(cx, "仅在点击时连接 GitHub，不发送笔记或同步配置。"),
		progress: c.NewSignal(cx, -1)}
}

func (u *updatePanel) version() string {
	if u.current == "" {
		return "开发构建"
	}
	return "v" + u.current
}

func (u *updatePanel) view(t theme) c.Node {
	action := c.Dynamic(func(*c.Scope) c.Node {
		if u.busy.Get() {
			return ui.Button{Text: "取消", TestID: "取消", Variant: ui.ButtonSecondary, OnPress: func() {
				if u.cancel != nil {
					u.cancel()
				}
			}}
		}
		return ui.Button{Text: "检查更新", TestID: "检查更新", Variant: ui.ButtonSecondary, OnPress: u.check}
	})
	header := ui.FormRow{Title: "AllNotes", Detail: u.version(), TitleStyle: c.Style{FontSize: 18, FontWeight: c.FontWeightSemibold, LineHeight: 24},
		DetailStyle: c.Style{FontSize: 13, Color: t.muted}, MinHeight: 78, LeadingWidth: 48,
		Leading: c.Image{Source: c.ImageSource{Data: logo}, Style: c.Style{Width: c.Pt(48), Height: c.Pt(48)}}, Control: action}
	return settingsGroup(t, "", header, c.Dynamic(func(*c.Scope) c.Node {
		var rows []c.Node
		if u.busy.Get() {
			rows = append(rows, ui.Progress{Label: "更新进度", Value: func() float32 { return float32(max(0, u.progress.Get())) }, Indeterminate: func() bool { return u.progress.Get() < 0 }})
		} else {
			for _, pkg := range u.packages {
				name := "下载更新 · " + pkg.Label
				rows = append(rows, ui.Button{Text: name, TestID: name, Variant: ui.ButtonTinted, Icon: l.Download, OnPress: func() { u.download(pkg) }})
			}
		}
		rows = append(rows, c.Text{ContentFunc: u.message.Get, Style: c.Style{FontSize: 13, LineHeight: 19, Color: t.muted}})
		return c.VStack(c.Style{Gap: 8, Padding: c.Symmetric(10, 14)}, rows...)
	}))
}

// Use the workspace's context, not the button's transient Dynamic. Network
// work survives navigating back, but stops on disposal or explicit cancellation.
func (u *updatePanel) start(message string) context.Context {
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancel = cancel
	u.progress.Set(-1)
	u.message.Set(message)
	u.busy.Set(true)
	return ctx
}
func (u *updatePanel) finish(ctx context.Context, err error) bool {
	defer u.cancel()
	u.busy.Set(false)
	switch {
	case ctx.Err() != nil:
		u.message.Set("已取消。")
	case errors.Is(err, update.ErrIntegrity):
		u.message.Set("校验失败，已丢弃下载内容。请重新检查更新。")
	case err != nil:
		u.message.Set("无法从 GitHub 获取更新，请检查网络后重试，或选择「下载与安装」。")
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
	ctx := u.start("正在检查 GitHub 最新版本…")
	go func() {
		r, err := u.client.Check(ctx, u.platform)
		u.cx.Post(func() {
			if !u.finish(ctx, err) {
				return
			}
			switch {
			case u.current == "":
				u.message.Set("最新发布：v" + r.Version + "。当前为开发构建，请到官网下载。")
			case !r.NewerThan(u.current):
				u.message.Set("已是最新版本，无需更新。")
			case len(r.Packages) == 0:
				u.message.Set("已发布 v" + r.Version + "，此设备暂无可直接安装的包。请查看官网。")
			default:
				u.packages = r.Packages
				u.message.Set("发现新版本 v" + r.Version + "。请选择安装包，升级前请先备份笔记。")
			}
		})
	}()
}
func (u *updatePanel) download(pkg update.Package) {
	if u.busy.GetUntracked() {
		return
	}
	ctx := u.start("正在下载 " + pkg.Name)
	go func() {
		data, err := u.client.Download(ctx, pkg, func(pct int) {
			u.cx.Post(func() {
				u.progress.Set(pct)
				u.message.Set(fmt.Sprintf("正在下载 %s · %d%%", pkg.Label, pct))
			})
		})
		u.cx.Post(func() {
			if !u.finish(ctx, err) {
				return
			}
			u.message.Set("SHA-256 已核对。请选择保存位置。")
			u.cx.SaveFile(c.SaveOptions{Name: pkg.Name, Data: data}, func(saved bool, _ string, err error) {
				switch {
				case err != nil:
					u.message.Set("无法保存安装包，请检查空间与权限。")
				case !saved:
					u.message.Set("已取消保存。")
				default:
					u.message.Set("已保存 " + pkg.Name + "。请退出 AllNotes 后手动安装。")
				}
			})
		})
	}()
}
