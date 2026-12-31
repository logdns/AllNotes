package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
)

func (a *app) saveReminders(next map[string]reminder) bool {
	if err := book.Save(filepath.Join(a.dir, "reminders.json"), next); err != nil {
		a.alert(a.tr("无法保存本机提醒：") + err.Error())
		return false
	}
	a.reminders = next
	a.cx.Post(a.watchReminders)
	a.rev.Update(func(i int) int { return i + 1 })
	return true
}

func (a *app) pruneReminders() {
	if len(a.reminders) == 0 {
		return
	}
	var next map[string]reminder
	for id, old := range a.reminders {
		if n, ok := a.library.Get(id); ok && !n.Deleted {
			continue
		}
		if next == nil {
			next = maps.Clone(a.reminders)
		}
		delete(next, id)
		a.closeExcept(id, old, nil)
	}
	if next != nil {
		a.saveReminders(next)
	}
}

// Stable, private notification slots. Month numbers distinguish future
// deliveries without replacing a notification that has just fired.
func (r reminder) slots(id string) []string {
	key := systemID(id)
	switch r.Repeat {
	case "", daily:
		return []string{key}
	case monthly:
		var keys []string
		for m := 1; m <= 12; m++ {
			keys = append(keys, fmt.Sprintf("%s-m%d", key, m))
		}
		return keys
	default:
		var keys []string
		for d := 0; d < 7; d++ {
			if r.mask()&(1<<d) != 0 {
				keys = append(keys, fmt.Sprintf("%s-w%d", key, d))
			}
		}
		return keys
	}
}

func (a *app) plan(id string, r reminder, now time.Time) []c.Notification {
	at := r.next(now)
	if !at.After(now) {
		return nil
	}
	note := c.Notification{ID: systemID(id), Title: "AllNotes", Body: a.tr("有一条备忘录提醒，请打开查看。"), At: at}
	var plan []c.Notification
	switch r.Repeat {
	case "":
		return []c.Notification{note}
	case daily:
		note.Repeat = c.NotificationDaily
		return []c.Notification{note}
	case monthly:
		for range monthWindow {
			if at.IsZero() {
				break
			}
			note.ID = fmt.Sprintf("%s-m%d", systemID(id), at.Month())
			note.At = at
			plan = append(plan, note)
			at = r.next(at)
		}
	default:
		note.Repeat = c.NotificationWeekly
		for d := 0; d < 7; d++ {
			if r.mask()&(1<<d) == 0 {
				continue
			}
			note.ID = fmt.Sprintf("%s-w%d", systemID(id), d)
			note.At = reminder{Repeat: weekly, Minute: r.Minute, Days: 1 << d}.next(now)
			plan = append(plan, note)
		}
	}
	return plan
}

func (a *app) closeExcept(id string, old reminder, keep []c.Notification) {
	retained := map[string]bool{}
	for _, n := range keep {
		retained[n.ID] = true
	}
	for _, key := range old.slots(id) {
		if !retained[key] {
			a.cx.CloseNotification(key)
		}
	}
}

func (a *app) rearm() {
	a.cx.NotificationPermission(func(p c.NotificationPermission) {
		if p != c.NotificationsGranted || !a.cx.Env().CanScheduleNotifications() {
			return
		}
		now := a.cx.WallTime().Local()
		for id, r := range a.reminders {
			if n, ok := a.library.Get(id); !ok || n.Deleted {
				continue
			}
			for _, note := range a.plan(id, r, now) {
				_ = a.cx.ShowNotification(note, nil)
			}
		}
	})
}

