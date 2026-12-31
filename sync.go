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
	OAuth                                                       bool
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
	run := func(store syncer.Archive) {
		go func() { done(syncer.Exchange(ctx, store, a.device, snapshot)) }()
	}
	a.withStore(cfg, "", run, func(err error) { done(book.Snapshot{}, err) })
}
func (a *app) withStore(cfg config, provided string, run func(syncer.Archive), fail func(error)) {
	if !cfg.enabled() {
		path := filepath.Join(a.dir, "Backups")
		if err := os.MkdirAll(path, 0700); err != nil {
			fail(err)
			return
		}
		run(syncer.Folder{Dir: c.Directory{Path: path, Writable: true}})
		return
	}
	if reason := a.validateSync(cfg, provided); reason != "" {
		fail(errors.New(reason))
		return
	}
	secrets := a.cx.Secrets()
	if cfg.folder() && cfg.Path != "" {
		run(syncer.Folder{Dir: c.Directory{Path: cfg.Path, Writable: true}})
		return
	}
	if !cfg.folder() && !cfg.http() && !cfg.OAuth {
		run(syncer.Rclone{Name: cfg.User})
		return
	}
	go func() {
		secret := provided
		if secret == "" {
			value, ok, err := secrets.Get(cfg.Account)
			if err != nil || !ok {
				fail(errors.New("无法读取系统凭据，请重新设置"))
				return
			}
			secret = value
		}
		if cfg.OAuth {
			run(syncer.Rclone{Provider: cfg.Provider, Token: secret})
			return
		}
		if cfg.http() {
			run(syncer.HTTP{Endpoint: cfg.Endpoint, User: cfg.User, Secret: secret, Region: cfg.Region})
			return
		}
		a.cx.Post(func() {
			a.cx.OpenDirectory(secret, func(dir c.Directory, err error) {
				if err != nil {
					fail(err)
					return
				}
				run(syncer.Folder{Dir: dir})
			})
		})
	}()
}
func (a *app) validateSync(cfg config, secret string) string {
	if cfg.OAuth {
		saved := a.cfg.OAuth && a.cfg.Provider == cfg.Provider && a.cfg.Account == cfg.Account && strings.HasPrefix(cfg.Account, "allnotes-oauth-"+cfg.Provider+"-")
		if (cfg.Provider != "Google Drive" && cfg.Provider != "Dropbox") || (secret == "" && !saved) {
			return "请先登录云盘。"
		}
		return ""
	}
	if strings.HasPrefix(cfg.Account, "allnotes-oauth-") {
		return "未知同步类型"
	}
	if cfg.http() {
		if !syncer.ValidEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.User) == "" || cfg.Provider == "S3" && strings.TrimSpace(cfg.Region) == "" {
			return "请填写 HTTPS 地址、账号和所需区域。"
		}
		if secret == "" && (cfg.Account == "" || cfg.Account != a.cfg.Account || cfg.Provider != a.cfg.Provider || cfg.Endpoint != a.cfg.Endpoint || cfg.User != a.cfg.User) {
			return "请输入密钥或应用专用密码。"
		}
	} else if cfg.folder() {
		if cfg.Path == "" && secret == "" && (cfg.Account == "" || cfg.Account != a.cfg.Account || cfg.Provider != a.cfg.Provider) {
			return "请先选择可写入的目录。"
		}
	} else if cfg.enabled() {
		switch cfg.Provider {
		case "Google Drive", "Dropbox", "MEGA", "rclone":
		default:
			return "未知同步类型"
		}
		if !syncer.ValidRemote(cfg.User) {
			return "请填写 rclone remote 名称，不带冒号或路径"
		}
	}
	return ""
}

func (a *app) configure(cfg config, secret string) {
	if a.busy || a.installingUpdate() {
		a.alert(a.tr("正在同步或保存设置，请稍后再试。"))
		return
	}
	if reason := a.validateSync(cfg, secret); reason != "" {
		a.alert(a.tr(reason))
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
			if cfg.OAuth {
				cfg.Account = "allnotes-oauth-" + cfg.Provider + "-" + book.ID()
			}
			err = secrets.Set(cfg.Account, secret)
		}
		if err == nil {
			err = book.Save(filepath.Join(a.dir, "sync.json"), cfg)
		}
		var cleanupErr error
		if err == nil && prev.Account != "" && prev.Account != cfg.Account {
			cleanupErr = secrets.Delete(prev.Account)
		}
		if err != nil && secret != "" {
			secrets.Delete(cfg.Account)
		}
		a.cx.Post(func() {
			a.busy = false
			if err != nil {
				a.alert(a.tr("无法保存配置：") + a.tr("请检查网络、权限和同步配置。"))
				return
			}
			a.cfg = cfg
			if cleanupErr != nil {
				a.alert(a.tr("旧凭据未能清除，请在系统或服务商处撤销。"))
			}
			a.status.Set(cfg.Provider)
			a.screen.Set("list")
			a.cx.Post(a.schedule)
			if cfg.enabled() && cfg.Minutes >= 0 {
				a.startSync()
			}
		})
	}()
}

