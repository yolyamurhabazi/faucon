-- +goose Up
-- Filtres par catégorie d'offres (tranche J4 d'admin/jobs). Cinq tables
-- créées, **toutes vides dans la source** : l'écran existait, personne ne
-- l'avait utilisé. Rien n'est repris, et la cible peut donc poser d'emblée les
-- garanties que la source n'avait pas.

CREATE TABLE professional.job_category_filters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES professional.job_categories(id) ON DELETE CASCADE,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE professional.job_category_filter_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    filter_id uuid NOT NULL REFERENCES professional.job_category_filters(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(255) NOT NULL,
    UNIQUE(filter_id,locale),
    CONSTRAINT professional_job_category_filter_title_not_blank CHECK (btrim(title) <> '')
);

-- La source écrivait l'ordre comme `count + 1` recalculé à chaque
-- enregistrement, sans aucune unicité : deux enregistrements simultanés
-- donnaient deux options de même rang. La contrainte est différable, pour que
-- la renumérotation d'une liste reste atomique.
CREATE TABLE professional.job_category_filter_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    filter_id uuid NOT NULL REFERENCES professional.job_category_filters(id) ON DELETE CASCADE,
    display_order integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_job_filter_option_order_valid CHECK (display_order >= 1),
    CONSTRAINT professional_job_filter_option_order_unique
        UNIQUE (filter_id,display_order) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE professional.job_category_filter_option_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    option_id uuid NOT NULL REFERENCES professional.job_category_filter_options(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(255) NOT NULL,
    UNIQUE(option_id,locale),
    CONSTRAINT professional_job_filter_option_title_not_blank CHECK (btrim(title) <> '')
);

-- Le choix d'une offre. La source n'avait aucune unicité : une offre pouvait
-- cocher deux fois la même option.
CREATE TABLE professional.job_selected_filter_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE CASCADE,
    option_id uuid NOT NULL REFERENCES professional.job_category_filter_options(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(job_id,option_id)
);

CREATE INDEX professional_job_category_filters_category_idx
    ON professional.job_category_filters (category_id, id);
CREATE INDEX professional_job_filter_options_filter_idx
    ON professional.job_category_filter_options (filter_id, display_order, id);
CREATE INDEX professional_job_selected_filter_options_option_idx
    ON professional.job_selected_filter_options (option_id);

-- Une offre ne peut cocher qu'une option d'un filtre attaché à sa propre
-- catégorie, ou à la catégorie parente de celle-ci. La source ne vérifiait
-- rien : son écran d'offre proposait les filtres d'une catégorie, mais le
-- formulaire acceptait n'importe quel identifiant d'option.
-- +goose StatementBegin
CREATE FUNCTION professional.guard_job_filter_selection() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    job_category uuid;
    job_parent uuid;
    filter_category uuid;
BEGIN
    SELECT job.category_id, parent.parent_id INTO job_category, job_parent
    FROM professional.jobs job
    LEFT JOIN professional.job_categories parent ON parent.id = job.category_id
    WHERE job.id = NEW.job_id;

    SELECT filter.category_id INTO filter_category
    FROM professional.job_category_filter_options option
    JOIN professional.job_category_filters filter ON filter.id = option.filter_id
    WHERE option.id = NEW.option_id;

    IF job_category IS NULL THEN
        RAISE EXCEPTION 'a job without a category cannot select a filter option' USING ERRCODE = '23514';
    END IF;
    IF filter_category <> job_category AND (job_parent IS NULL OR filter_category <> job_parent) THEN
        RAISE EXCEPTION 'a job can only select options of filters attached to its own category tree'
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER professional_job_filter_selection_matches_category
    AFTER INSERT OR UPDATE ON professional.job_selected_filter_options
    DEFERRABLE INITIALLY IMMEDIATE
    FOR EACH ROW EXECUTE FUNCTION professional.guard_job_filter_selection();

COMMENT ON CONSTRAINT professional_job_filter_option_order_unique ON professional.job_category_filter_options IS
    'Two options never share a position inside one filter; the source recomputed the order without any uniqueness.';
COMMENT ON FUNCTION professional.guard_job_filter_selection() IS
    'A job selects only options of filters attached to its own category tree; the source checked nothing.';
COMMENT ON TABLE professional.job_selected_filter_options IS
    'Job filter selections. Deleting an option cascades here, so the administration refuses to delete an option a live job selects.';

-- +goose Down
DROP TRIGGER IF EXISTS professional_job_filter_selection_matches_category ON professional.job_selected_filter_options;
DROP FUNCTION IF EXISTS professional.guard_job_filter_selection();
DROP TABLE IF EXISTS professional.job_selected_filter_options;
DROP TABLE IF EXISTS professional.job_category_filter_option_translations;
DROP TABLE IF EXISTS professional.job_category_filter_options;
DROP TABLE IF EXISTS professional.job_category_filter_translations;
DROP TABLE IF EXISTS professional.job_category_filters;
