package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"time"

	"allnotes/internal/book"
)

// Backups live beside but never match the per-device snapshot names.
// Only this package can issue a delete and only for a valid backup key.
type Archive interface {
	Store
	remove(context.Context, string) error
}

func (f Folder) remove(ctx context.Context, key string) error { return f.Dir.Remove(key) }
func (h HTTP) remove(ctx context.Context, key string) error {
	_, err := h.request(ctx, "DELETE", key, nil, nil)
	return err
}

func Probe(ctx context.Context, s Store) error {
	if r, ok := s.(Rclone); ok {
		_, err := r.run(ctx, "probe", "", nil)
		return err
	}
	_, err := s.List(ctx)
	return err
}

const prefix = "allnotes-backup-"
const layout = "20060102T150405Z"

var backupKey = regexp.MustCompile(`^allnotes-backup-[0-9]{8}T[0-9]{6}Z-([1-9][0-9]{0,7})-[0-9a-f]{32}\.json$`)
var errBackup = errors.New("无效备份")

func BackupInfo(key string) (time.Time, int, bool) {
	match := backupKey.FindStringSubmatch(key)
	if match == nil {
		return time.Time{}, 0, false
	}
	size, err := strconv.Atoi(match[1])
	if err != nil || size > maxSize {
		return time.Time{}, 0, false
	}
	at, err := time.Parse(layout, key[len(prefix):len(prefix)+len(layout)])
	return at, size, err == nil
}

func Backups(ctx context.Context, s Store) ([]string, error) {
	names, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, name := range names {
		if _, _, ok := BackupInfo(name); ok {
			keys = append(keys, name)
		}
	}
	slices.Sort(keys)
	slices.Reverse(keys)
	return slices.Compact(keys), nil
}
func Backup(ctx context.Context, s Store, snap book.Snapshot, now time.Time) (string, error) {
	data, err := json.Marshal(snap)
	if err != nil {
		return "", err
	}
	if len(data) > maxSize {
		return "", errors.New("笔记库超出 64 MiB 同步上限")
	}
	if _, err := book.Decode(data); err != nil {
		return "", err
	}
	key := prefix + now.UTC().Format(layout) + "-" + strconv.Itoa(len(data)) + "-" + book.ID() + ".json"
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err = s.Write(ctx, key, data); err != nil {
		return "", err
	}
	return key, nil
}
func LoadBackup(ctx context.Context, s Store, key string) (book.Snapshot, []byte, error) {
	_, size, ok := BackupInfo(key)
	if !ok {
		return book.Snapshot{}, nil, errBackup
	}
	data, err := s.Read(ctx, key)
	if err != nil {
		return book.Snapshot{}, nil, err
	}
	if len(data) != size {
		return book.Snapshot{}, nil, errBackup
	}
	snap, err := book.Decode(data)
	return snap, data, err
}
func DeleteBackup(ctx context.Context, s Archive, key string) error {
	if _, _, ok := BackupInfo(key); !ok {
		return errBackup
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.remove(ctx, key)
}
