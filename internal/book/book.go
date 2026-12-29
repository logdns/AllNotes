// Package book holds the offline library. A snapshot never contains credentials.
package book

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Revision struct {
	Device string
	Seq    uint64
}

type Note struct {
	ID, Folder, Title, Body, Text string
	Pinned, Deleted               bool
	Edited                        time.Time
	Rev                           Revision
}

func (n Note) Name() string {
	if s := strings.TrimSpace(n.Title); s != "" {
		return s
	}
	return "新建备忘录"
}

type Snapshot struct {
	Version int
	Seen    map[string]uint64
	Notes   []Note
	Folders []string
}

func Empty() Snapshot { return Snapshot{Version: 1, Seen: map[string]uint64{}} }

func ID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s Snapshot) Clone() Snapshot {
	s.Seen = maps.Clone(s.Seen)
	s.Folders = slices.Clone(s.Folders)
	s.Notes = slices.Clone(s.Notes)
	return s
}

func (s *Snapshot) AddFolder(folder string) {
	if !slices.Contains(s.Folders, folder) {
		s.Folders = append(s.Folders, folder)
	}
}

func (s Snapshot) Get(id string) (Note, bool) {
	for _, n := range s.Notes {
		if n.ID == id {
			return n, true
		}
	}
	return Note{}, false
}

func (s *Snapshot) Put(device string, n Note) {
	s.Seen[device]++
	n.Rev = Revision{device, s.Seen[device]}
	s.AddFolder(n.Folder)
	for i, old := range s.Notes {
		if old.ID == n.ID {
			s.Notes[i] = n
			return
		}
	}
	s.Notes = append(s.Notes, n)
}

// Merge is an observed-remove set. An absent revision is only obsolete if
// the other replica actually observed it. A concurrent edit stays readable.
func (s *Snapshot) Merge(other Snapshot) {
	known := map[Revision]bool{}
	for _, n := range other.Notes {
		known[n.Rev] = true
	}
	s.Notes = slices.DeleteFunc(s.Notes, func(n Note) bool {
		return !known[n.Rev] && other.Seen[n.Rev.Device] >= n.Rev.Seq
	})
	byID := make(map[string]int, len(s.Notes))
	for i, n := range s.Notes {
		byID[n.ID] = i
	}
	for _, n := range other.Notes {
		if s.Seen[n.Rev.Device] >= n.Rev.Seq {
			continue
		}
		if i, exists := byID[n.ID]; exists {
			// Both peers give the same branch the same identity, even offline.
			if s.Notes[i].Rev.Device > n.Rev.Device {
				s.Notes[i], n = n, s.Notes[i]
			}
			n.ID = "conflict-" + n.Rev.Device + "-" + strconv.FormatUint(n.Rev.Seq, 10)
			for {
				if _, exists := byID[n.ID]; !exists {
					break
				}
				n.ID += "~"
			}
			n.Title = n.Name() + "（冲突副本）"
		}
		byID[n.ID] = len(s.Notes)
		s.Notes = append(s.Notes, n)
	}
	for k, v := range other.Seen {
		s.Seen[k] = max(s.Seen[k], v)
	}
	for _, name := range other.Folders {
		s.AddFolder(name)
	}
}

func Decode(data []byte) (Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return s, err
	}
	if s.Version != 1 || s.Seen == nil {
		return s, errors.New("不支持的笔记库版本")
	}
	ids := map[string]bool{}
	revisions := map[Revision]bool{}
	for _, n := range s.Notes {
		if n.ID == "" || ids[n.ID] || n.Folder == "" || n.Rev.Device == "" || n.Rev.Seq == 0 || s.Seen[n.Rev.Device] < n.Rev.Seq || revisions[n.Rev] {
			return s, errors.New("笔记版本数据异常")
		}
		ids[n.ID] = true
		revisions[n.Rev] = true
	}
	return s, nil
}

func Save(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".allnotes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func Open(dir string, seed func() Snapshot) (Snapshot, string, error) {
	path := filepath.Join(dir, "library.json")
	var device string
	idPath := filepath.Join(dir, "device.json")
	id, err := os.ReadFile(idPath)
	if errors.Is(err, os.ErrNotExist) {
		device = ID()
		err = Save(idPath, device)
	} else if err == nil {
		err = json.Unmarshal(id, &device)
	}
	if err != nil {
		return Snapshot{}, "", err
	}
	if _, err := hex.DecodeString(device); err != nil || len(device) != 32 {
		return Snapshot{}, "", errors.New("无效的设备 ID")
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s := seed()
		return s, device, Save(path, s)
	}
	if err != nil {
		return Snapshot{}, "", err
	}
	s, err := Decode(b)
	return s, device, err
}
