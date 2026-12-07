-- +goose Up
-- Avis produits. Le catalogue certifie 0 ligne source.
--
-- Laravel gardait `commerce.products.rating` et `review_count` figés : la
-- modération d'un avis ne les recalculait jamais. La cible les tient à jour
-- par un déclencheur, de sorte que la vitrine ne puisse pas afficher une note
-- qui ne correspond à aucun avis publié.
CREATE SEQUENCE commerce.product_review_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_reviews (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_review_native_legacy_id_seq'),
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    author_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    -- Les quatre notes de détail de la source, et l'agrégat qu'elle stockait.
    product_quality smallint NOT NULL CHECK (product_quality BETWEEN 1 AND 5),
    purchase_worth smallint NOT NULL CHECK (purchase_worth BETWEEN 1 AND 5),
    delivery_quality smallint NOT NULL CHECK (delivery_quality BETWEEN 1 AND 5),
    seller_quality smallint NOT NULL CHECK (seller_quality BETWEEN 1 AND 5),
    rating numeric(3, 2) NOT NULL CHECK (rating BETWEEN 1 AND 5),
    body text CHECK (body IS NULL OR btrim(body) <> ''),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active')),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    moderated_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    moderated_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Un acheteur ne note qu'une fois le même produit.
    CONSTRAINT product_review_author_unique UNIQUE (product_id, author_account_id),
    CONSTRAINT product_review_moderation_traced CHECK ((moderated_by IS NULL) = (moderated_at IS NULL))
);

CREATE INDEX commerce_product_reviews_admin_idx
    ON commerce.product_reviews (status, created_at DESC, id DESC);
CREATE INDEX commerce_product_reviews_product_idx
    ON commerce.product_reviews (product_id, status, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION commerce.refresh_product_review_aggregates(target uuid) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE commerce.products product
    SET rating = COALESCE(aggregate.average, 0),
        review_count = COALESCE(aggregate.total, 0),
        updated_at = CURRENT_TIMESTAMP
    FROM (
        SELECT round(avg(review.rating), 2) AS average, count(*) AS total
        FROM commerce.product_reviews review
        WHERE review.product_id = target AND review.status = 'active'
    ) aggregate
    WHERE product.id = target;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION commerce.product_review_aggregates_trigger() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM commerce.refresh_product_review_aggregates(OLD.product_id);
        RETURN OLD;
    END IF;
    PERFORM commerce.refresh_product_review_aggregates(NEW.product_id);
    IF TG_OP = 'UPDATE' AND NEW.product_id <> OLD.product_id THEN
        PERFORM commerce.refresh_product_review_aggregates(OLD.product_id);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_product_reviews_aggregates
    AFTER INSERT OR UPDATE OR DELETE ON commerce.product_reviews
    FOR EACH ROW EXECUTE FUNCTION commerce.product_review_aggregates_trigger();

COMMENT ON TABLE commerce.product_reviews IS 'Native replacement for the empty legacy product reviews table.';
COMMENT ON COLUMN commerce.product_reviews.rating IS 'Aggregate of the four detail ratings, as the source stored it.';
COMMENT ON FUNCTION commerce.refresh_product_review_aggregates(uuid) IS
    'Keeps commerce.products.rating and review_count aligned with the published reviews.';

-- +goose Down
DROP TRIGGER IF EXISTS commerce_product_reviews_aggregates ON commerce.product_reviews;
DROP FUNCTION IF EXISTS commerce.product_review_aggregates_trigger();
DROP FUNCTION IF EXISTS commerce.refresh_product_review_aggregates(uuid);
DROP INDEX IF EXISTS commerce.commerce_product_reviews_product_idx;
DROP INDEX IF EXISTS commerce.commerce_product_reviews_admin_idx;
DROP TABLE IF EXISTS commerce.product_reviews;
DROP SEQUENCE IF EXISTS commerce.product_review_native_legacy_id_seq;
