param(
    [string]$WindowsAPI = 'http://127.0.0.1:8081',
    [string]$WebURL = 'http://127.0.0.1:3000',
    [string]$DatabaseURL = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/contact-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$linuxAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($linuxAddress)) { throw 'Unable to resolve the WSL API address.' }
$linuxAPI = "http://${linuxAddress}:8081"
$requestID = [guid]::NewGuid().ToString()
$email = "qa-contact-${requestID}@example.test"
$messageID = ''

function Invoke-Json {
    param([string]$Uri, [string]$Method = 'GET', [hashtable]$Headers = @{}, [string]$Body = '')
    try {
        $parameters = @{ Uri = $Uri; Method = $Method; Headers = $Headers; UseBasicParsing = $true }
        if ($Body -ne '') { $parameters.ContentType = 'application/json'; $parameters.Body = $Body }
        $response = Invoke-WebRequest @parameters
        return @{ status = [int]$response.StatusCode; payload = ($response.Content | ConvertFrom-Json) }
    }
    catch {
        $response = $_.Exception.Response
        if ($null -eq $response) { throw }
        $errorBody = [string]$_.ErrorDetails.Message
        if ([string]::IsNullOrWhiteSpace($errorBody)) { throw }
        return @{ status = [int]$response.StatusCode; payload = ($errorBody | ConvertFrom-Json) }
    }
}

function Invoke-PsqlScalar {
    param([string]$Sql)
    $result = $Sql | wsl -d Ubuntu -- env PGPASSWORD=lms_local_only_change_me psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL verification failed.' }
    return ($result | Out-String).Trim()
}

try {
    $windowsSettings = Invoke-Json "$WindowsAPI/api/v3/contact"
    $linuxSettings = Invoke-Json "$linuxAPI/api/v3/contact"
    $webPage = Invoke-WebRequest "$WebURL/contact" -UseBasicParsing
    $webSettings = Invoke-Json "$WebURL/api/v3/contact"
    $submission = @{
        name = 'QA Contact Runtime'
        email = $email
        phone = '+243 800 000 000'
        subject = 'Preuve automatisée du module Contact'
        message = "Ce message temporaire vérifie l'écriture PostgreSQL, le proxy Next et l'idempotence multi-runtime."
        form_token = $webSettings.payload.data.form_token
        website = ''
    } | ConvertTo-Json -Compress
    $mutationHeaders = @{ Origin = $WebURL; 'Idempotency-Key' = $requestID }
    $created = Invoke-Json "$WebURL/api/v3/contact" 'POST' $mutationHeaders $submission
    $messageID = [string]$created.payload.data.public_id
    $replayed = Invoke-Json "$linuxAPI/api/v3/contact" 'POST' $mutationHeaders $submission
    $changed = $submission | ConvertFrom-Json
    $changed.subject = 'Un autre sujet ne doit pas réutiliser la même clé'
    $conflict = Invoke-Json "$WindowsAPI/api/v3/contact" 'POST' $mutationHeaders ($changed | ConvertTo-Json -Compress)
    $crossOriginHeaders = @{ Origin = 'https://attacker.example'; 'Idempotency-Key' = [guid]::NewGuid().ToString() }
    $crossOrigin = Invoke-Json "$WindowsAPI/api/v3/contact" 'POST' $crossOriginHeaders $submission

    $stored = [int](Invoke-PsqlScalar "SELECT count(*) FROM platform.contact_messages WHERE request_id='$requestID'::uuid;")
    $events = [int](Invoke-PsqlScalar "SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id='$messageID';")
    $privateEventCopies = [int](Invoke-PsqlScalar "SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id='$messageID' AND (payload::text ILIKE '%qa-contact-%' OR payload::text ILIKE '%message temporaire%');")
    $migrationVersion = [int](Invoke-PsqlScalar 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;')

    $assertions = [ordered]@{
        windows_api_settings = $windowsSettings.status -eq 200 -and $windowsSettings.payload.success
        linux_api_settings = $linuxSettings.status -eq 200 -and $linuxSettings.payload.success
        settings_contract_equal = ($windowsSettings.payload.data.settings | ConvertTo-Json -Compress -Depth 8) -eq ($linuxSettings.payload.data.settings | ConvertTo-Json -Compress -Depth 8)
        next_page_native = $webPage.StatusCode -eq 200 -and $webPage.Content.Contains('Contactez notre équipe') -and $webPage.Content.Contains('Envoyer le message')
        next_proxy_created = $created.status -eq 201 -and $created.payload.success -and -not $created.payload.data.reused
        linux_replay_idempotent = $replayed.status -eq 200 -and $replayed.payload.data.reused -and $replayed.payload.data.public_id -eq $messageID
        conflicting_replay_rejected = $conflict.status -eq 409 -and $conflict.payload.error.code -eq 'idempotency_conflict'
        cross_origin_rejected = $crossOrigin.status -eq 403 -and $crossOrigin.payload.error.code -eq 'origin_not_allowed'
        one_database_message = $stored -eq 1
        one_safe_outbox_event = $events -eq 1 -and $privateEventCopies -eq 0
        database_migration_80 = $migrationVersion -ge 80
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        runtimes = @{ windows_api = $WindowsAPI; linux_api = $linuxAPI; next = $WebURL }
        evidence = @{ request_id = $requestID; public_id = $messageID; database_rows = $stored; outbox_events = $events; private_event_copies = $privateEventCopies; migration_version = $migrationVersion }
        assertions = $assertions
    }
    $directory = Split-Path $reportFile -Parent
    New-Item -ItemType Directory -Force -Path $directory | Out-Null
    $report | ConvertTo-Json -Depth 8 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $reportFile; sha256 = $hash; passed = $passed; assertions = $assertions } | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    if ($requestID) {
        $cleanup = "DELETE FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id IN (SELECT id::text FROM platform.contact_messages WHERE request_id='$requestID'::uuid); DELETE FROM platform.contact_messages WHERE request_id='$requestID'::uuid;"
        try { Invoke-PsqlScalar $cleanup | Out-Null } catch { Write-Warning "Contact proof cleanup failed: $($_.Exception.Message)" }
    }
}
