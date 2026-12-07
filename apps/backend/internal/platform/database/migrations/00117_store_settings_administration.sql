-- +goose Up
-- Réglages de la boutique, et sélection des produits mis en avant.
--
-- La source rangeait les dix réglages dans une seule valeur JSON d'une ligne
-- de `settings` (`name = 'store_settings'`), dupliquée par langue dans
-- `setting_translations`. Rien n'était typé : un pourcentage, un booléen et
-- une URL partageaient le même sac de chaînes, et une clé mal orthographiée
-- était simplement ignorée. La cible les rend colonnes, typées et bornées.
--
-- Les taux passent en **points de base**, comme partout ailleurs dans le
-- schéma (`commerce.products.commission_basis_points`, `tax_basis_points`) :
-- la source stockait des pourcentages entiers, donc 15 pour 15 %, ce qui
-- interdisait toute commission fractionnaire.
CREATE TABLE commerce.store_settings (
    id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    -- `status` de la source : la boutique est ouverte ou fermée.
    storefront_enabled boolean NOT NULL DEFAULT false,
    virtual_commission_basis_points integer NOT NULL DEFAULT 0 CHECK (virtual_commission_basis_points BETWEEN 0 AND 10000),
    physical_commission_basis_points integer NOT NULL DEFAULT 0 CHECK (physical_commission_basis_points BETWEEN 0 AND 10000),
    tax_basis_points integer NOT NULL DEFAULT 0 CHECK (tax_basis_points BETWEEN 0 AND 10000),
    allow_virtual_products boolean NOT NULL DEFAULT true,
    allow_physical_products boolean NOT NULL DEFAULT true,
    -- La source acceptait n'importe quelle chaîne ici, y compris un
    -- `javascript:`. La cible n'accepte qu'une URL http ou https.
    shipping_tracking_url text CHECK (shipping_tracking_url IS NULL OR shipping_tracking_url ~ '^https?://[^[:space:]]+$'),
    show_address_in_cart boolean NOT NULL DEFAULT true,
    address_is_optional boolean NOT NULL DEFAULT false,
    reviews_enabled boolean NOT NULL DEFAULT true,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    updated_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Une boutique qui n'autorise aucun type de produit ne vend rien : la
    -- source le permettait sans rien dire.
    CONSTRAINT commerce_store_settings_sells_something CHECK (allow_virtual_products OR allow_physical_products),
    -- Une adresse facultative n'a de sens que si elle est demandée.
    CONSTRAINT commerce_store_settings_address_consistent CHECK (show_address_in_cart OR NOT address_is_optional)
);

-- La ligne unique naît avec les défauts : l'écran la lit sans avoir à la créer.
INSERT INTO commerce.store_settings(id) VALUES (1);

CREATE TABLE commerce.store_featured_products (
    product_id uuid PRIMARY KEY REFERENCES commerce.products(id) ON DELETE CASCADE,
    display_order integer NOT NULL CHECK (display_order >= 1),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Deux produits ne partagent pas une position. La contrainte est
    -- différable pour qu'une réorganisation reste atomique.
    CONSTRAINT store_featured_product_order_unique UNIQUE (display_order) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE INDEX commerce_store_featured_products_order_idx
    ON commerce.store_featured_products (display_order);

COMMENT ON TABLE commerce.store_settings IS
    'Typed replacement for the legacy store_settings JSON blob; rates are basis points.';
COMMENT ON TABLE commerce.store_featured_products IS
    'Typed replacement for the legacy store_featured_products JSON list.';
COMMENT ON CONSTRAINT commerce_store_settings_sells_something ON commerce.store_settings IS
    'A store that allows neither product type sells nothing; the source permitted it silently.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_store_featured_products_order_idx;
DROP TABLE IF EXISTS commerce.store_featured_products;
DROP TABLE IF EXISTS commerce.store_settings;
