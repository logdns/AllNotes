package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Without Token use an existing user-managed rclone remote. For browser
// sessions use an in-memory remote; never modify the user's rclone.conf.
type Rclone struct{ Name, Provider, Token string }

var remoteName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")

func ValidRemote(s string) bool { return remoteName.MatchString(s) }

var ErrRclone = errors.New("未找到 rclone，请安装并检查 PATH")
var ErrAuth = errors.New("授权失败或已取消。请检查 rclone 和浏览器。")

func rclonePath() (string, error) {
	if p, err := exec.LookPath("rclone"); err == nil && filepath.IsAbs(p) {
		return p, nil
	}
	// Finder / Dock launches often omit Homebrew from PATH.
	if runtime.GOOS == "darwin" {
		for _, p := range []string{"/opt/homebrew/bin/rclone", "/usr/local/bin/rclone"} {
			if _, err := exec.LookPath(p); err == nil {
				return p, nil
			}
		}
	}
	return "", ErrRclone
}
func backend(provider string) string {
	switch provider {
	case "Google Drive":
		return "drive"
	case "Dropbox":
		return "dropbox"
	}
	return ""
}
func oauthEnv(provider, token string) []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "RCLONE_") {
			env = append(env, v)
		}
	}
	if provider == "Google Drive" {
		env = append(env, "RCLONE_DRIVE_SCOPE=drive.file")
	}
	if token != "" {
		env = append(env, "RCLONE_CONFIG_ANLOGIN_TYPE="+backend(provider), "RCLONE_CONFIG_ANLOGIN_TOKEN="+token)
	}
	return env
}

// rclone authorize opens the system browser and handles the loopback
// callback. Neither stderr nor the raw session is ever included in errors.
func Authorize(ctx context.Context, provider string) (string, error) {
	b := backend(provider)
	if b == "" {
		return "", ErrAuth
	}
	path, err := rclonePath()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, "authorize", b, "--config", os.DevNull)
	cmd.Env = oauthEnv(provider, "")
	cmd.WaitDelay = 3 * time.Second
	out, err := cmd.Output()
	if err != nil || ctx.Err() != nil {
		return "", ErrAuth
	}
	return parseSession(out)
}
func parseSession(out []byte) (string, error) {
	// rclone surrounds the JSON token with instructions for remote users.
	start := bytes.IndexByte(out, '{')
	end := bytes.LastIndexByte(out, '}')
	if start < 0 || end <= start || end-start > 32768 {
		return "", ErrAuth
	}
	var v struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	raw := out[start : end+1]
	if json.Unmarshal(raw, &v) != nil || v.Access == "" || v.Refresh == "" {
		return "", ErrAuth
	}
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return "", ErrAuth
	}
	return compact.String(), nil
}

func (r Rclone) command(ctx context.Context, op, key string) (*exec.Cmd, error) {
	name := r.Name
	if r.Provider != "" || r.Token != "" {
		if backend(r.Provider) == "" {
			return nil, ErrAuth
		}
		if _, err := parseSession([]byte(r.Token)); err != nil {
			return nil, err
		}
		name = "anlogin"
	}
	if !ValidRemote(name) {
		return nil, errors.New("请填写 rclone remote 名称，不带冒号或路径")
	}
	path, err := rclonePath()
	if err != nil {
		return nil, err
	}
	args := []string{op, name + ":AllNotes/" + key, "--ask-password=false"}
	if op == "lsf" {
		args = append(args, "--files-only")
	}
	if op == "probe" {
		args = []string{"lsf", name + ":", "--dirs-only", "--ask-password=false"}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	if r.Token != "" {
		cmd.Args = append(cmd.Args, "--config", os.DevNull)
		cmd.Env = oauthEnv(r.Provider, r.Token)
	}
	return cmd, nil
}

func (r Rclone) run(ctx context.Context, op, key string, in []byte) ([]byte, error) {
	cmd, err := r.command(ctx, op, key)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(in)
	reader, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, ErrRclone
	}
	data, err := readLimit(reader, maxSize)
	if err != nil {
		reader.Close()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return nil, err
	}
	if waitErr != nil {
		return nil, errors.New("rclone 失败，请检查远端名称、授权和网络。")
	}
	return data, nil
}
func (r Rclone) List(ctx context.Context) ([]string, error) {
	if _, err := r.run(ctx, "mkdir", "", nil); err != nil {
		return nil, err
	}
	data, err := r.run(ctx, "lsf", "", nil)
	return strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n"), err
}
func (r Rclone) Read(ctx context.Context, key string) ([]byte, error) {
	return r.run(ctx, "cat", key, nil)
}
func (r Rclone) Write(ctx context.Context, key string, data []byte) error {
	_, err := r.run(ctx, "rcat", key, data)
	return err
}
func (r Rclone) remove(ctx context.Context, key string) error {
	_, err := r.run(ctx, "deletefile", key, nil)
	return err
}
