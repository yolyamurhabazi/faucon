param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$courseId = 'a1800000-0000-4000-8000-000000000001'
$chapterId = 'a1800000-0000-4000-8000-000000000002'
$lessonId = 'a1800000-0000-4000-8000-000000000003'
$learnerSessionId = 'a1800000-0000-4000-8000-000000000011'

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [System.Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret

try {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'certificate'
  AND resource_public_id IN (SELECT id::text FROM learning.certificates WHERE course_id = '$courseId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'certificate'
  AND aggregate_id IN (SELECT id::text FROM learning.certificates WHERE course_id = '$courseId'::uuid);
DELETE FROM platform.audit_events WHERE resource_type = 'learning_item' AND resource_public_id = '$lessonId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_item' AND aggregate_id = '$lessonId';
DELETE FROM learning.certificates WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.item_completions WHERE chapter_item_id = '$lessonId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$learnerSessionId'::uuid;

UPDATE identity.accounts SET contact_verified = true
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);

INSERT INTO learning.courses (
    id, legacy_id, creator_id, teacher_id, slug, type, status, certificate_enabled,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES (
    '$courseId'::uuid, -9180001, '$instructorId'::uuid, '$instructorId'::uuid,
    'qa-certificate-runtime', 'course', 'active', true, 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9180001, '$courseId'::uuid, 'fr', 'Architecture certifiante', 'Parcours temporaire de validation du titre.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9180002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9180002, '$chapterId'::uuid, 'fr', 'Fondations');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$lessonId'::uuid, -9180003, '$chapterId'::uuid, '$instructorId'::uuid, 'text_lesson', -9180003, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lessons (chapter_item_id, legacy_id, creator_id, status, created_at, updated_at)
VALUES ('$lessonId'::uuid, -9180003, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lesson_translations (legacy_id, chapter_item_id, locale, title, content_html)
VALUES (-9180003, '$lessonId'::uuid, 'fr', 'Leçon finale', '<p>Validez cette leçon pour recevoir le titre.</p>');
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid,
       decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'),
       auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
"@ | Out-Null

    $cookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $completionUrl = "$WebBaseUrl/api/v3/learning/course/qa-certificate-runtime/items/$lessonId/completion"
    $pageBefore = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-certificate-runtime/learning" -Headers @{ Cookie = $cookie }
    $completed = Invoke-RestMethod -Method Put -Uri $completionUrl -Headers @{ Cookie = $cookie; 'X-CSRF-Token' = $learnerCsrf.Raw } -ContentType 'application/json' -Body '{"completed":true}'
    $replayed = Invoke-RestMethod -Method Put -Uri $completionUrl -Headers @{ Cookie = $cookie; 'X-CSRF-Token' = $learnerCsrf.Raw } -ContentType 'application/json' -Body '{"completed":true}'
    $certificate = $completed.data.certificates[0]
    $code = $certificate.verification_code
    $public = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/certificates/$code" -Headers @{ Accept = 'application/json' }
    $publicRaw = (Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/certificates/$code").Content
    $verificationPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/certificate_validation/$code"
    $printPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/certificates/$code/print"
    $ownerApi = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/me/certificates?kind=course&status=active&search=Architecture" -Headers @{ Cookie = $cookie; Accept = 'application/json' }
    $ownerPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/certificates/my-achievements" -Headers @{ Cookie = $cookie }
    $learningAfter = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-certificate-runtime/learning" -Headers @{ Cookie = $cookie }
    $reopened = Invoke-RestMethod -Method Put -Uri $completionUrl -Headers @{ Cookie = $cookie; 'X-CSRF-Token' = $learnerCsrf.Raw } -ContentType 'application/json' -Body '{"completed":false}'
    $verifiedAfterReopen = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/certificates/$code" -Headers @{ Accept = 'application/json' }
    $counts = Invoke-Database "SELECT (SELECT count(*) FROM learning.certificates WHERE account_id = '$learnerId'::uuid AND course_id = '$courseId'::uuid), (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type = 'certificate' AND aggregate_id = '$($certificate.public_id)'), (SELECT count(*) FROM platform.audit_events WHERE resource_type = 'certificate' AND resource_public_id = '$($certificate.public_id)'), (SELECT count(*) FROM learning.item_completions WHERE account_id = '$learnerId'::uuid AND chapter_item_id = '$lessonId'::uuid);" -Scalar

    [pscustomobject]@{
        learning_page_before_status = $pageBefore.StatusCode
        completed_progress = $completed.data.progress_percent
        certificate_count_in_response = $completed.data.certificates.Count
        replay_same_certificate = $replayed.data.certificates[0].public_id -eq $certificate.public_id
        public_status = $public.data.status
        public_has_private_contact = $publicRaw.Contains('email') -or $publicRaw.Contains('phone') -or $publicRaw.Contains('account_id')
        verification_page_status = $verificationPage.StatusCode
        verification_page_contains_title = $verificationPage.Content.Contains('Architecture certifiante')
        print_page_status = $printPage.StatusCode
        print_page_contains_learner = $printPage.Content.Contains($certificate.learner_name)
        owner_api_total = $ownerApi.meta.pagination.total
        owner_page_status = $ownerPage.StatusCode
        owner_page_contains_title = $ownerPage.Content.Contains('Architecture certifiante')
        learning_page_contains_proof = $learningAfter.Content.Contains('Preuve obtenue')
        reopened_progress = $reopened.data.progress_percent
        immutable_after_reopen = $verifiedAfterReopen.data.public_id -eq $certificate.public_id
        persisted_counts = ($counts -replace '\s+', ' ').Trim()
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'certificate'
  AND resource_public_id IN (SELECT id::text FROM learning.certificates WHERE course_id = '$courseId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'certificate'
  AND aggregate_id IN (SELECT id::text FROM learning.certificates WHERE course_id = '$courseId'::uuid);
DELETE FROM platform.audit_events WHERE resource_type = 'learning_item' AND resource_public_id = '$lessonId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_item' AND aggregate_id = '$lessonId';
DELETE FROM learning.certificates WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.item_completions WHERE chapter_item_id = '$lessonId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$learnerSessionId'::uuid;
UPDATE identity.accounts SET contact_verified = false
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);
"@ | Out-Null
}
