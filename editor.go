package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"allnotes/internal/book"
	"github.com/nsgo-dev/nsgo/base"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	controls "github.com/nsgo-dev/nsgo/ui/richeditor"
)

func (a *app) editor(t theme) c.Node {
	return c.Dynamic(func(*c.Scope) c.Node {
		if a.selection.Get() != nil {
			return a.selectionPane(t)
		}
		a.reload.Get()
		id := a.selected.Get()
		n, ok := a.library.Get(id)
		if !ok {
			return c.VStack(c.Style{FlexGrow: 1, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, Gap: 16},
				icon(l.Notebook, 44, t.accent), label(a.tr("未选择备忘录"), 18, t.muted, false), btn(a.tr("写一条备忘录"), a.create, c.Style{Padding: c.Symmetric(10, 18), CornerRadius: 10, Background: t.chosen}, label(a.tr("写一条备忘录"), 15, t.ink, true)))
		}
		return c.Func(func(cx *c.Scope) c.Node { return a.document(cx, t, n) })
	})
}

func (a *app) document(cx *c.Scope, t theme, n book.Note) c.Node {
	doc, err := newSession(n.Body, "")
	if err != nil {
		return c.Text{Content: a.tr("无法打开原文：") + err.Error(), Style: c.Style{FlexGrow: 1, Color: t.ink}}
	}
	read := a.reading.GetUntracked()
	doc.SetEditable(!read && !n.Deleted)
	id := n.ID
	title := c.NewSignal(cx, n.Title)
	current := func() book.Note { a.rev.Get(); v, _ := a.library.Get(id); return v }
	before := doc.State().Doc
	cx.Cleanup(doc.Subscribe(func(state *rich.State, _ []*rich.Transaction) {
		if before == state.Doc {
			return
		}
		before = state.Doc
		a.edit(id, func(note *book.Note) { note.Body = doc.JSON(); note.Text = doc.Text() })
	}))
	var tools []c.Node
	var format c.Node
	if read {
		tools = append(tools, btn(a.tr("退出阅读"), a.backToEditor, rowStyle(44, 6), icon(l.ChevronLeft, 20, t.accent), label(a.tr("退出阅读"), 15, t.ink, true)))
	} else if a.compact.GetUntracked() {
		tools = append(tools, tool(a.tr("返回列表"), l.ChevronLeft, t.accent, func() { a.screen.Set("list") }))
	}
	if n.Deleted {
		tools = append(tools, btn(a.tr("恢复备忘录"), func() {
			a.edit(id, func(note *book.Note) { note.Deleted = false })
			a.filter("")
		}, rowStyle(44, 6), icon(l.RotateCcw, 18, t.accent), label(a.tr("恢复备忘录"), 15, t.ink, true)))
	} else if !read {
		tools = append(tools, c.Dynamic(func(*c.Scope) c.Node {
			on := current().Pinned
			ink, name := t.muted, a.tr("置顶")
			if on {
				ink, name = t.accent, a.tr("取消置顶")
			}
			return tool(name, l.Pin, ink, func() {
				a.edit(id, func(note *book.Note) { note.Pinned = !note.Pinned })
				if a.folder.Get() == "@pin" && on {
					a.selectFirst()
				}
			})
		}), tool(a.tr("移到最近删除"), l.Trash, t.muted, func() {
			a.edit(id, func(note *book.Note) { note.Deleted = true; note.Pinned = false })
			a.selectFirst()
			a.screen.Set("list")
		}))
		b := func(g glyph, name, cmd, active string, args rich.Attrs) c.Node {
			return controls.ToolbarButton{Icon: g, Label: name, Command: cmd, Active: active, Args: args, Style: c.Style{Width: c.Pt(36), Height: c.Pt(40), Color: t.muted, CornerRadius: 8}}
		}
		bar := controls.Toolbar{Editor: doc, Label: a.tr("文本格式"), Style: c.Style{Background: t.paper, BorderColor: t.paper, Padding: c.All(1), Gap: 1},
			Children: []c.Node{b(l.Undo2, a.tr("撤销"), "undo", "", nil), b(l.Redo2, a.tr("重做"), "redo", "", nil),
				b(l.Heading2, a.tr("小标题"), "toggleHeading", "heading", rich.Attrs{"level": 2}),
				b(l.Bold, a.tr("粗体"), "toggleBold", "bold", nil), b(l.Highlighter, a.tr("高亮"), "toggleHighlight", "highlight", nil),
				b(l.ListChecks, a.tr("核对清单"), "toggleTaskList", "taskList", nil), b(l.Table, a.tr("插入表格"), "insertTable", "", rich.Attrs{"rows": 3, "cols": 3, "withHeaderRow": true}),
				b(l.TextQuote, a.tr("引用"), "toggleBlockquote", "blockquote", nil)}}
		strip := c.Scroll{Horizontal: true, HideIndicator: true, Style: c.Style{FlexGrow: 1, FlexBasis: c.Pt(0), Height: c.Pt(44)}, Children: []c.Node{bar, tool(a.tr("插入图片"), l.Image, t.muted, func() {
			cx.PickImages(c.PickOptions{MaxDimension: 1600}, func(files []c.PickedFile) {
				if cx.Disposed() || len(files) == 0 {
					return
				}
				a.insertImage(doc, files[0].Name, files[0].Data)
			})
		})}}
		if a.compact.GetUntracked() {
			strip.Style = c.Style{Height: c.Pt(46), Padding: c.Symmetric(0, 8)}
			format = strip
			tools = append(tools, c.Spacer())
		} else {
			tools = append(tools, strip)
		}
		if a.dir != "" {
			tools = append(tools, c.Dynamic(func(*c.Scope) c.Node {
				a.rev.Get()
				name, g, ink := a.tr("添加提醒"), l.Bell, t.muted
				if _, ok := a.reminders[id]; ok {
					name, g, ink = a.tr("编辑提醒"), l.BellRing, t.accent
				}
				return tool(name, g, ink, func() { a.screen.Set("reminder") })
			}))
		}
		tools = append(tools, tool(a.tr("阅读模式"), l.BookOpen, t.muted, func() { a.reading.Set(true) }))
		if a.dir == "" {
			tools = append(tools, tool(a.tr("退出演示"), l.Eye, t.accent, a.toggleDemo))
		} else {
			tools = append(tools, tool(a.tr("隐私演示"), l.EyeOff, t.muted, a.toggleDemo))
		}
		if !a.compact.GetUntracked() && cx.Env().CanSetWindowLevel() {
			tools = append(tools, c.Dynamic(func(*c.Scope) c.Node {
				name, ink := a.tr("窗口置顶"), t.muted
				if a.floating.Get() {
					name, ink = a.tr("取消窗口置顶"), t.accent
				}
				return tool(name, l.PictureInPicture2, ink, func() {
					on := !a.floating.Get()
					a.floating.Set(on)
					if on {
						cx.SetWindowLevel(c.WindowLevelFloating)
					} else {
						cx.SetWindowLevel(c.WindowLevelNormal)
					}
				})
			}))
		}
		if !a.compact.GetUntracked() || cx.Env().Window().Width >= 365 {
			tools = append(tools, tool(a.tr("切换外观"), l.SunMoon, t.muted, func() {
				cx.ShowAlert(c.AlertConfig{Title: a.tr("外观"), Sheet: true, Cancelable: true, Actions: []c.AlertAction{{Label: a.tr("跟随系统")}, {Label: a.tr("浅色")}, {Label: a.tr("深色")}, {Label: a.tr("取消"), Role: c.AlertCancel}}}, func(i int) {
					if i >= 0 && i < 3 {
						a.setAppearance(appearances[i].mode)
					}
				})
			}))
		}
	}
	if read || n.Deleted {
		tools = append(tools, c.Spacer())
	}
	tools = append(tools, tool(a.tr("更多操作"), l.Ellipsis, t.muted, func() { a.more(current(), doc) }))
	style := rowStyle(62, 2)
	style.Padding = c.Symmetric(0, 10)
	style.Borders = c.Edges{Bottom: 1}
	style.BorderColor = t.line
	pad := c.Points(40)
	size := c.Points(31)
	if a.compact.GetUntracked() {
		pad = 20
		size = 26
	}
	head := c.Input{Value: title.Get, OnChange: func(value string) { title.Set(value); a.edit(id, func(note *book.Note) { note.Title = value }) },
		AutoFocus: n.Title == "" && n.Text == "" && !read && !n.Deleted, Readonly: read || n.Deleted,
		Label: a.tr("标题"), TestID: "title", Placeholder: a.tr("标题"), OnSubmit: func(string) { doc.Focus() },
		Style: c.Style{Height: c.Pt(52), Margin: c.Symmetric(2, pad), FontSize: size, Color: t.ink, FontWeight: c.FontWeightBold}}
	meta := c.Text{ContentFunc: func() string {
		note := current()
		if a.dir == "" {
			return a.tr("隐私演示 · 修改不会保存")
		}
		if due, ok := a.reminders[note.ID]; ok {
			prefix := a.tr("本机提醒 · ")
			if due.Repeat != "" {
				prefix = a.repeatTitle(due.Repeat) + " · "
			}
			return prefix + a.dateTime(due.next(a.cx.WallTime().Local()))
		}
		return fmt.Sprintf(a.tr("%s    %d 字"), a.dateTime(note.Edited), utf8.RuneCountInString(note.Title+note.Text))
	}, Style: c.Style{FontSize: 13, Color: t.muted, AlignSelf: c.AlignCenter, Margin: c.Edges{Top: 17, Bottom: 10}}}
	receiveImage := func(files []string, pasted bool) {
		if !doc.Editable() || len(files) == 0 {
			return
		}
		var file c.File
		if filepath.IsAbs(files[0]) {
			info, err := os.Stat(files[0])
			if err != nil || !info.Mode().IsRegular() {
				return
			}
			file = c.File{Path: files[0], Name: info.Name()}
		} else {
			var err error
			file, err = c.FileFromURL(files[0])
			if err != nil {
				if !pasted {
					a.alert(a.tr("请拖入本机图片文件。"))
					return
				}
				cx.ReadClipboardImage(func(img c.ClipboardImage, ok bool, err error) {
					if ok && !cx.Disposed() {
						a.insertImage(doc, a.tr("剪贴板"), img.PNG)
					}
				})
				return
			}
		}
		r, err := file.Open()
		if err != nil {
			a.alert(a.tr("无法打开图片"))
			return
		}
		defer r.Close()
		data, err := io.ReadAll(io.LimitReader(r, (4<<20)+1))
		if err == nil {
			a.insertImage(doc, file.Name, data)
		}
	}
	body := controls.View{OnPasteFiles: func(files []string) { receiveImage(files, true) }, OnFileDrop: func(files []string) { receiveImage(files, false) }, Editor: doc, Label: a.tr("正文"), TestID: "body", Placeholder: a.tr("开始记录…"), Style: c.Style{FlexGrow: 1},
		LinkHint:  func(base.LinkHint) c.Node { return nil },
		NodeViews: map[string]rich.NodeView{"image": noteImage, "inlineImage": noteImage},
		Styles: rich.Styles{
			Content: c.Style{Padding: c.Symmetric(10, pad), Color: t.ink, FontSize: 17, LineHeight: 29, Gap: 14},
			Nodes: map[string]c.Style{
				"heading[level=2]": {FontWeight: c.FontWeightBold, FontSize: 21, LineHeight: 30, Margin: c.Edges{Top: 5}},
				"taskList":         {Gap: 7, Padding: c.Edges{Left: 29}}, "blockquote": {Color: t.ink, BorderColor: t.accent, Background: t.highlight, Padding: c.Symmetric(8, 15)}},
			Marks:        map[string]c.Style{"highlight": {Background: t.chosen}},
			TaskCheckbox: c.Style{Width: c.Pt(19), Height: c.Pt(19), CornerRadius: 10, BorderColor: t.accent, Selected: &c.Style{Background: t.accent, BorderColor: t.accent}},
			Caret:        c.Style{Background: t.accent},
		}}
	return c.VStack(c.Style{FlexGrow: 1, FlexBasis: c.Pt(0)}, c.HStack(style, tools...), format, c.VStack(c.Style{FlexGrow: 1, MaxWidth: c.Pt(945), Width: c.Pct(100), AlignSelf: c.AlignCenter}, meta, head, body))
}
func (a *app) backToEditor() { a.reading.Set(false); a.screen.Set("editor") }

