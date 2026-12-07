param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/configuration-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$updateKey, $staleKey, $restoreKey = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())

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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    try {
        $response = Invoke-WebRequest @request
        $status = [int]$response.StatusCode
        $raw = [string]$response.Content
        $responseHeaders = $response.Headers
    }
    catch {
        if (-not $_.Exception.Response) { throw }
        $status = [int]$_.Exception.Response.StatusCode
        $responseHeaders = $_.Exception.Response.Headers
        if ($_.ErrorDetails.Message) {
            $raw = [string]$_.ErrorDetails.Message
        }
        elseif ($_.Exception.Response -isnot [System.Net.Http.HttpResponseMessage]) {
            $stream = $_.Exception.Response.GetResponseStream()
            $reader = New-Object System.IO.StreamReader($stream)
            try { $raw = $reader.ReadToEnd() } finally { $reader.Dispose(); $stream.Dispose() }
        }
        else { $raw = '' }
    }
    $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = $status; Payload = $payload; Raw = $raw; Headers = $responseHeaders }
}
function New-UpdateBody($Configuration, [long]$Version) {
    @{
        version = $Version
        brand = $Configuration.brand
        theme = @{ default_color_mode=$Configuration.theme.default_color_mode; light_colors=$Configuration.theme.light_colors; dark_colors=$Configuration.theme.dark_colors }
        navigation = $Configuration.navigation
        footer = $Configuration.footer
        features = $Configuration.features
        home_landing_slug = [string]$Configuration.home_landing_slug
    } | ConvertTo-Json -Depth 20 -Compress
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$original = $null
$updatedVersion = 0

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'configuration-admin-$suffix@example.test','Administrateur Configuration QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_configuration_admin_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('admin_settings_general','admin_themes');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/configuration/public"
    $admin = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie
    if ($admin.Status -ne 200 -or -not $admin.Payload.data.configuration) {
        throw "Unable to load the administration configuration (HTTP $($admin.Status)): $($admin.Raw)"
    }
    $original = $admin.Payload.data.configuration | ConvertTo-Json -Depth 20 | ConvertFrom-Json
    $version = [long]$admin.Payload.data.version
    $modified = $original | ConvertTo-Json -Depth 20 | ConvertFrom-Json
    $modified.brand.name = "FAUCON TECH QA $suffix"
    $modified.footer.copyright = "Configuration QA $suffix"
    $updateBody = New-UpdateBody $modified $version

    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody
    $updatedVersion = [long]$updated.Payload.data.version
    $replayed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody
    $different = $modified | ConvertTo-Json -Depth 20 | ConvertFrom-Json
    $different.brand.name = "Autre marque QA"
    $conflictingReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body (New-UpdateBody $different $version)
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key $staleKey -Body $updateBody
    $publicAfter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/configuration/public?locale=fr"
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/configuration" -Headers @{ Cookie=$cookie }
    $journal = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND action='configuration.public.updated')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='public_configuration' AND event_type='PublicConfigurationUpdated' AND payload->>'actor_public_id'='$adminId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='public_configuration' AND payload::text ILIKE '%lms-professional-v2-local%')::text;" -Scalar

    $restoreBody = New-UpdateBody $original $updatedVersion
    $restored = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key $restoreKey -Body $restoreBody
    $publicRestored = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/configuration/public?locale=fr"
    $legacyResult = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/settings" | Out-String).Trim()
    $legacyParts = $legacyResult -split '\|',2
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $parts = $journal -split '\|'

    $assertions = [ordered]@{
        migration_93_applied = $migrationVersion -ge 93
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permitted_configuration_loaded = $admin.Status -eq 200 -and $version -ge 1 -and [string]$original.brand.name -eq 'FAUCON TECH'
        next_admin_page_is_native = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Configuration de la plateforme') -and $page.Content.Contains('FAUCON TECH QA')
        update_is_versioned = $updated.Status -eq 200 -and $updatedVersion -eq ($version+1) -and [string]$updated.Payload.data.configuration.brand.name -eq "FAUCON TECH QA $suffix"
        exact_replay_is_idempotent = $replayed.Status -eq 200 -and $replayed.Payload.data.reused -and [long]$replayed.Payload.data.version -eq $updatedVersion
        conflicting_replay_is_rejected = $conflictingReplay.Status -eq 409 -and [string]$conflictingReplay.Payload.error.code -eq 'idempotency_conflict'
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        public_projection_changes_without_secret = $publicAfter.Status -eq 200 -and [string]$publicAfter.Payload.data.brand.name -eq "FAUCON TECH QA $suffix" -and -not $publicAfter.Raw.Contains('api_key') -and -not $publicAfter.Raw.Contains('lms-professional-v2-local')
        audit_and_safe_outbox_are_recorded = [int]$parts[0] -eq 1 -and [int]$parts[1] -eq 1 -and [int]$parts[2] -eq 0
        original_configuration_is_restored = $restored.Status -eq 200 -and $publicRestored.Status -eq 200 -and [string]$publicRestored.Payload.data.brand.name -eq 'FAUCON TECH' -and [string]$publicRestored.Payload.data.footer.copyright -eq [string]$original.footer.copyright
        legacy_settings_redirects_to_next = [int]$legacyParts[0] -eq 308 -and [string]$legacyParts[1] -eq "$WebBaseUrl/panel/admin/configuration"
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{ schema_version=1; generated_at=(Get-Date).ToUniversalTime().ToString('o'); passed=$passed; evidence=@{ migration_version=$migrationVersion; initial_version=$version; updated_version=$updatedVersion; restored_version=[long]$restored.Payload.data.version; audit_events=[int]$parts[0]; outbox_events=[int]$parts[1]; private_event_copies=[int]$parts[2] }; assertions=$assertions }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report=$reportFile; sha256=$hash; passed=$passed; assertions=$assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    if ($original -and $updatedVersion -gt 0) {
        $currentName = Invoke-Database "SELECT value->>'site_name' FROM configuration.setting_translations translation JOIN configuration.settings setting ON setting.id=translation.setting_id WHERE setting.name='general' AND translation.locale='en';" -Scalar
        if ($currentName -like 'FAUCON TECH QA*') {
            $currentVersion = [long](Invoke-Database 'SELECT version FROM configuration.revisions WHERE id=1;' -Scalar)
            Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/configuration/public" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (New-UpdateBody $original $currentVersion) | Out-Null
        }
    }
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='public_configuration'; DELETE FROM platform.outbox_events WHERE aggregate_type='public_configuration' AND payload->>'actor_public_id'='$adminId'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
