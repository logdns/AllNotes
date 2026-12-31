package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
)

type theme struct{ paper, side, soft, line, ink, muted, accent, highlight, chosen c.Color }

func palette(cx *c.Scope) theme {
	rgb := c.RGB
	if cx.Env().Dark() {
		return theme{rgb(0x1e1e20), rgb(0x262629), rgb(0x36363a), rgb(0x414144), rgb(0xf4f4f6), rgb(0xb1b1b9), rgb(0xffc341), rgb(0x574622), rgb(0x71561d)}
	}
	return theme{rgb(0xffffff), rgb(0xf4f4f6), rgb(0xededf0), rgb(0xe6e6e9), rgb(0x202024), rgb(0x6c6c73), rgb(0xd89300), rgb(0xf7ebcf), rgb(0xffe69b)}
}

type glyph func() *c.SVG

func icon(g glyph, size c.Points, ink c.Color) c.Icon {
	return c.Icon{SVG: g(), Style: c.Style{Width: c.Pt(size), Height: c.Pt(size), Color: ink}}
}
func label(s string, size c.Points, ink c.Color, bold bool) c.Text {
	st := c.Style{FontSize: size, Color: ink}
	if bold {
		st.FontWeight = c.FontWeightSemibold
	}
	return c.Text{Content: s, MaxLines: 1, Style: st}
}
func rowStyle(h, gap c.Points) c.Style {
	return c.Style{Height: c.Pt(h), AlignItems: c.AlignCenter, Gap: gap}
}
func btn(name string, fn func(), style c.Style, children ...c.Node) c.View {
	return pressable(name, func(c.PressEvent) { fn() }, style, children...)
}
func pressable(name string, fn func(c.PressEvent), style c.Style, children ...c.Node) c.View {
	style.Direction = c.Row
	style.AlignItems = c.AlignCenter
	style.Hover = &c.Style{Background: c.RGBA(0x888888, .12)}
	style.Active = &c.Style{Background: c.RGBA(0x888888, .22)}
	return c.View{Role: c.RoleButton, Label: name, TestID: name, Style: style, Children: children, OnPress: fn}
}
func tool(name string, g glyph, ink c.Color, fn func()) c.Node {
	v := btn(name, fn, c.Style{Width: c.Pt(40), Height: c.Pt(44), JustifyContent: c.JustifyCenter, CornerRadius: 9}, icon(g, 19, ink))
	v.Tooltip = c.Text{Content: name, Style: c.Style{FontSize: 13, Background: c.ColorSurface, Color: c.ColorText, Padding: c.Symmetric(5, 9), CornerRadius: 6}}
	return v
}
func divider(t theme) c.Node {
	return c.View{Style: c.Style{Height: c.Pt(1), Background: t.line, Margin: c.Symmetric(10, 10)}}
}
func pane(t theme, w c.Points, mobile bool) c.Style {
	s := c.Style{Width: c.Pt(w), Background: t.paper, Borders: c.Edges{Right: 1}, BorderColor: t.line}
	if mobile {
		s.Width = c.Pct(100)
		s.Borders = c.Edges{}
		s.FlexGrow = 1
	}
	return s
}
func section(s string, t theme) c.Node {
	return c.HStack(rowStyle(34, 6).Merge(c.Style{Padding: c.Symmetric(0, 12)}), label(s, 13, t.muted, true))
}
func (a *app) folders(t theme, mobile bool) c.Node {
	box := pane(t, 224, mobile)
	box.Background = t.side
	title := c.HStack(rowStyle(62, 10).Merge(c.Style{Padding: c.Symmetric(0, 20)}),
		c.Image{Source: c.ImageSource{Data: logo}, Style: c.Style{Width: c.Pt(30), Height: c.Pt(30)}}, label("AllNotes", 21, t.ink, true), c.Spacer(),
		tool(a.tr("设置"), l.Settings, t.muted, a.openSettings))
	items := c.Dynamic(func(*c.Scope) c.Node {
		a.rev.Get()
		counts := map[string]int{}
		var tags []string
		for _, n := range a.library.Notes {
			if n.Deleted {
				counts["@trash"]++
				continue
			}
			counts[""]++
			counts[n.Folder]++
			if _, ok := a.reminders[n.ID]; ok {
				counts["@reminders"]++
			}
			if n.Pinned {
				counts["@pin"]++
			}
			for _, w := range strings.Fields(n.Text) {
				if strings.HasPrefix(w, "#") && len(w) > 1 && !slices.Contains(tags, w) {
					tags = append(tags, w)
				}
			}
		}
		item := func(f, name string, g glyph) c.Node {
			on := a.folder.Get() == f
			st := rowStyle(40, 10).Merge(c.Style{Padding: c.Symmetric(0, 12), CornerRadius: 9})
			if mobile {
				st.Height = c.Pt(48)
			}
			if on {
				st.Background = t.highlight
			}
			title := label(name, 15, t.ink, on)
			title.Style.FlexGrow = 1
			return btn(name, func() { a.filter(f) }, st, icon(g, 18, t.accent), title, label(fmt.Sprint(counts[f]), 14, t.muted, false))
		}
		kids := []c.Node{section(a.tr("我的备忘录"), t), item("", a.tr("全部备忘录"), l.Notebook), item("@pin", a.tr("已置顶"), l.Pin)}
		if a.dir != "" {
			kids = append(kids, item("@reminders", a.tr("提醒"), l.Bell))
		}
		kids = append(kids, section(a.tr("文件夹"), t))
		for _, name := range a.library.Folders {
			kids = append(kids, item(name, name, l.Folder))
		}
		kids = append(kids, divider(t), item("@trash", a.tr("最近删除"), l.Trash))
		if len(tags) > 0 {
			slices.Sort(tags)
			chips := []c.Node{}
			for _, tag := range tags {
				bg := t.soft
				if tag == a.folder.Get() {
					bg = t.chosen
				}
				chips = append(chips, btn(tag, func() { a.filter(tag) }, c.Style{Padding: c.Symmetric(6, 9), CornerRadius: 7, Background: bg}, label(tag, 13, t.ink, false)))
			}
			kids = append(kids, section(a.tr("标签"), t), c.HStack(c.Style{Wrap: c.Wrap, Gap: 7, Padding: c.Symmetric(0, 10)}, chips...))
		}
		return c.VStack(c.Style{}, kids...)
	})
	create := c.Func(func(cx *c.Scope) c.Node {
		adding := c.NewSignal(cx, false)
		text := c.NewSignal(cx, "")
		done := func() {
			name := strings.TrimSpace(text.Get())
			if name == "" || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "@") || slices.Contains(a.library.Folders, name) {
				a.alert(a.tr("请使用不重复的文件夹名，不能以 # 或 @ 开头。"))
				return
			}
			a.library.AddFolder(name)
			if a.persist() {
				a.autoSync()
			}
			adding.Set(false)
			a.filter(name)
		}
		return c.Dynamic(func(*c.Scope) c.Node {
			if adding.Get() {
				return c.HStack(rowStyle(46, 0), c.Input{Label: a.tr("文件夹名称"), AutoFocus: true, Value: text.Get, OnChange: text.Set, OnSubmit: func(string) { done() }, Style: c.Style{FlexGrow: 1, FontSize: 15, Color: t.ink}}, tool(a.tr("完成"), l.Check, t.accent, done), tool(a.tr("取消"), l.X, t.muted, func() { adding.Set(false) }))
			}
			return btn(a.tr("新建文件夹"), func() { text.Set(""); adding.Set(true) }, rowStyle(44, 10).Merge(c.Style{Padding: c.Symmetric(0, 10), CornerRadius: 8}), icon(l.CirclePlus, 18, t.accent), label(a.tr("新建文件夹"), 15, t.ink, false))
		})
	})
	return c.VStack(box, title, c.Scroll{Style: c.Style{FlexGrow: 1, Padding: c.Symmetric(4, 10)}, Children: []c.Node{items}},
		c.VStack(c.Style{Padding: c.Symmetric(7, 12), Borders: c.Edges{Top: 1}, BorderColor: t.line}, create,
			btn(a.tr("存储与同步"), func() { a.showSettings("sync") }, rowStyle(42, 10).Merge(c.Style{Padding: c.Symmetric(0, 10), CornerRadius: 8}),
				icon(l.HardDrive, 17, t.muted), c.Text{ContentFunc: a.syncStatus, MaxLines: 1, Style: c.Style{FlexGrow: 1, FontSize: 13, Color: t.muted}}, icon(l.ChevronRight, 14, t.muted))))
}

