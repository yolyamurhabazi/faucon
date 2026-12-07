-- +goose Up
-- Catégories d'offres d'emploi. Aucune table créée : `professional.job_categories`
-- et ses traductions existent et portent **une catégorie réelle importée**
-- (`legacy_id = 1`, « Technology » / « Technologie ») avec une offre qui s'y
-- rattache. Cette migration n'ajoute que ce qui manquait pour administrer.
--
-- Il manquait trois choses.
--
-- D'abord, rien ne permettait d'écrire : ni jeton de version optimiste, ni
-- trace de l'auteur.
ALTER TABLE professional.job_categories
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

-- Ensuite, deux colonnes de contenu que le formulaire de la source écrivait et
-- que la cible n'avait nulle part où mettre : le titre et la description SEO
-- de bas de page. Sans elles, ce contenu aurait été perdu à la migration.
ALTER TABLE professional.job_category_translations
    ADD COLUMN bottom_seo_title text CHECK (bottom_seo_title IS NULL OR btrim(bottom_seo_title) <> ''),
    ADD COLUMN bottom_seo_description text CHECK (bottom_seo_description IS NULL OR btrim(bottom_seo_description) <> '');

-- Enfin, rien ne garantissait l'ordre d'affichage. La source calculait la
-- position par `count(*) + 1`, donc deux créations simultanées recevaient la
-- même. La contrainte est différable pour qu'une réorganisation reste
-- atomique, et `NULLS NOT DISTINCT` la fait porter aussi sur les catégories
-- racine, dont le parent est nul.
UPDATE professional.job_categories parent
SET display_order = ranked.position
FROM (
    SELECT id, row_number() OVER (PARTITION BY parent_id ORDER BY display_order, created_at, id) AS position
    FROM professional.job_categories
) ranked
WHERE parent.id = ranked.id AND parent.display_order <> ranked.position;

ALTER TABLE professional.job_categories
    ALTER COLUMN display_order SET DEFAULT 1,
    ADD CONSTRAINT professional_job_category_order_valid CHECK (display_order >= 1),
    ADD CONSTRAINT professional_job_category_order_unique
        UNIQUE NULLS NOT DISTINCT (parent_id, display_order) DEFERRABLE INITIALLY IMMEDIATE;

-- Une catégorie n'est pas son propre parent, et l'arbre ne dépasse pas deux
-- niveaux : l'écran de la source n'en gère pas plus, et une petite-fille y
-- serait invisible.
-- +goose StatementBegin
CREATE FUNCTION professional.guard_job_category_depth() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE grandparent uuid;
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;
    IF NEW.parent_id = NEW.id THEN
        RAISE EXCEPTION 'a job category cannot be its own parent' USING ERRCODE = '23514';
    END IF;
    SELECT parent_id INTO grandparent FROM professional.job_categories WHERE id = NEW.parent_id;
    IF grandparent IS NOT NULL THEN
        RAISE EXCEPTION 'a job category tree is two levels deep at most' USING ERRCODE = '23514';
    END IF;
    IF EXISTS (SELECT 1 FROM professional.job_categories WHERE parent_id = NEW.id) THEN
        RAISE EXCEPTION 'a job category with children cannot become a child' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER professional_job_categories_depth_bounded
    BEFORE INSERT OR UPDATE OF parent_id ON professional.job_categories
    FOR EACH ROW EXECUTE FUNCTION professional.guard_job_category_depth();

CREATE INDEX professional_job_categories_admin_idx
    ON professional.job_categories (parent_id, display_order, id);

COMMENT ON COLUMN professional.job_category_translations.bottom_seo_title IS
    'Legacy bottom_seo_title, written by the administrative form and previously unmapped.';
COMMENT ON CONSTRAINT professional_job_category_order_unique ON professional.job_categories IS
    'Two categories never share a position under the same parent; the source computed it with count(*)+1.';
COMMENT ON FUNCTION professional.guard_job_category_depth() IS
    'A job category tree is two levels deep at most, as the administrative screen assumes.';

-- +goose Down
DROP INDEX IF EXISTS professional.professional_job_categories_admin_idx;
DROP TRIGGER IF EXISTS professional_job_categories_depth_bounded ON professional.job_categories;
DROP FUNCTION IF EXISTS professional.guard_job_category_depth();
ALTER TABLE professional.job_categories
    DROP CONSTRAINT IF EXISTS professional_job_category_order_unique,
    DROP CONSTRAINT IF EXISTS professional_job_category_order_valid,
    ALTER COLUMN display_order SET DEFAULT 0;
ALTER TABLE professional.job_category_translations
    DROP COLUMN IF EXISTS bottom_seo_description,
    DROP COLUMN IF EXISTS bottom_seo_title;
ALTER TABLE professional.job_categories
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;
