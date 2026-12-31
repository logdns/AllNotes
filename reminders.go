package main

import (
	"maps"
	"path/filepath"
	"time"

	"allnotes/internal/book"
	"github.com/nsgo-dev/nsgo/base"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (a *app) saveReminders(next map[string]time.Time) bool {
	if err := book.Save(filepath.Join(a.dir, "reminders.json"), next); err != nil {
		a.alert(a.tr("无法保存本机提醒：") + err.Error())
		return false
	}
	a.reminders = next
	a.rev.Update(func(i int) int { return i + 1 })
	return true
}

func (a *app) pruneReminders() {
	if len(a.reminders) == 0 {
		return
	}
	live := map[string]bool{}
	for _, n := range a.library.Notes {
		if !n.Deleted {
			live[n.ID] = true
		}
	}
	var next map[string]time.Time
	for id := range a.reminders {
		if !live[id] {
			if next == nil {
				next = maps.Clone(a.reminders)
			}
			delete(next, id)
			a.cx.CloseNotification(systemID(id))
		}
	}
	if next != nil {
		a.saveReminders(next)
	}
}

func (a *app) notification(id string, at time.Time) c.Notification {
	return c.Notification{ID: systemID(id), Title: "AllNotes", Body: a.tr("有一条备忘录提醒，请打开查看。"), At: at}
}

func (a *app) rearm() {
	a.cx.NotificationPermission(func(p c.NotificationPermission) {
		if p != c.NotificationsGranted || !a.cx.Env().CanScheduleNotifications() {
			return
		}
		for id, at := range a.reminders {
			if at.After(a.cx.WallTime()) {
				_ = a.cx.ShowNotification(a.notification(id, at), nil)
			}
		}
	})
}

func (a *app) setReminder(id string, at time.Time) {
	if a.reminders == nil {
		a.alert(a.tr("本机提醒文件不可用，请检查 reminders.json。"))
		return
	}
	if a.scheduling || a.dir == "" {
		return
	}
	active := func() bool { n, ok := a.library.Get(id); return ok && !n.Deleted }
	if !active() || a.saveError.Get() != "" {
		a.alert(a.tr("请先确认备忘录已保存。"))
		return
	}
	if at.IsZero() {
		next := maps.Clone(a.reminders)
		delete(next, id)
		if a.saveReminders(next) {
			a.cx.CloseNotification(systemID(id))
			if a.folder.Get() == "@reminders" {
				a.filter("@reminders")
			} else {
				a.screen.Set("editor")
			}
		}
		return
	}
	if !at.After(a.cx.WallTime()) {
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
		if !active() || !at.After(a.cx.WallTime()) {
			a.scheduling = false
			a.alert(a.tr("备忘录或时间已失效，请重新选择。"))
			return
		}
		err := a.cx.ShowNotification(a.notification(id, at), func(ok bool) {
			a.scheduling = false
			if !ok {
				a.alert(a.tr("系统未接受此提醒，请检查通知权限或待处理提醒数量。"))
				return
			}
			if !active() {
				a.cx.CloseNotification(systemID(id))
				return
			}
			next := maps.Clone(a.reminders)
			next[id] = at
			if !a.saveReminders(next) {
				a.cx.CloseNotification(systemID(id))
				if previous := a.reminders[id]; previous.After(a.cx.WallTime()) {
					_ = a.cx.ShowNotification(a.notification(id, previous), nil)
				}
				return
			}
			if a.screen.Get() == "reminder" && a.selected.Get() == id {
				a.screen.Set("editor")
			}
		})
		if err != nil {
			a.scheduling = false
			a.alert(a.tr("系统提醒请求无效。"))
		}
	})
}

// NSGo DatePicker uses UTC as a civil-date container, not a UTC instant.
func pickerDate(t time.Time) base.DateValue {
	return base.DateValue{Start: base.NewDate(t.Year(), t.Month(), t.Day(), base.TimeOfDay{Hour: t.Hour(), Minute: t.Minute()})}
}
func localTime(d base.DateValue, loc *time.Location) (time.Time, bool) {
	x := d.Start
	t := time.Date(x.Year(), x.Month(), x.Day(), x.Hour(), x.Minute(), 0, 0, loc)
	return t, d.IsSet() && pickerDate(t).Start.Equal(x)
}

