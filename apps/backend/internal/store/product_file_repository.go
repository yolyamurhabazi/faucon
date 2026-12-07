package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (repository *PostgresRepository) ListOwnedFiles(ctx context.Context, ownerID, productIdentifier, locale string) ([]ProductFile, error) {
	rows, err := repository.pool.Query(ctx, productFileSelectSQL()+`
WHERE product.creator_account_id=$2::uuid AND product.deleted_at IS NULL
  AND (product.id::text=$3 OR product.slug=$3) AND file.deleted_at IS NULL
ORDER BY file.display_order,file.created_at,file.id`, normalizeLocale(locale), ownerID, strings.TrimSpace(productIdentifier))
	if err != nil {
		return nil, fmt.Errorf("query owned product files: %w", err)
	}
	defer rows.Close()
	items := make([]ProductFile, 0)
	for rows.Next() {
		item, scanErr := scanProductFile(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		item.DownloadPath = "/api/v3/products/" + item.ProductID + "/files/" + item.PublicID + "/download"
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		var exists bool
		if err := repository.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.products WHERE creator_account_id=$1::uuid AND deleted_at IS NULL AND (id::text=$2 OR slug=$2))`, ownerID, strings.TrimSpace(productIdentifier)).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
	}
	return items, nil
}

func (repository *PostgresRepository) CreateOwnedFile(ctx context.Context, ownerID, productIdentifier, requestID string, input ProductFileInput) (ProductFileMutationResult, error) {
	input.Locale = normalizeLocale(input.Locale)
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	requestPayload := struct {
		Product      string `json:"product"`
		Locale       string `json:"locale"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		FileKind     string `json:"file_kind"`
		OnlineViewer bool   `json:"online_viewer"`
		Status       string `json:"status"`
		OriginalName string `json:"original_name"`
		MIMEType     string `json:"mime_type"`
		Checksum     string `json:"checksum"`
		SizeBytes    int64  `json:"size_bytes"`
	}{strings.TrimSpace(productIdentifier), input.Locale, input.Title, input.Description, input.FileKind, input.OnlineViewer, input.Status, input.OriginalName, input.MIMEType, input.Checksum, input.SizeBytes}
	return repository.mutateProductFile(ctx, "store.product-file.create", requestID, ownerID, requestPayload, func(tx pgx.Tx) (ProductFile, error) {
		var productID, productType string
		if err := tx.QueryRow(ctx, `SELECT id::text,product_type FROM commerce.products WHERE creator_account_id=$1::uuid AND deleted_at IS NULL AND (id::text=$2 OR slug=$2) FOR UPDATE`, ownerID, strings.TrimSpace(productIdentifier)).Scan(&productID, &productType); errors.Is(err, pgx.ErrNoRows) {
			return ProductFile{}, ErrNotFound
		} else if err != nil {
			return ProductFile{}, err
		}
		if productType != "virtual" {
			return ProductFile{}, ErrFileInvalid
		}
		var fileID string
		err := tx.QueryRow(ctx, `
INSERT INTO commerce.product_files(
 product_id,creator_account_id,display_order,file_kind,storage_disk,storage_path,original_name,mime_type,
 extension,checksum_sha256,size_bytes,online_viewer,scan_status,status,created_at,updated_at
) VALUES($1::uuid,$2::uuid,COALESCE((SELECT max(display_order)+1 FROM commerce.product_files WHERE product_id=$1::uuid AND deleted_at IS NULL),0),$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
RETURNING id::text`, productID, ownerID, input.FileKind, input.StorageDisk, input.StoragePath, input.OriginalName,
			input.MIMEType, input.Extension, input.Checksum, input.SizeBytes, input.OnlineViewer, input.ScanStatus, input.Status).Scan(&fileID)
		if err != nil {
			return ProductFile{}, mapProductFileWriteError(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_file_translations(product_file_id,locale,title,description) VALUES($1::uuid,$2,$3,NULLIF($4,''))`, fileID, input.Locale, input.Title, input.Description); err != nil {
			return ProductFile{}, err
		}
		if err := resetProductEditorialState(ctx, tx, productID); err != nil {
			return ProductFile{}, err
		}
		if err := recordProductFileMutation(ctx, tx, ownerID, productID, fileID, "StoreProductFileCreated", "store.product-file.created", map[string]any{"file_kind": input.FileKind, "size_bytes": input.SizeBytes}); err != nil {
			return ProductFile{}, err
		}
		return loadProductFile(ctx, tx, fileID, input.Locale)
	})
}

func (repository *PostgresRepository) UpdateOwnedFile(ctx context.Context, ownerID, productIdentifier, fileID, requestID string, input ProductFileMetadataInput) (ProductFileMutationResult, error) {
	input.Locale, input.Title, input.Description = normalizeLocale(input.Locale), strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	payload := struct {
		Product string                   `json:"product"`
		File    string                   `json:"file"`
		Input   ProductFileMetadataInput `json:"input"`
	}{strings.TrimSpace(productIdentifier), strings.TrimSpace(fileID), input}
	return repository.mutateProductFile(ctx, "store.product-file.update", requestID, ownerID, payload, func(tx pgx.Tx) (ProductFile, error) {
		var productID string
		err := tx.QueryRow(ctx, `SELECT product.id::text FROM commerce.products product JOIN commerce.product_files file ON file.product_id=product.id WHERE product.creator_account_id=$1::uuid AND product.deleted_at IS NULL AND file.deleted_at IS NULL AND (product.id::text=$2 OR product.slug=$2) AND file.id=$3::uuid FOR UPDATE OF product,file`, ownerID, strings.TrimSpace(productIdentifier), fileID).Scan(&productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductFile{}, ErrFileNotFound
		}
		if err != nil {
			return ProductFile{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.product_files SET display_order=$2,file_kind=$3,online_viewer=$4,status=$5,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, fileID, input.DisplayOrder, input.FileKind, input.OnlineViewer, input.Status); err != nil {
			return ProductFile{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_file_translations(product_file_id,locale,title,description) VALUES($1::uuid,$2,$3,NULLIF($4,'')) ON CONFLICT(product_file_id,locale) DO UPDATE SET title=EXCLUDED.title,description=EXCLUDED.description`, fileID, input.Locale, input.Title, input.Description); err != nil {
			return ProductFile{}, err
		}
		if err := resetProductEditorialState(ctx, tx, productID); err != nil {
			return ProductFile{}, err
		}
		if err := recordProductFileMutation(ctx, tx, ownerID, productID, fileID, "StoreProductFileUpdated", "store.product-file.updated", map[string]any{"file_kind": input.FileKind, "status": input.Status}); err != nil {
			return ProductFile{}, err
		}
		return loadProductFile(ctx, tx, fileID, input.Locale)
	})
}

func (repository *PostgresRepository) DeleteOwnedFile(ctx context.Context, ownerID, productIdentifier, fileID, requestID string) (ProductFileMutationResult, error) {
	payload := map[string]string{"product": strings.TrimSpace(productIdentifier), "file": strings.TrimSpace(fileID)}
	return repository.mutateProductFile(ctx, "store.product-file.delete", requestID, ownerID, payload, func(tx pgx.Tx) (ProductFile, error) {
		var productID string
		file, err := scanProductFile(tx.QueryRow(ctx, productFileSelectSQL()+` WHERE product.creator_account_id=$2::uuid AND product.deleted_at IS NULL AND file.deleted_at IS NULL AND (product.id::text=$3 OR product.slug=$3) AND file.id=$4::uuid FOR UPDATE OF product,file`, "fr", ownerID, strings.TrimSpace(productIdentifier), fileID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductFile{}, ErrFileNotFound
		}
		if err != nil {
			return ProductFile{}, err
		}
		productID = file.ProductID
		if _, err := tx.Exec(ctx, `UPDATE commerce.product_files SET deleted_at=CURRENT_TIMESTAMP,status='inactive',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, fileID); err != nil {
			return ProductFile{}, err
		}
		if err := resetProductEditorialState(ctx, tx, productID); err != nil {
			return ProductFile{}, err
		}
		if err := recordProductFileMutation(ctx, tx, ownerID, productID, fileID, "StoreProductFileRemoved", "store.product-file.removed", map[string]any{"file_kind": file.FileKind}); err != nil {
			return ProductFile{}, err
		}
		return file, nil
	})
}

func (repository *PostgresRepository) GetAuthorizedFile(ctx context.Context, accountID, productIdentifier, fileID string) (ProductFileDownload, error) {
	var result ProductFileDownload
	var entitlementID string
	err := repository.pool.QueryRow(ctx, authorizedProductFileSelectSQL()+`
LEFT JOIN LATERAL (
 SELECT entitlement.id::text FROM commerce.product_entitlements entitlement
 WHERE entitlement.product_id=product.id AND entitlement.account_id=$2::uuid AND entitlement.status='active'
   AND (entitlement.expires_at IS NULL OR entitlement.expires_at>CURRENT_TIMESTAMP)
 ORDER BY entitlement.granted_at DESC,entitlement.id DESC LIMIT 1
) entitlement ON true
WHERE file.id=$4::uuid AND file.deleted_at IS NULL AND file.status='active' AND file.scan_status='ready'
  AND product.deleted_at IS NULL AND (product.id::text=$3 OR product.slug=$3)
  AND (product.creator_account_id=$2::uuid OR entitlement.id IS NOT NULL)`, "fr", accountID, strings.TrimSpace(productIdentifier), fileID).Scan(
		&result.PublicID, &result.ProductID, &result.Title, &result.Description, &result.FileKind,
		&result.OriginalName, &result.MIMEType, &result.SizeBytes, &result.OnlineViewer,
		&result.ScanStatus, &result.Status, &result.DisplayOrder, &result.CreatedAt, &result.UpdatedAt,
		&result.StorageDisk, &result.StoragePath, &result.Extension, &result.Checksum, &entitlementID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProductFileDownload{}, ErrFileNotFound
	}
	if err != nil {
		return ProductFileDownload{}, err
	}
	result.EntitlementID = entitlementID
	return result, nil
}

func (repository *PostgresRepository) RecordDownload(ctx context.Context, accountID string, download ProductFileDownload) error {
	_, err := repository.pool.Exec(ctx, `INSERT INTO commerce.product_download_events(product_file_id,product_id,account_id,entitlement_id) VALUES($1::uuid,$2::uuid,$3::uuid,NULLIF($4,'')::uuid)`, download.PublicID, download.ProductID, accountID, download.EntitlementID)
	return err
}

func (repository *PostgresRepository) mutateProductFile(ctx context.Context, scope, requestID, actorID string, payload any, mutation func(pgx.Tx) (ProductFile, error)) (ProductFileMutationResult, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ProductFileMutationResult{}, err
	}
	digest := sha256.Sum256(encoded)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ProductFileMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text||':'||$2::text,0))`, scope, requestID); err != nil {
		return ProductFileMutationResult{}, err
	}
	var storedHash, owner string
	var body []byte
	var completed *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2`, scope, requestID).Scan(&storedHash, &owner, &body, &completed)
	if err == nil {
		if storedHash != hex.EncodeToString(digest[:]) || owner != actorID || completed == nil || len(body) == 0 {
			return ProductFileMutationResult{}, ErrIdempotencyConflict
		}
		var replay ProductFileMutationResult
		if err := json.Unmarshal(body, &replay); err != nil {
			return ProductFileMutationResult{}, err
		}
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return ProductFileMutationResult{}, err
		}
		return replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ProductFileMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours')`, scope, requestID, hex.EncodeToString(digest[:]), actorID); err != nil {
		return ProductFileMutationResult{}, err
	}
	file, err := mutation(tx)
	if err != nil {
		return ProductFileMutationResult{}, err
	}
	result := ProductFileMutationResult{File: file}
	response, err := json.Marshal(result)
	if err != nil {
		return ProductFileMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, requestID, response); err != nil {
		return ProductFileMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProductFileMutationResult{}, err
	}
	return result, nil
}

func productFileSelectSQL() string {
	return "SELECT " + productFileColumnsSQL() + productFileFromSQL()
}

func authorizedProductFileSelectSQL() string {
	return "SELECT " + productFileColumnsSQL() + ",COALESCE(entitlement.id::text,'')" + productFileFromSQL()
}

func productFileColumnsSQL() string {
	return `file.id::text,file.product_id::text,COALESCE(translation.title,file.original_name),COALESCE(translation.description,''),
       file.file_kind,file.original_name,file.mime_type,file.size_bytes,file.online_viewer,file.scan_status,file.status,
	   file.display_order,file.created_at,file.updated_at,file.storage_disk,file.storage_path,file.extension,COALESCE(file.checksum_sha256,'')`
}

func productFileFromSQL() string {
	return `
FROM commerce.product_files file
JOIN commerce.products product ON product.id=file.product_id
LEFT JOIN LATERAL (
 SELECT value.title,value.description FROM commerce.product_file_translations value
 WHERE value.product_file_id=file.id
 ORDER BY CASE WHEN value.locale=$1 THEN 0 WHEN value.locale=split_part($1,'-',1) THEN 1 WHEN value.locale='fr' THEN 2 WHEN value.locale='en' THEN 3 ELSE 4 END,value.locale LIMIT 1
) translation ON true`
}

func scanProductFile(row rowScanner) (ProductFile, error) {
	var file ProductFile
	err := row.Scan(&file.PublicID, &file.ProductID, &file.Title, &file.Description, &file.FileKind,
		&file.OriginalName, &file.MIMEType, &file.SizeBytes, &file.OnlineViewer, &file.ScanStatus,
		&file.Status, &file.DisplayOrder, &file.CreatedAt, &file.UpdatedAt, &file.StorageDisk,
		&file.StoragePath, &file.Extension, &file.Checksum)
	return file, err
}

func loadProductFile(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, fileID, locale string) (ProductFile, error) {
	file, err := scanProductFile(queryer.QueryRow(ctx, productFileSelectSQL()+` WHERE file.id=$2::uuid`, normalizeLocale(locale), fileID))
	if err == nil {
		file.DownloadPath = "/api/v3/products/" + file.ProductID + "/files/" + file.PublicID + "/download"
	}
	return file, err
}

func resetProductEditorialState(ctx context.Context, tx pgx.Tx, productID string) error {
	_, err := tx.Exec(ctx, `UPDATE commerce.products SET status='draft',submitted_at=NULL,published_at=NULL,moderated_by=NULL,moderation_note=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, productID)
	return err
}

func recordProductFileMutation(ctx context.Context, tx pgx.Tx, actorID, productID, fileID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_product',$1::text,$2::text,jsonb_build_object('product_public_id',$1::text,'file_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, productID, eventType, fileID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2::text,'store_product_file',$3::text,$4::jsonb)`, actorID, action, fileID, encoded)
	return err
}

func mapProductFileWriteError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" && strings.Contains(postgresError.ConstraintName, "checksum") {
		return ErrFileConflict
	}
	return err
}
