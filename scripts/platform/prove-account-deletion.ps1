param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/account-deletion-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$actorId, $targetId, $roleId, $actorSessionId, $targetSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$marker = $targetId.Substring(0, 8)
$submitKey, $cancelKey, $rejectKey, $approveKey, $selfSubmitKey, $selfDecisionKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())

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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try { $response=Invoke-WebRequest @request; $status=[int]$response.StatusCode; $raw=[string]$response.Content }
    catch { if (-not $_.Exception.Response) { throw }; $status=[int]$_.Exception.Response.StatusCode; $raw=if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' } }
    $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}

$actorSession, $actorCsrf, $targetSession, $targetCsrf = $(New-SessionSecret), $(New-SessionSecret), $(New-SessionSecret), $(New-SessionSecret)
$actorCookie = "lms_session_v3=$($actorSession.Raw); lms_csrf_v3=$($actorCsrf.Raw)"
$targetCookie = "lms_session_v3=$($targetSession.Raw); lms_csrf_v3=$($targetCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content) VALUES
('$actorId'::uuid,'deletion-admin-$($actorId.Substring(0,8))@example.test','Administrateur Suppressions QA','active',true,true),
('$targetId'::uuid,'deletion-target-$marker@example.test','Compte Suppression $marker','active',true,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1),('$targetId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_deletion_admin_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions WHERE code IN('admin_delete_account_requests','admin_delete_account_requests_confirm');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$actorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$actorSessionId'::uuid,'$actorId'::uuid,decode('$($actorSession.Hash)','hex'),decode('$($actorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$targetSessionId'::uuid,'$targetId'::uuid,decode('$($targetSession.Hash)','hex'),decode('$($targetCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-deletion-requests"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie
    $submitted = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key $submitKey -Body '{}'
    $submitReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key $submitKey -Body '{}'
    $requestId = [string]$submitted.Payload.data.request.public_id
    $list = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-deletion-requests?search=$marker&status=pending&page=1" -Cookie $actorCookie
    $userPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/security/account-deletion" -Headers @{ Cookie=$targetCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/account-deletion-requests?search=$marker" -Headers @{ Cookie=$actorCookie }
    $staleCancel = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"version":99}'
    $canceled = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key $cancelKey -Body '{"version":1}'
    $resubmitted = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $rejected = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/account-deletion-requests/$requestId/decision" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $rejectKey -Body '{"version":3,"decision":"reject","reason":"Identité à confirmer"}'
    $submittedAgain = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/account-deletion-request" -Cookie $targetCookie -Csrf $targetCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $approved = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/account-deletion-requests/$requestId/decision" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $approveKey -Body '{"version":5,"decision":"approve","reason":"Demande confirmée"}'
    $approveReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/account-deletion-requests/$requestId/decision" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $approveKey -Body '{"version":5,"decision":"approve","reason":"Demande confirmée"}'
    $targetAfter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/auth/me" -Cookie $targetCookie

    $selfSubmitted = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/account-deletion-request" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $selfSubmitKey -Body '{}'
    $selfRequestId = [string]$selfSubmitted.Payload.data.request.public_id
    $selfDecision = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/account-deletion-requests/$selfRequestId/decision" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $selfDecisionKey -Body '{"version":1,"decision":"approve","reason":"Auto-validation"}'

    $journal = Invoke-Database "SELECT (SELECT status FROM identity.accounts WHERE id='$targetId'::uuid)::text||'|'||(SELECT access_content FROM identity.accounts WHERE id='$targetId'::uuid)::text||'|'||(SELECT deleted_at IS NOT NULL FROM identity.accounts WHERE id='$targetId'::uuid)::text||'|'||(SELECT auth_version FROM identity.account_credentials WHERE account_id='$targetId'::uuid)::text||'|'||(SELECT revoked_at IS NOT NULL FROM identity.sessions WHERE id='$targetSessionId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='account_deletion_request' AND resource_public_id='$requestId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_deletion_request' AND aggregate_id='$requestId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_deletion_request' AND aggregate_id='$requestId' AND(payload::text ILIKE '%example.test%' OR payload::text ILIKE '%token%' OR payload::text ILIKE '%email%'))::text;" -Scalar
    $migration = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $sourceRows = [int](Invoke-Database "SELECT count(*) FROM migration.active_source_rows WHERE table_name='delete_account_requests';" -Scalar)
    $legacyList = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/delete-account-requests" | Out-String).Trim() -split '\|',2
    $legacyConfirm = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/delete-account-requests/123/confirm" | Out-String).Trim() -split '\|',2
    $legacyDelete = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/delete-account-requests/123/delete" | Out-String).Trim() -split '\|',2
    $parts = $journal -split '\|'

    $assertions = [ordered]@{
        migration_98_applied_with_zero_source_rows = $migration -ge 98 -and $sourceRows -eq 0
        anonymous_administration_rejected = $anonymous.Status -eq 401
        account_starts_without_request = $initial.Status -eq 200 -and $null -eq $initial.Payload.data
        user_submission_and_exact_replay_work = $submitted.Status -eq 200 -and [string]$submitted.Payload.data.request.status -eq 'pending' -and $submitReplay.Status -eq 200 -and [bool]$submitReplay.Payload.data.reused
        administrator_filter_returns_only_target = $list.Status -eq 200 -and @($list.Payload.data).Count -eq 1 -and [string]$list.Payload.data[0].account_id -eq $targetId
        next_pages_use_existing_shell = $userPage.StatusCode -eq 200 -and $userPage.Content.Contains('Suppression du compte') -and $adminPage.StatusCode -eq 200 -and $adminPage.Content.Contains('Demandes de suppression') -and $adminPage.Content.Contains("Compte Suppression $marker")
        stale_version_is_rejected = $staleCancel.Status -eq 409 -and [string]$staleCancel.Payload.error.code -eq 'version_conflict'
        pending_request_can_be_canceled = $canceled.Status -eq 200 -and [string]$canceled.Payload.data.request.status -eq 'canceled' -and [long]$canceled.Payload.data.request.version -eq 2
        canceled_request_can_be_resubmitted = $resubmitted.Status -eq 200 -and [string]$resubmitted.Payload.data.request.status -eq 'pending' -and [long]$resubmitted.Payload.data.request.version -eq 3
        administrator_rejection_has_visible_reason = $rejected.Status -eq 200 -and [string]$rejected.Payload.data.request.status -eq 'rejected' -and [string]$rejected.Payload.data.request.decision_reason -eq 'Identité à confirmer'
        rejected_request_can_be_resubmitted = $submittedAgain.Status -eq 200 -and [long]$submittedAgain.Payload.data.request.version -eq 5
        approval_is_idempotent_and_revokes_sessions = $approved.Status -eq 200 -and [string]$approved.Payload.data.request.status -eq 'approved' -and [long]$approved.Payload.data.revoked_sessions -eq 1 -and $approveReplay.Status -eq 200 -and [bool]$approveReplay.Payload.data.reused
        approved_account_loses_access_without_hard_delete = $parts[0] -eq 'inactive' -and $parts[1] -eq 'false' -and $parts[2] -eq 'true' -and [int]$parts[3] -eq 2 -and $parts[4] -eq 'true'
        revoked_target_session_is_immediately_invalid = $targetAfter.Status -eq 401
        administrator_cannot_approve_own_deletion = $selfSubmitted.Status -eq 200 -and $selfDecision.Status -eq 409 -and [string]$selfDecision.Payload.error.code -eq 'self_approval'
        audit_and_outbox_are_complete_and_safe = [int]$parts[5] -eq 6 -and [int]$parts[6] -eq 6 -and [int]$parts[7] -eq 0
        legacy_get_routes_only_redirect = [int]$legacyList[0] -eq 308 -and [string]$legacyList[1] -eq "$WebBaseUrl/panel/admin/account-deletion-requests" -and [int]$legacyConfirm[0] -eq 308 -and [string]$legacyConfirm[1] -eq "$WebBaseUrl/panel/admin/account-deletion-requests" -and [int]$legacyDelete[0] -eq 308 -and [string]$legacyDelete[1] -eq "$WebBaseUrl/panel/admin/account-deletion-requests"
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{ schema_version=1; generated_at=(Get-Date).ToUniversalTime().ToString('o'); passed=$passed; evidence=@{ migration_version=$migration; active_source_rows=$sourceRows; target_public_id=$targetId; request_public_id=$requestId; target_status=$parts[0]; target_auth_version=[int]$parts[3]; audit_events=[int]$parts[5]; outbox_events=[int]$parts[6]; private_event_copies=[int]$parts[7] }; assertions=$assertions }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report=$reportFile; sha256=$hash; passed=$passed; assertions=$assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id IN('$actorId'::uuid,'$targetId'::uuid);DELETE FROM platform.outbox_events WHERE aggregate_type='account_deletion_request' AND aggregate_id IN(SELECT id::text FROM identity.account_deletion_requests WHERE account_id IN('$actorId'::uuid,'$targetId'::uuid));DELETE FROM platform.idempotency_keys WHERE owner_public_id IN('$actorId'::uuid,'$targetId'::uuid);DELETE FROM identity.account_deletion_requests WHERE account_id IN('$actorId'::uuid,'$targetId'::uuid);DELETE FROM identity.accounts WHERE id IN('$actorId'::uuid,'$targetId'::uuid);DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
