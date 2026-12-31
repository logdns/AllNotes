package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Integrations are device-local. Receiving a remote snapshot must never
// grant a permission, turn on indexing, or create a notification.
type nativeState struct {
	reminders        map[string]reminder
	stopReminder     func() bool
	scheduling       bool
	spotlight        *c.Signal[bool]
	indexStatus      *c.Signal[string]
	indexCount       *c.Signal[int]
	indexed          map[string]string
	indexing, queued bool
	stopIndex        func() bool
}

func systemID(id string) string {
	// Some old IDs are the note title. Never send those to notification logs.
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("an-%x", sum[:14])
}

func (a *app) initNative() {
	cx := a.cx
	a.reminders = make(map[string]reminder)
	a.spotlight = c.NewSignal(cx, false)
	a.indexStatus = c.NewSignal(cx, "")
	a.indexCount = c.NewSignal(cx, 0)
	cx.OnNotificationPress(func(key string) { a.openResult(key) })
	cx.OnOpenLinks(func(links []string) {
		for _, link := range links {
			switch link {
			case "allnotes://search":
				a.restoreWindow()
				a.filter("")
				a.focusSearch()
			case "allnotes://reminders":
				a.restoreWindow()
				a.showReminders()
			default:
				if id, ok := strings.CutPrefix(link, "allnotes://note/"); ok && a.spotlight.Get() {
					a.openResult(id)
				}
			}
		}
	})
	var saved map[string]reminder
	data, err := os.ReadFile(filepath.Join(a.dir, "reminders.json"))
	if err == nil {
		err = json.Unmarshal(data, &saved)
		if err == nil && saved == nil {
			err = os.ErrInvalid
		}
	}
	if err != nil && !os.IsNotExist(err) {
		a.reminders = nil
		cx.Post(func() {
			a.alert(a.tr("无法读取提醒，原文件已保留。请修复 reminders.json 后重新打开。"))
		})
	} else if saved != nil {
		a.reminders = saved
		a.pruneReminders()
		if len(a.reminders) > 0 {
			a.watchReminders()
			cx.Post(a.rearm)
		}
	}
	if !cx.Env().CanIndexItems() {
		return
	}
	// The marker is local consent, not a flag in a synced document.
	b, _ := os.ReadFile(filepath.Join(a.dir, "spotlight.json"))
	if strings.TrimSpace(string(b)) == "true" {
		a.spotlight.Set(true)
		a.updateIndex()
	} else if len(b) > 0 {
		// An interrupted purge is retried on launch.
		a.updateIndex()
	}
}

func (a *app) restoreWindow() {
	if a.window != nil {
		a.window.restore()
	} else if a.cx.Env().Desktop() {
		a.cx.OrderFront()
	}
}

func (a *app) openResult(key string) {
	for _, note := range a.library.Notes {
		r, hasReminder := a.reminders[note.ID]
		if !note.Deleted && (systemID(note.ID) == key || hasReminder && slices.Contains(r.slots(note.ID), key)) {
			a.restoreWindow()
			a.selection.Set(nil)
			a.reading.Set(false)
			a.folder.Set("")
			a.query.Set("")
			a.selected.Set(note.ID)
			a.screen.Set("editor")
			return
		}
	}
}

func (a *app) focusSearch() {
	a.selection.Set(nil)
	a.screen.Set("list")
	a.reading.Set(false)
	a.cx.Post(func() {
		if a.screen.Get() == "list" {
			a.search.Focus()
		}
	})
}
func (a *app) showReminders() {
	if a.dir == "" {
		return
	}
	a.reading.Set(false)
	a.filter("@reminders")
}
func (a *app) noteTitle(n book.Note, t theme) c.Node {
	name := label(a.displayName(n), 16, t.ink, true)
	if _, ok := a.reminders[n.ID]; !ok {
		return name
	}
	name.Style.FlexGrow = 1
	return c.HStack(c.Style{Gap: 6}, icon(l.Bell, 14, t.accent), name)
}

