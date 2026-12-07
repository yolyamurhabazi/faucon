package mailer

import (
	"strings"
	"testing"
)

func TestRenderMessageBuildsSafeMultipartAlternative(t *testing.T) {
	sender, err := NewSMTPSender(Configuration{
		Host: "smtp.example.test", Port: 587, Encryption: "starttls",
		FromAddress: "no-reply@example.test", FromName: "FAUCON TECH",
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := sender.renderMessage(Message{
		ID: "89d51e0d-f7b6-43d9-a8fc-b67848879763", To: "user@example.test",
		Subject: "Vérifiez votre adresse", TextBody: "Code: 123456", HTMLBody: "<strong>123456</strong>",
	})
	if err != nil {
		t.Fatal(err)
	}
	content := string(payload)
	for _, expected := range []string{"multipart/alternative", "text/plain; charset=UTF-8", "text/html; charset=UTF-8", "quoted-printable", "Message-ID:"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("rendered message misses %q", expected)
		}
	}
}

func TestMessageValidationRejectsHeaderInjection(t *testing.T) {
	if err := validateMessage(Message{
		ID: "safe", To: "user@example.test", Subject: "Hello\r\nBcc: attacker@example.test",
		TextBody: "text", HTMLBody: "<p>text</p>",
	}); err == nil {
		t.Fatal("subject header injection was accepted")
	}
}

func TestSMTPConfigurationRequiresEncryptedTransport(t *testing.T) {
	_, err := NewSMTPSender(Configuration{Host: "smtp.example.test", Port: 25, Encryption: "none", FromAddress: "a@example.test"})
	if err == nil {
		t.Fatal("unencrypted SMTP configuration was accepted")
	}
}

func TestLaravelTLSEncryptionUsesSTARTTLS(t *testing.T) {
	sender, err := NewSMTPSender(Configuration{
		Host: "smtp-relay.brevo.com", Port: 2525, Encryption: "tls", FromAddress: "a@example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sender.configuration.Encryption != "starttls" {
		t.Fatalf("Laravel tls must map to STARTTLS, got %q", sender.configuration.Encryption)
	}
	implicit, err := NewSMTPSender(Configuration{
		Host: "smtp.example.test", Port: 465, Encryption: "ssl", FromAddress: "a@example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if implicit.configuration.Encryption != "implicit_tls" {
		t.Fatalf("ssl must map to implicit TLS, got %q", implicit.configuration.Encryption)
	}
}