func (a *app) insertImage(doc *rich.Session, name string, data []byte) {
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") || len(data) > 4<<20 {
		a.alert(a.tr("请选择 4 MiB 以内的图片"))
		return
	}
	src := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	doc.RunNamed("setImage", rich.Attrs{"src": src, "alt": name})
}

// Never dereference a network URL or local path from pasted or synced content.
func noteImage(cx *c.Scope, p rich.NodeProps) c.Node {
	return c.Dynamic(func(*c.Scope) c.Node {
		n := p.Node()
		src := n.AttrStr("src")
		data := kyoto
		aspect := float32(3)
		if src != "allnotes:kyoto" {
			prefix, encoded, _ := strings.Cut(src, ";base64,")
			if !strings.HasPrefix(prefix, "data:image/") || encoded == "" || len(encoded) > 6<<20 {
				return c.Text{Content: tr(cx, "[未加载外部图片]")}
			}
			data, _ = base64.StdEncoding.DecodeString(encoded)
			aspect = 1.8
		}
		st := c.Style{Width: c.Pct(100), AspectRatio: aspect, CornerRadius: 13, Overflow: c.Hidden}
		if p.Selected() {
			st.OutlineColor = c.ColorAccent
			st.OutlineWidth = 2
		}
		return c.Image{Source: c.ImageSource{Data: data}, Label: n.AttrStr("alt"), ResizeMode: c.Contain, Style: st}
	})
}

