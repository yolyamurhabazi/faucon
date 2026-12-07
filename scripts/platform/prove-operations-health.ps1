param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/operations-health-v3.json'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $memberId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$adminSessionId, $memberSessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$suffix = $adminId.Substring(0, 8)

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JSON([string]$Uri, [string]$Cookie = '') {
    $headers = @{ Accept = 'application/json' }; if ($Cookie) { $headers.Cookie = $Cookie }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers $headers
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}

$adminSession = New-SessionSecret
$adminCsrf = New-SessionSecret
$memberSession = New-SessionSecret
$memberCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
$memberCookie = "lms_session_v3=$($memberSession.Raw); lms_csrf_v3=$($memberCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'operations-admin-$suffix@example.test','Administrateur exploitation QA','active',true),
('$memberId'::uuid,'operations-member-$suffix@example.test','Membre exploitation QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$memberId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '20 minutes'),
('$memberSessionId'::uuid,'$memberId'::uuid,decode('$($memberSession.Hash)','hex'),decode('$($memberCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '20 minutes');
"@ | Out-Null

    $anonymous = Invoke-JSON "$WebBaseUrl/api/v3/admin/operations/health"
    $member = Invoke-JSON "$WebBaseUrl/api/v3/admin/operations/health" $memberCookie
    $admin = Invoke-JSON "$WebBaseUrl/api/v3/admin/operations/health" $adminCookie
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/operations" -Headers @{ Cookie = $adminCookie }
    $expected = Invoke-Database "SELECT (SELECT count(*) FROM platform.outbox_events WHERE published_at IS NULL AND failed_at IS NULL)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE failed_at IS NOT NULL)::text||'|'||(SELECT count(*) FROM commerce.payment_webhook_events WHERE processing_status='failed')::text||'|'||(SELECT count(*) FROM commerce.payment_reconciliation_runs WHERE status='review_required')::text||'|'||(SELECT count(*) FROM commerce.payout_requests WHERE status='requested')::text||'|'||(SELECT count(*) FROM platform.idempotency_keys WHERE expires_at<CURRENT_TIMESTAMP)::text;" -Scalar
    $parts = $expected.Split('|')
    $raw = [string]$admin.Raw
    $privacy = -not ($raw -match '(?i)payload|provider_reference|email|password|token|secret')
    $exact = [int64]$admin.Payload.data.outbox.pending -eq [int64]$parts[0] -and [int64]$admin.Payload.data.outbox.failed -eq [int64]$parts[1] -and [int64]$admin.Payload.data.payments.webhooks_failed -eq [int64]$parts[2] -and [int64]$admin.Payload.data.payments.reconciliations_requiring_review -eq [int64]$parts[3] -and [int64]$admin.Payload.data.payments.payouts_requested -eq [int64]$parts[4] -and [int64]$admin.Payload.data.maintenance.expired_idempotency_keys -eq [int64]$parts[5]
    $proof = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        security = [ordered]@{ anonymous = $anonymous.Status; non_admin = $member.Status; administrator = $admin.Status; aggregate_only = $privacy }
        dependencies = [ordered]@{ database = [string]$admin.Payload.data.database.status; redis = [string]$admin.Payload.data.redis.status; migration = [int64]$admin.Payload.data.database.migration_version; event_stream_length = [int64]$admin.Payload.data.redis.event_stream_length }
        queues = [ordered]@{ exact_database_aggregates = $exact; outbox_pending = [int64]$admin.Payload.data.outbox.pending; outbox_failed = [int64]$admin.Payload.data.outbox.failed; webhook_failed = [int64]$admin.Payload.data.payments.webhooks_failed; reconciliation_review = [int64]$admin.Payload.data.payments.reconciliations_requiring_review; payouts_requested = [int64]$admin.Payload.data.payments.payouts_requested; expired_idempotency = [int64]$admin.Payload.data.maintenance.expired_idempotency_keys }
        interface = [ordered]@{ status = [int]$page.StatusCode; workspace = $page.Content.Contains('État de la plateforme') -and $page.Content.Contains('PostgreSQL') -and $page.Content.Contains('Outbox PostgreSQL') }
    }
    $valid = $proof.security.anonymous -eq 401 -and $proof.security.non_admin -eq 403 -and $proof.security.administrator -eq 200 -and $proof.security.aggregate_only -and $proof.dependencies.database -eq 'ready' -and $proof.dependencies.redis -eq 'ready' -and $proof.dependencies.migration -ge 78 -and $proof.queues.exact_database_aggregates -and $proof.interface.status -eq 200 -and $proof.interface.workspace
    if (-not $valid) { throw "Operations health proof failed: $($proof | ConvertTo-Json -Depth 8 -Compress)" }
    $destination = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '../..')) $ReportPath
    $proof | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; security = 'session|verified|strict-admin|permission|aggregate-only'; runtime = 'postgresql|redis|outbox|payments|next-ui' } | ConvertTo-Json
}
finally {
    Invoke-Database "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$memberId'::uuid);" | Out-Null
}
