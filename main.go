package main

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"allnotes/internal/book"
	"github.com/nsgo-dev/nsgo"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	c "github.com/nsgo-dev/nsgo/core"
)

//go:embed brand/small.png
var logo []byte

//go:embed assets/kyoto.jpg
var kyoto []byte

// Use an application scope so Windows and Linux also have a desktop host
// for login items and window commands, rather than just a root view.
func main() {
	defaultUpdateHTTP()
	nsgo.Run(func(cx *c.Scope) { nsgo.SetMainView(cx, Root) }, nsgo.WindowSize(1260, 800))
}

func newSession(json, markdown string) (*rich.Session, error) {
	return rich.NewSession(rich.SessionConfig{JSON: json, Markdown: markdown, Extensions: append(rich.StarterKit(rich.StarterOptions{}), rich.TableKit(rich.TableOptions{FullWidth: true}))})
}

func seed() book.Snapshot {
	s := book.Empty()
	s.Folders = []string{"备忘录", "工作", "生活", "旅行", "阅读"}
	add := func(title, folder, md string, ago time.Duration, pinned bool) {
		doc, err := newSession("", md)
		if err != nil {
			panic(err)
		}
		s.Put("welcome", book.Note{ID: title, Folder: folder, Title: title, Body: doc.JSON(), Text: doc.Text(), Pinned: pinned, Edited: time.Now().Add(-ago)})
	}
	add("京都秋日旅行计划", "旅行", "这次想慢一点，沿着鸭川散步，去清水寺看红叶，再找一家小店吃一碗热腾腾的荞麦面。\n\n![京都黄昏](allnotes:kyoto)\n\n## 出发前的准备\n\n- [x] 预订京都站附近的酒店\n- [x] 确认往返机票和行李额度\n- [ ] 预约岚山小火车靠窗的位置\n- [ ] 带上相机、备用电池和胶卷\n\n## 第一天 · 东山漫步\n\n清水寺 → 二年坂 → 八坂塔 → 祇园 → 鸭川\n\n> 日落前半小时到八坂塔，等街道的灯亮起来。\n\n#旅行 #摄影", 0, true)
	add("本周工作清单", "工作", "- [x] 整理用户访谈记录\n- [ ] 完成交互原型\n- [ ] 周五的设计评审\n\n#工作", time.Hour, true)
	add("周末采购清单", "生活", "- [ ] 燕麦、牛奶、咖啡豆\n- [ ] 柠檬、牛油果、鸡蛋\n- [ ] 书桌上的一束花", 2*time.Hour, false)
	add("灵感随记", "备忘录", "把路过的招牌和老建筑拍下来，做一本城市色彩手册。\n\n#灵感 #摄影", 4*time.Hour, false)
	add("产品设计讨论", "工作", "关于下一版首页的几个想法：\n\n- 精简导航层级\n- 搜索结果增加上下文\n- 为新用户准备一份示例", 24*time.Hour, false)
	add("《山茶文具店》摘记", "阅读", "收到一封手写的信，会先看纸张，再看墨迹，最后才开始读。\n\n#阅读", 28*time.Hour, false)
	add("手冲咖啡配方", "生活", "粉水比 1:15，水温 92°C。\n\n20 克豆子，先用 40 克水闷蒸 30 秒。", 52*time.Hour, false)
	add("明信片地址簿", "旅行", "从每一座城市寄一张明信片给未来的自己。", 92*time.Hour, false)
	add("书桌改造", "生活", "换一盏暖色台灯，收好走线，留出画画的地方。", 8*24*time.Hour, false)
	return s
}

type app struct {
	cx                              *c.Scope
	dir, device                     string
	library                         book.Snapshot
	rev, reload                     *c.Signal[int]
	folder, selected, query, screen *c.Signal[string]
	selection                       *c.Signal[*noteSelection]
	settingsTab                     string
	sidebar, reading                *c.Signal[bool]
	compact, narrow                 *c.Memo[bool]
	search                          c.Ref
	saveError, status               *c.Signal[string]
	syncState
	nativeState
	updates        *updatePanel
	window         *desktopWindow
	demo, floating *c.Signal[bool]
}

func Root(cx *c.Scope) c.Node {
	if cx.DataDir() == "" {
		return c.Text{Content: tr(cx, "无法访问本机数据目录。")}
	}
	return openApp(cx, filepath.Join(cx.DataDir(), "AllNotes"))
}

