param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$unrelatedId = '75f47867-7aa6-4718-9fcf-117d5a984c61'
$courseId = 'a2200000-0000-4000-8000-000000000001'
$chapterId = 'a2200000-0000-4000-8000-000000000002'
$itemId = 'a2200000-0000-4000-8000-000000000003'
$learnerSessionId = 'a2200000-0000-4000-8000-000000000011'
$unrelatedSessionId = 'a2200000-0000-4000-8000-000000000012'
$privateRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..\storage\app\v3-private'))
$trackedPaths = [Collections.Generic.List[string]]::new()
$noteId = $null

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

function Resolve-PrivatePath([string]$Relative) {
    $candidate = [IO.Path]::GetFullPath((Join-Path $privateRoot ($Relative -replace '/', [IO.Path]::DirectorySeparatorChar)))
    if (-not $candidate.StartsWith($privateRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Refusing to access a personal-note proof outside the private storage root.'
    }
    return $candidate
}

function Send-MultipartNote([string]$Body, [byte[]]$Bytes, [string]$Filename, [string]$Cookie, [string]$Csrf) {
    $multipart = [Net.Http.MultipartFormDataContent]::new()
    $multipart.Add([Net.Http.StringContent]::new($Body), 'body')
    $file = [Net.Http.ByteArrayContent]::new($Bytes)
    $file.Headers.ContentType = [Net.Http.Headers.MediaTypeHeaderValue]::new('application/pdf')
    $multipart.Add($file, 'attachment', $Filename)
    $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Put, "$WebBaseUrl/api/v3/learning/course/qa-personal-note-runtime/items/$itemId/note")
    $request.Content = $multipart
    $request.Headers.Add('Cookie', $Cookie)
    $request.Headers.Add('X-CSRF-Token', $Csrf)
    $client = [Net.Http.HttpClient]::new()
    try {
        $response = $client.SendAsync($request).GetAwaiter().GetResult()
        $payload = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json
        if (-not $response.IsSuccessStatusCode) { throw "Personal note multipart save failed: $($response.StatusCode) $($payload | ConvertTo-Json -Depth 8 -Compress)" }
        return $payload
    }
    finally { $client.Dispose() }
}

