package syncer

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

// Rclone uses an existing named remote. Credentials stay with rclone.
type Rclone struct{ Name string }

var remoteName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")

func (r Rclone) run(ctx context.Context, op, key string, in []byte) ([]byte, error) {
	if !remoteName.MatchString(r.Name) {
		return nil, errors.New("请填写 rclone remote 名称，不带冒号或路径")
	}
	cmd := exec.CommandContext(ctx, "rclone", op, r.Name+":AllNotes/"+key)
	if op == "lsf" {
		cmd.Args = append(cmd.Args, "--files-only")
	}
	cmd.Stdin = bytes.NewReader(in)
	reader, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, errors.New("未找到 rclone，请安装并检查 PATH")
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
		return nil, errors.New("rclone " + op + " 失败，请检查远端名称、授权和网络")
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
