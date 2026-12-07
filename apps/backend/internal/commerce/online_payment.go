package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

type OnlinePaymentService struct {
	pool                                    *pgxpool.Pool
	provider, checkoutBaseURL, publicWebURL string
	secret                                  []byte
}

func NewOnlinePaymentService(pool *pgxpool.Pool, provider, checkoutBaseURL, publicWebURL, secret string) *OnlinePaymentService {
	return &OnlinePaymentService{pool: pool, provider: strings.ToLower(strings.TrimSpace(provider)), checkoutBaseURL: strings.TrimSpace(checkoutBaseURL), publicWebURL: strings.TrimRight(publicWebURL, "/"), secret: []byte(secret)}
}

func (service *OnlinePaymentService) Enabled() bool {
	if service == nil || service.provider == "" || len(service.secret) < 32 {
		return false
	}
	checkout, err := url.Parse(service.checkoutBaseURL)
	if err != nil || checkout.Host == "" {
		return false
	}
	return checkout.Scheme == "https" || (checkout.Scheme == "http" && (checkout.Hostname() == "localhost" || checkout.Hostname() == "127.0.0.1" || checkout.Hostname() == "::1"))
}

func (service *OnlinePaymentService) Initiate(ctx context.Context, actorID, identifier, requestID string) (OnlinePaymentInitiation, error) {
	if !service.Enabled() {
		return OnlinePaymentInitiation{}, ErrPaymentUnavailable
	}
	return offlineMutation(ctx, service.pool, "commerce.online.payment.initiate", actorID, requestID, map[string]string{"order": identifier, "provider": service.provider}, func(tx pgx.Tx) (OnlinePaymentInitiation, error) {
		var orderID, reference, currency, status string
		var total int64
		var expires time.Time
		err := tx.QueryRow(ctx, `SELECT id::text,reference,currency,status,total_minor,expires_at FROM commerce.orders WHERE account_id=$1::uuid AND (id::text=$2 OR reference=$2) FOR UPDATE`, actorID, identifier).Scan(&orderID, &reference, &currency, &status, &total, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return OnlinePaymentInitiation{}, ErrNotFound
		}
		if err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if status != "pending_payment" || !expires.After(time.Now()) || total <= 0 {
			return OnlinePaymentInitiation{}, ErrPaymentState
		}
		if err = holdProductInventoryForPayment(ctx, tx, orderID, actorID); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if err = holdEventTicketReservationsForPayment(ctx, tx, orderID, actorID); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		attemptID, providerReference := uuid.NewString(), uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.payment_attempts(id,order_id,provider,provider_reference,status,amount_minor,currency,idempotency_key,safe_metadata) VALUES($1::uuid,$2::uuid,$3,$4,'redirected',$5,$6,$7::uuid,jsonb_build_object('order_reference',$8::text))`, attemptID, orderID, service.provider, providerReference, total, currency, requestID, reference); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE commerce.orders SET status='processing',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, orderID); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings booking SET checkout_expires_at=CURRENT_TIMESTAMP+INTERVAL '1 hour',updated_at=CURRENT_TIMESTAMP FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=booking.id AND booking.learner_id=$2::uuid AND booking.reserved_at IS NULL`, orderID, actorID); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND ((item.item_kind='course' AND item.course_id=cart.course_id) OR (item.item_kind='product' AND item.product_id=cart.product_id) OR (item.item_kind='bundle' AND item.bundle_id=cart.bundle_id) OR (item.item_kind='event_ticket' AND item.event_ticket_id=cart.event_ticket_id) OR (item.item_kind='meeting_package' AND item.meeting_package_id=cart.meeting_package_id) OR (item.item_kind='meeting_booking' AND item.meeting_booking_id=cart.meeting_booking_id))`, actorID, orderID); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		if err = recordOrderMutation(ctx, tx, actorID, orderID, "CommerceOnlinePaymentInitiated", "commerce.order.online_payment_initiated", map[string]any{"provider": service.provider, "status": "processing"}); err != nil {
			return OnlinePaymentInitiation{}, err
		}
		checkout, err := url.Parse(service.checkoutBaseURL)
		if err != nil {
			return OnlinePaymentInitiation{}, ErrPaymentUnavailable
		}
		values := checkout.Query()
		values.Set("reference", providerReference)
		values.Set("merchant_order", reference)
		values.Set("amount_minor", fmt.Sprint(total))
		values.Set("currency", currency)
		values.Set("return_url", service.publicWebURL+"/checkout/"+orderID)
		checkout.RawQuery = values.Encode()
		return OnlinePaymentInitiation{AttemptID: attemptID, OrderID: orderID, Provider: service.provider, ProviderReference: providerReference, Status: "redirected", CheckoutURL: checkout.String(), ExpiresAt: expires.UTC().Format(time.RFC3339Nano)}, nil
	})
}

func (service *OnlinePaymentService) Verify(timestamp, signature string, body []byte, now time.Time) error {
	if !service.Enabled() {
		return ErrPaymentUnavailable
	}
	parsed, err := time.Parse(time.RFC3339, timestamp)
	if err != nil || now.Sub(parsed) > 5*time.Minute || parsed.Sub(now) > time.Minute {
		return ErrPaymentSignature
	}
	mac := hmac.New(sha256.New, service.secret)
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	provided, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(signature), "sha256="))
	if err != nil || len(provided) != len(expected) || subtle.ConstantTimeCompare(provided, expected) != 1 {
		return ErrPaymentSignature
	}
	return nil
}

func (service *OnlinePaymentService) Process(ctx context.Context, event OnlinePaymentEvent, payloadHash, signatureHash string) (OnlinePaymentEventResult, error) {
	if !service.Enabled() {
		return OnlinePaymentEventResult{}, ErrPaymentUnavailable
	}
	processed, processErr := platformdatabase.RetrySerializable(ctx, func() (OnlinePaymentEventResult, error) {
		tx, err := service.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return OnlinePaymentEventResult{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		webhookID := uuid.NewString()
		result, err := tx.Exec(ctx, `INSERT INTO commerce.payment_webhook_events(id,provider,provider_event_id,provider_reference,event_type,amount_minor,currency,payload_hash,signature_hash) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(provider,provider_event_id) DO NOTHING`, webhookID, service.provider, event.ProviderEventID, event.ProviderReference, event.EventType, event.AmountMinor, event.Currency, payloadHash, signatureHash)
		if err != nil {
			return OnlinePaymentEventResult{}, err
		}
		if result.RowsAffected() == 0 {
			var storedReference, storedPayloadHash, processingStatus, errorCode string
			if err = tx.QueryRow(ctx, `SELECT provider_reference,payload_hash,processing_status,COALESCE(error_code,'') FROM commerce.payment_webhook_events WHERE provider=$1 AND provider_event_id=$2`, service.provider, event.ProviderEventID).Scan(&storedReference, &storedPayloadHash, &processingStatus, &errorCode); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if storedPayloadHash != payloadHash || storedReference != event.ProviderReference {
				return OnlinePaymentEventResult{}, ErrIdempotencyConflict
			}
			if processingStatus == "failed" {
				if errorCode == "payment_not_found" {
					return OnlinePaymentEventResult{}, ErrNotFound
				}
				return OnlinePaymentEventResult{}, ErrPaymentState
			}
			var out OnlinePaymentEventResult
			err = tx.QueryRow(ctx, `SELECT attempt.id::text,attempt.order_id::text,attempt.status FROM commerce.payment_webhook_events event JOIN commerce.payment_attempts attempt ON attempt.provider=event.provider AND attempt.provider_reference=event.provider_reference WHERE event.provider=$1 AND event.provider_event_id=$2`, service.provider, event.ProviderEventID).Scan(&out.AttemptID, &out.OrderID, &out.Status)
			out.Reused = true
			if err == nil {
				err = tx.Commit(ctx)
			}
			return out, err
		}
		var attemptID, orderID, attemptStatus, orderStatus, currency, actorID string
		var amount int64
		err = tx.QueryRow(ctx, `SELECT attempt.id::text,attempt.order_id::text,attempt.status,order_value.status,attempt.amount_minor,attempt.currency,order_value.account_id::text FROM commerce.payment_attempts attempt JOIN commerce.orders order_value ON order_value.id=attempt.order_id WHERE attempt.provider=$1 AND attempt.provider_reference=$2 FOR UPDATE OF attempt,order_value`, service.provider, event.ProviderReference).Scan(&attemptID, &orderID, &attemptStatus, &orderStatus, &amount, &currency, &actorID)
		if errors.Is(err, pgx.ErrNoRows) {
			return OnlinePaymentEventResult{}, ErrNotFound
		}
		if err != nil {
			return OnlinePaymentEventResult{}, err
		}
		if amount != event.AmountMinor || currency != event.Currency {
			return OnlinePaymentEventResult{}, ErrPaymentState
		}
		newStatus := strings.TrimPrefix(event.EventType, "payment.")
		if event.EventType == "payment.captured" && attemptStatus != "captured" {
			if orderStatus != "processing" || (attemptStatus != "redirected" && attemptStatus != "authorized") {
				return OnlinePaymentEventResult{}, ErrPaymentState
			}
			if _, err = tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status='captured',captured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, attemptID); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if _, err = tx.Exec(ctx, `UPDATE commerce.orders SET status='paid',paid_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, orderID); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if _, err = tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='captured',captured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, orderID); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if _, err = postCapturedOrder(ctx, tx, orderID, attemptID, actorID, webhookID); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if err = grantOrderLearningAccess(ctx, tx, orderID, actorID); err != nil {
				return OnlinePaymentEventResult{}, err
			}
			if err = recordOrderMutation(ctx, tx, actorID, orderID, "CommerceOnlinePaymentCaptured", "commerce.order.online_payment_captured", map[string]any{"provider": service.provider, "status": "paid", "amount_minor": amount, "currency": currency}); err != nil {
				return OnlinePaymentEventResult{}, err
			}
		} else if event.EventType == "payment.authorized" && attemptStatus == "redirected" {
			_, err = tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status='authorized',authorized_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, attemptID)
		} else if (event.EventType == "payment.failed" || event.EventType == "payment.cancelled") && attemptStatus != "captured" {
			_, err = tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status=$2,failed_at=CASE WHEN $2='failed' THEN CURRENT_TIMESTAMP ELSE failed_at END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, attemptID, newStatus)
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE commerce.orders SET status=$1,updated_at=CURRENT_TIMESTAMP,cancelled_at=CASE WHEN $1='cancelled' THEN CURRENT_TIMESTAMP ELSE cancelled_at END WHERE id=$2::uuid`, newStatus, orderID)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, orderID)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, orderID)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, orderID)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings booking SET status='canceled',checkout_expires_at=NULL,locked_at=NULL,updated_at=CURRENT_TIMESTAMP
FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=booking.id
  AND booking.reserved_at IS NULL AND booking.status='pending'`, orderID)
			}
		}
		if err != nil {
			return OnlinePaymentEventResult{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE commerce.payment_webhook_events SET processing_status='processed',processed_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, webhookID); err != nil {
			return OnlinePaymentEventResult{}, err
		}
		if err = tx.QueryRow(ctx, `SELECT status FROM commerce.payment_attempts WHERE id=$1::uuid`, attemptID).Scan(&newStatus); err != nil {
			return OnlinePaymentEventResult{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return OnlinePaymentEventResult{}, err
		}
		return OnlinePaymentEventResult{AttemptID: attemptID, OrderID: orderID, Status: newStatus}, nil
	})
	if processErr == ErrPaymentState || processErr == ErrNotFound {
		errorCode := "payment_state_conflict"
		if processErr == ErrNotFound {
			errorCode = "payment_not_found"
		}
		service.recordFailedEvent(ctx, event, payloadHash, signatureHash, errorCode)
	}
	return processed, processErr
}

