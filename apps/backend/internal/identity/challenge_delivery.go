package identity

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/mailer"
)

var ErrNoChallengeDelivery = errors.New("no identity challenge delivery available")

type ChallengeDeliveryEvent struct {
	ID          string
	ChallengeID string
	Attempts    int
}

type ChallengeDelivery struct {
	ChallengeID     string
	Destination     string
	Locale          string
	Purpose         ChallengePurpose
	Encrypted       []byte
	DestinationHash []byte
	ExpiresAt       time.Time
}

type ChallengeDeliveryRepository interface {
	Claim(context.Context, string, time.Time, time.Duration) (ChallengeDeliveryEvent, error)
	Load(context.Context, string, time.Time) (ChallengeDelivery, error)
	Complete(context.Context, string, string, time.Time) error
	Fail(context.Context, string, string, int, time.Time, time.Duration) error
}

type PostgresChallengeDeliveryRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresChallengeDeliveryRepository(pool *pgxpool.Pool) *PostgresChallengeDeliveryRepository {
	return &PostgresChallengeDeliveryRepository{pool: pool}
}

func (repository *PostgresChallengeDeliveryRepository) Claim(ctx context.Context, workerID string, now time.Time, lease time.Duration) (ChallengeDeliveryEvent, error) {
	var event ChallengeDeliveryEvent
	err := repository.pool.QueryRow(ctx, `WITH candidate AS (
    SELECT id
    FROM platform.outbox_events
    WHERE event_type = 'IdentityChallengeRequested'
      AND published_at IS NULL AND failed_at IS NULL
      AND (next_attempt_at IS NULL OR next_attempt_at <= $2)
      AND (locked_at IS NULL OR locked_at <= $2 - ($3 * interval '1 second'))
    ORDER BY occurred_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
UPDATE platform.outbox_events event
SET attempts = event.attempts + 1,
    locked_at = $2,
    locked_by = $1,
    next_attempt_at = $2 + ($3 * interval '1 second')
FROM candidate
WHERE event.id = candidate.id
RETURNING event.id::text, event.payload->>'challenge_id', event.attempts`,
		workerID, now, int64(lease.Seconds())).Scan(&event.ID, &event.ChallengeID, &event.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChallengeDeliveryEvent{}, ErrNoChallengeDelivery
	}
	if err != nil {
		return ChallengeDeliveryEvent{}, fmt.Errorf("claim identity challenge event: %w", err)
	}
	return event, nil
}

func (repository *PostgresChallengeDeliveryRepository) Load(ctx context.Context, challengeID string, now time.Time) (ChallengeDelivery, error) {
	var delivery ChallengeDelivery
	err := repository.pool.QueryRow(ctx, `SELECT challenge.id::text, account.email::text,
       COALESCE(NULLIF(preference.locale, ''), 'fr'), challenge.purpose,
       challenge.encrypted_delivery, challenge.destination_hash, challenge.expires_at
FROM identity.challenges challenge
JOIN identity.accounts account ON account.id = challenge.account_id
LEFT JOIN identity.account_preferences preference ON preference.account_id = account.id
WHERE challenge.id = $1::uuid
  AND challenge.consumed_at IS NULL AND challenge.expires_at > $2
  AND account.deleted_at IS NULL AND account.status = 'active' AND account.email IS NOT NULL`, challengeID, now).Scan(
		&delivery.ChallengeID, &delivery.Destination, &delivery.Locale, &delivery.Purpose,
		&delivery.Encrypted, &delivery.DestinationHash, &delivery.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChallengeDelivery{}, ErrNotFound
	}
	if err != nil {
		return ChallengeDelivery{}, fmt.Errorf("load identity challenge delivery: %w", err)
	}
	return delivery, nil
}

func (repository *PostgresChallengeDeliveryRepository) Complete(ctx context.Context, eventID, workerID string, now time.Time) error {
	result, err := repository.pool.Exec(ctx, `UPDATE platform.outbox_events
SET published_at = $3, next_attempt_at = NULL, last_error = NULL, locked_at = NULL, locked_by = NULL
WHERE id = $1::uuid AND locked_by = $2 AND published_at IS NULL AND failed_at IS NULL`, eventID, workerID, now)
	if err != nil {
		return fmt.Errorf("complete identity challenge event: %w", err)
	}
	if result.RowsAffected() != 1 {
		return errors.New("identity challenge event lease was lost")
	}
	return nil
}

