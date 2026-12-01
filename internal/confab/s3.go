package confab

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// S3 is a hand-written client for the three calls a photo needs, against
// any S3-compatible server in path style (MinIO, Garage, Ceph and the like):
// PUT, GET and DELETE of an object, signed with Signature Version 4. It is
// what files' brief learns from (neozp roadmap I4, findings F60 onward):
// every call holds the whole object in memory, which is fine for a 2 MiB
// photo and wrong for anything larger.
type S3 struct {
	Endpoint  string // https://s3.example.org, no path
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
	Client    *http.Client
	Now       func() time.Time
}

// ErrS3 is a refusal by the server, with its status and message.
type S3Error struct {
	Status int
	Body   string
}

func (e *S3Error) Error() string {
	return fmt.Sprintf("s3: %d %s", e.Status, strings.TrimSpace(e.Body))
}

// Put stores body under key.
func (c *S3) Put(ctx context.Context, key, contentType string, body []byte) error {
	req, err := c.request(ctx, http.MethodPut, key, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.do(req, body)
	if err != nil {
		return err
	}
	return c.drain(resp, http.StatusOK)
}

// Get returns an object and when it was last modified; ErrNotFound if the
// server has no such key.
func (c *S3) Get(ctx context.Context, key string) ([]byte, time.Time, error) {
	req, err := c.request(ctx, http.MethodGet, key, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	resp, err := c.do(req, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, time.Time{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, time.Time{}, &S3Error{resp.StatusCode, string(b)}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, time.Time{}, err
	}
	mod, _ := http.ParseTime(resp.Header.Get("Last-Modified"))
	return b, mod, nil
}

// Delete removes an object; a missing one is no error (S3 answers 204 too).
func (c *S3) Delete(ctx context.Context, key string) error {
	req, err := c.request(ctx, http.MethodDelete, key, nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req, nil)
	if err != nil {
		return err
	}
	return c.drain(resp, http.StatusNoContent, http.StatusOK)
}

func (c *S3) drain(resp *http.Response, ok ...int) error {
	defer resp.Body.Close()
	for _, s := range ok {
		if resp.StatusCode == s {
			_, _ = io.Copy(io.Discard, resp.Body)
			return nil
		}
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	return &S3Error{resp.StatusCode, string(b)}
}

func (c *S3) request(ctx context.Context, method, key string, body []byte) (*http.Request, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("s3 endpoint: %w", err)
	}
	u.Path = "/" + c.Bucket + "/" + key
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	return http.NewRequestWithContext(ctx, method, u.String(), r)
}

func (c *S3) do(req *http.Request, body []byte) (*http.Response, error) {
	c.sign(req, body)
	cl := c.Client
	if cl == nil {
		cl = &http.Client{Timeout: 30 * time.Second}
	}
	return cl.Do(req)
}

// sign adds Signature Version 4 headers: the canonical request is the method,
// the path, no query, the signed headers (host, x-amz-content-sha256,
// x-amz-date) and the payload's hash.
func (c *S3) sign(req *http.Request, body []byte) {
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	now = now.UTC()
	date, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	sum := sha256.Sum256(body)
	payload := hex.EncodeToString(sum[:])
	req.Header.Set("x-amz-date", stamp)
	req.Header.Set("x-amz-content-sha256", payload)

	headers := map[string]string{"host": req.URL.Host, "x-amz-content-sha256": payload, "x-amz-date": stamp}
	names := make([]string, 0, len(headers))
	for n := range headers {
		names = append(names, n)
	}
	sort.Strings(names)
	var canon strings.Builder
	for _, n := range names {
		canon.WriteString(n + ":" + headers[n] + "\n")
	}
	signed := strings.Join(names, ";")
	creq := strings.Join([]string{req.Method, req.URL.EscapedPath(), "", canon.String(), signed, payload}, "\n")
	scope := date + "/" + c.Region + "/s3/aws4_request"
	h := sha256.Sum256([]byte(creq))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(h[:])

	k := hmacSHA256([]byte("AWS4"+c.SecretKey), date)
	k = hmacSHA256(k, c.Region)
	k = hmacSHA256(k, "s3")
	k = hmacSHA256(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
