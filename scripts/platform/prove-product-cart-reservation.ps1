param([string]$WebBaseUrl = 'http://127.0.0.1:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$sellerId = [guid]::NewGuid().ToString()
$buyerId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$addKey = [guid]::NewGuid().ToString()
$quantityKey = [guid]::NewGuid().ToString()
$checkoutKey = [guid]::NewGuid().ToString()
$checkoutReplayKey = [guid]::NewGuid().ToString()
$anonymousKey = [guid]::NewGuid().ToString()
$suffix = [guid]::NewGuid().ToString('N').Substring(0, 10)
$slug = "qa-product-cart-$suffix"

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
    param([string]$Method, [string]$Uri, [string]$Body = '{}', [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '')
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
INSERT INTO identity.accounts(id,display_name,status,email,contact_verified,created_at,updated_at)
VALUES ('$sellerId'::uuid,'Vendeur QA $suffix','active','seller-$suffix@example.test',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
       ('$buyerId'::uuid,'Acheteur QA $suffix','active','buyer-$suffix@example.test',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$buyerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$buyerId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug) VALUES('$categoryId'::uuid,'qa-category-$suffix');
INSERT INTO commerce.product_category_translations(category_id,locale,title) VALUES('$categoryId'::uuid,'fr','Catégorie QA $suffix');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,unlimited_inventory,inventory,sold_quantity,delivery_fee_minor,tax_basis_points,published_at,created_at,updated_at)
VALUES('$productId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'$slug','physical','active',true,'USD',1000,false,5,0,200,1000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title,summary,description)
VALUES('$productId'::uuid,'fr','Produit réservation $suffix','Panier unifié','Preuve runtime Next, Go et PostgreSQL.');
"@ | Out-Null

    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $productPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/products/$slug" -Headers @{ Cookie = $cookie }
    $anonymous = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/products/$slug" -Body '{"quantity":2}' -Key $anonymousKey
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/products/$slug" -Body '{"quantity":2}' -Cookie $cookie -Csrf $csrf.Raw -Key $addKey
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/products/$slug" -Body '{"quantity":2}' -Cookie $cookie -Csrf $csrf.Raw -Key $addKey
    $itemId = $created.Payload.data.item_public_id
    $quantity = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/cart/items/$itemId" -Body '{"quantity":3}' -Cookie $cookie -Csrf $csrf.Raw -Key $quantityKey
    $cartPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/cart" -Headers @{ Cookie = $cookie }
    $checkoutBody = '{"currency":"USD","item_kind":"product","shipping_address":{"recipient":"Acheteur QA","phone":"+243999000111","address_line_1":"10 avenue des Tests","city":"Goma","region":"Nord-Kivu","postal_code":"00000","country_code":"CD"}}'
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Body $checkoutBody -Cookie $cookie -Csrf $csrf.Raw -Key $checkoutKey
    $reused = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Body $checkoutBody -Cookie $cookie -Csrf $csrf.Raw -Key $checkoutReplayKey
    $orderId = $checkout.Payload.data.order.public_id
    $checkoutPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/checkout/$orderId" -Headers @{ Cookie = $cookie }
    $catalog = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/products/$slug" -Headers @{ Accept = 'application/json' }
    $trace = Invoke-Database "SELECT (SELECT COALESCE(sum(quantity),0) FROM commerce.inventory_reservations WHERE product_id='$productId'::uuid AND status='active')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_cart_item' AND payload->>'product_public_id'='$productId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='commerce_cart_item' AND context->>'product_public_id'='$productId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id='$orderId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id='$orderId')::text;" -Scalar
    $counts = $trace.Split('|')

    [pscustomobject]@{
        product_page_status = [int]$productPage.StatusCode
        product_page_contains_cart_action = $productPage.Content.Contains('Ajouter au panier')
        anonymous_add_status = $anonymous.Status
        add_status = $created.Status
        add_created = [bool]$created.Payload.data.created
        idempotent_add_same_item = $replayed.Payload.data.item_public_id -eq $itemId
        initial_quantity = [int]$created.Payload.data.cart.items[0].quantity
        quantity_update_status = $quantity.Status
        updated_quantity = [int]$quantity.Payload.data.cart.items[0].quantity
        unified_cart_count = [int]$quantity.Payload.data.cart.item_count
        cart_page_contains_product = $cartPage.Content.Contains("Produit réservation $suffix")
        checkout_status = $checkout.Status
        order_subtotal_minor = [int]$checkout.Payload.data.order.subtotal_minor
        order_tax_minor = [int]$checkout.Payload.data.order.tax_minor
        order_shipping_minor = [int]$checkout.Payload.data.order.shipping_minor
        order_total_minor = [int]$checkout.Payload.data.order.total_minor
        payment_closed = -not [bool]$checkout.Payload.data.order.can_pay
        same_quote_reused = [bool]$reused.Payload.data.reused -and $reused.Payload.data.order.public_id -eq $orderId
        reserved_quantity = [int]$counts[0]
        public_available_quantity = [int]$catalog.data.available_quantity
        checkout_page_status = [int]$checkoutPage.StatusCode
        checkout_page_contains_product = $checkoutPage.Content.Contains("Produit réservation $suffix")
        cart_audit_and_events = "$($counts[2])|$($counts[1])"
        order_audit_and_events = "$($counts[4])|$($counts[3])"
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
DELETE FROM platform.idempotency_keys WHERE owner_public_id='$buyerId'::uuid;
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$buyerId'::uuid,'$sellerId'::uuid);
DELETE FROM platform.outbox_events WHERE (aggregate_type='commerce_cart_item' AND payload->>'product_public_id'='$productId') OR (aggregate_type='commerce_order' AND aggregate_id IN (SELECT id::text FROM commerce.orders WHERE account_id='$buyerId'::uuid));
DELETE FROM commerce.inventory_reservations WHERE product_id='$productId'::uuid;
DELETE FROM commerce.order_shipping_addresses WHERE account_id='$buyerId'::uuid;
DELETE FROM commerce.order_items WHERE product_id='$productId'::uuid;
DELETE FROM commerce.orders WHERE account_id='$buyerId'::uuid;
DELETE FROM commerce.cart_items WHERE product_id='$productId'::uuid;
DELETE FROM commerce.product_translations WHERE product_id='$productId'::uuid;
DELETE FROM commerce.products WHERE id='$productId'::uuid;
DELETE FROM commerce.product_category_translations WHERE category_id='$categoryId'::uuid;
DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;
DELETE FROM identity.sessions WHERE account_id='$buyerId'::uuid;
DELETE FROM identity.account_credentials WHERE account_id='$buyerId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$buyerId'::uuid,'$sellerId'::uuid);
"@ | Out-Null
}
