package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCatalogs(t *testing.T) {
	formats := regexp.MustCompile(`%[sdv%]`)
	for i, lang := range languages {
		if languageIndex(lang.tag) != i || lang.name == "" {
			t.Fatal(lang)
		}
		if i == 0 {
			continue
		}
		words := messages[lang.tag]
		if len(words) != len(messages["en"]) || len(words) < 240 {
			t.Fatal(lang.tag, len(words))
		}
		for key := range messages["en"] {
			value := words[key]
			if strings.TrimSpace(value) == "" || !slices.Equal(formats.FindAllString(key, -1), formats.FindAllString(value, -1)) {
				t.Errorf("%s %q: %q", lang.tag, key, value)
			}
		}
	}
	if translate("xx", "通用") != "通用" || translate("en", "other") != "other" {
		t.Fatal("missing fallback")
	}
}

// Ensure newly added UI literals are not silently left in Chinese.
func TestTranslationsCoverUI(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("checks source files")
	}
	literal := regexp.MustCompile(`(?:\.tr\(|\btr\(\w+(?:\.cx)?, |updateMessage\{key: |\.status\.Set\(|\.indexStatus\.Set\(|\badd\()("(?:[^"\\]|\\.)*")`)
	for _, file := range []string{"backup.go", "editor.go", "language.go", "main.go", "native.go", "panes.go", "preferences.go", "reminders.go", "reminder_page.go", "selection.go", "settings.go", "sync.go", "updates.go", "window.go"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllSubmatch(data, -1) {
			key, err := strconv.Unquote(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}
			if file == "main.go" && strings.HasPrefix(string(m[0]), "add(") {
				continue
			} // sample note content
			if key != "" && messages["en"][key] == "" {
				t.Errorf("%s: missing translation for %q", file, key)
			}
		}
	}
}

func TestLocalizedReminder(t *testing.T) {
	dir := t.TempDir()
	if err := book.Save(filepath.Join(dir, "language.json"), "en"); err != nil {
		t.Fatal(err)
	}
	app := nativeTest(t, dir)
	app.Press("id:Add reminder")
	app.Press("id:In 10 min")
	app.Press("id:Save reminder")
	if len(app.PendingNotifications) != 1 || app.PendingNotifications[0].Body != translate("en", "有一条备忘录提醒，请打开查看。") {
		t.Fatal("expected a localized private reminder")
	}
}

func TestLocalizedStatus(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("test host state")
	}
	var a *app
	nsgotest.Start(t, func(cx *c.Scope) c.Node {
		a = &app{cx: cx, status: c.NewSignal(cx, "同步失败：https://private.invalid/account"), updates: newUpdatePanel(cx)}
		cx.SetLocale("en")
		return c.Text{ContentFunc: a.syncStatus}
	}, nsgotest.UpdaterState(c.UpdaterState{Phase: c.UpdateDownloading, Loaded: 42, Total: 100}))
	if msg := a.syncStatus(); !strings.HasPrefix(msg, "Sync failed:") || strings.Contains(msg, "private") {
		t.Fatal("sensitive error text", msg)
	}
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.Local)
	if got := a.dateTime(at); got != "Dec 31, 2026 12:00" {
		t.Fatal(got)
	}
	a.updates.message.Set(updateMessage{key: "正在下载 %s", value: "v0.7.0"})
	if got := a.updates.statusText(); got != "Downloading v0.7.0 · 42%" {
		t.Fatal(got)
	}
	a.cx.SetLocale("de")
	if got := a.updates.statusText(); got != "Download: v0.7.0 · 42%" {
		t.Fatal(got)
	}
}

func TestLanguageViews(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800))
	if len(app.Query("id:设置")) == 0 {
		app.Press("id:文件夹")
	}
	app.Press("id:设置")
	app.Find("text:语言")
	app.Press("id:存储与同步")
	app.Press("id:同步方式")
	app.Press("id:WebDAV")
	app.Type("label:用户名", "draft-user")
	app.Press("id:通用")
	app.Press("id:language")
	app.Screenshot("languages")
	for _, tag := range []string{"en", "zh-Hant", "es", "fr", "de", "ja", "zh-Hans"} {
		if tag != "en" {
			app.Press("id:language")
		}
		app.Press("id:lang-" + tag)
		app.Find(`text:"` + translate(tag, "设置") + `"`)
		app.Find("text:" + translate(tag, "语言"))
		app.Find("text:" + translate(tag, "检查更新"))
		if tag == "en" || tag == "de" {
			app.Screenshot("general-" + tag)
		}
		if got := readLanguage(dir); got != tag {
			t.Fatalf("saved %s, expected %s", got, tag)
		}
	}
	for _, theme := range []string{"dark", "system"} {
		app.Press("id:appearance")
		app.Press("id:theme-" + theme)
		if theme == "dark" && readAppearance(dir) != c.AppearanceDark {
			t.Fatal("theme was not saved")
		}
	}
	app.Press("id:存储与同步")
	app.Find("label:用户名")
	app.Find("text:draft-user")
}

func TestCompactLanguage(t *testing.T) {
	dir := t.TempDir()
	if err := book.Save(filepath.Join(dir, "language.json"), "de"); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(360, 810))
	app.Find("text:Alle Notizen")
	app.Press("id:Notizen auswählen")
	app.Press("id:京都秋日旅行计划")
	app.Find("text:Auswahl: 1")
	app.Screenshot("compact-de")
	app.Press("id:Fertig")
	app.Press("id:Ordner")
	app.Press("id:Einstellungen")
	app.Screenshot("compact-general-de")
	app.Press("id:language")
	app.Press("id:lang-en")
	app.Find("text:Settings")
	app.Screenshot("compact-general-en")
	app.Press("id:关于")
	app.Find("id:Report an issue")
	app.Screenshot("compact-about-en")
}

func TestLanguageIsolation(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("test host filesystem")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "language.json")
	for _, v := range []string{`null`, `"invalid"`, `"fr" garbage`, `123`} {
		if err := os.WriteFile(file, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
		if readLanguage(dir) != "zh-Hans" {
			t.Fatal(v)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(1260, 800))
	app.Press("id:新建备忘录")
	app.Type("id:title", "设置")
	path := filepath.Join(dir, "library.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	app.Press("id:设置 >> nth=0")
	app.Press("id:language")
	app.Press("id:lang-en")
	app.Find("text:语言")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	app.Press("id:language")
	app.Press("id:lang-en")
	app.Find("text:Language")
	app.Press("id:Back")
	app.Find("id:设置")
	app.Find("id:All notes")
	app.Press("id:Privacy demo")
	app.Find("id:All notes")
	app.Press("id:Exit demo")
	app.Find("id:All notes")
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("language changed data", err)
	}
}
