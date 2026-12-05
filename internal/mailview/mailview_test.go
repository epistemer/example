package mailview

import (
	"strings"
	"testing"
)

// The invitation exactly as the dir transport wrote it (F81): the link's "="
// is "=3D" and its host is cut by a soft line break.
const eml = "Date: Sat, 05 Dec 2026 14:31:34 +0000\r\n" +
	"From: \"Confab\" <confab@confab.example>\r\n" +
	"To: <grace@example.org>\r\n" +
	"Subject: You have been invited\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/alternative; boundary=\"b1\"\r\n\r\n" +
	"--b1\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
	"Open this link to accept: http://localho=\r\nst:8099/admin/accept?token=3DSEu202f0GqwgL6CNSIzKbrTWP5OPXGss1UGKyXazcHk\r\n" +
	"--b1\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
	"<p>Open <a href=3D\"http://localhost:8099/admin/accept?token=3DSEu202f0Gqw=\r\ngL6CNSIzKbrTWP5OPXGss1UGKyXazcHk\">this</a></p>\r\n" +
	"--b1--\r\n"

func TestParseDecodesEachPart(t *testing.T) {
	m, err := Parse([]byte(eml))
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "You have been invited" || m.To != "<grace@example.org>" {
		t.Errorf("headers: %+v", m)
	}
	const want = "http://localhost:8099/admin/accept?token=SEu202f0GqwgL6CNSIzKbrTWP5OPXGss1UGKyXazcHk"
	links := m.Links()
	if len(links) != 1 || links[0] != want {
		t.Fatalf("links = %q, want one %q", links, want)
	}
	if strings.Contains(m.Text, "=3D") || strings.Contains(m.HTML, "=3D") {
		t.Errorf("a part is still quoted-printable:\n%s\n%s", m.Text, m.HTML)
	}
}

func TestParseRefusesAnEncodingItDoesNotKnow(t *testing.T) {
	raw := "Subject: x\r\nContent-Type: text/plain\r\nContent-Transfer-Encoding: base64x\r\n\r\nhi\r\n"
	if _, err := Parse([]byte(raw)); err == nil {
		t.Fatal("an unknown Content-Transfer-Encoding was accepted")
	}
}
