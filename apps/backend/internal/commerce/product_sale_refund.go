package commerce

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Le remboursement d'une ligne de commande boutique vit ici, dans le paquet
// qui tient le grand livre, et non dans l'administration de la boutique :
// l'autorité financière ne se délègue pas.
//
// La source exposait ce remboursement en **GET**
// (`/admin/store/orders/{id}/refund`), sans aucune garde contre le second
// appel : deux requêtes remboursaient deux fois, et un préchargement de lien
// pouvait rembourser tout seul. Elle ne vérifiait pas non plus que la vente
// n'était pas déjà remboursée.
//
// La réversion est exacte et partielle. La transaction de capture crédite,
// pour chaque ligne, le payable du vendeur de son net, la commission de la
// plateforme et la taxe à payer, et débite la trésorerie du total de la
// commande. Rembourser une ligne, c'est donc poster le miroir de sa seule
// contribution : créditer la trésorerie de son total, débiter le payable du
// vendeur de son net, la commission de sa part et la taxe de la sienne. Les
// deux côtés s'équilibrent par construction, puisque
// total = net + commission + taxe.

var (
	// ErrSaleAlreadyRefunded dit ce que la source ne disait pas.
	ErrSaleAlreadyRefunded = errors.New("sale has already been refunded")
	// ErrRefundExceedsOrder protège la réconciliation : la somme des
	// remboursements d'une commande ne dépasse jamais son total.
	ErrRefundExceedsOrder = errors.New("refund would exceed the order total")
)

// ProductSaleRefund est le reçu rendu à l'administration.
type ProductSaleRefund struct {
	RefundID              string    `json:"refund_id"`
	SaleID                string    `json:"sale_id"`
	OrderID               string    `json:"order_id"`
	FulfillmentID         string    `json:"fulfillment_id,omitempty"`
	ReversalTransactionID string    `json:"reversal_transaction_id"`
	Currency              string    `json:"currency"`
	AmountMinor           int64     `json:"amount_minor"`
	SellerNetMinor        int64     `json:"seller_net_minor"`
	CommissionMinor       int64     `json:"commission_minor"`
	TaxMinor              int64     `json:"tax_minor"`
	Restocked             bool      `json:"restocked"`
	RefundedAt            time.Time `json:"refunded_at"`
}

// ProductSaleRefundInput porte la décision de l'administrateur.
type ProductSaleRefundInput struct {
	Reason  string `json:"reason"`
	Restock bool   `json:"restock"`
}

