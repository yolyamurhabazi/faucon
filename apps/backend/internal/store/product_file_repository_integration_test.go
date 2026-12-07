package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductFilesRequireOwnershipAndEntitlement(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var ownerID, buyerID, moderatorID string
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' ORDER BY legacy_id NULLS LAST,id LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := make([]string, 0, 3)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if len(ids) < 2 {
		t.Skip("two active accounts are required")
	}
	ownerID, buyerID = ids[0], ids[1]
	moderatorID = ownerID
	if len(ids) > 2 {
		moderatorID = ids[2]
	}

	repository := NewPostgresRepository(pool)
	suffix := uuid.NewString()
	created, err := repository.CreateOwned(ctx, ownerID, uuid.NewString(), ProductInput{
		Locale: "fr", Title: "Ressource privée " + suffix, Slug: "ressource-privee-" + suffix,
		Summary: "Livraison sécurisée", Type: "virtual", Currency: "USD", PriceMinor: 1900,
		UnlimitedInventory: true, OrderingEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	productID := created.Product.PublicID
	var fileID string
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_download_events WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_entitlements WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE (resource_type='store_product' AND resource_public_id=$1) OR (resource_type='store_product_file' AND resource_public_id=$2)`, productID, fileID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id=$1`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid,$3::uuid) AND scope LIKE 'store.product%'`, ownerID, buyerID, moderatorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
	})

	if _, err := repository.SubmitOwned(ctx, ownerID, productID, uuid.NewString()); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("virtual product without delivery file submitted: %v", err)
	}
	fileInput := ProductFileInput{
		Locale: "fr", Title: "Guide principal", Description: "PDF réservé aux titulaires.", FileKind: "pdf",
		OnlineViewer: true, Status: "active", OriginalName: "guide.pdf", StorageDisk: "private_local",
		StoragePath: "qa/guide.pdf", MIMEType: "application/pdf", Extension: "pdf",
		Checksum: strings.Repeat("a", 64), SizeBytes: 2048, ScanStatus: "ready",
	}
	createKey := uuid.NewString()
	fileResult, err := repository.CreateOwnedFile(ctx, ownerID, productID, createKey, fileInput)
	if err != nil {
		t.Fatal(err)
	}
	fileID = fileResult.File.PublicID
	replay, err := repository.CreateOwnedFile(ctx, ownerID, productID, createKey, fileInput)
	if err != nil || !replay.Reused || replay.File.PublicID != fileID {
		t.Fatalf("file replay=%#v err=%v", replay, err)
	}
	serialized, _ := json.Marshal(fileResult.File)
	if strings.Contains(string(serialized), "private_local") || strings.Contains(string(serialized), "qa/guide.pdf") || strings.Contains(string(serialized), fileInput.Checksum) {
		t.Fatalf("private storage metadata leaked: %s", serialized)
	}
	files, err := repository.ListOwnedFiles(ctx, ownerID, productID, "fr")
	if err != nil || len(files) != 1 || files[0].Title != fileInput.Title || files[0].DownloadPath == "" {
		t.Fatalf("owned files=%#v err=%v", files, err)
	}
	if _, err := repository.ListOwnedFiles(ctx, buyerID, productID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("buyer listed seller files: %v", err)
	}
	if _, err := repository.SubmitOwned(ctx, ownerID, productID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Moderate(ctx, moderatorID, productID, uuid.NewString(), ModerationInput{Decision: "approve"}); err != nil {
		t.Fatal(err)
	}
	public, err := repository.FindPublic(ctx, productID, "fr")
	if err != nil || public.FileCount != 1 {
		t.Fatalf("public file count=%#v err=%v", public, err)
	}
	ownerDownload, err := repository.GetAuthorizedFile(ctx, ownerID, productID, fileID)
	if err != nil || ownerDownload.StoragePath != fileInput.StoragePath || ownerDownload.EntitlementID != "" {
		t.Fatalf("owner download=%#v err=%v", ownerDownload, err)
	}
	if _, err := repository.GetAuthorizedFile(ctx, buyerID, productID, fileID); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("download without entitlement succeeded: %v", err)
	}
	var entitlementID string
	if err := pool.QueryRow(ctx, `INSERT INTO commerce.product_entitlements(product_id,account_id,source_kind,source_reference) VALUES($1::uuid,$2::uuid,'admin','qa') RETURNING id::text`, productID, buyerID).Scan(&entitlementID); err != nil {
		t.Fatal(err)
	}
	buyerDownload, err := repository.GetAuthorizedFile(ctx, buyerID, productID, fileID)
	if err != nil || buyerDownload.EntitlementID != entitlementID {
		t.Fatalf("entitled download=%#v err=%v", buyerDownload, err)
	}
	if err := repository.RecordDownload(ctx, buyerID, buyerDownload); err != nil {
		t.Fatal(err)
	}
	var downloads int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_download_events WHERE product_file_id=$1::uuid AND account_id=$2::uuid`, fileID, buyerID).Scan(&downloads); err != nil || downloads != 1 {
		t.Fatalf("download events=%d err=%v", downloads, err)
	}

	metadata := ProductFileMetadataInput{Locale: "fr", Title: "Guide actualisé", Description: "Version révisée", FileKind: "pdf", OnlineViewer: true, Status: "inactive", DisplayOrder: 2}
	updated, err := repository.UpdateOwnedFile(ctx, ownerID, productID, fileID, uuid.NewString(), metadata)
	if err != nil || updated.File.Status != "inactive" || updated.File.Title != metadata.Title {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	if _, err := repository.FindPublic(ctx, productID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edited product stayed public: %v", err)
	}
	if _, err := repository.SubmitOwned(ctx, ownerID, productID, uuid.NewString()); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("virtual product with inactive file submitted: %v", err)
	}
	metadata.Status = "active"
	if _, err := repository.UpdateOwnedFile(ctx, ownerID, productID, fileID, uuid.NewString(), metadata); err != nil {
		t.Fatal(err)
	}
	removed, err := repository.DeleteOwnedFile(ctx, ownerID, productID, fileID, uuid.NewString())
	if err != nil || removed.File.StoragePath != fileInput.StoragePath {
		t.Fatalf("removed=%#v err=%v", removed, err)
	}
	if _, err := repository.GetAuthorizedFile(ctx, ownerID, productID, fileID); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("removed file remains downloadable: %v", err)
	}
}
