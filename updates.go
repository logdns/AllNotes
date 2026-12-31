package main

import (
	"context"
	"os"
	"time"

	"allnotes/internal/update"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
	"golang.org/x/mod/semver"
)

// The panel lives with the real workspace. No scheduled checks or silent
// downloads: a check offers exactly the format the OS can update in place.
type updatePanel struct {
	cx               *c.Scope
	ctx              context.Context
	current          string
	busy, installing *c.Signal[bool]
	message          *c.Signal[updateMessage]
	offer            *updater.Update
	cancel           context.CancelFunc
	ready, dirty     func() bool
}

// The macOS application menu also uses the native updater. Outside a panel
// request it must not inherit a completed request's canceled context.
func defaultUpdateHTTP() {
	c.SetUpdaterHTTP(update.Network{Operation: context.Background()}.Get)
}

func newUpdatePanel(cx *c.Scope) *updatePanel {
	return &updatePanel{cx: cx, ctx: cx.Context(), current: c.App().Version,
		busy: c.NewSignal(cx, false), installing: c.NewSignal(cx, false),
		message: c.NewSignal(cx, updateMessage{key: "仅在点击时连接 GitHub，不发送笔记或同步配置。"})}
}

func (a *app) installingUpdate() bool {
	return a.updates != nil && a.updates.installing.GetUntracked()
}

func (a *app) readyForUpdate() bool {
	return a.screen.GetUntracked() == "settings" && !a.busy && !a.scheduling && !a.indexing &&
		a.saveError.GetUntracked() == "" && a.updates.dirty != nil && !a.updates.dirty()
}

func (u *updatePanel) version() string {
	if u.current == "" {
		return tr(u.cx, "开发构建")
	}
	return "v" + u.current
}

func (u *updatePanel) view(t theme) c.Node {
	action := c.Dynamic(func(*c.Scope) c.Node {
		if u.installing.Get() {
			return nil
		}
		if u.busy.Get() {
			return ui.Button{Text: tr(u.cx, "取消"), TestID: "取消", Variant: ui.ButtonSecondary, OnPress: u.cancel}
		}
		return ui.Button{Text: tr(u.cx, "检查更新"), TestID: "检查更新", Variant: ui.ButtonSecondary, OnPress: u.check}
	})
	header := ui.FormRow{Title: "AllNotes", Detail: u.version(), TitleStyle: c.Style{FontSize: 18, FontWeight: c.FontWeightSemibold, LineHeight: 24},
		DetailStyle: c.Style{FontSize: 13, Color: t.muted}, MinHeight: 78, LeadingWidth: 48,
		Leading: c.Image{Source: c.ImageSource{Data: logo}, Style: c.Style{Width: c.Pt(48), Height: c.Pt(48)}}, Control: action}
	return settingsGroup(t, "", header, c.Dynamic(func(*c.Scope) c.Node {
		var rows []c.Node

		if u.busy.Get() {
			rows = append(rows, ui.Progress{Label: tr(u.cx, "更新进度"), Value: func() float32 { return float32(100 * c.UpdaterStatus(u.cx).Fraction()) }, Indeterminate: func() bool { return c.UpdaterStatus(u.cx).Phase != updater.PhaseDownloading }})
		} else if offer := u.offer; offer != nil {
			name := tr(u.cx, "更新并重启")
			if u.cx.Env().OS() == c.OSAndroid {
				name = tr(u.cx, "安装更新")
			}
			rows = append(rows, ui.Button{Text: name, TestID: "安装更新", Variant: ui.ButtonTinted, Icon: l.Download, OnPress: func() { u.install(offer) }})
		}
		rows = append(rows, c.Text{ContentFunc: u.statusText, Style: c.Style{FontSize: 13, LineHeight: 19, Color: t.muted}})
		return c.VStack(c.Style{Gap: 8, Padding: c.Symmetric(10, 14)}, rows...)
	}))
}

