-- +goose Up
ALTER TABLE professional.job_applications
    ADD COLUMN submission_key uuid,
    ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0);

CREATE UNIQUE INDEX professional_job_applications_submission_key_idx
    ON professional.job_applications(applicant_id,submission_key)
    WHERE submission_key IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE professional.job_interviews
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD COLUMN mode varchar(16) NOT NULL DEFAULT 'video',
    ADD COLUMN candidate_note text,
    ADD COLUMN private_note text,
    ADD CONSTRAINT professional_job_interview_mode_valid CHECK (mode IN ('video','phone','on_site'));

CREATE INDEX professional_job_interviews_application_created_idx
    ON professional.job_interviews(application_id,created_at DESC,id);

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP INDEX IF EXISTS professional.professional_job_interviews_application_created_idx;
ALTER TABLE professional.job_interviews
    DROP CONSTRAINT IF EXISTS professional_job_interview_mode_valid,
    DROP COLUMN IF EXISTS private_note,
    DROP COLUMN IF EXISTS candidate_note,
    DROP COLUMN IF EXISTS mode,
    DROP COLUMN IF EXISTS created_by;
DROP INDEX IF EXISTS professional.professional_job_applications_submission_key_idx;
ALTER TABLE professional.job_applications
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS submission_key;
