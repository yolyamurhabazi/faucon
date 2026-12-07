param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/instructor-application-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$privateRoot = [IO.Path]::GetFullPath((Join-Path $workspace 'apps/backend/var/private/instructor-applications'))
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
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function New-TestSession([string]$AccountId) {
    $sessionId = [guid]::NewGuid().ToString(); $session = New-Secret; $csrf = New-Secret
    Invoke-Database "INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$AccountId'::uuid,1); INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$AccountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');" | Out-Null
    [pscustomobject]@{ ID = $sessionId; Cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"; Csrf = $csrf.Raw }
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $handler = [Net.Http.HttpClientHandler]::new(); $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler); $client.Timeout = [TimeSpan]::FromSeconds(30)
    $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::new($Method), $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Accept', 'application/json'); [void]$message.Headers.TryAddWithoutValidation('Accept-Language', 'fr')
    if ($Cookie) { [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie) }
    if ($Csrf) { [void]$message.Headers.TryAddWithoutValidation('X-CSRF-Token', $Csrf) }
    if ($Key) { [void]$message.Headers.TryAddWithoutValidation('Idempotency-Key', $Key) }
    if ($Body) { $message.Content = [Net.Http.StringContent]::new($Body, [Text.Encoding]::UTF8, 'application/json') }
    try {
        $response = $client.SendAsync($message).GetAwaiter().GetResult(); $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
        [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$raw }
    }
    finally { $message.Dispose(); $client.Dispose(); $handler.Dispose() }
}

function Invoke-PrivateFile([string]$Uri, [string]$Cookie) {
    $handler = [Net.Http.HttpClientHandler]::new(); $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler); $client.Timeout = [TimeSpan]::FromSeconds(30)
    $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie)
    try {
        $response = $client.SendAsync($message).GetAwaiter().GetResult(); $bytes = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
        [pscustomobject]@{ Status = [int]$response.StatusCode; MediaType = [string]$response.Content.Headers.ContentType.MediaType; Bytes = $bytes }
    }
    finally { $message.Dispose(); $client.Dispose(); $handler.Dispose() }
}

function Invoke-Html([string]$Uri, [string]$Cookie) {
    $handler = [Net.Http.HttpClientHandler]::new(); $handler.UseCookies = $false
    $client = [Net.Http.HttpClient]::new($handler); $message = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::Get, $Uri)
    [void]$message.Headers.TryAddWithoutValidation('Cookie', $Cookie); [void]$message.Headers.TryAddWithoutValidation('Accept', 'text/html')
    try { $response = $client.SendAsync($message).GetAwaiter().GetResult(); [pscustomobject]@{ Status = [int]$response.StatusCode; Content = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult() } }
    finally { $message.Dispose(); $client.Dispose(); $handler.Dispose() }
}