// RefundProductSale rembourse une seule ligne de commande boutique, sous
// transaction sérialisable, verrou de ligne et clé d'idempotence.
func (repository *PostgresRepository) RefundProductSale(ctx context.Context, actorID, saleID, requestID string, input ProductSaleRefundInput) (ProductSaleRefund, error) {
	return offlineMutation(ctx, repository.pool, "commerce.store_order.refund", actorID, requestID, struct {
		SaleID string                 `json:"sale_id"`
		Input  ProductSaleRefundInput `json:"input"`
	}{SaleID: saleID, Input: input}, func(tx pgx.Tx) (ProductSaleRefund, error) {
		var sale struct {
			ID, OrderID, SellerID, BuyerID, Currency, Status, Kind string
			OrderItemID, ProductID                                 string
			AmountMinor, TaxMinor, CommissionMinor, TotalMinor     int64
			SellerNetMinor                                         int64
			CaptureTransactionID                                   string
			OrderStatus                                            string
			OrderTotalMinor                                        int64
		}
		err := tx.QueryRow(ctx, `
SELECT sale.id::text,sale.order_id::text,sale.seller_account_id::text,sale.buyer_account_id::text,sale.currency,sale.status,sale.item_kind,
       COALESCE(sale.order_item_id::text,''),COALESCE(sale.product_id::text,''),
       sale.amount_minor,sale.tax_minor,sale.commission_minor,sale.total_minor,sale.seller_net_minor,
       transaction_value.id::text,order_value.status,order_value.total_minor
FROM commerce.sales sale
JOIN commerce.orders order_value ON order_value.id=sale.order_id
JOIN commerce.ledger_transactions transaction_value
  ON transaction_value.source_type='commerce_order' AND transaction_value.source_id=sale.order_id AND transaction_value.event_type='payment_captured'
WHERE sale.id::text=$1
FOR UPDATE OF sale,order_value,transaction_value`, saleID).
			Scan(&sale.ID, &sale.OrderID, &sale.SellerID, &sale.BuyerID, &sale.Currency, &sale.Status, &sale.Kind,
				&sale.OrderItemID, &sale.ProductID,
				&sale.AmountMinor, &sale.TaxMinor, &sale.CommissionMinor, &sale.TotalMinor, &sale.SellerNetMinor,
				&sale.CaptureTransactionID, &sale.OrderStatus, &sale.OrderTotalMinor)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductSaleRefund{}, ErrNotFound
		}
		if err != nil {
			return ProductSaleRefund{}, err
		}
		if sale.Kind != "product" {
			return ProductSaleRefund{}, ErrPaymentState
		}
		// Ce que la source ne vérifiait pas.
		if sale.Status == "refunded" {
			return ProductSaleRefund{}, ErrSaleAlreadyRefunded
		}
		if sale.Status != "active" || sale.TotalMinor <= 0 {
			return ProductSaleRefund{}, ErrPaymentState
		}
		// Les trois parts doivent reconstituer le total, sans quoi la ligne
		// n'est pas réversible et rien ne doit être posté.
		if sale.SellerNetMinor+sale.CommissionMinor+sale.TaxMinor != sale.TotalMinor {
			return ProductSaleRefund{}, ErrPaymentState
		}

		// Réconciliation : la somme des remboursements reste bornée au total.
		var alreadyRefunded int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(amount_minor),0)::bigint FROM commerce.refunds WHERE order_id=$1::uuid AND status='completed'`, sale.OrderID).Scan(&alreadyRefunded); err != nil {
			return ProductSaleRefund{}, err
		}
		if alreadyRefunded+sale.TotalMinor > sale.OrderTotalMinor {
			return ProductSaleRefund{}, ErrRefundExceedsOrder
		}

		// L'identifiant du remboursement est la source de la transaction de
		// grand livre, comme pour tout remboursement de la plateforme.
		refundID := uuid.NewString()
		posting, err := postProductSaleReversal(ctx, tx, sale.CaptureTransactionID, refundID, sale.OrderID, sale.SellerID, sale.Currency,
			sale.TotalMinor, sale.SellerNetMinor, sale.CommissionMinor, sale.TaxMinor, actorID, requestID)
		if err != nil {
			return ProductSaleRefund{}, err
		}
		var attemptID *string
		if err := tx.QueryRow(ctx, `SELECT payment_attempt_id::text FROM commerce.sales WHERE id=$1::uuid`, sale.ID).Scan(&attemptID); err != nil {
			return ProductSaleRefund{}, err
		}
		var refundedAt time.Time
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.refunds(id,order_id,payment_attempt_id,original_transaction_id,reversal_transaction_id,created_by,method,external_reference,reason,amount_minor,currency,status,refunded_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,'store_order',$7,NULLIF(btrim($8),''),$9,$10,'completed',CURRENT_TIMESTAMP)
RETURNING refunded_at`,
			refundID, sale.OrderID, attemptID, sale.CaptureTransactionID, posting.TransactionID, actorID,
			"store-order-line:"+sale.ID, input.Reason, sale.TotalMinor, sale.Currency).Scan(&refundedAt); err != nil {
			return ProductSaleRefund{}, err
		}

		// La vente passe remboursée, et elle seule.
		result, err := tx.Exec(ctx, `UPDATE commerce.sales SET status='refunded',refunded_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='active'`, sale.ID)
		if err != nil {
			return ProductSaleRefund{}, err
		}
		if result.RowsAffected() != 1 {
			return ProductSaleRefund{}, ErrPaymentState
		}

		// La livraison de cette ligne est remboursée, et le stock rendu si
		// l'administrateur le demande.
		fulfillmentID, restocked, err := refundSingleFulfillment(ctx, tx, sale.OrderItemID, input.Restock)
		if err != nil {
			return ProductSaleRefund{}, err
		}

		// Un produit virtuel perd son droit d'accès, tracé comme ailleurs.
		if sale.OrderItemID != "" {
			if _, err := tx.Exec(ctx, `UPDATE commerce.product_entitlements SET status='revoked',revoked_at=CURRENT_TIMESTAMP,revoked_by=$2::uuid,updated_at=CURRENT_TIMESTAMP
WHERE order_item_id=$1::uuid AND account_id=$3::uuid AND status='active'`, sale.OrderItemID, actorID, sale.BuyerID); err != nil {
				return ProductSaleRefund{}, err
			}
		}

		// Une commande dont toutes les lignes sont remboursées est remboursée.
		if _, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='refunded',refunded_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND status='paid'
  AND NOT EXISTS(SELECT 1 FROM commerce.sales WHERE order_id=$1::uuid AND status<>'refunded')`, sale.OrderID); err != nil {
			return ProductSaleRefund{}, err
		}

		// Note de crédit fiscale, comme pour tout remboursement. Le reçu doit
		// exister d'abord : une commande dont il n'a jamais été émis ne peut
		// pas recevoir d'avoir, et l'émettre est idempotent.
		if _, err := issueTaxReceipt(ctx, tx, sale.OrderID); err != nil {
			return ProductSaleRefund{}, err
		}
		if _, err := issueTaxCreditNote(ctx, tx, sale.OrderID, refundID, refundedAt); err != nil {
			return ProductSaleRefund{}, err
		}

		if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'commerce.store_order.refunded','store_order_refund',$2,jsonb_build_object('sale_public_id',$3::text,'amount_minor',$4::bigint,'restocked',$5::boolean),'{"contains_private_data":false}'::jsonb)`,
			actorID, refundID, sale.ID, sale.TotalMinor, restocked); err != nil {
			return ProductSaleRefund{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('store_order_refund',$1,'StoreOrderLineRefunded',jsonb_build_object('refund_public_id',$1::text,'sale_public_id',$2::text,'order_public_id',$3::text,'amount_minor',$4::bigint,'currency',$5::text),'{"contains_private_data":false}'::jsonb)`,
			refundID, sale.ID, sale.OrderID, sale.TotalMinor, sale.Currency); err != nil {
			return ProductSaleRefund{}, err
		}

		return ProductSaleRefund{
			RefundID: refundID, SaleID: sale.ID, OrderID: sale.OrderID, FulfillmentID: fulfillmentID,
			ReversalTransactionID: posting.TransactionID, Currency: sale.Currency, AmountMinor: sale.TotalMinor,
			SellerNetMinor: sale.SellerNetMinor, CommissionMinor: sale.CommissionMinor, TaxMinor: sale.TaxMinor,
			Restocked: restocked, RefundedAt: refundedAt,
		}, nil
	})
}

// postProductSaleReversal poste le miroir exact de la contribution d'une
// ligne à la transaction de capture. Ce n'est pas une réversion totale : la
// transaction de capture reste postée, et celle-ci la contre-balance
// partiellement, ligne par ligne.
func postProductSaleReversal(ctx context.Context, tx pgx.Tx, captureID, refundID, orderID, sellerID, currency string,
	totalMinor, sellerNetMinor, commissionMinor, taxMinor int64, actorID, idempotencyKey string) (ledgerPosting, error) {
	var provider, captureStatus string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(safe_metadata->>'provider','offline'),status FROM commerce.ledger_transactions WHERE id=$1::uuid`, captureID).Scan(&provider, &captureStatus); err != nil {
		return ledgerPosting{}, err
	}
	if captureStatus != "posted" {
		return ledgerPosting{}, ErrPaymentState
	}
	clearingPurpose := "provider_clearing"
	if provider == "offline" {
		clearingPurpose = "offline_clearing"
	}
	cashAccountID, err := ensureLedgerAccount(ctx, tx, "asset:"+provider+":clearing:"+currency, nil, "asset", clearingPurpose, currency)
	if err != nil {
		return ledgerPosting{}, err
	}

	// Une transaction par remboursement de ligne : la clé d'unicité du grand
	// livre porte sur (source_type, source_id, event_type), donc la source est
	// le remboursement lui-même, pas la commande.
	transactionID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,reversal_of,created_by,idempotency_key,safe_metadata)
