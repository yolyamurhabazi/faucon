package contact

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"lms.local/platform/internal/platform/mailer"
)

type ReplyDeliveryWorker struct {
	repository ReplyDeliveryRepository
	sender     mailer.Sender
	workerID   string
	brandName  string
	now        func() time.Time
}

func NewReplyDeliveryWorker(repository ReplyDeliveryRepository, sender mailer.Sender, workerID, brandName string) (*ReplyDeliveryWorker, error) {
	if repository == nil || sender == nil || strings.TrimSpace(workerID) == "" {
		return nil, errors.New("contact reply repository, sender and worker ID are required")
	}
	brandName = strings.TrimSpace(brandName)
	if brandName == "" {
		brandName = "LMS"
	}
	return &ReplyDeliveryWorker{repository: repository, sender: sender, workerID: workerID, brandName: brandName, now: time.Now}, nil
}

func (worker *ReplyDeliveryWorker) RunOnce(ctx context.Context) (bool, error) {
	now := worker.now().UTC()
	delivery, err := worker.repository.ClaimReply(ctx, worker.workerID, now)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	message := worker.message(delivery)
	if err = worker.sender.Send(ctx, message); err != nil {
		backoff := time.Duration(1<<min(delivery.Attempts, 6)) * time.Minute
		if markErr := worker.repository.MarkReplyFailed(ctx, delivery.MessageID, worker.workerID, "temporary delivery failure", now.Add(backoff)); markErr != nil {
			return true, fmt.Errorf("contact reply delivery failed and failure state was not persisted: %w", markErr)
		}
		return true, errors.New("contact reply delivery failed")
	}
	if err = worker.repository.MarkReplyDelivered(ctx, delivery.MessageID, worker.workerID, now); err != nil {
		return true, err
	}
	return true, nil
}

func (worker *ReplyDeliveryWorker) message(delivery ReplyDelivery) mailer.Message {
	subject := "Réponse à votre message : " + strings.TrimSpace(delivery.Subject)
	textBody := fmt.Sprintf("Bonjour %s,\n\n%s\n\nCordialement,\n%s", delivery.Name, delivery.Reply, worker.brandName)
	htmlBody := `<!doctype html><html lang="fr"><body style="margin:0;background:#f5f7fb;font-family:Arial,sans-serif;color:#1f2937"><table role="presentation" width="100%" cellspacing="0" cellpadding="0"><tr><td align="center" style="padding:32px 16px"><table role="presentation" width="600" cellspacing="0" cellpadding="0" style="max-width:600px;background:#fff;border-radius:16px;overflow:hidden"><tr><td style="padding:24px 28px;background:#2563eb;color:#fff;font-size:22px;font-weight:700">` + html.EscapeString(worker.brandName) + `</td></tr><tr><td style="padding:30px 28px"><p style="margin:0 0 18px">Bonjour ` + html.EscapeString(delivery.Name) + `,</p><p style="margin:0 0 12px;color:#64748b">Notre équipe a répondu à votre message.</p><div style="border:1px solid #dbe3ef;border-left:4px solid #2563eb;border-radius:10px;padding:18px;white-space:pre-wrap;line-height:1.6">` + html.EscapeString(delivery.Reply) + `</div><p style="margin:22px 0 0">Cordialement,<br><strong>` + html.EscapeString(worker.brandName) + `</strong></p></td></tr></table></td></tr></table></body></html>`
	return mailer.Message{ID: delivery.MessageID, To: delivery.Email, Subject: subject, TextBody: textBody, HTMLBody: htmlBody}
}
