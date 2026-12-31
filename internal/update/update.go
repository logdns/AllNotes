// Package update confines the native signed updater's network requests to
// GitHub. NSGo verifies the pinned manifest, selects the installed format,
// checks the staged file and owns the platform-specific installation.
package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

const MaxPackage = 64 << 20

// NSGo follows redirects itself. Check every hop, including resumed requests.
// The caller's context cancels the whole operation; ctx bounds one native request.
type Network struct {
	Operation context.Context
	Transport http.RoundTripper
}

func (n Network) Get(ctx context.Context, raw string, headers map[string][]string, dst io.Writer, progress func(int64, int64)) (int, map[string][]string, error) {
	if err := n.Operation.Err(); err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(n.Operation, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return 0, nil, err
	}
	u := req.URL
	if u.Scheme != "https" || u.User != nil || (u.Host != "github.com" && u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") {
		return 0, nil, errors.New("untrusted update host")
	}
	for k, v := range headers {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", "AllNotes-Updater")
	client := http.Client{Transport: n.Transport, Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusPartialContent {
		if res.ContentLength > MaxPackage {
			return 0, nil, errors.New("update too large")
		}
		if progress != nil {
			dst = io.MultiWriter(dst, &meter{total: max(0, res.ContentLength), progress: progress})
		}
		var count int64
		count, err = io.Copy(dst, io.LimitReader(res.Body, MaxPackage+1))
		if count > MaxPackage {
			return 0, nil, errors.New("update too large")
		}
	}
	return res.StatusCode, res.Header, err
}

type meter struct {
	loaded, total int64
	progress      func(int64, int64)
}

func (m *meter) Write(b []byte) (int, error) {
	m.loaded += int64(len(b))
	m.progress(m.loaded, m.total)
	return len(b), nil
}
