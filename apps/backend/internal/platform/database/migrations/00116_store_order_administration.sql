-- +goose Up
-- Commandes boutique. Aucune table créée : `commerce.order_fulfillments` et
-- `commerce.order_items` existent déjà et portent la commande. Deux colonnes
-- manquaient à la cible, que la source avait sur `product_orders`.
--
-- Le code de suivi, d'abord. La source le stockait sans jamais dire qui
-- l'avait saisi ni quand : la cible le trace, car c'est l'acte par lequel une
-- livraison devient expédiée.
ALTER TABLE commerce.order_fulfillments
    ADD COLUMN tracking_code text CHECK (tracking_code IS NULL OR (btrim(tracking_code) <> '' AND char_length(tracking_code) <= 255)),
    ADD COLUMN tracking_code_set_at timestamptz,
    ADD COLUMN tracking_code_set_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

-- Un code de suivi n'a de sens que sur une livraison physique, et il est tracé
-- ou absent, jamais à moitié.
ALTER TABLE commerce.order_fulfillments
    ADD CONSTRAINT commerce_order_fulfillment_tracking_traced CHECK (
        (tracking_code IS NULL AND tracking_code_set_at IS NULL AND tracking_code_set_by IS NULL)
        OR (tracking_code IS NOT NULL AND tracking_code_set_at IS NOT NULL AND fulfillment_kind = 'physical')
    );

CREATE INDEX commerce_order_fulfillments_tracking_idx
    ON commerce.order_fulfillments (tracking_code)
    WHERE tracking_code IS NOT NULL;

-- Le message de l'acheteur au vendeur, ensuite. La source le portait sur
-- `product_orders.message_to_seller` et l'écran des commandes l'affichait ;
-- la cible n'avait nulle part où le mettre, donc il aurait été perdu.
ALTER TABLE commerce.order_items
    ADD COLUMN buyer_message text CHECK (buyer_message IS NULL OR char_length(buyer_message) <= 2000);

-- `commerce.refunds.method` n'admettait que `offline`. Le remboursement d'une
-- ligne de commande boutique est une methode a part entiere : l'administrateur
-- rembourse une ligne, pas une demande de paiement hors ligne.
-- Deux contraintes portaient le meme invariant sous deux noms : celle de la
-- colonne et celle du domaine. Les deux doivent s'ouvrir.
ALTER TABLE commerce.refunds DROP CONSTRAINT IF EXISTS refunds_method_check;
ALTER TABLE commerce.refunds DROP CONSTRAINT IF EXISTS commerce_refund_method_valid;
ALTER TABLE commerce.refunds
    ADD CONSTRAINT commerce_refund_method_valid CHECK (method IN ('offline', 'store_order'));

-- Trois unicites de `commerce.refunds` encodaient « un remboursement par
-- commande » : `order_id`, `original_transaction_id` et `payment_attempt_id`.
-- C'etait vrai tant que seul le remboursement hors ligne existait, qui porte
-- sur la commande entiere. La source, elle, remboursait **une ligne**
-- (`product_orders`), et une commande boutique peut en compter plusieurs.
--
-- Les trois tombent, et deux invariants plus justes les remplacent : une
-- reference de remboursement est unique par methode, ce qui interdit de
-- rembourser deux fois la meme ligne, et la somme des remboursements d'une
-- commande ne depasse jamais son total, ce qu'un declencheur fait respecter
-- quel que soit le chemin d'ecriture.
ALTER TABLE commerce.refunds
    DROP CONSTRAINT IF EXISTS refunds_order_id_key,
    DROP CONSTRAINT IF EXISTS refunds_original_transaction_id_key,
    DROP CONSTRAINT IF EXISTS refunds_payment_attempt_id_key;

CREATE UNIQUE INDEX commerce_refunds_reference_unique
    ON commerce.refunds (method, lower(external_reference));
CREATE INDEX commerce_refunds_order_idx
    ON commerce.refunds (order_id, status);

-- +goose StatementBegin
CREATE FUNCTION commerce.guard_refund_total() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE refunded bigint; order_total bigint;
BEGIN
    SELECT COALESCE(sum(amount_minor), 0) INTO refunded
    FROM commerce.refunds WHERE order_id = NEW.order_id AND status = 'completed';
    SELECT total_minor INTO order_total FROM commerce.orders WHERE id = NEW.order_id;
    IF order_total IS NULL THEN
        RAISE EXCEPTION 'refund references an unknown order' USING ERRCODE = '23514';
    END IF;
    IF refunded > order_total THEN
        RAISE EXCEPTION 'refunds exceed the order total' USING ERRCODE = '23514';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER commerce_refunds_total_bounded
    AFTER INSERT OR UPDATE ON commerce.refunds
    DEFERRABLE INITIALLY IMMEDIATE
    FOR EACH ROW EXECUTE FUNCTION commerce.guard_refund_total();

COMMENT ON FUNCTION commerce.guard_refund_total() IS
    'The refunds of an order never exceed its total, whatever writes them.';

COMMENT ON COLUMN commerce.order_fulfillments.tracking_code IS 'Legacy product_orders.tracking_code, now traced with its author and date.';
COMMENT ON COLUMN commerce.order_items.buyer_message IS 'Legacy product_orders.message_to_seller, shown on the administrative order screen.';

-- +goose Down
DROP TRIGGER IF EXISTS commerce_refunds_total_bounded ON commerce.refunds;
DROP FUNCTION IF EXISTS commerce.guard_refund_total();
DROP INDEX IF EXISTS commerce.commerce_refunds_order_idx;
DROP INDEX IF EXISTS commerce.commerce_refunds_reference_unique;
-- Le retour en arriere ne reussit que si aucune commande ne porte plus d'un
-- remboursement : c'est exactement ce que cette migration avait ouvert.
ALTER TABLE commerce.refunds
    DROP CONSTRAINT IF EXISTS refunds_order_id_key,
    DROP CONSTRAINT IF EXISTS refunds_original_transaction_id_key,
    DROP CONSTRAINT IF EXISTS refunds_payment_attempt_id_key;
ALTER TABLE commerce.refunds
    ADD CONSTRAINT refunds_order_id_key UNIQUE (order_id),
    ADD CONSTRAINT refunds_original_transaction_id_key UNIQUE (original_transaction_id),
    ADD CONSTRAINT refunds_payment_attempt_id_key UNIQUE (payment_attempt_id);
ALTER TABLE commerce.refunds DROP CONSTRAINT IF EXISTS commerce_refund_method_valid;
ALTER TABLE commerce.refunds ADD CONSTRAINT commerce_refund_method_valid CHECK (method = 'offline');
ALTER TABLE commerce.order_items DROP COLUMN IF EXISTS buyer_message;
DROP INDEX IF EXISTS commerce.commerce_order_fulfillments_tracking_idx;
ALTER TABLE commerce.order_fulfillments DROP CONSTRAINT IF EXISTS commerce_order_fulfillment_tracking_traced;
ALTER TABLE commerce.order_fulfillments
    DROP COLUMN IF EXISTS tracking_code_set_by,
    DROP COLUMN IF EXISTS tracking_code_set_at,
    DROP COLUMN IF EXISTS tracking_code;
