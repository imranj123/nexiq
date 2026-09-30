package mail

import (
	"bufio"
	"context"
	"io"
	"mime/quotedprintable"
	"net"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	r, err := Render(Message{To: "a@b.c", Template: Invite, Data: map[string]string{
		"inviter": "Ada <script>", "org_name": "Acme", "role": "editor",
		"action_url": "https://app.nexiq.app/invite?token=abc&x=1", "expires": "2 Oct",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Subject != "You're invited to Acme on NEXIQ" {
		t.Errorf("subject %q", r.Subject)
	}
	if !strings.Contains(r.Text, "Ada <script> invited you") || !strings.Contains(r.Text, "token=abc&x=1") {
		t.Errorf("text %s", r.Text)
	}
	if strings.Contains(r.HTML, "<script>") || !strings.Contains(r.HTML, "Ada &lt;script&gt;") ||
		!strings.Contains(r.HTML, `href="https://app.nexiq.app/invite?token=abc&amp;x=1"`) ||
		!strings.Contains(r.HTML, ">Accept the invitation<") {
		t.Errorf("html %s", r.HTML)
	}
	for _, tpl := range []string{StaffInvite, VerifyEmail, ResetPassword, Workspaces, SecurityNotice, SignupVerify, SignupExists} {
		if r, err := Render(Message{Template: tpl, Data: map[string]string{}}); err != nil || r.Subject == "" {
			t.Errorf("%s: %+v %v", tpl, r, err)
		}
	}
	if _, err := Render(Message{Template: "nope"}); err == nil {
		t.Error("an unknown template rendered")
	}
}

func TestNewSMTP(t *testing.T) {
	for raw, tls := range map[string]string{
		"smtp://localhost:1025":           "none",
		"smtp://u:p@smtp.example.com:587": "starttls",
		"smtp://smtp.example.com:465":     "tls",
		"smtp://mail:25?tls=none":         "none",
	} {
		s, err := NewSMTP(raw, "NEXIQ <no-reply@nexiq.app>")
		if err != nil || s.TLS != tls {
			t.Errorf("%s: %+v %v", raw, s, err)
		}
	}
	for _, bad := range []string{"http://x:25", "smtp://x", "smtp://x:25?tls=maybe"} {
		if _, err := NewSMTP(bad, "a@b.c"); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// fakeSMTP accepts one message and hands back what it received.
func fakeSMTP(t *testing.T) (string, <-chan string) {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		defer func() { _ = ln.Close() }()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := bufio.NewReader(conn)
		say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		say("220 fake")
		var data strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250 fake")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				data.WriteString(strings.TrimSpace(line) + "\n")
				say("250 ok")
			case cmd == "DATA":
				say("354 go")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				say("250 queued")
			case cmd == "QUIT":
				say("221 bye")
				got <- data.String()
				return
			default:
				say("250 ok")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestSMTPSend(t *testing.T) {
	addr, got := fakeSMTP(t)
	s, err := NewSMTP("smtp://"+addr+"?tls=none", "NEXIQ <no-reply@nexiq.app>")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := Render(Message{Template: ResetPassword, Data: map[string]string{"name": "Ada", "action_url": "https://x/r?t=1"}})
	if err := s.Send(context.Background(), "Ada <ada@acme.test>", r); err != nil {
		t.Fatal(err)
	}
	raw := <-got
	body, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(raw)))
	for _, want := range []string{
		"MAIL FROM:<no-reply@nexiq.app>", "RCPT TO:<ada@acme.test>",
		"Subject: Reset your NEXIQ password", "multipart/alternative", "https://x/r?t=1", "text/html",
	} {
		if !strings.Contains(raw, want) && !strings.Contains(string(body), want) {
			t.Errorf("missing %q in\n%s", want, raw)
		}
	}
	if err := s.Send(context.Background(), "not an address", r); err == nil {
		t.Error("sent to a malformed address")
	}
}
