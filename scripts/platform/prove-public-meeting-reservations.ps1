param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/public-meeting-reservations-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
Add-Type -AssemblyName System.Net.Http

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $DatabaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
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

function Test-Ready([string]$BaseUrl) {
    try {
        $response = Invoke-RestMethod "$($BaseUrl.TrimEnd('/'))/health/ready" -TimeoutSec 5
        return $response.success -eq $true -and $response.data.status -eq 'ready'
    }
    catch { return $false }
}

if (-not (Test-Ready $ApiBaseUrl)) { throw "The Go API is not ready at $ApiBaseUrl." }

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test -p 1 ./internal/meetingbookings ./internal/commerce -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Public meeting reservation integration tests failed.' }
}
finally { Pop-Location }

$instructorId = [guid]::NewGuid().ToString()
$learnerId = [guid]::NewGuid().ToString()
$meetingId = [guid]::NewGuid().ToString()
$slotId = [guid]::NewGuid().ToString()
$username = "public-meeting-$($instructorId.Substring(0,8))"
$reservationKey = [guid]::NewGuid().ToString()
$bookingId = ''
$date = (Get-Date).ToUniversalTime().Date.AddDays(3)
$bookingDate = $date.ToString('yyyy-MM-dd')
$dayLabel = $date.DayOfWeek.ToString().ToLowerInvariant()

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,username,display_name,status,contact_verified,banned) VALUES
('$instructorId'::uuid,'$username','Formatrice publique QA','active',true,false),
('$learnerId'::uuid,'learner-$($learnerId.Substring(0,8))','Apprenant réservation QA','active',true,false);
INSERT INTO identity.account_profiles(account_id,headline,bio) VALUES
('$instructorId'::uuid,'Experte produit','Accompagnement professionnel vérifié.');
INSERT INTO identity.account_preferences(account_id,timezone) VALUES('$instructorId'::uuid,'UTC');
INSERT INTO learning.instructor_meetings(id,creator_id,currency,online_amount_minor,discount_percent,disabled,created_at,updated_at)
VALUES('$meetingId'::uuid,'$instructorId'::uuid,'USD',5000,10,false,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.instructor_meeting_times(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,description,created_at,updated_at)
VALUES('$slotId'::uuid,'$meetingId'::uuid,'online','$dayLabel','14:00-15:00','14:00','15:00','Session publique de validation',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null
    $learner = New-TestSession $learnerId

    $availability = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/instructors/$username/meetings?date=$bookingDate"
    $page = Invoke-WebRequest -UseBasicParsing -TimeoutSec 30 -Uri "$WebBaseUrl/users/$username/meetings?date=$bookingDate"
    $body = @{ slot_public_id = $slotId; date = $bookingDate; meeting_type = 'online'; participant_count = 1; description = 'Validation du parcours public' } | ConvertTo-Json -Compress
    $anonymous = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/instructors/$username/meeting-bookings" -Key ([guid]::NewGuid().ToString()) -Body $body
    $missingCsrf = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/instructors/$username/meeting-bookings" -Cookie $learner.Cookie -Key ([guid]::NewGuid().ToString()) -Body $body
    $reserved = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/instructors/$username/meeting-bookings" -Cookie $learner.Cookie -Csrf $learner.Csrf -Key $reservationKey -Body $body
    if ($reserved.Status -eq 201) { $bookingId = [string]$reserved.Payload.data.booking_public_id }
    $replay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/instructors/$username/meeting-bookings" -Cookie $learner.Cookie -Csrf $learner.Csrf -Key $reservationKey -Body $body
    $afterReservation = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/instructors/$username/meetings?date=$bookingDate"

    $persistence = if ($bookingId) {
        Invoke-Database "SELECT booking.status||'|'||booking.paid_amount_minor::text||'|'||(booking.checkout_expires_at>CURRENT_TIMESTAMP)::text||'|'||(cart.id IS NOT NULL)::text FROM learning.meeting_bookings booking LEFT JOIN commerce.cart_items cart ON cart.meeting_booking_id=booking.id AND cart.account_id='$learnerId'::uuid WHERE booking.id='$bookingId'::uuid;" -Scalar
    } else { '' }
    $evidence = if ($bookingId) {
        Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$bookingId' AND action='learning.meeting_booking.created')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$bookingId' AND event_type='MeetingBookingCreated')::text;" -Scalar
    } else { '' }

    $openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
    $authorization = Get-Content -Raw (Join-Path $workspace 'docs/migration-v3/reports/authorization-v3.json') | ConvertFrom-Json
    $slot = if ($availability.Status -eq 200) { @($availability.Payload.data.slots)[0] } else { $null }
    $assertions = [ordered]@{
        migration_89_applied = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 89
        api_and_web_are_reachable = (Test-Ready $ApiBaseUrl) -and [int]$page.StatusCode -eq 200
        public_availability_is_visible = $availability.Status -eq 200 -and $availability.Payload.data.instructor.username -eq $username -and @($availability.Payload.data.slots).Count -eq 1
        pricing_is_server_authoritative = $null -ne $slot -and [int64]$slot.online_price_minor -eq 4500
        native_page_preserves_booking_ui = $page.Content.Contains('Formatrice publique QA') -and $page.Content.Contains('Session publique de validation')
        anonymous_mutation_is_rejected = $anonymous.Status -in @(401,403) -and $anonymous.Payload.success -eq $false
        csrf_is_required = $missingCsrf.Status -eq 403
        bff_reservation_succeeds = $reserved.Status -eq 201 -and [int64]$reserved.Payload.data.amount_minor -eq 4500 -and $reserved.Payload.data.redirect_to -eq '/cart'
        reservation_is_idempotent = $replay.Status -eq 200 -and [bool]$replay.Payload.data.reused -and $replay.Payload.data.booking_public_id -eq $bookingId
        slot_is_held_after_checkout_creation = $afterReservation.Status -eq 200 -and @($afterReservation.Payload.data.slots).Count -eq 0
        booking_and_cart_are_atomic = $persistence -eq 'pending|4500|true|true'
        audit_and_outbox_are_atomic = $evidence -eq '1|1'
        openapi_has_both_public_operations = $null -ne $openapi.paths.'/api/v3/instructors/{username}/meetings'.get -and $null -ne $openapi.paths.'/api/v3/instructors/{username}/meeting-bookings'.post
        authorization_catalog_is_current = [int]$authorization.operations -ge 327 -and ($null -eq $authorization.missing_permissions -or $authorization.missing_permissions.Count -eq 0)
        repository_and_payment_tests_pass = $true
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        result = if ($passed) { 'passed' } else { 'failed' }
        assertions = $assertions
        evidence = [ordered]@{ booking_public_id = $bookingId; persistence = $persistence; audit_and_outbox = $evidence; selected_date = $bookingDate; amount_minor = 4500; currency = 'USD' }
    }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database @"
DELETE FROM commerce.cart_items WHERE meeting_booking_id IN (SELECT id FROM learning.meeting_bookings WHERE meeting_time_id='$slotId'::uuid);
DELETE FROM platform.idempotency_keys WHERE owner_public_id='$learnerId'::uuid;
DELETE FROM platform.audit_events WHERE actor_public_id='$learnerId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_id IN (SELECT id::text FROM learning.meeting_bookings WHERE meeting_time_id='$slotId'::uuid);
DELETE FROM learning.meeting_bookings WHERE meeting_time_id='$slotId'::uuid;
DELETE FROM learning.instructor_meeting_times WHERE id='$slotId'::uuid;
DELETE FROM learning.instructor_meetings WHERE id='$meetingId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$instructorId'::uuid,'$learnerId'::uuid);
"@ | Out-Null
}
