package delivery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

// A zero CodeMailer disables delivery. Only the explicit development constructor
// permits a cleartext TCP connection.
type CodeMailer struct {
	address, host, from, username, password string
	tlsConfig                               *tls.Config
}

func MailpitCodeMailer() CodeMailer {
	return CodeMailer{address: "mailpit:1025", host: "mailpit", from: "no-reply@example.invalid"}
}

func TLSCodeMailer(address, from, username, password string) (CodeMailer, error) {
	host, port, err := net.SplitHostPort(address)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || n == 0 || host == "" ||
		strings.ContainsAny(host, "/@?#%") || strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return CodeMailer{}, errors.New("SMTP_ADDR requires a host and port")
	}
	if _, ok := contract.NormalizeEmail(from); !ok || strings.TrimSpace(from) != from {
		return CodeMailer{}, errors.New("SMTP_FROM requires an email address")
	}
	if (username == "") != (password == "") || strings.ContainsRune(username, 0) || strings.ContainsRune(password, 0) {
		return CodeMailer{}, errors.New("SMTP credentials require a username and password together")
	}
	return CodeMailer{address: address, host: host, from: from, username: username, password: password, tlsConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}, nil
}

func (m CodeMailer) Enabled() bool { return m.address != "" }

func (m CodeMailer) Send(ctx context.Context, email, code, action string) error {
	if m.address == "" {
		return contract.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	var conn net.Conn
	var err error
	if m.tlsConfig != nil {
		dialer := tls.Dialer{Config: m.tlsConfig}
		conn, err = dialer.DialContext(ctx, "tcp", m.address)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", m.address)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return err
	}
	if m.username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return err
		}
	}
	if err := client.Mail(m.from); err != nil {
		return err
	}
	if err := client.Rcpt(email); err != nil {
		return err
	}
	body, err := client.Data()
	if err != nil {
		return err
	}
	message := fmt.Sprintf(
		"From: Animal SOS <%s>\r\nTo: %s\r\nSubject: Animal SOS %s code\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nYour %s code is %s. It expires in 10 minutes.\r\n",
		m.from, email, action, action, code,
	)
	if _, err := io.WriteString(body, message); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}
