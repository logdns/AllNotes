package main

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// A selection is scoped to one visible list. Never identify notes by title
// or by position: a background merge can reorder or replace a row.
type noteSelection struct {
	ids    map[string]book.Revision
	anchor string
}

func (s *noteSelection) has(n book.Note) bool {
	rev, ok := s.ids[n.ID]
	return ok && rev == n.Rev
}

func (a *app) searchNotes(query string) {
	a.selection.Set(nil)
	a.query.Set(query)
	a.selectFirst()
}

func (a *app) beginSelection() {
	a.cx.DismissKeyboard()
	a.screen.Set("list")
	a.selection.Set(&noteSelection{ids: map[string]book.Revision{}})
}

func (a *app) pressNote(n book.Note, mods c.Modifiers) {
	sel := a.selection.GetUntracked()
	if sel == nil {
		if !mods.Control && !mods.Platform && !mods.Shift {
			a.selected.Set(n.ID)
			a.screen.Set("editor")
			return
		}
		a.cx.DismissKeyboard()
		a.screen.Set("list")
		sel = &noteSelection{ids: map[string]book.Revision{}, anchor: a.selected.GetUntracked()}
		if current, ok := a.library.Get(sel.anchor); ok && !a.compact.Get() && current.ID != n.ID && slices.ContainsFunc(a.visible(), func(row book.Note) bool { return row.ID == current.ID }) {
			sel.ids[current.ID] = current.Rev
		}
	}
	next := &noteSelection{ids: maps.Clone(sel.ids), anchor: n.ID}
	if mods.Shift && sel.anchor != "" {
		rows := a.visible()
		start := slices.IndexFunc(rows, func(row book.Note) bool { return row.ID == sel.anchor })
		end := slices.IndexFunc(rows, func(row book.Note) bool { return row.ID == n.ID })
		if start >= 0 && end >= 0 {
			next.anchor = sel.anchor
			if !mods.Control && !mods.Platform {
				clear(next.ids)
			}
			for _, row := range rows[min(start, end) : max(start, end)+1] {
				next.ids[row.ID] = row.Rev
			}
			a.selection.Set(next)
			return
		}
	}
	if sel.has(n) {
		delete(next.ids, n.ID)
	} else {
		next.ids[n.ID] = n.Rev
	}
	a.selection.Set(next)
}

// Drop stale selections after sync rather than silently selecting replacement content.
func (a *app) reconcileSelection() {
	s := a.selection.GetUntracked()
	if s == nil {
		return
	}
	visible := map[string]book.Revision{}
	for _, n := range a.visible() {
		if s.has(n) {
			visible[n.ID] = n.Rev
		}
	}
	if len(visible) != len(s.ids) {
		a.selection.Set(&noteSelection{ids: visible})
	}
}

func (a *app) selectVisible() {
	s := &noteSelection{ids: map[string]book.Revision{}}
	for _, n := range a.visible() {
		s.ids[n.ID] = n.Rev
	}
	a.selection.Set(s)
}

func (a *app) selectionHeader(cx *c.Scope, t theme, style c.Style, s *noteSelection) c.Node {
	count := len(s.ids)
	all, toggle := a.tr("全选"), a.selectVisible
	if count > 0 && count == len(a.visible()) {
		all, toggle = a.tr("取消全选"), a.beginSelection
	}
	// Only bind list commands while selecting, never steal text-editing keys.
	cx.OnKeyWith("mod+a", c.KeyOptions{When: c.KeyNotEditing}, a.selectVisible)
	if count > 0 {
		for _, key := range []string{"delete", "backspace"} {
			cx.OnKeyWith(key, c.KeyOptions{When: c.KeyNotEditing}, a.confirmBatchDelete)
		}
	}
	action := func(title string, fn func()) c.Node {
		return ui.Button{Text: title, TestID: title, Variant: ui.ButtonGhost, OnPress: fn, Style: c.Style{Height: c.Pt(44)}}
	}
	return c.HStack(style, action(all, toggle), c.Spacer(), label(fmt.Sprintf(a.tr("已选 %d 项"), count), 15, t.ink, true), c.Spacer(), action(a.tr("取消选择"), func() { a.selection.Set(nil) }))
}

