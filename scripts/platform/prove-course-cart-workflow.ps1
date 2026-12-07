param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$courseId = 'b2700000-0000-4000-8000-000000000001'
$sessionId = 'b2700000-0000-4000-8000-000000000011'
$addKey = 'b2700000-0000-4000-8000-000000000021'
$removeKey = 'b2700000-0000-4000-8000-000000000022'
$anonymousKey = 'b2700000-0000-4000-8000-000000000023'
$slug = 'qa-authoritative-cart-runtime'
$originalVerification = $null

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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method $Method -Uri $Uri -Headers $headers -ContentType 'application/json' -Body '{}'
    $payload = $null
    if ($response.Content) { $payload = $response.Content | ConvertFrom-Json }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload }
}

$session = New-SessionSecret
$csrf = New-SessionSecret

try {
    $originalVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id = '$learnerId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'commerce_cart_item' AND context->>'course_public_id' = '$courseId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'commerce_cart_item' AND payload->>'course_public_id' = '$courseId';
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$addKey', '$removeKey', '$anonymousKey');
DELETE FROM commerce.cart_items WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$sessionId'::uuid;
UPDATE identity.accounts SET contact_verified = true WHERE id = '$learnerId'::uuid;

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9270001, '$instructorId'::uuid, '$instructorId'::uuid, '$slug', 'course', 'active', 90, 8500, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9270001, '$courseId'::uuid, 'fr', 'Panier autoritatif runtime', 'Prix et admissibilité décidés par le serveur.');

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$sessionId'::uuid, '$learnerId'::uuid, decode('$($session.Hash)', 'hex'), decode('$($csrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
"@ | Out-Null

    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $initial = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/cart" -Headers @{ Cookie = $cookie; Accept = 'application/json' }
    $coursePage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/$slug" -Headers @{ Cookie = $cookie }
    $endpoint = "$WebBaseUrl/api/v3/cart/courses/$slug"
    $created = Invoke-JsonRequest -Method POST -Uri $endpoint -Cookie $cookie -Csrf $csrf.Raw -Key $addKey
    $replayed = Invoke-JsonRequest -Method POST -Uri $endpoint -Cookie $cookie -Csrf $csrf.Raw -Key $addKey
    $itemId = $created.Payload.data.item_public_id
    $cartPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{ Cookie = $cookie }
    $removed = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/cart/items/$itemId" -Cookie $cookie -Csrf $csrf.Raw -Key $removeKey
    $replayedRemoval = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/cart/items/$itemId" -Cookie $cookie -Csrf $csrf.Raw -Key $removeKey
    $emptyPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{ Cookie = $cookie }
    $anonymousGet = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/cart"
    $anonymousAdd = Invoke-JsonRequest -Method POST -Uri $endpoint -Key $anonymousKey

    $trace = Invoke-Database "SELECT (SELECT count(*) FROM commerce.cart_items WHERE course_id='$courseId'::uuid)::text || '|' || (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_cart_item' AND payload->>'course_public_id'='$courseId')::text || '|' || (SELECT count(*) FROM platform.audit_events WHERE resource_type='commerce_cart_item' AND context->>'course_public_id'='$courseId')::text;" -Scalar
    $counts = $trace.Split('|')
    [pscustomobject]@{
        initial_item_count = [int]$initial.data.item_count
        course_page_status = [int]$coursePage.StatusCode
        course_page_contains_cart_action = $coursePage.Content.Contains('Ajouter au panier')
        add_status = $created.Status
        add_created = [bool]$created.Payload.data.created
        server_price_minor = [int]$created.Payload.data.cart.items[0].unit_price_minor
        cart_item_count_after_add = [int]$created.Payload.data.cart.item_count
        idempotent_add_same_item = $replayed.Payload.data.item_public_id -eq $itemId
        cart_page_status = [int]$cartPage.StatusCode
        cart_page_contains_course = $cartPage.Content.Contains('Panier autoritatif runtime')
        remove_status = $removed.Status
        removed = [bool]$removed.Payload.data.removed
        idempotent_remove_same_item = $replayedRemoval.Payload.data.item_public_id -eq $itemId
        final_item_count = [int]$removed.Payload.data.cart.item_count
        empty_page_contains_state = $emptyPage.Content.Contains('Votre panier est vide')
        database_cart_rows = [int]$counts[0]
        outbox_events = [int]$counts[1]
        audit_events = [int]$counts[2]
        anonymous_get_status = [int]$anonymousGet.StatusCode
        anonymous_add_status = $anonymousAdd.Status
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'commerce_cart_item' AND context->>'course_public_id' = '$courseId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'commerce_cart_item' AND payload->>'course_public_id' = '$courseId';
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$addKey', '$removeKey', '$anonymousKey');
DELETE FROM commerce.cart_items WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id = '$sessionId'::uuid;
"@ | Out-Null
    if ($originalVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $originalVerification WHERE id = '$learnerId'::uuid;" | Out-Null }
}
