package instructorapplications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const reviewScope = "identity.instructor_application.review"

func (repository *PostgresRepository) ListForReview(ctx context.Context, query ReviewQuery, locale string) (ReviewPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 50 {
		query.PerPage = 12
	}
	locale = normalizedLocale(locale)
	predicate := ` WHERE ($2='' OR account.display_name ILIKE '%'||$2||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$2||'%' OR COALESCE(application.description,'') ILIKE '%'||$2||'%')
		AND ($3='' OR application.status=$3)
		AND ($4='' OR application.requested_role=$4)`
	countPredicate := ` WHERE ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%' OR COALESCE(application.description,'') ILIKE '%'||$1||'%')
		AND ($2='' OR application.status=$2)
		AND ($3='' OR application.requested_role=$3)`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.instructor_applications application JOIN identity.accounts account ON account.id=application.account_id`+countPredicate, query.Search, query.Status, query.RequestedRole).Scan(&total); err != nil {
		return ReviewPage{}, fmt.Errorf("count instructor applications: %w", err)
	}
	rows, err := repository.pool.Query(ctx, reviewSelect+predicate+` ORDER BY (application.status IN ('pending','pending_pay_package')) DESC,application.submitted_at DESC NULLS LAST,application.updated_at DESC,application.id DESC LIMIT $5 OFFSET $6`, locale, query.Search, query.Status, query.RequestedRole, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return ReviewPage{}, fmt.Errorf("list instructor applications: %w", err)
	}
	defer rows.Close()
	items := make([]ReviewApplication, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanReviewApplication(rows)
		if scanErr != nil {
			return ReviewPage{}, fmt.Errorf("scan instructor application: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ReviewPage{}, fmt.Errorf("iterate instructor applications: %w", err)
	}
	lastPage := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return ReviewPage{Items: items, Page: ReviewPageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) ReviewApplication(ctx context.Context, applicationID, locale string) (ReviewApplication, error) {
	item, err := loadReviewApplication(ctx, repository.pool, applicationID, normalizedLocale(locale))
	if errors.Is(err, pgx.ErrNoRows) {
		return ReviewApplication{}, ErrNotFound
	}
	if err != nil {
		return ReviewApplication{}, fmt.Errorf("load instructor application review: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) ResolvePrivateFile(ctx context.Context, applicationID, fileID string) (PrivateFile, error) {
	var item PrivateFile
	err := repository.pool.QueryRow(ctx, `SELECT file.storage_path,file.original_name,file.mime_type,file.size_bytes
		FROM identity.instructor_application_files file
		JOIN identity.instructor_applications application ON application.id=file.application_id
		WHERE application.id=$1::uuid AND file.id=$2::uuid AND file.deleted_at IS NULL`, applicationID, fileID).
		Scan(&item.StoragePath, &item.OriginalName, &item.MIMEType, &item.SizeBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return PrivateFile{}, ErrFileNotFound
	}
	if err != nil {
		return PrivateFile{}, fmt.Errorf("resolve instructor application file: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) Decide(ctx context.Context, command ReviewCommand, locale string) (ReviewReceipt, error) {
	hash, err := mutationHash(map[string]any{"application_id": command.ApplicationID, "decision": command.Decision, "note": command.Note, "version": command.ExpectedVersion})
	if err != nil {
		return ReviewReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ReviewReceipt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	replay, reused, err := reserveReview(ctx, tx, command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return ReviewReceipt{}, err
	}
	if reused {
		replay.Reused = true
		return replay, tx.Commit(ctx)
	}

	var accountID, requestedRole, status string
	var version int64
	err = tx.QueryRow(ctx, `SELECT account_id::text,requested_role,status,administration_version FROM identity.instructor_applications WHERE id=$1::uuid FOR UPDATE`, command.ApplicationID).Scan(&accountID, &requestedRole, &status, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReviewReceipt{}, ErrNotFound
	}
	if err != nil {
		return ReviewReceipt{}, fmt.Errorf("lock instructor application review: %w", err)
	}
	if version != command.ExpectedVersion {
		return ReviewReceipt{}, ErrVersionConflict
	}
	if accountID == command.ActorID {
		return ReviewReceipt{}, ErrSelfReview
	}
	if status != "pending" && status != "pending_pay_package" {
		return ReviewReceipt{}, ErrStateConflict
	}

	decisionStatus := map[string]string{"accept": "accepted", "request_changes": "changes_requested", "reject": "rejected"}[command.Decision]
	if decisionStatus == "" {
		return ReviewReceipt{}, ErrStateConflict
	}
	submittedExpression := "submitted_at"
	if decisionStatus == "changes_requested" {
		submittedExpression = "NULL"
	}
	if _, err = tx.Exec(ctx, `UPDATE identity.instructor_applications SET status=$2,submitted_at=`+submittedExpression+`,reviewed_at=CURRENT_TIMESTAMP,reviewer_id=$3::uuid,review_note=NULLIF($4,''),administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ApplicationID, decisionStatus, command.ActorID, strings.TrimSpace(command.Note)); err != nil {
		return ReviewReceipt{}, fmt.Errorf("update instructor application review: %w", err)
	}

	var revoked int64
	if command.Decision == "accept" {
		var roleID string
		if err = tx.QueryRow(ctx, `SELECT id::text FROM identity.roles WHERE code=$1::citext`, requestedRole).Scan(&roleID); errors.Is(err, pgx.ErrNoRows) {
			return ReviewReceipt{}, ErrRoleUnavailable
		} else if err != nil {
			return ReviewReceipt{}, fmt.Errorf("resolve instructor role: %w", err)
		}
		if _, err = tx.Exec(ctx, `UPDATE identity.account_roles SET is_primary=false WHERE account_id=$1::uuid AND is_primary`, accountID); err != nil {
			return ReviewReceipt{}, fmt.Errorf("clear primary instructor role: %w", err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true) ON CONFLICT(account_id,role_id) DO UPDATE SET is_primary=true,assigned_at=CURRENT_TIMESTAMP`, accountID, roleID); err != nil {
			return ReviewReceipt{}, fmt.Errorf("grant instructor role: %w", err)
		}
		if _, err = tx.Exec(ctx, `UPDATE identity.accounts SET administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, accountID); err != nil {
			return ReviewReceipt{}, fmt.Errorf("version instructor account: %w", err)
		}
		result, revokeErr := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP`, accountID)
		if revokeErr != nil {
			return ReviewReceipt{}, fmt.Errorf("revoke instructor sessions: %w", revokeErr)
		}
		revoked = result.RowsAffected()
		if _, err = tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, accountID); err != nil {
			return ReviewReceipt{}, fmt.Errorf("invalidate instructor credentials: %w", err)
		}
	}

	if err = recordMutation(ctx, tx, command.ActorID, command.ApplicationID, "identity.instructor_application."+decisionStatus, "InstructorApplication"+eventSuffix(decisionStatus), map[string]any{"status": decisionStatus, "requested_role": requestedRole, "account_public_id": accountID}); err != nil {
		return ReviewReceipt{}, err
	}
	if err = createReviewNotification(ctx, tx, accountID, command.ActorID, command.ApplicationID, decisionStatus, strings.TrimSpace(command.Note)); err != nil {
		return ReviewReceipt{}, err
	}
	item, err := loadReviewApplication(ctx, tx, command.ApplicationID, normalizedLocale(locale))
	if err != nil {
		return ReviewReceipt{}, err
	}
	receipt := ReviewReceipt{Application: item, RevokedSessions: revoked}
	if err = completeReview(ctx, tx, command.IdempotencyKey, receipt); err != nil {
		return ReviewReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ReviewReceipt{}, err
	}
	return receipt, nil
}

const reviewSelect = `SELECT application.id::text,application.account_id::text,application.legacy_id,application.requested_role,COALESCE(application.description,''),application.status,application.submitted_at,COALESCE(application.review_note,''),application.created_at,application.updated_at,application.administration_version,
	account.display_name,COALESCE(account.email::text,''),COALESCE(profile.avatar_path,''),COALESCE(reviewer.display_name,''),application.reviewed_at,
	COALESCE((SELECT jsonb_agg(occupation.category_id::text ORDER BY occupation.category_id::text) FROM identity.instructor_application_occupations occupation WHERE occupation.application_id=application.id),'[]'::jsonb),
	COALESCE((SELECT jsonb_agg(COALESCE(value.title,category.slug) ORDER BY COALESCE(value.title,category.slug),category.id) FROM identity.instructor_application_occupations occupation JOIN learning.categories category ON category.id=occupation.category_id LEFT JOIN LATERAL(SELECT translation.title FROM learning.category_translations translation WHERE translation.category_id=category.id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value ON true WHERE occupation.application_id=application.id),'[]'::jsonb),
	COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',file.id::text,'purpose',file.purpose,'original_name',file.original_name,'mime_type',file.mime_type,'extension',file.extension,'size_bytes',file.size_bytes,'scan_status',file.scan_status,'created_at',file.created_at) ORDER BY file.purpose,file.id) FROM identity.instructor_application_files file WHERE file.application_id=application.id AND file.deleted_at IS NULL),'[]'::jsonb)
FROM identity.instructor_applications application
JOIN identity.accounts account ON account.id=application.account_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id
LEFT JOIN identity.accounts reviewer ON reviewer.id=application.reviewer_id`

func loadReviewApplication(ctx context.Context, query queryer, applicationID, locale string) (ReviewApplication, error) {
	return scanReviewApplication(query.QueryRow(ctx, reviewSelect+` WHERE application.id=$2::uuid`, locale, applicationID))
}

type rowScanner interface {
	Scan(...any) error
}

func scanReviewApplication(row rowScanner) (ReviewApplication, error) {
	var item ReviewApplication
	var categoryIDs, categoryTitles, files []byte
	err := row.Scan(&item.PublicID, &item.AccountID, &item.LegacyID, &item.RequestedRole, &item.Description, &item.Status, &item.SubmittedAt, &item.ReviewNote, &item.CreatedAt, &item.UpdatedAt, &item.Version, &item.DisplayName, &item.Email, &item.AvatarURL, &item.ReviewerName, &item.ReviewedAt, &categoryIDs, &categoryTitles, &files)
	if err != nil {
		return ReviewApplication{}, err
	}
	item.CategoryIDs = []string{}
	item.CategoryTitles = []string{}
	item.Files = []File{}
	if err = json.Unmarshal(categoryIDs, &item.CategoryIDs); err != nil {
		return ReviewApplication{}, err
	}
	if err = json.Unmarshal(categoryTitles, &item.CategoryTitles); err != nil {
		return ReviewApplication{}, err
	}
	if err = json.Unmarshal(files, &item.Files); err != nil {
		return ReviewApplication{}, err
	}
	return item, nil
}

func reserveReview(ctx context.Context, tx pgx.Tx, key, hash, actorID string) (ReviewReceipt, bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, reviewScope, key, hash, actorID)
	if err != nil {
		return ReviewReceipt{}, false, fmt.Errorf("reserve instructor review: %w", err)
	}
	if result.RowsAffected() == 1 {
		return ReviewReceipt{}, false, nil
	}
	var storedHash, storedOwner string
	var response []byte
	var completedAt *time.Time
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, reviewScope, key).Scan(&storedHash, &storedOwner, &response, &completedAt); err != nil {
		return ReviewReceipt{}, false, fmt.Errorf("load instructor review idempotency: %w", err)
	}
	if storedHash != hash || storedOwner != actorID {
		return ReviewReceipt{}, false, ErrIdempotencyConflict
	}
	if completedAt == nil || len(response) == 0 {
		return ReviewReceipt{}, false, ErrIdempotencyBusy
	}
	var replay ReviewReceipt
	if err = json.Unmarshal(response, &replay); err != nil {
		return ReviewReceipt{}, false, fmt.Errorf("decode instructor review replay: %w", err)
	}
	return replay, true, nil
}

func completeReview(ctx context.Context, tx pgx.Tx, key string, receipt ReviewReceipt) error {
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, reviewScope, key, encoded)
	return err
}

func createReviewNotification(ctx context.Context, tx pgx.Tx, accountID, actorID, applicationID, status, note string) error {
	titles := map[string]map[string]string{
		"accepted":          {"fr": "Votre candidature formateur est acceptée", "en": "Your instructor application was accepted"},
		"changes_requested": {"fr": "Votre candidature nécessite des corrections", "en": "Your instructor application needs changes"},
		"rejected":          {"fr": "Décision sur votre candidature formateur", "en": "Instructor application decision"},
	}
	bodies := map[string]map[string]string{
		"accepted":          {"fr": "Votre nouveau rôle professionnel est maintenant actif. Reconnectez-vous pour actualiser vos autorisations.", "en": "Your new professional role is now active. Sign in again to refresh your permissions."},
		"changes_requested": {"fr": "L’équipe de modération vous demande de corriger puis de soumettre à nouveau votre dossier.", "en": "The moderation team asked you to update and resubmit your application."},
		"rejected":          {"fr": "Votre candidature n’a pas été acceptée. Vous pouvez corriger votre dossier et soumettre une nouvelle demande.", "en": "Your application was not accepted. You may update it and submit again."},
	}
	title, titleErr := json.Marshal(titles[status])
	body := bodies[status]
	if note != "" {
		body["fr"] += " Motif : " + note
		body["en"] += " Note: " + note
	}
	bodyJSON, bodyErr := json.Marshal(body)
	if titleErr != nil || bodyErr != nil {
		return errors.Join(titleErr, bodyErr)
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.notifications(recipient_id,sender_id,sender_type,category,template_code,title_i18n,body_i18n,action_url,resource_type,resource_public_id,data) VALUES($1::uuid,$2::uuid,'administrator','account','instructor_application.reviewed',$3::jsonb,$4::jsonb,'/become-instructor','instructor_application',$5,'{}'::jsonb)`, accountID, actorID, title, bodyJSON, applicationID)
	if err != nil {
		return fmt.Errorf("notify instructor application decision: %w", err)
	}
	return nil
}

func eventSuffix(status string) string {
	return map[string]string{"accepted": "Accepted", "changes_requested": "ChangesRequested", "rejected": "Rejected"}[status]
}