func (a *app) list(t theme, mobile bool) c.Node {
	toggle := func() {
		a.selection.Set(nil)
		if a.narrow.Get() {
			a.screen.Set("folders")
		} else {
			a.sidebar.Set(!a.sidebar.Get())
		}
	}
	heading := c.Text{ContentFunc: func() string {
		switch f := a.folder.Get(); f {
		case "":
			return a.tr("全部备忘录")
		case "@pin":
			return a.tr("已置顶")
		case "@reminders":
			return a.tr("提醒")
		case "@trash":
			return a.tr("最近删除")
		default:
			return f
		}
	}, MaxLines: 1, Style: c.Style{FontSize: 19, FontWeight: c.FontWeightBold, Color: t.ink, FlexGrow: 1}}
	search := c.HStack(rowStyle(36, 7).Merge(c.Style{Margin: c.Edges{Left: 15, Right: 15, Bottom: 12}, Padding: c.Symmetric(0, 10), Background: t.soft, CornerRadius: 10}),
		icon(l.Search, 16, t.muted), c.Input{Ref: &a.search, Role: c.RoleSearchField, ReturnKeyType: c.ReturnKeySearch, NoAutoCorrect: true, OnSubmit: func(string) {
			if a.selection.Get() == nil && a.selected.Get() != "" {
				a.screen.Set("editor")
				a.cx.DismissKeyboard()
			}
		}, Label: a.tr("搜索备忘录"), Placeholder: a.tr("搜索备忘录"), Value: a.query.Get, TestID: "search",
			Style: c.Style{FlexGrow: 1, FontSize: 14, Color: t.ink}, OnChange: a.searchNotes},
		c.Dynamic(func(*c.Scope) c.Node {
			if a.query.Get() != "" {
				return btn(a.tr("清除搜索"), func() { a.searchNotes("") }, rowStyle(32, 0), icon(l.CircleX, 16, t.muted))
			}
			if !mobile {
				return label(a.cx.KeyLabel("mod+k"), 13, t.muted, false)
			}
			return nil
		}))
	rows := c.Dynamic(func(*c.Scope) c.Node {
		var kids []c.Node
		group := ""
		now := a.cx.WallTime().Local()
		for _, n := range a.visible() {
			day, stamp := a.when(now, n.Edited)
			if a.folder.Get() == "@reminders" {
				day = a.tr("待提醒")
				at := a.reminders[n.ID].next(now)
				if !at.After(now) {
					day = a.tr("已到期")
				}
				stamp = at.Local().Format(languages[languageIndex(a.cx.Env().Locale())].short + " 15:04")
			} else if n.Pinned && !n.Deleted {
				day = a.tr("已置顶")
			}
			if day != group {
				group = day
				var parts []c.Node
				if day == a.tr("已置顶") {
					parts = append(parts, icon(l.Pin, 14, t.accent))
				}
				kids = append(kids, c.HStack(rowStyle(33, 6).Merge(c.Style{Padding: c.Symmetric(0, 12)}), append(parts, label(day, 13, t.muted, true))...))
			}
			kids = append(kids, a.noteRow(t, n, stamp, !mobile && n.ID == a.selected.Get()))
		}
		if len(kids) == 0 {
			msg := a.tr("暂无备忘录")
			if a.query.Get() != "" {
				msg = a.tr("未找到匹配的备忘录")
			}
			kids = append(kids, section(msg, t))
		}
		return c.VStack(c.Style{Padding: c.Symmetric(0, 10)}, kids...)
	})
	header := c.Dynamic(func(cx *c.Scope) c.Node {
		style := rowStyle(62, 2).Merge(c.Style{Padding: c.Symmetric(0, 9)})
		if sel := a.selection.Get(); sel != nil {
			return a.selectionHeader(cx, t, style, sel)
		}
		var create c.Node
		if a.folder.Get() != "@trash" {
			create = tool(a.tr("新建备忘录"), l.SquarePen, t.accent, a.create)
		}
		return c.HStack(style, tool(a.tr("文件夹"), l.PanelLeft, t.accent, toggle), heading,
			tool(a.tr("选择备忘录"), l.ListChecks, t.muted, a.beginSelection), create)
	})
	var actions c.Node
	if mobile {
		actions = c.Dynamic(func(*c.Scope) c.Node {
			if a.selection.Get() == nil {
				return nil
			}
			return a.selectionActions(t, true)
		})
	}
	return c.VStack(pane(t, 286, mobile), header, search, c.Scroll{Style: c.Style{FlexGrow: 1}, Children: []c.Node{rows}}, actions)
}

