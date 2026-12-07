param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$sellerId, $buyerId, $roleId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$sellerSessionId, $buyerSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $sellerId.Substring(0, 8)
$slug = "qa-digital-product-$suffix"
$productId, $fileId, $storedPath = $null, $null, $null
$temporaryPdf = Join-Path ([IO.Path]::GetTempPath()) "lms-product-$suffix.pdf"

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
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; Headers = $response.Headers }
}
function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }

$sellerSession = New-SessionSecret
$sellerCsrf = New-SessionSecret
$buyerSession = New-SessionSecret
$buyerCsrf = New-SessionSecret
$sellerCookie = "lms_session_v3=$($sellerSession.Raw); lms_csrf_v3=$($sellerCsrf.Raw)"
$buyerCookie = "lms_session_v3=$($buyerSession.Raw); lms_csrf_v3=$($buyerCsrf.Raw)"

try {
    [IO.File]::WriteAllBytes($temporaryPdf, [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`nprivate product $suffix`n%%EOF"))
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$sellerId'::uuid,'seller-file-$suffix@example.test','Vendeur fichiers QA','active',true),
('$buyerId'::uuid,'buyer-file-$suffix@example.test','Acheteur fichiers QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$sellerId'::uuid,1),('$buyerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_store_file_seller_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('panel_products_lists','panel_products_create');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$sellerId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$sellerSessionId'::uuid,'$sellerId'::uuid,decode('$($sellerSession.Hash)','hex'),decode('$($sellerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$buyerSessionId'::uuid,'$buyerId'::uuid,decode('$($buyerSession.Hash)','hex'),decode('$($buyerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $body = @{ locale='fr'; title="Ressource numérique $suffix"; slug=$slug; summary='Produit livré avec entitlement.'; description='Preuve runtime de livraison privée.'; seo_description='Produit numérique QA'; category_id=''; type='virtual'; currency='USD'; price_minor=4200; unlimited_inventory=$true; ordering_enabled=$true; thumbnail='' } | ConvertTo-Json -Compress
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $body
    Assert-Status $created @(201) 'digital product create'; $productId = [string]$created.Payload.data.product.public_id
    $blockedSubmit = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/products/$productId/submit" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString())

    $uploadKey = [guid]::NewGuid().ToString()
    $uploadHeaders = @{ Accept='application/json'; Cookie=$sellerCookie; 'X-CSRF-Token'=$sellerCsrf.Raw; 'Idempotency-Key'=$uploadKey }
    $uploadForm = @{ locale='fr'; title='Guide runtime'; description='Fichier privé de démonstration.'; file_kind='pdf'; online_viewer='true'; status='active'; file=(Get-Item -LiteralPath $temporaryPdf) }
    $uploadResponse = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method POST -Uri "$WebBaseUrl/api/v3/me/products/$productId/files" -Headers $uploadHeaders -Form $uploadForm
    if ([int]$uploadResponse.StatusCode -ne 201) { throw "file upload returned $($uploadResponse.StatusCode): $($uploadResponse.Content)" }
    $uploaded = $uploadResponse.Content | ConvertFrom-Json; $fileId = [string]$uploaded.data.file.public_id
    $replayResponse = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method POST -Uri "$WebBaseUrl/api/v3/me/products/$productId/files" -Headers $uploadHeaders -Form $uploadForm
    if ([int]$replayResponse.StatusCode -ne 200) { throw "file upload replay returned $($replayResponse.StatusCode): $($replayResponse.Content)" }
    $replayed = $replayResponse.Content | ConvertFrom-Json
    $storedPath = Invoke-Database "SELECT storage_path FROM commerce.product_files WHERE id='$fileId'::uuid;" -Scalar
    $storageFile = Join-Path 'C:\laragon\www\lms\storage\app\v3-private\product-files' ($storedPath.Replace('/', '\'))
    $physicalBeforeDelete = Test-Path -LiteralPath $storageFile

    $listed = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/products/$productId/files" -Cookie $sellerCookie
    $anonymousDownload = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/products/$productId/files/$fileId/download"
    $buyerDenied = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/products/$productId/files/$fileId/download" -Headers @{ Cookie=$buyerCookie }
    $ownerDownload = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/products/$productId/files/$fileId/download" -Headers @{ Cookie=$sellerCookie }
    Invoke-Database "INSERT INTO commerce.product_entitlements(product_id,account_id,source_kind,source_reference,granted_by) VALUES('$productId'::uuid,'$buyerId'::uuid,'admin','runtime-proof','$sellerId'::uuid);" | Out-Null
    $buyerDownload = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/products/$productId/files/$fileId/download" -Headers @{ Cookie=$buyerCookie }
    $cacheHeader = $buyerDownload.Headers['Cache-Control'] -join ', '
    $dispositionHeader = $buyerDownload.Headers['Content-Disposition'] -join ', '
    $downloadEvents = Invoke-Database "SELECT count(*) FROM commerce.product_download_events WHERE product_file_id='$fileId'::uuid;" -Scalar
    $rowsBeforeDelete = Invoke-Database "SELECT count(*) FROM commerce.product_files WHERE product_id='$productId'::uuid AND deleted_at IS NULL;" -Scalar
    $removed = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/me/products/$productId/files/$fileId" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $removed @(200) 'file delete'
    $journal = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='store_product_file' AND resource_public_id='$fileId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id='$productId' AND event_type LIKE 'StoreProductFile%')::text;" -Scalar

    [ordered]@{
        create_status = $created.Status
        virtual_without_file_rejected = $blockedSubmit.Status -eq 409
        upload_status = [int]$uploadResponse.StatusCode
        upload_replay_same_file = [string]$replayed.data.file.public_id -eq $fileId
        one_database_file = $rowsBeforeDelete -eq '1'
        one_physical_file = $physicalBeforeDelete
        list_exact = @($listed.Payload.data).Count -eq 1
        list_hides_storage = -not $listed.Raw.Contains('private_local') -and -not $listed.Raw.Contains($storedPath) -and -not $listed.Raw.Contains('checksum')
        anonymous_download_status = [int]$anonymousDownload.StatusCode
        buyer_without_entitlement_status = [int]$buyerDenied.StatusCode
        owner_download_status = [int]$ownerDownload.StatusCode
        buyer_entitled_download_status = [int]$buyerDownload.StatusCode
        download_headers_private = $cacheHeader -match 'private' -and $cacheHeader -match 'no-store' -and $dispositionHeader -like '*lms-product*pdf*'
        download_events = $downloadEvents
        delete_status = $removed.Status
        physical_file_removed = -not (Test-Path -LiteralPath $storageFile)
        audit_and_event_counts = $journal
    } | ConvertTo-Json -Depth 5
}
finally {
    $binaryPath = $null
    if ($storedPath) { $binaryPath = Join-Path 'C:\laragon\www\lms\storage\app\v3-private\product-files' ($storedPath.Replace('/', '\')) }
    $productCleanup = if ($productId) { "DELETE FROM commerce.product_download_events WHERE product_id='$productId'::uuid; DELETE FROM commerce.product_entitlements WHERE product_id='$productId'::uuid; DELETE FROM commerce.products WHERE id='$productId'::uuid;" } else { '' }
    Invoke-Database @"
BEGIN;
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$sellerId'::uuid,'$buyerId'::uuid) OR resource_public_id IN ('$productId','$fileId');
DELETE FROM platform.outbox_events WHERE aggregate_id='$productId';
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$sellerId'::uuid,'$buyerId'::uuid);
$productCleanup
DELETE FROM identity.accounts WHERE id IN ('$sellerId'::uuid,'$buyerId'::uuid);
DELETE FROM identity.roles WHERE id='$roleId'::uuid;
COMMIT;
"@ | Out-Null
    if ($binaryPath -and (Test-Path -LiteralPath $binaryPath)) { Remove-Item -LiteralPath $binaryPath -Force }
    if (Test-Path -LiteralPath $temporaryPdf) { Remove-Item -LiteralPath $temporaryPdf -Force }
}
