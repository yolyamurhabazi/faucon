package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type taxResolution struct {
	RuleID, Country, Name string
	RateBasisPoints       int
}

func taxOrderLocation(input CheckoutInput) (country, source string, err error) {
	country = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	if input.ShippingAddress != nil {
		shippingCountry := strings.ToUpper(strings.TrimSpace(input.ShippingAddress.CountryCode))
		if country == "" {
			country = shippingCountry
		}
		if shippingCountry == "" || country != shippingCountry {
			return "", "", ErrTaxLocation
		}
		return country, "shipping_address", nil
	}
	if country != "" {
		return country, "customer_declared", nil
	}
	return "", "", nil
}

func resolveTaxRule(ctx context.Context, tx pgx.Tx, country, class string, fallbackRate int) (taxResolution, error) {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country != "" {
		var result taxResolution
		err := tx.QueryRow(ctx, `SELECT id::text,country_code,name,rate_basis_points FROM commerce.tax_rules
WHERE country_code=$1 AND tax_class=$2 AND status='active' AND valid_from<=CURRENT_TIMESTAMP
  AND (valid_until IS NULL OR valid_until>CURRENT_TIMESTAMP)
ORDER BY valid_from DESC,id DESC LIMIT 1`, country, class).Scan(&result.RuleID, &result.Country, &result.Name, &result.RateBasisPoints)
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return taxResolution{}, err
		}
	}
	if fallbackRate > 0 {
		return taxResolution{Country: country, Name: "Taxe catalogue", RateBasisPoints: fallbackRate}, nil
	}
	return taxResolution{Country: country}, nil
}

func taxAmount(base int64, rate int) int64 {
	if base <= 0 || rate <= 0 {
		return 0
	}
	return (base*int64(rate) + 5000) / 10000
}

func taxClassForItem(kind, productType string) string {
	if kind == "product" {
		if productType == "physical" {
			return "physical_product"
		}
		return "digital_product"
	}
	return kind
}

func (repository *PostgresRepository) ListTaxRules(ctx context.Context, query TaxRuleQuery) (TaxRulePage, error) {
	query.CountryCode = strings.ToUpper(strings.TrimSpace(query.CountryCode))
	query.TaxClass, query.Status = strings.TrimSpace(query.TaxClass), strings.TrimSpace(query.Status)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 20
	}
	where := ` WHERE ($1='' OR country_code=$1) AND ($2='' OR tax_class=$2) AND ($3='' OR status=$3)`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.tax_rules`+where, query.CountryCode, query.TaxClass, query.Status).Scan(&total); err != nil {
		return TaxRulePage{}, err
	}
	rows, err := repository.pool.Query(ctx, `SELECT id::text,country_code,tax_class,name,rate_basis_points,status,valid_from,valid_until,created_at FROM commerce.tax_rules`+where+` ORDER BY valid_from DESC,id DESC LIMIT $4 OFFSET $5`, query.CountryCode, query.TaxClass, query.Status, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return TaxRulePage{}, err
	}
	defer rows.Close()
	items := []TaxRule{}
	for rows.Next() {
		item, err := scanTaxRule(rows)
		if err != nil {
			return TaxRulePage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return TaxRulePage{}, err
	}
	pages := 0
	if total > 0 {
		pages = (total + query.PerPage - 1) / query.PerPage
	}
	return TaxRulePage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) CreateTaxRule(ctx context.Context, actorID, requestID string, input TaxRuleInput) (TaxRule, error) {
	result, err := offlineMutation(ctx, repository.pool, "commerce.tax-rule.create", actorID, requestID, input, func(tx pgx.Tx) (TaxRule, error) {
		id := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.tax_rules(id,country_code,tax_class,name,rate_basis_points,status,valid_from,valid_until,created_by) VALUES($1::uuid,$2,$3,$4,$5,$6,$7::timestamptz,NULLIF($8,'')::timestamptz,$9::uuid)`, id, input.CountryCode, input.TaxClass, input.Name, input.RateBasisPoints, input.Status, input.ValidFrom, input.ValidUntil, actorID); err != nil {
			return TaxRule{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "commerce_tax_rule", id, "commerce.tax.rule.created", "CommerceTaxRuleCreated", map[string]any{"country_code": input.CountryCode, "tax_class": input.TaxClass, "rate_basis_points": input.RateBasisPoints, "status": input.Status}); err != nil {
			return TaxRule{}, err
		}
		return loadTaxRule(ctx, tx, id)
	})
	if taxRuleConflict(err) {
		return TaxRule{}, ErrTaxRuleConflict
	}
	return result, err
}