func (a *app) when(now, timeOf time.Time) (string, string) {
	date := timeOf.Local()
	lang := languages[languageIndex(a.cx.Env().Locale())]
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !date.Before(day):
		return a.tr("今天"), date.Format("15:04")
	case !date.Before(day.AddDate(0, 0, -1)):
		return a.tr("昨天"), date.Format("15:04")
	case !date.Before(day.AddDate(0, 0, -6)):
		return a.tr("最近 7 天"), date.Format(lang.short)
	default:
		return date.Format(lang.month), date.Format(lang.short)
	}
}

func (a *app) noteRow(t theme, n book.Note, stamp string, on bool) c.Node {
	sel := a.selection.Get()
	if sel != nil {
		on = sel.has(n)
	}
	preview := strings.Join(strings.Fields(n.Text), " ")
	if preview == "" {
		preview = a.tr("无附加文本")
	}
	st := rowStyle(91, 8).Merge(c.Style{CornerRadius: 11, Padding: c.Symmetric(10, 13)})
	if !on {
		st.Borders = c.Edges{Bottom: 0.5}
		st.BorderColor = t.line
		st.CornerRadius = 0
	}
	if on {
		st.Background = t.chosen
	}
	desc := label(preview, 14, t.muted, false)
	desc.Style.FlexGrow = 1
	parts := []c.Node{c.VStack(c.Style{FlexGrow: 1, FlexBasis: c.Pt(0), Gap: 5},
		a.noteTitle(n, t),
		c.HStack(c.Style{Gap: 7, AlignItems: c.AlignCenter}, label(stamp, 13, t.muted, false), desc),
		c.HStack(c.Style{Gap: 5, AlignItems: c.AlignCenter}, icon(l.Folder, 14, t.accent), label(n.Folder, 13, t.muted, false)))}
	if strings.Contains(n.Body, "allnotes:kyoto") {
		parts = append(parts, c.Image{Source: c.ImageSource{Data: kyoto}, ResizeMode: c.Cover, Style: c.Style{Width: c.Pt(54), Height: c.Pt(54), CornerRadius: 8}})
	}
	if sel != nil {
		mark := icon(l.Circle, 20, t.muted)
		if on {
			mark = icon(l.CircleCheck, 20, t.ink)
		}
		parts = append([]c.Node{mark}, parts...)
	}
	row := pressable(a.displayName(n), func(e c.PressEvent) { a.pressNote(n, e.Modifiers) }, st, parts...)
	if on {
		row.Style.Hover = nil
	}
	row.OnLongPress = func(c.PressEvent) {
		if a.selection.GetUntracked() == nil {
			a.beginSelection()
		}
		a.pressNote(n, c.Modifiers{})
	}
	if sel != nil {
		row.Role = c.RoleCheckbox
		row.Checked = func() bool { return on }
	}
	return row
}
