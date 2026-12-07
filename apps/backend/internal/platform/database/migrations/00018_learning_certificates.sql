-- +goose Up
CREATE TABLE learning.certificate_templates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    kind varchar(24) NOT NULL,
    status varchar(24) NOT NULL DEFAULT 'draft',
    background_image text,
    configuration jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (kind IN ('course', 'quiz', 'bundle')),
    CHECK (status IN ('draft', 'published', 'archived')),
    CHECK (jsonb_typeof(configuration) = 'object')
);

CREATE TABLE learning.certificate_template_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    template_id uuid NOT NULL REFERENCES learning.certificate_templates(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(255),
    body text,
    rtl boolean NOT NULL DEFAULT false,
    elements jsonb NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (template_id, locale),
    CHECK (jsonb_typeof(elements) = 'object')
);

CREATE TABLE learning.certificates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    verification_code uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    course_id uuid REFERENCES learning.courses(id) ON DELETE RESTRICT,
    quiz_item_id uuid REFERENCES learning.quizzes(chapter_item_id) ON DELETE RESTRICT,
    quiz_attempt_id uuid REFERENCES learning.quiz_attempts(id) ON DELETE RESTRICT,
    legacy_bundle_id bigint,
    template_id uuid REFERENCES learning.certificate_templates(id) ON DELETE SET NULL,
    kind varchar(24) NOT NULL,
    status varchar(24) NOT NULL DEFAULT 'active',
    title varchar(500) NOT NULL,
    learner_name varchar(255) NOT NULL,
    issuer_name varchar(255) NOT NULL,
    grade numeric(10,2),
    issued_at timestamptz NOT NULL,
    revoked_at timestamptz,
    revocation_reason text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (kind IN ('course', 'quiz', 'bundle')),
    CHECK (status IN ('active', 'revoked')),
    CHECK (grade IS NULL OR grade >= 0),
    CHECK (jsonb_typeof(metadata) = 'object'),
    CHECK (
        (status = 'active' AND revoked_at IS NULL AND revocation_reason IS NULL)
        OR (status = 'revoked' AND revoked_at IS NOT NULL AND revocation_reason IS NOT NULL)
    ),
    CHECK (
        (kind = 'course' AND course_id IS NOT NULL AND quiz_item_id IS NULL AND quiz_attempt_id IS NULL AND legacy_bundle_id IS NULL)
        OR (kind = 'quiz' AND course_id IS NOT NULL AND quiz_item_id IS NOT NULL AND quiz_attempt_id IS NOT NULL AND legacy_bundle_id IS NULL)
        OR (kind = 'bundle' AND course_id IS NULL AND quiz_item_id IS NULL AND quiz_attempt_id IS NULL AND legacy_bundle_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX learning_certificates_course_owner_idx
    ON learning.certificates (account_id, course_id)
    WHERE kind = 'course';

CREATE UNIQUE INDEX learning_certificates_quiz_attempt_idx
    ON learning.certificates (account_id, quiz_attempt_id)
    WHERE kind = 'quiz';

CREATE UNIQUE INDEX learning_certificates_bundle_owner_idx
    ON learning.certificates (account_id, legacy_bundle_id)
    WHERE kind = 'bundle';

CREATE INDEX learning_certificates_account_idx
    ON learning.certificates (account_id, issued_at DESC, id DESC);

CREATE INDEX learning_certificates_public_status_idx
    ON learning.certificates (verification_code, status);

COMMENT ON TABLE learning.certificates IS
    'Immutable learning credential snapshot. Public verification uses a non-sequential UUID and never exposes contact data.';

REVOKE ALL ON learning.certificate_templates,
              learning.certificate_template_translations,
              learning.certificates FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.certificates;
DROP TABLE IF EXISTS learning.certificate_template_translations;
DROP TABLE IF EXISTS learning.certificate_templates;
