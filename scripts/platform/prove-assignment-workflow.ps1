param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$unrelatedId = '75f47867-7aa6-4718-9fcf-117d5a984c61'
$courseId = 'a1600000-0000-4000-8000-000000000001'
$chapterId = 'a1600000-0000-4000-8000-000000000002'
$assignmentId = 'a1600000-0000-4000-8000-000000000003'
$learnerSessionId = 'a1600000-0000-4000-8000-000000000011'
$instructorSessionId = 'a1600000-0000-4000-8000-000000000012'
$unrelatedSessionId = 'a1600000-0000-4000-8000-000000000013'
$submissionKey = 'a1600000-0000-4000-8000-000000000021'
$gradeKey = 'a1600000-0000-4000-8000-000000000022'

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
    if ($LASTEXITCODE -ne 0) { throw "PostgreSQL command failed." }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$instructorSession = New-SessionSecret
$instructorCsrf = New-SessionSecret
$unrelatedSession = New-SessionSecret
$unrelatedCsrf = New-SessionSecret
$attemptId = $null
$storedRelativePath = $null
$privateRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..\storage\app\v3-private'))

try {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'assignment_attempt'
  AND resource_public_id IN (SELECT id::text FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'assignment_attempt'
  AND aggregate_id IN (SELECT id::text FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid);
DELETE FROM learning.item_completions WHERE chapter_item_id = '$assignmentId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);

UPDATE identity.accounts SET contact_verified = true
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid, '$unrelatedId'::uuid);

INSERT INTO learning.courses (
    id, legacy_id, creator_id, teacher_id, slug, type, status,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES (
    '$courseId'::uuid, -9160001, '$instructorId'::uuid, '$instructorId'::uuid,
    'qa-assignment-runtime', 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9160001, '$courseId'::uuid, 'fr', 'Contrôle devoir React', 'Parcours temporaire de validation.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9160002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9160002, '$chapterId'::uuid, 'fr', 'Évaluation');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$assignmentId'::uuid, -9160003, '$chapterId'::uuid, '$instructorId'::uuid, 'assignment', -9160003, CURRENT_TIMESTAMP);
INSERT INTO learning.assignments (
    chapter_item_id, legacy_id, creator_id, status, grade, pass_grade,
    attempt_limit, deadline_days, access_after_days, created_at
) VALUES ('$assignmentId'::uuid, -9160003, '$instructorId'::uuid, 'active', 20, 12, 3, 7, 0, CURRENT_TIMESTAMP);
INSERT INTO learning.assignment_translations (legacy_id, chapter_item_id, locale, title, description)
VALUES (-9160003, '$assignmentId'::uuid, 'fr', 'Étude de cas', '<p>Présentez une solution argumentée.</p>');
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
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$unrelatedSessionId'::uuid, '$unrelatedId'::uuid,
       decode('$($unrelatedSession.Hash)', 'hex'), decode('$($unrelatedCsrf.Hash)', 'hex'),
       auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$unrelatedId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $instructorCookie = "lms_session_v3=$($instructorSession.Raw); lms_csrf_v3=$($instructorCsrf.Raw)"
    $unrelatedCookie = "lms_session_v3=$($unrelatedSession.Raw); lms_csrf_v3=$($unrelatedCsrf.Raw)"
    $assignmentUrl = "$WebBaseUrl/api/v3/learning/course/qa-assignment-runtime/assignments/$assignmentId"

    $initial = Invoke-RestMethod -Uri $assignmentUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-assignment-runtime/learning" -Headers @{ Cookie = $learnerCookie }
    $fileBytes = [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`nprivate runtime assignment proof`n%%EOF")
    function Send-MultipartSubmission {
        $multipart = [Net.Http.MultipartFormDataContent]::new()
        $multipart.Add([Net.Http.StringContent]::new('Voici mon étude de cas complète.'), 'message')
        $multipart.Add([Net.Http.StringContent]::new('Rapport privé de validation'), 'file_title')
        $file = [Net.Http.ByteArrayContent]::new($fileBytes)
        $file.Headers.ContentType = [Net.Http.Headers.MediaTypeHeaderValue]::new('application/pdf')
        $multipart.Add($file, 'attachment', 'preuve-runtime.pdf')
        $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Post, "$assignmentUrl/submissions")
        $request.Content = $multipart
        $request.Headers.Add('Cookie', $learnerCookie)
        $request.Headers.Add('X-CSRF-Token', $learnerCsrf.Raw)
        $request.Headers.Add('Idempotency-Key', $submissionKey)
        $response = ([Net.Http.HttpClient]::new()).SendAsync($request).GetAwaiter().GetResult()
        $payload = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json
        if (-not $response.IsSuccessStatusCode) { throw "Multipart submission failed: $($response.StatusCode) $($payload | ConvertTo-Json -Depth 8 -Compress)" }
        return $payload
    }
    $submitted = Send-MultipartSubmission
    $replayed = Send-MultipartSubmission
    $attemptId = $submitted.data.attempt_public_id
    $attachment = $submitted.data.messages | Where-Object { $_.attachment_ready } | Select-Object -First 1
    if (-not $attachment) { throw 'The submitted private attachment is absent from the assignment response.' }
    $downloadUrl = "$WebBaseUrl$($attachment.attachment_download_path)"
    $learnerDownload = Invoke-WebRequest -UseBasicParsing -Uri $downloadUrl -Headers @{ Cookie = $learnerCookie }
    $instructorDownload = Invoke-WebRequest -UseBasicParsing -Uri $downloadUrl -Headers @{ Cookie = $instructorCookie }
    try { Invoke-WebRequest -UseBasicParsing -Uri $downloadUrl -ErrorAction Stop | Out-Null; $anonymousStatus = 200 } catch { $anonymousStatus = [int]$_.Exception.Response.StatusCode }
    try { Invoke-WebRequest -UseBasicParsing -Uri $downloadUrl -Headers @{ Cookie = $unrelatedCookie } -ErrorAction Stop | Out-Null; $unrelatedStatus = 200 } catch { $unrelatedStatus = [int]$_.Exception.Response.StatusCode }
    $storedRelativePath = Invoke-Database "SELECT storage_path FROM learning.assignment_messages WHERE id = '$($attachment.public_id)'::uuid;" -Scalar
    $storedDisk = Invoke-Database "SELECT storage_disk FROM learning.assignment_messages WHERE id = '$($attachment.public_id)'::uuid;" -Scalar
    $storedChecksum = Invoke-Database "SELECT checksum_sha256 FROM learning.assignment_messages WHERE id = '$($attachment.public_id)'::uuid;" -Scalar
    $queue = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/instructor/assignments/reviews?status=pending&search=Étude" -Headers @{ Cookie = $instructorCookie; Accept = 'application/json' }
    $instructorPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/assignments/reviews?status=pending" -Headers @{ Cookie = $instructorCookie }
    $graded = Invoke-RestMethod -Method Post -Uri "$WebBaseUrl/api/v3/instructor/assignments/$assignmentId/attempts/$attemptId/grade" -Headers @{
        Cookie = $instructorCookie
        'X-CSRF-Token' = $instructorCsrf.Raw
        'Idempotency-Key' = $gradeKey
    } -ContentType 'application/json' -Body (@{ grade = 15; feedback = 'Travail validé par le formateur.' } | ConvertTo-Json)
    $final = Invoke-RestMethod -Uri $assignmentUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }

    [pscustomobject]@{
        page_status = $page.StatusCode
        page_contains_workspace = $page.Content.Contains('Chargement du devoir')
        initial_status = $initial.data.status
        submitted_status = $submitted.data.status
        replay_attempts_used = $replayed.data.attempts_used
        replay_message_count = $replayed.data.messages.Count
        attachment_name = $attachment.attachment_name
        attachment_ready = $attachment.attachment_ready
        attachment_path_hidden = -not (($submitted | ConvertTo-Json -Depth 10 -Compress).Contains($storedRelativePath))
        storage_disk = $storedDisk
        checksum_matches = $storedChecksum -eq ([Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($fileBytes)).ToLowerInvariant())
        learner_download_status = $learnerDownload.StatusCode
        learner_download_matches = [Text.Encoding]::ASCII.GetString($learnerDownload.Content) -eq [Text.Encoding]::ASCII.GetString($fileBytes)
        instructor_download_status = $instructorDownload.StatusCode
        anonymous_download_status = $anonymousStatus
        unrelated_download_status = $unrelatedStatus
        queue_total = $queue.meta.pagination.total
        instructor_page_status = $instructorPage.StatusCode
        instructor_page_contains_copy = $instructorPage.Content.Contains('Étude de cas')
        final_status = $final.data.status
        final_grade = $final.data.grade
        final_messages = $final.data.messages.Count
        progress_percent = $final.data.progress.progress_percent
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events
WHERE resource_type = 'assignment_attempt'
  AND resource_public_id IN (SELECT id::text FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid);
DELETE FROM platform.outbox_events
WHERE aggregate_type = 'assignment_attempt'
  AND aggregate_id IN (SELECT id::text FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid);
DELETE FROM learning.item_completions WHERE chapter_item_id = '$assignmentId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = false
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid, '$unrelatedId'::uuid);
"@ | Out-Null
    if ($storedRelativePath) {
        $candidate = [IO.Path]::GetFullPath((Join-Path $privateRoot ($storedRelativePath -replace '/', [IO.Path]::DirectorySeparatorChar)))
        if (-not $candidate.StartsWith($privateRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
            throw 'Refusing to delete an assignment proof outside the private storage root.'
        }
        Remove-Item -LiteralPath $candidate -Force -ErrorAction SilentlyContinue
    }
}