func (u *updatePanel) start(message, value string) context.Context {
	timeout := 15 * time.Second
	if u.offer != nil {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(u.ctx, timeout)
	u.cancel = cancel
	// NSGo owns redirects and signature verification. Bind each HTTP hop,
	// including resumes, to the user's cancellation and the GitHub allowlist.
	c.SetUpdaterHTTP(update.Network{Operation: ctx}.Get)
	u.message.Set(updateMessage{key: message, value: value})
	u.busy.Set(true)
	return ctx
}

func (u *updatePanel) finishNetwork(ctx context.Context, err error) bool {
	defer u.cancel()
	defaultUpdateHTTP()
	if u.ctx.Err() != nil {
		return false
	}
	if err == nil && ctx.Err() == nil {
		return true
	}
	u.busy.Set(false)
	if ctx.Err() == context.Canceled {
		u.message.Set(updateMessage{key: "已取消。"})
	} else {
		u.offer = nil
		u.message.Set(updateMessage{key: "无法获取或验证更新，请重新检查更新。"})
	}
	return false
}

func (u *updatePanel) check() {
	if u.busy.GetUntracked() || u.cx.UpdateActive() {
		return
	}
	u.offer = nil
	managed := updater.CapabilityOf(u.cx).Managed
	if u.current == "" || u.cx.Env().OS() == c.OSIOS || (managed != updater.ManagedSelf && managed != updater.ManagedPage) {
		u.message.Set(updateMessage{key: "此版本不支持应用内安装，请通过原安装渠道更新。"})
		return
	}
	ctx := u.start("正在检查 GitHub 最新版本…", "")
	updater.Find(u.cx, false, func(found updater.Update) {
		if !u.finishNetwork(ctx, found.Err) {
			return
		}
		u.busy.Set(false)
		v := "v" + found.Version
		switch {
		case found.Version == "":
			u.message.Set(updateMessage{key: "已是最新版本，无需更新。"})
		case !semver.IsValid("v"+u.current) || !semver.IsValid(v) || semver.Prerelease(v) != "" || semver.Compare(v, "v"+u.current) <= 0:
			u.message.Set(updateMessage{key: "无法获取或验证更新，请重新检查更新。"})
		case managed != updater.ManagedSelf || !found.Found() || found.Size <= 0 || found.Size > update.MaxPackage:
			u.message.Set(updateMessage{key: "已发布 v%s，此设备暂无可直接安装的包。请查看官网。", value: found.Version})
		default:
			u.offer = &found
			u.message.Set(updateMessage{key: "发现新版本 v%s。更新前请备份笔记，安装时可能需要系统授权。", value: found.Version})
		}
	})
}

func (u *updatePanel) canInstall() bool {
	if u.ready != nil && u.ready() {
		return true
	}
	u.message.Set(updateMessage{key: "请先保存修改，等待同步和系统任务完成后重试。"})
	return false
}

func (u *updatePanel) install(offer *updater.Update) {
	if offer == nil || offer != u.offer || u.busy.GetUntracked() || u.cx.UpdateActive() || !u.canInstall() {
		return
	}
	ctx := u.start("正在下载 %s", "v"+offer.Version)
	updater.Download(u.cx, *offer, func(err error) {
		// These callbacks run on the app root, even after workspace disposal.
		if !u.finishNetwork(ctx, err) {
			return
		}
		if !u.canInstall() {
			u.busy.Set(false)
			return
		}
		u.offer = nil
		u.installing.Set(true)
		u.message.Set(updateMessage{key: "正在安装更新，请勿退出…"})
		updater.Install(u.cx, func(err error) {
			if u.ctx.Err() != nil {
				return
			}
			// On desktop NSGo requests restart immediately after this callback.
			u.installing.Set(false)
			u.busy.Set(false)
			switch {
			case err != nil:
				// Native installers consume their verification record even on
				// failure. A retry must download and verify the file again.
				if _, path, ok := c.StagedUpdate(u.cx); ok && path != "" {
					_ = os.Remove(path)
				}
				u.message.Set(updateMessage{key: "安装未完成。请检查权限和可用空间后重新检查更新。"})
			case u.cx.Env().OS() == c.OSAndroid:
				u.message.Set(updateMessage{key: "请在系统安装界面确认更新。"})
			default:
				u.message.Set(updateMessage{key: "更新已就绪，正在重启…"})
			}
		})
	})
}
