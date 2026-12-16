package delivery

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

func TestCodeMailerTLS(t *testing.T) {
	if err := (CodeMailer{}).Send(t.Context(), "demo@example.invalid", "123456", "sign-in"); err != contract.ErrUnavailable {
		t.Fatal("disabled email must report provider unavailability")
	}
	// httptest supplies a synthetic localhost certificate; the first attempt must
	// fail before any SMTP command. Trust that certificate only in the second run.
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", fixture.TLS)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	sender := "sender@example.invalid"
	username, password := "DEMO-user", "DEMO-password"
	mailer, err := TLSCodeMailer(listener.Addr().String(), sender, username, password)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		done <- conn.(*tls.Conn).Handshake()
	}()
	if err := mailer.Send(t.Context(), "demo@example.invalid", "123456", "sign-in"); err == nil {
		t.Fatal("untrusted mail server accepted")
	}
	if err := <-done; err == nil {
		t.Fatal("untrusted TLS session was opened")
	}
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	mailer.tlsConfig.RootCAs = roots
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		done <- syntheticSMTP(conn, username, password)
	}()
	if err := mailer.Send(t.Context(), "demo@example.invalid", "123456", "sign-in"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func syntheticSMTP(conn net.Conn, username, password string) error {
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	r := textproto.NewReader(bufio.NewReader(conn))
	if _, err := io.WriteString(conn, "220 DEMO\r\n"); err != nil {
		return err
	}
	for _, step := range []struct{ command, reply string }{
		{"EHLO localhost", "250-DEMO\r\n250 AUTH PLAIN"},
		{"AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00"+username+"\x00"+password)), "235 OK"},
		{"MAIL FROM:<sender@example.invalid>", "250 OK"},
		{"RCPT TO:<demo@example.invalid>", "250 OK"},
		{"DATA", "354 OK"},
	} {
		line, err := r.ReadLine()
		if err != nil {
			return err
		}
		if line != step.command {
			return fmt.Errorf("unexpected synthetic SMTP command")
		}
		if _, err = io.WriteString(conn, step.reply+"\r\n"); err != nil {
			return err
		}
	}
	body, err := r.ReadDotBytes()
	if err != nil {
		return err
	}
	if !strings.Contains(string(body), "Your sign-in code is 123456.") {
		return fmt.Errorf("unexpected message")
	}
	if _, err = io.WriteString(conn, "250 OK\r\n"); err != nil {
		return err
	}
	if line, err := r.ReadLine(); err != nil || line != "QUIT" {
		return fmt.Errorf("missing QUIT")
	}
	_, err = io.WriteString(conn, "221 OK\r\n")
	return err
}
