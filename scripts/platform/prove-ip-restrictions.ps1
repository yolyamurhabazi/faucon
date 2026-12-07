param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/ip-restrictions-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$actorId, $roleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$marker = $actorId.Substring(0, 8)
$blockedAddress = '203.0.113.77'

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
    $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '', [string]$ForwardedFor = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    if ($ForwardedFor) { $headers['X-Forwarded-For'] = $ForwardedFor }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try { $response=Invoke-WebRequest @request; $status=[int]$response.StatusCode; $raw=[string]$response.Content }
    catch { if (-not $_.Exception.Response) { throw }; $status=[int]$_.Exception.Response.StatusCode; $raw=if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' } }
    $payload = if ($raw) { try { $raw | ConvertFrom-Json } catch { $null } } else { $null }
    [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}

$session, $csrf = $(New-SessionSecret), $(New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$createdRuleId = ''

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content)
VALUES('$actorId'::uuid,'ip-admin-$marker@example.test','Administrateur Restrictions $marker','active',true,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_ip_admin_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
WHERE code IN('admin_user_ip_restriction','admin_user_ip_restriction_lists','admin_user_ip_restriction_create','admin_user_ip_restriction_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$actorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$actorId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/ip-restrictions"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/ip-restrictions?search=$marker&page=1" -Cookie $cookie -ForwardedFor '198.51.100.10'
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/ip-restrictions" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body (@{type='full_ip';value=$blockedAddress;reason="QA restriction $marker";active=$true}|ConvertTo-Json -Compress)
    $createdRuleId = [string]$created.Payload.data.rule.public_id
    $createReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/ip-restrictions" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body (@{type='full_ip';value=$blockedAddress;reason="QA restriction $marker";active=$true}|ConvertTo-Json -Compress)
    $duplicate = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/ip-restrictions" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{type='full_ip';value=$blockedAddress;reason='Duplicate';active=$true}|ConvertTo-Json -Compress)
    $blockedDirect = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/access/check" -ForwardedFor $blockedAddress
    $blockedWebApi = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/search?q=course" -ForwardedFor $blockedAddress
    $blockedPage = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' -H "X-Forwarded-For: $blockedAddress" "$WebBaseUrl/classes" | Out-String).Trim() -split '\|',2
    $recovery = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/ip-restrictions?page=1" -Cookie $cookie -ForwardedFor $blockedAddress
    $adminPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/ip-restrictions" -Headers @{Cookie=$cookie;'X-Forwarded-For'=$blockedAddress}
    $countryUnavailable = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/ip-restrictions" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"type":"country","value":"CD","reason":"Provider unavailable test","active":true}'
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/ip-restrictions/$createdRuleId" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{version=1;type='full_ip';value=$blockedAddress;reason="QA restriction inactive $marker";active=$false}|ConvertTo-Json -Compress)
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/ip-restrictions/$createdRuleId" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{version=1;type='full_ip';value=$blockedAddress;reason='Stale update';active=$true}|ConvertTo-Json -Compress)
    $allowedAgain = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/access/check" -ForwardedFor $blockedAddress
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/ip-restrictions/$createdRuleId" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"version":2}'

    $journal = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='ip_restriction')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id='$createdRuleId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id='$createdRuleId' AND payload::text ILIKE '%203.0.113%')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='ip_restriction' AND context->>'contains_private_data'='true')::text;" -Scalar
    $migration = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $sourceRows = [int](Invoke-Database "SELECT count(*) FROM migration.active_source_rows WHERE table_name='ip_restrictions';" -Scalar)
    $legacyList = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/ip-restriction" | Out-String).Trim() -split '\|',2
    $legacyEdit = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/ip-restriction/123/edit" | Out-String).Trim() -split '\|',2
    $parts = $journal -split '\|'

    $assertions = [ordered]@{
        migration_99_applied_with_zero_source_rows = $migration -ge 99 -and $sourceRows -eq 0
        anonymous_administration_rejected = $anonymous.Status -eq 401
        empty_filter_and_client_context_are_safe = $initial.Status -eq 200 -and @($initial.Payload.data).Count -eq 0 -and [string]$initial.Payload.meta.client_ip -eq '198.51.100.10'
        create_and_exact_idempotent_replay_work = $created.Status -eq 200 -and [string]$created.Payload.data.rule.value -eq $blockedAddress -and $createReplay.Status -eq 200 -and [bool]$createReplay.Payload.data.reused
        duplicate_rule_is_rejected = $duplicate.Status -eq 409 -and [string]$duplicate.Payload.error.code -eq 'duplicate_restriction'
        direct_api_is_blocked_by_matching_rule = $blockedDirect.Status -eq 403 -and [string]$blockedDirect.Payload.error.code -eq 'access_restricted'
        next_api_and_page_are_blocked_before_render = $blockedWebApi.Status -eq 403 -and [string]$blockedWebApi.Payload.error.code -eq 'access_restricted' -and [int]$blockedPage[0] -eq 307 -and [string]$blockedPage[1] -like "$WebBaseUrl/access-restricted*"
        protected_recovery_route_remains_reachable = $recovery.Status -eq 200 -and $adminPage.StatusCode -eq 200 -and $adminPage.Content.Contains('Restrictions IP et régions')
        country_rule_requires_trusted_provider = $countryUnavailable.Status -eq 409 -and [string]$countryUnavailable.Payload.error.code -eq 'country_provider_unavailable'
        update_refreshes_guard_immediately = $updated.Status -eq 200 -and -not [bool]$updated.Payload.data.rule.active -and $allowedAgain.Status -eq 200
        optimistic_version_conflict_is_enforced = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        deletion_uses_current_version = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.rule_id -eq $createdRuleId
        audit_and_outbox_are_complete_without_ip_payload = [int]$parts[0] -eq 3 -and [int]$parts[1] -eq 3 -and [int]$parts[2] -eq 0 -and [int]$parts[3] -eq 3
        legacy_routes_only_redirect = [int]$legacyList[0] -eq 308 -and [string]$legacyList[1] -eq "$WebBaseUrl/panel/admin/ip-restrictions" -and [int]$legacyEdit[0] -eq 308 -and [string]$legacyEdit[1] -eq "$WebBaseUrl/panel/admin/ip-restrictions"
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migration;active_source_rows=$sourceRows;rule_public_id=$createdRuleId;blocked_address=$blockedAddress;audit_events=[int]$parts[0];outbox_events=[int]$parts[1];address_copies_in_outbox=[int]$parts[2];private_audit_events=[int]$parts[3]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id IN(SELECT resource_public_id FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='ip_restriction');DELETE FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid;DELETE FROM platform.idempotency_keys WHERE owner_public_id='$actorId'::uuid;DELETE FROM identity.ip_restrictions WHERE created_by='$actorId'::uuid;DELETE FROM identity.accounts WHERE id='$actorId'::uuid;DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
