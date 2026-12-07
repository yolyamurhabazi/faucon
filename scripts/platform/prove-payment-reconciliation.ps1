param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/payment-reconciliation-v3.json'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $sessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$orderMatch, $orderAmount, $orderInternal, $orderCurrency = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$attemptMatch, $attemptAmount, $attemptInternal, $attemptCurrency = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$suffix = $adminId.Substring(0, 8)
$provider = "qa_reconcile_$suffix"
$statementReference = "statement-$suffix"
$runId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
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
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q', '-c', $Sql)
    $null = & wsl @arguments 2>$null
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

$session = New-SessionSecret; $csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$periodStart = [DateTime]::UtcNow.AddHours(-1).ToString('o')
$periodEnd = [DateTime]::UtcNow.AddHours(1).ToString('o')
$records = @(
    [ordered]@{ provider_reference = "match-$suffix"; status = 'captured'; amount_minor = 100; currency = 'USD' },
    [ordered]@{ provider_reference = "amount-$suffix"; status = 'captured'; amount_minor = 401; currency = 'USD' },
    [ordered]@{ provider_reference = "provider-only-$suffix"; status = 'captured'; amount_minor = 300; currency = 'USD' },
    [ordered]@{ provider_reference = "currency-$suffix"; status = 'captured'; amount_minor = 50; currency = 'USD' }
)
$bodyData = [ordered]@{ provider = $provider; statement_reference = $statementReference; period_start = $periodStart; period_end = $periodEnd; currency = 'USD'; records = $records }
$body = $bodyData | ConvertTo-Json -Depth 5 -Compress

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified)
VALUES('$adminId'::uuid,'reconciliation-admin-$suffix@example.test','Administrateur rapprochement QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');

INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,discount_minor,tax_minor,total_minor,cart_fingerprint,expires_at,paid_at,created_at,updated_at) VALUES
('$orderMatch'::uuid,'$adminId'::uuid,'paid','USD',100,0,0,100,replace('$orderMatch','-','')||replace('$orderMatch','-',''),CURRENT_TIMESTAMP+INTERVAL '1 hour',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$orderAmount'::uuid,'$adminId'::uuid,'paid','USD',400,0,0,400,replace('$orderAmount','-','')||replace('$orderAmount','-',''),CURRENT_TIMESTAMP+INTERVAL '1 hour',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$orderInternal'::uuid,'$adminId'::uuid,'paid','USD',200,0,0,200,replace('$orderInternal','-','')||replace('$orderInternal','-',''),CURRENT_TIMESTAMP+INTERVAL '1 hour',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$orderCurrency'::uuid,'$adminId'::uuid,'paid','EUR',50,0,0,50,replace('$orderCurrency','-','')||replace('$orderCurrency','-',''),CURRENT_TIMESTAMP+INTERVAL '1 hour',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.payment_attempts(id,order_id,provider,provider_reference,status,amount_minor,currency,idempotency_key,captured_at,created_at,updated_at) VALUES
('$attemptMatch'::uuid,'$orderMatch'::uuid,'$provider','match-$suffix','captured',100,'USD','$(New-Guid)'::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$attemptAmount'::uuid,'$orderAmount'::uuid,'$provider','amount-$suffix','captured',400,'USD','$(New-Guid)'::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$attemptInternal'::uuid,'$orderInternal'::uuid,'$provider','internal-only-$suffix','captured',200,'USD','$(New-Guid)'::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$attemptCurrency'::uuid,'$orderCurrency'::uuid,'$provider','currency-$suffix','captured',50,'EUR','$(New-Guid)'::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations?page=1"
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body $body
    $duplicateData = [ordered]@{ provider = $provider; statement_reference = $statementReference; period_start = $periodStart; period_end = $periodEnd; currency = 'USD'; records = @($records + $records[0]) }
    $duplicateLine = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($duplicateData | ConvertTo-Json -Depth 5 -Compress)

    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $body
    Assert-Status $created @(201) 'reconciliation create'
    $runId = [string]$created.Payload.data.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $body
    Assert-Status $replayed @(201) 'reconciliation replay'
    $duplicateStatement = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $body
    $listed = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations?provider=$provider&status=review_required&page=1" -Cookie $cookie
    Assert-Status $listed @(200) 'reconciliation list'
    $detail = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payment-reconciliations/$runId" -Cookie $cookie
    Assert-Status $detail @(200) 'reconciliation detail'
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/payment-reconciliation?provider=$provider" -Headers @{ Cookie = $cookie }

    $persistence = Invoke-Database "SELECT status||'|'||statement_count::text||'|'||internal_count::text||'|'||matched_count::text||'|'||discrepancy_count::text||'|'||statement_total_minor::text||'|'||internal_total_minor::text||'|'||(SELECT count(*) FROM commerce.payment_reconciliation_lines WHERE run_id=run.id)::text||'|'||(SELECT string_agg(result||':'||quantity::text,',' ORDER BY result) FROM (SELECT result,count(*) quantity FROM commerce.payment_reconciliation_lines WHERE run_id=run.id GROUP BY result) grouped) FROM commerce.payment_reconciliation_runs run WHERE id='$runId'::uuid;" -Scalar
    $audit = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='payment_reconciliation')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='payment_reconciliation' AND aggregate_id='$runId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND changes::text LIKE '%match-$suffix%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$runId' AND payload::text LIKE '%match-$suffix%')::text;" -Scalar
    $immutable = Test-DatabaseStatementRejected "UPDATE commerce.payment_reconciliation_runs SET status='balanced' WHERE id='$runId'::uuid;"
    $lineResults = @($detail.Payload.data.lines | ForEach-Object { [string]$_.result } | Sort-Object)
    $expectedResults = @('amount_mismatch','currency_mismatch','matched','missing_internal','missing_provider')

    $proof = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        security = [ordered]@{ anonymous = $anonymous.Status; missing_csrf = $missingCsrf.Status; duplicate_statement_line = $duplicateLine.Status; immutable_sql_update = $immutable }
        idempotency = [ordered]@{ replay_status = $replayed.Status; same_snapshot = [string]$replayed.Payload.data.public_id -eq $runId; duplicate_statement_reference = $duplicateStatement.Status }
        interface = [ordered]@{ list_status = $listed.Status; exact_filtered_result = @($listed.Payload.data).Count -eq 1 -and [string]$listed.Payload.data[0].public_id -eq $runId; detail_status = $detail.Status; page_status = [int]$page.StatusCode; workspace_visible = $page.Content.Contains('Rapprochement des paiements') -and $page.Content.Contains($provider) }
        result = [ordered]@{ status = [string]$created.Payload.data.status; line_results = $lineResults; all_explanations = (($lineResults -join '|') -eq ($expectedResults -join '|')); persistence = $persistence; immutable_audit = $audit }
    }
    $valid = $proof.security.anonymous -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.duplicate_statement_line -eq 422 -and $proof.security.immutable_sql_update -and $proof.idempotency.same_snapshot -and $proof.idempotency.duplicate_statement_reference -eq 409 -and $proof.interface.exact_filtered_result -and $proof.interface.page_status -eq 200 -and $proof.interface.workspace_visible -and $proof.result.status -eq 'review_required' -and $proof.result.all_explanations -and $proof.result.persistence -eq 'review_required|4|4|1|4|851|700|5|amount_mismatch:1,currency_mismatch:1,matched:1,missing_internal:1,missing_provider:1' -and $proof.result.immutable_audit -eq '1|1|0|0'
    if (-not $valid) { throw "Payment reconciliation proof failed: $($proof | ConvertTo-Json -Depth 8 -Compress)" }
    $destination = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '../..')) $ReportPath
    $proof | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; security = 'session|admin|csrf|idempotency|append-only'; persistence = $persistence } | ConvertTo-Json
}
finally {
    # The snapshot, lines, referenced payment attempts and audit trace are
    # deliberately immutable production evidence. Revoke the temporary login
    # and deactivate its identity; no usable QA account remains.
    if ($runId) {
        Invoke-Database "DELETE FROM identity.sessions WHERE account_id='$adminId'::uuid; UPDATE identity.accounts SET status='inactive',contact_verified=false,updated_at=CURRENT_TIMESTAMP WHERE id='$adminId'::uuid;" | Out-Null
    }
    else {
        Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM commerce.payment_attempts WHERE order_id IN ('$orderMatch'::uuid,'$orderAmount'::uuid,'$orderInternal'::uuid,'$orderCurrency'::uuid); DELETE FROM commerce.orders WHERE id IN ('$orderMatch'::uuid,'$orderAmount'::uuid,'$orderInternal'::uuid,'$orderCurrency'::uuid); DELETE FROM identity.accounts WHERE id='$adminId'::uuid;" | Out-Null
    }
}
