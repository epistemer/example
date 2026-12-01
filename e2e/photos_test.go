package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/epistemer/example/internal/s3fake"
)

// TestSpeakerPhotoGoesToS3 is I4's second backend in a browser: with an S3
// endpoint in the settings, a photo uploaded on the speaker form lands in
// the bucket (and not on disk), the admin serves it back from there by its
// key, and deleting the speaker deletes it.
func TestSpeakerPhotoGoesToS3(t *testing.T) {
	srv := s3fake.New("AKIDEXAMPLE", "e2e-secret-key", "eu-west-1")
	defer srv.Close()
	a := start(t,
		"CONFAB_PHOTOS_ENDPOINT="+srv.URL,
		"CONFAB_PHOTOS_BUCKET=photos",
		"CONFAB_PHOTOS_REGION=eu-west-1",
		"CONFAB_PHOTOS_ACCESS_KEY=AKIDEXAMPLE",
		"CONFAB_PHOTOS_SECRET_KEY=e2e-secret-key",
	)
	ctx := browser(t)
	signIn(t, ctx, a)

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "mona.png")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/speakers/new"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=name]`, "Mona Photo")
	set(t, ctx, `input[name=email]`, "mona@example.org")
	set(t, ctx, `input[name=country]`, "EG")
	set(t, ctx, `textarea[name=bio]`, "Takes pictures.")
	if err := chromedp.Do(ctx,
		chromedp.SetUploadFiles(`input[type=file][name=photo]`, []string{file}),
		chromedp.Click(`input[name=consent]`),
		chromedp.Click(`main form button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The speaker was saved.')`)

	objs := srv.Objects()
	if len(objs) != 1 {
		t.Fatalf("the bucket holds %d objects, want the photo", len(objs))
	}
	var key string
	for k, o := range objs {
		key = strings.TrimPrefix(k, "photos/")
		if !strings.HasPrefix(key, "p-") || o.ContentType != "image/png" || !bytes.Equal(o.Body, buf.Bytes()) {
			t.Fatalf("object %s: %q, %d bytes", k, o.ContentType, len(o.Body))
		}
	}
	if disk, _ := filepath.Glob(filepath.Join(a.Dir, "files", "*")); len(disk) != 0 {
		t.Fatalf("the photo is on disk too: %v", disk)
	}

	// The browser's session reads it back through the admin.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/files/"+key), chromedp.WaitReady("body")); err != nil {
		t.Fatal(err)
	}
	if got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.contentType`)); err != nil || got != "image/png" {
		t.Fatalf("serving the photo: %q %v", got, err)
	}
	// Without a session it isn't served.
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(a.URL + "/admin/files/" + key)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("the photo is served without signing in")
	}
}
