param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $sellerId, $buyerId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$adminSessionId, $sellerSessionId, $buyerSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$categoryId, $physicalId, $virtualId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $buyerId.Substring(0, 8); $orderId = $null; $paymentId = $null; $paymentAccountId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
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

$adminSession = New-SessionSecret; $adminCsrf = New-SessionSecret; $sellerSession = New-SessionSecret; $sellerCsrf = New-SessionSecret; $buyerSession = New-SessionSecret; $buyerCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"; $sellerCookie = "lms_session_v3=$($sellerSession.Raw); lms_csrf_v3=$($sellerCsrf.Raw)"; $buyerCookie = "lms_session_v3=$($buyerSession.Raw); lms_csrf_v3=$($buyerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'product-admin-$suffix@example.test','Admin produits runtime','active',true),
('$sellerId'::uuid,'product-seller-$suffix@example.test','Vendeur produits runtime','active',true),
('$buyerId'::uuid,'product-buyer-$suffix@example.test','Acheteur produits runtime','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$sellerId'::uuid,1),('$buyerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$sellerSessionId'::uuid,'$sellerId'::uuid,decode('$($sellerSession.Hash)','hex'),decode('$($sellerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$buyerSessionId'::uuid,'$buyerId'::uuid,decode('$($buyerSession.Hash)','hex'),decode('$($buyerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug) VALUES('$categoryId'::uuid,'qa-paid-$suffix');
INSERT INTO commerce.product_category_translations(category_id,locale,title) VALUES('$categoryId'::uuid,'fr','Produits paiement runtime');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,unlimited_inventory,inventory,sold_quantity,delivery_fee_minor,tax_basis_points,commission_basis_points,published_at,created_at,updated_at) VALUES
('$physicalId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-physical-$suffix','physical','active',true,'USD',1000,false,5,0,200,1000,500,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$virtualId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-virtual-$suffix','virtual','active',true,'USD',500,true,NULL,0,NULL,0,1000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title,summary) VALUES
('$physicalId'::uuid,'fr','Produit physique runtime $suffix','Preuve livraison chiffrée.'),
('$virtualId'::uuid,'fr','Produit numérique runtime $suffix','Preuve accès numérique.');
"@ | Out-Null

    $accountBody = @{ locale = 'fr'; title = "Banque produits runtime $suffix"; instructions = 'Transférez le montant exact.'; logo = ''; currency = 'USD'; account_details = @{ Compte = "QA-PRODUCT-$suffix" } } | ConvertTo-Json -Compress
    $account = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payment-accounts" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $accountBody; Assert-Status $account @(201) 'offline account'
    $paymentAccountId = [string]$account.Payload.data.public_id

    $physical = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/products/qa-physical-$suffix" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"quantity":2}'; Assert-Status $physical @(201) 'physical cart'
    $virtual = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/products/qa-virtual-$suffix" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"quantity":1}'; Assert-Status $virtual @(201) 'virtual cart'
    $checkoutBody = @{ currency = 'USD'; item_kind = 'product'; shipping_address = @{ recipient = 'Acheteur produits runtime'; phone = '+243999111222'; address_line_1 = '15 avenue Runtime'; address_line_2 = 'Bâtiment QA'; city = 'Goma'; region = 'Nord-Kivu'; postal_code = '00000'; country_code = 'CD' } } | ConvertTo-Json -Compress
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $checkoutBody; Assert-Status $checkout @(201) 'product checkout'
    $orderId = [string]$checkout.Payload.data.order.public_id; $orderReference = [string]$checkout.Payload.data.order.reference
    $paymentBody = @{ payment_account_id = $paymentAccountId; reference_number = "PAY-PRODUCT-$suffix"; paid_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $paymentBody; Assert-Status $submitted @(201) 'product payment submit'
    $paymentId = [string]$submitted.Payload.data.offline_payment.public_id
    $beforeApproval = Invoke-Database "SELECT (SELECT count(*) FROM commerce.inventory_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id='$orderId'::uuid) AND status='held')::text||'|'||(SELECT count(*) FROM commerce.cart_items WHERE account_id='$buyerId'::uuid)::text||'|'||(SELECT count(*) FROM commerce.order_shipping_addresses WHERE order_id='$orderId'::uuid AND encode(encrypted_payload,'escape') LIKE '%avenue Runtime%')::text;" -Scalar

    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":""}'; Assert-Status $approved @(200) 'product payment approval'
    $sellerQueue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/product-fulfillments?status=pending&page=1" -Cookie $sellerCookie; Assert-Status $sellerQueue @(200) 'seller fulfillment queue'
    $buyerQueue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/product-fulfillments?page=1" -Cookie $buyerCookie; Assert-Status $buyerQueue @(200) 'buyer fulfillment isolation'
    $fulfillmentId = [string]$sellerQueue.Payload.data[0].public_id
    $sellerPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/products/fulfillments" -Headers @{ Cookie = $sellerCookie }
    $current = $sellerQueue.Payload.data[0]
    foreach ($status in @('processing','shipped','delivered')) {
        $updated = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/product-fulfillments/$fulfillmentId" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ status = $status } | ConvertTo-Json -Compress); Assert-Status $updated @(200) "fulfillment $status"; $current = $updated.Payload.data
    }
    $outsiderUpdate = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/product-fulfillments/$fulfillmentId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"status":"processing"}'
    $capture = Invoke-Database "SELECT (SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid AND status='active')::text||'|'||(SELECT count(*) FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id='$orderId'::uuid) AND status='active')::text||'|'||(SELECT sold_quantity FROM commerce.products WHERE id='$physicalId'::uuid)::text||'|'||(SELECT sold_quantity FROM commerce.products WHERE id='$virtualId'::uuid)::text||'|'||(SELECT COALESCE(sum(e.amount_minor) FILTER(WHERE e.side='debit'),0) FROM commerce.ledger_entries e JOIN commerce.ledger_transactions t ON t.id=e.transaction_id WHERE t.source_type='commerce_order' AND t.source_id='$orderId'::uuid)::text||'|'||(SELECT COALESCE(sum(e.amount_minor) FILTER(WHERE e.side='credit'),0) FROM commerce.ledger_entries e JOIN commerce.ledger_transactions t ON t.id=e.transaction_id WHERE t.source_type='commerce_order' AND t.source_id='$orderId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid) AND changes::text LIKE '%avenue Runtime%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%avenue Runtime%' OR metadata::text LIKE '%avenue Runtime%')::text;" -Scalar

    $refundBody = @{ reference_number = "REF-PRODUCT-$suffix"; reason = 'Retour produits runtime'; refunded_at = [DateTime]::UtcNow.ToString('o'); restock_products = $true } | ConvertTo-Json -Compress
    $refunded = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $refundBody; Assert-Status $refunded @(201) 'product refund'
    $refundState = Invoke-Database "SELECT (SELECT count(*) FROM commerce.sales WHERE order_id='$orderId'::uuid AND status='refunded')::text||'|'||(SELECT count(*) FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id='$orderId'::uuid) AND status='revoked')::text||'|'||(SELECT count(*) FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id='$orderId'::uuid) AND status='refunded' AND restocked)::text||'|'||(SELECT sold_quantity FROM commerce.products WHERE id='$physicalId'::uuid)::text||'|'||(SELECT sold_quantity FROM commerce.products WHERE id='$virtualId'::uuid)::text;" -Scalar

    [ordered]@{
        account_create_status = $account.Status; product_checkout_status = $checkout.Status; order_total_minor = [int]$checkout.Payload.data.order.total_minor; shipping_configured = [bool]$checkout.Payload.data.order.shipping_address_configured; payment_methods = @($checkout.Payload.data.order.payment_methods).Count
        payment_submit_status = $submitted.Status; held_and_private_before_approval = $beforeApproval -eq '1|0|0'; approval_status = $approved.Status
        seller_queue_status = $sellerQueue.Status; seller_queue_private_cache = $sellerQueue.CacheControl -match 'private' -and $sellerQueue.CacheControl -match 'no-store'; seller_sees_one_physical_order = @($sellerQueue.Payload.data).Count -eq 1 -and [string]$sellerQueue.Payload.data[0].order_reference -eq $orderReference; decrypted_address_for_seller = [string]$sellerQueue.Payload.data[0].shipping_address.address_line_1 -eq '15 avenue Runtime'
        buyer_cannot_see_seller_queue = @($buyerQueue.Payload.data).Count -eq 0; outsider_update_status = $outsiderUpdate.Status; fulfillment_final_status = [string]$current.status; fulfillment_mutation_private_cache = $updated.CacheControl -match 'private' -and $updated.CacheControl -match 'no-store'
        seller_page_status = [int]$sellerPage.StatusCode; seller_page_renders = $sellerPage.Content.Contains('Livraisons produits') -and $sellerPage.Content.Contains("Produit physique runtime $suffix")
        capture_state = $capture; capture_atomic_balanced_private = $capture -eq '2|1|2|1|2900|2900|0|0'
        refund_status = $refunded.Status; refund_state = $refundState; refund_restocked_and_revoked = $refundState -eq '2|1|2|0|0'
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
BEGIN;
SET LOCAL lms.allow_ledger_maintenance='true';
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_id IN (
  SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_requests WHERE payer_account_id='$buyerId'::uuid
  UNION SELECT id::text FROM commerce.offline_payment_accounts WHERE created_by='$adminId'::uuid
  UNION SELECT fulfillment.id::text FROM commerce.order_fulfillments fulfillment JOIN commerce.order_items item ON item.id=fulfillment.order_item_id WHERE item.order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid)
  UNION SELECT id::text FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid)
  UNION SELECT id::text FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid)
) OR payload->>'product_public_id' IN ('$physicalId','$virtualId');
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);
DELETE FROM commerce.sales WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.refunds WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid)) OR safe_metadata->>'order_public_id' IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.inventory_reservations WHERE product_id IN ('$physicalId'::uuid,'$virtualId'::uuid);
DELETE FROM commerce.offline_payment_requests WHERE payer_account_id='$buyerId'::uuid;
DELETE FROM commerce.payment_attempts WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.order_shipping_addresses WHERE account_id='$buyerId'::uuid;
DELETE FROM commerce.order_items WHERE order_id IN (SELECT id FROM commerce.orders WHERE account_id='$buyerId'::uuid);
DELETE FROM commerce.orders WHERE account_id='$buyerId'::uuid;
DELETE FROM commerce.cart_items WHERE account_id='$buyerId'::uuid OR product_id IN ('$physicalId'::uuid,'$virtualId'::uuid);
DELETE FROM commerce.product_translations WHERE product_id IN ('$physicalId'::uuid,'$virtualId'::uuid);
DELETE FROM commerce.products WHERE id IN ('$physicalId'::uuid,'$virtualId'::uuid);
DELETE FROM commerce.product_category_translations WHERE category_id='$categoryId'::uuid;
DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;
DELETE FROM commerce.offline_payment_accounts WHERE created_by='$adminId'::uuid;
DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid) OR account.purpose IN ('offline_clearing','tax_payable','platform_revenue'));
DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);
COMMIT;
"@ | Out-Null
}
