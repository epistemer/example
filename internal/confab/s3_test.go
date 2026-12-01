package confab_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/s3fake"
)

func client(srv *s3fake.Server) *confab.S3 {
	return &confab.S3{Endpoint: srv.URL, Bucket: "photos", Region: srv.Region, AccessKey: srv.Access, SecretKey: srv.Secret}
}

func TestS3RoundTrip(t *testing.T) {
	srv := s3fake.New("AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "eu-west-1")
	defer srv.Close()
	c := client(srv)
	ctx := context.Background()
	if err := c.Put(ctx, "p-0123", "image/png", []byte("png bytes")); err != nil {
		t.Fatal(err)
	}
	b, mod, err := c.Get(ctx, "p-0123")
	if err != nil || string(b) != "png bytes" || mod.IsZero() {
		t.Fatalf("get: %q %v %v", b, mod, err)
	}
	if o := srv.Objects()["photos/p-0123"]; o.ContentType != "image/png" {
		t.Errorf("content type %q", o.ContentType)
	}
	if err := c.Delete(ctx, "p-0123"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Get(ctx, "p-0123"); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if err := c.Delete(ctx, "p-0123"); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
}

// Keys with the characters net/url leaves alone and S3 encodes still sign, a
// key that would leave the bucket is refused before it is signed, and a
// redirect isn't followed.
func TestS3KeysAndRedirects(t *testing.T) {
	srv := s3fake.New("AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "eu-west-1")
	defer srv.Close()
	c := client(srv)
	ctx := context.Background()
	for _, key := range []string{"photos/speaker@example.org.jpg", "a+b=c;d,e:f$g&h.png", "sp ace/ünï.png", "~tilde_-.x"} {
		if err := c.Put(ctx, key, "image/png", []byte("x")); err != nil {
			t.Errorf("put %q: %v", key, err)
			continue
		}
		if b, _, err := c.Get(ctx, key); err != nil || string(b) != "x" {
			t.Errorf("get %q: %q %v", key, b, err)
		}
	}
	for _, bad := range []string{"", "/abs", "../other/obj", "a/../b", "a/./b"} {
		if err := c.Put(ctx, bad, "", []byte("x")); err == nil {
			t.Errorf("put %q was signed", bad)
		}
	}
	if err := (&confab.S3{Endpoint: srv.URL, Bucket: "a/b", Region: srv.Region}).Put(ctx, "k", "", []byte("x")); err == nil {
		t.Error("a bucket with a slash was signed")
	}
	if err := c.Put(ctx, "big", "", make([]byte, 32<<20+1)); err == nil {
		t.Error("an object past the limit was sent")
	}
	// A server that answers a redirect: not followed, not a success.
	redirect := httptest.NewServer(http.RedirectHandler("/elsewhere", http.StatusTemporaryRedirect))
	defer redirect.Close()
	r := &confab.S3{Endpoint: redirect.URL, Bucket: "photos", Region: "eu-west-1", AccessKey: "a", SecretKey: "s"}
	if err := r.Put(ctx, "k", "", []byte("x")); err == nil {
		t.Error("a redirected PUT counted as stored")
	}
	if err := r.Delete(ctx, "k"); err == nil {
		t.Error("a redirected DELETE counted as done")
	}
}

func TestS3RefusesAWrongSecret(t *testing.T) {
	srv := s3fake.New("AKIDEXAMPLE", "right-secret", "us-east-1")
	defer srv.Close()
	c := client(srv)
	c.SecretKey = "wrong-secret"
	err := c.Put(context.Background(), "k", "text/plain", []byte("x"))
	var se *confab.S3Error
	if !errors.As(err, &se) || se.Status != 403 {
		t.Fatalf("a wrong secret: %v", err)
	}
}

func header(t *testing.T, name string, body []byte) *multipart.FileHeader {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="f"; filename="`+name+`"`)
	part, _ := w.CreatePart(h)
	_, _ = part.Write(body)
	_ = w.Close()
	form, err := multipart.NewReader(&buf, w.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	return form.File["f"][0]
}

var png = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)

func TestPhotosGoToS3AndSlidesStayOnDisk(t *testing.T) {
	srv := s3fake.New("AKIDEXAMPLE", "secret", "us-east-1")
	defer srv.Close()
	ctx := context.Background()
	fs, err := confab.NewFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fs.WithPhotos(client(srv))

	photo, err := fs.PutPhoto(ctx, header(t, "layla.png", png))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(photo.Key, "p-") || photo.ContentType != "image/png" {
		t.Fatalf("photo: %+v", photo)
	}
	if len(srv.Objects()) != 1 {
		t.Fatalf("the bucket holds %d objects", len(srv.Objects()))
	}
	slide, err := fs.Put(header(t, "slides.pdf", []byte("%PDF-1.4 x")))
	if err != nil || strings.HasPrefix(slide.Key, "p-") {
		t.Fatalf("slide: %+v %v", slide, err)
	}
	if len(srv.Objects()) != 1 {
		t.Fatal("a slide reached the bucket")
	}

	// Open reads each from where it lives, by its key alone.
	for _, k := range []string{photo.Key, slide.Key} {
		f, err := fs.Open(ctx, k)
		if err != nil {
			t.Fatalf("open %s: %v", k, err)
		}
		if b, _ := io.ReadAll(f); len(b) == 0 {
			t.Errorf("%s is empty", k)
		}
		f.Close()
	}
	if err := fs.Delete(photo.Key, slide.Key); err != nil {
		t.Fatal(err)
	}
	if len(srv.Objects()) != 0 {
		t.Fatal("the photo is still in the bucket")
	}
	if _, err := fs.Open(ctx, photo.Key); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("a deleted photo opens: %v", err)
	}
	// A photo bigger than the cap is refused before anything is sent.
	big := header(t, "big.png", append(append([]byte{}, png...), bytes.Repeat([]byte{1}, 5<<20)...))
	if _, err := fs.PutPhoto(ctx, big); !errors.Is(err, confab.ErrPhotoTooLarge) {
		t.Fatalf("a 5 MiB photo: %v", err)
	}
	if len(srv.Objects()) != 0 {
		t.Fatal("a refused photo was sent")
	}
}

func TestWithoutAPhotoStorePhotosStayOnDisk(t *testing.T) {
	fs, err := confab.NewFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := fs.PutPhoto(context.Background(), header(t, "a.png", png))
	if err != nil || strings.HasPrefix(p.Key, "p-") {
		t.Fatalf("%+v %v", p, err)
	}
}
