package identity

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"time"
)

const (
	mailpitHost = "mailpit"
	mailpitAddr = "mailpit:1025"
	mailSender  = "no-reply@example.invalid"
)

func sendLocalCode(ctx context.Context, email, code string) error {
	return sendLocalActionCode(ctx, email, code, "sign-in")
}

func sendLocalActionCode(ctx context.Context, email, code, action string) error {
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", mailpitAddr)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, mailpitHost)
	if err != nil {
		return err
	}
	if err := client.Mail(mailSender); err != nil {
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
		mailSender, email, action, action, code,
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
