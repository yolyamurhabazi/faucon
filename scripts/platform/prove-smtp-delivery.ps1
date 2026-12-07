param(
    [string]$Recipient = 'aubinmurhabaziyolya@gmail.com',
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$backend = Join-Path $root 'apps\backend'
$settings = @{}
Get-Content (Join-Path $root '.env') | ForEach-Object {
    if ($_ -match '^([^#=]+)=(.*)$') {
        $settings[$matches[1].Trim()] = $matches[2].Trim().Trim('"').Trim("'")
    }
}
foreach ($required in @('MAIL_HOST','MAIL_PORT','MAIL_USERNAME','MAIL_PASSWORD','MAIL_ENCRYPTION','MAIL_FROM_ADDRESS','MAIL_FROM_NAME')) {
    if ([string]::IsNullOrWhiteSpace($settings[$required])) { throw "Missing $required in .env." }
}
if ($Recipient -notmatch '^([^@]+)@(.+)$') { throw 'The SMTP proof recipient is invalid.' }

$accountId = [guid]::NewGuid().ToString()
$suffix = $accountId.Substring(0, 8)
$deliveryAddress = "$($matches[1])+lms-go-$suffix@$($matches[2])"
$eventId = ''

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $DatabaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

try {
    $pending = Invoke-Database "SELECT count(*) FROM platform.outbox_events WHERE event_type='IdentityChallengeRequested' AND published_at IS NULL AND failed_at IS NULL;" -Scalar
    if ([int]$pending -ne 0) { throw 'SMTP proof requires an empty identity delivery queue to avoid sending an unrelated message.' }

    Invoke-Database "INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$accountId'::uuid,'$deliveryAddress','SMTP delivery proof','active',false);" | Out-Null
    $body = @{ identifier = $deliveryAddress } | ConvertTo-Json
    $response = Invoke-WebRequest -UseBasicParsing -Method POST -Uri "$WebBaseUrl/api/v3/auth/email/request" -ContentType 'application/json' -Headers @{ Origin = $WebBaseUrl; Accept = 'application/json' } -Body $body
    if ([int]$response.StatusCode -ne 202) { throw "Challenge creation returned $($response.StatusCode)." }
    $challengeId = [string](($response.Content | ConvertFrom-Json).data.challenge_id)
    $eventId = Invoke-Database "SELECT id::text FROM platform.outbox_events WHERE event_type='IdentityChallengeRequested' AND payload->>'challenge_id'='$challengeId' ORDER BY created_at DESC LIMIT 1;" -Scalar
    if ([string]::IsNullOrWhiteSpace($eventId)) { throw 'The transactional outbox event was not created.' }

    $arguments = @(
        '--', 'env', 'LMS_SMTP_ENABLED=true', "LMS_SMTP_HOST=$($settings['MAIL_HOST'])",
        "LMS_SMTP_PORT=$($settings['MAIL_PORT'])", "LMS_SMTP_USERNAME=$($settings['MAIL_USERNAME'])",
        "LMS_SMTP_PASSWORD=$($settings['MAIL_PASSWORD'])", "LMS_SMTP_ENCRYPTION=$($settings['MAIL_ENCRYPTION'])",
        "LMS_SMTP_FROM_ADDRESS=$($settings['MAIL_FROM_ADDRESS'])", "LMS_SMTP_FROM_NAME=$($settings['MAIL_FROM_NAME'])",
        "LMS_POSTGRES_URL=$DatabaseUrl", 'LMS_PUBLIC_WEB_URL=http://localhost:3000',
        '/usr/local/go/bin/go', 'run', './cmd/email-worker', '-once'
    )
    Push-Location $backend
    try {
        & wsl @arguments
        if ($LASTEXITCODE -ne 0) { throw 'The Go SMTP worker did not receive an acceptance response.' }
    }
    finally {
        Pop-Location
    }

    $proof = Invoke-Database "SELECT (published_at IS NOT NULL)::int::text||'|'||attempts::text||'|'||(failed_at IS NULL)::int::text||'|'||(last_error IS NULL)::int::text||'|'||(metadata->>'contains_plaintext_secret'='false')::int::text FROM platform.outbox_events WHERE id='$eventId'::uuid;" -Scalar
    if ($proof -ne '1|1|1|1|1') { throw "Unexpected SMTP persistence proof: $proof" }
    $secretProof = Invoke-Database "SELECT (encrypted_delivery IS NOT NULL)::int::text||'|'||(octet_length(encrypted_delivery)>32)::int::text||'|'||(payload::text NOT LIKE '%$deliveryAddress%')::int::text FROM identity.challenges challenge JOIN platform.outbox_events event ON event.payload->>'challenge_id'=challenge.id::text WHERE event.id='$eventId'::uuid;" -Scalar
    if ($secretProof -ne '1|1|1') { throw "Challenge confidentiality proof failed: $secretProof" }

    [ordered]@{
        challenge_status = [int]$response.StatusCode
        worker_accepted = $true
        outbox_published_once = $proof
        encrypted_delivery = $secretProof
        recipient_alias = $deliveryAddress
        sender = $settings['MAIL_FROM_ADDRESS']
        transport = "$($settings['MAIL_HOST']):$($settings['MAIL_PORT']) STARTTLS"
    } | ConvertTo-Json
}
finally {
    if ($eventId) { Invoke-Database "DELETE FROM platform.outbox_events WHERE id='$eventId'::uuid;" | Out-Null }
    Invoke-Database "DELETE FROM identity.accounts WHERE id='$accountId'::uuid;" | Out-Null
}

