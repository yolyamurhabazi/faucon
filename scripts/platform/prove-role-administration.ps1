param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/role-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $authorizationRoleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$roleCode = "qa_native_role_$suffix"
$createKey, $updateKey, $staleKey, $protectedKey, $usedKey, $deleteKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$createdRoleId = ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw=$raw; Hash=([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='')
    $headers=@{Accept='application/json'}; if($Cookie){$headers.Cookie=$Cookie};if($Csrf){$headers['X-CSRF-Token']=$Csrf};if($Key){$headers['Idempotency-Key']=$Key}
    $request=@{UseBasicParsing=$true;Method=$Method;Uri=$Uri;Headers=$headers};if($Body){$request.ContentType='application/json';$request.Body=$Body}
    try{$response=Invoke-WebRequest @request;$status=[int]$response.StatusCode;$raw=[string]$response.Content}
    catch{if(-not $_.Exception.Response){throw};$status=[int]$_.Exception.Response.StatusCode;if($_.ErrorDetails.Message){$raw=[string]$_.ErrorDetails.Message}elseif($_.Exception.Response -isnot [System.Net.Http.HttpResponseMessage]){$stream=$_.Exception.Response.GetResponseStream();$reader=New-Object IO.StreamReader($stream);try{$raw=$reader.ReadToEnd()}finally{$reader.Dispose();$stream.Dispose()}}else{$raw=''}}
    $payload=if($raw){$raw|ConvertFrom-Json}else{$null};[pscustomobject]@{Status=$status;Payload=$payload;Raw=$raw}
}
function New-RoleBody([string]$Code,[string]$Caption,[bool]$Administrator,[string[]]$PermissionIds,[long]$Version=0) {
    $body=[ordered]@{caption=$Caption;locale='fr';is_administrator=$Administrator;permission_ids=$PermissionIds}
    if($Version -gt 0){$body.version=$Version}else{$body=[ordered]@{code=$Code;caption=$Caption;locale='fr';is_administrator=$Administrator;permission_ids=$PermissionIds}}
    $body|ConvertTo-Json -Depth 5 -Compress
}

