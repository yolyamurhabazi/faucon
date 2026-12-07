package commerce

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestOnlinePaymentWebhookSignatureAndStrictEvent(t *testing.T) {
	secret := "qa-online-payment-secret-at-least-32-bytes"
	service := NewOnlinePaymentService(nil, "qa_hosted", "https://pay.example.test/checkout", "http://localhost:3000", secret)
	now := time.Date(2026, 10, 18, 6, 30, 0, 0, time.UTC)
	timestamp := now.Format(time.RFC3339)
	body := []byte(`{"provider_event_id":"evt-1","provider_reference":"ref-1","event_type":"payment.captured","amount_minor":12500,"currency":"USD"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := service.Verify(timestamp, signature, body, now); err != nil {
		t.Fatal(err)
	}
	if err := service.Verify(timestamp, signature, append(body, ' '), now); err != ErrPaymentSignature {
		t.Fatalf("tampered=%v", err)
	}
	if err := service.Verify(now.Add(-6*time.Minute).Format(time.RFC3339), signature, body, now); err != ErrPaymentSignature {
		t.Fatalf("stale=%v", err)
	}
	event, err := decodeOnlineEvent(body)
	if err != nil || event.EventType != "payment.captured" || event.AmountMinor != 12500 {
		t.Fatalf("event=%#v err=%v", event, err)
	}
	if _, err = decodeOnlineEvent([]byte(`{"provider_event_id":"evt-1","provider_reference":"ref-1","event_type":"payment.captured","amount_minor":1,"currency":"USD","unsafe":"x"}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err = decodeOnlineEvent([]byte(`{"provider_event_id":"` + strings.Repeat("a", 192) + `","provider_reference":"ref-1","event_type":"payment.captured","amount_minor":1,"currency":"USD"}`)); err == nil {
		t.Fatal("oversized provider event accepted")
	}
}

func TestOnlinePaymentRequiresSafeHostedCheckoutConfiguration(t *testing.T) {
	secret := "qa-online-payment-secret-at-least-32-bytes"
	for _, test := range []struct {
		name, checkout string
		enabled        bool
	}{
		{name: "https provider", checkout: "https://pay.example.test/checkout", enabled: true},
		{name: "local development", checkout: "http://127.0.0.1:9090/checkout", enabled: true},
		{name: "insecure remote provider", checkout: "http://pay.example.test/checkout", enabled: false},
		{name: "javascript scheme", checkout: "javascript:alert(1)", enabled: false},
		{name: "missing host", checkout: "not-a-url", enabled: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := NewOnlinePaymentService(nil, "qa_hosted", test.checkout, "http://localhost:3000", secret)
			if service.Enabled() != test.enabled {
				t.Fatalf("enabled=%t, want %t", service.Enabled(), test.enabled)
			}
		})
	}
}
