param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/tag-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId = 1..3 | ForEach-Object { [guid]::NewGuid().ToString() }
$keys = 1..10 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$tagId = ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw=$raw; Hash=([BitConverter]::ToString($digest)-replace'-','').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql,[switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='')
    $headers = @{ Accept='application/json' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }; if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try { $response=Invoke-WebRequest @request; $status=[int]$response.StatusCode; $raw=[string]$response.Content }
    catch { if (-not $_.Exception.Response) { throw }; $status=[int]$_.Exception.Response.StatusCode; $raw=if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' } }
    $payload=if ($raw) { $raw | ConvertFrom-Json } else { $null }; [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}
function New-TagBody([string]$Title,[long]$Version=0) {
    $body=[ordered]@{title=$Title}; if($Version-gt 0){$body.version=$Version}; $body|ConvertTo-Json -Compress
}

$session, $csrf = (New-SessionSecret), (New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceTag = $catalog.tables | Where-Object table -eq 'tags'
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'tag-admin-$suffix@example.test','Administrateur Tags QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_tags_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$roleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_tags_list','admin_tags_create','admin_tags_edit','admin_tags_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/tags"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/tags?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/tags" -Headers @{Cookie=$cookie}
    $createBody=New-TagBody "Innovation QA $suffix"
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/tags" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $tagId=[string]$created.Payload.data.tag.public_id; $createdVersion=[long]$created.Payload.data.tag.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/tags" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/tags" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-TagBody 'Autre tag QA')
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/tags?search=$suffix&page=1" -Cookie $cookie
    $detail=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie
    $updatedBody=New-TagBody "Innovation actualisée QA $suffix" $createdVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body $updatedBody
    $updatedVersion=[long]$updated.Payload.data.tag.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body $updatedBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body (New-TagBody 'Version périmée QA' $createdVersion)
    $courseId=Invoke-Database 'SELECT id::text FROM learning.courses ORDER BY id LIMIT 1;' -Scalar
    Invoke-Database "INSERT INTO content.course_tags(tag_id,course_id) VALUES('$tagId'::uuid,'$courseId'::uuid);" | Out-Null
    $usedDetail=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie
    $deleteUsed=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    Invoke-Database "DELETE FROM content.course_tags WHERE tag_id='$tagId'::uuid AND course_id='$courseId'::uuid;" | Out-Null
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/tags/$tagId" -Cookie $cookie
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='content_tag')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id='$tagId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id='$tagId' AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%innovation%' OR payload::text ILIKE '%secret%'))::text;" -Scalar
    $journalParts=$journal-split'\|'
    $legacyList=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/tags"|Out-String).Trim()-split'\|',2
    $legacyCreate=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/tags/create"|Out-String).Trim()-split'\|',2
    $legacyEdit=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/tags/1/edit"|Out-String).Trim()-split'\|',2
    $legacyDelete=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/tags/1/delete"|Out-String).Trim()-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        source_catalog_is_exact_and_empty=$catalog.exact_counts-and [long]$sourceTag.row_count-eq 0-and [string]$sourceTag.row_count_kind-eq'exact'
        migration_106_applied=$migrationVersion-ge 106
        anonymous_administration_rejected=$anonymous.Status-eq 401
        native_catalog_is_paginated=$initial.Status-eq 200-and $null-ne$initial.Payload.meta.pagination
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Tags de contenu')-and $page.Content.Contains('INDEXATION DES CONTENUS')
        creation_and_exact_replay_work=$created.Status-eq 201-and $createdVersion-eq 1-and [long]$created.Payload.data.tag.legacy_id-lt 0-and $createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.tag.public_id-eq$tagId
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        search_and_detail_are_native=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$detail.Payload.data.public_id-eq$tagId
        update_is_versioned_and_replay_safe=$updated.Status-eq 200-and $updatedVersion-eq 2-and $updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        assigned_tag_is_counted_and_protected=$usedDetail.Status-eq 200-and [int]$usedDetail.Payload.data.usage_count-eq 1-and $deleteUsed.Status-eq 409-and [string]$deleteUsed.Payload.error.code-eq'tag_in_use'
        deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.tag_id-eq$tagId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404
        audit_and_safe_outbox_are_complete=[int]$journalParts[0]-eq 3-and [int]$journalParts[1]-eq 3-and [int]$journalParts[2]-eq 0
        legacy_routes_redirect_without_get_mutations=[int]$legacyList[0]-eq 308-and [string]$legacyList[1]-eq"$WebBaseUrl/panel/admin/tags"-and [int]$legacyCreate[0]-eq 308-and [string]$legacyCreate[1]-eq"$WebBaseUrl/panel/admin/tags?mode=create"-and [int]$legacyEdit[0]-eq 308-and [string]$legacyEdit[1]-eq"$WebBaseUrl/panel/admin/tags?tag=1"-and [int]$legacyDelete[0]-eq 308-and [string]$legacyDelete[1]-eq"$WebBaseUrl/panel/admin/tags?tag=1"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;tag_public_id=$tagId;source_rows=[long]$sourceTag.row_count;created_version=$createdVersion;updated_version=$updatedVersion;audits=[int]$journalParts[0];outbox_events=[int]$journalParts[1]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null; $report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant(); [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not$passed){exit 1}
}
finally {
    if($tagId){Invoke-Database "DELETE FROM content.course_tags WHERE tag_id='$tagId'::uuid; DELETE FROM content.tags WHERE id='$tagId'::uuid; DELETE FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id='$tagId';"|Out-Null}
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='content_tag'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
