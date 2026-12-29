package syncer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// HTTP points at a DAV collection, or a bucket root when Region is set.
type HTTP struct {
	Endpoint, User, Secret, Region string
	transport                      http.RoundTripper
}

// Validate before persisting the endpoint as well as before sending credentials.
func ValidEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(endpoint, "?#")
}

func (h HTTP) request(ctx context.Context, method, key string, q url.Values, data []byte) ([]byte, error) {
	if !ValidEndpoint(h.Endpoint) {
		return nil, errors.New("请填写不含账号和查询参数的 HTTPS 地址")
	}
	u, _ := url.Parse(h.Endpoint)
	u.Path = strings.TrimRight(u.Path, "/") + "/" + key
	u.RawPath = ""
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if method == "PROPFIND" {
		req.Header.Set("Depth", "1")
		req.Header.Set("Content-Type", "application/xml")
	}
	if method == "PUT" {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.Region == "" {
		req.SetBasicAuth(h.User, h.Secret)
	} else {
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		req.Header.Set("X-Amz-Content-Sha256", hash)
		signer := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
		err = signer.SignHTTP(ctx, aws.Credentials{AccessKeyID: h.User, SecretAccessKey: h.Secret}, req, hash, "s3", h.Region, time.Now())
		if err != nil {
			return nil, err
		}
	}
	client := http.Client{Transport: h.transport, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: HTTP %d", method, resp.StatusCode)
	}
	limit := int64(maxSize)
	if key == "" {
		limit = 4 << 20
	}
	return readLimit(resp.Body, limit)
}

func (h HTTP) List(ctx context.Context) ([]string, error) {
	var keys []string
	if h.Region == "" {
		data, err := h.request(ctx, "PROPFIND", "", nil, []byte(`<propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`))
		if err != nil {
			return nil, err
		}
		var response struct {
			XMLName xml.Name `xml:"multistatus"`
			Hrefs   []string `xml:"response>href"`
		}
		if err = xml.Unmarshal(data, &response); err != nil {
			return nil, err
		}
		for _, s := range response.Hrefs {
			u, err := url.Parse(s)
			if err != nil {
				return nil, err
			}
			if !strings.HasSuffix(u.Path, "/") {
				keys = append(keys, path.Base(u.Path))
			}
		}
		return keys, nil
	}
	query := url.Values{"list-type": {"2"}, "prefix": {"allnotes-"}}
	for {
		data, err := h.request(ctx, "GET", "", query, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			XMLName               xml.Name `xml:"ListBucketResult"`
			Keys                  []string `xml:"Contents>Key"`
			IsTruncated           bool
			NextContinuationToken string
		}
		if err = xml.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		keys = append(keys, page.Keys...)
		if !page.IsTruncated {
			return keys, nil
		}
		if page.NextContinuationToken == "" || page.NextContinuationToken == query.Get("continuation-token") {
			return nil, errors.New("S3 分页令牌缺失")
		}
		query.Set("continuation-token", page.NextContinuationToken)
	}
}
func (h HTTP) Read(ctx context.Context, key string) ([]byte, error) {
	return h.request(ctx, "GET", key, nil, nil)
}
func (h HTTP) Write(ctx context.Context, key string, data []byte) error {
	_, err := h.request(ctx, "PUT", key, nil, data)
	return err
}
