package storereviews

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const reviewSelect = `SELECT review.id::text,review.legacy_id,review.product_id::text,product.slug,COALESCE(product_translation.title,''),
review.author_account_id::text,COALESCE(author.display_name,''),
review.product_quality,review.purchase_worth,review.delivery_quality,review.seller_quality,review.rating,
COALESCE(review.body,''),review.status,review.administration_version,
COALESCE(moderator.display_name,''),review.moderated_at,review.created_at,review.updated_at
FROM commerce.product_reviews review
JOIN commerce.products product ON product.id=review.product_id
JOIN identity.accounts author ON author.id=review.author_account_id
LEFT JOIN identity.accounts moderator ON moderator.id=review.moderated_by
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) product_translation ON true`

// reviewFilter reprend les filtres de l'écran Laravel : texte, statut, produit
// et intervalle de dates sur la création.
const reviewFilter = ` WHERE ($1='' OR COALESCE(review.body,'') ILIKE '%'||$1||'%')
AND ($2='' OR review.status=$2)
AND ($3='' OR product.id::text=$3 OR product.legacy_id::text=$3)
AND ($4='' OR review.created_at >= $4::date)
AND ($5='' OR review.created_at < ($5::date + INTERVAL '1 day'))`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	countSQL := `SELECT count(*)::int FROM commerce.product_reviews review JOIN commerce.products product ON product.id=review.product_id` + reviewFilter
	if err := repository.pool.QueryRow(ctx, countSQL, query.Search, query.Status, query.ProductID, query.From, query.To).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, reviewSelect+reviewFilter+` ORDER BY review.created_at DESC,review.id DESC LIMIT $6 OFFSET $7`, query.Search, query.Status, query.ProductID, query.From, query.To, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Review, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanReview(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx)
	if err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

// summary porte sur l'ensemble des avis, jamais sur la page courante : c'est ce
// que l'écran Laravel affichait.
func (repository *PostgresRepository) summary(ctx context.Context) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM commerce.product_reviews),
(SELECT count(*)::int FROM commerce.product_reviews WHERE status='active'),
(SELECT count(*)::int FROM commerce.product_reviews WHERE status='pending'),
COALESCE((SELECT round(avg(rating),2) FROM commerce.product_reviews WHERE status='active'),0),
(SELECT count(*)::int FROM commerce.products product WHERE product.status='active' AND NOT EXISTS(SELECT 1 FROM commerce.product_reviews review WHERE review.product_id=product.id))`).
		Scan(&summary.Total, &summary.Published, &summary.Pending, &summary.AverageRating, &summary.ProductsWithoutReview)
	return summary, err
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier string) (Review, error) {
	item, err := scanReview(repository.pool.QueryRow(ctx, reviewSelect+` WHERE review.id::text=$1 OR review.legacy_id::text=$1`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) Moderate(ctx context.Context, command ModerateCommand) (MutationReceipt, error) {
	if command.Status != StatusPending && command.Status != StatusActive {
		return MutationReceipt{}, ErrInvalidStatus
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_review.moderate", command.IdempotencyKey, hashOf(command.ReviewID, command.ExpectedVersion, command.Status), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		var receipt MutationReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return receipt, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return receipt, err
		}
		return receipt, nil
	}
	var id, productID, previous string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,product_id::text,status,administration_version FROM commerce.product_reviews WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.ReviewID).Scan(&id, &productID, &previous, &version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce.product_reviews SET status=$2,moderated_by=$3::uuid,moderated_at=CURRENT_TIMESTAMP,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Status, command.ActorID); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, productID, "commerce.product_review.moderated", "StoreReviewModerated", map[string]any{"from": previous, "to": command.Status}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanReview(tx.QueryRow(ctx, reviewSelect+` WHERE review.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Review: item}
	if err = complete(ctx, tx, "commerce.product_review.moderate", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_review.delete", command.IdempotencyKey, hashOf(command.ReviewID, command.ExpectedVersion), command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return receipt, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return receipt, err
		}
		return receipt, nil
	}
	var id, productID, status string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,product_id::text,status,administration_version FROM commerce.product_reviews WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.ReviewID).Scan(&id, &productID, &status, &version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err = record(ctx, tx, command.ActorID, id, productID, "commerce.product_review.deleted", "StoreReviewDeleted", map[string]any{"from": status}); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM commerce.product_reviews WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{ReviewID: id, ProductID: productID}
	if err = complete(ctx, tx, "commerce.product_review.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

type rowScanner interface{ Scan(...any) error }

func scanReview(row rowScanner) (Review, error) {
	var item Review
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.ProductID, &item.ProductSlug, &item.ProductTitle,
		&item.AuthorID, &item.AuthorName,
		&item.ProductQuality, &item.PurchaseWorth, &item.DeliveryQuality, &item.SellerQuality, &item.Rating,
		&item.Body, &item.Status, &item.Version,
		&item.ModeratorName, &item.ModeratedAt, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Status = strings.TrimSpace(query.Status)
	query.ProductID = strings.TrimSpace(query.ProductID)
	query.From = strings.TrimSpace(query.From)
	query.To = strings.TrimSpace(query.To)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 12
	}
	return query
}

func hashOf(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &completed, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || owner != actorID || completed == nil {
		return false, nil, ErrIdempotencyConflict
	}
	return true, response, nil
}

func complete(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}

// record journalise la transition sans le texte de l'avis ni le nom de son
// auteur : un avis est une donnée personnelle.
func record(ctx context.Context, tx pgx.Tx, actorID, reviewID, productID, action, event string, transition map[string]any) error {
	changes, _ := json.Marshal(transition)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_review',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, reviewID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_review',$1,$2,jsonb_build_object('review_public_id',$1::text,'product_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, reviewID, event, productID)
	return err
}