// One wake-up for the whole workspace. Refresh list order after a delivery
// and extend the monthly window without touching native daily/weekly chains.
func (a *app) watchReminders() {
	if a.stopReminder != nil {
		a.stopReminder()
		a.stopReminder = nil
	}
	now := a.cx.WallTime().Local()
	var earliest time.Time
	for _, r := range a.reminders {
		at := r.next(now)
		if at.After(now) && (earliest.IsZero() || at.Before(earliest)) {
			earliest = at
		}
	}
	if earliest.IsZero() {
		return
	}
	a.stopReminder = a.cx.AfterFunc(min(time.Hour, earliest.Sub(now)+time.Second), func() {
		current := a.cx.WallTime().Local()
		if !current.Before(earliest) || current.Before(now) {
			a.rev.Update(func(i int) int { return i + 1 })
			a.extendMonths(now, current)
		}
		a.watchReminders()
	})
}
func (a *app) extendMonths(before, now time.Time) {
	for id, r := range a.reminders {
		if r.Repeat != monthly || r.next(before).Equal(r.next(now)) {
			continue
		}
		if n, ok := a.library.Get(id); !ok || n.Deleted {
			continue
		}
		// Leave already scheduled notifications alone. Replacing one near
		// its deadline could suppress delivery on some platforms.
		previous := a.plan(id, r, before)
		for _, n := range a.plan(id, r, now) {
			if len(previous) == 0 || n.At.After(previous[len(previous)-1].At) || now.Before(before) {
				_ = a.cx.ShowNotification(n, nil)
			}
		}
	}
}

func (a *app) setReminder(id string, r reminder) {
	if a.reminders == nil {
		a.alert(a.tr("本机提醒文件不可用，请检查 reminders.json。"))
		return
	}
	if a.scheduling || a.dir == "" {
		return
	}
	active := func() bool { n, ok := a.library.Get(id); return ok && !n.Deleted && a.saveError.GetUntracked() == "" }
	if !active() {
		a.alert(a.tr("请先确认备忘录已保存。"))
		return
	}
	old := a.reminders[id]
	if r == (reminder{}) {
		next := maps.Clone(a.reminders)
		delete(next, id)
		if a.saveReminders(next) {
			a.closeExcept(id, old, nil)
			if a.folder.Get() == "@reminders" {
				a.filter("@reminders")
			} else {
				a.screen.Set("editor")
			}
		}
		return
	}
	now := a.cx.WallTime().Local()
	if !r.valid() || !r.next(now).After(now) {
		a.alert(a.tr("请选择未来的时间。"))
		return
	}
	if !a.cx.Env().CanScheduleNotifications() {
		a.alert(a.tr("系统通知服务不可用，请检查设备设置。"))
		return
	}
	a.scheduling = true
	a.cx.RequestNotificationPermission(func(p c.NotificationPermission) {
		if p != c.NotificationsGranted {
			a.scheduling = false
			a.alert(a.tr("未获通知权限。请在系统设置中允许 AllNotes 发送通知。"))
			return
		}
		plan := a.plan(id, r, a.cx.WallTime().Local())
		// One logical rule may require multiple OS requests. Keep the previous
		// rule until all are accepted, and restore overlapping slots on failure.
		rollback := func() {
			a.scheduling = false
			a.closeExcept(id, r, nil)
			if n, ok := a.library.Get(id); ok && !n.Deleted {
				for _, note := range a.plan(id, a.reminders[id], a.cx.WallTime().Local()) {
					_ = a.cx.ShowNotification(note, nil)
				}
			}
		}
		var submit func(int)
		submit = func(i int) {
			if !active() || len(plan) == 0 || i < len(plan) && !plan[i].At.After(a.cx.WallTime()) {
				rollback()
				a.alert(a.tr("备忘录或时间已失效，请重新选择。"))
				return
			}
			if i == len(plan) {
				next := maps.Clone(a.reminders)
				next[id] = r
				if !a.saveReminders(next) {
					rollback()
					return
				}
				a.scheduling = false
				a.closeExcept(id, old, plan)
				if a.screen.Get() == "reminder" && a.selected.Get() == id {
					a.screen.Set("editor")
				}
				return
			}
			err := a.cx.ShowNotification(plan[i], func(ok bool) {
				if !ok {
					rollback()
					a.alert(a.tr("系统未接受此提醒，请检查通知权限或待处理提醒数量。"))
					return
				}
				submit(i + 1)
			})
			if err != nil {
				rollback()
				a.alert(a.tr("系统提醒请求无效。"))
			}
		}
		submit(0)
	})
}
