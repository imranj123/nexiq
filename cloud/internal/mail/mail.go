// Package mail renders NEXIQ's emails from embedded templates and sends them
// over SMTP. The API only enqueues messages (a River job, in the transaction
// that created what the mail refers to); the worker renders and sends them.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"text/template"
	"time"
)

//go:embed templates/*.txt
var templateFS embed.FS

var templates = template.Must(template.New("").Option("missingkey=zero").ParseFS(templateFS, "templates/*.txt"))

// Templates.
const (
	Invite         = "invite"
	StaffInvite    = "staff_invite"
	VerifyEmail    = "verify_email"
	ResetPassword  = "reset_password"
	Workspaces     = "workspaces"
	SecurityNotice = "security_notice"
	SignupVerify   = "signup_verify"
	SignupExists   = "signup_exists"
)

// Message is an email to render and send. Data fills the template;
// action_url, when set, becomes the button of the HTML version.
type Message struct {
	To       string            `json:"to"`
	Template string            `json:"template"`
	Data     map[string]string `json:"data"`
}

// Rendered is a message ready to send.
type Rendered struct {
	Subject, Text, HTML string
}

// Render fills the message's template. The first line of a template is the
// subject; the rest is the plain-text body, from which the HTML is made.
func Render(m Message) (Rendered, error) {
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, m.Template+".txt", m.Data); err != nil {
		return Rendered{}, fmt.Errorf("mail: template %q: %w", m.Template, err)
	}
	subject, body, _ := strings.Cut(b.String(), "\n")
	r := Rendered{Subject: strings.TrimSpace(subject), Text: strings.TrimSpace(body) + "\n"}
	r.HTML = toHTML(r.Text, m.Data["action_url"])
	return r, nil
}

// toHTML wraps the text in a plain, inline-styled layout. The action link
// becomes a button; everything is escaped.
func toHTML(text, action string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body style="margin:0;background:#f4f5f7;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#111">`)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:32px 16px">`)
	b.WriteString(`<table role="presentation" width="560" cellpadding="0" cellspacing="0" style="max-width:560px;background:#fff;border-radius:12px;padding:32px">`)
	b.WriteString(`<tr><td style="font-size:20px;font-weight:600;padding-bottom:16px">NEXIQ</td></tr>`)
	for _, para := range strings.Split(strings.TrimSpace(text), "\n\n") {
		esc := html.EscapeString(para)
		if action != "" && strings.Contains(para, action) {
			label := strings.TrimSpace(strings.TrimSuffix(strings.Split(para, action)[0], ": "))
			label = strings.TrimSuffix(label, ":")
			if label == "" {
				label = "Continue"
			}
			fmt.Fprintf(&b, `<tr><td style="padding:12px 0"><a href="%s" style="display:inline-block;background:#1f5eff;color:#fff;text-decoration:none;padding:12px 20px;border-radius:999px;font-weight:600">%s</a></td></tr>`,
				html.EscapeString(action), html.EscapeString(label))
			fmt.Fprintf(&b, `<tr><td style="font-size:12px;color:#666;word-break:break-all;padding-bottom:12px">%s</td></tr>`, html.EscapeString(action))
			continue
		}
		fmt.Fprintf(&b, `<tr><td style="font-size:15px;line-height:1.5;padding:6px 0">%s</td></tr>`, strings.ReplaceAll(esc, "\n", "<br>"))
	}
	b.WriteString(`</table></td></tr></table></body></html>`)
	return b.String()
}

// Sender delivers rendered messages.
type Sender interface {
	Send(ctx context.Context, to string, r Rendered) error
}

// SMTP sends through an SMTP server named by a URL:
// smtp://[user:password@]host:port[?tls=starttls|tls|none]. Without tls,
// port 465 means implicit TLS, localhost and port 1025 (Mailpit) plain, and
// anything else STARTTLS.
type SMTP struct {
	Addr     string
	From     *mail.Address
	User     string
	Password string
	TLS      string // starttls, tls or none
	Timeout  time.Duration
}

// NewSMTP parses the server URL and the From address.
func NewSMTP(rawURL, from string) (*SMTP, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "smtp" || u.Hostname() == "" || u.Port() == "" {
		return nil, errors.New("mail: the SMTP URL must look like smtp://user:password@host:587")
	}
	f, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("mail: From address: %w", err)
	}
	s := &SMTP{Addr: u.Host, From: f, TLS: u.Query().Get("tls"), Timeout: 30 * time.Second}
	if u.User != nil {
		s.User = u.User.Username()
		s.Password, _ = u.User.Password()
	}
	if s.TLS == "" {
		switch {
		case u.Port() == "465":
			s.TLS = "tls"
		case u.Port() == "1025" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1":
			s.TLS = "none"
		default:
			s.TLS = "starttls"
		}
	}
	switch s.TLS {
	case "tls", "starttls", "none":
	default:
		return nil, fmt.Errorf("mail: tls must be starttls, tls or none, not %q", s.TLS)
	}
	return s, nil
}

// Send delivers one message.
func (s *SMTP) Send(ctx context.Context, to string, r Rendered) error {
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("mail: recipient: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	host, _, _ := net.SplitHostPort(s.Addr)
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	d := &net.Dialer{}
	if s.TLS == "tls" {
		conn, err = (&tls.Dialer{NetDialer: d, Config: tlsCfg}).DialContext(ctx, "tcp", s.Addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", s.Addr)
	}
	if err != nil {
		return fmt.Errorf("mail: connect: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: %w", err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Hello("nexiq"); err != nil {
		return fmt.Errorf("mail: HELO: %w", err)
	}
	if s.TLS == "starttls" {
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("mail: STARTTLS: %w", err)
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(s.From.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if _, err := w.Write(compose(s.From, rcpt, r)); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return c.Quit()
}

// compose builds a multipart/alternative MIME message.
func compose(from, to *mail.Address, r Rendered) []byte {
	var raw [12]byte
	_, _ = rand.Read(raw[:])
	boundary := "nexiq-" + hex.EncodeToString(raw[:])
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", from.String())
	h("To", to.String())
	h("Subject", mime.QEncoding.Encode("utf-8", r.Subject))
	h("Date", time.Now().UTC().Format(time.RFC1123Z))
	h("Message-ID", "<"+hex.EncodeToString(raw[:])+"@"+domainOf(from.Address)+">")
	h("MIME-Version", "1.0")
	h("Auto-Submitted", "auto-generated")
	h("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	for _, part := range []struct{ ctype, body string }{{"text/plain", r.Text}, {"text/html", r.HTML}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, part.ctype)
		qp := quotedprintable.NewWriter(&b)
		_, _ = qp.Write([]byte(strings.ReplaceAll(part.body, "\n", "\r\n")))
		_ = qp.Close()
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func domainOf(addr string) string {
	if _, d, ok := strings.Cut(addr, "@"); ok {
		return d
	}
	return "nexiq"
}
