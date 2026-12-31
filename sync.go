package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"allnotes/internal/book"
	"allnotes/internal/syncer"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type config struct {
	Provider, Endpoint, User, Region, Account, Path, FolderName string
	Minutes                                                     int // -1: manual; 0: edits + five-minute polling
}
type syncState struct {
	cfg                config
	busy               bool
	cancel             context.CancelFunc
	stopTick, stopEdit func() bool
}

const local = "仅本机"
const directory = "同步目录"

func (cfg config) http() bool    { return cfg.Provider == "WebDAV" || cfg.Provider == "S3" }
func (cfg config) folder() bool  { return cfg.Provider == directory || cfg.Provider == "iCloud Drive" }
func (cfg config) enabled() bool { return cfg.Provider != "" && cfg.Provider != local }

func (a *app) syncStatus() string {
	s := a.status.Get()
	if clock, ok := strings.CutPrefix(s, "已同步 · "); ok {
		return a.tr("已同步 · ") + clock
	}
	if reason, ok := strings.CutPrefix(s, "同步失败："); ok {
		// A system error can contain a private URL, account name or path.
		if _, known := messages["en"][reason]; !known {
			reason = "请检查网络、权限和同步配置。"
		}
		return a.tr("同步失败：") + a.tr(reason)
	}
	return a.tr(s)
}

func (a *app) initSync() {
	raw, err := os.ReadFile(filepath.Join(a.dir, "sync.json"))
	if err == nil {
		err = json.Unmarshal(raw, &a.cfg)
	}
	if err != nil && !os.IsNotExist(err) {
		a.cfg = config{}
		a.status.Set("同步配置读取失败")
	}
	if a.cfg.Provider == "" {
		a.cfg.Provider = local
	}
	if a.cfg.enabled() {
		a.status.Set(a.cfg.Provider)
		if a.cfg.Minutes == 0 {
			a.cx.Post(a.startSync)
		}
	}
	a.schedule()
	a.cx.Cleanup(func() {
		if a.cancel != nil {
			a.cancel()
		}
	})
}
func (a *app) schedule() {
	if a.stopTick != nil {
		a.stopTick()
	}
	if a.stopEdit != nil {
		a.stopEdit()
	}
	if !a.cfg.enabled() || a.cfg.Minutes < 0 {
		return
	}
	minutes := a.cfg.Minutes
	if minutes == 0 {
		minutes = 5
	}
	var tick func()
	tick = func() {
		a.startSync()
		a.stopTick = a.cx.AfterFunc(time.Duration(minutes)*time.Minute, tick)
	}
	a.stopTick = a.cx.AfterFunc(time.Duration(minutes)*time.Minute, tick)
}
func (a *app) autoSync() {
	if !a.cfg.enabled() || a.cfg.Minutes != 0 {
		return
	}
	if a.stopEdit != nil {
		a.stopEdit()
	}
	a.cx.Post(func() {
		if a.stopEdit != nil {
			a.stopEdit()
		}
		if a.cfg.Minutes == 0 {
			a.stopEdit = a.cx.AfterFunc(3*time.Second, a.startSync)
		}
	})
}

