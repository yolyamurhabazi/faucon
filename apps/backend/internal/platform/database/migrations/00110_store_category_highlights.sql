-- +goose Up
-- Laravel portait deux tables jumelles, product_featured_categories et
-- product_top_categories, au schéma identique (catégorie + image, une seule
-- entrée par catégorie) et au code dupliqué ligne pour ligne. Le catalogue
-- certifie 0 ligne source pour les deux : il n'y a rien à préserver, donc la
-- cible les réunit en une table discriminée par un emplacement.
CREATE SEQUENCE commerce.product_category_highlight_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_category_highlights (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    placement text NOT NULL CHECK (placement IN ('featured', 'top')),
    legacy_id bigint NOT NULL DEFAULT nextval('commerce.product_category_highlight_native_legacy_id_seq'),
    category_id uuid NOT NULL REFERENCES commerce.product_categories(id) ON DELETE RESTRICT,
    image text NOT NULL CHECK (btrim(image) <> '' AND length(image) <= 500),
    display_order integer NOT NULL DEFAULT 0 CHECK (display_order BETWEEN 0 AND 1000000),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Laravel refusait déjà deux entrées pour la même catégorie, par une
    -- vérification applicative. La base le garantit maintenant.
    CONSTRAINT product_category_highlight_unique UNIQUE (placement, category_id),
    CONSTRAINT product_category_highlight_legacy_unique UNIQUE (placement, legacy_id)
);

CREATE INDEX commerce_product_category_highlights_placement_idx
    ON commerce.product_category_highlights (placement, display_order, updated_at DESC, id DESC);

COMMENT ON TABLE commerce.product_category_highlights IS
    'Store category highlights. Replaces product_featured_categories and product_top_categories.';
COMMENT ON COLUMN commerce.product_category_highlights.placement IS
    'featured = editorial shelf, top = store front top categories.';
COMMENT ON COLUMN commerce.product_category_highlights.category_id IS
    'ON DELETE RESTRICT: a highlighted category stays undeletable, like one carrying products.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_product_category_highlights_placement_idx;
DROP TABLE IF EXISTS commerce.product_category_highlights;
DROP SEQUENCE IF EXISTS commerce.product_category_highlight_native_legacy_id_seq;
