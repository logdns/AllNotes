package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManualCredentialsAreNotInFiles(t *testing.T) {
	dir := t.TempDir()
	app := nativeTest(t, dir)
	app.Press("id:设置")
	app.Press("id:存储与同步")
	app.Press("id:同步方式")
	app.Press("id:WebDAV")
	app.Type("label:已存在的 WebDAV 目录（HTTPS）", "https://dav.example.org/private/")
	app.Type("label:用户名", "tester")
	app.Type("label:密钥", "local-test-only")
	app.Press("id:关于")
	app.Press("id:存储与同步")
	app.Press("id:同步频率")
	app.Press("id:仅手动")
	app.Press("id:保存设置")
	app.WaitFor("id:新建备忘录", 2*time.Second)
	var cfg config
	for _, file := range []string{"library.json", "sync.json"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "local-test-only") {
			t.Fatal("credential persisted as plaintext")
		}
		if file == "sync.json" {
			if err = json.Unmarshal(data, &cfg); err != nil {
				t.Fatal(err)
			}
		}
	}
	if cfg.Account == "" || cfg.Minutes != -1 || cfg.Provider != "WebDAV" || cfg.User != "tester" || !strings.HasPrefix(cfg.Endpoint, "https://") {
		t.Fatal("manual settings were not saved")
	}
	app.Press("id:设置")
	app.Press("id:存储与同步")
	app.Press("id:同步方式")
	app.Press("id:仅本机")
	app.Press("id:保存设置")
	app.WaitFor("id:新建备忘录", 2*time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "sync.json"))
	if err != nil || strings.Contains(string(data), cfg.Account) {
		t.Fatal("stale account reference")
	}
}
