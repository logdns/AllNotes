package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	l "github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The first entry is the fallback, regardless of the host's language. Codes,
// not translated labels or list positions, are persisted on this device.
var languages = [...]struct{ tag, name, date, short, month string }{
	{"zh-Hans", "简体中文", "2006年1月2日", "1月2日", "2006 年 1 月"},
	{"zh-Hant", "繁體中文", "2006年1月2日", "1月2日", "2006 年 1 月"},
	{"en", "English", "Jan 2, 2006", "Jan 2", "January 2006"},
	{"es", "Español", "02/01/2006", "02/01", "01/2006"},
	{"fr", "Français", "02/01/2006", "02/01", "01/2006"},
	{"de", "Deutsch", "02.01.2006", "02.01.", "01.2006"},
	{"ja", "日本語", "2006年1月2日", "1月2日", "2006年1月"},
}

func languageIndex(tag string) int {
	for i, lang := range languages {
		if lang.tag == tag {
			return i
		}
	}
	return 0
}

func readLanguage(dir string) string {
	var tag string
	if dir != "" {
		if data, err := os.ReadFile(filepath.Join(dir, "language.json")); err == nil {
			if json.Unmarshal(data, &tag) != nil {
				tag = ""
			}
		}
	}
	return languages[languageIndex(tag)].tag
}

//go:embed translations/*.json
var catalogs embed.FS
var messages = loadMessages()

func loadMessages() map[string]map[string]string {
	result := make(map[string]map[string]string)
	for _, lang := range languages[1:] {
		data, err := catalogs.ReadFile("translations/" + lang.tag + ".json")
		if err != nil {
			panic(err)
		}
		var words map[string]string
		if err := json.Unmarshal(data, &words); err != nil {
			panic(err)
		}
		result[lang.tag] = words
	}
	return result
}

// Only UI copy is a translation key. Never look up note or folder contents.
func translate(tag, key string) string {
	if value := messages[tag][key]; value != "" {
		return value
	}
	return key
}

func tr(cx *c.Scope, key string) string { return translate(cx.Env().Locale(), key) }
func (a *app) tr(key string) string     { return tr(a.cx, key) }
func (a *app) dateTime(at time.Time) string {
	return at.Local().Format(languages[languageIndex(a.cx.Env().Locale())].date + " 15:04")
}
func (a *app) displayName(n book.Note) string {
	if strings.TrimSpace(n.Title) == "" {
		return a.tr("新建备忘录")
	}
	return n.Name()
}

func (a *app) setLanguage(tag string) {
	if a.dir == "" || languages[languageIndex(tag)].tag != tag || a.cx.Env().Locale() == tag {
		return
	}
	if err := book.Save(filepath.Join(a.dir, "language.json"), tag); err != nil {
		a.alert(a.tr("语言设置保存失败，仍使用原语言。"))
		return
	}
	a.cx.SetLocale(tag)
}

func (a *app) languageRow(t theme) c.Node {
	var opts []ui.Option[string]
	for _, lang := range languages {
		opts = append(opts, ui.Option[string]{Value: lang.tag, Label: lang.name, TestID: "lang-" + lang.tag})
	}
	name := a.tr("语言")
	picker := ui.Select[string]{Options: opts, Label: name, TestID: "language", Value: a.cx.Env().Locale, OnChange: a.setLanguage, Style: c.Style{Width: c.Pt(144)}}
	row := settingRow(t, name, l.Globe, picker)
	row.MinHeight = 56
	return row
}

// Keep variable values separate so a completed update can be redrawn in any language.
type updateMessage struct {
	key, value string
}

func (u *updatePanel) statusText() string {
	m := u.message.Get()
	label := tr(u.cx, m.key)
	if m.key == "正在下载 %s" {
		if state := c.UpdaterStatus(u.cx); state.Phase == c.UpdateDownloading && state.Total > 0 {
			return fmt.Sprintf(tr(u.cx, "正在下载 %s · %d%%"), m.value, int(state.Fraction()*100))
		}
	}
	if m.value != "" {
		return fmt.Sprintf(label, m.value)
	}
	return label
}
