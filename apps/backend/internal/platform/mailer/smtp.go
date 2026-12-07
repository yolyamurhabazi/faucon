package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	mailaddress "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Configuration struct {
	Host        string
	Port        int
	Username    string
	Password    string
	Encryption  string
	FromAddress string
	FromName    string
	Timeout     time.Duration
}

type Message struct {
	ID       string
	To       string
	Subject  string
	TextBody string
	HTMLBody string
}

type Sender interface {
	Send(context.Context, Message) error
}

type SMTPSender struct {
	configuration Configuration
}

func NewSMTPSender(configuration Configuration) (*SMTPSender, error) {
	configuration.Host = strings.TrimSpace(configuration.Host)
	configuration.FromAddress = strings.TrimSpace(configuration.FromAddress)
	configuration.Encryption = strings.ToLower(strings.TrimSpace(configuration.Encryption))
	// Laravel's MAIL_ENCRYPTION=tls means explicit STARTTLS (including on
	// Brevo ports 587/2525), while implicit TLS is traditionally named ssl.
	// Preserve that meaning during the migration instead of attempting an
	// incompatible TLS handshake before the SMTP greeting.
	if configuration.Encryption == "tls" {
		configuration.Encryption = "starttls"
	}
	if configuration.Encryption == "ssl" {
		configuration.Encryption = "implicit_tls"
	}
	if configuration.Host == "" || configuration.Port < 1 || configuration.Port > 65535 {
		return nil, errors.New("SMTP host and port are required")
	}
	if _, err := mailaddress.ParseAddress(configuration.FromAddress); err != nil {
		return nil, errors.New("SMTP from address is invalid")
	}
	if configuration.Encryption != "starttls" && configuration.Encryption != "implicit_tls" {
		return nil, errors.New("SMTP encryption must be starttls, tls, ssl or implicit_tls")
	}
	if configuration.Timeout <= 0 {
		configuration.Timeout = 20 * time.Second
	}
	return &SMTPSender{configuration: configuration}, nil
}

func (sender *SMTPSender) Send(ctx context.Context, message Message) error {
	if err := validateMessage(message); err != nil {
		return err
	}
	address := net.JoinHostPort(sender.configuration.Host, strconv.Itoa(sender.configuration.Port))
	dialer := &net.Dialer{Timeout: sender.configuration.Timeout}
	var connection net.Conn
	var err error
	tlsConfiguration := &tls.Config{ServerName: sender.configuration.Host, MinVersion: tls.VersionTLS12}
	if sender.configuration.Encryption == "implicit_tls" {
		connection, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfiguration}).DialContext(ctx, "tcp", address)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return errors.New("SMTP connection failed")
	}
	defer connection.Close()
	client, err := smtp.NewClient(connection, sender.configuration.Host)
	if err != nil {
		return errors.New("SMTP handshake failed")
	}
	defer client.Close()
	if sender.configuration.Encryption == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not advertise STARTTLS")
		}
		if err := client.StartTLS(tlsConfiguration); err != nil {
			return errors.New("SMTP TLS negotiation failed")
		}
	}
	if sender.configuration.Username != "" {
		authentication := smtp.PlainAuth("", sender.configuration.Username, sender.configuration.Password, sender.configuration.Host)
		if err := client.Auth(authentication); err != nil {
			return errors.New("SMTP authentication failed")
		}
	}
	if err := client.Mail(sender.configuration.FromAddress); err != nil {
		return errors.New("SMTP sender rejected")
	}
	if err := client.Rcpt(message.To); err != nil {
		return errors.New("SMTP recipient rejected")
	}
	dataWriter, err := client.Data()
	if err != nil {
		return errors.New("SMTP data command failed")
	}
	payload, err := sender.renderMessage(message)
	if err != nil {
		_ = dataWriter.Close()
		return err
	}
	if _, err := io.Copy(dataWriter, bytes.NewReader(payload)); err != nil {
		_ = dataWriter.Close()
		return errors.New("SMTP message transmission failed")
	}
	if err := dataWriter.Close(); err != nil {
		return errors.New("SMTP message completion failed")
	}
	if err := client.Quit(); err != nil {
		return errors.New("SMTP session completion failed")
	}
	return nil
}

func validateMessage(message Message) error {
	if strings.ContainsAny(message.ID+message.Subject, "\r\n") {
		return errors.New("mail headers contain invalid characters")
	}
	if _, err := mailaddress.ParseAddress(message.To); err != nil {
		return errors.New("mail recipient is invalid")
	}
	if strings.TrimSpace(message.Subject) == "" || strings.TrimSpace(message.TextBody) == "" || strings.TrimSpace(message.HTMLBody) == "" {
		return errors.New("mail content is incomplete")
	}
	return nil
}

func (sender *SMTPSender) renderMessage(message Message) ([]byte, error) {
	from := (&mailaddress.Address{Name: sender.configuration.FromName, Address: sender.configuration.FromAddress}).String()
	to := (&mailaddress.Address{Address: message.To}).String()
	boundary := "lms-identity-" + strings.ReplaceAll(message.ID, "-", "")
	var output bytes.Buffer
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("UTF-8", message.Subject),
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Message-ID: <" + message.ID + "@" + sender.configuration.Host + ">",
		"MIME-Version: 1.0",
		"Content-Type: multipart/alternative; boundary=\"" + boundary + "\"",
	}
	output.WriteString(strings.Join(headers, "\r\n") + "\r\n\r\n")
	for _, part := range []struct {
		contentType string
		body        string
	}{
		{"text/plain; charset=UTF-8", message.TextBody},
		{"text/html; charset=UTF-8", message.HTMLBody},
	} {
		output.WriteString("--" + boundary + "\r\n")
		output.WriteString("Content-Type: " + part.contentType + "\r\n")
		output.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
		encoded := quotedprintable.NewWriter(&output)
		if _, err := encoded.Write([]byte(part.body)); err != nil {
			return nil, fmt.Errorf("encode mail body: %w", err)
		}
		if err := encoded.Close(); err != nil {
			return nil, fmt.Errorf("finish mail body encoding: %w", err)
		}
		output.WriteString("\r\n")
	}
	output.WriteString("--" + boundary + "--\r\n")
	return output.Bytes(), nil
}
