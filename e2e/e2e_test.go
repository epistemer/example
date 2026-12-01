// Package e2e drives the built app in a real browser: sign in, create and
// publish an event, review a talk (neozp roadmap I2).
//
// It needs PostgreSQL and Chrome, so it runs only when CONFAB_E2E is set
// (`make e2e`, and CI). It builds the binary, creates a throwaway database
// next to the one in CONFAB_DB_URL, migrates and seeds it, runs `serve` on a
// free port in a temporary directory, and drives Chrome through chromedp.
package e2e

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type app struct {
	URL      string
	Dir      string
	Email    string
	Password string
}

// start builds and runs the app, and returns where it listens.
func start(t *testing.T) *app {
	t.Helper()
	if os.Getenv("CONFAB_E2E") == "" {
		t.Skip("set CONFAB_E2E=1 (needs PostgreSQL and Chrome): make e2e")
	}
	admin := os.Getenv("CONFAB_DB_URL")
	if admin == "" {
		t.Fatal("CONFAB_DB_URL is empty: source dev.env")
	}
	ctx := context.Background()

	// A database of its own, dropped after.
	name := fmt.Sprintf("confab_e2e_%d", time.Now().UnixNano())
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = conn.Close(ctx)
	})
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name

	dir := t.TempDir()
	bin := filepath.Join(dir, "confab")
	build := exec.Command("go", "build", "-o", bin, "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	a := &app{URL: "http://" + addr, Dir: dir, Email: "ada@confab.example", Password: "e2e-password-that-is-long-enough"}
	env := append(os.Environ(),
		"CONFAB_DB_URL="+u.String(),
		"CONFAB_SERVER_ADDR="+addr,
		"CONFAB_SERVER_PUBLIC_URL="+a.URL,
		"CONFAB_DEMO_EMAIL="+a.Email,
		"CONFAB_DEMO_PASSWORD="+a.Password,
	)
	run := func(args ...string) *exec.Cmd {
		c := exec.Command(bin, args...)
		c.Dir = dir
		c.Env = env
		return c
	}
	for _, step := range []string{"migrate", "seed"} {
		if out, err := run(step).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", step, err, out)
		}
	}
	srv := run("serve")
	var log strings.Builder
	srv.Stdout, srv.Stderr = &log, &log
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Process.Signal(os.Interrupt)
		_ = srv.Wait()
		if t.Failed() {
			t.Logf("serve's log:\n%s", log.String())
		}
	})
	deadline := time.Now().Add(20 * time.Second)
	for {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve never listened:\n%s", log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	return a
}
