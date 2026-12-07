param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/course-file-delivery-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$unrelatedId = '75f47867-7aa6-4718-9fcf-117d5a984c61'
$courseId = 'a2000000-0000-4000-8000-000000000001'
$chapterId = 'a2000000-0000-4000-8000-000000000002'
$fileId = 'a2000000-0000-4000-8000-000000000003'
$lessonId = 'a2000000-0000-4000-8000-000000000004'
$learnerSessionId = 'a2000000-0000-4000-8000-000000000011'
$instructorSessionId = 'a2000000-0000-4000-8000-000000000012'
$unrelatedSessionId = 'a2000000-0000-4000-8000-000000000013'
$privateRoot = [IO.Path]::GetFullPath((Join-Path $root 'apps/backend/var/private'))
$storedRelativePath = 'qa/course-file-runtime.pdf'
$storedAbsolutePath = [IO.Path]::GetFullPath((Join-Path $privateRoot ($storedRelativePath -replace '/', [IO.Path]::DirectorySeparatorChar)))
$fileBytes = [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`nprivate runtime course resource`n%%EOF")
$checksum = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($fileBytes)).ToLowerInvariant()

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

function Get-BinaryResponse([string]$Uri, [string]$Cookie = '') {
    $client = [Net.Http.HttpClient]::new([Net.Http.HttpClientHandler]@{ AllowAutoRedirect = $false })
    try {
        $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $Uri)
        if ($Cookie) { $request.Headers.Add('Cookie', $Cookie) }
        $response = $client.SendAsync($request).GetAwaiter().GetResult()
        [pscustomobject]@{
            Status = [int]$response.StatusCode
            Bytes = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
            Location = if ($response.Headers.Location) { $response.Headers.Location.ToString() } else { $null }
            CacheControl = if ($response.Headers.CacheControl) { $response.Headers.CacheControl.ToString() } else { $null }
            ContentType = if ($response.Content.Headers.ContentType) { $response.Content.Headers.ContentType.ToString() } else { $null }
            NoSniff = if ($response.Headers.Contains('X-Content-Type-Options')) { ($response.Headers.GetValues('X-Content-Type-Options') -join ',') } else { $null }
        }
    }
    finally {
        $client.Dispose()
    }
}

