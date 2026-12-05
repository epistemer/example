// Package mailview reads a message the development "dir" transport wrote, the
// way a mail client does: headers, then each MIME part decoded by its own
// Content-Transfer-Encoding. A raw .eml is quoted-printable: "=" is written
// "=3D" and long lines are cut with "=" at their end, so a link copied from
// the file as it is has a "3D" in front of its token and a break in its host
// (Confab's F81). Read mail through this package, not through the file.
package mailview

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
)

// Message is a decoded message.
type Message struct {
	From, To, Subject string
	Text, HTML        string
}

// Parse decodes the message in raw, an RFC 5322 message such as a .eml file.
func Parse(raw []byte) (Message, error) {
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return Message{}, err
	}
	out := Message{From: m.Header.Get("From"), To: m.Header.Get("To")}
	if subj, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err == nil {
		out.Subject = subj
	} else {
		out.Subject = m.Header.Get("Subject")
	}
	if err := parts(&out, m.Header.Get("Content-Type"), m.Header.Get("Content-Transfer-Encoding"), m.Body); err != nil {
		return Message{}, err
	}
	return out, nil
}

func parts(out *Message, contentType, encoding string, body io.Reader) error {
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = "text/plain"
	}
	if strings.HasPrefix(mt, "multipart/") {
		mr := multipart.NewReader(body, params["boundary"])
		for {
			p, err := mr.NextRawPart() // raw: this package decodes the encoding itself
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if err := parts(out, p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p); err != nil {
				return err
			}
		}
	}
	var r io.Reader = body
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		r = quotedprintable.NewReader(body)
	case "", "7bit", "8bit", "binary":
	default:
		return fmt.Errorf("mailview: unsupported Content-Transfer-Encoding %q", encoding)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	switch mt {
	case "text/html":
		out.HTML += string(b)
	case "text/plain", "":
		out.Text += string(b)
	}
	return nil
}

var (
	textLink = regexp.MustCompile(`https?://[^\s"'<>]+`)
	hrefLink = regexp.MustCompile(`href="([^"]+)"`)
)

// Links are the URLs a person sees: those in the text part, then the
// href values of the HTML part, in order, without repeats.
func (m Message) Links() []string {
	var out []string
	seen := map[string]bool{}
	add := func(l string) {
		l = strings.TrimRight(l, ".,;)")
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	for _, l := range textLink.FindAllString(m.Text, -1) {
		add(l)
	}
	for _, g := range hrefLink.FindAllStringSubmatch(m.HTML, -1) {
		add(strings.ReplaceAll(g[1], "&amp;", "&"))
	}
	return out
}
