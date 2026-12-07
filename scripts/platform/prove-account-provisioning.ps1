param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/account-provisioning-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$actorId, $roleId, $groupId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$marker = $actorId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$email = "provisioned-$marker@example.test"
$password = "Provisioned-$marker-Password!9"
$createKey, $duplicateKey, $invalidGroupKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$createdId = ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }
    $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept='application/json'; Origin=$WebBaseUrl }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try {
        $response = Invoke-WebRequest @request
        $status = [int]$response.StatusCode; $raw = [string]$response.Content
    }
    catch {
        if (-not $_.Exception.Response) { throw }
        $status = [int]$_.Exception.Response.StatusCode
        $raw = if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' }
    }
    $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}

function Copy-Map($Source) {
    $copy = [ordered]@{}
    foreach ($entry in $Source.GetEnumerator()) { $copy[$entry.Key] = $entry.Value }
    return $copy
}

$session, $csrf = $(New-SessionSecret), $(New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content)
VALUES('$actorId'::uuid,'provisioner-$marker@example.test','Administrateur Provisionnement QA','active',true,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_provisioner_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_users_list','admin_users_edit','admin_users_create','admin_users_export_excel');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$actorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_groups(id,creator_account_id,name,status) VALUES('$groupId'::uuid,'$actorId'::uuid,'Groupe Provisionnement $marker','active');
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$actorId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $userRoleId = Invoke-Database "SELECT id::text FROM identity.roles WHERE code='user';" -Scalar
    $bodyObject = [ordered]@{display_name="Compte Provisionné $marker";username="provisioned-$marker";email=$email;mobile='+243 810 123 456';password=$password;status='active';contact_verified=$true;access_content=$true;role_ids=@($userRoleId);primary_role_id=$userRoleId;group_id=$groupId;locale='fr';timezone='Africa/Johannesburg'}
    $body = $bodyObject | ConvertTo-Json -Compress

    $anonymous = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/accounts" -Key ([guid]::NewGuid().ToString()) -Body $body
    $options = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-provisioning-options" -Cookie $cookie
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/accounts?mode=create" -Headers @{Cookie=$cookie}
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/accounts" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $body
    $createdId = [string]$created.Payload.data.account.public_id
    $replay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/accounts" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $body
    $changed = Copy-Map $bodyObject; $changed.display_name = 'Autre nom idempotent'
    $conflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/accounts" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body ($changed | ConvertTo-Json -Compress)
    $duplicate = Copy-Map $bodyObject; $duplicate.username = "duplicate-$marker"
    $duplicateResult = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/accounts" -Cookie $cookie -Csrf $csrf.Raw -Key $duplicateKey -Body ($duplicate | ConvertTo-Json -Compress)
    $invalidGroup = Copy-Map $bodyObject; $invalidGroup.email = "invalid-group-$marker@example.test"; $invalidGroup.username = "invalid-group-$marker"; $invalidGroup.group_id = [guid]::NewGuid().ToString()
    $invalidGroupResult = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/accounts" -Cookie $cookie -Csrf $csrf.Raw -Key $invalidGroupKey -Body ($invalidGroup | ConvertTo-Json -Compress)
    $login = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/auth/login" -Body (@{identifier=$email;password=$password}|ConvertTo-Json -Compress)
    $export = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/admin/accounts/export?search=$marker" -Headers @{Cookie=$cookie;Accept='text/csv'}

    $journal = Invoke-Database "SELECT
(SELECT count(*) FROM identity.account_roles WHERE account_id='$createdId'::uuid AND role_id='$userRoleId'::uuid AND is_primary)::text||'|'||
(SELECT count(*) FROM identity.account_group_members WHERE account_id='$createdId'::uuid AND group_id='$groupId'::uuid)::text||'|'||
(SELECT count(*) FROM identity.account_preferences WHERE account_id='$createdId'::uuid AND locale='fr' AND timezone='Africa/Johannesburg')::text||'|'||
(SELECT count(*) FROM identity.account_credentials WHERE account_id='$createdId'::uuid AND password_algorithm='bcrypt' AND password_hash IS NOT NULL)::text||'|'||
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_public_id='$createdId' AND action='identity.account.created')::text||'|'||
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$createdId' AND event_type='AccountAdministrationCreated')::text||'|'||
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$createdId' AND (payload::text ILIKE '%example.test%' OR payload::text ILIKE '%password%' OR payload::text ILIKE '%mobile%'))::text;" -Scalar
    $parts = $journal -split '\|'
    $legacyResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/create" | Out-String).Trim()
    $legacyParts = $legacyResult -split '\|',2
    $legacyExports = @(
        [pscustomobject]@{source='/admin/all-users/excel';destination='/api/v3/admin/accounts/export'},
        [pscustomobject]@{source='/admin/students/excel';destination='/api/v3/admin/accounts/export?role=user'},
        [pscustomobject]@{source='/admin/instructors/excel';destination='/api/v3/admin/accounts/export?role=teacher'},
        [pscustomobject]@{source='/admin/organizations/excel';destination='/api/v3/admin/accounts/export?role=organization'}
    ) | ForEach-Object {
        $result = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl$($_.source)" | Out-String).Trim() -split '\|',2
        [pscustomobject]@{ok=[int]$result[0] -eq 308 -and [string]$result[1] -eq "$WebBaseUrl$($_.destination)"}
    }
    $parsedCreatedId = [guid]::Empty
    $validCreatedId = [guid]::TryParse($createdId, [ref]$parsedCreatedId)

    $assertions = [ordered]@{
        anonymous_creation_is_rejected = $anonymous.Status -in @(401,403)
        provisioning_options_are_authorized = $options.Status -eq 200 -and @($options.Payload.data.roles | Where-Object {$_.public_id -eq $userRoleId}).Count -eq 1 -and @($options.Payload.data.groups | Where-Object {$_.public_id -eq $groupId}).Count -eq 1
        next_creation_workspace_is_native = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Créer un compte') -and $page.Content.Contains('Provisionnement sécurisé')
        account_is_created_without_secret_echo = $created.Status -eq 201 -and $validCreatedId -and [string]$created.Payload.data.account.email -eq $email -and -not $created.Raw.Contains($password) -and -not $created.Raw.Contains('password_hash')
        exact_replay_is_idempotent = $replay.Status -eq 200 -and [bool]$replay.Payload.data.reused -and [string]$replay.Payload.data.account.public_id -eq $createdId
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        duplicate_contact_is_rejected = $duplicateResult.Status -eq 409 -and [string]$duplicateResult.Payload.error.code -eq 'contact_conflict'
        inactive_or_missing_group_is_rejected = $invalidGroupResult.Status -eq 422 -and [string]$invalidGroupResult.Payload.error.code -eq 'invalid_group'
        provisioned_credentials_can_authenticate = $login.Status -eq 200 -and [string]$login.Payload.data.user.id -eq $createdId
        filtered_csv_export_is_private_and_safe = [int]$export.StatusCode -eq 200 -and [string]$export.Headers.'Content-Type' -like 'text/csv*' -and [string]$export.Headers.'Content-Disposition' -like 'attachment; filename="accounts-*.csv"' -and $export.Content.Contains($createdId) -and $export.Content.Contains("'+243810123456") -and -not $export.Content.Contains($password)
        related_identity_records_are_atomic = [int]$parts[0] -eq 1 -and [int]$parts[1] -eq 1 -and [int]$parts[2] -eq 1 -and [int]$parts[3] -eq 1
        audit_and_safe_outbox_are_recorded = [int]$parts[4] -eq 1 -and [int]$parts[5] -eq 1 -and [int]$parts[6] -eq 0
        legacy_create_redirects_to_next = [int]$legacyParts[0] -eq 308 -and [string]$legacyParts[1] -eq "$WebBaseUrl/panel/admin/accounts?mode=create"
        legacy_exports_redirect_to_native_csv = @($legacyExports | Where-Object {-not $_.ok}).Count -eq 0
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{created_public_id=$createdId;group_public_id=$groupId;audit_events=[int]$parts[4];outbox_events=[int]$parts[5];private_event_copies=[int]$parts[6]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    if ($createdId) {
        Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_public_id='$createdId'; DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$createdId'; DELETE FROM identity.accounts WHERE id='$createdId'::uuid;" | Out-Null
    }
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$actorId'::uuid; DELETE FROM identity.account_groups WHERE id='$groupId'::uuid; DELETE FROM identity.accounts WHERE id='$actorId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
