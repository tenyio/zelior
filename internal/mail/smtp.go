// Package mail delivers single-recipient text messages. It owns no account policy.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Message struct{ To, Subject, Text string }
type Sender interface {
	FromAddress() string
	Send(context.Context, Message) error
}
type SMTP struct{ Address, From, Name, Username, Password, Mode string }

func valid(address string) bool {
	a, err := mail.ParseAddress(address)
	return err == nil && a.Address == address && !strings.ContainsAny(address, "\r\n")
}

// New permits plaintext only for a loopback capture server in development.
func New(s SMTP, dev bool) (Sender, error) {
	if s == (SMTP{}) {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(s.Address)
	if err != nil || host == "" || port == "" || !valid(s.From) || strings.ContainsAny(s.Name, "\r\n") || (s.Username == "") != (s.Password == "") {
		return nil, errors.New("invalid SMTP configuration")
	}
	switch s.Mode {
	case "":
		s.Mode = "starttls"
	case "starttls", "tls":
	case "local":
		if !dev || !net.ParseIP(host).IsLoopback() || s.Username != "" {
			return nil, errors.New("local SMTP requires development loopback without credentials")
		}
	default:
		return nil, errors.New("invalid SMTP mode")
	}
	return &sender{s}, nil
}

type sender struct{ SMTP }

func (s *sender) FromAddress() string { return s.From }

func (s *sender) Send(ctx context.Context, m Message) error {
	if !valid(m.To) || strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("invalid mail headers")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	host, _, _ := net.SplitHostPort(s.Address)
	config := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	var transport net.Conn = conn
	if s.Mode == "tls" {
		transport = tls.Client(conn, config)
	}
	c, err := smtp.NewClient(transport, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if s.Mode == "starttls" {
		if err = c.StartTLS(config); err != nil {
			return err
		}
	}
	if s.Username != "" {
		if err = c.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return err
		}
	}
	if err = c.Mail(s.From); err != nil {
		return err
	}
	if err = c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	from := s.From
	if s.Name != "" {
		from = (&mail.Address{Name: s.Name, Address: s.From}).String()
	}
	_, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", from, m.To, mime.QEncoding.Encode("UTF-8", m.Subject), m.Text)
	if err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	_ = c.Quit()
	return nil
}
