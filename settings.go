package main

import (
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep form controls and their drafts scoped to one visit to Settings, not
// one tab. The header stays accessible when a long form or keyboard is open.
func (a *app) settings(cx *c.Scope) c.Node {
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemOn})
	tab := c.NewSignal(cx, a.settingsTab)
	if tab.GetUntracked() == "" {
		tab.Set("general")
	}
	storage := a.storageSettings(cx)
	return c.Dynamic(func(cx *c.Scope) c.Node {
		t := palette(cx)
		options := func() []ui.Option[string] {
			opts := []ui.Option[string]{
				{Value: "general", Label: a.tr("通用"), TestID: "通用"},
				{Value: "sync", Label: a.tr("存储与同步"), TestID: "存储与同步"},
				{Value: "about", Label: a.tr("关于"), TestID: "关于"},
			}
			if cx.Env().Desktop() && cx.Env().Window().Width >= 500 {
				opts[0].Icon, opts[1].Icon, opts[2].Icon = l.Settings2, l.Cloud, l.Info
			}
			return opts
		}
		bar := c.HStack(rowStyle(56, 4).Merge(c.Style{Padding: c.Symmetric(0, 8)}),
			tool(a.tr("返回"), l.ChevronLeft, t.ink, func() { a.back() }), label(a.tr("设置"), 20, t.ink, true), c.Spacer(), minimizeButton(cx, t))
		tabs := ui.Tabs[string]{OptionsFunc: options, Value: tab.Get, OnChange: tab.Set, Label: a.tr("设置分类"), Equal: true, Size: ui.SizeLarge,
			Style: c.Style{Width: c.Pct(100), MaxWidth: c.Pt(470), AlignSelf: c.AlignCenter}}

		general := c.Group{settingsGroup(t, "", a.languageRow(t), a.appearanceRow(t)), a.updates.view(t), a.startupSettings(cx, t), a.spotlightSettings(t)}
		if !cx.Env().Desktop() {
			general = append(general, settingsGroup(t, a.tr("笔记库"), ui.FormRow{Title: a.tr("存储与同步"), DetailFunc: a.syncStatus, Leading: icon(l.Cloud, 20, t.muted), OnPress: func() { tab.Set("sync") }, TestID: "打开同步设置"}))
		}
		content := c.Dynamic(func(*c.Scope) c.Node {
			var page c.Node
			switch tab.Get() {
			case "sync":
				page = storage
			case "about":
				page = a.about(t)
			default:
				page = general
			}
			return c.Scroll{Style: c.Style{FlexGrow: 1}, Children: []c.Node{c.VStack(c.Style{Width: c.Pct(100), MaxWidth: c.Pt(676), AlignSelf: c.AlignCenter, Padding: c.Symmetric(22, 16), Gap: 20}, page)}}
		})
		return c.VStack(c.Style{FlexGrow: 1, Background: t.side},
			c.VStack(c.Style{Width: c.Pct(100), MaxWidth: c.Pt(676), AlignSelf: c.AlignCenter, Padding: c.Edges{Left: 12, Right: 12, Bottom: 12}}, bar, tabs), content)
	})
}

func settingsGroup(t theme, title string, rows ...c.Node) c.Node {
	return ui.FormSection{Title: title, CardStyle: c.Style{Background: t.paper, BorderWidth: 0.5, BorderColor: t.line, CornerRadius: 13}, Children: rows}
}

func settingRow(t theme, title string, g glyph, control c.Node) ui.FormRow {
	return ui.FormRow{Title: title, MinHeight: 50, Leading: icon(g, 18, t.muted), Control: control,
		TitleStyle: c.Style{FontSize: 15, LineHeight: 21}, DetailStyle: c.Style{FontSize: 13, LineHeight: 18, Color: t.muted}}
}

func (a *app) about(t theme) c.Node {
	link := func(name string, g glyph, action func()) c.Node {
		row := settingRow(t, name, g, nil)
		row.OnPress, row.TestID = action, name
		return row
	}
	var quit c.Node
	if a.cx.Env().Desktop() {
		quit = ui.Button{Text: a.tr("退出 AllNotes"), TestID: "退出 AllNotes", Variant: ui.ButtonSecondary, OnPress: a.cx.RequestQuit, Style: c.Style{AlignSelf: c.AlignCenter}}
	}
	return c.Group{
		c.VStack(c.Style{AlignItems: c.AlignCenter, Gap: 6, Padding: c.Symmetric(16, 0)},
			c.Image{Source: c.ImageSource{Data: logo}, Style: c.Style{Width: c.Pt(76), Height: c.Pt(76)}},
			label("AllNotes", 22, t.ink, true), label(a.updates.version(), 14, t.muted, false)),
		settingsGroup(t, "", link(a.tr("下载与安装"), l.Download, func() { a.cx.OpenURL("https://2sb.org/allnotes/#download", nil) }),
			link(a.tr("使用与安装指南"), l.BookOpenText, func() { a.cx.OpenURL("https://github.com/logdns/AllNotes/blob/main/docs/PACKAGES.md", nil) }),
			link(a.tr("源代码"), l.Code, func() { a.cx.OpenURL("https://github.com/logdns/AllNotes", nil) }),
			link(a.tr("反馈问题"), l.MessageSquare, func() { a.cx.OpenURL("https://github.com/logdns/AllNotes/issues", nil) }),
			link(a.tr("MIT 开源许可"), l.BookOpen, func() { a.alert(license) }), link("Buy Me a Coffee", l.Coffee, func() { a.cx.OpenURL("https://buymeacoffee.com/logdns", nil) })), quit,
	}
}
