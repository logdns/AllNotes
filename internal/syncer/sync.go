// Package syncer trades per-device snapshots; no shared index or clock ordering.
package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"regexp"

	"allnotes/internal/book"
)

type Store interface {
	List(context.Context) ([]string, error)
	Read(context.Context, string) ([]byte, error)
	Write(context.Context, string, []byte) error
}

const maxSize = 64 << 20

var valid = regexp.MustCompile("^allnotes-[0-9a-f]{32}\\.json$")

func readLimit(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("同步文件过大")
	}
	return data, err
}

func Exchange(ctx context.Context, store Store, device string, local book.Snapshot) (book.Snapshot, error) {
	name := "allnotes-" + device + ".json"
	if !valid.MatchString(name) {
		return book.Snapshot{}, errors.New("无效的设备编号")
	}
	merged := local.Clone()
	names, err := store.List(ctx)
	if err != nil {
		return book.Snapshot{}, err
	}
	for _, key := range names {
		if !valid.MatchString(key) {
			continue
		}
		if ctx.Err() != nil {
			return book.Snapshot{}, ctx.Err()
		}
		data, err := store.Read(ctx, key)
		if err != nil {
			return book.Snapshot{}, err
		}
		remote, err := book.Decode(data)
		if err != nil {
			return book.Snapshot{}, err
		}
		merged.Merge(remote)
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return book.Snapshot{}, err
	}
	if len(data) > maxSize {
		return book.Snapshot{}, errors.New("笔记库超出 64 MiB 同步上限")
	}
	if ctx.Err() != nil {
		return book.Snapshot{}, ctx.Err()
	}
	return merged, store.Write(ctx, name, data)
}

// Directory includes NSGo's native file picker grants (Android SAF included).
type Directory interface {
	fs.ReadDirFS
	Create(string) (io.WriteCloser, error)
	Rename(string, string) error
	Remove(string) error
}
type Folder struct{ Dir Directory }

func (f Folder) List(ctx context.Context) ([]string, error) {
	entries, err := f.Dir.ReadDir(".")
	var out []string
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			out = append(out, entry.Name())
		}
	}
	return out, err
}
func (f Folder) Read(ctx context.Context, key string) ([]byte, error) {
	file, err := f.Dir.Open(key)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readLimit(file, maxSize)
}
func (f Folder) Write(ctx context.Context, key string, data []byte) error {
	tmp := "allnotes-" + book.ID() + ".tmp"
	file, err := f.Dir.Create(tmp)
	if err != nil {
		return err
	}
	n, err := file.Write(data)
	closeErr := file.Close()
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = f.Dir.Rename(tmp, key)
	}
	if err != nil {
		f.Dir.Remove(tmp)
	}
	return err
}