func (a *app) selectionPane(t theme) c.Node {
	count := len(a.selection.Get().ids)
	title := a.tr("选择备忘录")
	if count > 0 {
		title = fmt.Sprintf(a.tr("已选择 %d 条备忘录"), count)
	}
	hint := a.tr("点按列表勾选，再选择上方的操作")
	if a.cx.Env().Desktop() {
		hint = a.tr("点按列表勾选，按住 Shift 可连续选择")
	}
	return c.VStack(c.Style{FlexGrow: 1, FlexBasis: c.Pt(0)}, a.selectionActions(t, false),
		c.VStack(c.Style{FlexGrow: 1, Gap: 12, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
			icon(l.FileStack, 46, t.accent), label(title, 21, t.ink, true),
			label(hint, 14, t.muted, false)))
}

func (a *app) selectionActions(t theme, mobile bool) c.Node {
	sel := a.selection.Get()
	style := c.Style{Direction: c.Row, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, Gap: 6, Padding: c.Symmetric(8, 6), MinHeight: c.Pt(62), BorderColor: t.line, Borders: c.Edges{Bottom: 1}, Wrap: c.Wrap}
	if mobile {
		style.Borders = c.Edges{Top: 1}
	}
	var actions []c.Node
	add := func(name string, g glyph, danger bool, fn func()) {
		variant := ui.ButtonGhost
		if danger {
			variant = ui.ButtonDanger
		}
		actions = append(actions, ui.Button{Text: a.tr(name), TestID: "批量" + name, Icon: g, Variant: variant, Disabled: func() bool { return len(sel.ids) == 0 }, OnPress: fn, Style: c.Style{Height: c.Pt(44)}})
	}
	if a.folder.Get() == "@trash" {
		add("恢复", l.RotateCcw, false, func() { a.applySelection(sel, book.Restore, "") })
		add("永久删除", l.Trash, true, a.confirmBatchDelete)
	} else {
		pinned := len(sel.ids) > 0
		for _, n := range a.visible() {
			if sel.has(n) && !n.Pinned {
				pinned = false
				break
			}
		}
		if pinned {
			add("取消置顶", l.PinOff, false, func() { a.applySelection(sel, book.Unpin, "") })
		} else {
			add("置顶", l.Pin, false, func() { a.applySelection(sel, book.Pin, "") })
		}
		add("移动", l.FolderInput, false, a.moveSelection)
		add("删除", l.Trash, true, a.confirmBatchDelete)
	}
	return c.HStack(style, actions...)
}

func (a *app) confirmBatchDelete() {
	sel := a.selection.GetUntracked()
	if sel == nil || len(sel.ids) == 0 {
		return
	}
	action, verb, message := book.Trash, a.tr("移到最近删除"), a.tr("可以在「最近删除」中恢复。已设置的提醒会被取消。")
	if a.folder.Get() == "@trash" {
		action, verb, message = book.Purge, a.tr("永久删除"), a.tr("此操作无法撤销。其他设备会在同步后移除副本。")
	}
	title := fmt.Sprintf(a.tr("将 %d 条备忘录移到最近删除？"), len(sel.ids))
	if action == book.Purge {
		title = fmt.Sprintf(a.tr("永久删除 %d 条备忘录？"), len(sel.ids))
	}
	a.cx.ShowAlert(c.AlertConfig{Title: title, Message: message, Cancelable: true, Actions: []c.AlertAction{{Label: a.tr("取消"), Role: c.AlertCancel}, {Label: verb, Role: c.AlertDestructive}}}, func(i int) {
		if i == 1 {
			a.applySelection(sel, action, "")
		}
	})
}

func (a *app) moveSelection() {
	sel := a.selection.GetUntracked()
	folders := slices.Clone(a.library.Folders)
	var actions []c.AlertAction
	for _, folder := range folders {
		actions = append(actions, c.AlertAction{Label: folder})
	}
	actions = append(actions, c.AlertAction{Label: a.tr("取消"), Role: c.AlertCancel})
	a.cx.ShowAlert(c.AlertConfig{Title: fmt.Sprintf(a.tr("移动 %d 条备忘录到"), len(sel.ids)), Sheet: true, Cancelable: true, Actions: actions}, func(i int) {
		if i >= 0 && i < len(folders) {
			a.applySelection(sel, book.Move, folders[i])
		}
	})
}

func (a *app) applySelection(sel *noteSelection, action book.Action, folder string) {
	if sel == nil || sel != a.selection.GetUntracked() || len(sel.ids) == 0 {
		return
	}
	matched := 0
	for _, n := range a.visible() {
		if sel.has(n) {
			matched++
		}
	}
	if matched != len(sel.ids) {
		a.selection.Set(nil)
		a.alert(a.tr("所选备忘录已变更，请重新选择。"))
		return
	}
	next := a.library.Clone()
	next.Apply(a.device, sel.ids, action, folder, time.Now())
	if err := a.commitLibrary(next); err != nil {
		a.alert(a.tr("保存失败，本次批量操作未生效。请检查存储空间后重试。"))
		return
	}
	a.selection.Set(nil)
	a.selectFirst()
	a.autoSync()
}
