-- +goose Up
-- Posted ledger rows remain immutable. This narrowly extends local proof cleanup
-- to event-ticket-only orders created by the event commerce runtime QA script.
CREATE OR REPLACE FUNCTION commerce.qa_ledger_cleanup_allowed(target_transaction uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT current_setting('lms.allow_ledger_maintenance',true)='true'
       AND (
            current_database() LIKE '%\_test' ESCAPE '\'
            OR EXISTS (
                SELECT 1
                FROM commerce.ledger_transactions transaction_value
                JOIN commerce.orders order_value ON (
                    (transaction_value.source_type='commerce_order' AND order_value.id=transaction_value.source_id)
                    OR transaction_value.safe_metadata->>'order_public_id'=order_value.id::text
                )
                JOIN identity.accounts buyer ON buyer.id=order_value.account_id
                WHERE transaction_value.id=target_transaction
                  AND (
                       (
                         buyer.email LIKE 'payment-learner-%@example.test'
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN learning.courses course ON course.id=item.course_id
                           WHERE item.order_id=order_value.id AND course.slug NOT LIKE 'qa-offline-payment-%'
                         )
                       )
                       OR
                       (
                         buyer.email LIKE 'product-buyer-%@example.test'
                         AND EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN commerce.products product ON product.id=item.product_id
                           WHERE item.order_id=order_value.id AND product.slug LIKE 'qa-%'
                         )
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           LEFT JOIN commerce.products product ON product.id=item.product_id
                           WHERE item.order_id=order_value.id
                             AND (item.product_id IS NULL OR product.slug NOT LIKE 'qa-%')
                         )
                       )
                       OR
                       (
                         buyer.email LIKE 'bundle-learner-%@example.test'
                         AND EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN learning.bundles bundle ON bundle.id=item.bundle_id
                           WHERE item.order_id=order_value.id AND bundle.slug LIKE 'qa-bundle-commerce-%'
                         )
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           LEFT JOIN learning.bundles bundle ON bundle.id=item.bundle_id
                           WHERE item.order_id=order_value.id
                             AND (item.item_kind<>'bundle' OR item.bundle_id IS NULL OR bundle.slug NOT LIKE 'qa-bundle-commerce-%')
                         )
                       )
                       OR
                       (
                         buyer.email LIKE 'event-buyer-%@example.test'
                         AND EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN community.event_tickets ticket ON ticket.id=item.event_ticket_id
                           JOIN community.events event_value ON event_value.id=ticket.event_id
                           WHERE item.order_id=order_value.id AND event_value.slug LIKE 'qa-event-commerce-%'
                         )
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           LEFT JOIN community.event_tickets ticket ON ticket.id=item.event_ticket_id
                           LEFT JOIN community.events event_value ON event_value.id=ticket.event_id
                           WHERE item.order_id=order_value.id
                             AND (item.item_kind<>'event_ticket' OR item.event_ticket_id IS NULL OR event_value.slug NOT LIKE 'qa-event-commerce-%')
                         )
                       )
                  )
            )
       )
$$;

REVOKE ALL ON FUNCTION commerce.qa_ledger_cleanup_allowed(uuid) FROM PUBLIC;

-- +goose Down
CREATE OR REPLACE FUNCTION commerce.qa_ledger_cleanup_allowed(target_transaction uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT current_setting('lms.allow_ledger_maintenance',true)='true'
       AND (
            current_database() LIKE '%\_test' ESCAPE '\'
            OR EXISTS (
                SELECT 1
                FROM commerce.ledger_transactions transaction_value
                JOIN commerce.orders order_value ON (
                    (transaction_value.source_type='commerce_order' AND order_value.id=transaction_value.source_id)
                    OR transaction_value.safe_metadata->>'order_public_id'=order_value.id::text
                )
                JOIN identity.accounts buyer ON buyer.id=order_value.account_id
                WHERE transaction_value.id=target_transaction
                  AND (
                       (
                         buyer.email LIKE 'payment-learner-%@example.test'
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN learning.courses course ON course.id=item.course_id
                           WHERE item.order_id=order_value.id AND course.slug NOT LIKE 'qa-offline-payment-%'
                         )
                       )
                       OR
                       (
                         buyer.email LIKE 'product-buyer-%@example.test'
                         AND EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN commerce.products product ON product.id=item.product_id
                           WHERE item.order_id=order_value.id AND product.slug LIKE 'qa-%'
                         )
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           LEFT JOIN commerce.products product ON product.id=item.product_id
                           WHERE item.order_id=order_value.id
                             AND (item.product_id IS NULL OR product.slug NOT LIKE 'qa-%')
                         )
                       )
                       OR
                       (
                         buyer.email LIKE 'bundle-learner-%@example.test'
                         AND EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           JOIN learning.bundles bundle ON bundle.id=item.bundle_id
                           WHERE item.order_id=order_value.id AND bundle.slug LIKE 'qa-bundle-commerce-%'
                         )
                         AND NOT EXISTS (
                           SELECT 1 FROM commerce.order_items item
                           LEFT JOIN learning.bundles bundle ON bundle.id=item.bundle_id
                           WHERE item.order_id=order_value.id
                             AND (item.item_kind<>'bundle' OR item.bundle_id IS NULL OR bundle.slug NOT LIKE 'qa-bundle-commerce-%')
                         )
                       )
                  )
            )
       )
$$;

REVOKE ALL ON FUNCTION commerce.qa_ledger_cleanup_allowed(uuid) FROM PUBLIC;
