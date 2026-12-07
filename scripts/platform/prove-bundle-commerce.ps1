param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $learnerId, $teacherId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$courseOneId, $courseTwoId, $bundleId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$paymentAccountId = [guid]::NewGuid().ToString()
$adminSessionId, $learnerSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $bundleId.Substring(0, 8)
$slug = "qa-bundle-commerce-$suffix"
$orderId = $null
$paymentId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$adminSession = New-SessionSecret
$adminCsrf = New-SessionSecret
$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
$learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'bundle-admin-$suffix@example.test','Admin bundle runtime','active',true),
('$learnerId'::uuid,'bundle-learner-$suffix@example.test','Acheteur bundle runtime','active',true),
('$teacherId'::uuid,'bundle-teacher-$suffix@example.test','Formateur bundle runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$learnerId'::uuid,1),('$teacherId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$learnerSessionId'::uuid,'$learnerId'::uuid,decode('$($learnerSession.Hash)','hex'),decode('$($learnerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,access_days,created_at,updated_at) VALUES
('$courseOneId'::uuid,$legacyId-1,'$teacherId'::uuid,'$teacherId'::uuid,'qa-bundle-course-one-$suffix','course','active',45,7000,'USD',90,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$courseTwoId'::uuid,$legacyId-2,'$teacherId'::uuid,'$teacherId'::uuid,'qa-bundle-course-two-$suffix','course','active',60,9000,'USD',120,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES
($legacyId-11,'$courseOneId'::uuid,'fr','Cours runtime un'),
($legacyId-12,'$courseTwoId'::uuid,'fr','Cours runtime deux');
INSERT INTO learning.bundles(id,legacy_id,creator_id,teacher_id,slug,status,price_minor,currency,access_days,thumbnail,created_at,updated_at)
VALUES('$bundleId'::uuid,$legacyId-20,'$teacherId'::uuid,'$teacherId'::uuid,'$slug','active',12500,'USD',60,NULL,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.bundle_translations(legacy_id,bundle_id,locale,title,summary,description)
VALUES($legacyId-21,'$bundleId'::uuid,'fr','Pack commerce runtime','Deux cours dans un seul achat','Preuve HTTP de bout en bout du commerce des packs.');
INSERT INTO learning.bundle_courses(legacy_id,bundle_id,course_id,creator_id,display_order) VALUES
($legacyId-31,'$bundleId'::uuid,'$courseOneId'::uuid,'$teacherId'::uuid,1),
($legacyId-32,'$bundleId'::uuid,'$courseTwoId'::uuid,'$teacherId'::uuid,2);
INSERT INTO commerce.offline_payment_accounts(id,currency,account_details,status,created_by)
VALUES('$paymentAccountId'::uuid,'USD','{"Compte":"QA-BUNDLE"}'::jsonb,'active','$adminId'::uuid);
INSERT INTO commerce.offline_payment_account_translations(account_id,locale,title,instructions)
VALUES('$paymentAccountId'::uuid,'fr','Banque bundle runtime','Transférez le montant exact.');
"@ | Out-Null

    $detailPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/bundles/$slug"
    $anonymous = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/bundles/$slug" -Key ([guid]::NewGuid().ToString())
    $addKey = [guid]::NewGuid().ToString()
    $added = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/bundles/$slug" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $addKey
    Assert-Status $added @(201) 'bundle cart add'
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/bundles/$slug" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $addKey
    Assert-Status $replayed @(201) 'bundle cart replay'
    $cartPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{ Cookie = $learnerCookie }

    $checkoutBody = @{ currency = 'USD'; item_kind = 'bundle' } | ConvertTo-Json -Compress
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $checkoutBody
    Assert-Status $checkout @(201) 'bundle checkout'
    $orderId = [string]$checkout.Payload.data.order.public_id
    $orderReference = [string]$checkout.Payload.data.order.reference
    $checkoutPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $learnerCookie }

    $paymentBody = @{ payment_account_id = $paymentAccountId; reference_number = "PAY-BUNDLE-$suffix"; paid_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $paymentBody
    Assert-Status $submitted @(201) 'bundle payment submit'
    $paymentId = [string]$submitted.Payload.data.offline_payment.public_id
    $beforeApproval = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT count(*) FROM commerce.cart_items WHERE account_id='$learnerId'::uuid AND bundle_id='$bundleId'::uuid)::text||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND source_bundle_id='$bundleId'::uuid)::text;" -Scalar

    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":""}'
    Assert-Status $approved @(200) 'bundle payment approve'
    $activePurchases = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/purchases?status=active&page=1" -Cookie $learnerCookie
    Assert-Status $activePurchases @(200) 'bundle purchase history'
    $purchasePage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/purchases" -Headers @{ Cookie = $learnerCookie }
    $afterApproval = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid AND bundle_id='$bundleId'::uuid AND status='active')::text||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND source_bundle_id='$bundleId'::uuid AND status='active')::text||'|'||(SELECT count(*) FROM learning.enrollments WHERE source_bundle_id='$bundleId'::uuid AND source_order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id='$orderId'::uuid))::text||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseOneId'::uuid)::text||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseTwoId'::uuid)::text;" -Scalar
    $ledger = Invoke-Database "SELECT status||'|'||(SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid)::text||'|'||(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0) FROM commerce.ledger_entries WHERE transaction_id=transaction_value.id)::text||'|'||(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0) FROM commerce.ledger_entries WHERE transaction_id=transaction_value.id)::text FROM commerce.ledger_transactions transaction_value WHERE source_type='commerce_order' AND source_id='$orderId'::uuid;" -Scalar

    $refundBody = @{ reference_number = "REF-BUNDLE-$suffix"; reason = 'Remboursement du pack runtime'; refunded_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress
    $refunded = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $refundBody
    Assert-Status $refunded @(201) 'bundle refund'
    $afterRefund = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.sales WHERE order_id='$orderId'::uuid AND bundle_id='$bundleId'::uuid)||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND source_bundle_id='$bundleId'::uuid AND status='revoked')::text||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseOneId'::uuid)::text||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseTwoId'::uuid)::text;" -Scalar

    $purchase = @($activePurchases.Payload.data | Where-Object { $_.order_reference -eq $orderReference }) | Select-Object -First 1
    $proof = [ordered]@{
        bundle_detail_status = [int]$detailPage.StatusCode
        bundle_detail_has_real_cart_action = $detailPage.Content.Contains('Ajouter le pack au panier')
        anonymous_add_status = $anonymous.Status
        add_status = $added.Status
        replay_same_item = [string]$replayed.Payload.data.item_public_id -eq [string]$added.Payload.data.item_public_id
        cart_item_kind = [string]$added.Payload.data.cart.items[0].kind
        cart_item_course_count = [int]$added.Payload.data.cart.items[0].bundle.course_count
        cart_page_status = [int]$cartPage.StatusCode
        cart_page_renders_bundle = $cartPage.Content.Contains('Pack commerce runtime') -and $cartPage.Content.Contains('Pack de cours')
        checkout_status = $checkout.Status
        checkout_total_minor = [int64]$checkout.Payload.data.order.total_minor
        checkout_item_kind = [string]$checkout.Payload.data.order.items[0].kind
        checkout_item_bundle_id = [string]$checkout.Payload.data.order.items[0].bundle_public_id
        checkout_can_pay = [bool]$checkout.Payload.data.order.can_pay
        checkout_page_status = [int]$checkoutPage.StatusCode
        checkout_page_renders_bundle = $checkoutPage.Content.Contains('Pack commerce runtime')
        submit_status = $submitted.Status
        before_approval = $beforeApproval
        access_deferred_and_cart_cleared = $beforeApproval -eq 'processing|0|0'
        approval_status = $approved.Status
        after_approval = $afterApproval
        exact_bundle_access_granted = $afterApproval -eq 'paid|1|2|2|1|1'
        ledger = $ledger
        ledger_balanced_once = $ledger -eq 'posted|1|12500|12500'
        purchase_history_bundle = $null -ne $purchase -and [string]$purchase.item_kind -eq 'bundle' -and [string]$purchase.bundle_id -eq $bundleId -and [string]$purchase.bundle_title -eq 'Pack commerce runtime'
        purchase_page_status = [int]$purchasePage.StatusCode
        purchase_page_renders_bundle = $purchasePage.Content.Contains('Pack commerce runtime') -and $purchasePage.Content.Contains('Voir le pack')
        refund_status = $refunded.Status
        after_refund = $afterRefund
        exact_bundle_access_revoked = $afterRefund -eq 'refunded|refunded|2|0|0'
    }
    $failures = @($proof.GetEnumerator() | Where-Object { $_.Value -eq $false })
    if ($failures.Count -gt 0) { throw "Bundle commerce proof failed: $($failures.Name -join ', ')" }
    $reportPath = Join-Path $PSScriptRoot '../../docs/migration-v3/reports/bundle-commerce-v3.json'
    $proof | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $reportPath -Encoding utf8
    $proof | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
