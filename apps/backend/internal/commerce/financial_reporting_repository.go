package commerce

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (repository *PostgresRepository) ListPurchases(ctx context.Context, query PurchaseQuery) (PurchasePage, error) {
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 12
	}
	query.Status = strings.TrimSpace(query.Status)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.sales WHERE buyer_account_id=$1::uuid AND ($2='' OR status=$2)`, query.AccountID, query.Status).Scan(&total); err != nil {
		return PurchasePage{}, fmt.Errorf("count purchases: %w", err)
	}
	rows, err := repository.pool.Query(ctx, `
SELECT sale.id::text,COALESCE(sale.order_id::text,''),COALESCE(order_value.reference,''),
       EXISTS(SELECT 1 FROM commerce.tax_documents document WHERE document.order_id=sale.order_id AND document.document_type='receipt'),
       sale.status,sale.currency,
       sale.amount_minor,sale.discount_minor,sale.tax_minor,sale.shipping_minor,sale.total_minor,seller.display_name,sale.item_kind,
       COALESCE(course.id::text,''),COALESCE(course.slug,''),COALESCE(course_translation.title,course.slug,''),
       COALESCE(product.id::text,''),COALESCE(product.slug,''),COALESCE(product_translation.title,product.slug,''),COALESCE(sale.product_type_snapshot,''),
	       COALESCE(bundle.id::text,''),COALESCE(bundle.slug,''),COALESCE(bundle_translation.title,bundle.slug,''),
	       COALESCE(event_ticket.id::text,''),COALESCE(event_ticket_translation.title,''),COALESCE(event.id::text,''),COALESCE(event.slug,''),COALESCE(event_translation.title,event.slug,''),
	       COALESCE(meeting_package.id::text,''),COALESCE(meeting_package_translation.title,meeting_package.id::text,''),
	       COALESCE(meeting_booking.id::text,''),CASE WHEN meeting_booking.id IS NULL THEN '' ELSE 'Rendez-vous avec '||meeting_instructor.display_name||' · '||to_char(meeting_booking.starts_at,'YYYY-MM-DD HH24:MI') END,
       COALESCE(fulfillment.status,''),sale.payment_method,sale.sold_at,sale.refunded_at
FROM commerce.sales sale
LEFT JOIN commerce.orders order_value ON order_value.id=sale.order_id
JOIN identity.accounts seller ON seller.id=sale.seller_account_id
LEFT JOIN learning.courses course ON course.id=sale.course_id
LEFT JOIN LATERAL (
  SELECT value.title FROM learning.course_translations value WHERE value.course_id=course.id
  ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) course_translation ON course.id IS NOT NULL
LEFT JOIN commerce.products product ON product.id=sale.product_id
LEFT JOIN LATERAL (
  SELECT value.title FROM commerce.product_translations value WHERE value.product_id=product.id
  ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) product_translation ON product.id IS NOT NULL
LEFT JOIN learning.bundles bundle ON bundle.id=sale.bundle_id
LEFT JOIN LATERAL (
  SELECT value.title FROM learning.bundle_translations value WHERE value.bundle_id=bundle.id
  ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) bundle_translation ON bundle.id IS NOT NULL
LEFT JOIN community.event_tickets event_ticket ON event_ticket.id=sale.event_ticket_id
LEFT JOIN community.events event ON event.id=event_ticket.event_id
LEFT JOIN LATERAL (
  SELECT value.title FROM community.event_ticket_translations value WHERE value.ticket_id=event_ticket.id
  ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) event_ticket_translation ON event_ticket.id IS NOT NULL
LEFT JOIN LATERAL (
  SELECT value.title FROM community.event_translations value WHERE value.event_id=event.id
  ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) event_translation ON event.id IS NOT NULL
LEFT JOIN learning.meeting_packages meeting_package ON meeting_package.id=sale.meeting_package_id
LEFT JOIN LATERAL (
  SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=meeting_package.id
  ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) meeting_package_translation ON meeting_package.id IS NOT NULL
	LEFT JOIN learning.meeting_bookings meeting_booking ON meeting_booking.id=sale.meeting_booking_id
	LEFT JOIN learning.instructor_meeting_times meeting_slot ON meeting_slot.id=meeting_booking.meeting_time_id
	LEFT JOIN learning.instructor_meetings instructor_meeting ON instructor_meeting.id=meeting_slot.meeting_id
	LEFT JOIN identity.accounts meeting_instructor ON meeting_instructor.id=instructor_meeting.creator_id
