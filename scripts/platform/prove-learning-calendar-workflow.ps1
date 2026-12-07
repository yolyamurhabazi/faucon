param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$unrelatedId = '75f47867-7aa6-4718-9fcf-117d5a984c61'
$courseId = 'a2300000-0000-4000-8000-000000000001'
$chapterId = 'a2300000-0000-4000-8000-000000000002'
$sessionId = 'a2300000-0000-4000-8000-000000000003'
$quizId = 'a2300000-0000-4000-8000-000000000004'
$assignmentId = 'a2300000-0000-4000-8000-000000000005'
$learnerSessionId = 'a2300000-0000-4000-8000-000000000011'
$unrelatedSessionId = 'a2300000-0000-4000-8000-000000000012'
$originalVerification = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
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

function Get-Status([string]$Uri, [string]$Cookie = '') {
    try {
        $headers = @{}
        if ($Cookie) { $headers.Cookie = $Cookie }
        $response = Invoke-WebRequest -UseBasicParsing -Uri $Uri -Headers $headers -ErrorAction Stop
        return [int]$response.StatusCode
    }
    catch { return [int]$_.Exception.Response.StatusCode }
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$unrelatedSession = New-SessionSecret
$unrelatedCsrf = New-SessionSecret
$from = (Get-Date).AddDays(-1).ToString('yyyy-MM-dd')
$to = (Get-Date).AddDays(15).ToString('yyyy-MM-dd')

try {
    $originalVerification = Invoke-Database "SELECT string_agg(id::text || ':' || contact_verified::text, ',' ORDER BY id::text) FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$unrelatedId'::uuid);" -Scalar
    Invoke-Database @"
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$unrelatedSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = true WHERE id IN ('$learnerId'::uuid, '$unrelatedId'::uuid);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, starts_at, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9230001, '$instructorId'::uuid, '$instructorId'::uuid, 'qa-calendar-runtime', 'webinar', 'active', CURRENT_TIMESTAMP + INTERVAL '2 days', 90, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title)
VALUES (-9230001, '$courseId'::uuid, 'fr', 'Calendrier pédagogique contrôlé');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9230002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9230002, '$chapterId'::uuid, 'fr', 'Échéances');

INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, display_order, created_at) VALUES
('$sessionId'::uuid, -9230003, '$chapterId'::uuid, '$instructorId'::uuid, 'session', -9230003, 1, CURRENT_TIMESTAMP),
('$quizId'::uuid, -9230004, '$chapterId'::uuid, '$instructorId'::uuid, 'quiz', -9230004, 2, CURRENT_TIMESTAMP),
('$assignmentId'::uuid, -9230005, '$chapterId'::uuid, '$instructorId'::uuid, 'assignment', -9230005, 3, CURRENT_TIMESTAMP);

