param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = 'b2800000-0000-4000-8000-000000000001'
$instructorId = 'b2800000-0000-4000-8000-000000000002'
$courseId = 'b2800000-0000-4000-8000-000000000003'
$sessionId = 'b2800000-0000-4000-8000-000000000004'
$checkoutKey = 'b2800000-0000-4000-8000-000000000005'
$anonymousKey = 'b2800000-0000-4000-8000-000000000006'
$slug = 'qa-immutable-checkout-runtime'
$orderId = ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param(
        [Parameter(Mandatory)][string]$Method,
        [Parameter(Mandatory)][string]$Uri,
        [string]$Body = '{}',
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = ''
    )
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method $Method -Uri $Uri -Headers $headers -ContentType 'application/json' -Body $Body
    $payload = $null
    if ($response.Content) { $payload = $response.Content | ConvertFrom-Json }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload }
}

$session = New-SessionSecret
$csrf = New-SessionSecret

try {
    Invoke-Database @"
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$checkoutKey', '$anonymousKey');
DELETE FROM platform.audit_events WHERE resource_type = 'commerce_order' AND actor_public_id = '$learnerId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_type = 'commerce_order' AND aggregate_id IN (SELECT id::text FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.orders WHERE account_id = '$learnerId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id = '$learnerId'::uuid OR course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE account_id = '$learnerId'::uuid OR course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$sessionId'::uuid OR account_id = '$learnerId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);

INSERT INTO identity.accounts (id, legacy_id, display_name, username, email, status, contact_verified)
VALUES ('$learnerId'::uuid, -9280001, 'Acheteur QA', 'qa_checkout_buyer', 'qa-checkout-buyer@example.invalid', 'active', true),
       ('$instructorId'::uuid, -9280002, 'Formateur QA', 'qa_checkout_teacher', 'qa-checkout-teacher@example.invalid', 'active', true);
INSERT INTO identity.account_credentials (account_id, auth_version)
VALUES ('$learnerId'::uuid, 1), ('$instructorId'::uuid, 1);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9280003, '$instructorId'::uuid, '$instructorId'::uuid, '$slug', 'course', 'active', 120, 8500, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9280003, '$courseId'::uuid, 'fr', 'Commande immuable runtime', 'Le prix est figé par le serveur avant tout paiement.');
INSERT INTO commerce.cart_items (account_id, course_id)
VALUES ('$learnerId'::uuid, '$courseId'::uuid);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
VALUES ('$sessionId'::uuid, '$learnerId'::uuid, decode('$($session.Hash)', 'hex'), decode('$($csrf.Hash)', 'hex'), 1, CURRENT_TIMESTAMP + INTERVAL '30 minutes');
"@ | Out-Null

    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $cartPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{ Cookie = $cookie }
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Body '{"currency":"USD"}' -Cookie $cookie -Csrf $csrf.Raw -Key $checkoutKey
    if (-not $created.Payload.data.order.public_id) { throw 'Checkout did not return an order.' }
    $orderId = $created.Payload.data.order.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Body '{"currency":"USD"}' -Cookie $cookie -Csrf $csrf.Raw -Key $checkoutKey

    Invoke-Database "UPDATE learning.courses SET price_minor = 15000, updated_at = CURRENT_TIMESTAMP WHERE id = '$courseId'::uuid;" | Out-Null

    $orderResponse = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Headers @{ Cookie = $cookie; Accept = 'application/json' }
    $orderPayload = $orderResponse.Content | ConvertFrom-Json
    $checkoutPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $cookie }
    $anonymousCreate = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Body '{"currency":"USD"}' -Key $anonymousKey
    $anonymousRead = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Headers @{ Accept = 'application/json' }

    $trace = Invoke-Database "SELECT (SELECT count(*) FROM commerce.orders WHERE id='$orderId'::uuid)::text || '|' || (SELECT count(*) FROM commerce.order_items WHERE order_id='$orderId'::uuid)::text || '|' || (SELECT count(*) FROM commerce.cart_items WHERE account_id='$learnerId'::uuid)::text || '|' || (SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid)::text || '|' || (SELECT count(*) FROM commerce.payment_attempts WHERE order_id='$orderId'::uuid)::text || '|' || (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id='$orderId')::text || '|' || (SELECT count(*) FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id='$orderId')::text || '|' || (SELECT total_minor FROM commerce.orders WHERE id='$orderId'::uuid)::text || '|' || (SELECT unit_price_minor FROM commerce.order_items WHERE order_id='$orderId'::uuid LIMIT 1)::text;" -Scalar
    $counts = $trace.Split('|')

    [pscustomobject]@{
        cart_page_status = [int]$cartPage.StatusCode
        cart_page_contains_prepare_action = $cartPage.Content.Contains('Préparer la commande USD')
        created_status = $created.Status
        order_status = $created.Payload.data.order.status
        order_reference = $created.Payload.data.order.reference
        server_snapshot_total_minor = [int]$created.Payload.data.order.total_minor
        can_pay = [bool]$created.Payload.data.order.can_pay
        payment_method_count = @($created.Payload.data.order.payment_methods).Count
        idempotent_replay_same_order = $replayed.Payload.data.order.public_id -eq $orderId
        immutable_after_catalog_price_change = [int]$orderPayload.data.total_minor -eq 8500 -and [int]$orderPayload.data.items[0].unit_price_minor -eq 8500
        checkout_page_status = [int]$checkoutPage.StatusCode
        checkout_page_contains_order = $checkoutPage.Content.Contains('Commande immuable runtime')
        checkout_page_explains_unconfigured_payment = $checkoutPage.Content.Contains('Aucun moyen de paiement configuré')
        database_order_rows = [int]$counts[0]
        database_order_item_rows = [int]$counts[1]
        cart_rows_preserved = [int]$counts[2]
        enrollment_rows = [int]$counts[3]
        payment_attempt_rows = [int]$counts[4]
        outbox_events = [int]$counts[5]
        audit_events = [int]$counts[6]
        database_total_minor = [int]$counts[7]
        database_item_price_minor = [int]$counts[8]
        anonymous_create_status = $anonymousCreate.Status
        anonymous_read_status = [int]$anonymousRead.StatusCode
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$checkoutKey', '$anonymousKey');
DELETE FROM platform.audit_events WHERE resource_type = 'commerce_order' AND actor_public_id = '$learnerId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_type = 'commerce_order' AND aggregate_id IN (SELECT id::text FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id = '$learnerId'::uuid);
DELETE FROM commerce.orders WHERE account_id = '$learnerId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id = '$learnerId'::uuid OR course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE account_id = '$learnerId'::uuid OR course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$sessionId'::uuid OR account_id = '$learnerId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);
"@ | Out-Null
}
