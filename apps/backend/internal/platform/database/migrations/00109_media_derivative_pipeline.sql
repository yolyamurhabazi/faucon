-- +goose Up
-- Frontière entre Go et le worker Rust, telle que l'ADR-002 la définit.
-- Go décide du travail à faire et écrit les faits métier. Le worker Rust ne
-- touche qu'à ce schéma : il réclame un travail, en met à jour l'état, et
-- enregistre les dérivés qu'il a produits. Il n'écrit aucune table métier.
CREATE SCHEMA media;

CREATE TABLE media.derivative_jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_kind text NOT NULL CHECK (source_kind IN ('product_media')),
    source_id uuid NOT NULL,
    source_path text NOT NULL CHECK (btrim(source_path) <> ''),
    -- PostgreSQL interdit une sous-requête dans une contrainte CHECK, donc le
    -- tri et l'unicité des largeurs sont normalisés par le producteur Go
    -- (cmd/media-enqueue). Ici on borne ce qui est bornable sans sous-requête.
    requested_widths integer[] NOT NULL CHECK (
        array_length(requested_widths, 1) BETWEEN 1 AND 8
        AND 0 < ALL (requested_widths)
        AND 4096 >= ALL (requested_widths)
    ),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'done', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    claimed_at timestamptz,
    claimed_by text CHECK (claimed_by IS NULL OR btrim(claimed_by) <> ''),
    -- Report avant nouvelle tentative. Sans lui, un worker qui échoue remet le
    -- travail à 'pending' et le réclame aussitôt, épuisant les cinq tentatives
    -- en quelques millisecondes au lieu de les étaler.
    retry_after timestamptz,
    finished_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT media_derivative_job_source_unique UNIQUE (source_kind, source_id),
    CONSTRAINT media_derivative_job_state_valid CHECK (
        (status = 'pending' AND claimed_at IS NULL AND finished_at IS NULL)
        OR (status = 'running' AND claimed_at IS NOT NULL AND claimed_by IS NOT NULL AND finished_at IS NULL)
        OR (status IN ('done', 'failed') AND finished_at IS NOT NULL)
    ),
    CONSTRAINT media_derivative_job_failure_explained CHECK (status <> 'failed' OR last_error IS NOT NULL)
);

-- Index de réclamation : le worker ne lit que les travaux réellement à faire.
CREATE INDEX media_derivative_jobs_claim_idx
    ON media.derivative_jobs (retry_after NULLS FIRST, created_at, id)
    WHERE status = 'pending';

CREATE TABLE media.derivatives (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id uuid NOT NULL REFERENCES media.derivative_jobs(id) ON DELETE CASCADE,
    source_kind text NOT NULL,
    source_id uuid NOT NULL,
    -- La largeur demandée identifie la variante ; la largeur produite peut être
    -- plus petite, le worker n'agrandissant jamais une source.
    requested_width integer NOT NULL CHECK (requested_width BETWEEN 1 AND 4096),
    width integer NOT NULL CHECK (width BETWEEN 1 AND 4096),
    height integer NOT NULL CHECK (height BETWEEN 1 AND 4096),
    format text NOT NULL CHECK (format IN ('webp')),
    relative_path text NOT NULL CHECK (btrim(relative_path) <> ''),
    byte_size bigint NOT NULL CHECK (byte_size > 0),
    sha256 char(64) NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    produced_by text NOT NULL CHECK (btrim(produced_by) <> ''),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT media_derivative_path_unique UNIQUE (relative_path),
    CONSTRAINT media_derivative_variant_unique UNIQUE (source_kind, source_id, requested_width, format),
    CONSTRAINT media_derivative_never_upscales CHECK (width <= requested_width)
);

CREATE INDEX media_derivatives_source_idx
    ON media.derivatives (source_kind, source_id, requested_width);

COMMENT ON TABLE media.derivative_jobs IS
    'Work queue written by Go and consumed by the Rust media worker (ADR-002).';
COMMENT ON TABLE media.derivatives IS
    'Image derivatives produced by the Rust media worker. Never a business fact.';
COMMENT ON COLUMN media.derivatives.requested_width IS
    'Width asked for by the job. Identifies the variant even when the source was smaller.';
COMMENT ON COLUMN media.derivative_jobs.retry_after IS
    'A failed job is not claimable again before this instant; the worker backs off per attempt.';
COMMENT ON COLUMN media.derivative_jobs.requested_widths IS
    'Target widths, sorted and deduplicated by cmd/media-enqueue. The worker never upscales beyond the source.';

-- +goose Down
DROP TABLE IF EXISTS media.derivatives;
DROP TABLE IF EXISTS media.derivative_jobs;
DROP SCHEMA IF EXISTS media;
