package main

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/cfgx"
	"github.com/epistemer/i18n"

	"github.com/epistemer/example/internal/settings"
)

// A sign-in code sent through openMessages, as serve and seed wire it,
// lands in the configured directory as <id>.eml, with the code in the body
// and the subject in the locale of the request.
func TestSignInCodeReachesOutboxDir(t *testing.T) {
	tmp := t.TempDir()
	out := filepath.Join(tmp, "outbox")
	ctx := context.Background()
	s, err := settings.LoadSeed(ctx, cfgx.WithArgs(), cfgx.WithEnv(map[string]string{
		"CONFAB_STORAGE_BOLT":                filepath.Join(tmp, "confab.db"),
		"CONFAB_DB_URL":                      "postgres://unused",
		"CONFAB_AUTH_ISSUER":                 "Confab",
		"CONFAB_AUTH_SECRET":                 "test-only-secret-test-only-secret-0123456789",
		"CONFAB_DEMO_PASSWORD":               "unused-unused-unused",
		"CONFAB_MESSAGES_EMAIL_TRANSPORT":    "dir",
		"CONFAB_MESSAGES_DIR_PATH":           out,
		"CONFAB_MESSAGES_EMAIL_FROM_ADDRESS": "confab@confab.example",
		"CONFAB_MESSAGES_EMAIL_FROM_NAME":    "Confab",
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tr := i18n.New(s.Store().DB(), english, s, i18n.WithLogger(quiet))
	if err := tr.Load(); err != nil {
		t.Fatal(err)
	}
	if err := seedArabic(tr); err != nil {
		t.Fatal(err)
	}
	m, sender, closeOutbox, err := openMessages(s, tr, quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOutbox()

	ar := i18n.WithContext(ctx, tr, arabic)
	if err := sender.Send(ar, auth.Message{
		Kind:    auth.MsgSignInCode,
		Channel: auth.ChannelEmail,
		To:      "ada@confab.example",
		User:    "u-ada",
		Code:    "482915",
		Expires: time.Now().Add(10 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(out, "*.eml"))
	if err != nil || len(files) != 1 {
		t.Fatalf("want one .eml in %s, got %v (%v)", out, files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "رمز تسجيل الدخول الخاص بك"; subject != want {
		t.Errorf("subject = %q, want %q", subject, want)
	}
	if !strings.Contains(string(raw), "482915") {
		t.Errorf("the code is not in %s:\n%s", files[0], raw)
	}
}