func (repository *PostgresRepository) UpdateTaxRule(ctx context.Context, actorID, id, requestID string, input TaxRuleInput) (TaxRule, error) {
	result, err := offlineMutation(ctx, repository.pool, "commerce.tax-rule.update", actorID, requestID, input, func(tx pgx.Tx) (TaxRule, error) {
		command, err := tx.Exec(ctx, `UPDATE commerce.tax_rules SET country_code=$2,tax_class=$3,name=$4,rate_basis_points=$5,status=$6,valid_from=$7::timestamptz,valid_until=NULLIF($8,'')::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, input.CountryCode, input.TaxClass, input.Name, input.RateBasisPoints, input.Status, input.ValidFrom, input.ValidUntil)
		if err != nil {
			return TaxRule{}, err
		}
		if command.RowsAffected() != 1 {
			return TaxRule{}, ErrNotFound
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "commerce_tax_rule", id, "commerce.tax.rule.updated", "CommerceTaxRuleUpdated", map[string]any{"country_code": input.CountryCode, "tax_class": input.TaxClass, "rate_basis_points": input.RateBasisPoints, "status": input.Status}); err != nil {
			return TaxRule{}, err
		}
		return loadTaxRule(ctx, tx, id)
	})
	if taxRuleConflict(err) {
		return TaxRule{}, ErrTaxRuleConflict
	}
	return result, err
}

func taxRuleConflict(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505" && databaseError.ConstraintName == "commerce_tax_rules_active_period_unique"
}

type taxRuleScanner interface{ Scan(...any) error }

func loadTaxRule(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id string) (TaxRule, error) {
	item, err := scanTaxRule(queryer.QueryRow(ctx, `SELECT id::text,country_code,tax_class,name,rate_basis_points,status,valid_from,valid_until,created_at FROM commerce.tax_rules WHERE id=$1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return TaxRule{}, ErrNotFound
	}
	return item, err
}

func scanTaxRule(row taxRuleScanner) (TaxRule, error) {
	var item TaxRule
	var from, created time.Time
	var until *time.Time
	if err := row.Scan(&item.PublicID, &item.CountryCode, &item.TaxClass, &item.Name, &item.RateBasisPoints, &item.Status, &from, &until, &created); err != nil {
		return TaxRule{}, err
	}
	item.ValidFrom, item.CreatedAt = from.UTC().Format(time.RFC3339Nano), created.UTC().Format(time.RFC3339Nano)
	if until != nil {
		item.ValidUntil = until.UTC().Format(time.RFC3339Nano)
	}
	return item, nil
}

func issueTaxReceipt(ctx context.Context, tx pgx.Tx, orderID string) (string, error) {
	var existing string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.tax_documents WHERE order_id=$1::uuid AND document_type='receipt'`, orderID).Scan(&existing); err == nil {
		return existing, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var buyerID, buyerName, buyerEmail, reference, currency, country, status string
	var subtotal, discount, tax, shipping, total int64
	var issuedAt time.Time
	if err := tx.QueryRow(ctx, `SELECT value.account_id::text,account.display_name,COALESCE(account.email::text,''),value.reference,value.status,value.currency,value.subtotal_minor,value.discount_minor,value.tax_minor,value.shipping_minor,value.total_minor,COALESCE(value.tax_country,''),COALESCE(value.paid_at,CURRENT_TIMESTAMP) FROM commerce.orders value JOIN identity.accounts account ON account.id=value.account_id WHERE value.id=$1::uuid FOR UPDATE OF value`, orderID).Scan(&buyerID, &buyerName, &buyerEmail, &reference, &status, &currency, &subtotal, &discount, &tax, &shipping, &total, &country, &issuedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if status != "paid" || total <= 0 {
		return "", ErrTaxDocumentState
	}
	issuer := map[string]string{"legal_name": "LMS", "document_notice": "Reçu de transaction — validation fiscale locale à confirmer"}
	buyer := map[string]string{"public_id": buyerID, "display_name": buyerName}
	if buyerEmail != "" {
		buyer["email"] = buyerEmail
	}
	issuerJSON, _ := json.Marshal(issuer)
	buyerJSON, _ := json.Marshal(buyer)
	sequence, number, err := nextTaxDocumentNumber(ctx, tx, "receipt", issuedAt)
	if err != nil {
		return "", err
	}
	digestInput, _ := json.Marshal([]any{number, "receipt", orderID, buyerID, currency, subtotal, discount, tax, shipping, total, country, issuer, buyer, sequence})
	digest := sha256.Sum256(digestInput)
	documentID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.tax_documents(id,document_number,document_type,order_id,buyer_account_id,currency,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor,tax_country,issuer_snapshot,buyer_snapshot,content_sha256,issued_at) VALUES($1::uuid,$2,'receipt',$3::uuid,$4::uuid,$5,$6,$7,$8,$9,$10,NULLIF($11,'')::char(2),$12::jsonb,$13::jsonb,$14,$15)`, documentID, number, orderID, buyerID, currency, subtotal, discount, tax, shipping, total, country, issuerJSON, buyerJSON, hex.EncodeToString(digest[:]), issuedAt); err != nil {
		return "", err
	}
	if err := copyTaxDocumentLines(ctx, tx, documentID, orderID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_tax_document',$1,'CommerceTaxReceiptIssued',jsonb_build_object('document_public_id',$1::text,'order_public_id',$2::text,'document_number',$3::text),'{"contains_private_data":false}'::jsonb)`, documentID, orderID, number); err != nil {
		return "", err
	}
	return documentID, nil
}

func issueTaxCreditNote(ctx context.Context, tx pgx.Tx, orderID, refundID string, issuedAt time.Time) (string, error) {
	var existing string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.tax_documents WHERE refund_id=$1::uuid AND document_type='credit_note'`, refundID).Scan(&existing); err == nil {
		return existing, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var originalID, buyerID, currency, country string
	var subtotal, discount, tax, shipping, total int64
	var issuerJSON, buyerJSON []byte
	if err := tx.QueryRow(ctx, `SELECT id::text,buyer_account_id::text,currency,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor,COALESCE(tax_country,''),issuer_snapshot,buyer_snapshot FROM commerce.tax_documents WHERE order_id=$1::uuid AND document_type='receipt'`, orderID).Scan(&originalID, &buyerID, &currency, &subtotal, &discount, &tax, &shipping, &total, &country, &issuerJSON, &buyerJSON); err != nil {
		return "", err
	}
	_, number, err := nextTaxDocumentNumber(ctx, tx, "credit_note", issuedAt)
	if err != nil {
		return "", err
	}
	digestInput, _ := json.Marshal([]any{number, "credit_note", orderID, refundID, originalID, buyerID, currency, subtotal, discount, tax, shipping, total, country})
	digest := sha256.Sum256(digestInput)
	documentID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.tax_documents(id,document_number,document_type,order_id,refund_id,original_document_id,buyer_account_id,currency,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor,tax_country,issuer_snapshot,buyer_snapshot,content_sha256,issued_at) VALUES($1::uuid,$2,'credit_note',$3::uuid,$4::uuid,$5::uuid,$6::uuid,$7,$8,$9,$10,$11,$12,NULLIF($13,'')::char(2),$14::jsonb,$15::jsonb,$16,$17)`, documentID, number, orderID, refundID, originalID, buyerID, currency, subtotal, discount, tax, shipping, total, country, issuerJSON, buyerJSON, hex.EncodeToString(digest[:]), issuedAt.UTC()); err != nil {
		return "", err
	}
	if err := copyTaxDocumentLines(ctx, tx, documentID, orderID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_tax_document',$1,'CommerceTaxCreditNoteIssued',jsonb_build_object('document_public_id',$1::text,'order_public_id',$2::text,'refund_public_id',$3::text,'document_number',$4::text),'{"contains_private_data":false}'::jsonb)`, documentID, orderID, refundID, number); err != nil {
		return "", err
	}
	return documentID, nil
}

