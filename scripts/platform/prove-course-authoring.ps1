param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId, $roleId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$ownerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)
$courseId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json' }; if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $(if ($Body) { $Body } else { '{}' }) }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret; $outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,-94900001,'qa-course-author-$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT -94900002,'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_webinars_create';
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'course-author-$suffix@example.test','Formateur auteur runtime','active',true),
('$outsiderId'::uuid,'course-outsider-$suffix@example.test','Autre formateur runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $options = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/instructor/courses/options" -Cookie $ownerCookie; Assert-Status $options @(200) 'options'
    $privateDescription = "Contenu privé runtime $suffix jamais journalisé"
    $body = @{ type = 'course'; title = "Cours natif runtime $suffix"; summary = 'Résumé contrôlé du cours natif.'; description = $privateDescription; seo_description = 'Cours natif vérifié.'; category_id = ''; duration_minutes = 180; capacity = 25; access_days = 90; timezone = 'Africa/Johannesburg'; starts_at = $null; price_minor = 12500; currency = 'USD'; thumbnail = ''; cover_image = ''; private = $false; only_for_students = $false; certificate = $true; support = $true; forum = $true; downloadable = $false; waitlist = $true } | ConvertTo-Json -Compress
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/instructor/courses" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $body; Assert-Status $created @(201) 'create'
    $courseId = [string]$created.Payload.data.course.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/instructor/courses" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $body; Assert-Status $replayed @(200) 'create replay'
    $editor = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/instructor/courses/$courseId/editor" -Cookie $ownerCookie; Assert-Status $editor @(200) 'editor'
    $outsider = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/instructor/courses/$courseId/editor" -Cookie $outsiderCookie
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/courses/$courseId/edit" -Headers @{ Cookie = $ownerCookie }

    $updatedBody = ($body | ConvertFrom-Json); $updatedBody.title = "Cours natif modifié $suffix"; $updatedBody.summary = 'Résumé modifié sans rechargement.'
    $updated = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/instructor/courses/$courseId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($updatedBody | ConvertTo-Json -Compress); Assert-Status $updated @(200) 'update'
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/instructor/courses/$courseId/submit" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()); Assert-Status $submitted @(200) 'submit'
    $locked = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/instructor/courses/$courseId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($updatedBody | ConvertTo-Json -Compress)
    $proof = Invoke-Database "SELECT (SELECT count(*) FROM learning.courses WHERE id='$courseId'::uuid AND legacy_id IS NULL AND status='pending')::text||'|'||(SELECT count(*) FROM learning.course_translations WHERE course_id='$courseId'::uuid AND legacy_id IS NULL)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND changes::text LIKE '%$privateDescription%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId' AND (payload::text LIKE '%$privateDescription%' OR metadata::text LIKE '%$privateDescription%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId')::text;" -Scalar

    [ordered]@{
        options_status = $options.Status; option_types = @($options.Payload.data.types).Count; create_status = $created.Status; created_as_draft = [string]$created.Payload.data.course.status -eq 'is_draft'
        replay_status = $replayed.Status; replay_reused = [bool]$replayed.Payload.data.reused; editor_status = $editor.Status; outsider_status = $outsider.Status
        page_status = [int]$page.StatusCode; page_renders_editor = $page.Content.Contains('Modifier le cours') -and $page.Content.Contains("Cours natif runtime $suffix")
        update_status = $updated.Status; updated_title = [string]$updated.Payload.data.course.title; submit_status = $submitted.Status; submitted_status = [string]$submitted.Payload.data.course.status
        pending_update_status = $locked.Status; mutation_cache_private = $updated.CacheControl -match 'private' -and $updated.CacheControl -match 'no-store'
        persistence_audit_outbox = $proof; native_private_audited = $proof -eq '1|1|0|0|3|3'
    } | ConvertTo-Json -Depth 5
}
finally {
    if ($courseId) {
        Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id='$courseId'; DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM learning.courses WHERE id='$courseId'::uuid;" | Out-Null
    }
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
