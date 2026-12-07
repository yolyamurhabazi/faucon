#requires -Version 7.0
<#
    Preuve de la tranche T9 d'admin/store : les commandes de la boutique.

    C'est la route la plus mal faite du domaine. La source exposait le
    remboursement en **GET** (`/admin/store/orders/{id}/refund`), sans garde
    contre le second appel : deux requetes remboursaient deux fois, et un
    prechargement de lien pouvait rembourser tout seul. Elle ne verifiait pas
    non plus que la vente n'etait pas deja remboursee.

    La cible en fait une ecriture explicite, idempotente, qui poste au grand
    livre le miroir exact de la seule ligne remboursee : credit de la
    tresorerie du total de la ligne, debit du payable vendeur de son net, de
    la commission de sa part et de la taxe de la sienne. La transaction de
    capture reste postee : on contre-balance, on ne reecrit pas.

    Trois unicites de `commerce.refunds` encodaient « un remboursement par
    commande ». Elles tombent, remplacees par une reference unique par methode
    et un declencheur qui borne la somme des remboursements au total de la
    commande, quel que soit le chemin d'ecriture.
#>
#
#   Cette preuve ecrit au grand livre, qui est immuable sur `lms_v3` : ses
#   ecritures ne pourraient pas y etre retirees. Elle tourne donc contre
#   `lms_v3_test`, ou les fonctions de maintenance QA se deverrouillent, et
#   le runtime doit y etre relie pendant son execution.
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-order-administration-v3.json',
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3_test'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$readerId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$sellerId = [guid]::NewGuid().ToString()
$buyerId = [guid]::NewGuid().ToString()
$adminRoleId = [guid]::NewGuid().ToString()
$readerRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$readerSessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$physicalId = [guid]::NewGuid().ToString()
$virtualId = [guid]::NewGuid().ToString()
$orderId = [guid]::NewGuid().ToString()
$physicalItemId = [guid]::NewGuid().ToString()
$virtualItemId = [guid]::NewGuid().ToString()
$attemptId = [guid]::NewGuid().ToString()
$captureId = [guid]::NewGuid().ToString()
$cashAccountId = [guid]::NewGuid().ToString()
$payableId = [guid]::NewGuid().ToString()
$revenueId = [guid]::NewGuid().ToString()
$taxAccountId = [guid]::NewGuid().ToString()
$keys = 1..20 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{
        Raw  = $raw
        Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant()
    }
}

function Invoke-Database {
    param([string]$Sql, [switch]$Scalar)
    $arguments = @(
        '-d', $Distribution, '--', 'env', 'PGPASSWORD=lms_local_only_change_me',
        'psql', '-h', '127.0.0.1', '-p', '54320', '-U', 'lms', '-d', $Database,
        '-v', 'ON_ERROR_STOP=1', '-q'
    )
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    $output
}

