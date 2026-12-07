param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$unrelatedId = '75f47867-7aa6-4718-9fcf-117d5a984c61'
$courseId = 'a2100000-0000-4000-8000-000000000001'
$chapterId = 'a2100000-0000-4000-8000-000000000002'
$sessionId = 'a2100000-0000-4000-8000-000000000003'
$learnerSessionId = 'a2100000-0000-4000-8000-000000000011'
$instructorSessionId = 'a2100000-0000-4000-8000-000000000012'
$unrelatedSessionId = 'a2100000-0000-4000-8000-000000000013'
$joinDestination = 'https://meet.example.org/runtime-private-room'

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

function Invoke-Join([string]$Cookie, [string]$Csrf, [switch]$AllowError) {
    try {
        $value = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$WebBaseUrl/api/v3/learning/course/qa-live-session-runtime/sessions/$sessionId/join" -Headers @{
            Cookie = $Cookie
            'X-CSRF-Token' = $Csrf
            Accept = 'application/json'
        } -ContentType 'application/json' -Body '{}' -ErrorAction Stop
        [pscustomobject]@{ Status = $value.StatusCode; Payload = $value.Content | ConvertFrom-Json }
    }
    catch {
        if (-not $AllowError) { throw }
        [pscustomobject]@{ Status = [int]$_.Exception.Response.StatusCode; Payload = $null }
    }
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$instructorSession = New-SessionSecret
$instructorCsrf = New-SessionSecret
$unrelatedSession = New-SessionSecret
$unrelatedCsrf = New-SessionSecret
$originalVerification = $null