func (a *app) startSync() {
	cfg := a.cfg
	if a.busy || a.installingUpdate() || !cfg.enabled() || a.saveError.Get() != "" {
		return
	}
	a.busy = true
	a.status.Set("正在同步…")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	a.cancel = cancel
	snapshot := a.library.Clone()
	secrets := a.cx.Secrets()
	done := func(s book.Snapshot, err error) {
		a.cx.Post(func() {
			cancel()
			a.cancel = nil
			a.busy = false
			if err != nil {
				a.status.Set("同步失败：" + err.Error())
				return
			}
			id := a.selected.Get()
			before, _ := a.library.Get(id)
			a.library.Merge(s)
			a.reconcileSelection()
			after, ok := a.library.Get(id)
			if id == "" {
				if a.screen.Get() != "settings" {
					a.selectFirst()
				}
			} else if !ok || before.Deleted != after.Deleted {
				a.selectFirst()
				a.screen.Set("list")
			} else if before.Rev != after.Rev {
				a.reload.Update(func(v int) int { return v + 1 })
			}
			if a.persist() {
				if a.library.Seen[a.device] > snapshot.Seen[a.device] {
					a.status.Set("有新修改待同步")
					a.autoSync()
				} else {
					a.status.Set("已同步 · " + time.Now().Format("15:04"))
				}
			} else {
				a.status.Set("本机保存失败")
			}
		})
	}
	run := func(store syncer.Store) {
		go func() { done(syncer.Exchange(ctx, store, a.device, snapshot)) }()
	}
	if cfg.folder() && cfg.Path != "" {
		run(syncer.Folder{Dir: c.Directory{Path: cfg.Path, Writable: true}})
		return
	}
	if !cfg.folder() && !cfg.http() {
		if cfg.Provider != "Google Drive" && cfg.Provider != "Dropbox" && cfg.Provider != "MEGA" {
			done(book.Snapshot{}, errors.New("未知同步类型"))
			return
		}
		run(syncer.Rclone{Name: cfg.User})
		return
	}
	go func() {
		secret, ok, err := secrets.Get(cfg.Account)
		if err != nil || !ok {
			done(book.Snapshot{}, errors.New("无法读取系统凭据，请重新设置"))
			return
		}
		if cfg.http() {
			run(syncer.HTTP{Endpoint: cfg.Endpoint, User: cfg.User, Secret: secret, Region: cfg.Region})
			return
		}
		a.cx.Post(func() {
			a.cx.OpenDirectory(secret, func(dir c.Directory, err error) {
				if err != nil {
					done(book.Snapshot{}, err)
					return
				}
				run(syncer.Folder{Dir: dir})
			})
		})
	}()
}

func (a *app) configure(cfg config, secret string) {
	if a.busy || a.installingUpdate() {
		a.alert(a.tr("正在同步或保存设置，请稍后再试。"))
		return
	}
	if cfg.http() {
		if !syncer.ValidEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.User) == "" || cfg.Provider == "S3" && strings.TrimSpace(cfg.Region) == "" {
			a.alert(a.tr("请填写 HTTPS 地址、账号和所需区域。"))
			return
		}
		if secret == "" && (cfg.Account == "" || cfg.Endpoint != a.cfg.Endpoint || cfg.User != a.cfg.User) {
			a.alert(a.tr("请输入密钥或应用专用密码。"))
			return
		}
	} else if cfg.folder() {
		if cfg.Path == "" && secret == "" && cfg.Account == "" {
			a.alert(a.tr("请先选择可写入的目录。"))
			return
		}
	} else if cfg.enabled() && cfg.User == "" {
		a.alert(a.tr("请填写 rclone 远端名称。"))
		return
	}
	if cfg.Provider != "S3" {
		cfg.Region = ""
	}
	a.busy = true
	prev := a.cfg
	secrets := a.cx.Secrets()
	go func() {
		var err error
		if secret != "" {
			cfg.Account = "allnotes-" + book.ID()
			err = secrets.Set(cfg.Account, secret)
		}
		if err == nil {
			err = book.Save(filepath.Join(a.dir, "sync.json"), cfg)
		}
		if err == nil && prev.Account != "" && prev.Account != cfg.Account {
			secrets.Delete(prev.Account)
		}
		if err != nil && secret != "" {
			secrets.Delete(cfg.Account)
		}
		a.cx.Post(func() {
			a.busy = false
			if err != nil {
				a.alert(a.tr("无法保存配置：") + err.Error())
				return
			}
			a.cfg = cfg
			a.status.Set(cfg.Provider)
			a.screen.Set("list")
			a.schedule()
			if cfg.enabled() && cfg.Minutes >= 0 {
				a.startSync()
			}
		})
	}()
}