function Invoke-JsonRequest {
    param(
        [string]$Method,
        [string]$Uri,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = '',
        [string]$Body = ''
    )
    $requestHeaders = @{ Accept = 'application/json' }
    if ($Cookie) { $requestHeaders.Cookie = $Cookie }
    if ($Csrf) { $requestHeaders['X-CSRF-Token'] = $Csrf }
    if ($Key) { $requestHeaders['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; Method = $Method; Uri = $Uri; Headers = $requestHeaders }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    try {
        $response = Invoke-WebRequest @request
        $status = [int]$response.StatusCode
        $raw = [string]$response.Content
    }
    catch {
        if (-not $_.Exception.Response) { throw }
        $status = [int]$_.Exception.Response.StatusCode
        $raw = if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' }
    }
    # Une reponse non JSON est legitime ici : un 405 de Go rend du texte brut.
    $payload = $null
    if ($raw) { try { $payload = $raw | ConvertFrom-Json } catch { $payload = $null } }
    [pscustomobject]@{ Status = $status; Payload = $payload; Raw = $raw }
}

function Get-RedirectResult {
    param([string]$Path)
    $raw = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl$Path" | Out-String).Trim()
    $parts = $raw -split '\|', 2
    [pscustomobject]@{ Status = [int]$parts[0]; Location = [string]$parts[1] }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$readerSession = New-SessionSecret
$readerCsrf = New-SessionSecret
$readerCookie = "lms_session_v3=$($readerSession.Raw); lms_csrf_v3=$($readerCsrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceOrders = $catalog.tables | Where-Object table -eq 'product_orders'

# La commande : physique 5 000 x 2 + taxe 1 000 = 11 000, virtuel 2 500 x 2 = 5 000.
$physicalTotal = 11000
$virtualTotal = 5000
$orderTotal = $physicalTotal + $virtualTotal
$physicalNet = $physicalTotal - 1000 - 1500
$virtualNet = $virtualTotal - 750

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-order-admin-$suffix@example.test','Administrateur Commandes QA','active',true),
    ('$readerId'::uuid,'store-order-reader-$suffix@example.test','Lecteur Commandes QA','active',true),
    ('$strangerId'::uuid,'store-order-stranger-$suffix@example.test','Curieux Commandes QA','active',true),
    ('$sellerId'::uuid,'store-order-seller-$suffix@example.test','Vendeur Commandes QA','active',true),
    ('$buyerId'::uuid,'store-order-buyer-$suffix@example.test','Acheteur Commandes QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$readerId'::uuid,1),('$strangerId'::uuid,1),('$sellerId'::uuid,1),('$buyerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$adminRoleId'::uuid,$legacyId,'qa_store_orders_$suffix',false),
    ('$readerRoleId'::uuid,$($legacyId - 1),'qa_store_orders_reader_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 2),'qa_store_orders_stranger_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$adminRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_products_orders','admin_store_in_house_orders','admin_store_products_orders_export','admin_store_products_orders_invoice','admin_store_products_orders_refund','admin_store_products_orders_tracking_code');
-- Le lecteur voit les commandes, mais ne rembourse ni n'expedie.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$readerRoleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_store_products_orders';
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$adminRoleId'::uuid,true),
    ('$readerId'::uuid,'$readerRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$readerSessionId'::uuid,'$readerId'::uuid,decode('$($readerSession.Hash)','hex'),decode('$($readerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-order-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon commandes QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,inventory,sold_quantity,published_at,created_at,updated_at) VALUES
    ('$physicalId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-order-physical-$suffix','physical','active','EUR',5000,false,10,2,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
    ('$virtualId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-order-virtual-$suffix','virtual','active','EUR',2500,false,10,2,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title,summary,description) VALUES
    ('$physicalId'::uuid,'fr','Produit physique QA $suffix','Resume','Description'),
    ('$virtualId'::uuid,'fr','Produit virtuel QA $suffix','Resume','Description');
INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,tax_minor,total_minor,cart_fingerprint,expires_at,paid_at)
    VALUES('$orderId'::uuid,'$buyerId'::uuid,'paid','EUR',15000,1000,$orderTotal,'qa-order-$suffix',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP);
INSERT INTO commerce.payment_attempts(id,order_id,provider,status,amount_minor,currency,idempotency_key)
    VALUES('$attemptId'::uuid,'$orderId'::uuid,'offline','captured',$orderTotal,'EUR','$($keys[19])'::uuid);
INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,tax_base_minor,tax_name_snapshot,tax_rate_basis_points_snapshot,total_minor,commission_basis_points_snapshot,buyer_message) VALUES
    ('$physicalItemId'::uuid,'$orderId'::uuid,'product','$physicalId'::uuid,'physical','$sellerId'::uuid,'Produit physique QA',2,5000,10000,1000,10000,'TVA QA',1000,$physicalTotal,1500,'Merci de livrer avant vendredi.'),
    ('$virtualItemId'::uuid,'$orderId'::uuid,'product','$virtualId'::uuid,'virtual','$sellerId'::uuid,'Produit virtuel QA',2,2500,5000,0,0,NULL,0,$virtualTotal,1500,NULL);
INSERT INTO commerce.ledger_accounts(id,account_key,owner_account_id,account_type,purpose,currency) VALUES
    ('$cashAccountId'::uuid,'asset:offline:clearing:EUR:$suffix',NULL,'asset','offline_clearing','EUR'),
    ('$payableId'::uuid,'liability:seller-payable:$($sellerId):EUR','$sellerId'::uuid,'liability','seller_payable','EUR'),
    ('$revenueId'::uuid,'revenue:platform:EUR:$suffix',NULL,'revenue','platform_revenue','EUR'),
    ('$taxAccountId'::uuid,'liability:tax-payable:EUR:$suffix',NULL,'liability','tax_payable','EUR');
INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by,idempotency_key,safe_metadata)
    VALUES('$captureId'::uuid,'commerce_order','$orderId'::uuid,'payment_captured','EUR','draft','$adminId'::uuid,'$($keys[18])'::uuid,jsonb_build_object('provider','offline','order_public_id','$orderId'));
INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor,memo) VALUES
    ('$captureId'::uuid,'$cashAccountId'::uuid,1,'debit',$orderTotal,'QA capture'),
    ('$captureId'::uuid,'$payableId'::uuid,2,'credit',$physicalNet,'QA net physique'),
    ('$captureId'::uuid,'$payableId'::uuid,3,'credit',$virtualNet,'QA net virtuel'),
    ('$captureId'::uuid,'$revenueId'::uuid,4,'credit',2250,'QA commission'),
    ('$captureId'::uuid,'$taxAccountId'::uuid,5,'credit',1000,'QA taxe');
UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id='$captureId'::uuid;
INSERT INTO commerce.sales(order_id,order_item_id,payment_attempt_id,ledger_transaction_id,buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,shipping_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at) VALUES
    ('$orderId'::uuid,'$physicalItemId'::uuid,'$attemptId'::uuid,'$captureId'::uuid,'$buyerId'::uuid,'$sellerId'::uuid,'$physicalId'::uuid,'physical','product','offline','active','EUR',10000,0,1000,0,1500,$physicalTotal,$physicalNet,false,CURRENT_TIMESTAMP),
    ('$orderId'::uuid,'$virtualItemId'::uuid,'$attemptId'::uuid,'$captureId'::uuid,'$buyerId'::uuid,'$sellerId'::uuid,'$virtualId'::uuid,'virtual','product','offline','active','EUR',5000,0,0,0,750,$virtualTotal,$virtualNet,true,CURRENT_TIMESTAMP);
INSERT INTO commerce.order_fulfillments(order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity) VALUES
    ('$physicalItemId'::uuid,'$physicalId'::uuid,'$buyerId'::uuid,'$sellerId'::uuid,'physical','pending',2);
INSERT INTO commerce.order_fulfillments(order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity,available_at) VALUES
    ('$virtualItemId'::uuid,'$virtualId'::uuid,'$buyerId'::uuid,'$sellerId'::uuid,'virtual','available',2,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_entitlements(product_id,account_id,order_item_id,source_kind,source_reference,status,granted_at)
    VALUES('$virtualId'::uuid,'$buyerId'::uuid,'$virtualItemId'::uuid,'purchase','$virtualItemId','active',CURRENT_TIMESTAMP);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $refundGuard = [int](Invoke-Database "SELECT count(*)::int FROM pg_trigger WHERE tgname='commerce_refunds_total_bounded' AND NOT tgisinternal;" -Scalar)
    $orderUnique = [int](Invoke-Database "SELECT count(*)::int FROM pg_constraint WHERE conrelid='commerce.refunds'::regclass AND conname='refunds_order_id_key';" -Scalar)
    $referenceUnique = [int](Invoke-Database "SELECT count(*)::int FROM pg_indexes WHERE schemaname='commerce' AND indexname='commerce_refunds_reference_unique';" -Scalar)

    $physicalSaleId = (Invoke-Database "SELECT id::text FROM commerce.sales WHERE order_item_id='$physicalItemId'::uuid;" -Scalar)
    $virtualSaleId = (Invoke-Database "SELECT id::text FROM commerce.sales WHERE order_item_id='$virtualItemId'::uuid;" -Scalar)

    # Lectures refusees.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-orders"
    $forbidden = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders" -Cookie $strangerCookie

    # Le remboursement n'est plus atteignable en GET.
    $refundByGet = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/refund" -Cookie $cookie

    # La liste et la synthese.
    $listing = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-orders?search=$suffix&page=1" -Cookie $cookie
    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-orders/$physicalSaleId" -Cookie $cookie
    $invoice = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-orders/$physicalSaleId/invoice" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-orders" -Headers @{ Cookie = $cookie }
    $inHouseScreen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-orders/in-house" -Headers @{ Cookie = $cookie }

    # Permissions separees : le lecteur ne rembourse ni n'expedie.
    $readerShips = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/tracking-code" -Cookie $readerCookie -Csrf $readerCsrf.Raw -Key $keys[0] `
        -Body (@{ tracking_code = "COLIS-$suffix" } | ConvertTo-Json -Compress)
    $readerRefunds = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/refund" -Cookie $readerCookie -Csrf $readerCsrf.Raw -Key $keys[1] `
        -Body (@{ restock = $false } | ConvertTo-Json -Compress)
    $readerExports = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders/export" -Cookie $readerCookie
    $readerInvoices = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/invoice" -Cookie $readerCookie
    $readerInHouse = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders/in-house" -Cookie $readerCookie

    # Le code de suivi : refuse sur le virtuel, accepte sur le physique.
    $virtualTracking = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-orders/$virtualSaleId/tracking-code" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] `
        -Body (@{ tracking_code = "COLIS-$suffix" } | ConvertTo-Json -Compress)
    $trackingKey = $keys[3]
    $tracked = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-orders/$physicalSaleId/tracking-code" -Cookie $cookie -Csrf $csrf.Raw -Key $trackingKey `
        -Body (@{ tracking_code = "COLIS-$suffix" } | ConvertTo-Json -Compress)
    $trackedReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/tracking-code" -Cookie $cookie -Csrf $csrf.Raw -Key $trackingKey `
        -Body (@{ tracking_code = "COLIS-$suffix" } | ConvertTo-Json -Compress)
    $shortTracking = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/tracking-code" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] `
        -Body (@{ tracking_code = 'AB' } | ConvertTo-Json -Compress)

    # Le remboursement de la ligne physique, avec remise en stock.
    $inventoryBefore = [int](Invoke-Database "SELECT inventory FROM commerce.products WHERE id='$physicalId'::uuid;" -Scalar)
    $refundKey = $keys[5]
    $refunded = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-orders/$physicalSaleId/refund" -Cookie $cookie -Csrf $csrf.Raw -Key $refundKey `
        -Body (@{ reason = 'Colis endommage'; restock = $true } | ConvertTo-Json -Compress)
    $reversalId = [string]$refunded.Payload.data.reversal_transaction_id
    $inventoryAfter = [int](Invoke-Database "SELECT inventory FROM commerce.products WHERE id='$physicalId'::uuid;" -Scalar)

    # Le grand livre reste juste.
    $balance = Invoke-Database @"
SELECT COALESCE(sum(amount_minor) FILTER (WHERE side='debit'),0)::text
    ||'|'||COALESCE(sum(amount_minor) FILTER (WHERE side='credit'),0)::text
FROM commerce.ledger_entries WHERE transaction_id='$reversalId'::uuid;
"@ -Scalar
    $balanceParts = $balance -split '\|'
    $captureStatus = (Invoke-Database "SELECT status FROM commerce.ledger_transactions WHERE id='$captureId'::uuid;" -Scalar)
    $creditNote = [int](Invoke-Database "SELECT count(*)::int FROM commerce.tax_documents WHERE order_id='$orderId'::uuid AND document_type='credit_note';" -Scalar)

    # Rejeu exact, second remboursement refuse, et conflit de cle.
    $refundReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/refund" -Cookie $cookie -Csrf $csrf.Raw -Key $refundKey `
        -Body (@{ reason = 'Colis endommage'; restock = $true } | ConvertTo-Json -Compress)
    $secondRefund = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/refund" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] `
        -Body (@{ reason = 'Encore une fois'; restock = $false } | ConvertTo-Json -Compress)
    $keyConflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-orders/$virtualSaleId/refund" -Cookie $cookie -Csrf $csrf.Raw -Key $refundKey `
        -Body (@{ reason = 'Autre motif'; restock = $false } | ConvertTo-Json -Compress)

    # La commande reste payee tant qu'une ligne est active.
    $orderStatusPartial = (Invoke-Database "SELECT status FROM commerce.orders WHERE id='$orderId'::uuid;" -Scalar)

    # Un code de suivi ne s'ajoute plus sur une livraison remboursee.
    $trackingAfterRefund = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-orders/$physicalSaleId/tracking-code" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] `
        -Body (@{ tracking_code = "AUTRE-$suffix" } | ConvertTo-Json -Compress)

    # Rembourser la seconde ligne revoque l'acces et clot la commande.
    $secondLine = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-orders/$virtualSaleId/refund" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] `
        -Body (@{ reason = 'Produit indisponible'; restock = $false } | ConvertTo-Json -Compress)
    $revoked = [int](Invoke-Database "SELECT count(*)::int FROM commerce.product_entitlements WHERE order_item_id='$virtualItemId'::uuid AND status='revoked' AND revoked_by='$adminId'::uuid;" -Scalar)
    $orderStatusFinal = (Invoke-Database "SELECT status FROM commerce.orders WHERE id='$orderId'::uuid;" -Scalar)
    $refundedTotal = [long](Invoke-Database "SELECT COALESCE(sum(amount_minor),0)::text FROM commerce.refunds WHERE order_id='$orderId'::uuid AND status='completed';" -Scalar)

    # Export CSV et synthese finale.
    $exportResponse = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/admin/store-orders/export?search=$suffix" -Headers @{ Cookie = $cookie }
    $exportBody = [string]$exportResponse.Content
    $after = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders?search=$suffix&page=1" -Cookie $cookie
    $badFilter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-orders?delivery=au_hasard" -Cookie $cookie

    # Journal sans donnee personnelle : ni code de suivi, ni motif, ni nom.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid)::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type IN ('store_order','store_order_refund'))::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type IN ('store_order','store_order_refund')
        AND (payload::text ILIKE '%colis%' OR payload::text ILIKE '%acheteur%' OR payload::text ILIKE '%vendredi%' OR payload::text ILIKE '%endommage%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilite : le remboursement mene a l'ecran.
    $legacyList = Get-RedirectResult '/admin/store/orders'
    $legacyInHouse = Get-RedirectResult '/admin/store/in-house-orders'
    $legacyRefund = Get-RedirectResult '/admin/store/orders/1/refund'
    $legacyInvoice = Get-RedirectResult '/admin/store/orders/1/invoice'
    $legacyExport = Get-RedirectResult '/admin/store/orders/export'
    $legacyTracking = Get-RedirectResult '/admin/store/orders/1/getProductOrder/2'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and [string]$sourceOrders.row_count_kind -eq 'exact' -and [long]$sourceOrders.row_count -eq 0
        migration_116_applied = $migrationVersion -ge 116
        partial_refunds_are_first_class = $orderUnique -eq 0 -and $referenceUnique -eq 1 -and $refundGuard -eq 1
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required = $forbidden.Status -eq 403
        a_refund_is_never_reachable_by_get = $refundByGet.Status -eq 405
        native_catalog_is_paginated_with_summary = $listing.Status -eq 200 -and [int]$listing.Payload.meta.pagination.total -eq 2 -and [long]$listing.Payload.meta.summary.gross_minor -eq $orderTotal
        the_buyer_message_is_kept = $detail.Status -eq 200 -and [string]$detail.Payload.data.buyer_message -eq 'Merci de livrer avant vendredi.'
        the_invoice_renders_data_not_html = $invoice.Status -eq 200 -and [string]$invoice.Payload.data.line.sale_id -eq $physicalSaleId -and [string]$invoice.Payload.data.buyer_email -ne ''
        each_action_keeps_its_own_permission = $readerShips.Status -eq 403 -and $readerRefunds.Status -eq 403 -and $readerExports.Status -eq 403 -and $readerInvoices.Status -eq 403 -and $readerInHouse.Status -eq 403
        only_a_physical_fulfillment_is_shippable = $virtualTracking.Status -eq 422 -and [string]$virtualTracking.Payload.error.code -eq 'not_shippable'
        the_tracking_code_ships_and_traces = $tracked.Status -eq 200 -and [string]$tracked.Payload.data.line.tracking_code -eq "COLIS-$suffix" -and [string]$tracked.Payload.data.line.fulfillment_status -eq 'shipped' -and $null -ne $tracked.Payload.data.line.tracking_code_set_at
        tracking_replay_is_exact = $trackedReplay.Status -eq 200 -and [bool]$trackedReplay.Payload.data.reused -and $shortTracking.Status -eq 422
        the_refund_mirrors_the_line_exactly = $refunded.Status -eq 200 -and [long]$refunded.Payload.data.amount_minor -eq $physicalTotal -and [long]$refunded.Payload.data.seller_net_minor -eq $physicalNet -and [long]$refunded.Payload.data.commission_minor -eq 1500 -and [long]$refunded.Payload.data.tax_minor -eq 1000
        the_ledger_reversal_balances = [long]$balanceParts[0] -eq $physicalTotal -and [long]$balanceParts[1] -eq $physicalTotal
        the_capture_stays_posted = [string]$captureStatus -eq 'posted'
        a_credit_note_is_issued = $creditNote -ge 1
        the_stock_comes_back = [bool]$refunded.Payload.data.restocked -and $inventoryAfter -eq $inventoryBefore + 2
        refund_replay_is_exact_and_a_second_is_refused = $refundReplay.Status -eq 200 -and [string]$refundReplay.Payload.data.refund_id -eq [string]$refunded.Payload.data.refund_id -and $secondRefund.Status -eq 409 -and [string]$secondRefund.Payload.error.code -eq 'already_refunded' -and $keyConflict.Status -eq 409 -and [string]$keyConflict.Payload.error.code -eq 'idempotency_conflict'
        a_partially_refunded_order_stays_paid = [string]$orderStatusPartial -eq 'paid'
        a_refunded_fulfillment_is_no_longer_shippable = $trackingAfterRefund.Status -eq 409 -and [string]$trackingAfterRefund.Payload.error.code -eq 'refund_state'
        refunding_every_line_closes_the_order = $secondLine.Status -eq 200 -and $revoked -eq 1 -and [string]$orderStatusFinal -eq 'refunded' -and $refundedTotal -eq $orderTotal
        export_is_csv_and_permissioned = [int]$exportResponse.StatusCode -eq 200 -and $exportBody.Contains('sale_id') -and $exportBody.Contains('seller_net_minor')
        the_summary_follows_the_refunds = $after.Status -eq 200 -and [int]$after.Payload.meta.summary.refunded -eq 2 -and [int]$after.Payload.meta.summary.active -eq 0 -and [long]$after.Payload.meta.summary.seller_net_minor -eq 0 -and $badFilter.Status -eq 422
        next_admin_pages_preserve_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('COMMANDES DE LA BOUTIQUE') -and [int]$inHouseScreen.StatusCode -eq 200 -and $inHouseScreen.Content.Contains('COMMANDES MAISON')
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -ge 3 -and [int]$journalParts[1] -ge 3 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-orders" -and $legacyInHouse.Status -eq 308 -and $legacyInHouse.Location -eq "$WebBaseUrl/panel/admin/store-orders/in-house" -and $legacyRefund.Status -eq 308 -and $legacyRefund.Location -eq "$WebBaseUrl/panel/admin/store-orders?search=1" -and $legacyInvoice.Status -eq 308 -and $legacyExport.Status -eq 308 -and $legacyTracking.Status -eq 308
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_rows = [long]$sourceOrders.row_count
            order_public_id = $orderId
            physical_sale_public_id = $physicalSaleId
            reversal_transaction_public_id = $reversalId
            reversal_debits = [long]$balanceParts[0]
            reversal_credits = [long]$balanceParts[1]
            refunded_total_minor = $refundedTotal
            order_total_minor = $orderTotal
            audits = [int]$journalParts[0]
            outbox_events = [int]$journalParts[1]
        }
        assertions = $assertions
    }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $reportFile; sha256 = $hash; passed = $passed; assertions = $assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    # Le nettoyage se fait dans une seule transaction, dans l'ordre inverse des
    # dependances : les documents fiscaux referencent les remboursements, qui
    # referencent les transactions de grand livre. Le deverrouillage QA ne joue
    # que sur une base dont le nom finit par _test, ce qui est exige ici.
    $cleanup = @(
        "SET LOCAL lms.allow_ledger_maintenance='true';",
        "DELETE FROM commerce.tax_document_lines WHERE document_id IN (SELECT id FROM commerce.tax_documents WHERE order_id='$orderId'::uuid);",
        "DELETE FROM commerce.tax_documents WHERE order_id='$orderId'::uuid;",
        "DELETE FROM commerce.product_entitlements WHERE order_item_id IN ('$physicalItemId'::uuid,'$virtualItemId'::uuid);",
        "DELETE FROM commerce.order_fulfillments WHERE order_item_id IN ('$physicalItemId'::uuid,'$virtualItemId'::uuid);",
        "DELETE FROM commerce.sales WHERE order_id='$orderId'::uuid;",
        "DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE id='$captureId'::uuid OR reversal_of='$captureId'::uuid);",
        "DELETE FROM commerce.refunds WHERE order_id='$orderId'::uuid;",
        "DELETE FROM commerce.ledger_transactions WHERE id='$captureId'::uuid OR reversal_of='$captureId'::uuid;",
        "DELETE FROM commerce.ledger_accounts WHERE id IN ('$cashAccountId'::uuid,'$payableId'::uuid,'$revenueId'::uuid,'$taxAccountId'::uuid);",
        "DELETE FROM commerce.order_items WHERE order_id='$orderId'::uuid;",
        "DELETE FROM commerce.payment_attempts WHERE id='$attemptId'::uuid;",
        "DELETE FROM commerce.orders WHERE id='$orderId'::uuid;",
        "DELETE FROM commerce.products WHERE creator_account_id='$sellerId'::uuid;",
        "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_order','store_order_refund','commerce_ledger_transaction','commerce_order_fulfillment','commerce_tax_document','store_category');",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$readerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$readerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$readerId'::uuid,'$strangerId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$adminRoleId'::uuid,'$readerRoleId'::uuid,'$strangerRoleId'::uuid);"
    )
    Invoke-Database ('BEGIN; ' + ($cleanup -join ' ') + ' COMMIT;') | Out-Null
}
