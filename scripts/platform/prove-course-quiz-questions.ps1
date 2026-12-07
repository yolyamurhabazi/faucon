param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId, $roleId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$ownerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)
$privateMarker = "private-answer-runtime-$suffix"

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
function Find-Quiz($Response) { return @($Response.Payload.data.curriculum.chapters[0].items | Where-Object type -eq 'quiz')[0] }
function Find-Question($Response, [string]$Type) { return @((Find-Quiz $Response).questions | Where-Object type -eq $Type)[0] }

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"
$base = "$WebBaseUrl/api/v3/instructor/courses/$courseId/authoring"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,-95200001,'qa-quiz-questions-$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT -95200002,'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_webinars_create';
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'quiz-owner-$suffix@example.test','Formateur quiz runtime','active',true),
('$outsiderId'::uuid,'quiz-outsider-$suffix@example.test','Apprenant quiz runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,NULL,'$ownerId'::uuid,'$ownerId'::uuid,'quiz-runtime-$suffix','course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,'$courseId'::uuid,'fr','Cours quiz runtime $suffix');
"@ | Out-Null

    $chapter = Invoke-JsonRequest POST "$base/chapters" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) (@{ title = 'Évaluation native'; require_all_contents = $true } | ConvertTo-Json -Compress)
    Assert-Status $chapter @(201) 'create chapter'
    $chapterId = [string]$chapter.Payload.data.curriculum.chapters[0].public_id

    $quizBody = @{ title = 'Quiz questions runtime'; description = 'Évaluation contrôlée'; time_limit_minutes = 20; attempt_limit = 2; pass_mark = 4; total_mark = 10; expiry_days = 30; certificate_enabled = $true; randomize_questions = $false; display_question_count = 2; display_limited_questions = $false } | ConvertTo-Json -Compress
    $quiz = Invoke-JsonRequest POST "$base/chapters/$chapterId/quizzes" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $quizBody
    Assert-Status $quiz @(201) 'create quiz'
    $quizId = [string](Find-Quiz $quiz).public_id

    $multipleBody = @{ type = 'multiple'; title = 'Quelle réponse est correcte ?'; correct_text = ''; grade = 4; negative_grade = 1; image = ''; video = ''; answers = @(@{ title = $privateMarker; correct = $true; image = '' }, @{ title = 'Réponse B'; correct = $false; image = '' }, @{ title = 'Réponse C'; correct = $false; image = '' }) } | ConvertTo-Json -Depth 6 -Compress
    $multipleKey = [guid]::NewGuid().ToString()
    $multiple = Invoke-JsonRequest POST "$base/items/$quizId/questions" $ownerCookie $ownerCsrf.Raw $multipleKey $multipleBody
    Assert-Status $multiple @(201) 'create multiple question'
    $multipleReplay = Invoke-JsonRequest POST "$base/items/$quizId/questions" $ownerCookie $ownerCsrf.Raw $multipleKey $multipleBody
    Assert-Status $multipleReplay @(200) 'replay multiple question'
    $multipleId = [string](Find-Question $multiple 'multiple').public_id

    $descriptiveBody = @{ type = 'descriptive'; title = 'Expliquez votre raisonnement'; correct_text = $privateMarker; grade = 2; negative_grade = 0; image = ''; video = ''; answers = @() } | ConvertTo-Json -Depth 5 -Compress
    $descriptive = Invoke-JsonRequest POST "$base/items/$quizId/questions" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $descriptiveBody
    Assert-Status $descriptive @(201) 'create descriptive question'
    $descriptiveId = [string](Find-Question $descriptive 'descriptive').public_id

    $reorder = Invoke-JsonRequest POST "$base/items/$quizId/questions/reorder" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) (@{ question_id = $descriptiveId; direction = 'up' } | ConvertTo-Json -Compress)
    Assert-Status $reorder @(200) 'reorder question'
    $multipleUpdate = ($multipleBody | ConvertFrom-Json); $multipleUpdate.title = 'Quelle réponse est validée ?'
    $updated = Invoke-JsonRequest PATCH "$base/items/$quizId/questions/$multipleId" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($multipleUpdate | ConvertTo-Json -Depth 6 -Compress)
    Assert-Status $updated @(200) 'update question'

    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/courses/$courseId/edit" -Headers @{ Cookie = $ownerCookie }
    $outsider = Invoke-JsonRequest GET "$base/curriculum" $outsiderCookie
    Invoke-Database "INSERT INTO learning.quiz_attempts(legacy_id,quiz_item_id,account_id,status,user_grade,submitted_at,attempt_number,started_at,completed_at) VALUES(NULL,'$quizId'::uuid,'$outsiderId'::uuid,'passed',6,CURRENT_TIMESTAMP,1,CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP);" | Out-Null
    $lockedUpdate = Invoke-JsonRequest PATCH "$base/items/$quizId/questions/$multipleId" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) ($multipleUpdate | ConvertTo-Json -Depth 6 -Compress)
    $lockedDelete = Invoke-JsonRequest DELETE "$base/items/$quizId/questions/$descriptiveId" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())
    Invoke-Database "DELETE FROM learning.quiz_attempts WHERE account_id='$outsiderId'::uuid AND quiz_item_id='$quizId'::uuid;" | Out-Null
    $archive = Invoke-JsonRequest DELETE "$base/items/$quizId/questions/$descriptiveId" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())
    Assert-Status $archive @(200) 'archive question'

    $proof = Invoke-Database "SELECT (SELECT count(*) FROM learning.quiz_questions WHERE quiz_item_id='$quizId'::uuid)::text||'|'||(SELECT count(*) FROM learning.quiz_answers answer JOIN learning.quiz_questions question ON question.id=answer.question_id WHERE question.quiz_item_id='$quizId'::uuid)::text||'|'||(SELECT total_mark::text FROM learning.quizzes WHERE chapter_item_id='$quizId'::uuid)||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND changes::text LIKE '%$privateMarker%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId' AND (payload::text LIKE '%$privateMarker%' OR metadata::text LIKE '%$privateMarker%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId')::text;" -Scalar
    $parts = $proof.Split('|')

    [ordered]@{
        create_statuses = @($multiple.Status, $descriptive.Status)
        replay_status = $multipleReplay.Status
        replay_reused = [bool]$multipleReplay.Payload.data.reused
        update_status = $updated.Status
        reorder_status = $reorder.Status
        page_status = [int]$page.StatusCode
        page_renders_questions = $page.Content.Contains('Quelle réponse est validée ?') -and $page.Content.Contains('Expliquez votre raisonnement')
        outsider_status = $outsider.Status
        locked_statuses = @($lockedUpdate.Status, $lockedDelete.Status)
        archive_status = $archive.Status
        mutation_cache_private = $updated.CacheControl -match 'private' -and $updated.CacheControl -match 'no-store'
        persistence_audit_outbox = $proof
        native_private_safe = $parts.Count -eq 7 -and $parts[0] -eq '1' -and $parts[1] -eq '3' -and [decimal]$parts[2] -eq 4 -and $parts[3] -eq '0' -and $parts[4] -eq '0' -and $parts[5] -eq '7' -and $parts[6] -eq '7'
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database "DELETE FROM learning.quiz_attempts WHERE account_id='$outsiderId'::uuid; DELETE FROM platform.outbox_events WHERE aggregate_id='$courseId'; DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM learning.courses WHERE id='$courseId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
