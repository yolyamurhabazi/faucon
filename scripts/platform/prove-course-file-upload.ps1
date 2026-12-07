param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$privateRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..\storage\app\v3-private'))
$fixture = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..\output\pdf\learner-demo-portfolio.pdf'))
$ownerId, $outsiderId, $roleId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$ownerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)
$privateMarker = "private-upload-runtime-$suffix"
$storedPath = ''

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
    if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -in @('POST', 'PATCH')) { $request.ContentType = 'application/json'; $request.Body = $(if ($Body) { $Body } else { '{}' }) }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Invoke-Upload([string]$Uri, [string]$Cookie, [string]$Csrf, [string]$Key, [string]$Title) {
    $headers = @{ Accept = 'application/json'; Cookie = $Cookie; 'X-CSRF-Token' = $Csrf; 'Idempotency-Key' = $Key }
    $form = @{ title = $Title; description = 'Document pédagogique protégé'; accessibility = 'paid'; downloadable = 'true'; online_viewer = 'true'; access_after_days = '1'; check_previous_parts = 'true'; file = Get-Item -LiteralPath $fixture }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method POST -Uri $Uri -Headers $headers -Form $form
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }
function Find-File($Response) { return @($Response.Payload.data.curriculum.chapters[0].items | Where-Object type -eq 'file')[0] }

if (-not (Test-Path -LiteralPath $fixture -PathType Leaf)) { throw "PDF fixture not found: $fixture" }
$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"
$base = "$WebBaseUrl/api/v3/instructor/courses/$courseId/authoring"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,-95300001,'qa-course-upload-$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT -95300002,'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_webinars_create';
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'upload-owner-$suffix@example.test','Formateur fichier runtime','active',true),
('$outsiderId'::uuid,'upload-outsider-$suffix@example.test','Utilisateur externe runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,NULL,'$ownerId'::uuid,'$ownerId'::uuid,'course-upload-$suffix','course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,'$courseId'::uuid,'fr','Cours fichier privé $suffix');
"@ | Out-Null

    $chapter = Invoke-JsonRequest POST "$base/chapters" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) (@{ title = 'Fichiers privés'; require_all_contents = $true } | ConvertTo-Json -Compress)
    Assert-Status $chapter @(201) 'create chapter'
    $chapterId = [string]$chapter.Payload.data.curriculum.chapters[0].public_id
    $uploadKey = [guid]::NewGuid().ToString()
    $upload = Invoke-Upload "$base/chapters/$chapterId/file-uploads" $ownerCookie $ownerCsrf.Raw $uploadKey "Guide privé $privateMarker"
    Assert-Status $upload @(201) 'upload course file'
    $replay = Invoke-Upload "$base/chapters/$chapterId/file-uploads" $ownerCookie $ownerCsrf.Raw $uploadKey "Guide privé $privateMarker"
    Assert-Status $replay @(200) 'replay course file upload'
    $file = Find-File $upload
    $fileId = [string]$file.public_id
    $storedPath = Invoke-Database "SELECT storage_path FROM learning.course_files WHERE chapter_item_id='$fileId'::uuid;" -Scalar

    $updateBody = @{ title = 'Guide privé révisé'; description = 'Métadonnées sans remplacement'; accessibility = 'free'; downloadable = $true; online_viewer = $false; access_after_days = 0; check_previous_parts = $false } | ConvertTo-Json -Compress
    $updated = Invoke-JsonRequest PATCH "$base/items/$fileId/uploaded-file" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) $updateBody
    Assert-Status $updated @(200) 'update uploaded file metadata'
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/courses/$courseId/edit" -Headers @{ Cookie = $ownerCookie }
    $outsider = Invoke-JsonRequest GET "$base/curriculum" $outsiderCookie

    Invoke-Database "UPDATE learning.courses SET status='active' WHERE id='$courseId'::uuid;" | Out-Null
    $download = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/learning/course/$courseId/files/$fileId/download" -Headers @{ Cookie = $ownerCookie }
    if ([int]$download.StatusCode -ne 200) { throw "download course file returned $([int]$download.StatusCode)" }
    Invoke-Database "UPDATE learning.courses SET status='pending' WHERE id='$courseId'::uuid;" | Out-Null
    $locked = Invoke-Upload "$base/chapters/$chapterId/file-uploads" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString()) 'Fichier verrouillé'
    Assert-Status $locked @(409) 'locked course upload'
    Invoke-Database "UPDATE learning.courses SET status='is_draft' WHERE id='$courseId'::uuid;" | Out-Null
    $archive = Invoke-JsonRequest DELETE "$base/items/$fileId/file" $ownerCookie $ownerCsrf.Raw ([guid]::NewGuid().ToString())
    Assert-Status $archive @(200) 'archive uploaded file'

    $proof = Invoke-Database "SELECT (SELECT count(*) FROM learning.course_files resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid AND resource.legacy_id IS NULL)::text||'|'||(SELECT source_kind FROM learning.course_files WHERE chapter_item_id='$fileId'::uuid)||'|'||(SELECT scan_status FROM learning.course_files WHERE chapter_item_id='$fileId'::uuid)||'|'||(SELECT length(checksum_sha256) FROM learning.course_files WHERE chapter_item_id='$fileId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND changes::text LIKE '%$privateMarker%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId' AND (payload::text LIKE '%$privateMarker%' OR metadata::text LIKE '%$privateMarker%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$courseId')::text;" -Scalar

    [ordered]@{
        upload_status = $upload.Status
        replay_status = $replay.Status
        replay_reused = [bool]$replay.Payload.data.reused
        update_status = $updated.Status
        page_status = [int]$page.StatusCode
        page_renders_private_file = $page.Content.Contains('Guide privé révisé') -and $page.Content.Contains('learner-demo-portfolio.pdf')
        outsider_status = $outsider.Status
        download_status = [int]$download.StatusCode
        download_content_type = [string]$download.Headers['Content-Type']
        locked_status = $locked.Status
        archive_status = $archive.Status
        response_hides_storage = -not $upload.Raw.Contains('storage_path') -and -not $upload.Raw.Contains('course-files/')
        mutation_cache_private = $updated.CacheControl -match 'private' -and $updated.CacheControl -match 'no-store'
        persistence_audit_outbox = $proof
        native_private_safe = $proof -eq '1|private_local|ready|64|0|0|4|4'
    } | ConvertTo-Json -Depth 5
}
finally {
    if (-not $storedPath) {
        try { $storedPath = Invoke-Database "SELECT COALESCE((SELECT storage_path FROM learning.course_files resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id='$courseId'::uuid LIMIT 1),'');" -Scalar } catch { $storedPath = '' }
    }
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id='$courseId'; DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM learning.courses WHERE id='$courseId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
    if ($storedPath) {
        $candidate = [IO.Path]::GetFullPath((Join-Path $privateRoot ($storedPath.Replace('/', [IO.Path]::DirectorySeparatorChar))))
        if ($candidate.StartsWith($privateRoot + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase) -and (Test-Path -LiteralPath $candidate -PathType Leaf)) { Remove-Item -LiteralPath $candidate -Force }
    }
}
