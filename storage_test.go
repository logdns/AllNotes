package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"allnotes/internal/book"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func storageHost(t *testing.T, dir string) *nsgotest.App {
	opts := []nsgotest.Option{nsgotest.Size(1050, 938), nsgotest.PendingAlerts()}
	if nsgotest.Target() == "" {
		opts = append(opts, nsgotest.Environment(c.Environment{OS: c.OSMacOS, Idiom: c.IdiomDesktop}))
	}
	return nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, opts...)
}
func TestStorageViews(t *testing.T) {
	dir := t.TempDir()
	h := storageHost(t, dir)
	if len(h.Query("id:设置")) == 0 {
		h.Press("id:文件夹")
	}
	h.Press("id:设置")
	h.Press("id:存储与同步")
	snap := func(s string) { h.Advance(400 * time.Millisecond); h.Screenshot("sync-" + s) }
	snap("local")
	h.Press("id:backups")
	h.WaitFor("text:暂无备份", 4*time.Second)
	h.Press("id:create-backup")
	h.WaitFor("text:备份已创建。", 4*time.Second)
	snap("backup")
	h.Press("id:返回同步设置")
	choose := func(name string) { h.Press("id:同步方式"); h.Press("id:" + name) }
	choose("WebDAV")
	h.Type("label:已存在的 WebDAV 目录（HTTPS）", "https://dav.example.org/notes/")
	h.Type("label:用户名", "demo")
	snap("webdav")
	choose("S3")
	h.Type("label:S3 存储桶根地址（HTTPS）", "https://notes-demo.s3.us-east-1.amazonaws.com/")
	h.Type("label:区域，如 us-east-1", "us-east-1")
	h.Type("label:Access Key ID", "EXAMPLE")
	snap("s3")
	choose(directory)
	snap("folder")
	choose("iCloud Drive")
	snap("icloud")
	choose("Google Drive")
	h.Find("id:cloud-login")
	snap("google")
	h.Press("id:remote")
	h.Type("label:rclone 远端名称（不含冒号）", "gdrive")
	snap("remote")
	choose("Dropbox")
	h.Find("id:cloud-login")
	snap("dropbox")
	choose("MEGA")
	h.Type("label:rclone 远端名称（不含冒号）", "mega")
	snap("mega")
	choose("rclone")
	h.Type("label:rclone 远端名称（不含冒号）", "practice")
	snap("rclone")
}
func TestCompactStorage(t *testing.T) {
	dir := t.TempDir()
	h := nsgotest.Start(t, func(cx *c.Scope) c.Node { return openApp(cx, dir) }, nsgotest.Size(390, 844))
	h.Press("id:文件夹")
	h.Press("id:设置")
	h.Press("id:存储与同步")
	h.Press("id:backups")
	h.WaitFor("text:暂无备份", 5*time.Second)
	h.Press("id:create-backup")
	h.WaitFor("text:备份已创建。", 5*time.Second)
	h.Screenshot("compact-backups")
	h.Press("id:返回同步设置")
	h.Press("id:同步方式")
	h.Press("id:S3")
	h.Screenshot("compact-s3")
}
func TestBackupControls(t *testing.T) {
	dir := t.TempDir()
	h := nativeTest(t, dir, nsgotest.PendingAlerts())
	h.Press("id:设置")
	h.Press("id:存储与同步")
	h.Press("id:backups")
	h.WaitFor("text:暂无备份", time.Second)
	h.Press("id:create-backup")
	h.WaitFor("text:备份已创建。", time.Second)
	files, err := os.ReadDir(filepath.Join(dir, "Backups"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	key := files[0].Name()
	h.Press("id:import-" + key)
	h.WaitUntil(time.Second, func() bool { return len(h.Alerts()) > 0 })
	h.Answer(1)
	h.WaitFor("text:已导入副本。", time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := book.Decode(data)
	if err != nil || len(s.Notes) != 18 {
		t.Fatal(err, len(s.Notes))
	}
	h.Press("id:delete-" + key)
	h.Answer(0)
	if _, err := os.Stat(filepath.Join(dir, "Backups", key)); err != nil {
		t.Fatal(err)
	}
	h.Press("id:delete-" + key)
	h.Answer(1)
	h.WaitFor("text:暂无备份", time.Second)
}
func TestDraftConnection(t *testing.T) {
	dir, remote := t.TempDir(), t.TempDir()
	if err := book.Save(filepath.Join(dir, "sync.json"), config{Provider: directory, Path: remote, Minutes: -1}); err != nil {
		t.Fatal(err)
	}
	h := storageHost(t, dir)
	h.Press("id:设置")
	h.Press("id:存储与同步")
	h.Press("id:test-connection")
	h.WaitFor("text:可以列出目录。未上传笔记，未测试写入。", time.Second)
	if f, _ := os.ReadDir(remote); len(f) != 0 {
		t.Fatal("connection test wrote data")
	}
	h.Press("id:同步方式")
	h.Press("id:Google Drive")
	h.Press("id:test-connection")
	h.Find("text:请先登录云盘。")
	h.Press("id:remote")
	h.Type("label:rclone 远端名称（不含冒号）", "../bad")
	h.Press("id:test-connection")
	h.Find("text:请填写 rclone remote 名称，不带冒号或路径")
	h.Press("id:同步方式")
	h.Press("id:Dropbox")
	h.Find("id:cloud-login")
}
func TestCancelLogin(t *testing.T) {
	if nsgotest.Target() != "" || os.PathSeparator != '/' {
		t.Skip("isolated POSIX helper")
	}
	bin := filepath.Join(t.TempDir(), "rclone")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec /bin/sleep 15\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin))
	dir := t.TempDir()
	h := storageHost(t, dir)
	for _, id := range []string{"设置", "存储与同步", "同步方式", "Dropbox", "cloud-login", "stop-cloud"} {
		h.Press("id:" + id)
	}
	h.WaitFor("text:已取消。", 3*time.Second)
	if _, err := os.Stat(filepath.Join(dir, "sync.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected login saved")
	}
}
func TestBrowserSession(t *testing.T) {
	if nsgotest.Target() != "" || os.PathSeparator != '/' {
		t.Skip("isolated POSIX helper")
	}
	dir := t.TempDir()
	// Test double never opens the browser or contacts a provider.
	bin := filepath.Join(t.TempDir(), "rclone")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
case "$1" in
 authorize) echo '{"access_token":"sample-access","refresh_token":"sample-refresh"}';;
 lsf) test "$RCLONE_CONFIG_ANLOGIN_TYPE" = drive && test "$RCLONE_DRIVE_SCOPE" = drive.file && test -n "$RCLONE_CONFIG_ANLOGIN_TOKEN";;
 *) exit 1;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin))
	h := storageHost(t, dir)
	h.Press("id:设置")
	h.Press("id:存储与同步")
	h.Press("id:同步方式")
	h.Press("id:Google Drive")
	h.Press("id:cloud-login")
	h.WaitFor("id:disconnect", time.Second)
	h.Press("id:test-connection")
	h.WaitFor("text:可以列出目录。未上传笔记，未测试写入。", time.Second)
	h.Press("id:保存设置")
	h.WaitFor("id:新建备忘录", time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "sync.json"))
	var saved config
	if err != nil || json.Unmarshal(data, &saved) != nil || !saved.OAuth || saved.Account == "" || saved.Minutes != -1 || strings.Contains(string(data), "sample-") {
		t.Fatal("invalid saved authorization")
	}
	h.Press("id:设置")
	h.Press("id:存储与同步")
	h.Press("id:test-connection")
	h.WaitFor("text:可以列出目录。未上传笔记，未测试写入。", time.Second)
	h.Press("id:disconnect")
	h.Answer(1)
	h.WaitFor("id:新建备忘录", time.Second)
	data, err = os.ReadFile(filepath.Join(dir, "sync.json"))
	if err != nil || strings.Contains(string(data), saved.Account) {
		t.Fatal("stale login")
	}
}