func nextTaxDocumentNumber(ctx context.Context, tx pgx.Tx, kind string, at time.Time) (int64, string, error) {
	year := at.UTC().Year()
	var sequence int64
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.tax_document_counters(document_year,last_sequence) VALUES($1,1) ON CONFLICT(document_year) DO UPDATE SET last_sequence=commerce.tax_document_counters.last_sequence+1,updated_at=CURRENT_TIMESTAMP RETURNING last_sequence`, year).Scan(&sequence); err != nil {
		return 0, "", err
	}
	prefix := "RCT"
	if kind == "credit_note" {
		prefix = "CRN"
	}
	return sequence, fmt.Sprintf("%s-%04d-%08d", prefix, year, sequence), nil
}

func copyTaxDocumentLines(ctx context.Context, tx pgx.Tx, documentID, orderID string) error {
	result, err := tx.Exec(ctx, `INSERT INTO commerce.tax_document_lines(document_id,order_item_id,sequence,description,quantity,subtotal_minor,discount_minor,tax_base_minor,tax_minor,shipping_minor,total_minor,tax_name,tax_rate_basis_points)
SELECT $1::uuid,item.id,row_number() OVER(ORDER BY item.id)::smallint,item.title_snapshot,item.quantity,item.subtotal_minor,item.discount_minor,item.tax_base_minor,item.tax_minor,item.shipping_minor,item.total_minor,item.tax_name_snapshot,item.tax_rate_basis_points_snapshot
FROM commerce.order_items item WHERE item.order_id=$2::uuid ORDER BY item.id`, documentID, orderID)
	if err != nil {
		return err
	}
	if result.RowsAffected() < 1 {
		return ErrTaxDocumentState
	}
	return nil
}

func (repository *PostgresRepository) GetTaxDocuments(ctx context.Context, accountID, identifier string) ([]TaxDocument, error) {
	rows, err := repository.pool.Query(ctx, `SELECT document.id::text,document.document_number,document.document_type,document.order_id::text,order_value.reference,document.status,document.currency,document.subtotal_minor,document.discount_minor,document.tax_minor,document.shipping_minor,document.total_minor,COALESCE(document.tax_country,''),document.issuer_snapshot,document.buyer_snapshot,document.content_sha256,document.issued_at
FROM commerce.tax_documents document JOIN commerce.orders order_value ON order_value.id=document.order_id
WHERE document.buyer_account_id=$1::uuid AND (order_value.id::text=$2 OR order_value.reference=$2)
ORDER BY document.issued_at,document.id`, accountID, identifier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []TaxDocument{}
	for rows.Next() {
		var item TaxDocument
		var issuerJSON, buyerJSON []byte
		var issued time.Time
		if err := rows.Scan(&item.PublicID, &item.DocumentNumber, &item.DocumentType, &item.OrderID, &item.OrderReference, &item.Status, &item.Currency, &item.SubtotalMinor, &item.DiscountMinor, &item.TaxMinor, &item.ShippingMinor, &item.TotalMinor, &item.TaxCountry, &issuerJSON, &buyerJSON, &item.ContentSHA256, &issued); err != nil {
			return nil, err
		}
		item.IssuedAt = issued.UTC().Format(time.RFC3339Nano)
		item.Issuer, item.Buyer = map[string]string{}, map[string]string{}
		if err := json.Unmarshal(issuerJSON, &item.Issuer); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(buyerJSON, &item.Buyer); err != nil {
			return nil, err
		}
		lineRows, err := repository.pool.Query(ctx, `SELECT id::text,description,quantity,subtotal_minor,discount_minor,tax_base_minor,tax_minor,shipping_minor,total_minor,COALESCE(tax_name,''),tax_rate_basis_points FROM commerce.tax_document_lines WHERE document_id=$1::uuid ORDER BY sequence`, item.PublicID)
		if err != nil {
			return nil, err
		}
		item.Lines = []TaxDocumentLine{}
		for lineRows.Next() {
			var line TaxDocumentLine
			if err := lineRows.Scan(&line.PublicID, &line.Description, &line.Quantity, &line.SubtotalMinor, &line.DiscountMinor, &line.TaxBaseMinor, &line.TaxMinor, &line.ShippingMinor, &line.TotalMinor, &line.TaxName, &line.RateBasisPoints); err != nil {
				lineRows.Close()
				return nil, err
			}
			item.Lines = append(item.Lines, line)
		}
		if err := lineRows.Err(); err != nil {
			lineRows.Close()
			return nil, err
		}
		lineRows.Close()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, ErrNotFound
	}
	return items, nil
}

func (repository *PostgresRepository) GetTaxSummary(ctx context.Context, currency, start, end string) (TaxSummary, error) {
	var result TaxSummary
	var from, until time.Time
	err := repository.pool.QueryRow(ctx, `SELECT $1::text,$2::timestamptz,$3::timestamptz,
count(*) FILTER(WHERE document_type='receipt')::int,count(*) FILTER(WHERE document_type='credit_note')::int,
COALESCE(sum(CASE WHEN document_type='receipt' THEN subtotal_minor-discount_minor ELSE -(subtotal_minor-discount_minor) END),0)::bigint,
COALESCE(sum(CASE WHEN document_type='receipt' THEN tax_minor ELSE -tax_minor END),0)::bigint,
COALESCE(sum(CASE WHEN document_type='receipt' THEN total_minor ELSE -total_minor END),0)::bigint
FROM commerce.tax_documents WHERE currency=$1 AND issued_at>=$2::timestamptz AND issued_at<$3::timestamptz`, currency, start, end).Scan(&result.Currency, &from, &until, &result.ReceiptCount, &result.CreditCount, &result.NetSubtotalMinor, &result.NetTaxMinor, &result.NetTotalMinor)
	if err != nil {
		return TaxSummary{}, err
	}
	result.PeriodStart, result.PeriodEnd = from.UTC().Format(time.RFC3339Nano), until.UTC().Format(time.RFC3339Nano)
	return result, nil
}
