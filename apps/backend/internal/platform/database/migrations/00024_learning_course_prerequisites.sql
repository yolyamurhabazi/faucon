-- +goose Up
CREATE TABLE learning.course_prerequisites (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    prerequisite_course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    required boolean NOT NULL DEFAULT false,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT learning_course_prerequisite_not_self CHECK (course_id <> prerequisite_course_id),
    CONSTRAINT learning_course_prerequisite_unique UNIQUE (course_id, prerequisite_course_id)
);

CREATE INDEX learning_course_prerequisites_course_order_idx
    ON learning.course_prerequisites (course_id, required DESC, display_order, id);
CREATE INDEX learning_course_prerequisites_required_idx
    ON learning.course_prerequisites (prerequisite_course_id, course_id)
    WHERE required;

COMMENT ON TABLE learning.course_prerequisites IS
    'Course-to-course admission rules. Required means active access to the prerequisite course is needed before enrollment.';

REVOKE ALL ON learning.course_prerequisites FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.course_prerequisites;
