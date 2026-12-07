-- +goose Up
-- Administration des produits boutique. Le catalogue certifie 0 ligne source
-- pour les deux tables de FAQ créées ici.
--
-- Trois manques de la source sont comblés sur `commerce.products` :
--   * `message_for_reviewer`, que le formulaire écrivait sans que la cible
--     n'ait où le mettre ;
--   * la commission à montant fixe : la source portait un `commission_type`
--     `percent|fixed_amount` dans une seule colonne entière, de sorte qu'un
--     montant fixe était stocké dans le même champ qu'un pourcentage. La cible
--     sépare les deux et interdit de renseigner les deux à la fois ;
--   * `inventory_updated_at`, que le formulaire datait sans colonne cible.
CREATE SEQUENCE commerce.product_faq_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_faqs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_faq_native_legacy_id_seq'),
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    creator_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    display_order integer NOT NULL DEFAULT 1 CHECK (display_order >= 1),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE commerce.product_faq_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    faq_id uuid NOT NULL REFERENCES commerce.product_faqs(id) ON DELETE CASCADE,
    locale text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[a-z0-9]{2,8})*$'),
    -- La source exigeait les deux : une question sans réponse n'est pas une FAQ.
    title text NOT NULL CHECK (btrim(title) <> '' AND char_length(title) <= 255),
    answer text NOT NULL CHECK (btrim(answer) <> ''),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT product_faq_translation_unique UNIQUE (faq_id, locale)
);

-- Deux FAQ d'un même produit ne partagent pas une position. La contrainte est
-- différable pour qu'une réorganisation reste atomique.
ALTER TABLE commerce.product_faqs
    ADD CONSTRAINT product_faq_order_unique UNIQUE (product_id, display_order) DEFERRABLE INITIALLY IMMEDIATE;

CREATE INDEX commerce_product_faqs_product_idx
    ON commerce.product_faqs (product_id, display_order);

-- Rien ne pouvait créer un produit nativement : `commerce.products.id` et
-- `commerce.product_media.id` n'avaient aucune valeur par défaut, l'import
-- fournissant toujours la sienne. Les deux colonnes en reçoivent une.
ALTER TABLE commerce.products ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE commerce.product_media ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE commerce.products
    ADD COLUMN message_for_reviewer text CHECK (message_for_reviewer IS NULL OR char_length(message_for_reviewer) <= 2000),
    ADD COLUMN commission_type text NOT NULL DEFAULT 'percent' CHECK (commission_type IN ('percent', 'fixed_amount')),
    ADD COLUMN commission_fixed_minor bigint CHECK (commission_fixed_minor IS NULL OR commission_fixed_minor >= 0),
    ADD COLUMN inventory_updated_at timestamptz,
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0);

-- Une commission appartient à son type : un pourcentage en points de base, ou
-- un montant fixe en unités mineures, jamais les deux. La source mélangeait
-- les deux dans une seule colonne entière.
ALTER TABLE commerce.products
    ADD CONSTRAINT commerce_products_commission_matches_its_type CHECK (
        (commission_type = 'percent' AND commission_fixed_minor IS NULL)
        OR (commission_type = 'fixed_amount' AND commission_basis_points IS NULL)
    );

COMMENT ON TABLE commerce.product_faqs IS 'Native replacement for the empty legacy product_faqs table.';
COMMENT ON COLUMN commerce.products.commission_type IS 'Legacy commission_type; a fixed amount lives in commission_fixed_minor, a percent in commission_basis_points.';
COMMENT ON CONSTRAINT commerce_products_commission_matches_its_type ON commerce.products IS
    'A commission is either a percent or a fixed amount; the source stored both in one integer column.';

-- +goose Down
ALTER TABLE commerce.products DROP CONSTRAINT IF EXISTS commerce_products_commission_matches_its_type;
ALTER TABLE commerce.product_media ALTER COLUMN id DROP DEFAULT;
ALTER TABLE commerce.products ALTER COLUMN id DROP DEFAULT;
ALTER TABLE commerce.products
    DROP COLUMN IF EXISTS administration_version,
    DROP COLUMN IF EXISTS inventory_updated_at,
    DROP COLUMN IF EXISTS commission_fixed_minor,
    DROP COLUMN IF EXISTS commission_type,
    DROP COLUMN IF EXISTS message_for_reviewer;
DROP INDEX IF EXISTS commerce.commerce_product_faqs_product_idx;
DROP TABLE IF EXISTS commerce.product_faq_translations;
DROP TABLE IF EXISTS commerce.product_faqs;
DROP SEQUENCE IF EXISTS commerce.product_faq_native_legacy_id_seq;
