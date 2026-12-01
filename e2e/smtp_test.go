package e2e

import (
	"bufio"
	"net"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// smtpSink is a minimal SMTP server on the loopback that keeps what it is
// sent: the transport under test is messages/smtp, which is what an
// organiser's mail server would see. It speaks no TLS, which messages/smtp
// allows only for a loopback host with no credentials.
type smtpSink struct {
	l  net.Listener
	mu sync.Mutex
	in []string // each accepted message's raw data
}

func newSMTPSink(t *testing.T) *smtpSink {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &smtpSink{l: l}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *smtpSink) hostPort() (string, string) {
	h, p, _ := net.SplitHostPort(s.l.Addr().String())
	return h, p
}

func (s *smtpSink) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	say("220 sink ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
		case strings.HasPrefix(cmd, "EHLO"):
			say("250-sink")
			say("250 8BITMIME")
		case strings.HasPrefix(cmd, "HELO"), strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"), cmd == "RSET", cmd == "NOOP":
			say("250 ok")
		case cmd == "DATA":
			say("354 end with <CRLF>.<CRLF>")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.in = append(s.in, data.String())
			s.mu.Unlock()
			say("250 queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("502 not here")
		}
	}
}

var softBreak = regexp.MustCompile(`=\r?\n`)

// code waits for a sign-in email in the sink and returns its code.
func (s *smtpSink) code(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		msgs := append([]string(nil), s.in...)
		s.mu.Unlock()
		for _, m := range msgs {
			if m2 := code.FindStringSubmatch(softBreak.ReplaceAllString(m, "")); m2 != nil {
				return m2[1]
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("no sign-in email reached the SMTP sink")
	return ""
}

// TestSMTPDelivery is the organiser's real mail path: the same sign-in as
// the dev outbox, but delivered by messages/smtp to a mail server.
func TestSMTPDelivery(t *testing.T) {
	sink := newSMTPSink(t)
	host, port := sink.hostPort()
	a := start(t,
		"CONFAB_MESSAGES_EMAIL_TRANSPORT=smtp",
		"CONFAB_MESSAGES_SMTP_HOST="+host,
		"CONFAB_MESSAGES_SMTP_PORT="+port,
		"CONFAB_MESSAGES_SMTP_TLS=none",
	)
	ctx := browser(t)
	passwordStep(t, ctx, a)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(`input[name=code]`)); err != nil {
		t.Fatal(err)
	}
	c := sink.code(t)
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, c),
		chromedp.Click(`form[action="/admin/sign-in/code"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	dashboard(t, ctx)
	if got, _ := globOutbox(a); len(got) != 0 {
		t.Errorf("the dev outbox got mail beside the SMTP server: %v", got)
	}
}