LEFT JOIN commerce.order_fulfillments fulfillment ON fulfillment.order_item_id=sale.order_item_id
WHERE sale.buyer_account_id=$1::uuid AND ($2='' OR sale.status=$2)
ORDER BY sale.sold_at DESC,sale.id DESC LIMIT $4 OFFSET $5`, query.AccountID, query.Status, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return PurchasePage{}, fmt.Errorf("list purchases: %w", err)
	}
	defer rows.Close()
	items := []Purchase{}
	for rows.Next() {
		var item Purchase
		var soldAt time.Time
		var refundedAt *time.Time
		if err := rows.Scan(&item.PublicID, &item.OrderID, &item.OrderReference, &item.TaxDocumentReady, &item.Status, &item.Currency, &item.AmountMinor, &item.DiscountMinor, &item.TaxMinor, &item.ShippingMinor, &item.TotalMinor, &item.SellerName, &item.ItemKind, &item.CourseID, &item.CourseSlug, &item.CourseTitle, &item.ProductID, &item.ProductSlug, &item.ProductTitle, &item.ProductType, &item.BundleID, &item.BundleSlug, &item.BundleTitle, &item.EventTicketID, &item.EventTicketTitle, &item.EventID, &item.EventSlug, &item.EventTitle, &item.MeetingPackageID, &item.MeetingPackageTitle, &item.MeetingBookingID, &item.MeetingBookingTitle, &item.FulfillmentStatus, &item.PaymentMethod, &soldAt, &refundedAt); err != nil {
			return PurchasePage{}, err
		}
		item.SoldAt = soldAt.UTC().Format(time.RFC3339Nano)
		if refundedAt != nil {
			item.RefundedAt = refundedAt.UTC().Format(time.RFC3339Nano)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return PurchasePage{}, err
	}
	pages := (total + query.PerPage - 1) / query.PerPage
	if pages < 1 {
		pages = 1
	}
	return PurchasePage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) ListFinancialTransactions(ctx context.Context, query FinancialTransactionQuery) (FinancialTransactionPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 20
	}
	query.Currency, query.EventType, query.Search = strings.ToUpper(strings.TrimSpace(query.Currency)), strings.TrimSpace(query.EventType), strings.TrimSpace(query.Search)
	baseJoin := ` FROM commerce.ledger_transactions transaction_value
LEFT JOIN commerce.orders order_value ON (transaction_value.source_type='commerce_order' AND order_value.id=transaction_value.source_id) OR transaction_value.safe_metadata->>'order_public_id'=order_value.id::text`
	filter := ` WHERE transaction_value.status='posted' AND transaction_value.event_type IN ('payment_captured','refund_completed','payout_completed')
  AND ($1='' OR transaction_value.currency=$1) AND ($2='' OR transaction_value.event_type=$2)
  AND ($3='' OR order_value.reference ILIKE '%'||$3||'%' OR transaction_value.id::text=$3 OR transaction_value.source_id::text=$3)`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(DISTINCT transaction_value.id)`+baseJoin+filter, query.Currency, query.EventType, query.Search).Scan(&total); err != nil {
		return FinancialTransactionPage{}, fmt.Errorf("count financial transactions: %w", err)
	}
	rows, err := repository.pool.Query(ctx, `SELECT transaction_value.id::text,transaction_value.source_type,transaction_value.source_id::text,
       COALESCE(order_value.reference,''),transaction_value.event_type,transaction_value.status,transaction_value.currency,
       COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::bigint,
       transaction_value.effective_at,transaction_value.posted_at,COALESCE(transaction_value.reversal_of::text,'')
`+baseJoin+`
LEFT JOIN commerce.ledger_entries entry ON entry.transaction_id=transaction_value.id
`+filter+`
GROUP BY transaction_value.id,order_value.reference
ORDER BY transaction_value.effective_at DESC,transaction_value.id DESC LIMIT $4 OFFSET $5`, query.Currency, query.EventType, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return FinancialTransactionPage{}, fmt.Errorf("list financial transactions: %w", err)
	}
	items := []FinancialTransaction{}
	ids := []string{}
	for rows.Next() {
		var item FinancialTransaction
		var effectiveAt time.Time
		var postedAt *time.Time
		if err := rows.Scan(&item.PublicID, &item.SourceType, &item.SourceID, &item.OrderReference, &item.EventType, &item.Status, &item.Currency, &item.AmountMinor, &effectiveAt, &postedAt, &item.ReversalOf); err != nil {
			rows.Close()
			return FinancialTransactionPage{}, err
		}
		item.EffectiveAt = effectiveAt.UTC().Format(time.RFC3339Nano)
		if postedAt != nil {
			item.PostedAt = postedAt.UTC().Format(time.RFC3339Nano)
		}
		item.Entries = []LedgerEntry{}
		ids = append(ids, item.PublicID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return FinancialTransactionPage{}, err
	}
	rows.Close()
	if len(ids) > 0 {
		entryRows, err := repository.pool.Query(ctx, `
SELECT entry.transaction_id::text,entry.id::text,account.purpose,COALESCE(owner.display_name,''),entry.side,entry.amount_minor,COALESCE(entry.memo,'')
FROM commerce.ledger_entries entry
JOIN commerce.ledger_accounts account ON account.id=entry.ledger_account_id
LEFT JOIN identity.accounts owner ON owner.id=account.owner_account_id
WHERE entry.transaction_id=ANY($1::uuid[]) ORDER BY entry.transaction_id,entry.sequence`, ids)
		if err != nil {
			return FinancialTransactionPage{}, err
		}
		byID := make(map[string][]LedgerEntry, len(ids))
		for entryRows.Next() {
			var transactionID string
			var entry LedgerEntry
			if err := entryRows.Scan(&transactionID, &entry.PublicID, &entry.Purpose, &entry.OwnerName, &entry.Side, &entry.AmountMinor, &entry.Memo); err != nil {
				entryRows.Close()
				return FinancialTransactionPage{}, err
			}
			byID[transactionID] = append(byID[transactionID], entry)
		}
		if err := entryRows.Err(); err != nil {
			entryRows.Close()
			return FinancialTransactionPage{}, err
		}
		entryRows.Close()
		for index := range items {
			items[index].Entries = byID[items[index].PublicID]
		}
	}
	pages := (total + query.PerPage - 1) / query.PerPage
	if pages < 1 {
		pages = 1
	}
	return FinancialTransactionPage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}
