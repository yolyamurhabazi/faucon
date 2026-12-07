-- +goose Up
-- Remises produits. Le catalogue certifie 0 ligne source.
--
-- Laravel ne vérifiait « une seule remise active par produit » qu'à la
-- création, et jamais à la mise à jour : deux remises actives pouvaient donc
-- se chevaucher sur le même produit, et la vitrine en appliquait une au
-- hasard — celle que `first()` ramenait. La cible rend l'invariant
-- déclaratif, par une contrainte d'exclusion sur le produit et la fenêtre,
-- restreinte aux remises actives. Création et mise à jour sont couvertes par
-- la même règle, et PostgreSQL la fait respecter même sous concurrence.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE SEQUENCE commerce.product_discount_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_discounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_discount_native_legacy_id_seq'),
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE RESTRICT,
    -- `creator_id` de la source : le compte au nom duquel la remise existe.
    creator_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    -- Le nom est nullable dans la source, et le contrôleur Laravel le lisait
    -- sans l'avoir validé : la cible l'accepte absent, jamais vide.
    name text CHECK (name IS NULL OR btrim(name) <> ''),
    percent smallint NOT NULL CHECK (percent BETWEEN 1 AND 100),
    -- `count` de la source : plafond d'utilisations, illimité quand absent.
    usage_cap integer CHECK (usage_cap IS NULL OR usage_cap >= 1),
    status text NOT NULL DEFAULT 'inactive' CHECK (status IN ('active', 'inactive')),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Une fenêtre vide ou inversée ne remise rien : la source l'autorisait.
    CONSTRAINT commerce_product_discount_window_valid CHECK (ends_at > starts_at)
);

-- L'invariant que Laravel manquait à la mise à jour.
ALTER TABLE commerce.product_discounts
    ADD CONSTRAINT commerce_product_discount_no_active_overlap
    EXCLUDE USING gist (product_id WITH =, tstzrange(starts_at, ends_at) WITH &&)
    WHERE (status = 'active');

CREATE INDEX commerce_product_discounts_admin_idx
    ON commerce.product_discounts (status, created_at DESC, id DESC);
CREATE INDEX commerce_product_discounts_product_idx
    ON commerce.product_discounts (product_id, status, starts_at DESC);

-- Le plafond d'utilisations ne peut être compté que si la vente dit quelle
-- remise elle a consommée. La source le portait sur `product_orders`
-- (`discount_id`) ; la cible le porte sur la ligne de commande, nullable, car
-- la très grande majorité des lignes n'est pas remisée.
ALTER TABLE commerce.order_items
    ADD COLUMN product_discount_id uuid REFERENCES commerce.product_discounts(id) ON DELETE RESTRICT;

CREATE INDEX commerce_order_items_product_discount_idx
    ON commerce.order_items (product_discount_id)
    WHERE product_discount_id IS NOT NULL;

COMMENT ON TABLE commerce.product_discounts IS 'Native replacement for the empty legacy product_discounts table.';
COMMENT ON CONSTRAINT commerce_product_discount_no_active_overlap ON commerce.product_discounts IS
    'A product never carries two active discounts over overlapping windows; Laravel only checked this on create.';
COMMENT ON COLUMN commerce.product_discounts.usage_cap IS 'Legacy "count": maximum redemptions, unlimited when null.';
COMMENT ON COLUMN commerce.order_items.product_discount_id IS 'Which product discount this line consumed, for the usage cap.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_order_items_product_discount_idx;
ALTER TABLE commerce.order_items DROP COLUMN IF EXISTS product_discount_id;
DROP INDEX IF EXISTS commerce.commerce_product_discounts_product_idx;
DROP INDEX IF EXISTS commerce.commerce_product_discounts_admin_idx;
DROP TABLE IF EXISTS commerce.product_discounts;
DROP SEQUENCE IF EXISTS commerce.product_discount_native_legacy_id_seq;