func openApp(cx *c.Scope, dir string) c.Node {
	cx.SetTitle("AllNotes")
	cx.SetLocale(readLanguage(dir))
	cx.SetAppearance(readAppearance(dir))
	window := initWindow(cx, dir)
	demo := c.NewSignal(cx, false)
	floating := c.NewSignal(cx, false)
	return c.Dynamic(func(*c.Scope) c.Node {
		showingDemo := demo.Get()
		return c.Func(func(cx *c.Scope) c.Node {
			if showingDemo {
				return workspace(cx, "", demo, floating, window)
			}
			return workspace(cx, dir, demo, floating, window)
		})
	})
}

func workspace(cx *c.Scope, dir string, demo, floating *c.Signal[bool], window *desktopWindow) c.Node {
	var s book.Snapshot
	var device string
	var err error
	if dir == "" {
		s = seed()
		device = "demo"
	} else {
		s, device, err = book.Open(dir, seed)
	}
	if err != nil {
		return c.Text{Content: fmt.Sprintf(tr(cx, "无法打开笔记库，原文件已保留。\n%s\n%v"), dir, tr(cx, err.Error())), Style: c.Style{Padding: c.All(24), Color: c.ColorText}}
	}
	a := &app{window: window, demo: demo, floating: floating, cx: cx, dir: dir, device: device, library: s, rev: c.NewSignal(cx, 0), reload: c.NewSignal(cx, 0),
		folder: c.NewSignal(cx, ""), selected: c.NewSignal(cx, ""), query: c.NewSignal(cx, ""), screen: c.NewSignal(cx, "list"), sidebar: c.NewSignal(cx, true), reading: c.NewSignal(cx, false), status: c.NewSignal(cx, "仅本机"), saveError: c.NewSignal(cx, "")}
	a.selection = c.NewSignal[*noteSelection](cx, nil)
	a.compact = c.NewMemo(cx, func() bool { return cx.Env().Window().Width < 760 })
	a.narrow = c.NewMemo(cx, func() bool { return cx.Env().Window().Width < 1010 })
	a.selectFirst()
	if dir != "" {
		a.initNative()
		a.initSync()
		a.updates = newUpdatePanel(cx)
		a.updates.ready = a.readyForUpdate
		if window != nil {
			cx.OnQuitRequest(a.confirmQuit)
		}
	} else {
		// Consume native activations in the isolated workspace, never reveal the real library.
		cx.OnOpenLinks(func([]string) { a.restoreWindow() })
		cx.OnNotificationPress(func(string) { a.restoreWindow() })
		a.status.Set("演示中 · 退出演示")
	}
	cx.OnBackPress(a.back)
	cx.OnKey("escape", func() { a.back() })
	cx.OnKey("mod+n", a.create)
	cx.OnKey("mod+k", a.focusSearch)
	cx.OnKey("mod+shift+r", a.showReminders)
	cx.OnKey("mod+,", a.openSettings)
	return c.View{Style: c.Style{FlexGrow: 1}, StyleFunc: func() c.Style {
		in := c.Insets(cx)
		in.Bottom += cx.Env().KeyboardHeight()
		t := palette(cx)
		bg := t.paper
		if a.screen.Get() == "settings" {
			bg = t.side
		}
		return c.Style{Padding: in, Background: bg}
	}, Children: []c.Node{c.Dynamic(func(*c.Scope) c.Node {
		if a.updates != nil && a.updates.installing.Get() {
			return c.VStack(c.Style{FlexGrow: 1, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, Gap: 12, Padding: c.All(24)},
				c.Text{Content: a.tr("正在安装更新，请勿退出…")})
		}
		if a.screen.Get() == "settings" {
			return c.Func(a.settings)
		}
		theme := palette(cx)
		if a.screen.Get() == "reminder" {
			return c.Func(func(cx *c.Scope) c.Node { return a.reminderPage(cx, theme) })
		}
		if a.reading.Get() {
			return a.editor(theme)
		}
		if a.compact.Get() {
			switch a.screen.Get() {
			case "folders":
				return a.folders(theme, true)
			case "editor":
				return a.editor(theme)
			}
			return a.list(theme, true)
		}
		var panes []c.Node
		if a.narrow.Get() {
			if a.screen.Get() == "folders" {
				panes = append(panes, a.folders(theme, false))
			} else {
				panes = append(panes, a.list(theme, false))
			}
		} else {
			if a.sidebar.Get() {
				panes = append(panes, a.folders(theme, false))
			}
			panes = append(panes, a.list(theme, false))
		}
		return c.HStack(c.Style{FlexGrow: 1, AlignItems: c.AlignStretch}, append(panes, a.editor(theme))...)
	}), c.Dynamic(func(*c.Scope) c.Node {
		if msg := a.saveError.Get(); msg != "" {
			return c.Text{Content: a.tr("本机保存失败，请勿退出：") + msg, Style: c.Style{Color: c.ColorDanger, Padding: c.All(8)}}
		}
		return nil
	})}}
}