if (-not $storedAbsolutePath.StartsWith($privateRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'The runtime proof path is outside the private storage root.'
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
DELETE FROM platform.audit_events WHERE resource_type = 'learning_item' AND resource_public_id = '$fileId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_item' AND aggregate_id = '$fileId';
DELETE FROM learning.item_completions WHERE chapter_item_id = '$fileId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);

UPDATE identity.accounts SET contact_verified = true
WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid, '$unrelatedId'::uuid);

INSERT INTO learning.courses (
    id, legacy_id, creator_id, teacher_id, slug, type, status,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES (
    '$courseId'::uuid, -9200001, '$instructorId'::uuid, '$instructorId'::uuid,
    'qa-course-file-runtime', 'course', 'active', 20, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9200001, '$courseId'::uuid, 'fr', 'Contrôle ressource privée', 'Parcours temporaire de validation.');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9200002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9200002, '$chapterId'::uuid, 'fr', 'Documents');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ('$fileId'::uuid, -9200003, '$chapterId'::uuid, '$instructorId'::uuid, 'file', -9200003, CURRENT_TIMESTAMP);
INSERT INTO learning.course_files (
    chapter_item_id, legacy_id, creator_id, accessibility, downloadable,
    source_kind, storage_disk, storage_path, original_name, mime_type,
    size_bytes, checksum_sha256, volume_label, file_type, scan_status, status
) VALUES (
    '$fileId'::uuid, -9200003, '$instructorId'::uuid, 'paid', true,
    'private_local', 'private_local', '$storedRelativePath', 'guide-runtime.pdf', 'application/pdf',
    $($fileBytes.Length), '$checksum', '$($fileBytes.Length) octets', 'PDF', 'ready', 'active'
);
INSERT INTO learning.course_file_translations (legacy_id, chapter_item_id, locale, title, description)
VALUES (-9200003, '$fileId'::uuid, 'fr', 'Guide privé de validation', 'Document de preuve protégé.');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, display_order, created_at)
VALUES ('$lessonId'::uuid, -9200004, '$chapterId'::uuid, '$instructorId'::uuid, 'text_lesson', -9200004, 2, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lessons (chapter_item_id, legacy_id, creator_id, accessibility, status, created_at, updated_at)
VALUES ('$lessonId'::uuid, -9200004, '$instructorId'::uuid, 'paid', 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.text_lesson_translations (legacy_id, chapter_item_id, locale, title, summary, content_html)
VALUES (-9200004, '$lessonId'::uuid, 'fr', 'Leçon historique contrôlée', 'Preuve de redirection.', '<p>Contenu pédagogique autorisé.</p>');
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

    New-Item -ItemType Directory -Path ([IO.Path]::GetDirectoryName($storedAbsolutePath)) -Force | Out-Null
    [IO.File]::WriteAllBytes($storedAbsolutePath, $fileBytes)

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $instructorCookie = "lms_session_v3=$($instructorSession.Raw); lms_csrf_v3=$($instructorCsrf.Raw)"
    $unrelatedCookie = "lms_session_v3=$($unrelatedSession.Raw); lms_csrf_v3=$($unrelatedCsrf.Raw)"
    $learningUrl = "$WebBaseUrl/api/v3/learning/course/qa-course-file-runtime"
    $downloadUrl = "$WebBaseUrl/api/v3/learning/course/qa-course-file-runtime/files/$fileId/download"
    $legacyDownloadUrl = "$WebBaseUrl/course/qa-course-file-runtime/file/-9200003/download"
    $legacyPlayUrl = "$WebBaseUrl/course/qa-course-file-runtime/file/-9200003/play"
    $legacyHtmlUrl = "$WebBaseUrl/course/qa-course-file-runtime/file/-9200003/showHtml"
    $legacyLessonUrl = "$WebBaseUrl/course/qa-course-file-runtime/lessons/-9200004/read"
    $legacyItemSequenceUrl = "$WebBaseUrl/course/learning/qa-course-file-runtime/itemSequenceContentInfo?type=file&item=-9200003"
    $legacyNoteFormUrl = "$WebBaseUrl/course/learning/qa-course-file-runtime/personal-note/get-form?item_id=-9200003&item_type=App%5CModels%5CFile"
    $legacyNoteDetailsUrl = "$WebBaseUrl/course/learning/qa-course-file-runtime/personal-note/get-details?item_id=-9200004&item_type=text_lesson"
    $legacyCompletedModalUrl = "$WebBaseUrl/course/qa-course-file-runtime/learning-status-completed-modal"

    $learning = Invoke-RestMethod -Uri $learningUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/qa-course-file-runtime/learning" -Headers @{ Cookie = $learnerCookie }
    $serializedLearning = $learning | ConvertTo-Json -Depth 12 -Compress
    $resource = $learning.data.chapters[0].items | Where-Object { $_.public_id -eq $fileId } | Select-Object -First 1

    $learnerDownload = Get-BinaryResponse -Uri $downloadUrl -Cookie $learnerCookie
    $instructorDownload = Get-BinaryResponse -Uri $downloadUrl -Cookie $instructorCookie
    $anonymousDownload = Get-BinaryResponse -Uri $downloadUrl
    $unrelatedDownload = Get-BinaryResponse -Uri $downloadUrl -Cookie $unrelatedCookie
    $legacyLearnerDownload = Get-BinaryResponse -Uri $legacyDownloadUrl -Cookie $learnerCookie
    $legacyAnonymousDownload = Get-BinaryResponse -Uri $legacyDownloadUrl
    $legacyUnrelatedDownload = Get-BinaryResponse -Uri $legacyDownloadUrl -Cookie $unrelatedCookie
    $legacyPlay = Get-BinaryResponse -Uri $legacyPlayUrl -Cookie $learnerCookie
    $legacyHtml = Get-BinaryResponse -Uri $legacyHtmlUrl -Cookie $learnerCookie
    $legacyLesson = Get-BinaryResponse -Uri $legacyLessonUrl -Cookie $learnerCookie
    $legacyItemSequence = Get-BinaryResponse -Uri $legacyItemSequenceUrl -Cookie $learnerCookie
    $legacyNoteForm = Get-BinaryResponse -Uri $legacyNoteFormUrl -Cookie $learnerCookie
    $legacyNoteDetails = Get-BinaryResponse -Uri $legacyNoteDetailsUrl -Cookie $learnerCookie
    $legacyCompletedModal = Get-BinaryResponse -Uri $legacyCompletedModalUrl -Cookie $learnerCookie
    $legacyPlayAnonymous = Get-BinaryResponse -Uri $legacyPlayUrl
    $legacyPlayUnrelated = Get-BinaryResponse -Uri $legacyPlayUrl -Cookie $unrelatedCookie
    $legacyItemSequenceAnonymous = Get-BinaryResponse -Uri $legacyItemSequenceUrl
    $legacyItemSequenceUnrelated = Get-BinaryResponse -Uri $legacyItemSequenceUrl -Cookie $unrelatedCookie

    $completed = Invoke-RestMethod -Method Put -Uri "$learningUrl/items/$fileId/completion" -Headers @{
        Cookie = $learnerCookie
        'X-CSRF-Token' = $learnerCsrf.Raw
    } -ContentType 'application/json' -Body (@{ completed = $true } | ConvertTo-Json)

    Invoke-Database "UPDATE learning.course_files SET access_after_days = 3 WHERE chapter_item_id = '$fileId'::uuid;" | Out-Null
    $delayed = Invoke-RestMethod -Uri $learningUrl -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $delayedResource = $delayed.data.chapters[0].items | Where-Object { $_.public_id -eq $fileId } | Select-Object -First 1
    $delayedDownload = Get-BinaryResponse -Uri $downloadUrl -Cookie $learnerCookie
    $instructorDelayedDownload = Get-BinaryResponse -Uri $downloadUrl -Cookie $instructorCookie

    $result = [ordered]@{
        page_status = $page.StatusCode
        page_contains_resource = $page.Content.Contains('Guide privé de validation')
        page_contains_download_action = $page.Content.Contains('Télécharger le fichier')
        api_title = $resource.title
        api_available = $resource.metadata.available
        api_controlled_path = $resource.metadata.download_path
        physical_path_hidden = -not $serializedLearning.Contains($storedRelativePath)
        storage_disk_hidden = -not $serializedLearning.Contains('private_local')
        learner_download_status = $learnerDownload.Status
        learner_download_matches = [Convert]::ToHexString($learnerDownload.Bytes) -eq [Convert]::ToHexString($fileBytes)
        instructor_download_status = $instructorDownload.Status
        anonymous_download_status = $anonymousDownload.Status
        unrelated_download_status = $unrelatedDownload.Status
        legacy_download_status = $legacyLearnerDownload.Status
        legacy_download_matches = [Convert]::ToHexString($legacyLearnerDownload.Bytes) -eq [Convert]::ToHexString($fileBytes)
        legacy_download_cache = $legacyLearnerDownload.CacheControl
        legacy_download_content_type = $legacyLearnerDownload.ContentType
        legacy_download_nosniff = $legacyLearnerDownload.NoSniff
        legacy_anonymous_status = $legacyAnonymousDownload.Status
        legacy_unrelated_status = $legacyUnrelatedDownload.Status
        legacy_play_status = $legacyPlay.Status
        legacy_play_location = $legacyPlay.Location
        legacy_html_status = $legacyHtml.Status
        legacy_html_location = $legacyHtml.Location
        legacy_lesson_status = $legacyLesson.Status
        legacy_lesson_location = $legacyLesson.Location
        legacy_item_sequence_status = $legacyItemSequence.Status
        legacy_item_sequence_location = $legacyItemSequence.Location
        legacy_note_form_status = $legacyNoteForm.Status
        legacy_note_form_location = $legacyNoteForm.Location
        legacy_note_details_status = $legacyNoteDetails.Status
        legacy_note_details_location = $legacyNoteDetails.Location
        legacy_completed_modal_status = $legacyCompletedModal.Status
        legacy_completed_modal_location = $legacyCompletedModal.Location
        legacy_play_anonymous_status = $legacyPlayAnonymous.Status
        legacy_play_anonymous_location = $legacyPlayAnonymous.Location
        legacy_play_unrelated_status = $legacyPlayUnrelated.Status
        legacy_item_sequence_anonymous_status = $legacyItemSequenceAnonymous.Status
        legacy_item_sequence_anonymous_location = $legacyItemSequenceAnonymous.Location
        legacy_item_sequence_unrelated_status = $legacyItemSequenceUnrelated.Status
        completion_progress = $completed.data.progress_percent
        completion_items = $completed.data.completed_items
        delayed_available = $delayedResource.metadata.available
        delayed_path_hidden = -not ($delayedResource.metadata.PSObject.Properties.Name -contains 'download_path')
        delayed_download_status = $delayedDownload.Status
        instructor_delay_bypass_status = $instructorDelayedDownload.Status
    }
    $assertions = [ordered]@{
        learning_page_native = $result.page_status -eq 200 -and $result.page_contains_resource -and $result.page_contains_download_action
        metadata_private = $result.api_available -and $result.physical_path_hidden -and $result.storage_disk_hidden
        canonical_download_authorized = $result.learner_download_status -eq 200 -and $result.learner_download_matches
        instructor_download_authorized = $result.instructor_download_status -eq 200
        anonymous_refused = $result.anonymous_download_status -eq 401
        unrelated_refused = $result.unrelated_download_status -in @(403, 404)
        legacy_route_authorized = $result.legacy_download_status -eq 200 -and $result.legacy_download_matches
        legacy_route_private_headers = $result.legacy_download_cache -match 'private' -and $result.legacy_download_cache -match 'no-store' -and $result.legacy_download_nosniff -eq 'nosniff'
        legacy_route_anonymous_refused = $result.legacy_anonymous_status -eq 401
        legacy_route_unrelated_refused = $result.legacy_unrelated_status -in @(403, 404)
        legacy_play_redirects_to_canonical_item = $result.legacy_play_status -eq 307 -and $result.legacy_play_location -match "/course/qa-course-file-runtime/learning\?item=$fileId$"
        legacy_html_redirects_to_canonical_item = $result.legacy_html_status -eq 307 -and $result.legacy_html_location -match "/course/qa-course-file-runtime/learning\?item=$fileId$"
        legacy_lesson_redirects_to_canonical_item = $result.legacy_lesson_status -eq 307 -and $result.legacy_lesson_location -match "/course/qa-course-file-runtime/learning\?item=$lessonId$"
        legacy_sequence_redirects_to_canonical_item = $result.legacy_item_sequence_status -eq 307 -and $result.legacy_item_sequence_location -match "/course/qa-course-file-runtime/learning\?item=$fileId$"
        legacy_note_form_redirects_to_canonical_item = $result.legacy_note_form_status -eq 307 -and $result.legacy_note_form_location -match "/course/qa-course-file-runtime/learning\?item=$fileId$"
        legacy_note_details_redirects_to_canonical_item = $result.legacy_note_details_status -eq 307 -and $result.legacy_note_details_location -match "/course/qa-course-file-runtime/learning\?item=$lessonId$"
        legacy_completion_modal_redirects_to_workspace = $result.legacy_completed_modal_status -eq 308 -and $result.legacy_completed_modal_location -match "/course/qa-course-file-runtime/learning$"
        legacy_interactive_anonymous_requires_login = $result.legacy_play_anonymous_status -eq 307 -and $result.legacy_play_anonymous_location -match '/login\?redirect='
        legacy_interactive_unrelated_refused = $result.legacy_play_unrelated_status -eq 404
        legacy_sequence_anonymous_requires_login = $result.legacy_item_sequence_anonymous_status -eq 307 -and $result.legacy_item_sequence_anonymous_location -match '/login\?redirect='
        legacy_sequence_unrelated_refused = $result.legacy_item_sequence_unrelated_status -eq 404
        completion_persisted = $result.completion_progress -eq 50 -and $result.completion_items -eq 1
        delayed_file_hidden = -not $result.delayed_available -and $result.delayed_path_hidden -and $result.delayed_download_status -eq 404
        owner_delay_bypass = $result.instructor_delay_bypass_status -eq 200
    }
    $failedAssertions = @($assertions.GetEnumerator() | Where-Object { -not $_.Value } | ForEach-Object Key)
    if ($failedAssertions.Count) { throw "Course file proof failed: $($failedAssertions -join ', ')." }

    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        passed = $true
        routes = @('/course/{slug}/file/{legacyId}/download', '/course/{slug}/file/{legacyId}/play', '/course/{slug}/file/{legacyId}/showHtml', '/course/{slug}/lessons/{legacyId}/read', '/course/learning/{slug}/itemSequenceContentInfo', '/course/learning/{slug}/personal-note/get-form', '/course/learning/{slug}/personal-note/get-details', '/course/{slug}/learning-status-completed-modal')
        authority = [ordered]@{ ui = 'nextjs'; business = 'go'; data = 'postgresql'; storage = 'private_local' }
        assertions = $assertions
        evidence = $result
    }
    $destination = if ([IO.Path]::IsPathRooted($ReportPath)) { $ReportPath } else { Join-Path $root $ReportPath }
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'learning_item' AND resource_public_id = '$fileId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_item' AND aggregate_id = '$fileId';
DELETE FROM learning.item_completions WHERE chapter_item_id = '$fileId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid, '$instructorSessionId'::uuid, '$unrelatedSessionId'::uuid);
"@ | Out-Null
    if ($originalVerification) {
        foreach ($entry in $originalVerification.Split(',')) {
            $parts = $entry.Split(':')
            if ($parts.Count -eq 2) {
                Invoke-Database "UPDATE identity.accounts SET contact_verified = $($parts[1]) WHERE id = '$($parts[0])'::uuid;" | Out-Null
            }
        }
    }
    Remove-Item -LiteralPath $storedAbsolutePath -Force -ErrorAction SilentlyContinue
}
