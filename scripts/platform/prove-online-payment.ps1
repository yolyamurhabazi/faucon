param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/online-payment-v3.json'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$webhookSecret = 'qa-webhook-secret-with-at-least-32-characters'
$learnerId, $teacherId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$learnerSessionId = [guid]::NewGuid().ToString()
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $learnerId.Substring(0, 8)
$orderId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}
function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '', [hashtable]$ExtraHeaders = @{})
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    foreach ($header in $ExtraHeaders.GetEnumerator()) { $headers[$header.Key] = $header.Value }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; if ($Body) { $request.Body = $Body } }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}
function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}
function New-WebhookHeaders([string]$Body, [string]$Secret) {
    $timestamp = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
    $hmac = [Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($Secret))
    try { $digest = $hmac.ComputeHash([Text.Encoding]::UTF8.GetBytes("$timestamp.$Body")) } finally { $hmac.Dispose() }
    @{ 'X-LMS-Payment-Timestamp' = $timestamp; 'X-LMS-Payment-Signature' = 'sha256=' + (([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant()) }
}

$learnerSession = New-SessionSecret; $learnerCsrf = New-SessionSecret
$learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$learnerId'::uuid,'online-learner-$suffix@example.test','Apprenant paiement web QA','active',true),
('$teacherId'::uuid,'online-teacher-$suffix@example.test','Formateur paiement web QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$learnerId'::uuid,1),('$teacherId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$learnerSessionId'::uuid,'$learnerId'::uuid,decode('$($learnerSession.Hash)','hex'),decode('$($learnerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,$legacyId,'$teacherId'::uuid,'$teacherId'::uuid,'qa-online-payment-$suffix','course','active',75,18900,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary)
VALUES($legacyId,'$courseId'::uuid,'fr','Paiement web runtime','Capture signée et comptabilisée une seule fois.');
INSERT INTO commerce.cart_items(account_id,course_id) VALUES('$learnerId'::uuid,'$courseId'::uuid);
"@ | Out-Null

    $anonymousAvailability = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/me/payments/online"
    $availability = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/me/payments/online" -Cookie $learnerCookie; Assert-Status $availability @(200) 'provider availability'
    $checkoutBody = @{ currency = 'USD' } | ConvertTo-Json -Compress
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $checkoutBody; Assert-Status $checkout @(201) 'checkout'
    $orderId = [string]$checkout.Payload.data.order.public_id
    $checkoutPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $learnerCookie }

    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId/online-payment" -Cookie $learnerCookie -Key ([guid]::NewGuid().ToString())
    $initiationKey = [guid]::NewGuid().ToString()
    $initiated = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId/online-payment" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $initiationKey; Assert-Status $initiated @(201) 'online initiation'
    $replayedInitiation = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId/online-payment" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $initiationKey; Assert-Status $replayedInitiation @(201) 'online initiation replay'
    $providerReference = [string]$initiated.Payload.data.provider_reference
    $attemptId = [string]$initiated.Payload.data.attempt_id

    $returnPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $learnerCookie }
    $beforeWebhook = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.payment_attempts WHERE id='$attemptId'::uuid)||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid)::text;" -Scalar

    $captureBody = [ordered]@{ provider_event_id = "evt-capture-$suffix"; provider_reference = $providerReference; event_type = 'payment.captured'; amount_minor = 18900; currency = 'USD' } | ConvertTo-Json -Compress
    $invalidSignature = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $captureBody -ExtraHeaders @{ 'X-LMS-Payment-Timestamp' = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ'); 'X-LMS-Payment-Signature' = 'sha256=' + ('0' * 64) }
    $mismatchBody = [ordered]@{ provider_event_id = "evt-mismatch-$suffix"; provider_reference = $providerReference; event_type = 'payment.captured'; amount_minor = 1; currency = 'USD' } | ConvertTo-Json -Compress
    $mismatch = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $mismatchBody -ExtraHeaders (New-WebhookHeaders -Body $mismatchBody -Secret $webhookSecret)
    $mismatchReplay = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $mismatchBody -ExtraHeaders (New-WebhookHeaders -Body $mismatchBody -Secret $webhookSecret)
    $divergentBody = [ordered]@{ provider_event_id = "evt-mismatch-$suffix"; provider_reference = $providerReference; event_type = 'payment.captured'; amount_minor = 18900; currency = 'USD' } | ConvertTo-Json -Compress
    $divergentReplay = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $divergentBody -ExtraHeaders (New-WebhookHeaders -Body $divergentBody -Secret $webhookSecret)
    $captured = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $captureBody -ExtraHeaders (New-WebhookHeaders -Body $captureBody -Secret $webhookSecret); Assert-Status $captured @(200) 'capture webhook'
    $captureReplay = Invoke-JsonRequest -Method POST -Uri "$ApiBaseUrl/api/v3/webhooks/payments/qa_hosted" -Body $captureBody -ExtraHeaders (New-WebhookHeaders -Body $captureBody -Secret $webhookSecret); Assert-Status $captureReplay @(200) 'capture webhook replay'
    $finalOrder = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie; Assert-Status $finalOrder @(200) 'final order'
    $persistence = Invoke-Database "SELECT
      (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||
      (SELECT status FROM commerce.payment_attempts WHERE id='$attemptId'::uuid)||'|'||
      (SELECT count(*) FROM commerce.payment_attempts WHERE order_id='$orderId'::uuid)::text||'|'||
      (SELECT count(*) FROM commerce.payment_webhook_events WHERE provider='qa_hosted' AND provider_reference='$providerReference')::text||'|'||
      (SELECT count(*) FROM commerce.payment_webhook_events WHERE provider='qa_hosted' AND provider_reference='$providerReference' AND processing_status='failed')::text||'|'||
      (SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid AND status='active')::text||'|'||
      (SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid)::text||'|'||
      (SELECT count(*) FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id='$orderId'::uuid)::text||'|'||
      (SELECT count(*) FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id='$orderId'::uuid))::text||'|'||
      (SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0) FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id='$orderId'::uuid))::text||'|'||
      (SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0) FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id='$orderId'::uuid))::text||'|'||
      (SELECT purpose FROM commerce.ledger_accounts WHERE account_key='asset:qa_hosted:clearing:USD');" -Scalar

    $proof = [ordered]@{
        schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o')
        security = [ordered]@{ anonymous_availability = $anonymousAvailability.Status; missing_csrf = $missingCsrf.Status; invalid_signature = $invalidSignature.Status; mismatched_amount = $mismatch.Status; failed_event_replay = $mismatchReplay.Status; divergent_event_replay = $divergentReplay.Status }
        interface = [ordered]@{ provider_enabled = [bool]$availability.Payload.data.enabled; provider = [string]$availability.Payload.data.provider; checkout_page = [int]$checkoutPage.StatusCode; online_action_visible = $checkoutPage.Content.Contains('Payer en ligne') }
        idempotency = [ordered]@{ initiation_same_attempt = [string]$replayedInitiation.Payload.data.attempt_id -eq $attemptId; capture_reused = [bool]$captureReplay.Payload.data.reused }
        authority = [ordered]@{ return_page_status = [int]$returnPage.StatusCode; before_webhook = $beforeWebhook; browser_return_did_not_capture = $beforeWebhook -eq 'processing|redirected|0' }
        result = [ordered]@{ capture_status = $captured.Status; final_order_status = [string]$finalOrder.Payload.data.status; persistence = $persistence; atomic_once = $persistence -eq 'paid|captured|1|2|1|1|1|1|2|18900|18900|provider_clearing' }
    }
    $valid = $proof.security.anonymous_availability -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.invalid_signature -eq 401 -and $proof.security.mismatched_amount -eq 409 -and $proof.security.failed_event_replay -eq 409 -and $proof.security.divergent_event_replay -eq 409 -and $proof.interface.provider_enabled -and $proof.interface.online_action_visible -and $proof.idempotency.initiation_same_attempt -and $proof.idempotency.capture_reused -and $proof.authority.browser_return_did_not_capture -and $proof.result.atomic_once
    if (-not $valid) { throw "Online payment proof failed: $($proof | ConvertTo-Json -Depth 8 -Compress)" }
    $destination = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '../..')) $ReportPath
    $proof | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; security = 'session|csrf|hmac|replay-window|amount-currency'; persistence = $persistence } | ConvertTo-Json
}
finally {
    $retainedFinancialEvidence = if ($orderId) { [int](Invoke-Database "SELECT count(*) FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id='$orderId'::uuid;" -Scalar) } else { 0 }
    if ($retainedFinancialEvidence -gt 0) {
        # A posted ledger is deliberately immutable outside the isolated test database.
        # Keep the audited QA transaction, but deactivate its temporary identities/content.
        Invoke-Database "DELETE FROM identity.sessions WHERE account_id IN ('$learnerId'::uuid,'$teacherId'::uuid); UPDATE identity.accounts SET status='inactive',contact_verified=false,updated_at=CURRENT_TIMESTAMP WHERE id IN ('$learnerId'::uuid,'$teacherId'::uuid); UPDATE learning.courses SET status='inactive',updated_at=CURRENT_TIMESTAMP WHERE id='$courseId'::uuid;" | Out-Null
    }
    else {
    Invoke-Database @"
BEGIN;
SET LOCAL lms.allow_ledger_maintenance='true';
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_id IN (
  SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid
  UNION SELECT id::text FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)
);
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM commerce.payment_webhook_events WHERE provider='qa_hosted' AND provider_reference IN (SELECT provider_reference FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid));
DELETE FROM commerce.sales WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid));
DELETE FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.orders WHERE account_id='$learnerId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id='$learnerId'::uuid OR course_id='$courseId'::uuid;
DELETE FROM learning.enrollments WHERE account_id='$learnerId'::uuid OR course_id='$courseId'::uuid;
DELETE FROM learning.course_translations WHERE course_id='$courseId'::uuid;
DELETE FROM learning.courses WHERE id='$courseId'::uuid;
DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id IN ('$learnerId'::uuid,'$teacherId'::uuid) OR account.account_key='asset:qa_hosted:clearing:USD');
DELETE FROM identity.accounts WHERE id IN ('$learnerId'::uuid,'$teacherId'::uuid);
COMMIT;
"@ | Out-Null
    }
}