func (a *app) reminderPage(cx *c.Scope, t theme) c.Node {
	id := a.selected.GetUntracked()
	n, ok := a.library.Get(id)
	if !ok || n.Deleted {
		return tool(a.tr("返回"), l.ChevronLeft, t.accent, func() { a.screen.Set("list") })
	}
	now := func() time.Time { return cx.WallTime().Local() }
	old := a.reminders[id]
	initial := old.Local()
	if old.IsZero() || !old.After(now()) {
		initial = now().Add(30 * time.Minute)
	}
	value := c.NewSignal(cx, pickerDate(initial))
	preset := func(labelText string, next func(time.Time) time.Time) c.Node {
		return btn(labelText, func() { value.Set(pickerDate(next(now()))) }, c.Style{Background: t.soft, CornerRadius: 10, Padding: c.Symmetric(12, 14)}, label(labelText, 15, t.ink, false))
	}
	save := func() {
		at, valid := localTime(value.Get(), time.Local)
		if !valid {
			a.alert(a.tr("该本地时间不存在，请重新选择。"))
			return
		}
		a.setReminder(id, at)
	}
	message := a.tr("仅此设备提醒一次，通知不显示笔记标题和正文。以设备当前时区设置。")
	if cx.Env().OS() == c.OSLinux {
		message += a.tr(" Linux 需要应用保持运行。")
	}
	if cx.Env().OS() == c.OSAndroid {
		message += a.tr(" Android 省电策略可能延迟通知。")
	}
	kids := []c.Node{
		c.HStack(rowStyle(48, 6), tool(a.tr("返回笔记"), l.ChevronLeft, t.accent, func() { a.screen.Set("editor") }), label(a.tr("本机提醒"), 23, t.ink, true)),
		label(a.displayName(n), 18, t.ink, true),
		c.HStack(c.Style{Gap: 9, Wrap: c.Wrap}, preset(a.tr("10 分钟后"), func(d time.Time) time.Time { return d.Add(10 * time.Minute) }), preset(a.tr("1 小时后"), func(d time.Time) time.Time { return d.Add(time.Hour) }), preset(a.tr("明早 9 点"), func(d time.Time) time.Time {
			return time.Date(d.Year(), d.Month(), d.Day()+1, 9, 0, 0, 0, d.Location())
		})),
		ui.DatePicker{Label: a.tr("提醒日期与时间"), TimeLabel: a.tr("时间"), TimePrecision: base.TimeMinute, Value: value.Get, OnChange: value.Set, Style: c.Style{Width: c.Pct(100), Height: c.Pt(46)}},
		c.Text{Content: message, Style: c.Style{FontSize: 14, Color: t.muted, LineHeight: 22}},
		btn(a.tr("保存提醒"), save, c.Style{Height: c.Pt(46), Gap: 8, Background: t.chosen, CornerRadius: 10, JustifyContent: c.JustifyCenter}, icon(l.Bell, 18, t.ink), label(a.tr("保存提醒"), 16, t.ink, true)),
	}
	if !old.IsZero() {
		kids = append(kids, label(a.tr("原提醒：")+a.dateTime(old), 14, t.muted, false), btn(a.tr("取消提醒"), func() { a.setReminder(id, time.Time{}) }, rowStyle(44, 8), icon(l.BellOff, 17, c.ColorDanger), label(a.tr("取消提醒"), 15, c.ColorDanger, false)))
	}
	return c.Scroll{Style: c.Style{FlexGrow: 1}, Children: []c.Node{c.VStack(c.Style{Width: c.Pct(100), MaxWidth: c.Pt(520), AlignSelf: c.AlignCenter, Padding: c.All(24), Gap: 18}, kids...)}}
}
