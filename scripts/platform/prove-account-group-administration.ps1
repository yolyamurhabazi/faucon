param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/account-group-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$actorId, $memberOneId, $memberTwoId, $roleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$marker = $actorId.Substring(0, 8)
$createKey, $updateKey, $staleKey, $quotaKey, $deleteKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$createdGroupId = ''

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
        $status = [int]$response.StatusCode; $raw = [string]$response.Content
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

$session, $csrf = $(New-SessionSecret), $(New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$createBody = @{ name="Talents QA $marker"; status='active'; discount_percent=12.5; member_ids=@($memberOneId); commissions=@(@{ source='courses'; type='percent'; value='7.5' }) } | ConvertTo-Json -Compress -Depth 5

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content) VALUES
('$actorId'::uuid,'group-admin-$marker@example.test','Administrateur Groupes QA','active',true,true),
('$memberOneId'::uuid,'group-member-one-$marker@example.test','Membre Alpha $marker','active',true,true),
('$memberTwoId'::uuid,'group-member-two-$marker@example.test','Membre Beta $marker','active',true,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_group_admin_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_group_list','admin_group_create','admin_group_edit','admin_group_delete','admin_update_group_registration_package');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$actorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$sessionId'::uuid,'$actorId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-groups"
    $memberOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-groups/member-options?search=$marker" -Cookie $cookie
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/account-groups" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    if ($created.Status -eq 201) { $createdGroupId = [string]$created.Payload.data.group.public_id }
    $createdVersion = if ($createdGroupId) { [long]$created.Payload.data.group.version } else { 0 }
    $createReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/account-groups" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    $list = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/account-groups?search=$marker&status=active&page=1" -Cookie $cookie
    $detail = if ($createdGroupId) { Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie } else { $null }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/account-groups?search=$marker" -Headers @{ Cookie=$cookie }

    $updateBody = @{ version=$createdVersion; name="Talents confirmés $marker"; status='inactive'; discount_percent=20; member_ids=@($memberTwoId); commissions=@(@{ source='courses'; type='percent'; value='9' },@{ source='events'; type='fixed_amount'; value='15.000' }) } | ConvertTo-Json -Compress -Depth 5
    $updated = if ($createdGroupId) { Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody } else { $null }
    $updatedVersion = if ($updated -and $updated.Status -eq 200) { [long]$updated.Payload.data.group.version } else { 0 }
    $updateReplay = if ($createdGroupId) { Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody } else { $null }
    $staleBody = @{ version=$createdVersion; name="Version périmée $marker"; status='active'; discount_percent=$null; member_ids=@($memberOneId); commissions=@() } | ConvertTo-Json -Compress -Depth 5
    $stale = if ($createdGroupId) { Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie -Csrf $csrf.Raw -Key $staleKey -Body $staleBody } else { $null }

    $quotaBody = @{ version=$updatedVersion; instructors_count=2; students_count=30; courses_capacity=250; courses_count=8; meeting_count=4; product_count=5; events_count=3; meeting_packages_count=2; jobs_count=6; status='active' } | ConvertTo-Json -Compress
    $quotaUpdated = if ($createdGroupId) { Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/admin/account-groups/$createdGroupId/quotas" -Cookie $cookie -Csrf $csrf.Raw -Key $quotaKey -Body $quotaBody } else { $null }
    $quotaVersion = if ($quotaUpdated -and $quotaUpdated.Status -eq 200) { [long]$quotaUpdated.Payload.data.group.version } else { 0 }
    $quotaReplay = if ($createdGroupId) { Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId/quotas" -Cookie $cookie -Csrf $csrf.Raw -Key $quotaKey -Body $quotaBody } else { $null }

    $deleteBody = @{ version=$quotaVersion } | ConvertTo-Json -Compress
    $deleted = if ($createdGroupId) { Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body $deleteBody } else { $null }
    $deleteReplay = if ($createdGroupId) { Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body $deleteBody } else { $null }
    $afterDelete = if ($createdGroupId) { Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/account-groups/$createdGroupId" -Cookie $cookie } else { $null }

    $journal = if ($createdGroupId) { Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='account_group' AND resource_public_id='$createdGroupId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_group' AND aggregate_id='$createdGroupId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_group' AND aggregate_id='$createdGroupId' AND (payload::text ILIKE '%example.test%' OR payload::text ILIKE '%display_name%'))::text;" -Scalar } else { '0|0|0' }
    $legacyListResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/groups" | Out-String).Trim()
    $legacyCreateResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/groups/create" | Out-String).Trim()
    $legacyListParts = $legacyListResult -split '\|',2
    $legacyCreateParts = $legacyCreateResult -split '\|',2
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $journalParts = $journal -split '\|'

    $assertions = [ordered]@{
        migration_96_applied = $migrationVersion -ge 96
        anonymous_administration_rejected = $anonymous.Status -eq 401
        member_options_are_authorized_and_safe = $memberOptions.Status -eq 200 -and @($memberOptions.Payload.data).Count -eq 3 -and -not $memberOptions.Raw.Contains('token_hash') -and -not $memberOptions.Raw.Contains('password')
        group_is_created_with_members_and_commission = $created.Status -eq 201 -and $createdGroupId -and $createdVersion -eq 1 -and [int]$created.Payload.data.group.member_count -eq 1 -and [string]$created.Payload.data.group.members[0].public_id -eq $memberOneId -and [string]$created.Payload.data.group.commissions[0].source -eq 'courses'
        exact_create_replay_is_idempotent = $createReplay.Status -eq 201 -and [bool]$createReplay.Payload.data.reused -and [string]$createReplay.Payload.data.group.public_id -eq $createdGroupId
        filtered_list_and_detail_are_native = $list.Status -eq 200 -and @($list.Payload.data).Count -eq 1 -and [string]$list.Payload.data[0].public_id -eq $createdGroupId -and $detail.Status -eq 200 -and [string]$detail.Payload.data.name -eq "Talents QA $marker"
        next_admin_page_is_native = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Groupes utilisateurs') -and $page.Content.Contains("Talents QA $marker") -and $page.Content.Contains('Remises, commissions et quotas')
        update_replaces_members_and_commissions = $updated.Status -eq 200 -and $updatedVersion -eq 2 -and [string]$updated.Payload.data.group.status -eq 'inactive' -and [int]$updated.Payload.data.group.member_count -eq 1 -and [string]$updated.Payload.data.group.members[0].public_id -eq $memberTwoId -and @($updated.Payload.data.group.commissions).Count -eq 2
        exact_update_replay_is_idempotent = $updateReplay.Status -eq 200 -and [bool]$updateReplay.Payload.data.reused -and [long]$updateReplay.Payload.data.group.version -eq 2
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        quotas_are_versioned_and_complete = $quotaUpdated.Status -eq 200 -and $quotaVersion -eq 3 -and [string]$quotaUpdated.Payload.data.group.quotas.status -eq 'active' -and [int]$quotaUpdated.Payload.data.group.quotas.students_count -eq 30 -and [int]$quotaUpdated.Payload.data.group.quotas.jobs_count -eq 6
        exact_quota_replay_is_idempotent = $quotaReplay.Status -eq 200 -and [bool]$quotaReplay.Payload.data.reused -and [long]$quotaReplay.Payload.data.group.version -eq 3
        delete_and_replay_are_idempotent = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.group_id -eq $createdGroupId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $afterDelete.Status -eq 404
        audit_and_safe_outbox_are_recorded = [int]$journalParts[0] -eq 4 -and [int]$journalParts[1] -eq 4 -and [int]$journalParts[2] -eq 0
        legacy_group_routes_redirect_to_next = [int]$legacyListParts[0] -eq 308 -and [string]$legacyListParts[1] -eq "$WebBaseUrl/panel/admin/account-groups" -and [int]$legacyCreateParts[0] -eq 308 -and [string]$legacyCreateParts[1] -eq "$WebBaseUrl/panel/admin/account-groups?mode=create"
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{ schema_version=1; generated_at=(Get-Date).ToUniversalTime().ToString('o'); passed=$passed; evidence=@{ migration_version=$migrationVersion; group_public_id=$createdGroupId; created_version=$createdVersion; updated_version=$updatedVersion; quota_version=$quotaVersion; audit_events=[int]$journalParts[0]; outbox_events=[int]$journalParts[1]; private_event_copies=[int]$journalParts[2] }; assertions=$assertions }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report=$reportFile; sha256=$hash; passed=$passed; assertions=$assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    if ($createdGroupId) { Invoke-Database "DELETE FROM identity.account_groups WHERE id='$createdGroupId'::uuid;" | Out-Null }
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='account_group'; DELETE FROM platform.outbox_events WHERE aggregate_type='account_group' AND aggregate_id='$createdGroupId'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$actorId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$actorId'::uuid,'$memberOneId'::uuid,'$memberTwoId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
