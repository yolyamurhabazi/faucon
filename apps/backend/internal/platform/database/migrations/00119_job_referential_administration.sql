-- +goose Up
-- Types de contrat et niveaux d'expérience (tranches J2 et J3 d'admin/jobs).
-- Aucune table créée : les quatre tables existent et sont **vides des deux
-- côtés** — la source en compte zéro ligne, exactement comme la cible. Rien
-- n'est donc repris, et tout ce qui suit est sans risque pour des données
-- existantes.
--
-- Les deux référentiels sont jumeaux dans la source : même écran, même
-- formulaire, même validation, deux permissions distinctes. Cette migration
-- leur applique les mêmes quatre corrections.

-- 1. Rien ne permettait d'écrire : ni jeton de version optimiste, ni trace de
--    l'auteur.
ALTER TABLE professional.job_employment_types
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

ALTER TABLE professional.job_experience_levels
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

-- 2. La source validait `icon => required` mais stockait la colonne comme
--    facultative : un type de contrat sans icône était donc possible par la
--    base, et l'écran public l'affichait vide. Les tables étant vides, la
--    colonne devient obligatoire.
ALTER TABLE professional.job_employment_types
    ALTER COLUMN icon_path SET NOT NULL,
    ADD CONSTRAINT professional_job_employment_type_icon_not_blank CHECK (btrim(icon_path) <> '');

ALTER TABLE professional.job_experience_levels
    ALTER COLUMN icon_path SET NOT NULL,
    ADD CONSTRAINT professional_job_experience_level_icon_not_blank CHECK (btrim(icon_path) <> '');

-- 3. La source validait `title => max:255` sur une colonne de 255 caractères ;
--    la cible l'avait rétrécie à 120. Un titre de 200 caractères, accepté par
--    la source, aurait été refusé ici. La colonne retrouve sa largeur. Le
--    titre non vide est déjà garanti par 00029, qui porte les contraintes
--    `..._title_not_blank` : elles ne sont pas redéclarées ici.
ALTER TABLE professional.job_employment_type_translations
    ALTER COLUMN title TYPE varchar(255);

ALTER TABLE professional.job_experience_level_translations
    ALTER COLUMN title TYPE varchar(255);

-- 4. Rien n'empêchait deux entrées du même titre dans la même langue. Un
--    référentiel qui propose deux fois « Temps plein » rend le choix d'une
--    offre ambigu, et la source le permettait. L'unicité est insensible à la
--    casse et aux espaces de bordure.
CREATE UNIQUE INDEX professional_job_employment_type_title_unique
    ON professional.job_employment_type_translations (locale, lower(btrim(title)));

CREATE UNIQUE INDEX professional_job_experience_level_title_unique
    ON professional.job_experience_level_translations (locale, lower(btrim(title)));

COMMENT ON INDEX professional.professional_job_employment_type_title_unique IS
    'Two employment types never share a title in one locale; the source allowed duplicates.';
COMMENT ON INDEX professional.professional_job_experience_level_title_unique IS
    'Two experience levels never share a title in one locale; the source allowed duplicates.';
COMMENT ON COLUMN professional.job_employment_types.administration_version IS
    'Optimistic lock for the administrative screen; the source had none.';
COMMENT ON COLUMN professional.job_experience_levels.administration_version IS
    'Optimistic lock for the administrative screen; the source had none.';

-- +goose Down
DROP INDEX IF EXISTS professional.professional_job_experience_level_title_unique;
DROP INDEX IF EXISTS professional.professional_job_employment_type_title_unique;

ALTER TABLE professional.job_experience_level_translations
    ALTER COLUMN title TYPE varchar(120);

ALTER TABLE professional.job_employment_type_translations
    ALTER COLUMN title TYPE varchar(120);

ALTER TABLE professional.job_experience_levels
    DROP CONSTRAINT IF EXISTS professional_job_experience_level_icon_not_blank,
    ALTER COLUMN icon_path DROP NOT NULL;

ALTER TABLE professional.job_employment_types
    DROP CONSTRAINT IF EXISTS professional_job_employment_type_icon_not_blank,
    ALTER COLUMN icon_path DROP NOT NULL;

ALTER TABLE professional.job_experience_levels
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;

ALTER TABLE professional.job_employment_types
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;
