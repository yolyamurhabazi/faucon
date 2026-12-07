-- +goose Up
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
                  AND buyer.email LIKE 'payment-learner-%@example.test'
                  AND NOT EXISTS (
                      SELECT 1 FROM commerce.order_items item
                      JOIN learning.courses course ON course.id=item.course_id
                      WHERE item.order_id=order_value.id AND course.slug NOT LIKE 'qa-offline-payment-%'
                  )
            )
       )
$$;

-- +goose Down
CREATE OR REPLACE FUNCTION commerce.qa_ledger_cleanup_allowed(target_transaction uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT current_setting('lms.allow_ledger_maintenance',true)='true'
       AND (
            current_database() LIKE '%\_test' ESCAPE '\'
            OR EXISTS (
                SELECT 1
                FROM commerce.ledger_transactions transaction_value
                JOIN commerce.orders order_value ON transaction_value.source_type='commerce_order' AND order_value.id=transaction_value.source_id
                JOIN identity.accounts buyer ON buyer.id=order_value.account_id
                WHERE transaction_value.id=target_transaction
                  AND buyer.email LIKE 'payment-learner-%@example.test'
                  AND NOT EXISTS (
                      SELECT 1 FROM commerce.order_items item
                      JOIN learning.courses course ON course.id=item.course_id
                      WHERE item.order_id=order_value.id AND course.slug NOT LIKE 'qa-offline-payment-%'
                  )
            )
       )
$$;