VALUES($1::uuid,'commerce_refund',$2::uuid,'refund_completed',$3,'draft',$4::uuid,$5::uuid,$6::uuid,jsonb_build_object('order_public_id',$7::text,'method','store_order','provider',$8::text))`,
		transactionID, refundID, currency, captureID, actorID, idempotencyKey, orderID, provider); err != nil {
		return ledgerPosting{}, err
	}

	sequence := 1
	// La trésorerie rend le total de la ligne.
	if err := insertLedgerEntry(ctx, tx, transactionID, cashAccountID, sequence, "credit", totalMinor, "Store order line refund"); err != nil {
		return ledgerPosting{}, err
	}
	sequence++
	var debits int64
	if sellerNetMinor > 0 {
		payableID, err := ensureLedgerAccount(ctx, tx, "liability:seller-payable:"+sellerID+":"+currency, &sellerID, "liability", "seller_payable", currency)
		if err != nil {
			return ledgerPosting{}, err
		}
		if err := insertLedgerEntry(ctx, tx, transactionID, payableID, sequence, "debit", sellerNetMinor, "Seller payable reversed"); err != nil {
			return ledgerPosting{}, err
		}
		sequence++
		debits += sellerNetMinor
	}
	if commissionMinor > 0 {
		commissionAccountID, err := ensureLedgerAccount(ctx, tx, "revenue:platform:"+currency, nil, "revenue", "platform_revenue", currency)
		if err != nil {
			return ledgerPosting{}, err
		}
		if err := insertLedgerEntry(ctx, tx, transactionID, commissionAccountID, sequence, "debit", commissionMinor, "Marketplace commission reversed"); err != nil {
			return ledgerPosting{}, err
		}
		sequence++
		debits += commissionMinor
	}
	if taxMinor > 0 {
		taxAccountID, err := ensureLedgerAccount(ctx, tx, "liability:tax-payable:"+currency, nil, "liability", "tax_payable", currency)
		if err != nil {
			return ledgerPosting{}, err
		}
		if err := insertLedgerEntry(ctx, tx, transactionID, taxAccountID, sequence, "debit", taxMinor, "Tax payable reversed"); err != nil {
			return ledgerPosting{}, err
		}
		debits += taxMinor
	}
	// L'équilibre est la condition de la pose : sans lui, rien n'est posté.
	if debits != totalMinor {
		return ledgerPosting{}, ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='draft'`, transactionID); err != nil {
		return ledgerPosting{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('commerce_ledger_transaction',$1,'CommerceFinancialTransactionReversed',jsonb_build_object('transaction_public_id',$1::text,'reversal_of',$2::text,'source_public_id',$3::text,'currency',$4::text,'amount_minor',$5::bigint),'{"contains_private_data":false}'::jsonb)`,
		transactionID, captureID, orderID, currency, totalMinor); err != nil {
		return ledgerPosting{}, err
	}
	return ledgerPosting{TransactionID: transactionID, DebitMinor: debits, CreditMinor: totalMinor}, nil
}

// refundSingleFulfillment ne touche que la livraison de la ligne remboursée,
// et ne rend le stock que pour un produit physique dont le stock est compté.
func refundSingleFulfillment(ctx context.Context, tx pgx.Tx, orderItemID string, restock bool) (string, bool, error) {
	if orderItemID == "" {
		return "", false, nil
	}
	var fulfillmentID, kind, status, productID string
	var quantity int
	var alreadyRestocked bool
	err := tx.QueryRow(ctx, `SELECT id::text,fulfillment_kind,status,product_id::text,quantity,restocked
FROM commerce.order_fulfillments WHERE order_item_id=$1::uuid FOR UPDATE`, orderItemID).
		Scan(&fulfillmentID, &kind, &status, &productID, &quantity, &alreadyRestocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if status == "refunded" {
		return fulfillmentID, alreadyRestocked, nil
	}
	restocked := false
	if restock && kind == "physical" && !alreadyRestocked {
		// Le stock illimité ne se recompte pas.
		result, err := tx.Exec(ctx, `UPDATE commerce.products SET inventory=inventory+$2,sold_quantity=GREATEST(sold_quantity-$2,0),
inventory_updated_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND NOT unlimited_inventory AND inventory IS NOT NULL`, productID, quantity)
		if err != nil {
			return "", false, err
		}
		restocked = result.RowsAffected() == 1
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.order_fulfillments SET status='refunded',refunded_at=CURRENT_TIMESTAMP,
restocked=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, fulfillmentID, restocked || alreadyRestocked); err != nil {
		return "", false, err
	}
	return fulfillmentID, restocked, nil
}