func (service *OnlinePaymentService) recordFailedEvent(ctx context.Context, event OnlinePaymentEvent, payloadHash, signatureHash, errorCode string) {
	_, _ = service.pool.Exec(ctx, `INSERT INTO commerce.payment_webhook_events(id,provider,provider_event_id,provider_reference,event_type,amount_minor,currency,payload_hash,signature_hash,processing_status,error_code,processed_at) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,'failed',$10,CURRENT_TIMESTAMP) ON CONFLICT(provider,provider_event_id) DO NOTHING`, uuid.NewString(), service.provider, event.ProviderEventID, event.ProviderReference, event.EventType, event.AmountMinor, event.Currency, payloadHash, signatureHash, errorCode)
}

func hashHex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}
func decodeOnlineEvent(body []byte) (OnlinePaymentEvent, error) {
	var event OnlinePaymentEvent
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&event); err != nil {
		return event, err
	}
	event.ProviderEventID = strings.TrimSpace(event.ProviderEventID)
	event.ProviderReference = strings.TrimSpace(event.ProviderReference)
	event.EventType = strings.TrimSpace(event.EventType)
	event.Currency = strings.ToUpper(strings.TrimSpace(event.Currency))
	if event.ProviderEventID == "" || len(event.ProviderEventID) > 191 || event.ProviderReference == "" || len(event.ProviderReference) > 191 || event.AmountMinor <= 0 || !currencyPattern.MatchString(event.Currency) || !oneOfCommerce(event.EventType, "payment.authorized", "payment.captured", "payment.failed", "payment.cancelled") {
		return event, errors.New("invalid payment event")
	}
	return event, nil
}