BEGIN;
SET LOCAL lms.allow_ledger_maintenance='true';
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM platform.outbox_events WHERE payload::text LIKE '%$bundleId%' OR aggregate_id IN (
  SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_requests WHERE payer_account_id='$learnerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_accounts WHERE id='$paymentAccountId'::uuid
  UNION SELECT id::text FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid)
  UNION SELECT id::text FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)
);
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM learning.enrollments WHERE source_bundle_id='$bundleId'::uuid;
DELETE FROM commerce.sales WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid) OR (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)));
DELETE FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid) OR (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid));
DELETE FROM commerce.offline_payment_requests WHERE payer_account_id='$learnerId'::uuid;
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.orders WHERE account_id='$learnerId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id='$learnerId'::uuid OR bundle_id='$bundleId'::uuid;
DELETE FROM learning.bundle_courses WHERE bundle_id='$bundleId'::uuid;
DELETE FROM learning.bundle_translations WHERE bundle_id='$bundleId'::uuid;
DELETE FROM learning.bundles WHERE id='$bundleId'::uuid;
DELETE FROM learning.course_translations WHERE course_id IN ('$courseOneId'::uuid,'$courseTwoId'::uuid);
DELETE FROM learning.courses WHERE id IN ('$courseOneId'::uuid,'$courseTwoId'::uuid);
DELETE FROM commerce.offline_payment_account_translations WHERE account_id='$paymentAccountId'::uuid;
DELETE FROM commerce.offline_payment_accounts WHERE id='$paymentAccountId'::uuid;
DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid) OR account.purpose='offline_clearing');
DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
COMMIT;
"@ | Out-Null
}
