param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/account-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $targetId, $roleId, $groupId, $adminSessionId, $targetSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$targetLegacyId = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$marker = $targetId.Substring(0, 8)
$profileKey, $invalidGroupKey, $roleKey, $updateKey, $conflictKey, $selfKey, $suspensionKey, $liftKey, $selfSuspensionKey, $revokeKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())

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
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    try {
        $response = Invoke-WebRequest @request
        $status = [int]$response.StatusCode
        $raw = [string]$response.Content
    }
    catch {
        if (-not $_.Exception.Response) { throw }
        $status = [int]$_.Exception.Response.StatusCode
        if ($_.ErrorDetails.Message) { $raw = [string]$_.ErrorDetails.Message }
        elseif ($_.Exception.Response -isnot [System.Net.Http.HttpResponseMessage]) {
            $stream = $_.Exception.Response.GetResponseStream(); $reader = New-Object System.IO.StreamReader($stream)
            try { $raw = $reader.ReadToEnd() } finally { $reader.Dispose(); $stream.Dispose() }
        }
        else { $raw = '' }
    }
    $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = $status; Payload = $payload; Raw = $raw }
}

function New-UpdateBody([long]$Version, [string]$Status, [bool]$Verified, [bool]$Access) {
    @{ version=$Version; status=$Status; contact_verified=$Verified; access_content=$Access } | ConvertTo-Json -Compress
}

