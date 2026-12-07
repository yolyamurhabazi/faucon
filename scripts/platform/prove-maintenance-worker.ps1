param([string]$ReportPath = 'docs/migration-v3/reports/maintenance-worker-v3.json')

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
$scope = 'qa-maintenance-proof-' + [guid]::NewGuid().ToString()
$oldOne, $oldTwo, $recent = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

$auditId = ''
try {
    Invoke-Database "INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,expires_at) VALUES ('$scope','$oldOne',repeat('a',64),CURRENT_TIMESTAMP-INTERVAL '3 days'),('$scope','$oldTwo',repeat('b',64),CURRENT_TIMESTAMP-INTERVAL '2 days'),('$scope','$recent',repeat('c',64),CURRENT_TIMESTAMP-INTERVAL '1 hour');" | Out-Null
    $backend = Join-Path $root 'apps/backend'
    Push-Location $backend
    try {
        $logs = & wsl -d Ubuntu -- env "LMS_POSTGRES_URL=$databaseUrl" 'LMS_REDIS_ADDRESS=127.0.0.1:63790' 'LMS_REDIS_PASSWORD=lms_redis_local_only_change_me' /usr/local/go/bin/go run ./cmd/maintenance-worker -once -batch 10000 -idempotency-grace 24h 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0) { throw "Maintenance worker failed: $logs" }
    }
    finally { Pop-Location }

    $state = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER(WHERE idempotency_key='$recent')::text FROM platform.idempotency_keys WHERE scope='$scope';" -Scalar
    $parts = $state.Split('|')
    $audit = Invoke-Database "SELECT id::text||'|'||(changes->>'deleted_count')||'|'||(changes->>'grace_seconds')||'|'||(context->>'contains_private_data') FROM platform.audit_events WHERE actor_type='system' AND action='platform.idempotency.pruned' AND occurred_at>CURRENT_TIMESTAMP-INTERVAL '5 minutes' ORDER BY occurred_at DESC LIMIT 1;" -Scalar
    $auditParts = $audit.Split('|'); $auditId = $auditParts[0]
    $proof = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        status = 'PASS'
        database = 'lms_v3_test'
        retention = [ordered]@{ grace_seconds = [int64]$auditParts[2]; old_keys_removed = [int]$parts[0] -eq 1; recent_key_preserved = [int]$parts[1] -eq 1; deleted_in_cycle = [int64]$auditParts[1] }
        security = [ordered]@{ aggregate_audit = [string]$auditParts[3] -eq 'false'; key_logged = $logs.Contains($oldOne) -or $logs.Contains($oldTwo) -or $logs.Contains($recent); bounded_batch = 10000 }
    }
    $valid = $proof.retention.grace_seconds -eq 86400 -and $proof.retention.old_keys_removed -and $proof.retention.recent_key_preserved -and $proof.retention.deleted_in_cycle -ge 2 -and $proof.security.aggregate_audit -and -not $proof.security.key_logged
    if (-not $valid) { throw "Maintenance proof failed: $($proof | ConvertTo-Json -Depth 6 -Compress)" }
    $destination = Join-Path $root $ReportPath
    $proof | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; retention = 'expired-only|24h-grace|bounded|skip-locked'; audit = 'aggregate-only|no-key-logs' } | ConvertTo-Json
}
finally {
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE scope='$scope';" | Out-Null
    if ($auditId -match '^[0-9a-f-]{36}$') { Invoke-Database "DELETE FROM platform.audit_events WHERE id='$auditId'::uuid;" | Out-Null }
}