func (a *app) more(n book.Note, doc *rich.Session) {
	settings := a.tr("设置")
	if a.dir == "" {
		settings = a.tr("退出演示")
	}
	actions := []c.AlertAction{{Label: a.tr("导出 Markdown")}, {Label: settings}}
	if !n.Deleted {
		actions = append(actions, c.AlertAction{Label: a.tr("移动到文件夹")})
	} else {
		actions = append(actions, c.AlertAction{Label: a.tr("永久删除"), Role: c.AlertDestructive})
	}
	if a.cx.Env().Desktop() {
		actions = append(actions, c.AlertAction{Label: a.tr("最小化窗口")}, c.AlertAction{Label: a.tr("关闭窗口")}, c.AlertAction{Label: a.tr("退出 AllNotes")})
	}
	actions = append(actions, c.AlertAction{Label: a.tr("取消"), Role: c.AlertCancel})
	a.cx.ShowAlert(c.AlertConfig{Title: a.displayName(n), Sheet: true, Cancelable: true, Actions: actions}, func(i int) {
		switch i {
		case 0:
			md := "# " + a.displayName(n) + "\n\n" + doc.Markdown()
			if strings.Contains(md, "allnotes:kyoto") {
				md = strings.ReplaceAll(md, "allnotes:kyoto", "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(kyoto))
			}
			a.cx.SaveFile(c.SaveOptions{Name: "AllNotes.md", Data: []byte(md)}, func(_ bool, _ string, err error) {
				if err != nil {
					a.alert(err.Error())
				}
			})
		case 1:
			a.openSettings()
		case 3: // Cancel on mobile.
			if a.cx.Env().Desktop() {
				a.cx.MinimizeWindow()
			}
		case 4:
			a.cx.CloseWindow()
		case 5:
			a.cx.RequestQuit()
		case 2:
			if n.Deleted {
				a.cx.ShowAlert(c.AlertConfig{Title: a.tr("永久删除这条备忘录？"), Message: a.tr("此操作无法撤销。其他设备会在同步后移除副本。"), Cancelable: true, Actions: []c.AlertAction{{Label: a.tr("取消"), Role: c.AlertCancel}, {Label: a.tr("永久删除"), Role: c.AlertDestructive}}}, func(idx int) {
					if idx != 1 {
						return
					}
					for j, note := range a.library.Notes {
						if note.ID == n.ID && note.Deleted {
							a.library.Notes = append(a.library.Notes[:j], a.library.Notes[j+1:]...)
							if a.persist() {
								a.autoSync()
							}
							a.filter("@trash")
							break
						}
					}
				})
				return
			}
			folders := a.library.Folders
			var options []c.AlertAction
			for _, f := range folders {
				options = append(options, c.AlertAction{Label: f})
			}
			options = append(options, c.AlertAction{Label: a.tr("取消"), Role: c.AlertCancel})
			a.cx.ShowAlert(c.AlertConfig{Title: a.tr("移动到"), Sheet: true, Cancelable: true, Actions: options}, func(i int) {
				if i >= 0 && i < len(folders) {
					a.edit(n.ID, func(note *book.Note) { note.Folder = folders[i] })
					a.filter(folders[i])
				}
			})
		}
	})
}