func (a *app) storageSettings(cx *c.Scope) c.Node {
	v := a.newStorageVisit(cx)
	draft := a.cfg
	if draft.Provider == "" {
		draft.Provider = local
	}
	provider := c.NewSignal(cx, draft.Provider)
	oauth := c.NewSignal(cx, draft.OAuth)
	changed := func() { v.message.Set("") }
	interval := c.NewSignal(cx, draft.Minutes)
	folderName := c.NewSignal(cx, draft.FolderName)
	secret := c.NewSignal(cx, "")
	initial := draft
	dirty := func() bool {
		return draft != initial || secret.GetUntracked() != "" || interval.GetUntracked() != initial.Minutes
	}
	if a.updates != nil {
		a.updates.dirty = dirty
		cx.Cleanup(func() { a.updates.dirty = nil })
	}
	return c.Dynamic(func(*c.Scope) c.Node {
		t := palette(cx)
		if v.backups.Get() {
			return v.backupPage(t)
		}
		field := func(hint string, value *string) c.Node {
			return c.VStack(c.Style{Gap: 6}, label(hint, 14, t.ink, false), ui.Input{
				Label: hint, Value: func() string { return *value }, Disabled: v.active.Get, OnChange: func(v string) { *value = v; changed() }, NoAutoCorrect: true})
		}
		hint := func(s string) c.Node {
			return c.Text{Content: s, Style: c.Style{FontSize: 13, Color: t.muted, LineHeight: 19}}
		}
		names := []string{local, "WebDAV", "S3", directory}
		if cx.Env().AppleKeys() || cx.Env().Desktop() {
			names = append(names, "iCloud Drive")
		}
		if cx.Env().Desktop() {
			names = append(names, "Google Drive", "Dropbox", "MEGA", "rclone")
		}
		var opts []ui.Option[string]
		for _, name := range names {
			opts = append(opts, ui.Option[string]{Value: name, Label: a.tr(name), TestID: name})
		}
		choose := func(name string) {
			if name == draft.Provider {
				return
			}
			changed()
			draft = config{Provider: name, Minutes: -1, OAuth: name == "Google Drive" || name == "Dropbox"}
			if a.cfg.Provider == name {
				draft = a.cfg
			}
			secret.Set("")
			interval.Set(draft.Minutes)
			folderName.Set(draft.FolderName)
			oauth.Set(draft.OAuth)
			provider.Set(name)
		}
		picker := ui.Select[string]{Label: a.tr("同步方式"), TestID: "同步方式", Options: opts, Disabled: v.active.Get, Value: provider.Get, OnChange: choose, Style: c.Style{Width: c.Pt(144)}}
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
				nodes = append(nodes, hint(text), ui.Button{Text: a.tr("选择目录"), TestID: "选择目录", Disabled: v.active.Get, Variant: ui.ButtonSecondary, OnPress: func() {
					cx.PickDirectories(c.PickDirectoriesOptions{Title: a.tr("选取 AllNotes 同步目录"), Write: true, Persist: true}, func(d []c.Directory, err error) {
						if err != nil {
							a.alert(a.tr("请先选择可写入的目录。"))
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
						changed()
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
				nodes = append(nodes, c.VStack(c.Style{Gap: 6}, label(a.tr("密钥"), 14, t.ink, false), ui.Input{Label: a.tr("密钥"), Masked: true, Value: secret.Get, Disabled: v.active.Get, OnChange: func(s string) { secret.Set(s); changed() }, Placeholder: ph}))
			default:
				if name == "Google Drive" || name == "Dropbox" {
					modes := []ui.Option[bool]{{Value: true, Label: a.tr("浏览器登录"), TestID: "oauth"}, {Value: false, Label: a.tr("已有远端"), TestID: "remote"}}
					nodes = append(nodes, ui.Tabs[bool]{Options: modes, Equal: true, Value: oauth.Get, OnChange: func(on bool) {
						if v.active.GetUntracked() || on == draft.OAuth {
							return
						}
						changed()
						draft = config{Provider: name, OAuth: on, Minutes: interval.GetUntracked()}
						secret.Set("")
						if a.cfg.Provider == name && a.cfg.OAuth == on {
							draft = a.cfg
						}
						oauth.Set(on)
					}, Label: a.tr("连接方式")})
				}
				if oauth.Get() {
					nodes = append(nodes, hint(a.tr("需要桌面版 rclone。在系统浏览器授权，保存前不会上传笔记。")),
						c.Dynamic(func(*c.Scope) c.Node {
							signed := secret.Get() != "" || draft.Account != ""
							title := fmt.Sprintf(a.tr("登录 %s"), name)
							if signed {
								title = a.tr("重新登录")
							}
							buttons := []c.Node{ui.Button{Text: title, TestID: "cloud-login", Disabled: v.active.Get, OnPress: func() {
								v.run(draft, "", true, func(ctx context.Context, _ syncer.Archive) (workResult, error) {
									token, err := syncer.Authorize(ctx, name)
									return workResult{token: token}, err
								}, func(r workResult) {
									if draft.Provider == name && draft.OAuth {
										secret.Set(r.token)
										v.message.Set("已授权，请测试连接并保存设置。")
									}
								})
							}}}
							if signed {
								buttons = append(buttons, ui.Button{Text: a.tr("断开连接"), TestID: "disconnect", Variant: ui.ButtonSecondary, Disabled: v.active.Get, OnPress: func() {
									v.confirm(a.tr("断开连接"), a.tr("清除此设备的登录并停用同步。云端文件保留，彻底撤销请前往服务商。"), func() {
										if a.cfg.Provider == name && a.cfg.OAuth {
											a.configure(config{Provider: local}, "")
											return
										}
										secret.Set("")
										changed()
									})
								}})
							}
							return c.HStack(c.Style{Wrap: c.Wrap, Gap: 8}, buttons...)
						}))
					if a.cfg.Provider == name && a.cfg.OAuth {
						nodes = append(nodes, ui.Button{Text: a.tr("管理云端授权"), Variant: ui.ButtonGhost, OnPress: func() {
							link := "https://myaccount.google.com/connections"
							if name == "Dropbox" {
								link = "https://www.dropbox.com/account/connected_apps"
							}
							cx.OpenURL(link, nil)
						}})
					}
				} else {
					text := fmt.Sprintf(a.tr("先在电脑上安装 rclone，用 rclone config 授权 %s。同步目录为远端根目录下的 AllNotes。"), name)
					if name == "rclone" {
						text = a.tr("使用 rclone config 配置远端。数据写入远端的 AllNotes 目录。")
					}
					nodes = append(nodes, hint(text), field(a.tr("rclone 远端名称（不含冒号）"), &draft.User))
				}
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
		probe := c.Dynamic(func(*c.Scope) c.Node {
			if provider.Get() == local {
				return nil
			}
			return ui.Button{Text: a.tr("测试连接"), TestID: "test-connection", Variant: ui.ButtonSecondary, Disabled: v.active.Get, OnPress: func() {
				cfg := draft
				if reason := a.validateSync(cfg, secret.GetUntracked()); reason != "" {
					v.message.Set(reason)
					return
				}
				v.run(cfg, secret.GetUntracked(), false, func(ctx context.Context, s syncer.Archive) (workResult, error) {
					return workResult{}, syncer.Probe(ctx, s)
				}, func(workResult) { v.message.Set("可以列出目录。未上传笔记，未测试写入。") })
			}}
		})
		var manual c.Node
		if a.cfg.enabled() {
			manual = ui.Button{Text: a.tr("同步已保存的配置"), TestID: "同步已保存的配置", Variant: ui.ButtonSecondary, Disabled: v.active.Get, OnPress: func() {
				if dirty() {
					a.alert(a.tr("请先保存设置。"))
					return
				}
				a.startSync()
			}}
		}
		status := settingRow(t, a.tr("同步方式"), l.Cloud, picker)
		status.MinHeight = 58
		return c.Group{
			settingsGroup(t, a.tr("同步服务"), status, c.VStack(c.Style{Padding: c.All(14), Gap: 8}, details, v.feedback(t))),

			c.HStack(c.Style{Wrap: c.Wrap, Gap: 10, JustifyContent: c.JustifyEnd}, probe, manual, ui.Button{Text: a.tr("保存设置"), TestID: "保存设置", Disabled: v.active.Get, OnPress: save}),
			settingsGroup(t, a.tr("备份与帮助"),
				ui.FormRow{Title: a.tr("备份管理"), Detail: a.tr(a.cfg.Provider), Leading: icon(l.Archive, 18, t.muted), TestID: "backups", MinHeight: 52, OnPress: func() {
					if v.active.GetUntracked() {
						return
					}
					if dirty() {
						a.alert(a.tr("请先保存设置。"))
						return
					}
					v.keys.Set(nil)
					v.backups.Set(true)
					v.listBackups()
				}},
				ui.FormRow{Title: a.tr("同步设置图解与模拟练习"), Leading: icon(l.BookOpen, 18, t.muted), TestID: "sync-guide", MinHeight: 52, OnPress: func() { cx.OpenURL("https://2sb.org/allnotes/rclone/", nil) }}),
			settingsGroup(t, a.tr("本机笔记库"), ui.FormRow{Title: a.tr("当前状态"), DetailFunc: a.syncStatus, Leading: icon(l.HardDrive, 18, t.muted), MinHeight: 52},
				ui.FormRow{Title: a.tr("查看存储位置"), TestID: "查看存储位置", OnPress: func() { a.alert(a.dir) }, Leading: icon(l.Folder, 18, t.muted), MinHeight: 52}),
		}
	})
}
