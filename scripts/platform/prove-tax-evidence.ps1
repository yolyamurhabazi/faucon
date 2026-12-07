param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/tax-evidence-v3.json'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $buyerId, $teacherId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$adminSessionId, $buyerSessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$courseId, $paymentAccountId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$suffix = $courseId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$slug = "qa-tax-evidence-$suffix"
$orderId, $paymentId, $taxRuleId = $null, $null, $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Test-DatabaseStatementRejected([string]$Sql) {
    $null = & wsl -- env PGPASSWORD=lms_local_only_change_me psql $databaseUrl -v ON_ERROR_STOP=1 -q -c $Sql 2>$null
    return $LASTEXITCODE -ne 0
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $requestHeaders = @{ Accept = 'application/json' }
    if ($Cookie) { $requestHeaders.Cookie = $Cookie }; if ($Csrf) { $requestHeaders['X-CSRF-Token'] = $Csrf }; if ($Key) { $requestHeaders['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $requestHeaders }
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
$buyerSession = New-SessionSecret
$buyerCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
$buyerCookie = "lms_session_v3=$($buyerSession.Raw); lms_csrf_v3=$($buyerCsrf.Raw)"
$periodStart = [DateTime]::UtcNow.AddDays(-1).ToString('o')
$periodEnd = [DateTime]::UtcNow.AddDays(1).ToString('o')

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'tax-admin-$suffix@example.test','Administrateur fiscal QA','active',true),
('$buyerId'::uuid,'tax-buyer-$suffix@example.test','Acheteur fiscal QA','active',true),
('$teacherId'::uuid,'tax-teacher-$suffix@example.test','Formateur fiscal QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$buyerId'::uuid,1),('$teacherId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$buyerSessionId'::uuid,'$buyerId'::uuid,decode('$($buyerSession.Hash)','hex'),decode('$($buyerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,$legacyId,'$teacherId'::uuid,'$teacherId'::uuid,'$slug','course','active',90,10000,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary)
VALUES($legacyId-1,'$courseId'::uuid,'fr','Fiscalité runtime QA','Preuve fiscale de bout en bout.');
INSERT INTO commerce.offline_payment_accounts(id,currency,account_details,status,created_by)
VALUES('$paymentAccountId'::uuid,'USD','{"Compte":"QA-TAX"}'::jsonb,'active','$adminId'::uuid);
INSERT INTO commerce.offline_payment_account_translations(account_id,locale,title,instructions)
VALUES('$paymentAccountId'::uuid,'fr','Banque fiscalité QA','Transférez le montant exact.');
"@ | Out-Null

    $baseline = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/tax-summary?currency=USD&start=$([uri]::EscapeDataString($periodStart))&end=$([uri]::EscapeDataString($periodEnd))" -Cookie $adminCookie
    Assert-Status $baseline @(200) 'baseline tax summary'
    $anonymousRules = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/tax-rules?page=1"
    $ruleBody = @{ country_code = 'ZA'; tax_class = 'course'; name = 'TVA cours QA'; rate_basis_points = 1500; status = 'active'; valid_from = [DateTime]::UtcNow.AddMinutes(-5).ToString('o'); valid_until = '' } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/tax-rules" -Cookie $adminCookie -Key ([guid]::NewGuid().ToString()) -Body $ruleBody
    $ruleKey = [guid]::NewGuid().ToString()
    $createdRule = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/tax-rules" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $ruleKey -Body $ruleBody
    Assert-Status $createdRule @(201) 'tax rule create'
    $taxRuleId = [string]$createdRule.Payload.data.public_id
    $replayedRule = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/tax-rules" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $ruleKey -Body $ruleBody
    Assert-Status $replayedRule @(201) 'tax rule replay'
    $overlapBody = @{ country_code = 'ZA'; tax_class = 'course'; name = 'TVA concurrente QA'; rate_basis_points = 1600; status = 'active'; valid_from = [DateTime]::UtcNow.AddMinutes(-1).ToString('o'); valid_until = '' } | ConvertTo-Json -Compress
    $overlap = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/tax-rules" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $overlapBody
    $ruleList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/tax-rules?country=ZA&tax_class=course&status=active&page=1" -Cookie $adminCookie
    Assert-Status $ruleList @(200) 'tax rule list'
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/tax?country=ZA&tax_class=course&currency=USD" -Headers @{ Cookie = $adminCookie }

    $added = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/cart/courses/$slug" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $added @(201) 'course cart add'
    $checkout = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/checkout/orders" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ currency = 'USD'; item_kind = 'course'; tax_country = 'ZA' } | ConvertTo-Json -Compress)
    Assert-Status $checkout @(201) 'taxed checkout'
    $orderId = [string]$checkout.Payload.data.order.public_id
    $payment = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/orders/$orderId" -Cookie $buyerCookie -Csrf $buyerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ payment_account_id = $paymentAccountId; reference_number = "PAY-TAX-$suffix"; paid_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress)
    Assert-Status $payment @(201) 'tax payment submit'
    $paymentId = [string]$payment.Payload.data.offline_payment.public_id
    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/approve" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":""}'
    Assert-Status $approved @(200) 'tax payment approval'
    $documents = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/orders/$orderId/tax-documents" -Cookie $buyerCookie
    Assert-Status $documents @(200) 'buyer tax documents'
    $foreignDocuments = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/orders/$orderId/tax-documents" -Cookie $adminCookie
    $receiptNumber = [string]$documents.Payload.data[0].document_number
    $receiptPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/orders/$orderId/receipt" -Headers @{ Cookie = $buyerCookie }
    $purchasePage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/purchases" -Headers @{ Cookie = $buyerCookie }
    $immutable = Test-DatabaseStatementRejected "UPDATE commerce.tax_documents SET total_minor=0 WHERE order_id='$orderId'::uuid AND document_type='receipt';"
    $privateTrace = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE changes::text LIKE '%tax-buyer-$suffix@example.test%' OR context::text LIKE '%tax-buyer-$suffix@example.test%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%tax-buyer-$suffix@example.test%' OR metadata::text LIKE '%tax-buyer-$suffix@example.test%')::text;" -Scalar

    $refund = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/offline-payments/$paymentId/refund" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ reference_number = "REF-TAX-$suffix"; reason = 'Annulation fiscale runtime'; refunded_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress)
    Assert-Status $refund @(201) 'tax refund'
    $refundedDocuments = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/orders/$orderId/tax-documents" -Cookie $buyerCookie
    Assert-Status $refundedDocuments @(200) 'refunded tax documents'
    $finalSummary = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/tax-summary?currency=USD&start=$([uri]::EscapeDataString($periodStart))&end=$([uri]::EscapeDataString($periodEnd))" -Cookie $adminCookie
    Assert-Status $finalSummary @(200) 'final tax summary'
    $inactiveRuleBody = $ruleBody | ConvertFrom-Json; $inactiveRuleBody.status = 'inactive'
    $updatedRule = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/admin/tax-rules/$taxRuleId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($inactiveRuleBody | ConvertTo-Json -Compress)
    Assert-Status $updatedRule @(200) 'tax rule update'

    $proof = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        security = [ordered]@{ anonymous_admin = $anonymousRules.Status; missing_csrf = $missingCsrf.Status; foreign_order_documents = $foreignDocuments.Status; immutable_document = $immutable; private_email_audit_outbox = $privateTrace }
        rules = [ordered]@{ create = $createdRule.Status; replay_same_rule = [string]$replayedRule.Payload.data.public_id -eq $taxRuleId; overlap = $overlap.Status; list_exact = @($ruleList.Payload.data | Where-Object { $_.public_id -eq $taxRuleId }).Count -eq 1; updated_status = [string]$updatedRule.Payload.data.status }
        calculation = [ordered]@{ subtotal_minor = [int64]$checkout.Payload.data.order.subtotal_minor; tax_minor = [int64]$checkout.Payload.data.order.tax_minor; total_minor = [int64]$checkout.Payload.data.order.total_minor; country = [string]$checkout.Payload.data.order.tax_country; evidence = [string]$checkout.Payload.data.order.tax_evidence_source; rate_basis_points = [int]$checkout.Payload.data.order.items[0].tax_rate_basis_points }
        documents = [ordered]@{ receipt_count = @($documents.Payload.data).Count; receipt_number = $receiptNumber; receipt_hash_length = ([string]$documents.Payload.data[0].content_sha256).Length; credit_count = @($refundedDocuments.Payload.data | Where-Object { $_.document_type -eq 'credit_note' }).Count; receipt_total_minor = [int64]$documents.Payload.data[0].total_minor; receipt_tax_minor = [int64]$documents.Payload.data[0].tax_minor }
        summary = [ordered]@{ receipt_delta = [int]$finalSummary.Payload.data.receipt_count - [int]$baseline.Payload.data.receipt_count; credit_delta = [int]$finalSummary.Payload.data.credit_count - [int]$baseline.Payload.data.credit_count; net_tax_unchanged = [int64]$finalSummary.Payload.data.net_tax_minor -eq [int64]$baseline.Payload.data.net_tax_minor; net_total_unchanged = [int64]$finalSummary.Payload.data.net_total_minor -eq [int64]$baseline.Payload.data.net_total_minor }
        interface = [ordered]@{ admin_page = [int]$adminPage.StatusCode; admin_workspace = $adminPage.Content.Contains('Taxes et reçus') -and $adminPage.Content.Contains('TVA cours QA'); receipt_page = [int]$receiptPage.StatusCode; receipt_workspace = $receiptPage.Content.Contains($receiptNumber) -and $receiptPage.Content.Contains('Empreinte SHA-256'); purchase_page = [int]$purchasePage.StatusCode; purchase_receipt_link = $purchasePage.Content.Contains("/panel/orders/$orderId/receipt") }
    }
    $valid = $proof.security.anonymous_admin -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.foreign_order_documents -eq 404 -and $proof.security.immutable_document -and $proof.security.private_email_audit_outbox -eq '0|0' -and $proof.rules.replay_same_rule -and $proof.rules.overlap -eq 409 -and $proof.rules.list_exact -and $proof.rules.updated_status -eq 'inactive' -and $proof.calculation.subtotal_minor -eq 10000 -and $proof.calculation.tax_minor -eq 1500 -and $proof.calculation.total_minor -eq 11500 -and $proof.calculation.country -eq 'ZA' -and $proof.calculation.evidence -eq 'customer_declared' -and $proof.calculation.rate_basis_points -eq 1500 -and $proof.documents.receipt_count -eq 1 -and $proof.documents.receipt_number -match '^RCT-\d{4}-\d{8}$' -and $proof.documents.receipt_hash_length -eq 64 -and $proof.documents.credit_count -eq 1 -and $proof.documents.receipt_total_minor -eq 11500 -and $proof.documents.receipt_tax_minor -eq 1500 -and $proof.summary.receipt_delta -eq 1 -and $proof.summary.credit_delta -eq 1 -and $proof.summary.net_tax_unchanged -and $proof.summary.net_total_unchanged -and $proof.interface.admin_page -eq 200 -and $proof.interface.admin_workspace -and $proof.interface.receipt_page -eq 200 -and $proof.interface.receipt_workspace -and $proof.interface.purchase_page -eq 200 -and $proof.interface.purchase_receipt_link
    if (-not $valid) { throw "Tax evidence proof failed: $($proof | ConvertTo-Json -Depth 8 -Compress)" }
    $destination = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '../..')) $ReportPath
    $proof | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; security = 'session|admin|csrf|ownership|idempotency|immutable-tax-documents|no-private-outbox'; calculation = 'rule-snapshot|receipt|credit-note|net-summary' } | ConvertTo-Json
}
finally {
    if ($orderId) {
        Invoke-Database @"
DELETE FROM identity.sessions WHERE account_id IN ('$adminId'::uuid,'$buyerId'::uuid,'$teacherId'::uuid);
UPDATE identity.accounts SET status='inactive',contact_verified=false,updated_at=CURRENT_TIMESTAMP WHERE id IN ('$adminId'::uuid,'$buyerId'::uuid,'$teacherId'::uuid);
UPDATE learning.courses SET status='inactive',updated_at=CURRENT_TIMESTAMP WHERE id='$courseId'::uuid;
UPDATE commerce.offline_payment_accounts SET status='inactive' WHERE id='$paymentAccountId'::uuid;
"@ | Out-Null
    } else {
        Invoke-Database "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$buyerId'::uuid,'$teacherId'::uuid);" | Out-Null
    }
}