$adminSession, $adminCsrf, $targetSession, $targetCsrf = $(New-SessionSecret), $(New-SessionSecret), $(New-SessionSecret), $(New-SessionSecret)
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
$targetCookie = "lms_session_v3=$($targetSession.Raw); lms_csrf_v3=$($targetCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content) VALUES
('$adminId'::uuid,'account-admin-$($adminId.Substring(0,8))@example.test','Administrateur Comptes QA','active',true,true),
('$targetId'::uuid,'managed-$marker@example.test','Compte Géré $marker','active',true,true);
UPDATE identity.accounts SET legacy_id=$targetLegacyId WHERE id='$targetId'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$targetId'::uuid,1);
INSERT INTO identity.account_profiles(account_id,headline) VALUES('$targetId'::uuid,'Profil de contrôle administratif');
INSERT INTO identity.account_preferences(account_id,locale,currency,timezone) VALUES('$targetId'::uuid,'fr','USD','Africa/Johannesburg');
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_accounts_admin_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_users_list','admin_users_edit');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
('$adminId'::uuid,'$roleId'::uuid,true),
('$targetId'::uuid,(SELECT id FROM identity.roles WHERE code='user' ORDER BY id LIMIT 1),true);
INSERT INTO identity.account_groups(id,creator_account_id,name,status) VALUES('$groupId'::uuid,'$adminId'::uuid,'Groupe identité $marker','active');
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$targetSessionId'::uuid,'$targetId'::uuid,decode('$($targetSession.Hash)','hex'),decode('$($targetCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts?search=$marker"
    $list = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts?search=$marker&role=user&verification=verified&access=allowed&page=1" -Cookie $adminCookie
    $detail = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie
    $version = [long]$detail.Payload.data.version
    $userRoleId = [string]$detail.Payload.data.primary_role_id
    $roleOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-role-options" -Cookie $adminCookie
    $editingOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-editing-options" -Cookie $adminCookie
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/accounts?search=$marker" -Headers @{ Cookie=$adminCookie }

    $profileBody = @{ version=$version; display_name="Compte Identité $marker"; username="identity-$marker"; email="identity-$marker@example.test"; mobile='+243810012345'; locale='fr'; timezone='Africa/Johannesburg'; currency='ZAR'; group_id=$groupId } | ConvertTo-Json -Compress
    $profileUpdated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/accounts/$targetId/profile" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $profileKey -Body $profileBody
    $profileReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId/profile" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $profileKey -Body $profileBody
    $profileVersion = [long]$profileUpdated.Payload.data.account.version
    $profileConflictBody = @{ version=$version; display_name="Autre identité $marker"; username="identity-$marker"; email="identity-$marker@example.test"; mobile='+243810012345'; locale='fr'; timezone='Africa/Johannesburg'; currency='ZAR'; group_id=$groupId } | ConvertTo-Json -Compress
    $profileConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId/profile" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $profileKey -Body $profileConflictBody
    $invalidGroupBody = @{ version=$profileVersion; display_name="Compte Identité $marker"; username="identity-$marker"; email="identity-$marker@example.test"; mobile='+243810012345'; locale='fr'; timezone='Africa/Johannesburg'; currency='ZAR'; group_id=([guid]::NewGuid().ToString()) } | ConvertTo-Json -Compress
    $invalidGroup = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId/profile" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $invalidGroupKey -Body $invalidGroupBody
    $resolvedLegacy = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts/legacy/$targetLegacyId" -Cookie $adminCookie
    $invalidatedByIdentity = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/auth/me" -Cookie $targetCookie
    Invoke-Database "UPDATE identity.sessions SET auth_version=2 WHERE id='$targetSessionId'::uuid;" | Out-Null

    $roleBody = @{ version=$profileVersion; status='active'; contact_verified=$true; access_content=$true; role_ids=@($userRoleId,$roleId); primary_role_id=$roleId } | ConvertTo-Json -Compress
    $roleAssigned = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $roleKey -Body $roleBody
    $roleReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $roleKey -Body $roleBody
    $roleVersion = [long]$roleAssigned.Payload.data.account.version
    $customRoleFiltered = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts?search=$marker&role=qa_accounts_admin_$marker&page=1" -Cookie $adminCookie
    $invalidatedByRole = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/auth/me" -Cookie $targetCookie

    $updateBody = New-UpdateBody $roleVersion 'inactive' $true $false
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $updateKey -Body $updateBody
    $updatedVersion = [long]$updated.Payload.data.account.version
    $replayed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $updateKey -Body $updateBody
    $differentBody = New-UpdateBody $profileVersion 'pending' $true $false
    $conflictingReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $updateKey -Body $differentBody
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $conflictKey -Body (New-UpdateBody $roleVersion 'active' $true $true)
    $invalidatedSession = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/auth/me" -Cookie $targetCookie
    $selfRoleBody = @{ version=1; status='active'; contact_verified=$true; access_content=$true; role_ids=@($userRoleId); primary_role_id=$userRoleId } | ConvertTo-Json -Compress
    $selfLockout = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$adminId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $selfKey -Body $selfRoleBody

    $suspensionStart = (Get-Date).ToUniversalTime().AddSeconds(-5).ToString('o')
    $suspensionEnd = (Get-Date).ToUniversalTime().AddHours(2).ToString('o')
    $suspensionBody = @{ version=$updatedVersion; banned=$true; banned_from=$suspensionStart; banned_until=$suspensionEnd } | ConvertTo-Json -Compress
    $suspended = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/accounts/$targetId/suspension" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $suspensionKey -Body $suspensionBody
    $suspensionReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId/suspension" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $suspensionKey -Body $suspensionBody
    $suspendedVersion = [long]$suspended.Payload.data.account.version
    $suspensionFiltered = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts?search=$marker&suspension=active&page=1" -Cookie $adminCookie
    $suspensionConflictBody = @{ version=$updatedVersion; banned=$true; banned_from=$suspensionStart; banned_until='' } | ConvertTo-Json -Compress
    $suspensionConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$targetId/suspension" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $suspensionKey -Body $suspensionConflictBody
    $selfSuspensionBody = @{ version=1; banned=$true; banned_from=$suspensionStart; banned_until='' } | ConvertTo-Json -Compress
    $selfSuspension = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/accounts/$adminId/suspension" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $selfSuspensionKey -Body $selfSuspensionBody
    $liftBody = @{ version=$suspendedVersion; banned=$false; banned_from=''; banned_until='' } | ConvertTo-Json -Compress
    $lifted = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/accounts/$targetId/suspension" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $liftKey -Body $liftBody
    $liftedVersion = [long]$lifted.Payload.data.account.version
    Invoke-Database "UPDATE identity.sessions SET revoked_at=NULL,auth_version=6,expires_at=CURRENT_TIMESTAMP+INTERVAL '30 minutes' WHERE id='$targetSessionId'::uuid;" | Out-Null
    $revoked = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/accounts/$targetId/revoke-sessions" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $revokeKey
    $revokeReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/accounts/$targetId/revoke-sessions" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $revokeKey

    $journal = Invoke-Database "SELECT (SELECT auth_version FROM identity.account_credentials WHERE account_id='$targetId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_public_id='$targetId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$targetId')::text||'|'||((SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$targetId' AND (payload::text ILIKE '%example.test%' OR payload::text ILIKE '%2438100%'))+(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_public_id='$targetId' AND (changes::text ILIKE '%example.test%' OR changes::text ILIKE '%2438100%' OR changes::text ILIKE '%Compte Identité%')))::text;" -Scalar
    $legacyResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/all-users" | Out-String).Trim()
    $legacyParts = $legacyResult -split '\|',2
    $legacyEditResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/$targetLegacyId/edit" | Out-String).Trim()
    $legacyEditParts = $legacyEditResult -split '\|',2
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $parts = $journal -split '\|'

    $assertions = [ordered]@{
        migration_94_applied = $migrationVersion -ge 94
        anonymous_administration_rejected = $anonymous.Status -eq 401
        filtered_list_returns_only_target = $list.Status -eq 200 -and @($list.Payload.data).Count -eq 1 -and [string]$list.Payload.data[0].public_id -eq $targetId -and [int]$list.Payload.meta.pagination.total -eq 1
        account_detail_is_safe_and_complete = $detail.Status -eq 200 -and [string]$detail.Payload.data.display_name -eq "Compte Géré $marker" -and [string]$detail.Payload.data.headline -eq 'Profil de contrôle administratif' -and [string]$detail.Payload.data.primary_role_id -eq $userRoleId -and -not $detail.Raw.Contains('password') -and -not $detail.Raw.Contains('token_hash')
        role_options_include_system_and_custom_roles = $roleOptions.Status -eq 200 -and @($roleOptions.Payload.data | Where-Object { $_.public_id -eq $roleId }).Count -eq 1 -and @($roleOptions.Payload.data | Where-Object { $_.code -eq 'user' -and $_.is_system }).Count -eq 1
        editing_options_include_active_groups = $editingOptions.Status -eq 200 -and @($editingOptions.Payload.data.groups | Where-Object { $_.public_id -eq $groupId }).Count -eq 1
        next_admin_page_is_native = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Comptes utilisateurs') -and $page.Content.Contains("Compte Géré $marker") -and $page.Content.Contains('Rôles et permissions') -and $page.Content.Contains('Gérer la suspension')
        identity_update_is_versioned_and_private = $profileUpdated.Status -eq 200 -and $profileVersion -eq ($version+1) -and [string]$profileUpdated.Payload.data.account.display_name -eq "Compte Identité $marker" -and [string]$profileUpdated.Payload.data.account.group_id -eq $groupId -and [string]$profileUpdated.Payload.data.account.currency -eq 'ZAR' -and -not [bool]$profileUpdated.Payload.data.account.contact_verified
        exact_identity_replay_is_idempotent = $profileReplay.Status -eq 200 -and [bool]$profileReplay.Payload.data.reused -and [long]$profileReplay.Payload.data.account.version -eq $profileVersion
        conflicting_identity_replay_is_rejected = $profileConflict.Status -eq 409 -and [string]$profileConflict.Payload.error.code -eq 'idempotency_conflict'
        invalid_identity_group_is_rejected = $invalidGroup.Status -eq 422 -and [string]$invalidGroup.Payload.error.code -eq 'invalid_group'
        legacy_identity_resolves_to_public_id = $resolvedLegacy.Status -eq 200 -and [string]$resolvedLegacy.Payload.data.public_id -eq $targetId
        identity_change_invalidates_old_session = $invalidatedByIdentity.Status -eq 401
        role_assignment_is_versioned_and_primary = $roleAssigned.Status -eq 200 -and $roleVersion -eq ($profileVersion+1) -and [string]$roleAssigned.Payload.data.account.primary_role_id -eq $roleId -and @($roleAssigned.Payload.data.account.role_ids).Count -eq 2
        custom_role_filter_is_native = $customRoleFiltered.Status -eq 200 -and @($customRoleFiltered.Payload.data).Count -eq 1 -and [string]$customRoleFiltered.Payload.data[0].public_id -eq $targetId
        exact_role_assignment_replay_is_idempotent = $roleReplay.Status -eq 200 -and [bool]$roleReplay.Payload.data.reused -and [long]$roleReplay.Payload.data.account.version -eq $roleVersion
        role_change_invalidates_old_session = $invalidatedByRole.Status -eq 401
        update_is_versioned_and_invalidates_access = $updated.Status -eq 200 -and $updatedVersion -eq ($roleVersion+1) -and [string]$updated.Payload.data.account.status -eq 'inactive' -and -not [bool]$updated.Payload.data.account.access_content
        exact_update_replay_is_idempotent = $replayed.Status -eq 200 -and [bool]$replayed.Payload.data.reused -and [long]$replayed.Payload.data.account.version -eq $updatedVersion
        conflicting_replay_is_rejected = $conflictingReplay.Status -eq 409 -and [string]$conflictingReplay.Payload.error.code -eq 'idempotency_conflict'
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        old_target_session_is_invalidated = $invalidatedSession.Status -eq 401
        administrator_cannot_lock_self_out = $selfLockout.Status -eq 409 -and [string]$selfLockout.Payload.error.code -eq 'self_lockout'
        temporary_suspension_is_versioned_and_revokes_sessions = $suspended.Status -eq 200 -and $suspendedVersion -eq ($updatedVersion+1) -and [bool]$suspended.Payload.data.account.banned -and [int]$suspended.Payload.data.account.active_sessions -eq 0 -and -not [string]::IsNullOrWhiteSpace([string]$suspended.Payload.data.account.banned_from) -and -not [string]::IsNullOrWhiteSpace([string]$suspended.Payload.data.account.banned_until)
        active_suspension_filter_returns_only_target = $suspensionFiltered.Status -eq 200 -and @($suspensionFiltered.Payload.data).Count -eq 1 -and [string]$suspensionFiltered.Payload.data[0].public_id -eq $targetId -and [int]$suspensionFiltered.Payload.meta.pagination.total -eq 1
        exact_suspension_replay_is_idempotent = $suspensionReplay.Status -eq 200 -and [bool]$suspensionReplay.Payload.data.reused -and [long]$suspensionReplay.Payload.data.account.version -eq $suspendedVersion
        conflicting_suspension_replay_is_rejected = $suspensionConflict.Status -eq 409 -and [string]$suspensionConflict.Payload.error.code -eq 'idempotency_conflict'
        administrator_cannot_suspend_self = $selfSuspension.Status -eq 409 -and [string]$selfSuspension.Payload.error.code -eq 'self_lockout'
        suspension_can_be_lifted_safely = $lifted.Status -eq 200 -and $liftedVersion -eq ($suspendedVersion+1) -and -not [bool]$lifted.Payload.data.account.banned -and $null -eq $lifted.Payload.data.account.banned_from -and $null -eq $lifted.Payload.data.account.banned_until
        sessions_are_revoked_once = $revoked.Status -eq 200 -and [long]$revoked.Payload.data.revoked_sessions -eq 1 -and $revokeReplay.Status -eq 200 -and [bool]$revokeReplay.Payload.data.reused -and [long]$revokeReplay.Payload.data.revoked_sessions -eq 1
        audit_and_safe_outbox_are_recorded = [int]$parts[0] -eq 7 -and [int]$parts[1] -eq 6 -and [int]$parts[2] -eq 6 -and [int]$parts[3] -eq 0
        legacy_user_admin_redirects_to_next = [int]$legacyParts[0] -eq 308 -and [string]$legacyParts[1] -eq "$WebBaseUrl/panel/admin/accounts"
        legacy_user_edit_redirects_to_native_resolution = [int]$legacyEditParts[0] -eq 308 -and [string]$legacyEditParts[1] -eq "$WebBaseUrl/panel/admin/accounts/legacy/$targetLegacyId"
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{ schema_version=4; generated_at=(Get-Date).ToUniversalTime().ToString('o'); passed=$passed; evidence=@{ migration_version=$migrationVersion; target_public_id=$targetId; target_legacy_id=$targetLegacyId; initial_version=$version; profile_version=$profileVersion; profile_status=$profileUpdated.Status; profile_error=$profileUpdated.Payload.error; role_version=$roleVersion; role_status=$roleAssigned.Status; role_error=$roleAssigned.Payload.error; updated_version=$updatedVersion; update_status=$updated.Status; update_error=$updated.Payload.error; suspended_version=$suspendedVersion; suspension_status=$suspended.Status; lifted_version=$liftedVersion; lift_status=$lifted.Status; target_auth_version=[int]$parts[0]; audit_events=[int]$parts[1]; outbox_events=[int]$parts[2]; private_event_copies=[int]$parts[3] }; assertions=$assertions }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report=$reportFile; sha256=$hash; passed=$passed; assertions=$assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_public_id='$targetId'; DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id='$targetId'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$targetId'::uuid; DELETE FROM identity.account_groups WHERE id='$groupId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
