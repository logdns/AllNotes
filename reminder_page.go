package main

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (a *app) repeatTitle(k string) string {
	switch k {
	case daily:
		return a.tr("每天")
	case weekdays:
		return a.tr("工作日（周一至周五）")
	case weekends:
		return a.tr("周末")
	case weekly:
		return a.tr("每周")
	case monthly:
		return a.tr("每月")
	default:
		return a.tr("不重复")
	}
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
	initial := old.next(now()).Local()
	if !initial.After(now()) {
		initial = now().Add(30 * time.Minute)
	}
	value := c.NewSignal(cx, pickerDate(initial))
	repeat := c.NewSignal(cx, old.Repeat)
	days := c.NewSignal(cx, old.Days)
	day := c.NewSignal(cx, old.Day)
	if old.Repeat != weekly {
		days.Set(1 << initial.Weekday())
	}
	if old.Repeat != monthly {
		day.Set(initial.Day())
	}
	draft := func() (reminder, bool) {
		v := value.Get()
		if repeat.Get() == "" {
			at, ok := localTime(v, time.Local)
			return reminder{At: at}, ok
		}
		r := reminder{Repeat: repeat.Get(), Minute: v.Start.Hour()*60 + v.Start.Minute()}
		switch r.Repeat {
		case weekly:
			r.Days = days.Get()
		case monthly:
			r.Day = day.Get()
		}
		return r, r.valid()
	}
	validate := func() (reminder, string) {
		r, ok := draft()
		if !ok {
			if r.Repeat == weekly {
				return r, a.tr("请至少选择一天。")
			}
			return r, a.tr("该本地时间不存在，请重新选择。")
		}
		if !r.next(now()).After(now()) {
			return r, a.tr("请选择未来的时间。")
		}
		return r, ""
	}
	save := func() {
		r, msg := validate()
		if msg != "" {
			a.alert(msg)
			return
		}
		a.setReminder(id, r)
	}
	var options []ui.Option[string]
	for _, k := range []string{"", daily, weekdays, weekends, weekly, monthly} {
		name := a.repeatTitle(k)
		options = append(options, ui.Option[string]{Label: name, Value: k, TestID: name})
	}
	row := func(name string, field c.Node) c.Node {
		return c.HStack(rowStyle(48, 8).Merge(c.Style{JustifyContent: c.JustifySpaceBetween}), label(name, 15, t.ink, false), field)
	}
	hint := func(s string) c.Node {
		return c.Text{Content: s, Style: c.Style{FontSize: 14, Color: t.muted, LineHeight: 21}}
	}
	pickDate := func(v base.DateValue) {
		value.Set(v)
		if v.IsSet() {
			days.Set(1 << v.Start.Weekday())
			day.Set(v.Start.Day())
		}
	}
	preset := func(labelText string, next func(time.Time) time.Time) c.Node {
		return btn(labelText, func() { pickDate(pickerDate(next(now()))) }, c.Style{Background: t.soft, CornerRadius: 10, Padding: c.Symmetric(12, 14)}, label(labelText, 15, t.ink, false))
	}

	controls := c.Dynamic(func(*c.Scope) c.Node {
		if repeat.Get() == "" {
			return c.VStack(c.Style{Gap: 12},
				c.HStack(c.Style{Gap: 9, Wrap: c.Wrap}, preset(a.tr("10 分钟后"), func(d time.Time) time.Time { return d.Add(10 * time.Minute) }), preset(a.tr("1 小时后"), func(d time.Time) time.Time { return d.Add(time.Hour) }), preset(a.tr("明早 9 点"), func(d time.Time) time.Time {
					return time.Date(d.Year(), d.Month(), d.Day()+1, 9, 0, 0, 0, d.Location())
				})),
				ui.DatePicker{Label: a.tr("提醒日期与时间"), TimeLabel: a.tr("时间"), TimePrecision: base.TimeMinute, Value: value.Get, OnChange: pickDate, Style: c.Style{Width: c.Pct(100), Height: c.Pt(46)}},
			)
		}
		segment := func(name, key string, count int, hour bool) c.Node {
			opts := make([]ui.Option[int], count)
			for i := range opts {
				opts[i] = ui.Option[int]{Label: fmt.Sprintf("%02d", i), Value: i, TestID: fmt.Sprintf("%s-%d", key, i)}
			}
			return ui.Select[int]{Options: opts, TestID: key, Label: name, Style: c.Style{Width: c.Pt(76), Height: c.Pt(44)},
				Value: func() int {
					v := value.Get().Start
					if hour {
						return v.Hour()
					}
					return v.Minute()
				},
				OnChange: func(i int) {
					v := value.Get().Start
					h, m := v.Hour(), v.Minute()
					if hour {
						h = i
					} else {
						m = i
					}
					value.Set(base.DateValue{Start: base.NewDate(v.Year(), v.Month(), v.Day(), base.TimeOfDay{Hour: h, Minute: m})})
				}}
		}
		clock := c.HStack(rowStyle(44, 6), segment(a.tr("小时"), "hour", 24, true), label(":", 16, t.ink, true), segment(a.tr("分钟"), "minute", 60, false))
		fields := []c.Node{row(a.tr("时间"), clock)}
		switch repeat.Get() {
		case weekly:
			fields = append(fields, a.weekdayButtons(t, days))
		case monthly:
			opts := []ui.Option[int]{{Value: 0, Label: a.tr("最后一天"), TestID: "month-last"}}
			for d := 1; d <= 31; d++ {
				opts = append(opts, ui.Option[int]{Value: d, Label: fmt.Sprintf(a.tr("%d 日"), d), TestID: fmt.Sprintf("month-%d", d)})
			}
			fields = append(fields, row(a.tr("日期"), ui.Select[int]{Options: opts, Label: a.tr("日期"), TestID: "month-day", Value: day.Get, OnChange: day.Set, Style: c.Style{Width: c.Pct(68), Height: c.Pt(42)}}),
				hint(a.tr("当月没有所选日期时跳过该月。选「最后一天」可在每个月末提醒。")),
				hint(a.tr("系统预排接下来 6 次，请定期打开应用以续排。")))
		}
		return c.VStack(c.Style{Gap: 8}, fields...)
	})
	tick := c.NewSignal(cx, 0)
	var refresh func()
	refresh = func() {
		at := now()
		cx.AfterFunc(at.Truncate(time.Minute).Add(time.Minute).Sub(at), func() {
			tick.Update(func(v int) int { return v + 1 })
			refresh()
		})
	}
	refresh()
	preview := c.Dynamic(func(*c.Scope) c.Node {
		tick.Get()
		r, msg := validate()
		if msg != "" {
			return c.Text{Content: msg, Style: c.Style{Color: c.ColorDanger, FontSize: 14}}
		}
		return c.Text{Content: a.tr("下次提醒：") + a.dateTime(r.next(now())), Style: c.Style{Color: t.ink, FontSize: 15, FontWeight: c.FontWeightSemibold}}
	})
	message := a.tr("仅在此设备提醒。重复提醒使用本地时间，通知不显示笔记内容。")
	if cx.Env().OS() == c.OSLinux {
		message += a.tr(" Linux 需要应用保持运行。")
	}
	if cx.Env().OS() == c.OSAndroid {
		message += a.tr(" Android 省电策略可能延迟通知。")
	}
	kids := []c.Node{
		c.HStack(rowStyle(48, 6), tool(a.tr("返回笔记"), l.ChevronLeft, t.accent, func() { a.screen.Set("editor") }), label(a.tr("本机提醒"), 23, t.ink, true)),
		label(a.displayName(n), 18, t.ink, true),

		row(a.tr("重复"), ui.Select[string]{Label: a.tr("重复"), TestID: "repeat", Options: options, Value: repeat.Get, OnChange: repeat.Set, Style: c.Style{Width: c.Pct(73), Height: c.Pt(42)}}),
		controls, preview, hint(message),
		btn(a.tr("保存提醒"), save, c.Style{Height: c.Pt(46), Gap: 8, Background: t.chosen, CornerRadius: 10, JustifyContent: c.JustifyCenter}, icon(l.Bell, 18, t.ink), label(a.tr("保存提醒"), 16, t.ink, true)),
	}
	if old.valid() {
		kids = append(kids, label(a.tr("原提醒：")+a.dateTime(old.next(now())), 14, t.muted, false), btn(a.tr("取消提醒"), func() { a.setReminder(id, reminder{}) }, rowStyle(44, 8), icon(l.BellOff, 17, c.ColorDanger), label(a.tr("取消提醒"), 15, c.ColorDanger, false)))
	}
	return c.Scroll{Style: c.Style{FlexGrow: 1}, Children: []c.Node{c.VStack(c.Style{Width: c.Pct(100), MaxWidth: c.Pt(520), AlignSelf: c.AlignCenter, Padding: c.All(16), Gap: 14}, kids...)}}
}

func (a *app) weekdayButtons(t theme, days *c.Signal[uint8]) c.Node {
	names := []string{a.tr("周日"), a.tr("周一"), a.tr("周二"), a.tr("周三"), a.tr("周四"), a.tr("周五"), a.tr("周六")}
	return c.Dynamic(func(*c.Scope) c.Node {
		var buttons []c.Node
		for i := 1; i <= 7; i++ {
			d := i % 7
			bit := uint8(1 << d)
			on := days.Get()&bit != 0
			bg := t.soft
			if on {
				bg = t.chosen
			}
			style := c.Style{FlexGrow: 1, FlexBasis: c.Pt(0), Height: c.Pt(50), CornerRadius: 10, Background: bg, JustifyContent: c.JustifyCenter}
			b := btn(names[d], func() { days.Set(days.Get() ^ bit) }, style, label(names[d], 13, t.ink, on))
			b.Pressed = func() bool { return on }
			b.Style.Direction = c.Column
			if on {
				b.Style.Hover = nil // Keep the selected color under the pointer.
				b.Children = append(b.Children, icon(l.Check, 14, t.ink))
			}
			buttons = append(buttons, b)
		}
		return c.HStack(c.Style{Gap: 4}, buttons...)
	})
}
