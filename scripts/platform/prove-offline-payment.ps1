param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $learnerId, $teacherId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$adminSessionId, $learnerSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $learnerId.Substring(0, 8)
$orderId = $null; $paymentId = $null; $paymentAccountId = $null; $couponId = [guid]::NewGuid().ToString(); $couponCode = "QA20_$suffix"

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create(); try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}
function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }; if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request; $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}
function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }

$adminSession = New-SessionSecret; $adminCsrf = New-SessionSecret; $learnerSession = New-SessionSecret; $learnerCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"; $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'payment-admin-$suffix@example.test','Admin paiement QA','active',true),
('$learnerId'::uuid,'payment-learner-$suffix@example.test','Apprenant paiement QA','active',true),
('$teacherId'::uuid,'payment-teacher-$suffix@example.test','Formateur paiement QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$learnerId'::uuid,1),('$teacherId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$learnerSessionId'::uuid,'$learnerId'::uuid,decode('$($learnerSession.Hash)','hex'),decode('$($learnerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,$legacyId,'$teacherId'::uuid,'$teacherId'::uuid,'qa-offline-payment-$suffix','course','active',90,12500,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary) VALUES($legacyId,'$courseId'::uuid,'fr','Paiement hors ligne runtime','Preuve transactionnelle complète.');
INSERT INTO commerce.discount_codes(id,creator_account_id,title,code,status,discount_type,source,user_scope,percent,usage_limit,private,starts_at,expires_at)
VALUES('$couponId'::uuid,'$adminId'::uuid,'Coupon privé runtime','$couponCode','active','percentage','course','all_users',20,1,true,CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP+INTERVAL '1 day');
INSERT INTO commerce.discount_code_courses(discount_code_id,course_id) VALUES('$couponId'::uuid,'$courseId'::uuid);
INSERT INTO commerce.cart_items(account_id,course_id) VALUES('$learnerId'::uuid,'$courseId'::uuid);
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/offline-payments"
    $anonymousJournal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/financial/transactions"
    $accountKey = [guid]::NewGuid().ToString()
    $accountBody = @{ locale = 'fr'; title = 'Banque runtime QA'; instructions = 'Transférez exactement le montant affiché.'; logo = ''; currency = 'USD'; account_details = @{ Beneficiaire = 'LMS QA'; Compte = 'QA-001-2026' } } | ConvertTo-Json -Compress
    $account = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payment-accounts" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $accountKey -Body $accountBody; Assert-Status $account @(201) 'account create'
    $paymentAccountId = [string]$account.Payload.data.public_id

    $couponBody = @{ currency = 'USD'; coupon_code = $couponCode } | ConvertTo-Json -Compress
    $coupon = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/coupons/validate" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Body $couponBody; Assert-Status $coupon @(200) 'coupon validate'
    $checkoutKey = [guid]::NewGuid().ToString()
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $checkoutKey -Body $couponBody; Assert-Status $checkout @(201) 'checkout'
    $orderId = [string]$checkout.Payload.data.order.public_id; $orderReference = [string]$checkout.Payload.data.order.reference
    $paymentReference = "QA-PRIVATE-$suffix"
    $paymentBody = @{ payment_account_id = $paymentAccountId; reference_number = $paymentReference; paid_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress
    $submitKey = [guid]::NewGuid().ToString()
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie -Key ([guid]::NewGuid().ToString()) -Body $paymentBody
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $submitKey -Body $paymentBody; Assert-Status $submitted @(201) 'payment submit'
    $paymentId = [string]$submitted.Payload.data.offline_payment.public_id
    $replayedSubmit = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $submitKey -Body $paymentBody; Assert-Status $replayedSubmit @(201) 'payment submit replay'
    $divergentBody = $paymentBody.Replace($paymentReference, "$paymentReference-X")
    $divergentSubmit = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $submitKey -Body $divergentBody
    $beforeApproval = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT count(*) FROM commerce.cart_items WHERE account_id='$learnerId'::uuid)::text||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$learnerId'::uuid) AND changes::text LIKE '%$paymentReference%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id IN ('$orderId','$paymentId','$paymentAccountId') AND (payload::text LIKE '%$paymentReference%' OR metadata::text LIKE '%$paymentReference%'))::text||'|'||(SELECT status FROM commerce.discount_redemptions WHERE order_id='$orderId'::uuid)||'|'||(SELECT count(*) FROM platform.audit_events WHERE changes::text LIKE '%$couponCode%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%$couponCode%' OR metadata::text LIKE '%$couponCode%')::text;" -Scalar
    $before = $beforeApproval.Split('|')
    $queue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/offline-payments?status=submitted&search=$orderReference&page=1" -Cookie $adminCookie; Assert-Status $queue @(200) 'admin queue'
    $checkoutPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $learnerCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/offline-payments" -Headers @{ Cookie = $adminCookie }

    $reviewKey = [guid]::NewGuid().ToString()
    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $reviewKey -Body '{"reason":""}'; Assert-Status $approved @(200) 'payment approve'
    $approvalReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $reviewKey -Body '{"reason":""}'; Assert-Status $approvalReplay @(200) 'approval replay'
    $secondReview = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":""}'
    $finalOrder = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $learnerCookie; Assert-Status $finalOrder @(200) 'final order'
    $afterApproval = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.payment_attempts WHERE order_id='$orderId'::uuid)||'|'||(SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid AND source_kind='purchase' AND status='active')::text||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseId'::uuid)::text||'|'||(SELECT status FROM commerce.discount_redemptions WHERE order_id='$orderId'::uuid);" -Scalar
    $financialPosting = Invoke-Database "SELECT transaction_value.status||'|'||(SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid)::text||'|'||count(entry.id)::text||'|'||COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::text||'|'||COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='credit'),0)::text FROM commerce.ledger_transactions transaction_value JOIN commerce.ledger_entries entry ON entry.transaction_id=transaction_value.id WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id='$orderId'::uuid GROUP BY transaction_value.id,transaction_value.status;" -Scalar
    $activePurchases = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/purchases?status=active&page=1" -Cookie $learnerCookie; Assert-Status $activePurchases @(200) 'active purchase history'
    $captureJournal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/financial/transactions?currency=USD&event_type=payment_captured&search=$orderReference&page=1" -Cookie $adminCookie; Assert-Status $captureJournal @(200) 'capture journal'
    $purchasePage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/purchases" -Headers @{ Cookie = $learnerCookie }
    $journalPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/financial-journal" -Headers @{ Cookie = $adminCookie }
    $refundReference = "RF-PRIVATE-$suffix"; $refundAt = [DateTime]::UtcNow.ToString('o'); $refundKey = [guid]::NewGuid().ToString()
    $refundBody = @{ reference_number = $refundReference; reason = 'Remboursement runtime confirmé'; refunded_at = $refundAt } | ConvertTo-Json -Compress
    $refunded = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $refundKey -Body $refundBody; Assert-Status $refunded @(201) 'payment refund'
    $refundReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $refundKey -Body $refundBody; Assert-Status $refundReplay @(201) 'refund replay'
    $secondRefund = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($refundBody.Replace($refundReference,"$refundReference-X"))
    $afterRefund = Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.payment_attempts WHERE order_id='$orderId'::uuid)||'|'||(SELECT status FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$courseId'::uuid AND source_kind='purchase')||'|'||(SELECT status FROM commerce.sales WHERE order_id='$orderId'::uuid)||'|'||(SELECT sales_count FROM learning.courses WHERE id='$courseId'::uuid)::text||'|'||(SELECT count(*) FROM commerce.refunds WHERE order_id='$orderId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$learnerId'::uuid) AND changes::text LIKE '%$refundReference%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%$refundReference%' OR metadata::text LIKE '%$refundReference%')::text||'|'||(SELECT status FROM commerce.discount_redemptions WHERE order_id='$orderId'::uuid);" -Scalar
    $reversalPosting = Invoke-Database "SELECT transaction_value.status||'|'||count(entry.id)::text||'|'||COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::text||'|'||COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='credit'),0)::text FROM commerce.ledger_transactions transaction_value JOIN commerce.ledger_entries entry ON entry.transaction_id=transaction_value.id WHERE transaction_value.source_type='commerce_refund' AND transaction_value.safe_metadata->>'order_public_id'='$orderId' GROUP BY transaction_value.id,transaction_value.status;" -Scalar
    $refundedQueue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/offline-payments?status=refunded&search=$orderReference&page=1" -Cookie $adminCookie; Assert-Status $refundedQueue @(200) 'refunded queue'
    $refundedPurchases = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/purchases?status=refunded&page=1" -Cookie $learnerCookie; Assert-Status $refundedPurchases @(200) 'refunded purchase history'
    $refundJournal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/financial/transactions?currency=USD&event_type=refund_completed&search=$orderReference&page=1" -Cookie $adminCookie; Assert-Status $refundJournal @(200) 'refund journal'

    [ordered]@{
        anonymous_admin_status = $anonymous.Status; anonymous_journal_status = $anonymousJournal.Status; account_create_status = $account.Status
        coupon_status = $coupon.Status; coupon_discount_minor = [int64]$coupon.Payload.data.discount_minor; coupon_total_minor = [int64]$coupon.Payload.data.total_minor
        checkout_status = $checkout.Status; checkout_coupon = [string]$checkout.Payload.data.order.coupon_code; checkout_discount_minor = [int64]$checkout.Payload.data.order.discount_minor; checkout_total_minor = [int64]$checkout.Payload.data.order.total_minor
        checkout_can_pay = [bool]$checkout.Payload.data.order.can_pay; payment_method_count = @($checkout.Payload.data.order.payment_methods).Count
        missing_csrf_status = $missingCsrf.Status; submit_status = $submitted.Status; submit_order_status = [string]$submitted.Payload.data.status
        replay_same_payment = [string]$replayedSubmit.Payload.data.offline_payment.public_id -eq $paymentId; divergent_replay_status = $divergentSubmit.Status
        before_approval = $beforeApproval; order_processing_before_approval = $before[0] -eq 'processing'; cart_cleared = [int]$before[1] -eq 0; enrollment_deferred = [int]$before[2] -eq 0; private_reference_not_audited = [int]$before[3] -eq 0 -and [int]$before[4] -eq 0; coupon_reserved = $before[5] -eq 'reserved'; private_coupon_not_audited = [int]$before[6] -eq 0 -and [int]$before[7] -eq 0
        queue_status = $queue.Status; queue_matches_one = @($queue.Payload.data).Count -eq 1 -and [string]$queue.Payload.data[0].public_id -eq $paymentId
        checkout_page_status = [int]$checkoutPage.StatusCode; checkout_page_renders_evidence = $checkoutPage.Content.Contains('commerce-checkout__evidence') -and $checkoutPage.Content.Contains($paymentReference)
        admin_page_status = [int]$adminPage.StatusCode; admin_page_renders_queue = $adminPage.Content.Contains('Paiements hors ligne') -and $adminPage.Content.Contains('Apprenant paiement QA')
        approve_status = $approved.Status; approval_replay_status = $approvalReplay.Status; second_review_status = $secondReview.Status
        final_order_status = [string]$finalOrder.Payload.data.status; final_evidence_status = [string]$finalOrder.Payload.data.offline_payment.status; after_approval = $afterApproval
        financial_posting = $financialPosting; ledger_balanced_once = $financialPosting -eq 'posted|1|2|10000|10000'; coupon_captured = $afterApproval.EndsWith('|captured')
        active_purchase_visible = @($activePurchases.Payload.data).Count -eq 1 -and [string]$activePurchases.Payload.data[0].order_reference -eq $orderReference -and [string]$activePurchases.Payload.data[0].status -eq 'active'
        capture_journal_visible = @($captureJournal.Payload.data).Count -eq 1 -and [string]$captureJournal.Payload.data[0].event_type -eq 'payment_captured' -and @($captureJournal.Payload.data[0].entries).Count -eq 2
        purchase_page_status = [int]$purchasePage.StatusCode; purchase_page_renders = $purchasePage.Content.Contains('Mes achats') -and $purchasePage.Content.Contains('purchase-history')
        journal_page_status = [int]$journalPage.StatusCode; journal_page_renders = $journalPage.Content.Contains('Journal financier') -and $journalPage.Content.Contains('financial-journal')
        refund_status = $refunded.Status; refund_replay_same = [string]$refundReplay.Payload.data.public_id -eq [string]$refunded.Payload.data.public_id; second_refund_status = $secondRefund.Status
        after_refund = $afterRefund; refund_atomic_and_private = $afterRefund -eq 'refunded|refunded|revoked|refunded|0|1|0|0|refunded'
        reversal_posting = $reversalPosting; reversal_balanced_once = $reversalPosting -eq 'posted|2|10000|10000'
        refunded_queue_matches_one = @($refundedQueue.Payload.data).Count -eq 1 -and [string]$refundedQueue.Payload.data[0].status -eq 'refunded'
        refunded_purchase_visible = @($refundedPurchases.Payload.data).Count -eq 1 -and [string]$refundedPurchases.Payload.data[0].status -eq 'refunded' -and [string]$refundedPurchases.Payload.data[0].order_reference -eq $orderReference
        refund_journal_visible = @($refundJournal.Payload.data).Count -eq 1 -and [string]$refundJournal.Payload.data[0].event_type -eq 'refund_completed' -and @($refundJournal.Payload.data[0].entries).Count -eq 2 -and [string]$refundJournal.Payload.data[0].reversal_of -ne ''
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
BEGIN;
SET LOCAL lms.allow_ledger_maintenance='true';
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_id IN (
  SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_requests WHERE payer_account_id='$learnerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_accounts WHERE created_by='$adminId'::uuid
  UNION SELECT id::text FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid)
  UNION SELECT id::text FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)
);
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM commerce.discount_redemptions WHERE account_id='$learnerId'::uuid;
DELETE FROM commerce.sales WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid));
DELETE FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.offline_payment_requests WHERE payer_account_id='$learnerId'::uuid;
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$learnerId'::uuid);
DELETE FROM commerce.orders WHERE account_id='$learnerId'::uuid;
DELETE FROM commerce.discount_codes WHERE id='$couponId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id='$learnerId'::uuid OR course_id='$courseId'::uuid;
DELETE FROM learning.enrollments WHERE account_id='$learnerId'::uuid OR course_id='$courseId'::uuid;
DELETE FROM learning.course_translations WHERE course_id='$courseId'::uuid;
DELETE FROM learning.courses WHERE id='$courseId'::uuid;
DELETE FROM commerce.offline_payment_accounts WHERE created_by='$adminId'::uuid;
DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid) OR account.purpose='offline_clearing');
DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
COMMIT;
"@ | Out-Null
}
