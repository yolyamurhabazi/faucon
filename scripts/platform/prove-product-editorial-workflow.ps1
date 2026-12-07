param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$sellerId, $adminId, $roleId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$sellerSessionId, $adminSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $sellerId.Substring(0, 8)
$slug = "qa-product-$suffix"
$productId = $null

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
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}
function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }

$sellerSession = New-SessionSecret
$sellerCsrf = New-SessionSecret
$adminSession = New-SessionSecret
$adminCsrf = New-SessionSecret
$sellerCookie = "lms_session_v3=$($sellerSession.Raw); lms_csrf_v3=$($sellerCsrf.Raw)"
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$sellerId'::uuid,'seller-$suffix@example.test','Vendeur QA','active',true),
('$adminId'::uuid,'moderator-$suffix@example.test','Modérateur QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$sellerId'::uuid,1),('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_store_seller_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('panel_products_lists','panel_products_create');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$sellerId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$sellerSessionId'::uuid,'$sellerId'::uuid,decode('$($sellerSession.Hash)','hex'),decode('$($sellerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/products?page=1"
    $body = @{ locale='fr'; title="Produit éditorial $suffix"; slug=$slug; summary='Ressource contrôlée avant publication.'; description='Preuve runtime du workflow complet.'; seo_description='Produit QA'; category_id=''; type='physical'; currency='USD'; price_minor=3200; unlimited_inventory=$true; ordering_enabled=$true; thumbnail='/assets/admin/img/products/product-1.jpg' } | ConvertTo-Json -Compress
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key $createKey -Body $body
    Assert-Status $created @(201) 'product create'; $productId = [string]$created.Payload.data.product.public_id
    $replay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key $createKey -Body $body
    Assert-Status $replay @(200) 'product create replay'
    $draftPublic = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/products/$slug"
    $owned = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/products?search=$suffix&page=1" -Cookie $sellerCookie
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products/$productId/submit" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $submitted @(200) 'product submit'
    $sellerModeration = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/products/$productId/moderate" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"approve","note":""}'
    $queue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/products/moderation?search=$suffix&page=1" -Cookie $adminCookie
    Assert-Status $queue @(200) 'moderation queue'
    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/products/$productId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"approve","note":"Métadonnées vérifiées."}'
    Assert-Status $approved @(200) 'product approval'
    $published = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/products/$slug"
    Assert-Status $published @(200) 'public product'

    $updatedData = $body | ConvertFrom-Json; $updatedData.summary = 'Résumé corrigé après publication.'; $updatedBody = $updatedData | ConvertTo-Json -Compress
    $updated = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/products/$productId" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updatedBody
    Assert-Status $updated @(200) 'product update'
    $hiddenAfterEdit = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/products/$slug"
    $resubmitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products/$productId/submit" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $resubmitted @(200) 'product resubmit'
    $rejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/products/$productId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"reject","note":"Ajoutez un aperçu plus détaillé."}'
    Assert-Status $rejected @(200) 'product rejection'
    $ownerAfterReject = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/products?search=$suffix&page=1" -Cookie $sellerCookie
    $sellerPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/products?search=$suffix" -Headers @{ Cookie = $sellerCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/products/moderation?search=$suffix" -Headers @{ Cookie = $adminCookie }
    $journal = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='store_product' AND resource_public_id='$productId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id='$productId')::text;" -Scalar

    [ordered]@{
        anonymous_status = $anonymous.Status
        create_status = $created.Status
        create_replay_same_product = [string]$replay.Payload.data.product.public_id -eq $productId
        draft_public_status = $draftPublic.Status
        owner_list_exact = @($owned.Payload.data).Count -eq 1
        submitted_status = [string]$submitted.Payload.data.product.status
        seller_cannot_moderate = $sellerModeration.Status -eq 403
        moderation_queue_exact = @($queue.Payload.data).Count -eq 1
        published_status = [string]$approved.Payload.data.product.status
        public_after_approval = $published.Status -eq 200
        public_hides_contacts = -not $published.Raw.Contains('example.test') -and -not $published.Raw.Contains('mobile')
        edit_returns_to_draft = [string]$updated.Payload.data.product.status -eq 'draft'
        edit_removes_publication = $hiddenAfterEdit.Status -eq 404
        rejection_state = [string]$rejected.Payload.data.product.status
        rejection_feedback_visible_to_owner = [string]$ownerAfterReject.Payload.data[0].moderation_note -eq 'Ajoutez un aperçu plus détaillé.'
        audit_and_event_counts = $journal
        seller_page_status = [int]$sellerPage.StatusCode
        seller_page_renders = $sellerPage.Content.Contains('Mes produits')
        admin_page_status = [int]$adminPage.StatusCode
        admin_page_renders = $adminPage.Content.Contains('Modération des produits')
    } | ConvertTo-Json -Depth 5
}
finally {
    $productCleanup = if ($productId) { "DELETE FROM commerce.products WHERE id='$productId'::uuid;" } else { '' }
    Invoke-Database @"
BEGIN;
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$sellerId'::uuid,'$adminId'::uuid) OR (resource_type='store_product' AND resource_public_id='$productId');
DELETE FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id='$productId';
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$sellerId'::uuid,'$adminId'::uuid);
$productCleanup
DELETE FROM identity.accounts WHERE id IN ('$sellerId'::uuid,'$adminId'::uuid);
DELETE FROM identity.roles WHERE id='$roleId'::uuid;
COMMIT;
"@ | Out-Null
}
