package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ServiceName            string
	Version                string
	Environment            string
	HTTPAddress            string
	PublicWebURL           string
	ReadTimeout            time.Duration
	WriteTimeout           time.Duration
	IdleTimeout            time.Duration
	HeaderTimeout          time.Duration
	DependencyTimeout      time.Duration
	PostgresURL            string
	RedisAddress           string
	RedisPassword          string
	OutboxEventStream      string
	AuthPepper             string
	AuthSessionTTL         time.Duration
	AuthCookieName         string
	AuthCSRFCookie         string
	AuthCookieSecure       bool
	MFAEncryptionKey       string
	SMTPEnabled            bool
	SMTPHost               string
	SMTPPort               int
	SMTPUsername           string
	SMTPPassword           string
	SMTPEncryption         string
	SMTPFromAddress        string
	SMTPFromName           string
	BrandName              string
	TermsPolicyVersion     string
	PrivateStorageRoot     string
	ResearchStorageRoot    string
	LegacyPublicRoot       string
	LegacySocialRoot       string
	AssignmentFileMax      int64
	ProductFileMax         int64
	ResearchFileMax        int64
	ResearchFileLimit      int
	ResearchRequireAV      bool
	InstructorFileMax      int64
	InstructorRequireAV    bool
	OrderDataEncryptionKey string
	PaymentProvider        string
	PaymentCheckoutURL     string
	PaymentWebhookSecret   string
	TrustedProxyCIDRs      []string
	TrustedCountryHeader   string
	LogLevel               slog.Level
}

