param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/instructor-application-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$privateRoot = [IO.Path]::GetFullPath((Join-Path $workspace 'apps/backend/var/private/instructor-applications'))
$fixtureRoot = [IO.Path]::GetFullPath((Join-Path $workspace 'storage/app/qa-instructor-application'))
Add-Type -AssemblyName System.Net.Http

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $DatabaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function New-Secret {
    $bytes = [byte[]]::new(32)
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($bytes) }
    finally { $generator.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) }
    finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function New-TestSession([string]$AccountId) {
    $sessionId = [guid]::NewGuid().ToString()
    $session = New-Secret
    $csrf = New-Secret
    Invoke-Database "INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$AccountId'::uuid,1); INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$AccountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');" | Out-Null
    [pscustomobject]@{ Cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"; Csrf = $csrf.Raw }
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(30)
    $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::new($Method), $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Accept', 'application/json')
    [void]$message.Headers.TryAddWithoutValidation('Accept-Language', 'fr')
    if ($Cookie) { [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie) }
    if ($Csrf) { [void]$message.Headers.TryAddWithoutValidation('X-CSRF-Token', $Csrf) }
    if ($Key) { [void]$message.Headers.TryAddWithoutValidation('Idempotency-Key', $Key) }
    if ($Body) { $message.Content = [Net.Http.StringContent]::new($Body, [Text.Encoding]::UTF8, 'application/json') }
    try {
        $response = $client.SendAsync($message).GetAwaiter().GetResult()
        $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
        [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$raw }
    }
    finally {
        $message.Dispose()
        $client.Dispose()
        $handler.Dispose()
    }
}

function Invoke-UploadRequest {
    param([string]$Uri, [string]$Path, [string]$Purpose, [string]$Cookie, [string]$Csrf, [string]$Key)
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(30)
    $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Post, $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Accept', 'application/json')
    [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie)
    [void]$message.Headers.TryAddWithoutValidation('X-CSRF-Token', $Csrf)
    [void]$message.Headers.TryAddWithoutValidation('Idempotency-Key', $Key)
    $multipart = [Net.Http.MultipartFormDataContent]::new()
    $document = [Net.Http.ByteArrayContent]::new([IO.File]::ReadAllBytes($Path))
    $document.Headers.ContentType = [Net.Http.Headers.MediaTypeHeaderValue]::Parse('application/pdf')
    $multipart.Add($document, 'file', [IO.Path]::GetFileName($Path))
    $multipart.Add([Net.Http.StringContent]::new($Purpose), 'purpose')
    $message.Content = $multipart
    try {
        $response = $client.SendAsync($message).GetAwaiter().GetResult()
        $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
        [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$raw }
    }
    finally {
        $message.Dispose()
        $client.Dispose()
        $handler.Dispose()
    }
}

function Invoke-HtmlRequest {
    param([string]$Uri, [string]$Cookie)
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(30)
    $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Accept', 'text/html')
    [void]$message.Headers.TryAddWithoutValidation('Accept-Language', 'fr')
    [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie)
    try {
        $response = $client.SendAsync($message).GetAwaiter().GetResult()
        [pscustomobject]@{ Status = [int]$response.StatusCode; Content = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult() }
    }
    finally {
        $message.Dispose()
        $client.Dispose()
        $handler.Dispose()
    }
}

function Test-Ready([string]$BaseUrl) {
    try {
        $response = Invoke-RestMethod "$($BaseUrl.TrimEnd('/'))/health/ready" -TimeoutSec 5
        return $response.success -eq $true -and $response.data.status -eq 'ready'
    }
    catch { return $false }
}

function Remove-VerifiedTree([string]$Path, [string]$AllowedRoot) {
    $resolvedRoot = [IO.Path]::GetFullPath($AllowedRoot).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    $resolvedPath = [IO.Path]::GetFullPath($Path)
    if (-not $resolvedPath.StartsWith($resolvedRoot, [StringComparison]::OrdinalIgnoreCase)) { throw "Refusing unsafe cleanup outside $resolvedRoot" }
    if (Test-Path -LiteralPath $resolvedPath) { Remove-Item -LiteralPath $resolvedPath -Recurse -Force }
}

if (-not (Test-Ready $ApiBaseUrl)) { throw "The Go API is not ready at $ApiBaseUrl." }

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/instructorapplications -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Instructor application integration tests failed.' }
}
finally { Pop-Location }

$ownerId = [guid]::NewGuid().ToString()
$outsiderId = [guid]::NewGuid().ToString()
$suffix = $ownerId.Substring(0, 8)
$secretDescription = "DESCRIPTION-PRIVEE-$suffix"
$privateFileName = "identite-privee-$suffix.pdf"
$categoryId = Invoke-Database "SELECT id::text FROM learning.categories WHERE enabled ORDER BY display_order,id LIMIT 1;" -Scalar
if (-not $categoryId) { throw 'No enabled learning category is available for the proof.' }
$applicationId = ''
$fileId = ''
$applicationDirectory = ''

