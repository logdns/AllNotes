package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"allnotes/internal/book"
	"allnotes/internal/syncer"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// One settings operation at a time. Never let a late browser result apply
// to a different provider or publish data after the settings visit ends.
type storageVisit struct {
	a       *app
	cx      *c.Scope
	active  *c.Signal[bool]
	message *c.Signal[string]
	backups *c.Signal[bool]
	keys    *c.Signal[*[]string]
	stop    context.CancelFunc
}

func (a *app) newStorageVisit(cx *c.Scope) *storageVisit {
	v := &storageVisit{a: a, cx: cx, active: c.NewSignal(cx, false), message: c.NewSignal(cx, ""), backups: c.NewSignal(cx, false), keys: c.NewSignal[*[]string](cx, nil)}
	cx.Cleanup(func() {
		if v.stop != nil {
			v.stop()
		}
	})
	return v
}

type workResult struct {
	token, key string
	names      []string
	data       []byte
	snap       book.Snapshot
}
type work func(context.Context, syncer.Archive) (workResult, error)

func (v *storageVisit) run(cfg config, secret string, login bool, job work, apply func(workResult)) {
	a := v.a
	if v.cx.Disposed() || a.busy || a.installingUpdate() || a.saveError.GetUntracked() != "" {
		a.alert(a.tr("请先保存修改，等待同步和系统任务完成后重试。"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	a.busy = true
	a.cancel = cancel
	v.stop = cancel
	v.active.Set(true)
	v.message.Set("")
	finish := func(r workResult, err error) {
		a.cx.Post(func() {
			defer cancel()
			a.busy = false
			a.cancel = nil
			v.stop = nil
			if v.cx.Disposed() {
				return
			}
			v.active.Set(false)
			if ctx.Err() != nil {
				v.message.Set("已取消。")
				return
			}
			if err != nil {
				key := err.Error()
				if messages["en"][key] == "" {
					key = "请检查网络、权限和同步配置。"
				}
				v.message.Set(key)
				return
			}
			apply(r)
		})
	}
	start := func(s syncer.Archive) { go func() { r, err := job(ctx, s); finish(r, err) }() }
	if login {
		start(nil)
		return
	}
	a.withStore(cfg, secret, start, func(err error) { finish(workResult{}, err) })
}
func (v *storageVisit) feedback(t theme) c.Node {
	a := v.a
	return c.Dynamic(func(*c.Scope) c.Node {
		if v.active.Get() {
			return c.HStack(rowStyle(44, 8), label(a.tr("正在连接…"), 14, t.muted, false), c.Spacer(), ui.Button{Text: a.tr("取消"), TestID: "stop-cloud", Variant: ui.ButtonSecondary, OnPress: func() {
				if v.stop != nil {
					v.stop()
				}
			}})
		}
		if key := v.message.Get(); key != "" {
			return c.Text{Content: a.tr(key), Style: c.Style{FontSize: 14, LineHeight: 21, Color: t.ink}}
		}
		return nil
	})
}

func (v *storageVisit) confirm(title, msg string, fn func()) {
	a := v.a
	a.cx.ShowAlert(c.AlertConfig{Title: title, Message: msg, Cancelable: true, Actions: []c.AlertAction{{Label: a.tr("取消"), Role: c.AlertCancel}, {Label: title, Role: c.AlertDestructive}}}, func(i int) {
		if i == 1 && !v.cx.Disposed() && !v.active.GetUntracked() {
			fn()
		}
	})
}

func (v *storageVisit) listBackups() {
	v.run(v.a.cfg, "", false, func(ctx context.Context, s syncer.Archive) (workResult, error) {
		keys, err := syncer.Backups(ctx, s)
		return workResult{names: keys}, err
	}, func(r workResult) { v.keys.Set(&r.names) })
}
func (v *storageVisit) createBackup() {
	a := v.a
	snap := a.library.Clone()
	now := a.cx.WallTime()
	v.run(a.cfg, "", false, func(ctx context.Context, s syncer.Archive) (workResult, error) {
		key, err := syncer.Backup(ctx, s, snap, now)
		return workResult{key: key}, err
	}, func(r workResult) {
		keys := []string{r.key}
		if previous := v.keys.GetUntracked(); previous != nil {
			keys = append(keys, *previous...)
		}
		v.keys.Set(&keys)
		v.message.Set("备份已创建。")
	})
}
func (v *storageVisit) readBackup(key string, importing bool) {
	a := v.a
	v.run(a.cfg, "", false, func(ctx context.Context, s syncer.Archive) (workResult, error) {
		snap, data, err := syncer.LoadBackup(ctx, s, key)
		return workResult{snap: snap, data: data}, err
	}, func(r workResult) {
		if !importing {
			a.cx.SaveFile(c.SaveOptions{Name: key, Data: r.data}, func(_ bool, _ string, err error) {
				if err != nil {
					a.alert(a.tr("本机保存失败"))
				}
			})
			return
		}
		v.confirm(a.tr("导入副本"), fmt.Sprintf(a.tr("导入 %d 条笔记为新副本，保留原笔记和删除状态。副本也会同步。"), len(r.snap.Notes)), func() {
			if !v.backups.GetUntracked() || a.busy || a.installingUpdate() || a.saveError.GetUntracked() != "" {
				return
			}
			next := a.library.Clone()
			for _, n := range r.snap.Notes {
				n.ID = book.ID()
				next.Put(a.device, n)
			}
			for _, folder := range r.snap.Folders {
				next.AddFolder(folder)
			}
			if data, err := json.Marshal(next); err != nil || len(data) > 64<<20 {
				a.alert(a.tr("笔记库超出 64 MiB 同步上限"))
				return
			}
			if err := a.commitLibrary(next); err != nil {
				a.alert(a.tr("本机保存失败"))
				return
			}
			a.autoSync()
			v.message.Set("已导入副本。")
		})
	})
}
func (v *storageVisit) deleteBackup(key string) {
	a := v.a
	v.confirm(a.tr("删除备份"), key+"\n"+a.tr("仅删除此备份，无法撤销。"), func() {
		if !v.backups.GetUntracked() {
			return
		}
		v.run(a.cfg, "", false, func(ctx context.Context, s syncer.Archive) (workResult, error) {
			return workResult{}, syncer.DeleteBackup(ctx, s, key)
		}, func(workResult) { v.listBackups() })
	})
}
func (v *storageVisit) backupPage(t theme) c.Node {
	a := v.a
	action := func(title, id string, fn func()) c.Node {
		return ui.Button{Text: title, TestID: id, OnPress: fn, Disabled: v.active.Get, Variant: ui.ButtonSecondary}
	}
	list := c.Dynamic(func(*c.Scope) c.Node {
		keys := v.keys.Get()
		if keys == nil {
			return nil
		}
		if len(*keys) == 0 {
			return label(a.tr("暂无备份"), 15, t.muted, false)
		}
		var rows []c.Node
		for _, key := range *keys {
			at, size, _ := syncer.BackupInfo(key)
			title := fmt.Sprintf("%s · %.1f KiB · %s", a.dateTime(at), float64(size)/1024, key[len(key)-11:len(key)-5])
			rows = append(rows, c.VStack(c.Style{Padding: c.All(14), Gap: 10},
				label(title, 15, t.ink, true),
				c.HStack(c.Style{Wrap: c.Wrap, Gap: 8},
					action(a.tr("下载"), "download-"+key, func() { v.readBackup(key, false) }),
					action(a.tr("导入副本"), "import-"+key, func() { v.readBackup(key, true) }),
					action(a.tr("删除"), "delete-"+key, func() { v.deleteBackup(key) }))))
		}
		return settingsGroup(t, a.tr("手动备份"), rows...)
	})
	return c.Group{
		c.HStack(rowStyle(44, 8), tool(a.tr("返回同步设置"), l.ChevronLeft, t.accent, func() {
			if !v.active.GetUntracked() {
				v.backups.Set(false)
				v.message.Set("")
			}
		}), label(a.tr("备份管理"), 20, t.ink, true)),
		c.Text{Content: a.tr(a.cfg.Provider) + " · " + a.tr("备份包含图片和最近删除，不包含凭据、偏好和提醒。文件未加密。"), Style: c.Style{FontSize: 14, LineHeight: 21, Color: t.muted}},
		c.HStack(c.Style{Wrap: c.Wrap, Gap: 10}, ui.Button{Text: a.tr("新增备份"), TestID: "create-backup", OnPress: v.createBackup, Disabled: v.active.Get}, action(a.tr("刷新"), "refresh-backups", v.listBackups)),
		v.feedback(t), list}
}
