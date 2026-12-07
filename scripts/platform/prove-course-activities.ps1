param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId, $roleId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$ownerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)
$privateMarker = "private-activity-runtime-$suffix"

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -in @('POST', 'PATCH')) { $request.ContentType = 'application/json'; $request.Body = $(if ($Body) { $Body } else { '{}' }) }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }
function Find-Item($Response, [string]$Type) { return @($Response.Payload.data.curriculum.chapters[0].items | Where-Object type -eq $Type)[0] }

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"
$base = "$WebBaseUrl/api/v3/instructor/courses/$courseId/authoring"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,-95100001,'qa-activities-$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT -95100002,'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_webinars_create';
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'activities-owner-$suffix@example.test','Formateur activités runtime','active',true),
('$outsiderId'::uuid,'activities-outsider-$suffix@example.test','Formateur externe runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,NULL,'$ownerId'::uuid,'$ownerId'::uuid,'activities-runtime-$suffix','course','is_draft',90,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,'$courseId'::uuid,'fr','Cours activités runtime $suffix');
"@ | Out-Null

    $chapter = Invoke-JsonRequest POST "$base/chapters" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) (@{ title = 'Activités natives'; require_all_contents = $true } | ConvertTo-Json -Compress)
    Assert-Status $chapter @(201) 'create chapter'
    $chapterId = [string]$chapter.Payload.data.curriculum.chapters[0].public_id

    $fileBody = @{ title = 'Guide runtime'; description = $privateMarker; external_url = "https://docs.example.test/$privateMarker"; accessibility = 'paid'; downloadable = $true; online_viewer = $false; access_after_days = 1; check_previous_parts = $true } | ConvertTo-Json -Compress
    $fileKey = [guid]::NewGuid().ToString()
    $file = Invoke-JsonRequest POST "$base/chapters/$chapterId/files" $ownerCookie $ownerCsrf.Raw $fileKey $fileBody; Assert-Status $file @(201) 'create file'
    $fileReplay = Invoke-JsonRequest POST "$base/chapters/$chapterId/files" $ownerCookie $ownerCsrf.Raw $fileKey $fileBody; Assert-Status $fileReplay @(200) 'replay file'
    $fileId = [string](Find-Item $file 'file').public_id

    $sessionBody = @{ title = 'Direct runtime'; description = $privateMarker; provider = 'jitsi'; scheduled_at = '2026-10-12T08:00:00Z'; duration_minutes = 60; access_after_days = 0; check_previous_parts = $false; attendance_enabled = $true; extra_join_minutes = 15; join_before_minutes = 10; join_url = "https://meet.example.test/$privateMarker"; remove_join_url = $false } | ConvertTo-Json -Compress
    $session = Invoke-JsonRequest POST "$base/chapters/$chapterId/sessions" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $sessionBody; Assert-Status $session @(201) 'create session'
    $sessionId = [string](Find-Item $session 'session').public_id

    $quizBody = @{ title = 'Quiz runtime'; description = $privateMarker; time_limit_minutes = 30; attempt_limit = 2; pass_mark = 12; total_mark = 20; expiry_days = 30; certificate_enabled = $true; randomize_questions = $true; display_question_count = 5; display_limited_questions = $true } | ConvertTo-Json -Compress
    $quiz = Invoke-JsonRequest POST "$base/chapters/$chapterId/quizzes" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $quizBody; Assert-Status $quiz @(201) 'create quiz'
    $quizId = [string](Find-Item $quiz 'quiz').public_id

    $assignmentBody = @{ title = 'Devoir runtime'; description = $privateMarker; grade = 20; pass_grade = 10; attempt_limit = 2; deadline_days = 14; access_after_days = 2; check_previous_parts = $true } | ConvertTo-Json -Compress
    $assignment = Invoke-JsonRequest POST "$base/chapters/$chapterId/assignments" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $assignmentBody; Assert-Status $assignment @(201) 'create assignment'
    $assignmentId = [string](Find-Item $assignment 'assignment').public_id

    $fileUpdate = ($fileBody | ConvertFrom-Json); $fileUpdate.title = 'Guide modifié runtime'
    $fileUpdated = Invoke-JsonRequest PATCH "$base/items/$fileId/file" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($fileUpdate | ConvertTo-Json -Compress); Assert-Status $fileUpdated @(200) 'update file'
    $sessionUpdate = ($sessionBody | ConvertFrom-Json); $sessionUpdate.title = 'Direct modifié runtime'; $sessionUpdate.join_url = ''; $sessionUpdate.remove_join_url = $true
    $sessionUpdated = Invoke-JsonRequest PATCH "$base/items/$sessionId/session" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($sessionUpdate | ConvertTo-Json -Compress); Assert-Status $sessionUpdated @(200) 'update session'
    $quizUpdate = ($quizBody | ConvertFrom-Json); $quizUpdate.title = 'Quiz modifié runtime'
    $quizUpdated = Invoke-JsonRequest PATCH "$base/items/$quizId/quiz" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($quizUpdate | ConvertTo-Json -Compress); Assert-Status $quizUpdated @(200) 'update quiz'
    $assignmentUpdate = ($assignmentBody | ConvertFrom-Json); $assignmentUpdate.title = 'Devoir modifié runtime'
    $assignmentUpdated = Invoke-JsonRequest PATCH "$base/items/$assignmentId/assignment" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($assignmentUpdate | ConvertTo-Json -Compress); Assert-Status $assignmentUpdated @(200) 'update assignment'

    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/courses/$courseId/edit" -Headers @{ Cookie = $ownerCookie }
    $outsider = Invoke-JsonRequest GET "$base/curriculum" $outsiderCookie

    $archives = @(
        (Invoke-JsonRequest DELETE "$base/items/$fileId/file" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())),
        (Invoke-JsonRequest DELETE "$base/items/$sessionId/session" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())),
        (Invoke-JsonRequest DELETE "$base/items/$quizId/quiz" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())),
        (Invoke-JsonRequest DELETE "$base/items/$assignmentId/assignment" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()))
    )
    foreach ($archive in $archives) { Assert-Status $archive @(200) 'archive activity' }

    Invoke-Database "UPDATE learning.courses SET status='pending' WHERE id='$courseId'::uuid;" | Out-Null
    $locked = Invoke-JsonRequest POST "$base/chapters/$chapterId/assignments" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $assignmentBody
    $proof = Invoke-Database "SELECT (SELECT count(*) FROM learning.course_files resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND resource.legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM learning.live_sessions resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND resource.legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM learning.quizzes resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND resource.legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM learning.assignments resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND resource.legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND changes::text LIKE '%$privateMarker%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId' AND (payload::text LIKE '%$privateMarker%' OR metadata::text LIKE '%$privateMarker%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId')::text;" -Scalar

    [ordered]@{
        create_statuses = @($file.Status, $session.Status, $quiz.Status, $assignment.Status)
        replay_status = $fileReplay.Status
        replay_reused = [bool]$fileReplay.Payload.data.reused
        update_statuses = @($fileUpdated.Status, $sessionUpdated.Status, $quizUpdated.Status, $assignmentUpdated.Status)
        page_status = [int]$page.StatusCode
        page_renders_activities = $page.Content.Contains('Guide modifié runtime') -and $page.Content.Contains('Direct modifié runtime') -and $page.Content.Contains('Quiz modifié runtime') -and $page.Content.Contains('Devoir modifié runtime')
        outsider_status = $outsider.Status
        archive_statuses = @($archives | ForEach-Object Status)
        locked_status = $locked.Status
        mutation_cache_private = $assignmentUpdated.CacheControl -match 'private' -and $assignmentUpdated.CacheControl -match 'no-store'
        persistence_audit_outbox = $proof
        native_private_safe = $proof -eq '1|1|1|1|0|0|13|13'
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id='$courseId'; DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM learning.courses WHERE id='$courseId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