try {
    New-Item -ItemType Directory -Force -Path $fixtureRoot | Out-Null
    $pdfPath = Join-Path $fixtureRoot $privateFileName
    [IO.File]::WriteAllBytes($pdfPath, [Text.Encoding]::ASCII.GetBytes("%PDF-1.7`n% private instructor proof`n1 0 obj<</Type/Catalog>>endobj`n%%EOF`n"))

    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified,banned) VALUES
('$ownerId'::uuid,'instructor-proof-$suffix@example.test','Candidate QA','instructor-proof-$suffix','active',true,false),
('$outsiderId'::uuid,'instructor-outsider-$suffix@example.test','Outsider QA','instructor-outsider-$suffix','active',true,false);
"@ | Out-Null
    $owner = New-TestSession $ownerId
    $outsider = New-TestSession $outsiderId

    $anonymous = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/instructor-application"
    $workspaceBefore = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie
    $pageBefore = Invoke-HtmlRequest -Uri "$WebBaseUrl/become-instructor" -Cookie $owner.Cookie
    $packagesPage = Invoke-HtmlRequest -Uri "$WebBaseUrl/become-instructor/packages" -Cookie $owner.Cookie

    $invalidBody = @{ requested_role = 'teacher'; description = $secretDescription; category_ids = @($categoryId, 'invalid-category') } | ConvertTo-Json -Compress
    $invalidCategory = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key ([guid]::NewGuid().ToString()) -Body $invalidBody
    $draftBody = @{ requested_role = 'teacher'; description = $secretDescription; category_ids = @($categoryId) } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Key ([guid]::NewGuid().ToString()) -Body $draftBody
    $draftKey = [guid]::NewGuid().ToString()
    $saved = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $draftKey -Body $draftBody
    if ($saved.Status -eq 200) { $applicationId = [string]$saved.Payload.data.application.public_id }
    $replayed = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $draftKey -Body $draftBody
    $changedBody = @{ requested_role = 'teacher'; description = "$secretDescription-changed"; category_ids = @($categoryId) } | ConvertTo-Json -Compress
    $conflict = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $draftKey -Body $changedBody

    $uploadKey = [guid]::NewGuid().ToString()
    $uploaded = Invoke-UploadRequest -Uri "$WebBaseUrl/api/v3/me/instructor-application/files" -Path $pdfPath -Purpose identity_scan -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $uploadKey
    if ($uploaded.Status -eq 201) {
        $identityFile = @($uploaded.Payload.data.application.files | Where-Object { $_.purpose -eq 'identity_scan' }) | Select-Object -First 1
        $fileId = [string]$identityFile.public_id
    }
    $uploadReplay = Invoke-UploadRequest -Uri "$WebBaseUrl/api/v3/me/instructor-application/files" -Path $pdfPath -Purpose identity_scan -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $uploadKey
    $outsiderWorkspace = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $outsider.Cookie
    $outsiderDelete = if ($fileId) { Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/instructor-application/files/$fileId" -Cookie $outsider.Cookie -Csrf $outsider.Csrf -Key ([guid]::NewGuid().ToString()) } else { $null }

    $submitKey = [guid]::NewGuid().ToString()
    $submitted = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/instructor-application/submit" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $submitKey -Body '{}'
    $submitReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/instructor-application/submit" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key $submitKey -Body '{}'
    $locked = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie -Csrf $owner.Csrf -Key ([guid]::NewGuid().ToString()) -Body $draftBody
    $workspaceAfter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $owner.Cookie

    if ($applicationId) { $applicationDirectory = Join-Path $privateRoot $applicationId }
    $physicalFiles = if ($applicationDirectory -and (Test-Path -LiteralPath $applicationDirectory)) { @(Get-ChildItem -LiteralPath $applicationDirectory -File).Count } else { 0 }
    $persistence = if ($applicationId) { Invoke-Database "SELECT application.status||'|'||(SELECT count(*) FROM identity.instructor_application_occupations WHERE application_id=application.id)::text||'|'||(SELECT count(*) FROM identity.instructor_application_files WHERE application_id=application.id AND deleted_at IS NULL)::text||'|'||COALESCE((SELECT scan_status FROM identity.instructor_application_files WHERE application_id=application.id AND deleted_at IS NULL LIMIT 1),'') FROM identity.instructor_applications application WHERE application.id='$applicationId'::uuid;" -Scalar } else { '' }
    $evidence = if ($applicationId) { Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id='$applicationId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id='$applicationId')::text||'|'||(NOT EXISTS(SELECT 1 FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id='$applicationId' AND (changes::text ILIKE '%$secretDescription%' OR changes::text ILIKE '%$privateFileName%' OR changes::text ILIKE '%storage_path%')))::text||'|'||(NOT EXISTS(SELECT 1 FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id='$applicationId' AND (payload::text ILIKE '%$secretDescription%' OR payload::text ILIKE '%$privateFileName%' OR payload::text ILIKE '%storage_path%')))::text;" -Scalar } else { '' }
    $databaseStoragePath = if ($fileId) { Invoke-Database "SELECT storage_path FROM identity.instructor_application_files WHERE id='$fileId'::uuid;" -Scalar } else { '' }

    $openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
    $authorization = Get-Content -Raw (Join-Path $workspace 'docs/migration-v3/reports/authorization-v3.json') | ConvertFrom-Json
    $noPathLeak = -not $workspaceAfter.Raw.Contains('storage_path') -and -not $workspaceAfter.Raw.Contains('instructor_private') -and -not $workspaceAfter.Raw.Contains($databaseStoragePath)
    $assertions = [ordered]@{
        migration_90_applied = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 90
        native_api_and_next_are_reachable = (Test-Ready $ApiBaseUrl) -and $pageBefore.Status -eq 200
        anonymous_access_is_rejected = $anonymous.Status -eq 401
        verified_workspace_is_private_and_available = $workspaceBefore.Status -eq 200 -and $null -eq $workspaceBefore.Payload.data.application -and @($workspaceBefore.Payload.data.categories).Count -ge 1
        existing_theme_shell_is_preserved = $pageBefore.Content.Contains('Devenir formateur ou organisation') -and $pageBefore.Content.Contains('discovery-shell')
        packages_do_not_invent_source_data = $packagesPage.Status -eq 200 -and $packagesPage.Content.Contains('Aucun forfait actif') -and @($workspaceBefore.Payload.data.packages).Count -eq 0
        malformed_category_is_rejected_atomically = $invalidCategory.Status -eq 422 -and $invalidCategory.Payload.error.code -eq 'validation_failed'
        csrf_is_required = $missingCsrf.Status -eq 403
        draft_is_saved_through_next_bff = $saved.Status -eq 200 -and $saved.Payload.data.application.requested_role -eq 'teacher' -and @($saved.Payload.data.application.category_ids).Count -eq 1
        draft_replay_is_idempotent = $replayed.Status -eq 200 -and [bool]$replayed.Payload.data.reused -and $replayed.Payload.data.application.public_id -eq $applicationId
        changed_replay_is_rejected = $conflict.Status -eq 409 -and $conflict.Payload.error.code -eq 'idempotency_conflict'
        identity_document_is_private_and_validated = $uploaded.Status -eq 201 -and $fileId -and $uploaded.Payload.data.application.files[0].scan_status -eq 'not_configured' -and $physicalFiles -eq 1
        upload_replay_does_not_duplicate_file = $uploadReplay.Status -eq 200 -and [bool]$uploadReplay.Payload.data.reused -and $physicalFiles -eq 1
        account_isolation_is_enforced = $outsiderWorkspace.Status -eq 200 -and $null -eq $outsiderWorkspace.Payload.data.application -and $null -ne $outsiderDelete -and $outsiderDelete.Status -eq 404
        submission_and_replay_are_safe = $submitted.Status -eq 200 -and $submitted.Payload.data.application.status -eq 'pending' -and $submitReplay.Status -eq 200 -and [bool]$submitReplay.Payload.data.reused
        pending_application_is_locked = $locked.Status -eq 409 -and $locked.Payload.error.code -eq 'application_state_conflict'
        database_state_is_complete = $persistence -eq 'pending|1|1|not_configured'
        audit_and_outbox_exclude_private_values = $evidence -eq '3|3|true|true'
        response_excludes_storage_details = $noPathLeak
        private_file_path_is_scoped = $databaseStoragePath -eq "$applicationId/$fileId.pdf" -and $physicalFiles -eq 1
        openapi_and_authorization_are_current = $null -ne $openapi.paths.'/api/v3/me/instructor-application'.get -and $null -ne $openapi.paths.'/api/v3/me/instructor-application/files'.post -and $null -ne $openapi.paths.'/api/v3/admin/instructor-applications'.get -and [int]$authorization.operations -eq 427 -and ($null -eq $authorization.missing_permissions -or @($authorization.missing_permissions).Count -eq 0)
        go_integration_tests_pass = $true
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        result = if ($passed) { 'passed' } else { 'failed' }
        assertions = $assertions
        evidence = [ordered]@{ application_public_id = $applicationId; file_public_id = $fileId; persistence = $persistence; audit_and_outbox = $evidence; physical_files = $physicalFiles; storage_path = $databaseStoragePath }
    }
    $destination = Join-Path $workspace $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    try {
        if ($applicationId) {
            Invoke-Database "DELETE FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id='$applicationId'; DELETE FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id='$applicationId'; DELETE FROM identity.instructor_applications WHERE id='$applicationId'::uuid;" | Out-Null
        }
        Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid);" | Out-Null
    }
    catch { Write-Warning "Instructor application database cleanup failed: $($_.Exception.Message)" }
    if ($applicationDirectory) {
        try { Remove-VerifiedTree -Path $applicationDirectory -AllowedRoot $privateRoot }
        catch { Write-Warning $_.Exception.Message }
    }
    try { Remove-VerifiedTree -Path $fixtureRoot -AllowedRoot (Join-Path $workspace 'storage/app') }
    catch { Write-Warning $_.Exception.Message }
}
