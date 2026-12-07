-- +goose Up
ALTER TABLE learning.assignment_resources
    ADD COLUMN status varchar(24) NOT NULL DEFAULT 'active',
    ADD COLUMN display_order integer NOT NULL DEFAULT 10,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT assignment_resources_status_valid
        CHECK (status IN ('active', 'inactive')),
    ADD CONSTRAINT assignment_resources_display_order_valid
        CHECK (display_order >= 0);

WITH ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY assignment_item_id
               ORDER BY created_at, id
           ) * 10 AS position
    FROM learning.assignment_resources
)
UPDATE learning.assignment_resources resource
SET display_order = ranked.position
FROM ranked
WHERE ranked.id = resource.id;

CREATE INDEX learning_assignment_resources_active_order_idx
    ON learning.assignment_resources (assignment_item_id, display_order, id)
    WHERE status = 'active' AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_assignment_resources_active_order_idx;

ALTER TABLE learning.assignment_resources
    DROP CONSTRAINT IF EXISTS assignment_resources_display_order_valid,
    DROP CONSTRAINT IF EXISTS assignment_resources_status_valid,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS display_order,
    DROP COLUMN IF EXISTS status;