func (a *app) refreshNative() {
	a.pruneReminders()
	if a.spotlight == nil || !a.spotlight.Get() {
		return
	}
	if a.stopIndex != nil {
		a.stopIndex()
	}
	a.cx.Post(func() {
		if a.stopIndex != nil {
			a.stopIndex()
		}
		if a.spotlight.Get() {
			a.stopIndex = a.cx.AfterFunc(600*time.Millisecond, a.updateIndex)
		}
	})
}

func (a *app) spotlightSettings(t theme) c.Node {
	if !a.cx.Env().CanIndexItems() {
		return nil
	}
	return c.Dynamic(func(*c.Scope) c.Node {
		name := a.tr("开启 Spotlight 标题搜索")
		if a.spotlight.Get() {
			name = a.tr("关闭并清除 Spotlight 索引")
		}
		row := settingRow(t, a.tr("Spotlight 标题搜索"), l.Search, ui.Switch{Label: name, TestID: name, Checked: a.spotlight.Get, OnChange: a.setIndex})
		row.Detail = a.tr("仅索引未删除的标题，不含正文。演示模式不会隐藏系统搜索结果。")
		row.MinHeight = 72
		row.Below = c.Text{ContentFunc: func() string {
			key := a.indexStatus.Get()
			if key == "已索引 %d 个标题" {
				return fmt.Sprintf(a.tr(key), a.indexCount.Get())
			}
			return a.tr(key)
		}, Style: c.Style{FontSize: 13, Color: t.muted}}
		return settingsGroup(t, a.tr("系统搜索"), row)
	})
}

func (a *app) setIndex(enabled bool) {
	if err := book.Save(filepath.Join(a.dir, "spotlight.json"), enabled); err != nil {
		a.alert(a.tr("无法保存系统搜索设置"))
		return
	}
	a.spotlight.Set(enabled)
	if a.stopIndex != nil {
		a.stopIndex()
	}
	a.updateIndex()
}

// Core Spotlight may block waiting for its daemon. Serialize work and only
// pass immutable title copies to the worker, never the library or UI signals.
func (a *app) updateIndex() {
	if a.indexing {
		a.queued = true
		return
	}
	enabled := a.spotlight.GetUntracked()
	titles := map[string]string{}
	if enabled {
		for _, n := range a.library.Notes {
			title := strings.TrimSpace(n.Title)
			if !n.Deleted && title != "" && !strings.ContainsRune(title, 0) {
				titles[systemID(n.ID)] = title
			}
		}
	}
	var remove []string
	for id := range a.indexed {
		if _, ok := titles[id]; !ok {
			remove = append(remove, id)
		}
	}
	var changes []c.SearchItem
	for id, title := range titles {
		if title != a.indexed[id] {
			changes = append(changes, c.SearchItem{ID: id, Title: title, Link: "allnotes://note/" + id})
		}
	}
	reset := !enabled || a.indexed == nil
	if !reset && len(remove)+len(changes) == 0 {
		return
	}
	a.indexing = true
	a.indexStatus.Set("正在更新系统索引…")
	go func() {
		var err error
		if reset {
			err = c.RemoveAllIndexedItems()
		} else if len(remove) > 0 {
			err = c.RemoveIndexedItems(remove...)
		}
		if err == nil && len(changes) > 0 {
			err = c.IndexItems(changes...)
		}
		a.cx.Post(func() {
			a.indexing = false
			if err != nil {
				a.indexed = nil
				a.indexStatus.Set("系统索引更新失败，可能残留旧标题。请重启应用重试。")
			} else {
				a.indexed = titles
				a.indexCount.Set(len(titles))
				a.indexStatus.Set("已索引 %d 个标题")
				if !enabled && !a.spotlight.Get() {
					a.indexStatus.Set("已清除系统索引")
					os.Remove(filepath.Join(a.dir, "spotlight.json"))
				}
			}
			if a.queued {
				a.queued = false
				a.updateIndex()
			}
		})
	}()
}
