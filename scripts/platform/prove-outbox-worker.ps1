param(
    [string]$ReportPath = 'docs/migration-v3/reports/outbox-worker-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
$redisPassword = 'lms_redis_local_only_change_me'
$eventId = [guid]::NewGuid().ToString()
$suffix = $eventId.Substring(0, 8)
$stream = "lms:v3:qa:outbox:$suffix"
$inserted = $false

function Invoke-Database([string]$Sql) {
    $output = & wsl -d Ubuntu -- /usr/bin/psql $databaseUrl -XqAt -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'A guarded outbox proof database command failed.' }
    return ($output | Out-String).Trim()
}

function Invoke-Redis([string[]]$Arguments) {
    $output = & wsl -d Ubuntu -- /usr/bin/redis-cli -h 127.0.0.1 -p 63790 -a $redisPassword --no-auth-warning @Arguments
    if ($LASTEXITCODE -ne 0) { throw 'A guarded outbox proof Redis command failed.' }
    return ($output | Out-String).Trim()
}

try {
    $databaseName = Invoke-Database 'SELECT current_database();'
    if ($databaseName -ne 'lms_v3_test') { throw 'The outbox proof is hard-limited to lms_v3_test.' }
    Invoke-Redis @('DEL', $stream) | Out-Null
    Invoke-Database "INSERT INTO platform.outbox_events(id,aggregate_type,aggregate_id,event_type,payload,metadata,occurred_at) VALUES('$eventId'::uuid,'qa_outbox','$eventId','QAOutboxRuntimePublished','{`"resource_public_id`":`"$eventId`"}'::jsonb,'{`"contains_private_data`":false}'::jsonb,'1999-01-01T00:00:00Z');" | Out-Null
    $inserted = $true

    $command = "cd '/mnt/c/laragon/www/lms/apps/backend' && " +
        "LMS_POSTGRES_URL='$databaseUrl' LMS_REDIS_ADDRESS='127.0.0.1:63790' LMS_REDIS_PASSWORD='$redisPassword' " +
        "/usr/local/go/bin/go run ./cmd/outbox-worker -once -batch 1 -stream '$stream' -stream-max-length 1000"
    $workerOutput = & wsl -d Ubuntu -- sh -lc $command
    if ($LASTEXITCODE -ne 0) { throw 'The transactional outbox worker failed.' }

    $databaseState = Invoke-Database "SELECT (published_at IS NOT NULL)::text||'|'||attempts::text||'|'||COALESCE(locked_by,'')||'|'||COALESCE(last_error,'') FROM platform.outbox_events WHERE id='$eventId'::uuid;"
    $streamLength = [int](Invoke-Redis @('XLEN', $stream))
    $streamJson = Invoke-Redis @('--json', 'XRANGE', $stream, '-', '+', 'COUNT', '1')
    $streamData = $streamJson | ConvertFrom-Json -Depth 20 -NoEnumerate
    $fields = @($streamData[0][1])
    $fieldMap = @{}
    for ($index = 0; $index -lt $fields.Count; $index += 2) {
        $fieldMap[[string]$fields[$index]] = [string]$fields[$index + 1]
    }
    $containsPrivatePayload = ($workerOutput | Out-String).Contains('resource_public_id')
    $valid = $databaseState -eq 'true|1||' -and $streamLength -eq 1 -and $fieldMap.event_id -eq $eventId -and $fieldMap.event_type -eq 'QAOutboxRuntimePublished' -and -not $containsPrivatePayload
    if (-not $valid) {
        throw "Outbox proof failed: database=$databaseState stream_length=$streamLength event=$($fieldMap.event_id) type=$($fieldMap.event_type)"
    }

    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        status = 'PASS'
        database = 'lms_v3_test'
        transport = 'redis-stream-aof'
        delivery = [ordered]@{
            event_id = $eventId
            stream = $stream
            claimed = 1
            published = 1
            attempts = 1
            stream_entries = $streamLength
            event_identity_preserved = $true
        }
        security = [ordered]@{
            payload_logged = $containsPrivatePayload
            lease_released = $true
            database_truth_preserved = $true
        }
    }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8NoBOM
    [ordered]@{
        report = $destination
        sha256 = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
        delivery = 'postgresql-outbox|lease|redis-stream|published-marker'
    } | ConvertTo-Json
}
finally {
    if ($inserted) {
        Invoke-Database "DELETE FROM platform.outbox_events WHERE id='$eventId'::uuid;" | Out-Null
    }
    Invoke-Redis @('DEL', $stream) | Out-Null
}
