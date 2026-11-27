package delivtools

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"mime"
	"mime/quotedprintable"
	"regexp"
	"strings"
	"time"
)

const placeholderFrom = "sender@example.com"

var htmlTagRe = regexp.MustCompile(`(?i)<\s*(html|body|p|div|br|a|img|table|span|b|i|strong|em|ul|li|h[1-6])\b[^>]*>`)

// looksHTML reports whether a pasted body is HTML rather than plain text.
func looksHTML(body string) bool { return htmlTagRe.MatchString(body) }

// BuildMessage assembles a well-formed MIME message from the pasted parts, so
// Rspamd judges the content and not the absence of standard headers.
func BuildMessage(subject, body, from string, now time.Time) []byte {
	if from == "" {
		from = placeholderFrom
	}
	domain := from[strings.LastIndexByte(from, '@')+1:]
	var b bytes.Buffer
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from)
	h("To", "recipient@example.org")
	h("Subject", mime.QEncoding.Encode("utf-8", headerSafe(subject)))
	h("Date", now.UTC().Format(time.RFC1123Z))
	h("Message-ID", "<"+randomID()+"@"+domain+">")
	h("MIME-Version", "1.0")
	if looksHTML(body) {
		boundary := "b-" + randomID()
		h("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
		b.WriteString("\r\n")
		b.WriteString("--" + boundary + "\r\n")
		writePart(&b, "text/plain; charset=utf-8", plainFromHTML(body))
		b.WriteString("--" + boundary + "\r\n")
		writePart(&b, "text/html; charset=utf-8", body)
		b.WriteString("--" + boundary + "--\r\n")
		return b.Bytes()
	}
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	writeQP(&b, body)
	return b.Bytes()
}

func writePart(b *bytes.Buffer, ctype, content string) {
	b.WriteString("Content-Type: " + ctype + "\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	writeQP(b, content)
	b.WriteString("\r\n")
}

func writeQP(b *bytes.Buffer, s string) {
	w := quotedprintable.NewWriter(b)
	_, _ = w.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")))
	_ = w.Close()
}

// headerSafe strips line breaks so pasted text cannot add headers.
func headerSafe(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(s)
	return strings.TrimSpace(s)
}

var tagRe = regexp.MustCompile(`(?s)<[^>]*>`)

func plainFromHTML(s string) string {
	return strings.TrimSpace(tagRe.ReplaceAllString(s, " "))
}

func randomID() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}
