param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/contact-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$contactRequestId, $replyRequestId, $deleteRequestId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$messageId = ''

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
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}
function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '', [string]$Origin = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }; if ($Origin) { $headers.Origin = $Origin }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content; Headers = $response.Headers }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'contact-admin-$suffix@example.test','Administrateur Contact QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_contact_admin_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_contacts_lists','admin_contacts_reply','admin_contacts_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $settings = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/contact"
    $submission = @{ name='QA Contact Administration'; email="contact-proof-$suffix@example.test"; phone='+243 800 000 002'; subject="Preuve contact $suffix"; message='Message temporaire pour valider la file administrative native.'; form_token=[string]$settings.Payload.data.form_token; website='' } | ConvertTo-Json -Compress
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/contact" -Key $contactRequestId -Body $submission -Origin $WebBaseUrl
    $messageId = [string]$created.Payload.data.public_id
    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/contact-messages?search=$suffix"
    $listed = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/contact-messages?search=$suffix" -Cookie $cookie
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/contact-messages?search=$suffix" -Headers @{ Cookie=$cookie }
    $replyBody = @{ reply='Votre demande a bien été prise en compte par notre équipe.' } | ConvertTo-Json -Compress
    $replied = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/contact-messages/$messageId/reply" -Cookie $cookie -Csrf $csrf.Raw -Key $replyRequestId -Body $replyBody
    $replayed = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/admin/contact-messages/$messageId/reply" -Cookie $cookie -Csrf $csrf.Raw -Key $replyRequestId -Body $replyBody
    $secondReply = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/admin/contact-messages/$messageId/reply" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $replyBody
    $deliveryState = Invoke-Database "SELECT status||'|'||reply_delivery_status FROM platform.contact_messages WHERE id='$messageId'::uuid;" -Scalar
    $journal = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='contact_message' AND resource_public_id='$messageId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id='$messageId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id='$messageId' AND (payload::text ILIKE '%contact-proof%' OR payload::text ILIKE '%prise en compte%'))::text;" -Scalar
    $deleted = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/admin/contact-messages/$messageId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteRequestId
    $deleteReplay = Invoke-JsonRequest -Method DELETE -Uri "$ApiBaseUrl/api/v3/admin/contact-messages/$messageId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteRequestId
    $hidden = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/contact-messages/$messageId" -Cookie $cookie
    $legacyResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/contacts" | Out-String).Trim()
    $legacyParts = $legacyResult -split '\|',2
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    $parts = $journal -split '\|'
    $assertions = [ordered]@{
        public_message_created = $created.Status -eq 201 -and $messageId
        anonymous_admin_rejected = $anonymous.Status -eq 401
        permission_list_exact = $listed.Status -eq 200 -and @($listed.Payload.data).Count -eq 1 -and [string]$listed.Payload.data[0].public_id -eq $messageId
        next_admin_page_native = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Messages de contact') -and $page.Content.Contains("Preuve contact $suffix")
        reply_queued = $replied.Status -eq 202 -and [string]$replied.Payload.data.message.reply_delivery_status -eq 'pending'
        reply_replay_idempotent = $replayed.Status -eq 200 -and $replayed.Payload.data.reused
        second_reply_rejected = $secondReply.Status -eq 409 -and [string]$secondReply.Payload.error.code -eq 'invalid_state'
        database_delivery_pending = $deliveryState -eq 'replied|pending'
        audit_and_safe_events = [int]$parts[0] -eq 1 -and [int]$parts[1] -eq 2 -and [int]$parts[2] -eq 0
        deletion_and_replay = $deleted.Status -eq 200 -and $deleteReplay.Status -eq 200 -and $deleteReplay.Payload.data.reused
        deleted_message_hidden = $hidden.Status -eq 404
        legacy_admin_redirect = [int]$legacyParts[0] -eq 308 -and [string]$legacyParts[1] -eq "$WebBaseUrl/panel/admin/contact-messages"
        database_migration_81 = $migrationVersion -ge 81
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{ schema_version=1; generated_at=(Get-Date).ToUniversalTime().ToString('o'); passed=$passed; evidence=@{ message_public_id=$messageId; migration_version=$migrationVersion; delivery_state=$deliveryState; audit_events=[int]$parts[0]; outbox_events=[int]$parts[1]; private_event_copies=[int]$parts[2] }; assertions=$assertions }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 8 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report=$reportFile; sha256=$hash; passed=$passed; assertions=$assertions } | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    if ($messageId) {
        Invoke-Database "DELETE FROM platform.audit_events WHERE resource_type='contact_message' AND resource_public_id='$messageId'; DELETE FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id='$messageId'; DELETE FROM platform.contact_messages WHERE id='$messageId'::uuid;" | Out-Null
    }
    Invoke-Database "DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
