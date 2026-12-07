param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$LinuxApiBaseUrl = '',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-settings-workspace-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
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
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; TimeoutSec = 30; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/meetingsettings -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Meeting settings integration tests failed.' }
}
finally { Pop-Location }

$accountId, $sessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$username = "meeting-settings-qa-$($accountId.Substring(0,8))"
$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$settingsKey, $slotKey, $overlapKey, $deleteKey = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,username,display_name,status,contact_verified,banned)
VALUES('$accountId'::uuid,'$username','Meeting Settings QA','active',true,false);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$accountId'::uuid,id,true FROM identity.roles WHERE code='admin';
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$accountId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymousWindows = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-settings"
    $anonymousLinux = Invoke-JsonRequest GET "$LinuxApiBaseUrl/api/v3/me/meeting-settings"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie
    Assert-Status $initial @(200) 'initial meeting settings'

    $settingsBody = @{
        enabled = $true; currency = 'USD'; online_amount_minor = 2550; discount_percent = 10
        in_person = $true; in_person_amount_minor = 4000; group_meeting = $true
        online_group_min_students = 2; online_group_max_students = 8; online_group_amount_minor = 1500
        in_person_group_min_students = 3; in_person_group_max_students = 6; in_person_group_amount_minor = 2200
        packages_enabled = $false
    } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body $settingsBody
    $settings = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $settingsKey -Body $settingsBody
    Assert-Status $settings @(200) 'save meeting settings'
    $settingsReplay = Invoke-JsonRequest PATCH "$WindowsApiBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $settingsKey -Body $settingsBody
    Assert-Status $settingsReplay @(200) 'replay meeting settings'
    $divergent = Invoke-JsonRequest PATCH "$WindowsApiBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $settingsKey -Body ($settingsBody.Replace('2550','2600'))

    $slotBody = @{ day = 'monday'; meeting_type = 'online'; start_time = '09:00'; end_time = '10:30'; description = 'Créneau de validation' } | ConvertTo-Json -Compress
    $slot = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-settings/slots" -Cookie $cookie -Csrf $csrf.Raw -Key $slotKey -Body $slotBody
    Assert-Status $slot @(201) 'create meeting slot'
    $slotId = [string]$slot.Payload.data.workspace.slots[0].public_id
    $slotReplay = Invoke-JsonRequest POST "$LinuxApiBaseUrl/api/v3/me/meeting-settings/slots" -Cookie $cookie -Csrf $csrf.Raw -Key $slotKey -Body $slotBody
    Assert-Status $slotReplay @(200) 'replay meeting slot'
    $overlapBody = @{ day = 'monday'; meeting_type = 'all'; start_time = '10:00'; end_time = '11:00'; description = 'Chevauchement interdit' } | ConvertTo-Json -Compress
    $overlap = Invoke-JsonRequest POST "$WindowsApiBaseUrl/api/v3/me/meeting-settings/slots" -Cookie $cookie -Csrf $csrf.Raw -Key $overlapKey -Body $overlapBody

    $windowsFinal = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie
    $linuxFinal = Invoke-JsonRequest GET "$LinuxApiBaseUrl/api/v3/me/meeting-settings" -Cookie $cookie
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/settings" -Headers @{ Cookie = $cookie }

    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/meeting-settings/slots/$slotId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey
    Assert-Status $deleted @(200) 'delete meeting slot'
    $deleteReplay = Invoke-JsonRequest DELETE "$WindowsApiBaseUrl/api/v3/me/meeting-settings/slots/$slotId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey
    Assert-Status $deleteReplay @(200) 'replay meeting slot deletion'

    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM learning.instructor_meetings WHERE creator_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM learning.instructor_meeting_times slot JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id WHERE meeting.creator_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id'='$accountId')::text;" -Scalar
    $openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
    $assertions = [ordered]@{
        migration_version_85 = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 85
        windows_and_linux_require_session = $anonymousWindows.Status -eq 401 -and $anonymousLinux.Status -eq 401
        bff_authenticated_read = $initial.Status -eq 200 -and -not [bool]$initial.Payload.data.settings.configured
        csrf_required = $missingCsrf.Status -eq 403
        settings_saved = $settings.Status -eq 200 -and [bool]$settings.Payload.data.workspace.settings.enabled -and [int64]$settings.Payload.data.workspace.settings.online_amount_minor -eq 2550
        settings_replay_idempotent = $settingsReplay.Status -eq 200 -and [bool]$settingsReplay.Payload.data.reused
        divergent_replay_rejected = $divergent.Status -eq 409
        slot_created = $slot.Status -eq 201 -and [int]$slot.Payload.data.workspace.summary.weekly_minutes -eq 90
        slot_replay_idempotent = $slotReplay.Status -eq 200 -and [bool]$slotReplay.Payload.data.reused -and @($slotReplay.Payload.data.workspace.slots).Count -eq 1
        overlapping_slot_rejected = $overlap.Status -eq 409 -and [string]$overlap.Payload.error.code -eq 'slot_conflict'
        windows_linux_contract_equal = ($windowsFinal.Payload.data | ConvertTo-Json -Depth 8 -Compress) -eq ($linuxFinal.Payload.data | ConvertTo-Json -Depth 8 -Compress)
        native_page_authenticated = [int]$panel.StatusCode -eq 200 -and $panel.Content.Contains('Paramètres essentiels') -and $panel.Content.Contains('Disponibilités hebdomadaires') -and -not $panel.Content.Contains('Search this section')
        deletion_replay_idempotent = $deleted.Status -eq 200 -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused
        persistence_audited = $persistence -eq '1|0|3|3'
        openapi_four_operations = $null -ne $openapi.paths.'/api/v3/me/meeting-settings'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-settings'.patch -and $null -ne $openapi.paths.'/api/v3/me/meeting-settings/slots'.post -and $null -ne $openapi.paths.'/api/v3/me/meeting-settings/slots/{identifier}'.delete
        repository_security_tests = $true
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{ schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o'); assertions = $assertions; evidence = [ordered]@{ persistence = $persistence; slot_public_id = $slotId }; result = if ($passed) { 'passed' } else { 'failed' } }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database @"
DELETE FROM learning.meeting_bookings WHERE learner_id='$accountId'::uuid;
DELETE FROM platform.idempotency_keys WHERE owner_public_id='$accountId'::uuid;
DELETE FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid;
DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id'='$accountId';
DELETE FROM learning.instructor_meetings WHERE creator_id='$accountId'::uuid;
DELETE FROM identity.accounts WHERE id='$accountId'::uuid;
"@ | Out-Null
}