func (a *app) storageSettings(cx *c.Scope) c.Node {
	draft := a.cfg
	if draft.Provider == "" {
		draft.Provider = local
	}
	provider := c.NewSignal(cx, draft.Provider)
	interval := c.NewSignal(cx, draft.Minutes)
	folderName := c.NewSignal(cx, draft.FolderName)
	secret := c.NewSignal(cx, "")
	if a.updates != nil {
		initial := draft
		a.updates.dirty = func() bool {
			return draft != initial || secret.GetUntracked() != "" || interval.GetUntracked() != initial.Minutes
		}
		cx.Cleanup(func() { a.updates.dirty = nil })
	}
	return c.Dynamic(func(*c.Scope) c.Node {
		t := palette(cx)
		field := func(hint string, value *string) c.Node {
			return c.VStack(c.Style{Gap: 6}, label(hint, 14, t.ink, false), ui.Input{
				Label: hint, Value: func() string { return *value }, OnChange: func(v string) { *value = v }, NoAutoCorrect: true})
		}
		hint := func(s string) c.Node {
			return c.Text{Content: s, Style: c.Style{FontSize: 13, Color: t.muted, LineHeight: 19}}
		}
		names := []string{local, "WebDAV", "S3", directory}
		if cx.Env().AppleKeys() || cx.Env().Desktop() {
			names = append(names, "iCloud Drive")
		}
		if cx.Env().Desktop() {
			names = append(names, "Google Drive", "Dropbox", "MEGA")
		}
		var opts []ui.Option[string]
		for _, name := range names {
			opts = append(opts, ui.Option[string]{Value: name, Label: a.tr(name), TestID: name})
		}
		choose := func(name string) {
			if name == draft.Provider {
				return
			}
			draft = config{Provider: name}
			if a.cfg.Provider == name {
				draft = a.cfg
			}
			secret.Set("")
			interval.Set(draft.Minutes)
			folderName.Set(draft.FolderName)
			provider.Set(name)
		}
		picker := ui.Select[string]{Label: a.tr("同步方式"), TestID: "同步方式", Options: opts, Value: provider.Get, OnChange: choose, Style: c.Style{Width: c.Pt(144)}}
		details := c.Dynamic(func(*c.Scope) c.Node {
			name := provider.Get()
			var nodes []c.Node
			switch {
			case !draft.enabled():
				return hint(a.tr("备忘录保存在此设备上，不连接云端。关闭同步不会删除已上传的副本。"))
			case draft.folder():
				text := a.tr("选择 Google Drive、Dropbox、MEGA 等客户端提供的专用目录。须支持持久授权、读写、列出和重命名文件。")
				if name == "iCloud Drive" {
					text = a.tr("请在系统文件选择器中选取 iCloud Drive 里的专用目录。设备须已启用 iCloud Drive。")
				}
				nodes = append(nodes, hint(text), ui.Button{Text: a.tr("选择目录"), TestID: "选择目录", Variant: ui.ButtonSecondary, OnPress: func() {
					cx.PickDirectories(c.PickDirectoriesOptions{Title: a.tr("选取 AllNotes 同步目录"), Write: true, Persist: true}, func(d []c.Directory, err error) {
						if err != nil {
							a.alert(err.Error())
							return
						}
						if len(d) == 0 || draft.Provider != name {
							return
						}
						dir := d[0]
						if !dir.Writable || dir.Token == "" && dir.Path == "" {
							a.alert(a.tr("此目录未授予持久读写权限。"))
							return
						}
						draft.FolderName = dir.Name
						folderName.Set(dir.Name)
						draft.Path = dir.Path
						draft.Account = ""
						if dir.Token != "" {
							secret.Set(dir.Token)
							draft.Path = ""
						} else {
							secret.Set("")
						}
					})
				}}, c.Text{ContentFunc: folderName.Get, Style: c.Style{Color: t.ink, FontSize: 15}})
			case draft.http():
				if name == "WebDAV" {
					nodes = append(nodes, field(a.tr("已存在的 WebDAV 目录（HTTPS）"), &draft.Endpoint), field(a.tr("用户名"), &draft.User))
				} else {
					nodes = append(nodes, field(a.tr("S3 存储桶根地址（HTTPS）"), &draft.Endpoint), field(a.tr("区域，如 us-east-1"), &draft.Region), field("Access Key ID", &draft.User))
				}
				ph := a.tr("应用专用密码 / Secret Access Key")
				if draft.Account != "" {
					ph = a.tr("留空保留原凭据")
				}
				nodes = append(nodes, c.VStack(c.Style{Gap: 6}, label(a.tr("密钥"), 14, t.ink, false), ui.Input{Label: a.tr("密钥"), Masked: true, Value: secret.Get, OnChange: secret.Set, Placeholder: ph}))
			default:
				nodes = append(nodes, hint(fmt.Sprintf(a.tr("先在电脑上安装 rclone，用 rclone config 授权 %s。同步目录为远端根目录下的 AllNotes。"), name)), field(a.tr("rclone 远端名称（不含冒号）"), &draft.User))
			}
			var options []ui.Option[int]
			for _, m := range []int{-1, 0, 5, 15, 60} {
				name := fmt.Sprintf(a.tr("%d 分钟"), m)
				if m == -1 {
					name = a.tr("仅手动")
				} else if m == 0 {
					name = a.tr("自动")
				}
				options = append(options, ui.Option[int]{Value: m, Label: name, TestID: name})
			}
			nodes = append(nodes, c.HStack(rowStyle(46, 6), label(a.tr("同步频率"), 15, t.ink, false), c.Spacer(),
				ui.Select[int]{Label: a.tr("同步频率"), TestID: "同步频率", Options: options, Value: interval.Get, OnChange: interval.Set, Style: c.Style{Width: c.Pt(144)}}),
				c.Dynamic(func(*c.Scope) c.Node {
					switch interval.Get() {
					case -1:
						return hint(a.tr("仅在你点击同步时连接云端。"))
					case 0:
						return hint(a.tr("停止编辑 3 秒后同步，每 5 分钟检查一次。"))
					default:
						return hint(a.tr("应用运行且系统允许时定时同步。"))
					}
				}), hint(a.tr("图片、示例和最近删除的备忘录也会上传。内容未端到端加密，请使用私人目录。")))
			return c.VStack(c.Style{Gap: 12}, nodes...)
		})
		save := func() { draft.Minutes = interval.Get(); a.configure(draft, secret.Get()) }
		var manual c.Node
		if a.cfg.enabled() {
			manual = ui.Button{Text: a.tr("同步已保存的配置"), TestID: "同步已保存的配置", Variant: ui.ButtonSecondary, OnPress: a.startSync}
		}
		status := settingRow(t, a.tr("同步方式"), l.Cloud, picker)
		status.MinHeight = 58
		return c.Group{
			settingsGroup(t, a.tr("同步服务"), status, c.VStack(c.Style{Padding: c.All(14)}, details)),
			c.HStack(c.Style{Wrap: c.Wrap, Gap: 10, JustifyContent: c.JustifyEnd}, manual, ui.Button{Text: a.tr("保存设置"), TestID: "保存设置", OnPress: save}),
			settingsGroup(t, a.tr("本机笔记库"), ui.FormRow{Title: a.tr("当前状态"), DetailFunc: a.syncStatus, Leading: icon(l.HardDrive, 18, t.muted), MinHeight: 52},
				ui.FormRow{Title: a.tr("查看存储位置"), TestID: "查看存储位置", OnPress: func() { a.alert(a.dir) }, Leading: icon(l.Folder, 18, t.muted), MinHeight: 52}),
		}
	})
}