func (a *app) toggleDemo() {
	if a.busy || a.scheduling || a.indexing || a.saveError.Get() != "" || (a.updates != nil && a.updates.busy.GetUntracked()) {
		a.alert(a.tr("请等待系统操作完成或处理保存错误后再切换。"))
		return
	}
	a.demo.Set(a.dir != "")
}
func (a *app) openSettings() { a.showSettings("general") }
func (a *app) showSettings(tab string) {
	if a.dir == "" {
		a.toggleDemo()
		return
	}
	a.selection.Set(nil)
	a.settingsTab = tab
	a.screen.Set("settings")
}
func (a *app) back() bool {
	if a.selection.GetUntracked() != nil {
		a.selection.Set(nil)
		return true
	}
	if a.screen.Get() == "reminder" {
		a.screen.Set("editor")
		return true
	}
	if a.screen.Get() == "settings" {
		a.screen.Set("list")
		return true
	}
	if a.reading.Get() {
		a.reading.Set(false)
		return true
	}
	if a.screen.Get() != "list" {
		if a.screen.Get() == "folders" && a.compact.Get() {
			return false
		}
		a.screen.Set("list")
		return true
	}
	if a.compact.Get() {
		a.screen.Set("folders")
		return true
	}
	return false
}

func (a *app) persist() bool {
	if err := a.commitLibrary(a.library); err != nil {
		// Single-note edits stay in memory so the user can retry.
		a.rev.Update(func(v int) int { return v + 1 })
		a.saveError.Set(err.Error())
		return false
	}
	return true
}

// Persist once before publishing a batch or changing device-local integrations.
func (a *app) commitLibrary(next book.Snapshot) error {
	if a.dir != "" {
		if err := book.Save(filepath.Join(a.dir, "library.json"), next); err != nil {
			return err
		}
	}
	a.library = next
	a.rev.Update(func(v int) int { return v + 1 })
	if a.dir != "" {
		a.saveError.Set("")
		a.refreshNative()
	}
	return nil
}
func (a *app) put(n book.Note) {
	n.Edited = time.Now()
	a.library.Put(a.device, n)
	if a.persist() {
		a.autoSync()
	}
}
func (a *app) edit(id string, fn func(*book.Note)) {
	if n, ok := a.library.Get(id); ok {
		fn(&n)
		a.put(n)
	}
}
func (a *app) create() {
	if a.installingUpdate() {
		return
	}
	a.selection.Set(nil)
	f := a.folder.Get()
	if f == "" || strings.HasPrefix(f, "#") || strings.HasPrefix(f, "@") {
		f = "备忘录"
	}
	a.folder.Set(f)
	a.query.Set("")
	n := book.Note{ID: book.ID(), Folder: f}
	a.put(n)
	a.selected.Set(n.ID)
	a.reading.Set(false)
	a.screen.Set("editor")
}

func (a *app) visible() []book.Note {
	a.rev.Get()
	filter := a.folder.Get()
	query := book.Query(a.query.Get())
	var result []book.Note
	for _, n := range a.library.Notes {
		if n.Deleted != (filter == "@trash") {
			continue
		}
		switch filter {
		case "", "@trash":
		case "@reminders":
			if _, ok := a.reminders[n.ID]; !ok {
				continue
			}
		case "@pin":
			if !n.Pinned {
				continue
			}
		default:
			if strings.HasPrefix(filter, "#") {
				if !slices.Contains(strings.Fields(n.Text), filter) {
					continue
				}
			} else if n.Folder != filter {
				continue
			}
		}
		if query.Matches(n) {
			result = append(result, n)
		}
	}
	now := a.cx.WallTime().Local()
	slices.SortStableFunc(result, func(x, y book.Note) int {
		if filter == "@reminders" {
			return a.reminders[x.ID].next(now).Compare(a.reminders[y.ID].next(now))
		}
		if x.Pinned != y.Pinned {
			if x.Pinned {
				return -1
			}
			return 1
		}
		return y.Edited.Compare(x.Edited)
	})
	return result
}
func (a *app) selectFirst() {
	id := ""
	if notes := a.visible(); len(notes) > 0 {
		id = notes[0].ID
	}
	a.selected.Set(id)
}
func (a *app) filter(f string) {
	a.selection.Set(nil)
	a.folder.Set(f)
	a.query.Set("")
	a.selectFirst()
	a.screen.Set("list")
}
func (a *app) alert(msg string) { a.cx.ShowAlert(c.AlertConfig{Title: "AllNotes", Message: msg}, nil) }
