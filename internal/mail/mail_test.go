package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSMTPClientSend(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var received strings.Builder
	done := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		r := bufio.NewReader(conn)
		write := func(s string) { _, _ = fmt.Fprint(conn, s+"\r\n") }
		write("220 localhost ESMTP")
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				done <- err
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					write("250 OK")
					continue
				}
				received.WriteString(line + "\n")
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-localhost")
				write("250 AUTH PLAIN")
			case strings.HasPrefix(upper, "AUTH PLAIN"):
				write("235 OK")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				write("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				write("250 OK")
			case upper == "DATA":
				inData = true
				write("354 End data with <CR><LF>.<CR><LF>")
			case upper == "QUIT":
				write("221 Bye")
				done <- nil
				return
			default:
				write("250 OK")
			}
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	var port int
	_, _ = fmt.Sscan(portStr, &port)
	c := NewSMTPClient(Config{
		Host: host,
		Port: port,
		User: "relay",
		Pass: "secret",
		From: "Homie <noreply@homie.test>",
	})
	subj, body := VerificationMessage("https://homie.test", "tok123")
	if err := c.Send(context.Background(), "alice@example.com", subj, body); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("server: %v", err)
	}
	msg := received.String()
	for _, want := range []string{
		"From: Homie <noreply@homie.test>",
		"To: alice@example.com",
		"Message-ID: <",
		"Content-Type: text/plain; charset=UTF-8",
		"https://homie.test/register/tok123",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q:\n%s", want, msg)
		}
	}
}

func TestTemplates(t *testing.T) {
	s1, b1 := VerificationMessage("", "abc")
	if !strings.Contains(s1, "Homie") || !strings.Contains(b1, "/register/abc") {
		t.Fatalf("unexpected verification message: %q / %q", s1, b1)
	}
	s2, b2 := ResetMessage("https://h.test/", "xyz")
	if !strings.Contains(s2, "Homie") || !strings.Contains(b2, "https://h.test/reset/xyz") {
		t.Fatalf("unexpected reset message: %q / %q", s2, b2)
	}
	s3, b3 := DuplicateAlertMessage("alice@example.com")
	if !strings.Contains(s3, "Homie") || !strings.Contains(strings.ToLower(b3), "ktoś próbował założyć konto") {
		t.Fatalf("unexpected alert message: %q / %q", s3, b3)
	}
}