INSERT INTO learning.live_sessions (chapter_item_id, legacy_id, creator_id, status, provider, scheduled_at, duration_minutes, attendance_enabled, created_at, updated_at)
VALUES ('$sessionId'::uuid, -9230003, '$instructorId'::uuid, 'active', 'zoom', CURRENT_TIMESTAMP + INTERVAL '1 day', 60, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.live_session_translations (legacy_id, chapter_item_id, locale, title)
VALUES (-9230003, '$sessionId'::uuid, 'fr', 'Session confidentielle');

INSERT INTO learning.quizzes (chapter_item_id, legacy_id, creator_id, status, pass_mark, total_mark, expiry_days, created_at, updated_at)
VALUES ('$quizId'::uuid, -9230004, '$instructorId'::uuid, 'active', 5, 10, 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.quiz_translations (legacy_id, chapter_item_id, locale, title)
VALUES (-9230004, '$quizId'::uuid, 'fr', 'Quiz à planifier');

INSERT INTO learning.assignments (chapter_item_id, legacy_id, creator_id, status, grade, pass_grade, deadline_days, created_at)
VALUES ('$assignmentId'::uuid, -9230005, '$instructorId'::uuid, 'active', 20, 10, 5, CURRENT_TIMESTAMP);
INSERT INTO learning.assignment_translations (legacy_id, chapter_item_id, locale, title)
VALUES (-9230005, '$assignmentId'::uuid, 'fr', 'Projet à remettre');

INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at, access_expires_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP - INTERVAL '12 hours', CURRENT_TIMESTAMP + INTERVAL '10 days');
INSERT INTO learning.live_session_attendance (session_item_id, account_id, status, source_kind, joined_at)
VALUES ('$sessionId'::uuid, '$learnerId'::uuid, 'present', 'manual', CURRENT_TIMESTAMP);
INSERT INTO learning.quiz_attempts (quiz_item_id, account_id, status, user_grade, submitted_at, attempt_number, started_at, completed_at)
VALUES ('$quizId'::uuid, '$learnerId'::uuid, 'passed', 8, CURRENT_TIMESTAMP, 1, CURRENT_TIMESTAMP - INTERVAL '1 hour', CURRENT_TIMESTAMP);
INSERT INTO learning.assignment_attempts (assignment_item_id, account_id, instructor_id, status, grade, submitted_at, updated_at, graded_at, reviewed_by)
VALUES ('$assignmentId'::uuid, '$learnerId'::uuid, '$instructorId'::uuid, 'passed', 16, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, '$instructorId'::uuid);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$unrelatedSessionId'::uuid, '$unrelatedId'::uuid, decode('$($unrelatedSession.Hash)', 'hex'), decode('$($unrelatedCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$unrelatedId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $unrelatedCookie = "lms_session_v3=$($unrelatedSession.Raw); lms_csrf_v3=$($unrelatedCsrf.Raw)"
    $endpoint = "$WebBaseUrl/api/v3/me/calendar?from=$from&to=$to&timezone=Africa%2FJohannesburg"
    $resultsEndpoint = "$WebBaseUrl/api/v3/me/results?course=$courseId&sort=grade_high"
    $owner = Invoke-RestMethod -Uri $endpoint -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $unrelated = Invoke-RestMethod -Uri $endpoint -Headers @{ Cookie = $unrelatedCookie; Accept = 'application/json' }
    $ownerResultsResponse = Invoke-RestMethod -Uri $resultsEndpoint -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $unrelatedResultsResponse = Invoke-RestMethod -Uri $resultsEndpoint -Headers @{ Cookie = $unrelatedCookie; Accept = 'application/json' }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/calendar" -Headers @{ Cookie = $learnerCookie }
    $resultsPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/results?course=$courseId" -Headers @{ Cookie = $learnerCookie }
    $ownerEvents = @($owner.data.events | Where-Object { $_.course_public_id -eq $courseId })
    $unrelatedEvents = @($unrelated.data.events | Where-Object { $_.course_public_id -eq $courseId })
    $ownerResults = @($ownerResultsResponse.data | Where-Object { $_.course_public_id -eq $courseId })
    $unrelatedResults = @($unrelatedResultsResponse.data | Where-Object { $_.course_public_id -eq $courseId })
    $serialized = $ownerEvents | ConvertTo-Json -Depth 8 -Compress
    $serializedResults = $ownerResults | ConvertTo-Json -Depth 8 -Compress

    [pscustomobject]@{
        page_status = [int]$page.StatusCode
        page_contains_calendar = $page.Content.Contains('Mon calendrier')
        api_total_for_fixture = $ownerEvents.Count
        event_types = @($ownerEvents.type | Sort-Object)
        completed_evidence_count = @($ownerEvents | Where-Object completed).Count
        action_paths_controlled = @($ownerEvents | Where-Object { $_.action_path -ne '/course/qa-calendar-runtime/learning' }).Count -eq 0
        provider_destination_hidden = -not $serialized.Contains('zoom') -and -not $serialized.Contains('join_url')
        unrelated_fixture_events = $unrelatedEvents.Count
        anonymous_status = Get-Status -Uri $endpoint
        timezone = $owner.data.timezone
        results_page_status = [int]$resultsPage.StatusCode
        results_page_contains_heading = $resultsPage.Content.Contains('Mes résultats')
        result_count = $ownerResults.Count
        result_kinds = @($ownerResults.kind | Sort-Object)
        result_percentages = @($ownerResults.grade_percent | Sort-Object)
        result_private_contacts_hidden = -not $serializedResults.Contains('@') -and -not $serializedResults.Contains('email')
        unrelated_fixture_results = $unrelatedResults.Count
        anonymous_results_status = Get-Status -Uri $resultsEndpoint
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database @"
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$unrelatedSessionId'::uuid);
"@ | Out-Null
    if ($originalVerification) {
        foreach ($entry in $originalVerification.Split(',')) {
            $parts = $entry.Split(':')
            if ($parts.Count -eq 2) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $($parts[1]) WHERE id = '$($parts[0])'::uuid;" | Out-Null }
        }
    }
}
