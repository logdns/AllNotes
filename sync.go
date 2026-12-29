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
	if a.busy || !cfg.enabled() || a.saveError.Get() != "" {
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
	if a.busy {
		a.alert("正在同步或保存设置，请稍后再试。")
		return
	}
	if cfg.http() {
		if !syncer.ValidEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.User) == "" || cfg.Provider == "S3" && strings.TrimSpace(cfg.Region) == "" {
			a.alert("请填写 HTTPS 地址、账号和所需区域。")
			return
		}
		if secret == "" && (cfg.Account == "" || cfg.Endpoint != a.cfg.Endpoint || cfg.User != a.cfg.User) {
			a.alert("请输入密钥或应用专用密码。")
			return
		}
	} else if cfg.folder() {
		if cfg.Path == "" && secret == "" && cfg.Account == "" {
			a.alert("请先选择可写入的目录。")
			return
		}
	} else if cfg.enabled() && cfg.User == "" {
		a.alert("请填写 rclone 远端名称。")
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
				a.alert("无法保存配置：" + err.Error())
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

func (a *app) settings(cx *c.Scope, t theme) c.Node {
	draft := a.cfg
	provider := c.NewSignal(cx, draft.Provider)
	interval := c.NewSignal(cx, draft.Minutes)
	folderName := c.NewSignal(cx, draft.FolderName)
	secret := c.NewSignal(cx, "")
	chip := func(name string, on bool, fn func()) c.Node {
		bg := t.soft
		if on {
			bg = t.chosen
		}
		return btn(name, fn, c.Style{Padding: c.Symmetric(11, 15), CornerRadius: 10, Background: bg}, label(name, 15, t.ink, on))
	}
	field := func(hint string, value *string) c.Node {
		return c.VStack(c.Style{Gap: 6}, label(hint, 14, t.muted, false), c.Input{
			Label: hint, Value: func() string { return *value }, OnChange: func(v string) { *value = v }, NoAutoCorrect: true,
			Style: c.Style{Padding: c.All(12), CornerRadius: 9, Background: t.soft, Color: t.ink, FontSize: 16}})
	}
	hint := func(s string) c.Node {
		return c.Text{Content: s, Style: c.Style{FontSize: 14, Color: t.muted, LineHeight: 22}}
	}
	choices := c.Dynamic(func(*c.Scope) c.Node {
		names := []string{local, "WebDAV", "S3", directory}
		if cx.Env().AppleKeys() || cx.Env().Desktop() {
			names = append(names, "iCloud Drive")
		}
		if cx.Env().Desktop() {
			names = append(names, "Google Drive", "Dropbox", "MEGA")
		}
		var opts []c.Node
		for _, name := range names {
			opts = append(opts, chip(name, name == provider.Get(), func() {
				if name == draft.Provider {
					return
				}
				draft = config{Provider: name}
				if a.cfg.Provider == name {
					draft = a.cfg
				}
				secret.Set("")
				folderName.Set(draft.FolderName)
				provider.Set(name)
			}))
		}
		return c.HStack(c.Style{Wrap: c.Wrap, Gap: 9}, opts...)
	})
	details := c.Dynamic(func(*c.Scope) c.Node {
		name := provider.Get()
		var nodes []c.Node
		switch {
		case !draft.enabled():
			return hint("备忘录保存在此设备上，不连接云端。关闭同步不会删除已上传的副本。")
		case draft.folder():
			text := "选择 Google Drive、Dropbox、MEGA 等客户端提供的专用目录。须支持持久授权、读写、列出和重命名文件。"
			if name == "iCloud Drive" {
				text = "请在系统文件选择器中选取 iCloud Drive 里的专用目录。设备须已启用 iCloud Drive。"
			}
			nodes = append(nodes, hint(text), chip("选择目录", false, func() {
				cx.PickDirectories(c.PickDirectoriesOptions{Title: "选取 AllNotes 同步目录", Write: true, Persist: true}, func(d []c.Directory, err error) {
					if err != nil {
						a.alert(err.Error())
						return
					}
					if len(d) == 0 || draft.Provider != name {
						return
					}
					dir := d[0]
					if !dir.Writable || dir.Token == "" && dir.Path == "" {
						a.alert("此目录未授予持久读写权限。")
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
			}), c.Text{ContentFunc: folderName.Get, Style: c.Style{Color: t.ink, FontSize: 15}})
		case draft.http():
			if name == "WebDAV" {
				nodes = append(nodes, field("已存在的 WebDAV 目录（HTTPS）", &draft.Endpoint), field("用户名", &draft.User))
			} else {
				nodes = append(nodes, field("S3 存储桶根地址（HTTPS）", &draft.Endpoint), field("区域，如 us-east-1", &draft.Region), field("Access Key ID", &draft.User))
			}
			ph := "应用专用密码 / Secret Access Key"
			if draft.Account != "" {
				ph = "留空保留原凭据"
			}
			nodes = append(nodes, c.Input{Label: "密钥", Masked: true, Value: secret.Get, OnChange: secret.Set, Placeholder: ph, Style: c.Style{Padding: c.All(12), Background: t.soft, CornerRadius: 9, FontSize: 16, Color: t.ink}})
		default:
			nodes = append(nodes, hint("先在电脑上安装 rclone，用 rclone config 授权 "+name+"。同步目录为远端根目录下的 AllNotes。"), field("rclone 远端名称（不含冒号）", &draft.User))
		}
		nodes = append(nodes, label("同步频率", 17, t.ink, true), c.Dynamic(func(*c.Scope) c.Node {
			var options []c.Node
			for _, m := range []int{-1, 0, 5, 15, 60} {
				name := fmt.Sprintf("%d 分钟", m)
				if m == -1 {
					name = "仅手动"
				} else if m == 0 {
					name = "自动"
				}
				options = append(options, chip(name, interval.Get() == m, func() { interval.Set(m) }))
			}
			return c.HStack(c.Style{Wrap: c.Wrap, Gap: 8}, options...)
		}), hint("自动：停止编辑 3 秒后同步，并每 5 分钟检查云端笔记。定时任务仅在应用运行且系统允许时执行。"),
			hint("同步会上传整个笔记库，包括图片、示例和最近删除的内容。文件未端到端加密，请使用私人目录。"))
		return c.VStack(c.Style{Gap: 14}, nodes...)
	})
	save := func() { draft.Minutes = interval.Get(); a.configure(draft, secret.Get()) }
	var quit c.Node
	if cx.Env().Desktop() {
		quit = chip("退出 AllNotes", false, a.cx.RequestQuit)
	}
	actions := []c.Node{chip("保存设置", true, save)}
	if a.cfg.enabled() {
		actions = append(actions, chip("同步已保存的配置", false, a.startSync))
	}
	return c.Scroll{Style: c.Style{FlexGrow: 1}, Children: []c.Node{c.VStack(c.Style{MaxWidth: c.Pt(694), Width: c.Pct(100), AlignSelf: c.AlignCenter, Gap: 14, Padding: c.All(24)},
		c.HStack(rowStyle(48, 6), tool("返回", l.ChevronLeft, t.accent, func() { a.screen.Set("list") }), label("设置", 23, t.ink, true), c.Spacer(), minimizeButton(cx, t)),
		a.updates.view(t, chip, hint),
		a.startupSettings(cx, t),
		divider(t), label("存储与同步", 17, t.ink, true),
		c.Text{ContentFunc: a.status.Get, Style: c.Style{FontSize: 15, Color: t.muted}}, choices, details, c.HStack(c.Style{Wrap: c.Wrap, Gap: 10}, actions...),
		a.spotlightSettings(t), divider(t), label("本机笔记库", 15, t.ink, true), hint(a.dir),
		c.HStack(c.Style{Wrap: c.Wrap, Gap: 9}, chip("MIT 开源许可", false, func() { a.alert(license) }), quit))}}
}
