param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $buyerId, $organizerId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$eventId, $ticketId, $paymentAccountId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$adminSessionId, $buyerSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $eventId.Substring(0, 8); $slug = "qa-event-commerce-$suffix"; $orderId = $null; $paymentId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_'); $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--','env','PGPASSWORD=lms_local_only_change_me','psql',$databaseUrl,'-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql); $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }; if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}')
    $headers = @{ Accept='application/json'; 'Accept-Language'='fr' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; SkipHttpErrorCheck=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Method -ne 'GET') { $request.ContentType='application/json'; $request.Body=$Body }
    $response=Invoke-WebRequest @request; $payload=if($response.Content){$response.Content|ConvertFrom-Json}else{$null}
    [pscustomobject]@{Status=[int]$response.StatusCode;Payload=$payload;Raw=[string]$response.Content}
}
function Assert-Status($Response,[int[]]$Expected,[string]$Step) { if($Expected -notcontains $Response.Status){throw "$Step returned $($Response.Status): $($Response.Raw)"} }

$adminSession=New-SessionSecret; $adminCsrf=New-SessionSecret; $buyerSession=New-SessionSecret; $buyerCsrf=New-SessionSecret
$adminCookie="lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"; $buyerCookie="lms_session_v3=$($buyerSession.Raw); lms_csrf_v3=$($buyerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'event-admin-$suffix@example.test','Admin billets runtime','active',true),
('$buyerId'::uuid,'event-buyer-$suffix@example.test','Acheteur billets runtime','active',true),
('$organizerId'::uuid,'event-organizer-$suffix@example.test','Organisateur runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$buyerId'::uuid,1),('$organizerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$buyerSessionId'::uuid,'$buyerId'::uuid,decode('$($buyerSession.Hash)','hex'),decode('$($buyerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO community.events(id,creator_id,slug,event_type,status,capacity,purchase_limit,starts_at,ends_at,sales_end_at,currency)
VALUES('$eventId'::uuid,'$organizerId'::uuid,'$slug','online','published',2,2,CURRENT_TIMESTAMP+INTERVAL '10 days',CURRENT_TIMESTAMP+INTERVAL '10 days 2 hours',CURRENT_TIMESTAMP+INTERVAL '9 days','USD');
INSERT INTO community.event_translations(event_id,locale,title,summary,description) VALUES('$eventId'::uuid,'fr','Événement commerce runtime','Billetterie native','Preuve HTTP complète.');
INSERT INTO community.event_tickets(id,event_id,price_minor,currency,capacity,discount_percent,discount_starts_at,discount_ends_at,enabled)
VALUES('$ticketId'::uuid,'$eventId'::uuid,1200,'USD',2,25,CURRENT_TIMESTAMP-INTERVAL '1 day',CURRENT_TIMESTAMP+INTERVAL '1 day',true);
INSERT INTO community.event_ticket_translations(ticket_id,locale,title,description) VALUES('$ticketId'::uuid,'fr','Accès général runtime','Deux places de contrôle.');
INSERT INTO commerce.offline_payment_accounts(id,currency,account_details,status,created_by) VALUES('$paymentAccountId'::uuid,'USD','{"Compte":"QA-EVENT"}'::jsonb,'active','$adminId'::uuid);
INSERT INTO commerce.offline_payment_account_translations(account_id,locale,title,instructions) VALUES('$paymentAccountId'::uuid,'fr','Banque événements runtime','Transférez le montant exact.');
"@ | Out-Null

    $detailPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/events/$slug"
    $anonymous=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/event-tickets/$ticketId" -Key ([guid]::NewGuid().ToString()) -Body '{"quantity":2}'
    $addKey=[guid]::NewGuid().ToString(); $added=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/event-tickets/$ticketId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key $addKey -Body '{"quantity":2}'; Assert-Status $added @(201) 'ticket cart add'
    $replayed=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/event-tickets/$ticketId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key $addKey -Body '{"quantity":2}'; Assert-Status $replayed @(201) 'ticket cart replay'
    $cartPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{Cookie=$buyerCookie}
    $checkout=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"currency":"USD","item_kind":"event_ticket"}'; Assert-Status $checkout @(201) 'ticket checkout'
    $orderId=[string]$checkout.Payload.data.order.public_id; $orderItemId=[string]$checkout.Payload.data.order.items[0].public_id; $orderReference=[string]$checkout.Payload.data.order.reference
    $checkoutPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{Cookie=$buyerCookie}
    $submitted=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{payment_account_id=$paymentAccountId;reference_number="PAY-EVENT-$suffix";paid_at=[DateTime]::UtcNow.ToString('o')}|ConvertTo-Json -Compress); Assert-Status $submitted @(201) 'ticket payment submit'
    $paymentId=[string]$submitted.Payload.data.offline_payment.public_id
    $beforeApproval=Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.event_ticket_reservations WHERE order_item_id='$orderItemId'::uuid)||'|'||(SELECT count(*) FROM commerce.cart_items WHERE account_id='$buyerId'::uuid AND event_ticket_id='$ticketId'::uuid)::text||'|'||(SELECT count(*) FROM community.event_ticket_sales WHERE order_item_id='$orderItemId'::uuid)::text;" -Scalar
    $approved=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":""}'; Assert-Status $approved @(200) 'ticket payment approve'
    $purchases=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/purchases?status=active&page=1" -Cookie $buyerCookie; Assert-Status $purchases @(200) 'ticket purchases'
    $purchasePage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/purchases" -Headers @{Cookie=$buyerCookie}
    $afterApproval=Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid AND event_ticket_id='$ticketId'::uuid AND status='active')::text||'|'||(SELECT count(*) FROM community.event_ticket_sales WHERE order_item_id='$orderItemId'::uuid AND status='active')::text||'|'||(SELECT status FROM commerce.event_ticket_reservations WHERE order_item_id='$orderItemId'::uuid)||'|'||(SELECT sales_count FROM community.events WHERE id='$eventId'::uuid)::text;" -Scalar
    $ledger=Invoke-Database "SELECT status||'|'||(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0) FROM commerce.ledger_entries WHERE transaction_id=transaction_value.id)::text||'|'||(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0) FROM commerce.ledger_entries WHERE transaction_id=transaction_value.id)::text FROM commerce.ledger_transactions transaction_value WHERE source_type='commerce_order' AND source_id='$orderId'::uuid;" -Scalar
    $refunded=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{reference_number="REF-EVENT-$suffix";reason='Annulation runtime';refunded_at=[DateTime]::UtcNow.ToString('o')}|ConvertTo-Json -Compress); Assert-Status $refunded @(201) 'ticket refund'
    $afterRefund=Invoke-Database "SELECT (SELECT status FROM commerce.orders WHERE id='$orderId'::uuid)||'|'||(SELECT status FROM commerce.sales WHERE order_id='$orderId'::uuid AND event_ticket_id='$ticketId'::uuid)||'|'||(SELECT count(*) FROM community.event_ticket_sales WHERE order_item_id='$orderItemId'::uuid AND status='refunded')::text||'|'||(SELECT sales_count FROM community.events WHERE id='$eventId'::uuid)::text;" -Scalar
    $purchase=@($purchases.Payload.data|Where-Object{$_.order_reference-eq$orderReference})|Select-Object -First 1
    $proof=[ordered]@{
        detail_status=[int]$detailPage.StatusCode; detail_has_purchase_action=$detailPage.Content.Contains('Réserver'); anonymous_add_status=$anonymous.Status
        add_status=$added.Status; replay_same_item=[string]$replayed.Payload.data.item_public_id-eq[string]$added.Payload.data.item_public_id
        cart_kind=[string]$added.Payload.data.cart.items[0].kind; effective_unit_price=[int64]$added.Payload.data.cart.items[0].unit_price_minor; cart_total=[int64]$added.Payload.data.cart.items[0].total_minor
        cart_page_status=[int]$cartPage.StatusCode; cart_page_renders_ticket=$cartPage.Content.Contains('Accès général runtime')
        checkout_status=$checkout.Status; checkout_total=[int64]$checkout.Payload.data.order.total_minor; checkout_page_status=[int]$checkoutPage.StatusCode; checkout_page_renders_ticket=$checkoutPage.Content.Contains('Accès général runtime')
        submit_status=$submitted.Status; before_approval=$beforeApproval; held_without_issuance=$beforeApproval-eq'processing|held|0|0'
        approval_status=$approved.Status; after_approval=$afterApproval; exact_tickets_issued=$afterApproval-eq'paid|1|2|consumed|2'; ledger=$ledger; ledger_balanced=$ledger-eq'posted|1800|1800'
        purchase_history_ticket=$null-ne$purchase-and[string]$purchase.item_kind-eq'event_ticket'-and[string]$purchase.event_id-eq$eventId-and[string]$purchase.event_ticket_title-eq'Accès général runtime'
        purchase_page_status=[int]$purchasePage.StatusCode; purchase_page_renders_ticket=$purchasePage.Content.Contains('Accès général runtime')
        refund_status=$refunded.Status; after_refund=$afterRefund; exact_tickets_refunded=$afterRefund-eq'refunded|refunded|2|0'
    }
    $failures=@($proof.GetEnumerator()|Where-Object{$_.Value-eq$false}); if($failures.Count){throw "Event commerce proof failed: $($failures.Name -join ', ')"}
    $reportPath=Join-Path $PSScriptRoot '../../docs/migration-v3/reports/event-commerce-v3.json'; $proof|ConvertTo-Json -Depth 6|Set-Content -LiteralPath $reportPath -Encoding utf8
    [ordered]@{report=$reportPath;sha256=(Get-FileHash -LiteralPath $reportPath -Algorithm SHA256).Hash.ToLowerInvariant();order=$orderId;payment=$paymentId;ledger=$ledger;tickets='2 issued / 2 refunded'}|ConvertTo-Json
}
finally {
    Invoke-Database @"
BEGIN; SET LOCAL lms.allow_ledger_maintenance='true';
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$buyerId'::uuid,'$organizerId'::uuid);
DELETE FROM platform.outbox_events WHERE payload::text LIKE '%$eventId%' OR aggregate_id IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid UNION SELECT id::text FROM commerce.offline_payment_requests WHERE payer_account_id='$buyerId'::uuid UNION SELECT id::text FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid) UNION SELECT id::text FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$buyerId'::uuid,'$organizerId'::uuid);
DELETE FROM community.event_ticket_sales WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.sales WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid) OR source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.ledger_transactions WHERE safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid) OR source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.event_ticket_reservations WHERE account_id='$buyerId'::uuid; DELETE FROM commerce.offline_payment_requests WHERE payer_account_id='$buyerId'::uuid; DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid); DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid); DELETE FROM commerce.orders WHERE account_id='$buyerId'::uuid; DELETE FROM commerce.cart_items WHERE account_id='$buyerId'::uuid OR event_ticket_id='$ticketId'::uuid;
DELETE FROM community.events WHERE id='$eventId'::uuid; DELETE FROM commerce.offline_payment_account_translations WHERE account_id='$paymentAccountId'::uuid; DELETE FROM commerce.offline_payment_accounts WHERE id='$paymentAccountId'::uuid;
DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id IN ('$adminId'::uuid,'$buyerId'::uuid,'$organizerId'::uuid) OR account.purpose='offline_clearing');
DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$buyerId'::uuid,'$organizerId'::uuid); COMMIT;
"@ | Out-Null
}