try {
    $originalVerification = Invoke-Database "SELECT string_agg(id::text || ':' || contact_verified::text, ',' ORDER BY id::text) FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid, '$unrelatedId'::uuid);" -Scalar
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type IN ('live_session', 'learning_item') AND resource_public_id = '$sessionId';
DELETE FROM platform.outbox_events WHERE (aggregate_type = 'live_session_attendance' AND payload->>'session_public_id' = '$sessionId') OR (aggregate_type = 'learning_item' AND aggregate_id = '$sessionId');
DELETE FROM learning.item_completions WHERE chapter_item_id = '$sessionId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = true WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid, '$unrelatedId'::uuid);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9210001, '$instructorId'::uuid, '$instructorId'::uuid, 'qa-live-session-runtime', 'course', 'active', 60, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9210001, '$courseId'::uuid, 'fr', 'Contrôle session directe', 'Parcours temporaire de validation.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9210002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9210002, '$chapterId'::uuid, 'fr', 'Sessions');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$sessionId'::uuid, -9210003, '$chapterId'::uuid, '$instructorId'::uuid, 'session', -9210003, CURRENT_TIMESTAMP);
INSERT INTO learning.live_sessions (chapter_item_id, legacy_id, creator_id, status, provider, scheduled_at, duration_minutes, access_after_days, attendance_enabled, extra_join_minutes, created_at, updated_at)
VALUES ('$sessionId'::uuid, -9210003, '$instructorId'::uuid, 'active', 'local', CURRENT_TIMESTAMP - INTERVAL '5 minutes', 60, 0, true, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.live_session_translations (legacy_id, chapter_item_id, locale, title, description)
VALUES (-9210003, '$sessionId'::uuid, 'fr', 'Atelier temps réel sécurisé', 'Session privée réservée aux inscrits.');
INSERT INTO learning.live_session_access (chapter_item_id, legacy_id, join_url, join_before_minutes)
VALUES ('$sessionId'::uuid, -9210003, '$joinDestination', 15);
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP - INTERVAL '1 day');

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$instructorSessionId'::uuid, '$instructorId'::uuid, decode('$($instructorSession.Hash)', 'hex'), decode('$($instructorCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$instructorId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$unrelatedSessionId'::uuid, '$unrelatedId'::uuid, decode('$($unrelatedSession.Hash)', 'hex'), decode('$($unrelatedCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$unrelatedId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $instructorCookie = "lms_session_v3=$($instructorSession.Raw); lms_csrf_v3=$($instructorCsrf.Raw)"
    $unrelatedCookie = "lms_session_v3=$($unrelatedSession.Raw); lms_csrf_v3=$($unrelatedCsrf.Raw)"
    $overviewUrl = "$WebBaseUrl/api/v3/learning/course/qa-live-session-runtime/sessions/$sessionId"

    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-live-session-runtime/learning" -Headers @{ Cookie = $learnerCookie }
    $overview = Invoke-RestMethod -Uri $overviewUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $overviewJSON = $overview | ConvertTo-Json -Depth 8 -Compress
    try { Invoke-WebRequest -UseBasicParsing -Uri $overviewUrl -ErrorAction Stop | Out-Null; $anonymousOverviewStatus = 200 } catch { $anonymousOverviewStatus = [int]$_.Exception.Response.StatusCode }
    try { Invoke-WebRequest -UseBasicParsing -Uri $overviewUrl -Headers @{ Cookie = $unrelatedCookie } -ErrorAction Stop | Out-Null; $unrelatedOverviewStatus = 200 } catch { $unrelatedOverviewStatus = [int]$_.Exception.Response.StatusCode }

    $firstJoin = Invoke-Join -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $replayedJoin = Invoke-Join -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $instructorJoin = Invoke-Join -Cookie $instructorCookie -Csrf $instructorCsrf.Raw
    $afterJoin = Invoke-RestMethod -Uri $overviewUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $attendanceCount = Invoke-Database "SELECT count(*) FROM learning.live_session_attendance WHERE session_item_id = '$sessionId'::uuid AND account_id = '$learnerId'::uuid;" -Scalar
    $eventCount = Invoke-Database "SELECT count(*) FROM platform.outbox_events WHERE aggregate_type = 'live_session_attendance' AND payload->>'session_public_id' = '$sessionId';" -Scalar
    $auditCount = Invoke-Database "SELECT count(*) FROM platform.audit_events WHERE resource_type = 'live_session' AND resource_public_id = '$sessionId';" -Scalar

    $completed = Invoke-RestMethod -Method Put -Uri "$WebBaseUrl/api/v3/learning/course/qa-live-session-runtime/items/$sessionId/completion" -Headers @{ Cookie = $learnerCookie; 'X-CSRF-Token' = $learnerCsrf.Raw } -ContentType 'application/json' -Body (@{ completed = $true } | ConvertTo-Json)

    Invoke-Database "UPDATE learning.live_sessions SET scheduled_at = CURRENT_TIMESTAMP + INTERVAL '2 days' WHERE chapter_item_id = '$sessionId'::uuid;" | Out-Null
    $future = Invoke-RestMethod -Uri $overviewUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $futureJoin = Invoke-Join -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -AllowError

    [pscustomobject]@{
        page_status = $page.StatusCode
        page_contains_session = $page.Content.Contains('Atelier temps réel sécurisé')
        page_contains_react_panel = $page.Content.Contains('Chargement de la session')
        overview_status = $overview.data.status
        overview_joinable = $overview.data.joinable
        overview_has_controlled_path = $overview.data.join_path -like '/api/v3/learning/*'
        provider_destination_hidden = -not $overviewJSON.Contains($joinDestination)
        anonymous_overview_status = $anonymousOverviewStatus
        unrelated_overview_status = $unrelatedOverviewStatus
        first_join_status = $firstJoin.Status
        first_join_destination = $firstJoin.Payload.data.redirect_url
        first_attendance_recorded = $firstJoin.Payload.data.attendance_recorded
        replay_attendance_recorded = $replayedJoin.Payload.data.attendance_recorded
        instructor_attendance_recorded = $instructorJoin.Payload.data.attendance_recorded
        attendance_status = $afterJoin.data.attendance_status
        attendance_count = [int]$attendanceCount
        event_count = [int]$eventCount
        audit_count = [int]$auditCount
        completion_progress = $completed.data.progress_percent
        future_status = $future.data.status
        future_joinable = $future.data.joinable
        future_path_hidden = -not ($future.data.PSObject.Properties.Name -contains 'join_path')
        future_join_status = $futureJoin.Status
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type IN ('live_session', 'learning_item') AND resource_public_id = '$sessionId';
DELETE FROM platform.outbox_events WHERE (aggregate_type = 'live_session_attendance' AND payload->>'session_public_id' = '$sessionId') OR (aggregate_type = 'learning_item' AND aggregate_id = '$sessionId');
DELETE FROM learning.item_completions WHERE chapter_item_id = '$sessionId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);
"@ | Out-Null
    if ($originalVerification) {
        foreach ($entry in $originalVerification.Split(',')) {
            $parts = $entry.Split(':')
            if ($parts.Count -eq 2) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $($parts[1]) WHERE id = '$($parts[0])'::uuid;" | Out-Null }
        }
    }
}