function Get-Binary([string]$Uri, [string]$Cookie = '') {
    $client = [Net.Http.HttpClient]::new()
    try {
        $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $Uri)
        if ($Cookie) { $request.Headers.Add('Cookie', $Cookie) }
        $response = $client.SendAsync($request).GetAwaiter().GetResult()
        [pscustomobject]@{ Status = [int]$response.StatusCode; Bytes = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult() }
    }
    finally { $client.Dispose() }
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$unrelatedSession = New-SessionSecret
$unrelatedCsrf = New-SessionSecret
$originalVerification = $null
$firstBytes = [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`nfirst private note proof`n%%EOF")
$secondBytes = [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`nsecond private note proof`n%%EOF")

try {
    $originalVerification = Invoke-Database "SELECT string_agg(id::text || ':' || contact_verified::text, ',' ORDER BY id::text) FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$unrelatedId'::uuid);" -Scalar
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'personal_note' AND context->>'item_public_id' = '$itemId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'personal_note' AND payload->>'item_public_id' = '$itemId';
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$unrelatedSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = true WHERE id IN ('$learnerId'::uuid, '$unrelatedId'::uuid);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9220001, '$instructorId'::uuid, '$instructorId'::uuid, 'qa-personal-note-runtime', 'course', 'active', 15, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9220001, '$courseId'::uuid, 'fr', 'Contrôle notes privées', 'Parcours temporaire de validation.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9220002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9220002, '$chapterId'::uuid, 'fr', 'Leçons');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$itemId'::uuid, -9220003, '$chapterId'::uuid, '$instructorId'::uuid, 'text_lesson', -9220003, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lessons (chapter_item_id, legacy_id, creator_id, status, created_at, updated_at)
VALUES ('$itemId'::uuid, -9220003, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lesson_translations (legacy_id, chapter_item_id, locale, title, content_html)
VALUES (-9220003, '$itemId'::uuid, 'fr', 'Leçon annotable', '<p>Contenu pédagogique de validation.</p>');
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$unrelatedSessionId'::uuid, '$unrelatedId'::uuid, decode('$($unrelatedSession.Hash)', 'hex'), decode('$($unrelatedCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$unrelatedId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $unrelatedCookie = "lms_session_v3=$($unrelatedSession.Raw); lms_csrf_v3=$($unrelatedCsrf.Raw)"
    $noteEndpoint = "$WebBaseUrl/api/v3/learning/course/qa-personal-note-runtime/items/$itemId/note"
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-personal-note-runtime/learning" -Headers @{ Cookie = $learnerCookie }
    try { Invoke-WebRequest -UseBasicParsing -Uri $noteEndpoint -Headers @{ Cookie = $learnerCookie } -ErrorAction Stop | Out-Null; $initialStatus = 200 } catch { $initialStatus = [int]$_.Exception.Response.StatusCode }

    $first = Send-MultipartNote -Body 'Mon premier rappel privé.' -Bytes $firstBytes -Filename 'premiere-note.pdf' -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $noteId = $first.data.public_id
    $firstPath = Invoke-Database "SELECT attachment_storage_path FROM learning.personal_notes WHERE id = '$noteId'::uuid;" -Scalar
    $trackedPaths.Add($firstPath)
    $firstAbsolute = Resolve-PrivatePath $firstPath
    $firstFileCreatedBeforeReplace = Test-Path -LiteralPath $firstAbsolute
    $firstDownload = Get-Binary -Uri "$WebBaseUrl$($first.data.attachment_download_path)" -Cookie $learnerCookie
    $anonymousDownload = Get-Binary -Uri "$WebBaseUrl$($first.data.attachment_download_path)"
    $unrelatedDownload = Get-Binary -Uri "$WebBaseUrl$($first.data.attachment_download_path)" -Cookie $unrelatedCookie
    $firstJSON = $first | ConvertTo-Json -Depth 8 -Compress

    $preserved = Invoke-RestMethod -Method Put -Uri $noteEndpoint -Headers @{ Cookie = $learnerCookie; 'X-CSRF-Token' = $learnerCsrf.Raw } -ContentType 'application/json' -Body (@{ body = 'Mon rappel enrichi sans remplacer le document.'; remove_attachment = $false } | ConvertTo-Json)
    $preservedPath = Invoke-Database "SELECT attachment_storage_path FROM learning.personal_notes WHERE id = '$noteId'::uuid;" -Scalar

    $second = Send-MultipartNote -Body 'Mon rappel final avec un nouveau document.' -Bytes $secondBytes -Filename 'seconde-note.pdf' -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $secondPath = Invoke-Database "SELECT attachment_storage_path FROM learning.personal_notes WHERE id = '$noteId'::uuid;" -Scalar
    $trackedPaths.Add($secondPath)
    $secondAbsolute = Resolve-PrivatePath $secondPath
    $secondDownload = Get-Binary -Uri "$WebBaseUrl$($second.data.attachment_download_path)" -Cookie $learnerCookie
    $oldFileRemovedAfterReplace = -not (Test-Path -LiteralPath $firstAbsolute)

    $deleteResponse = Invoke-RestMethod -Method Delete -Uri $noteEndpoint -Headers @{ Cookie = $learnerCookie; 'X-CSRF-Token' = $learnerCsrf.Raw }
    $secondFileRemovedAfterDelete = -not (Test-Path -LiteralPath $secondAbsolute)
    try { Invoke-WebRequest -UseBasicParsing -Uri $noteEndpoint -Headers @{ Cookie = $learnerCookie } -ErrorAction Stop | Out-Null; $afterDeleteStatus = 200 } catch { $afterDeleteStatus = [int]$_.Exception.Response.StatusCode }
    $eventCount = Invoke-Database "SELECT count(*) FROM platform.outbox_events WHERE aggregate_type = 'personal_note' AND aggregate_id = '$noteId';" -Scalar
    $auditCount = Invoke-Database "SELECT count(*) FROM platform.audit_events WHERE resource_type = 'personal_note' AND resource_public_id = '$noteId';" -Scalar

    [pscustomobject]@{
        page_status = $page.StatusCode
        page_contains_note_panel = $page.Content.Contains('Notes personnelles')
        initial_note_status = $initialStatus
        first_body = $first.data.body
        first_attachment_ready = $first.data.attachment_ready
        storage_path_hidden = -not $firstJSON.Contains($firstPath)
        storage_disk_hidden = -not $firstJSON.Contains('private_local')
        first_file_created = $firstFileCreatedBeforeReplace
        owner_download_status = $firstDownload.Status
        owner_download_matches = [Convert]::ToHexString($firstDownload.Bytes) -eq [Convert]::ToHexString($firstBytes)
        anonymous_download_status = $anonymousDownload.Status
        unrelated_download_status = $unrelatedDownload.Status
        json_update_preserved_attachment = $preserved.data.attachment_name -eq 'premiere-note.pdf' -and $preservedPath -eq $firstPath
        replacement_kept_same_note_id = $second.data.public_id -eq $noteId
        old_file_removed_after_replace = $oldFileRemovedAfterReplace
        replacement_download_status = $secondDownload.Status
        replacement_download_matches = [Convert]::ToHexString($secondDownload.Bytes) -eq [Convert]::ToHexString($secondBytes)
        delete_confirmed = $deleteResponse.data.deleted
        replacement_removed_after_delete = $secondFileRemovedAfterDelete
        after_delete_status = $afterDeleteStatus
        event_count = [int]$eventCount
        audit_count = [int]$auditCount
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'personal_note' AND (('$noteId' <> '' AND resource_public_id = '$noteId') OR context->>'item_public_id' = '$itemId');
DELETE FROM platform.outbox_events WHERE aggregate_type = 'personal_note' AND (('$noteId' <> '' AND aggregate_id = '$noteId') OR payload->>'item_public_id' = '$itemId');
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
    foreach ($relative in $trackedPaths) {
        if ($relative) { Remove-Item -LiteralPath (Resolve-PrivatePath $relative) -Force -ErrorAction SilentlyContinue }
    }
}