$session,$csrf=$(New-SessionSecret),$(New-SessionSecret)
$cookie="lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'role-admin-$suffix@example.test','Administrateur Rôles QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$authorizationRoleId'::uuid,$legacyId,'qa_roles_authority_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$authorizationRoleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_roles_list','admin_roles_create','admin_roles_edit','admin_roles_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$authorizationRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $permissionParts=(Invoke-Database "SELECT string_agg(id::text,'|' ORDER BY code) FROM (SELECT id,code FROM identity.permissions ORDER BY code LIMIT 2) selected;" -Scalar)-split '\|'
    $permissionIds=[string[]]@($permissionParts)
    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/roles"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/roles?page=1" -Cookie $cookie
    $catalog=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/role-permissions" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/roles" -Headers @{Cookie=$cookie}

    $createBody=New-RoleBody $roleCode "Rôle natif $suffix" $false $permissionIds
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/roles" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    $createdRoleId=[string]$created.Payload.data.role.public_id
    $createdVersion=[long]$created.Payload.data.role.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/roles" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    $conflictingCreate=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/roles" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body (New-RoleBody $roleCode 'Autre libellé' $false $permissionIds)
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/roles?search=$roleCode&page=1" -Cookie $cookie

    $updateBody=New-RoleBody '' 'Rôle natif modifié' $true @($permissionIds[0]) $createdVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody
    $updatedVersion=[long]$updated.Payload.data.role.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $staleKey -Body (New-RoleBody '' 'Version périmée' $false @($permissionIds[0]) $createdVersion)

    $adminRole=Invoke-Database "SELECT id::text||'|'||administration_version::text FROM identity.roles WHERE code='admin';" -Scalar
    $adminParts=$adminRole-split '\|'
    $protected=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/roles/$($adminParts[0])" -Cookie $cookie -Csrf $csrf.Raw -Key $protectedKey -Body (New-RoleBody '' 'Administrateur racine' $true @() ([long]$adminParts[1]))
    Invoke-Database "INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$createdRoleId'::uuid,false);" | Out-Null
    $inUse=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $usedKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    Invoke-Database "DELETE FROM identity.account_roles WHERE account_id='$adminId'::uuid AND role_id='$createdRoleId'::uuid;" | Out-Null
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/roles/$createdRoleId" -Cookie $cookie

    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='role' AND resource_public_id='$createdRoleId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='role' AND aggregate_id='$createdRoleId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='role' AND aggregate_id='$createdRoleId' AND (payload::text ILIKE '%caption%' OR payload::text ILIKE '%permission%'))::text;" -Scalar
    $parts=$journal-split '\|'
    $legacyResult=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/roles"|Out-String).Trim();$legacyParts=$legacyResult-split '\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    $assertions=[ordered]@{
        migration_95_applied=$migrationVersion-ge 95
        anonymous_administration_rejected=$anonymous.Status-eq 401
        system_roles_and_catalog_are_loaded=$initial.Status-eq 200-and [int]$initial.Payload.meta.pagination.total-ge 4-and $catalog.Status-eq 200-and @($catalog.Payload.data).Count-eq 683
        next_admin_page_is_native=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Rôles et permissions')-and $page.Content.Contains('Admin role')
        role_is_created_with_explicit_permissions=$created.Status-eq 201-and $createdVersion-eq 1-and [int]$created.Payload.data.role.permission_count-eq 2-and -not [bool]$created.Payload.data.role.is_system
        exact_create_replay_is_idempotent=$createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.role.public_id-eq $createdRoleId
        conflicting_create_replay_is_rejected=$conflictingCreate.Status-eq 409-and [string]$conflictingCreate.Payload.error.code-eq 'idempotency_conflict'
        role_search_is_shareable=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$filtered.Payload.data[0].public_id-eq $createdRoleId
        update_is_versioned=$updated.Status-eq 200-and $updatedVersion-eq 2-and [int]$updated.Payload.data.role.permission_count-eq 1-and [bool]$updated.Payload.data.role.is_administrator
        exact_update_replay_is_idempotent=$updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused-and [long]$updateReplay.Payload.data.role.version-eq 2
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq 'version_conflict'
        root_administrator_role_is_protected=$protected.Status-eq 409-and [string]$protected.Payload.error.code-eq 'protected_role'
        assigned_role_cannot_be_deleted=$inUse.Status-eq 409-and [string]$inUse.Payload.error.code-eq 'role_in_use'
        deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.role_id-eq $createdRoleId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and [string]$deleteReplay.Payload.data.role_id-eq $createdRoleId-and $missing.Status-eq 404
        audit_and_safe_outbox_are_recorded=[int]$parts[0]-eq 3-and [int]$parts[1]-eq 3-and [int]$parts[2]-eq 0
        legacy_roles_redirect_to_next=[int]$legacyParts[0]-eq 308-and [string]$legacyParts[1]-eq "$WebBaseUrl/panel/admin/roles"
    }
    $passed=-not($assertions.Values-contains $false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;catalog_permissions=@($catalog.Payload.data).Count;role_public_id=$createdRoleId;created_version=$createdVersion;updated_version=$updatedVersion;audit_events=[int]$parts[0];outbox_events=[int]$parts[1];private_event_copies=[int]$parts[2]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent)|Out-Null;$report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant();[ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not $passed){exit 1}
}
finally {
    if($createdRoleId){Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_type='role' AND aggregate_id='$createdRoleId'; DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='role'; DELETE FROM identity.account_roles WHERE role_id='$createdRoleId'::uuid; DELETE FROM identity.roles WHERE id='$createdRoleId'::uuid;"|Out-Null}
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$authorizationRoleId'::uuid;"|Out-Null
}
