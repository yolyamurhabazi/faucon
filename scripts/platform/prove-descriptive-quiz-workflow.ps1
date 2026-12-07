param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$courseId = 'a1700000-0000-4000-8000-000000000001'
$chapterId = 'a1700000-0000-4000-8000-000000000002'
$quizId = 'a1700000-0000-4000-8000-000000000003'
$questionId = 'a1700000-0000-4000-8000-000000000004'
$learnerSessionId = 'a1700000-0000-4000-8000-000000000011'
$instructorSessionId = 'a1700000-0000-4000-8000-000000000012'
$gradeKey = 'a1700000-0000-4000-8000-000000000021'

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
$instructorSession = New-SessionSecret
$instructorCsrf = New-SessionSecret
$attemptId = $null

try {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'quiz_attempt'
  AND resource_public_id IN (SELECT id::text FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'quiz_attempt'
  AND aggregate_id IN (SELECT id::text FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid);
DELETE FROM learning.item_completions WHERE chapter_item_id = '$quizId'::uuid;
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid);

UPDATE identity.accounts SET contact_verified = true
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);

INSERT INTO learning.courses (
    id, legacy_id, creator_id, teacher_id, slug, type, status,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES (
    '$courseId'::uuid, -9170001, '$instructorId'::uuid, '$instructorId'::uuid,
    'qa-descriptive-runtime', 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9170001, '$courseId'::uuid, 'fr', 'Contrôle quiz descriptif React', 'Parcours temporaire de validation.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9170002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9170002, '$chapterId'::uuid, 'fr', 'Évaluation');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$quizId'::uuid, -9170003, '$chapterId'::uuid, '$instructorId'::uuid, 'quiz', -9170003, CURRENT_TIMESTAMP);
INSERT INTO learning.quizzes (
    chapter_item_id, legacy_id, creator_id, status, attempt_limit,
    pass_mark, total_mark, created_at, updated_at
) VALUES ('$quizId'::uuid, -9170003, '$instructorId'::uuid, 'active', 1, 6, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.quiz_translations (legacy_id, chapter_item_id, locale, title, description)
VALUES (-9170003, '$quizId'::uuid, 'fr', 'Analyse argumentée', 'Expliquez votre démarche.');
INSERT INTO learning.quiz_questions (
    id, legacy_id, quiz_item_id, creator_id, question_type, grade,
    negative_grade, display_order, created_at, updated_at
) VALUES ('$questionId'::uuid, -9170004, '$quizId'::uuid, '$instructorId'::uuid,
          'descriptive', 10, 0, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.quiz_question_translations (legacy_id, question_id, locale, title, correct_text)
VALUES (-9170004, '$questionId'::uuid, 'fr', 'Présentez une solution argumentée.', 'Une démarche structurée est attendue.');
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid,
       decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'),
       auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$instructorSessionId'::uuid, '$instructorId'::uuid,
       decode('$($instructorSession.Hash)', 'hex'), decode('$($instructorCsrf.Hash)', 'hex'),
       auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$instructorId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $instructorCookie = "lms_session_v3=$($instructorSession.Raw); lms_csrf_v3=$($instructorCsrf.Raw)"
    $quizUrl = "$WebBaseUrl/api/v3/learning/course/qa-descriptive-runtime/quizzes/$quizId"
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-descriptive-runtime/learning" -Headers @{ Cookie = $learnerCookie }
    $started = Invoke-RestMethod -Method Post -Uri "$quizUrl/attempts" -Headers @{
        Cookie = $learnerCookie
        'X-CSRF-Token' = $learnerCsrf.Raw
    } -ContentType 'application/json'
    $attemptId = $started.data.attempt.public_id
    $submitted = Invoke-RestMethod -Method Post -Uri "$quizUrl/attempts/$attemptId/submit" -Headers @{
        Cookie = $learnerCookie
        'X-CSRF-Token' = $learnerCsrf.Raw
    } -ContentType 'application/json' -Body (@{ answers = @(@{ question_public_id = $questionId; written_answer = 'Je structure les hypothèses, la méthode et la conclusion.' }) } | ConvertTo-Json -Depth 4)
    $queue = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/instructor/quizzes/reviews?status=waiting&search=Contrôle" -Headers @{ Cookie = $instructorCookie; Accept = 'application/json' }
    $instructorPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/quizzes/reviews?status=waiting&search=Contrôle" -Headers @{ Cookie = $instructorCookie }
    $gradeUrl = "$WebBaseUrl/api/v3/instructor/quizzes/$quizId/attempts/$attemptId/questions/$questionId/grade"
    $gradeHeaders = @{
        Cookie = $instructorCookie
        'X-CSRF-Token' = $instructorCsrf.Raw
        'Idempotency-Key' = $gradeKey
    }
    $graded = Invoke-RestMethod -Method Post -Uri $gradeUrl -Headers $gradeHeaders -ContentType 'application/json' -Body (@{ grade = 8; feedback = 'Analyse solide et structurée.' } | ConvertTo-Json)
    $replayed = Invoke-RestMethod -Method Post -Uri $gradeUrl -Headers $gradeHeaders -ContentType 'application/json' -Body (@{ grade = 8; feedback = 'Analyse solide et structurée.' } | ConvertTo-Json)
    $final = Invoke-RestMethod -Uri "$quizUrl/attempts/$attemptId" -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $counts = Invoke-Database "SELECT (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type = 'quiz_attempt' AND aggregate_id = '$attemptId'), (SELECT count(*) FROM platform.audit_events WHERE resource_type = 'quiz_attempt' AND resource_public_id = '$attemptId'), (SELECT count(*) FROM learning.item_completions WHERE account_id = '$learnerId'::uuid AND chapter_item_id = '$quizId'::uuid);" -Scalar

    [pscustomobject]@{
        page_status = $page.StatusCode
        page_contains_workspace = $page.Content.Contains('Chargement du quiz')
        submitted_status = $submitted.data.attempt.status
        queue_total = $queue.meta.pagination.total
        instructor_page_status = $instructorPage.StatusCode
        instructor_page_contains_copy = $instructorPage.Content.Contains('Analyse argumentée')
        graded_status = $graded.data.status
        replayed_grade = $replayed.data.grade
        final_status = $final.data.attempt.status
        final_grade = $final.data.attempt.grade
        final_feedback = $final.data.questions[0].result.feedback
        progress_percent = $final.data.progress.progress_percent
        persisted_counts = ($counts -replace '\s+', ' ').Trim()
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'quiz_attempt'
  AND resource_public_id IN (SELECT id::text FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'quiz_attempt'
  AND aggregate_id IN (SELECT id::text FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid);
DELETE FROM learning.item_completions WHERE chapter_item_id = '$quizId'::uuid;
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = false
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);
"@ | Out-Null
}