func (repository *PostgresChallengeDeliveryRepository) Fail(ctx context.Context, eventID, workerID string, maxAttempts int, now time.Time, retryAfter time.Duration) error {
	result, err := repository.pool.Exec(ctx, `UPDATE platform.outbox_events
SET failed_at = CASE WHEN attempts >= $3 THEN $4 ELSE NULL END,
    next_attempt_at = CASE WHEN attempts >= $3 THEN NULL ELSE $4 + ($5 * interval '1 second') END,
    last_error = 'identity_mail_delivery_failed', locked_at = NULL, locked_by = NULL
WHERE id = $1::uuid AND locked_by = $2 AND published_at IS NULL AND failed_at IS NULL`,
		eventID, workerID, maxAttempts, now, int64(retryAfter.Seconds()))
	if err != nil {
		return fmt.Errorf("fail identity challenge event: %w", err)
	}
	if result.RowsAffected() != 1 {
		return errors.New("identity challenge event lease was lost")
	}
	return nil
}

type ChallengeDeliveryWorker struct {
	repository    ChallengeDeliveryRepository
	sender        mailer.Sender
	workerID      string
	publicWebURL  string
	brandName     string
	pepper        []byte
	encryptionKey []byte
	now           func() time.Time
}

func NewChallengeDeliveryWorker(repository ChallengeDeliveryRepository, sender mailer.Sender, workerID, publicWebURL, brandName, pepper string) (*ChallengeDeliveryWorker, error) {
	if repository == nil || sender == nil || strings.TrimSpace(workerID) == "" || len(pepper) < 32 {
		return nil, errors.New("challenge delivery dependencies are incomplete")
	}
	parsedURL, err := url.Parse(strings.TrimRight(publicWebURL, "/"))
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return nil, errors.New("challenge delivery public URL is invalid")
	}
	key := sha256.Sum256([]byte("identity-challenge-encryption:" + pepper))
	return &ChallengeDeliveryWorker{
		repository: repository, sender: sender, workerID: workerID,
		publicWebURL: strings.TrimRight(publicWebURL, "/"), brandName: strings.TrimSpace(brandName),
		pepper: []byte(pepper), encryptionKey: key[:], now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (worker *ChallengeDeliveryWorker) RunOnce(ctx context.Context) (bool, error) {
	now := worker.now()
	event, err := worker.repository.Claim(ctx, worker.workerID, now, 5*time.Minute)
	if errors.Is(err, ErrNoChallengeDelivery) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	delivery, err := worker.repository.Load(ctx, event.ChallengeID, now)
	if errors.Is(err, ErrNotFound) {
		return true, worker.repository.Complete(ctx, event.ID, worker.workerID, now)
	}
	if err != nil {
		_ = worker.repository.Fail(ctx, event.ID, worker.workerID, 5, now, retryDelay(event.Attempts))
		return true, err
	}
	if err := worker.deliver(ctx, event, delivery); err != nil {
		failErr := worker.repository.Fail(ctx, event.ID, worker.workerID, 5, now, retryDelay(event.Attempts))
		if failErr != nil {
			return true, failErr
		}
		return true, err
	}
	return true, worker.repository.Complete(ctx, event.ID, worker.workerID, worker.now())
}

func (worker *ChallengeDeliveryWorker) deliver(ctx context.Context, event ChallengeDeliveryEvent, delivery ChallengeDelivery) error {
	service := &ChallengeService{pepper: worker.pepper}
	expectedDestination := service.privateHash("destination:" + strings.ToLower(strings.TrimSpace(delivery.Destination)))
	if len(expectedDestination) != len(delivery.DestinationHash) || subtle.ConstantTimeCompare(expectedDestination, delivery.DestinationHash) != 1 {
		return errors.New("challenge destination integrity check failed")
	}
	code, token, err := decryptChallengeDelivery(worker.encryptionKey, delivery.ChallengeID, delivery.Encrypted)
	if err != nil {
		return err
	}
	message, err := worker.message(event.ID, delivery, code, token)
	if err != nil {
		return err
	}
	if err := worker.sender.Send(ctx, message); err != nil {
		return errors.New("identity mail transport failed")
	}
	return nil
}

func (worker *ChallengeDeliveryWorker) message(eventID string, delivery ChallengeDelivery, code, token string) (mailer.Message, error) {
	action := "verification"
	if delivery.Purpose == ChallengePasswordReset {
		action = "password-reset"
	} else if delivery.Purpose != ChallengeEmailVerification {
		return mailer.Message{}, errors.New("unsupported identity challenge purpose")
	}
	query := url.Values{"auth": {action}, "challenge_id": {delivery.ChallengeID}, "token": {token}}
	actionURL := worker.publicWebURL + "/?" + query.Encode()
	minutes := max(1, int(delivery.ExpiresAt.Sub(worker.now()).Minutes()+0.999))
	brand := worker.brandName
	if brand == "" {
		brand = "FAUCON TECH"
	}
	localized := localizedChallengeCopy(delivery.Locale, delivery.Purpose, brand, code, actionURL, minutes)
	return mailer.Message{ID: eventID, To: delivery.Destination, Subject: localized.Subject, TextBody: localized.Text, HTMLBody: localized.HTML}, nil
}

type challengeCopy struct {
	Subject string
	Text    string
	HTML    string
}

func localizedChallengeCopy(locale string, purpose ChallengePurpose, brand, code, actionURL string, minutes int) challengeCopy {
	isFrench := strings.HasPrefix(strings.ToLower(locale), "fr")
	title, intro, actionLabel, security := "Verify your email address", "Use the code below or the secure button to confirm your email address.", "Confirm my email", "If you did not request this confirmation, you can ignore this message."
	if purpose == ChallengePasswordReset {
		title, intro, actionLabel, security = "Reset your password", "Use the code below or the secure button to choose a new password.", "Reset my password", "If you did not request a password reset, do not share this code and ignore this message."
	}
	if isFrench {
		title, intro, actionLabel, security = "Vérifiez votre adresse e-mail", "Utilisez le code ci-dessous ou le bouton sécurisé pour confirmer votre adresse e-mail.", "Confirmer mon e-mail", "Si vous n’avez pas demandé cette confirmation, vous pouvez ignorer ce message."
		if purpose == ChallengePasswordReset {
			title, intro, actionLabel, security = "Réinitialisez votre mot de passe", "Utilisez le code ci-dessous ou le bouton sécurisé pour choisir un nouveau mot de passe.", "Réinitialiser mon mot de passe", "Si vous n’avez pas demandé cette réinitialisation, ne partagez pas ce code et ignorez ce message."
		}
	}
	expiry := fmt.Sprintf("This code expires in %d minutes.", minutes)
	if isFrench {
		expiry = fmt.Sprintf("Ce code expire dans %d minutes.", minutes)
	}
	textBody := fmt.Sprintf("%s\n\n%s\n\nCode: %s\n%s\n\n%s\n\n%s\n\n%s", title, intro, code, expiry, actionURL, security, brand)
	safeBrand, safeTitle, safeIntro := html.EscapeString(brand), html.EscapeString(title), html.EscapeString(intro)
	safeAction, safeSecurity, safeExpiry := html.EscapeString(actionLabel), html.EscapeString(security), html.EscapeString(expiry)
	safeURL := html.EscapeString(actionURL)
	htmlBody := fmt.Sprintf(`<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title></head><body style="margin:0;background:#f5f8f9;font-family:Montserrat,'Segoe UI',Arial,sans-serif;color:#42526b"><table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:#f5f8f9"><tr><td align="center" style="padding:32px 16px"><table role="presentation" width="640" cellpadding="0" cellspacing="0" style="max-width:640px;width:100%%;background:#fff;border:1px solid #e9edf3;border-radius:18px"><tr><td style="padding:26px 44px 22px;border-bottom:1px solid #e9edf3;color:#0e2145;font-size:20px;font-weight:700">%s</td></tr><tr><td style="padding:40px 44px;font-size:15px;line-height:1.7"><div style="color:#0170ff;font-size:12px;font-weight:700;letter-spacing:1px;text-transform:uppercase">SÉCURITÉ</div><h1 style="color:#0e2145;font-size:26px;line-height:1.3;margin:10px 0 16px">%s</h1><p>%s</p><div style="background:#f0f6ff;border:1px solid #cfe2ff;border-radius:14px;margin:26px 0;padding:22px 18px;text-align:center"><div style="color:#62718a;font-size:12px;font-weight:700;text-transform:uppercase">CODE DE CONFIRMATION</div><div style="color:#0e2145;font-family:Consolas,monospace;font-size:34px;font-weight:800;letter-spacing:8px;margin:10px 0 8px">%s</div><div style="color:#62718a;font-size:13px">%s</div></div><table role="presentation" cellpadding="0" cellspacing="0" align="center"><tr><td style="background:#0170ff;border-radius:10px"><a href="%s" style="color:#fff;display:inline-block;font-weight:700;padding:14px 24px;text-decoration:none">%s</a></td></tr></table><div style="background:#fafcff;border:1px solid #e9edf3;border-radius:12px;color:#62718a;font-size:13px;margin:24px 0;padding:16px 18px"><strong style="color:#0e2145">Sécurité</strong><br>%s</div><p style="color:#718096;font-size:12px;word-break:break-all">%s</p></td></tr></table><div style="color:#718096;font-size:12px;padding:24px;text-align:center">© %d %s</div></td></tr></table></body></html>`,
		map[bool]string{true: "fr", false: "en"}[isFrench], safeTitle, safeBrand, safeTitle, safeIntro, html.EscapeString(code), safeExpiry, safeURL, safeAction, safeSecurity, safeURL, time.Now().UTC().Year(), safeBrand)
	return challengeCopy{Subject: title + " — " + brand, Text: textBody, HTML: htmlBody}
}

func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 5 {
		attempt = 5
	}
	return time.Duration(1<<(attempt-1)) * time.Minute
}
