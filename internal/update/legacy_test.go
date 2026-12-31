// Compatibility probe for 0.3–0.5 clients. Never link this unsigned-manifest
// protocol into the installer. TestPublishedRelease uses the old parser verbatim.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const releases = "https://github.com/logdns/AllNotes/releases/"
const maxPackage = 64 << 20

var ErrIntegrity = errors.New("安装包校验失败")
var invalidList = errors.New("发布清单无效")
var packageName = regexp.MustCompile(`^allnotes-([0-9]+\.[0-9]+\.[0-9]+)-([A-Za-z0-9.-]+)$`)

type Package struct {
	Label, Name string
	digest      [sha256.Size]byte
	version     string
}

type Release struct {
	Version  string
	Packages []Package
}

func (r Release) NewerThan(current string) bool {
	return semver.IsValid("v"+current) && semver.Compare("v"+r.Version, "v"+current) > 0
}

// Keep the installation choice explicit, especially for portable Windows users.
var formats = map[string][]struct{ suffix, label string }{
	"darwin/arm64":  {{"macos-arm64.dmg", "DMG"}},
	"windows/amd64": {{"windows-x64-setup.exe", "安装版"}, {"windows-x64-portable.zip", "免安装版"}},
	"linux/amd64":   {{"linux-x64.AppImage", "AppImage"}, {"linux-x64.deb", "DEB"}, {"linux-x64.pkg.tar.gz", "Arch"}},
	"android/arm64": {{"android-arm64.apk", "APK"}},
}

func parse(body []byte, platform string) (Release, error) {
	var release Release
	files := make(map[string][sha256.Size]byte)
	for line := range strings.SplitSeq(strings.TrimSpace(string(body)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return Release{}, invalidList
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != sha256.Size {
			return Release{}, invalidList
		}
		name := fields[1]
		if name == "BUILD.txt" {
			continue
		}
		m := packageName.FindStringSubmatch(name)
		if m == nil || !semver.IsValid("v"+m[1]) || (release.Version != "" && m[1] != release.Version) {
			return Release{}, invalidList
		}
		if _, ok := files[name]; ok {
			return Release{}, invalidList
		}
		release.Version = m[1]
		files[name] = [sha256.Size]byte(digest)
	}
	if release.Version == "" {
		return Release{}, invalidList
	}
	for _, format := range formats[platform] {
		name := "allnotes-" + release.Version + "-" + format.suffix
		if digest, ok := files[name]; ok {
			release.Packages = append(release.Packages, Package{Label: format.label, Name: name, digest: digest, version: release.Version})
		}
	}
	return release, nil
}

// GitHub redirects /latest to the release tag and then to its asset CDN.
func redirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) < 6 && u.Scheme == "https" && u.User == nil && (u.Host == "github.com" || u.Host == "release-assets.githubusercontent.com" || u.Host == "objects.githubusercontent.com") {
		return nil
	}
	return errors.New("不支持的更新地址")
}

type Client struct{ Transport http.RoundTripper }

func (client Client) get(ctx context.Context, path string, limit int64, progress func(int)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AllNotes-Updater")
	h := http.Client{Transport: client.Transport, CheckRedirect: redirect, Timeout: 5 * time.Minute}
	res, err := h.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("更新文件过大")
	}
	var reader io.Reader = io.LimitReader(res.Body, limit+1)
	if progress != nil && res.ContentLength > 0 {
		reader = io.TeeReader(reader, &counter{total: res.ContentLength, report: progress})
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("更新文件过大")
	}
	return data, nil
}

type counter struct {
	total, read int64
	last        int
	report      func(int)
}

func (c *counter) Write(data []byte) (int, error) {
	c.read += int64(len(data))
	pct := int(100 * c.read / c.total)
	if pct > c.last {
		c.last = pct
		c.report(pct)
	}
	return len(data), nil
}

func (client Client) Check(ctx context.Context, platform string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body, err := client.get(ctx, "latest/download/SHA256SUMS", 32<<10, nil)
	if err != nil {
		return Release{}, err
	}
	return parse(body, platform)
}

func (client Client) Download(ctx context.Context, pkg Package, progress func(int)) ([]byte, error) {
	if !packageName.MatchString(pkg.Name) || pkg.version == "" {
		return nil, invalidList
	}
	data, err := client.get(ctx, "download/v"+pkg.version+"/"+pkg.Name, maxPackage, progress)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || sha256.Sum256(data) != pkg.digest {
		return nil, ErrIntegrity
	}
	return data, nil
}