$applicantId = [guid]::NewGuid().ToString(); $reviewerId = [guid]::NewGuid().ToString(); $applicationId = [guid]::NewGuid().ToString(); $fileId = [guid]::NewGuid().ToString(); $suffix = $applicationId.Substring(0, 8)
$secretDescription = "DOSSIER-PRIVE-$suffix"; $secretNote = "NOTE-PRIVEE-$suffix"; $applicationDirectory = Join-Path $privateRoot $applicationId; $filePath = Join-Path $applicationDirectory "$fileId.pdf"
$categoryId = Invoke-Database "SELECT id::text FROM learning.categories WHERE enabled ORDER BY display_order,id LIMIT 1;" -Scalar
if (-not $categoryId) { throw 'No enabled learning category is available.' }

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified,banned) VALUES
('$applicantId'::uuid,'candidate-admin-$suffix@example.test','Candidate Administration $suffix','candidate-admin-$suffix','active',true,false),
('$reviewerId'::uuid,'reviewer-admin-$suffix@example.test','Reviewer Administration $suffix','reviewer-admin-$suffix','active',true,false);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$reviewerId'::uuid,id,true FROM identity.roles WHERE code='admin';
INSERT INTO identity.instructor_applications(id,account_id,requested_role,description,status,submitted_at) VALUES('$applicationId'::uuid,'$applicantId'::uuid,'teacher','$secretDescription','pending',CURRENT_TIMESTAMP);
INSERT INTO identity.instructor_application_occupations(application_id,category_id) VALUES('$applicationId'::uuid,'$categoryId'::uuid);
INSERT INTO identity.instructor_application_files(id,application_id,purpose,storage_disk,storage_path,original_name,mime_type,extension,size_bytes,checksum_sha256,scan_status) VALUES('$fileId'::uuid,'$applicationId'::uuid,'identity_scan','instructor_private','$applicationId/$fileId.pdf','identity-$suffix.pdf','application/pdf','pdf',64,repeat('c',64),'clean');
"@ | Out-Null
    $applicant = New-TestSession $applicantId; $reviewer = New-TestSession $reviewerId
    New-Item -ItemType Directory -Force -Path $applicationDirectory | Out-Null
    $document = [Text.Encoding]::ASCII.GetBytes("%PDF-1.7`n% admin moderation proof $suffix`n%%EOF`n")
    [IO.File]::WriteAllBytes($filePath, $document)
    Invoke-Database "UPDATE identity.instructor_application_files SET size_bytes=$($document.Length) WHERE id='$fileId'::uuid;" | Out-Null

    $anonymous = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/instructor-applications"
    $unauthorized = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/instructor-applications" -Cookie $applicant.Cookie
    $listed = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/instructor-applications?search=$suffix&status=pending&role=teacher&page=1" -Cookie $reviewer.Cookie
    $shown = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/instructor-applications/$applicationId" -Cookie $reviewer.Cookie
    $privateFile = Invoke-PrivateFile "$WebBaseUrl/api/v3/admin/instructor-applications/$applicationId/files/$fileId" $reviewer.Cookie
    $page = Invoke-Html "$WebBaseUrl/panel/admin/instructor-applications?search=$suffix" $reviewer.Cookie

    $changeKey = [guid]::NewGuid().ToString(); $changeBody = @{ version = 1; note = $secretNote } | ConvertTo-Json -Compress
    $changed = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/instructor-applications/$applicationId/request-changes" -Cookie $reviewer.Cookie -Csrf $reviewer.Csrf -Key $changeKey -Body $changeBody
    $changeReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/instructor-applications/$applicationId/request-changes" -Cookie $reviewer.Cookie -Csrf $reviewer.Csrf -Key $changeKey -Body $changeBody
    $conflictBody = @{ version = 1; note = 'Une autre note' } | ConvertTo-Json -Compress
    $changeConflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/instructor-applications/$applicationId/request-changes" -Cookie $reviewer.Cookie -Csrf $reviewer.Csrf -Key $changeKey -Body $conflictBody

    $draftBody = @{ requested_role = 'teacher'; description = "$secretDescription-corrige"; category_ids = @($categoryId) } | ConvertTo-Json -Compress
    $draft = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $applicant.Cookie -Csrf $applicant.Csrf -Key ([guid]::NewGuid().ToString()) -Body $draftBody
    $resubmitted = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/instructor-application/submit" -Cookie $applicant.Cookie -Csrf $applicant.Csrf -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $acceptBody = @{ version = 4; note = '' } | ConvertTo-Json -Compress; $acceptKey = [guid]::NewGuid().ToString()
    $accepted = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/instructor-applications/$applicationId/accept" -Cookie $reviewer.Cookie -Csrf $reviewer.Csrf -Key $acceptKey -Body $acceptBody
    $acceptReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/instructor-applications/$applicationId/accept" -Cookie $reviewer.Cookie -Csrf $reviewer.Csrf -Key $acceptKey -Body $acceptBody
    $revokedApplicant = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/instructor-application" -Cookie $applicant.Cookie

    $state = Invoke-Database "SELECT application.status||'|'||application.administration_version::text||'|'||COALESCE((SELECT role.code::text FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=application.account_id AND link.is_primary),'')||'|'||(SELECT auth_version::text FROM identity.account_credentials WHERE account_id=application.account_id)||'|'||(SELECT count(*)::text FROM identity.sessions WHERE account_id=application.account_id AND revoked_at IS NULL)||'|'||(SELECT count(*)::text FROM platform.notifications WHERE recipient_id=application.account_id AND template_code='instructor_application.reviewed') FROM identity.instructor_applications application WHERE application.id='$applicationId'::uuid;" -Scalar
    $governance = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id='$applicationId' AND action IN ('identity.instructor_application.changes_requested','identity.instructor_application.accepted'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id='$applicationId' AND event_type IN ('InstructorApplicationChangesRequested','InstructorApplicationAccepted'))::text||'|'||(NOT EXISTS(SELECT 1 FROM platform.audit_events WHERE resource_public_id='$applicationId' AND changes::text ILIKE '%$secretNote%'))::text||'|'||(NOT EXISTS(SELECT 1 FROM platform.outbox_events WHERE aggregate_id='$applicationId' AND payload::text ILIKE '%$secretDescription%'))::text;" -Scalar
    $assertions = [ordered]@{
        migration_100_applied = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 100
        anonymous_is_rejected = $anonymous.Status -eq 401
        permission_is_enforced = $unauthorized.Status -eq 403
        filtered_list_is_available_through_next = $listed.Status -eq 200 -and @($listed.Payload.data).Count -eq 1 -and $listed.Payload.data[0].public_id -eq $applicationId -and [bool]$listed.Payload.meta.permissions.accept
        authorized_detail_contains_no_storage_path = $shown.Status -eq 200 -and $shown.Payload.data.description -eq $secretDescription -and -not $shown.Raw.Contains('storage_path') -and -not $shown.Raw.Contains('instructor_private')
        private_file_is_permission_protected_and_streamed = $privateFile.Status -eq 200 -and $privateFile.MediaType -eq 'application/pdf' -and $privateFile.Bytes.Length -eq $document.Length
        next_page_preserves_existing_shell_and_design = $page.Status -eq 200 -and $page.Content.Contains('Candidatures formateur') -and $page.Content.Contains('discovery-shell')
        changes_are_versioned_and_notified = $changed.Status -eq 200 -and $changed.Payload.data.application.status -eq 'changes_requested' -and [int]$changed.Payload.data.application.version -eq 2
        change_replay_is_exact = $changeReplay.Status -eq 200 -and [bool]$changeReplay.Payload.data.reused -and [int]$changeReplay.Payload.data.application.version -eq 2
        changed_replay_is_rejected = $changeConflict.Status -eq 409 -and $changeConflict.Payload.error.code -eq 'idempotency_conflict'
        applicant_can_correct_and_resubmit = $draft.Status -eq 200 -and $resubmitted.Status -eq 200 -and $resubmitted.Payload.data.application.status -eq 'pending'
        acceptance_grants_requested_role = $accepted.Status -eq 200 -and $accepted.Payload.data.application.status -eq 'accepted' -and [int]$accepted.Payload.data.application.version -eq 5
        acceptance_replay_is_exact = $acceptReplay.Status -eq 200 -and [bool]$acceptReplay.Payload.data.reused
        role_change_revokes_old_session = $revokedApplicant.Status -eq 401
        persistent_state_is_authoritative = $state -eq 'accepted|5|teacher|2|0|2'
        audit_and_outbox_exclude_private_values = $governance -eq '2|2|true|true'
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{ schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o'); result = if ($passed) { 'passed' } else { 'failed' }; assertions = $assertions; evidence = [ordered]@{ application_public_id = $applicationId; state = $state; governance = $governance } }
    $destination = Join-Path $workspace $ReportPath; New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    try {
        Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$applicantId'::uuid,'$reviewerId'::uuid); DELETE FROM platform.audit_events WHERE resource_type='instructor_application' AND resource_public_id='$applicationId'; DELETE FROM platform.outbox_events WHERE aggregate_type='instructor_application' AND aggregate_id='$applicationId'; DELETE FROM identity.instructor_applications WHERE id='$applicationId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$applicantId'::uuid,'$reviewerId'::uuid);" | Out-Null
    }
    catch { Write-Warning "Instructor administration database cleanup failed: $($_.Exception.Message)" }
    $resolvedRoot = $privateRoot.TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar; $resolvedDirectory = [IO.Path]::GetFullPath($applicationDirectory)
    if ($resolvedDirectory.StartsWith($resolvedRoot, [StringComparison]::OrdinalIgnoreCase) -and (Test-Path -LiteralPath $resolvedDirectory)) { Remove-Item -LiteralPath $resolvedDirectory -Recurse -Force }
}