func Load() Config {
	return Config{
		ServiceName:            environmentValue("LMS_SERVICE_NAME", "lms-platform-api"),
		Version:                environmentValue("LMS_SERVICE_VERSION", "development"),
		Environment:            environmentValue("LMS_ENVIRONMENT", "local"),
		HTTPAddress:            environmentValue("LMS_HTTP_ADDRESS", ":8081"),
		PublicWebURL:           strings.TrimRight(environmentValue("LMS_PUBLIC_WEB_URL", "http://localhost:3000"), "/"),
		ReadTimeout:            durationValue("LMS_HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:           durationValue("LMS_HTTP_WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:            durationValue("LMS_HTTP_IDLE_TIMEOUT", 60*time.Second),
		HeaderTimeout:          durationValue("LMS_HTTP_HEADER_TIMEOUT", 5*time.Second),
		DependencyTimeout:      durationValue("LMS_DEPENDENCY_TIMEOUT", 3*time.Second),
		PostgresURL:            environmentValue("LMS_POSTGRES_URL", "postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable"),
		RedisAddress:           environmentValue("LMS_REDIS_ADDRESS", "127.0.0.1:63790"),
		RedisPassword:          environmentValue("LMS_REDIS_PASSWORD", "lms_redis_local_only_change_me"),
		OutboxEventStream:      environmentValue("LMS_OUTBOX_EVENT_STREAM", "lms:v3:events"),
		AuthPepper:             environmentValue("LMS_AUTH_PEPPER", "local-development-auth-pepper-change-me"),
		AuthSessionTTL:         durationValue("LMS_AUTH_SESSION_TTL", 12*time.Hour),
		AuthCookieName:         environmentValue("LMS_AUTH_COOKIE_NAME", "lms_session_v3"),
		AuthCSRFCookie:         environmentValue("LMS_AUTH_CSRF_COOKIE_NAME", "lms_csrf_v3"),
		AuthCookieSecure:       boolValue("LMS_AUTH_COOKIE_SECURE", strings.EqualFold(environmentValue("LMS_ENVIRONMENT", "local"), "production")),
		MFAEncryptionKey:       mfaEncryptionKey(),
		SMTPEnabled:            boolValue("LMS_SMTP_ENABLED", false),
		SMTPHost:               firstEnvironmentValue([]string{"LMS_SMTP_HOST", "MAIL_HOST"}, ""),
		SMTPPort:               integerValueWithFallback([]string{"LMS_SMTP_PORT", "MAIL_PORT"}, 587),
		SMTPUsername:           firstEnvironmentValue([]string{"LMS_SMTP_USERNAME", "MAIL_USERNAME"}, ""),
		SMTPPassword:           firstEnvironmentValue([]string{"LMS_SMTP_PASSWORD", "MAIL_PASSWORD"}, ""),
		SMTPEncryption:         strings.ToLower(firstEnvironmentValue([]string{"LMS_SMTP_ENCRYPTION", "MAIL_ENCRYPTION"}, "starttls")),
		SMTPFromAddress:        firstEnvironmentValue([]string{"LMS_SMTP_FROM_ADDRESS", "MAIL_FROM_ADDRESS"}, ""),
		SMTPFromName:           firstEnvironmentValue([]string{"LMS_SMTP_FROM_NAME", "MAIL_FROM_NAME"}, "FAUCON TECH"),
		BrandName:              environmentValue("LMS_BRAND_NAME", "FAUCON TECH"),
		TermsPolicyVersion:     environmentValue("LMS_TERMS_POLICY_VERSION", "2026-09-23.v1"),
		PrivateStorageRoot:     environmentValue("LMS_PRIVATE_STORAGE_ROOT", "./var/private"),
		ResearchStorageRoot:    environmentValue("LMS_RESEARCH_STORAGE_ROOT", "../../storage/app/research"),
		LegacyPublicRoot:       environmentValue("LMS_LEGACY_PUBLIC_ROOT", ""),
		LegacySocialRoot:       environmentValue("LMS_LEGACY_SOCIAL_ROOT", "../../storage/app/social"),
		AssignmentFileMax:      bytesValue("LMS_ASSIGNMENT_FILE_MAX_BYTES", 25*1024*1024),
		ProductFileMax:         bytesValue("LMS_PRODUCT_FILE_MAX_BYTES", 100*1024*1024),
		ResearchFileMax:        bytesValue("LMS_RESEARCH_FILE_MAX_BYTES", 50*1024*1024),
		ResearchFileLimit:      integerValueWithFallback([]string{"LMS_RESEARCH_FILE_LIMIT"}, 10),
		ResearchRequireAV:      boolValue("LMS_RESEARCH_REQUIRE_ANTIVIRUS", false),
		InstructorFileMax:      bytesValue("LMS_INSTRUCTOR_APPLICATION_FILE_MAX_BYTES", 10*1024*1024),
		InstructorRequireAV:    boolValue("LMS_INSTRUCTOR_APPLICATION_REQUIRE_ANTIVIRUS", false),
		OrderDataEncryptionKey: orderDataEncryptionKey(),
		PaymentProvider:        environmentValue("LMS_PAYMENT_PROVIDER", ""),
		PaymentCheckoutURL:     environmentValue("LMS_PAYMENT_CHECKOUT_URL", ""),
		PaymentWebhookSecret:   environmentValue("LMS_PAYMENT_WEBHOOK_SECRET", ""),
		TrustedProxyCIDRs:      commaSeparatedValue("LMS_TRUSTED_PROXY_CIDRS"),
		TrustedCountryHeader:   strings.TrimSpace(environmentValue("LMS_TRUSTED_COUNTRY_HEADER", "")),
		LogLevel:               logLevelValue(environmentValue("LMS_LOG_LEVEL", "info")),
	}
}

func commaSeparatedValue(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	values := make([]string, 0, 4)
	for _, value := range strings.Split(raw, ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func mfaEncryptionKey() string {
	if value := strings.TrimSpace(os.Getenv("LMS_MFA_ENCRYPTION_KEY")); value != "" {
		return value
	}
	if !strings.EqualFold(environmentValue("LMS_ENVIRONMENT", "local"), "production") {
		return "local-development-mfa-encryption-key-change-me"
	}
	return ""
}

func orderDataEncryptionKey() string {
	if value := strings.TrimSpace(os.Getenv("LMS_ORDER_DATA_ENCRYPTION_KEY")); value != "" {
		return value
	}
	if !strings.EqualFold(environmentValue("LMS_ENVIRONMENT", "local"), "production") {
		return "local-development-order-data-encryption-key-change-me"
	}
	return ""
}

func bytesValue(key string, fallback int64) int64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}

func firstEnvironmentValue(keys []string, fallback string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return fallback
}

func integerValueWithFallback(keys []string, fallback int) int {
	value := firstEnvironmentValue(keys, "")
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 65535 {
		return fallback
	}
	return parsed
}

func boolValue(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func environmentValue(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}

	return fallback
}

func durationValue(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}

	return duration
}

func logLevelValue(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
