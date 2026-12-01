// Package s3fake is an in-memory S3-compatible server for tests (neozp
// roadmap I4): path-style PUT, GET and DELETE of objects, refusing a request
// whose Signature Version 4 doesn't verify. It checks the signature by
// recomputing it from the request as the AWS documentation describes, so it
// doesn't share code with the client under test.
package s3fake

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Server is the fake. Objects are keyed by "bucket/key".
type Server struct {
	*httptest.Server
	Access, Secret, Region string

	mu      sync.Mutex
	objects map[string]Object
	// Requests counts the calls by "METHOD /path", for tests.
	Requests []string
}

// Object is a stored object.
type Object struct {
	Body        []byte
	ContentType string
	Modified    time.Time
}

// New starts a server accepting one key pair.
func New(access, secret, region string) *Server {
	s := &Server{Access: access, Secret: secret, Region: region, objects: map[string]Object{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Objects returns a copy of what is stored.
func (s *Server) Objects() map[string]Object {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Object, len(s.objects))
	for k, v := range s.objects {
		out[k] = v
	}
	return out
}

var authRE = regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=([^/]+)/(\d{8})/([^/]+)/s3/aws4_request, SignedHeaders=([^,]+), Signature=([0-9a-f]{64})$`)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if err := s.verify(r, body); err != "" {
		http.Error(w, "<Error><Code>SignatureDoesNotMatch</Code><Message>"+err+"</Message></Error>", http.StatusForbidden)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.Path)
	switch r.Method {
	case http.MethodPut:
		s.objects[key] = Object{Body: body, ContentType: r.Header.Get("Content-Type"), Modified: time.Now().UTC()}
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		o, ok := s.objects[key]
		if !ok {
			http.Error(w, "<Error><Code>NoSuchKey</Code></Error>", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", o.ContentType)
		w.Header().Set("Last-Modified", o.Modified.Format(http.TimeFormat))
		_, _ = w.Write(o.Body)
	case http.MethodDelete:
		delete(s.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// verify answers "" when the request is signed with s's key pair.
func (s *Server) verify(r *http.Request, body []byte) string {
	m := authRE.FindStringSubmatch(r.Header.Get("Authorization"))
	if m == nil {
		return "no AWS4-HMAC-SHA256 authorization"
	}
	access, date, region, signedHeaders, sig := m[1], m[2], m[3], m[4], m[5]
	if access != s.Access || region != s.Region {
		return "unknown access key or region"
	}
	stamp := r.Header.Get("x-amz-date")
	if !strings.HasPrefix(stamp, date) {
		return "x-amz-date doesn't match the credential's date"
	}
	sum := sha256.Sum256(body)
	if got := r.Header.Get("x-amz-content-sha256"); got != hex.EncodeToString(sum[:]) {
		return "x-amz-content-sha256 isn't the body's hash"
	}
	var canon strings.Builder
	for _, h := range strings.Split(signedHeaders, ";") {
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		canon.WriteString(h + ":" + strings.TrimSpace(v) + "\n")
	}
	creq := r.Method + "\n" + awsPath(r.URL.Path) + "\n" + r.URL.RawQuery + "\n" + canon.String() + "\n" + signedHeaders + "\n" + hex.EncodeToString(sum[:])
	h := sha256.Sum256([]byte(creq))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + date + "/" + region + "/s3/aws4_request\n" + hex.EncodeToString(h[:])
	k := mac([]byte("AWS4"+s.Secret), date)
	k = mac(k, region)
	k = mac(k, "s3")
	k = mac(k, "aws4_request")
	if hex.EncodeToString(mac(k, toSign)) != sig {
		return "the signature doesn't match"
	}
	return ""
}

// awsPath is the canonical URI S3 builds for the decoded path it received:
// UriEncode of every byte but A-Z a-z 0-9 - . _ ~, with "/" kept. It doesn't
// trust the client's own encoding, as the real servers don't.
func awsPath(p string) string {
	const hexUpper = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~', c == '/':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hexUpper[c>>4])
			b.WriteByte(hexUpper[c&15])
		}
	}
	return b.String()
}

func mac(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
