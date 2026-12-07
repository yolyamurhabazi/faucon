param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId, $roleId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$ownerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)
$privateContent = "Contenu pédagogique privé runtime $suffix"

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

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"
$base = "$WebBaseUrl/api/v3/instructor/courses/$courseId/authoring"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,-95000001,'qa-curriculum-$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT -95000002,'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_webinars_create';
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'curriculum-owner-$suffix@example.test','Formateur programme runtime','active',true),
('$outsiderId'::uuid,'curriculum-outsider-$suffix@example.test','Formateur externe runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,NULL,'$ownerId'::uuid,'$ownerId'::uuid,'programme-runtime-$suffix','course','is_draft',90,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary,description)
VALUES(NULL,'$courseId'::uuid,'fr','Cours programme runtime $suffix','Résumé du programme runtime','Description de test du programme.');
"@ | Out-Null

    $chapterBody = @{ title = 'Fondations runtime'; require_all_contents = $true } | ConvertTo-Json -Compress
    $chapterKey = [guid]::NewGuid().ToString()
    $chapterOne = Invoke-JsonRequest -Method POST -Uri "$base/chapters" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $chapterKey -Body $chapterBody
    Assert-Status $chapterOne @(201) 'create first chapter'
    $chapterOneId = [string]$chapterOne.Payload.data.curriculum.chapters[0].public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$base/chapters" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $chapterKey -Body $chapterBody
    Assert-Status $replayed @(200) 'replay first chapter'

    $chapterTwo = Invoke-JsonRequest -Method POST -Uri "$base/chapters" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ title = 'Pratique runtime'; require_all_contents = $false } | ConvertTo-Json -Compress)
    Assert-Status $chapterTwo @(201) 'create second chapter'
    $chapterTwoId = [string]$chapterTwo.Payload.data.curriculum.chapters[1].public_id
    $chapterOrder = Invoke-JsonRequest -Method POST -Uri "$base/curriculum/reorder" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ resource_type = 'chapter'; resource_id = $chapterTwoId; direction = 'up' } | ConvertTo-Json -Compress)
    Assert-Status $chapterOrder @(200) 'reorder chapter'

    $lessonOneBody = @{ title = 'Leçon confidentielle runtime'; summary = 'Résumé réservé au formateur.'; content = $privateContent; accessibility = 'paid'; study_time_minutes = 25; access_after_days = 1; check_previous_parts = $true; image = '' } | ConvertTo-Json -Compress
    $lessonOne = Invoke-JsonRequest -Method POST -Uri "$base/chapters/$chapterOneId/text-lessons" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $lessonOneBody
    Assert-Status $lessonOne @(201) 'create first lesson'
    $lessonOneId = [string]($lessonOne.Payload.data.curriculum.chapters | Where-Object public_id -eq $chapterOneId).items[0].public_id
    $lessonTwo = Invoke-JsonRequest -Method POST -Uri "$base/chapters/$chapterOneId/text-lessons" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ title = 'Exercice guidé runtime'; summary = ''; content = 'Consigne runtime'; accessibility = 'free'; study_time_minutes = 10; access_after_days = 0; check_previous_parts = $false; image = '' } | ConvertTo-Json -Compress)
    Assert-Status $lessonTwo @(201) 'create second lesson'
    $chapterAfterLessons = $lessonTwo.Payload.data.curriculum.chapters | Where-Object public_id -eq $chapterOneId
    $lessonTwoId = [string]$chapterAfterLessons.items[1].public_id
    $itemOrder = Invoke-JsonRequest -Method POST -Uri "$base/curriculum/reorder" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ resource_type = 'item'; resource_id = $lessonTwoId; direction = 'up' } | ConvertTo-Json -Compress)
    Assert-Status $itemOrder @(200) 'reorder lesson'

    $updatedLessonBody = ($lessonOneBody | ConvertFrom-Json)
    $updatedLessonBody.title = 'Leçon modifiée runtime'
    $updatedLesson = Invoke-JsonRequest -Method PATCH -Uri "$base/items/$lessonOneId/text-lesson" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($updatedLessonBody | ConvertTo-Json -Compress)
    Assert-Status $updatedLesson @(200) 'update lesson'

    $ownerRead = Invoke-JsonRequest -Method GET -Uri "$base/curriculum" -Cookie $ownerCookie
    Assert-Status $ownerRead @(200) 'owner curriculum'
    $outsiderRead = Invoke-JsonRequest -Method GET -Uri "$base/curriculum" -Cookie $outsiderCookie
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/courses/$courseId/edit" -Headers @{ Cookie = $ownerCookie }

    $archivedLesson = Invoke-JsonRequest -Method DELETE -Uri "$base/items/$lessonOneId/text-lesson" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $archivedLesson @(200) 'archive lesson'
    $archivedChapter = Invoke-JsonRequest -Method DELETE -Uri "$base/chapters/$chapterTwoId" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $archivedChapter @(200) 'archive chapter'

    Invoke-Database "UPDATE learning.courses SET status='pending', updated_at=CURRENT_TIMESTAMP WHERE id='$courseId'::uuid;" | Out-Null
    $locked = Invoke-JsonRequest -Method POST -Uri "$base/chapters" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ title = 'Chapitre interdit'; require_all_contents = $false } | ConvertTo-Json -Compress)
    $proof = Invoke-Database "SELECT (SELECT count(*) FROM learning.chapters WHERE course_id='$courseId'::uuid AND legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND item.legacy_id IS NULL AND item.item_legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM learning.text_lessons lesson JOIN learning.chapter_items item ON item.id=lesson.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND lesson.legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND changes::text LIKE '%$privateContent%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId' AND (payload::text LIKE '%$privateContent%' OR metadata::text LIKE '%$privateContent%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId')::text;" -Scalar

    [ordered]@{
        create_chapter_status = $chapterOne.Status
        replay_status = $replayed.Status
        replay_reused = [bool]$replayed.Payload.data.reused
        chapter_reorder_status = $chapterOrder.Status
        chapter_reordered = [string]$chapterOrder.Payload.data.curriculum.chapters[0].public_id -eq $chapterTwoId
        create_lessons_status = @($lessonOne.Status, $lessonTwo.Status)
        item_reorder_status = $itemOrder.Status
        item_reordered = [string](($itemOrder.Payload.data.curriculum.chapters | Where-Object public_id -eq $chapterOneId).items[0].public_id) -eq $lessonTwoId
        update_lesson_status = $updatedLesson.Status
        owner_read_status = $ownerRead.Status
        outsider_read_status = $outsiderRead.Status
        page_status = [int]$page.StatusCode
        page_renders_curriculum = $page.Content.Contains('Programme du cours') -and $page.Content.Contains('Leçon modifiée runtime')
        archive_statuses = @($archivedLesson.Status, $archivedChapter.Status)
        locked_status = $locked.Status
        mutation_cache_private = $updatedLesson.CacheControl -match 'private' -and $updatedLesson.CacheControl -match 'no-store'
        persistence_audit_outbox = $proof
        native_private_safe = $proof -eq '2|2|2|0|0|9|9'
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id='$courseId'; DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM learning.courses WHERE id='$courseId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
