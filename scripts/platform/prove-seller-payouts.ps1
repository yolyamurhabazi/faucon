param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/seller-payouts-v3.json'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$sellerTemplate = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$adminId, $sellerId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$adminSessionId, $sellerSessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$payableId, $seedAssetId, $seedTransactionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$suffix = $sellerId.Substring(0, 8)
$provider = "qa_payout_$suffix"
$providerReference = "transfer-$suffix-0001"
$completedPayoutId, $rejectedPayoutId = $null, $null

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
$sellerSession = New-SessionSecret
$sellerCsrf = New-SessionSecret
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
$sellerCookie = "lms_session_v3=$($sellerSession.Raw); lms_csrf_v3=$($sellerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'payout-admin-$suffix@example.test','Administrateur reversement QA','active',true),
('$sellerId'::uuid,'payout-seller-$suffix@example.test','Vendeur reversement QA $suffix','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$sellerId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$sellerTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$sellerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$sellerSessionId'::uuid,'$sellerId'::uuid,decode('$($sellerSession.Hash)','hex'),decode('$($sellerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.ledger_accounts(id,account_key,owner_account_id,account_type,purpose,currency) VALUES
('$payableId'::uuid,'liability:seller:${sellerId}:USD','$sellerId'::uuid,'liability','seller_payable','USD'),
('$seedAssetId'::uuid,'asset:qa-payout-seed:${sellerId}:USD',NULL,'asset','offline_clearing','USD');
INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by)
VALUES('$seedTransactionId'::uuid,'qa_payout_runtime','$sellerId'::uuid,'seller_credit','USD','draft','$adminId'::uuid);
INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor,memo) VALUES
('$seedTransactionId'::uuid,'$seedAssetId'::uuid,1,'debit',10000,'QA payout funding'),
('$seedTransactionId'::uuid,'$payableId'::uuid,2,'credit',10000,'QA seller payable');
UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id='$seedTransactionId'::uuid;
"@ | Out-Null

    $anonymousSeller = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/payouts?currency=USD&page=1"
    $anonymousAdmin = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payouts?page=1"
    $nonAdmin = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payouts?page=1" -Cookie $sellerCookie
    $requestBody = @{ amount_minor = 6000; currency = 'USD'; destination_label = 'Mobile Money vérifié •••• 4401' } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/payouts" -Cookie $sellerCookie -Key ([guid]::NewGuid().ToString()) -Body $requestBody
    $requestKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/payouts" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key $requestKey -Body $requestBody
    Assert-Status $created @(201) 'payout request'
    $completedPayoutId = [string]$created.Payload.data.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/payouts" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key $requestKey -Body $requestBody
    Assert-Status $replayed @(201) 'payout request replay'
    $reserved = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/payouts/summary?currency=USD" -Cookie $sellerCookie
    Assert-Status $reserved @(200) 'reserved payout summary'
    $overdrawn = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/payouts" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ amount_minor = 5000; currency = 'USD'; destination_label = 'Compte vérifié •••• 9991' } | ConvertTo-Json -Compress)
    $adminList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/payouts?status=requested&currency=USD&search=$suffix&page=1" -Cookie $adminCookie
    Assert-Status $adminList @(200) 'admin payout list'

    $completionBody = @{ provider = $provider; provider_reference = $providerReference; completed_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress
    $missingCompletionCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$completedPayoutId/complete" -Cookie $adminCookie -Key ([guid]::NewGuid().ToString()) -Body $completionBody
    $unsafeProof = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$completedPayoutId/complete" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ provider = $provider; provider_reference = 'unsafe reference'; completed_at = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json -Compress)
    $completionKey = [guid]::NewGuid().ToString()
    $completed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$completedPayoutId/complete" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $completionKey -Body $completionBody
    Assert-Status $completed @(200) 'payout completion'
    $completionReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$completedPayoutId/complete" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $completionKey -Body $completionBody
    Assert-Status $completionReplay @(200) 'payout completion replay'

    $secondRequest = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/payouts" -Cookie $sellerCookie -Csrf $sellerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ amount_minor = 1000; currency = 'USD'; destination_label = 'Compte vérifié •••• 2210' } | ConvertTo-Json -Compress)
    Assert-Status $secondRequest @(201) 'second payout request'
    $rejectedPayoutId = [string]$secondRequest.Payload.data.public_id
    $duplicateReference = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$rejectedPayoutId/complete" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $completionBody
    $rejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/payouts/$rejectedPayoutId/reject" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ reason = 'Référence de transfert déjà utilisée.' } | ConvertTo-Json -Compress)
    Assert-Status $rejected @(200) 'payout rejection'
    $finalSummary = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/payouts/summary?currency=USD" -Cookie $sellerCookie
    Assert-Status $finalSummary @(200) 'final payout summary'
    $sellerList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/payouts?currency=USD&page=1" -Cookie $sellerCookie
    Assert-Status $sellerList @(200) 'seller payout list'
    $transactionId = [string]$completed.Payload.data.transaction_id
    $journal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/financial/transactions?currency=USD&event_type=payout_completed&search=$transactionId&page=1" -Cookie $adminCookie
    Assert-Status $journal @(200) 'payout financial journal'
    $sellerPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/financial/payouts?currency=USD" -Headers @{ Cookie = $sellerCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/payouts?search=$suffix" -Headers @{ Cookie = $adminCookie }
    $journalPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/financial-journal?event_type=payout_completed&search=$transactionId" -Headers @{ Cookie = $adminCookie }

    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM commerce.payout_requests WHERE seller_account_id='$sellerId'::uuid)::text||'|'||(SELECT string_agg(status||':'||amount_minor::text,',' ORDER BY status) FROM commerce.payout_requests WHERE seller_account_id='$sellerId'::uuid)||'|'||(SELECT count(*)::text||':'||COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0)::text||':'||COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0)::text FROM commerce.ledger_entries WHERE transaction_id='$([string]$completed.Payload.data.transaction_id)'::uuid);" -Scalar
    $securityEvidence = Invoke-Database "SELECT length(provider_reference_hash)::text||'|'||provider_reference_last4||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$sellerId'::uuid) AND (changes::text LIKE '%$providerReference%' OR context::text LIKE '%$providerReference%'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%$providerReference%' OR metadata::text LIKE '%$providerReference%')::text FROM commerce.payout_requests WHERE id='$completedPayoutId'::uuid;" -Scalar
    $auditEvidence = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$sellerId'::uuid) AND resource_type='seller_payout')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='seller_payout' AND aggregate_id IN ('$completedPayoutId','$rejectedPayoutId'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_ledger_transaction' AND aggregate_id='$([string]$completed.Payload.data.transaction_id)')::text;" -Scalar
    $immutable = Test-DatabaseStatementRejected "UPDATE commerce.payout_requests SET destination_label='mutation interdite' WHERE id='$completedPayoutId'::uuid;"

    $proof = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        security = [ordered]@{ anonymous_seller = $anonymousSeller.Status; anonymous_admin = $anonymousAdmin.Status; non_admin = $nonAdmin.Status; missing_request_csrf = $missingCsrf.Status; missing_completion_csrf = $missingCompletionCsrf.Status; unsafe_provider_proof = $unsafeProof.Status; immutable_sql_update = $immutable; provider_reference_storage = $securityEvidence }
        idempotency = [ordered]@{ request_replay_status = $replayed.Status; same_request = [string]$replayed.Payload.data.public_id -eq $completedPayoutId; completion_replay_status = $completionReplay.Status; same_transaction = [string]$completionReplay.Payload.data.transaction_id -eq [string]$completed.Payload.data.transaction_id; duplicate_provider_reference = $duplicateReference.Status }
        balance = [ordered]@{ reserved_available_minor = [int64]$reserved.Payload.data.available_minor; overdrawn_status = $overdrawn.Status; final_ledger_minor = [int64]$finalSummary.Payload.data.ledger_balance_minor; final_pending_minor = [int64]$finalSummary.Payload.data.pending_minor; final_available_minor = [int64]$finalSummary.Payload.data.available_minor; final_completed_minor = [int64]$finalSummary.Payload.data.completed_minor }
        interface = [ordered]@{ admin_list = $adminList.Status; seller_list = $sellerList.Status; journal = $journal.Status; journal_exact_result = @($journal.Payload.data).Count -eq 1 -and [string]$journal.Payload.data[0].public_id -eq $transactionId -and [string]$journal.Payload.data[0].event_type -eq 'payout_completed'; seller_page = [int]$sellerPage.StatusCode; admin_page = [int]$adminPage.StatusCode; journal_page = [int]$journalPage.StatusCode; seller_workspace = $sellerPage.Content.Contains('Mes reversements'); admin_workspace = $adminPage.Content.Contains('Reversements vendeurs') -and $adminPage.Content.Contains("Vendeur reversement QA $suffix"); journal_workspace = $journalPage.Content.Contains('Journal financier') -and $journalPage.Content.Contains('Reversement vendeur') }
        persistence = [ordered]@{ requests_and_ledger = $persistence; audit_and_outbox = $auditEvidence; completed_status = [string]$completed.Payload.data.status; rejected_status = [string]$rejected.Payload.data.status }
    }
    $valid = $proof.security.anonymous_seller -eq 401 -and $proof.security.anonymous_admin -eq 401 -and $proof.security.non_admin -eq 403 -and $proof.security.missing_request_csrf -eq 403 -and $proof.security.missing_completion_csrf -eq 403 -and $proof.security.unsafe_provider_proof -eq 422 -and $proof.security.immutable_sql_update -and $proof.security.provider_reference_storage -match '^64\|.{4}\|0\|0$' -and $proof.idempotency.same_request -and $proof.idempotency.same_transaction -and $proof.idempotency.duplicate_provider_reference -eq 409 -and $proof.balance.reserved_available_minor -eq 4000 -and $proof.balance.overdrawn_status -eq 409 -and $proof.balance.final_ledger_minor -eq 4000 -and $proof.balance.final_pending_minor -eq 0 -and $proof.balance.final_available_minor -eq 4000 -and $proof.balance.final_completed_minor -eq 6000 -and $proof.interface.admin_list -eq 200 -and $proof.interface.seller_list -eq 200 -and $proof.interface.journal -eq 200 -and $proof.interface.journal_exact_result -and $proof.interface.seller_page -eq 200 -and $proof.interface.admin_page -eq 200 -and $proof.interface.journal_page -eq 200 -and $proof.interface.seller_workspace -and $proof.interface.admin_workspace -and $proof.interface.journal_workspace -and $proof.persistence.requests_and_ledger -eq '2|completed:6000,rejected:1000|2:6000:6000' -and $proof.persistence.audit_and_outbox -eq '4|4|1' -and $proof.persistence.completed_status -eq 'completed' -and $proof.persistence.rejected_status -eq 'rejected'
    if (-not $valid) { throw "Seller payout proof failed: $($proof | ConvertTo-Json -Depth 8 -Compress)" }
    $destination = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '../..')) $ReportPath
    $proof | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; security = 'session|permission|admin|csrf|idempotency|append-only|hashed-provider-reference'; persistence = $persistence } | ConvertTo-Json
}
finally {
    # Completed/rejected payouts and the balanced ledger evidence are immutable.
    # Revoke both temporary sessions and deactivate the proof identities.
    Invoke-Database "DELETE FROM identity.sessions WHERE account_id IN ('$adminId'::uuid,'$sellerId'::uuid); UPDATE identity.accounts SET status='inactive',contact_verified=false,updated_at=CURRENT_TIMESTAMP WHERE id IN ('$adminId'::uuid,'$sellerId'::uuid);" | Out-Null
}
