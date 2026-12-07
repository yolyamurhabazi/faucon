param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$organizerId, $buyerId, $outsiderId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$eventId, $ticketId, $saleId, $refundedSaleId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$organizerSessionId, $buyerSessionId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $eventId.Substring(0, 8); $slug = "qa-event-check-in-$suffix"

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

$organizerSession=New-SessionSecret; $organizerCsrf=New-SessionSecret; $buyerSession=New-SessionSecret; $buyerCsrf=New-SessionSecret; $outsiderSession=New-SessionSecret; $outsiderCsrf=New-SessionSecret
$organizerCookie="lms_session_v3=$($organizerSession.Raw); lms_csrf_v3=$($organizerCsrf.Raw)"; $buyerCookie="lms_session_v3=$($buyerSession.Raw); lms_csrf_v3=$($buyerCsrf.Raw)"; $outsiderCookie="lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$organizerId'::uuid,'checkin-organizer-$suffix@example.test','Organisateur contrôle runtime','active',true),
('$buyerId'::uuid,'checkin-buyer-$suffix@example.test','Visiteur contrôle runtime','active',true),
('$outsiderId'::uuid,'checkin-outsider-$suffix@example.test','Tiers contrôle runtime','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$organizerId'::uuid,1),('$buyerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$organizerSessionId'::uuid,'$organizerId'::uuid,decode('$($organizerSession.Hash)','hex'),decode('$($organizerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$buyerSessionId'::uuid,'$buyerId'::uuid,decode('$($buyerSession.Hash)','hex'),decode('$($buyerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO community.events(id,creator_id,slug,event_type,status,starts_at,ends_at,timezone,currency) VALUES('$eventId'::uuid,'$organizerId'::uuid,'$slug','in_person','published',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP+INTERVAL '1 day 2 hours','Africa/Johannesburg','USD');
INSERT INTO community.event_translations(event_id,locale,title,summary) VALUES('$eventId'::uuid,'fr','Contrôle entrée runtime','Billet QR signé de bout en bout.');
INSERT INTO community.event_tickets(id,event_id,price_minor,currency,enabled) VALUES('$ticketId'::uuid,'$eventId'::uuid,2500,'USD',true);
INSERT INTO community.event_ticket_translations(ticket_id,locale,title) VALUES('$ticketId'::uuid,'fr','Accès contrôle runtime');
INSERT INTO community.event_ticket_sales(id,buyer_id,ticket_id,code,paid_amount_minor,currency,paid_at,status,refunded_at) VALUES
('$saleId'::uuid,'$buyerId'::uuid,'$ticketId'::uuid,'EV-RUNTIME-$suffix',2500,'USD',CURRENT_TIMESTAMP,'active',NULL),
('$refundedSaleId'::uuid,'$buyerId'::uuid,'$ticketId'::uuid,'EV-REFUND-$suffix',2500,'USD',CURRENT_TIMESTAMP,'refunded',CURRENT_TIMESTAMP);
"@ | Out-Null

    $anonymous=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/event-tickets"
    $wallet=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/event-tickets" -Cookie $buyerCookie; Assert-Status $wallet @(200) 'buyer wallet'
    $pass=@($wallet.Payload.data|Where-Object{$_.public_id-eq$saleId})|Select-Object -First 1
    if($null-eq$pass){throw 'Active event pass is missing from the wallet.'}
    $qr=[string]$pass.qr_value; if($qr-notmatch '#event=([^&]+)&ticket=([^&]+)&token=([A-Za-z0-9_-]{43})'){throw "Unexpected QR value: $qr"}; $token=$Matches[3]
    $walletPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/event-tickets" -Headers @{Cookie=$buyerCookie}
    $checkInPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/events/check-in" -Headers @{Cookie=$organizerCookie}
    $attendees=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/events/$eventId/attendees?status=pending&page=1" -Cookie $organizerCookie; Assert-Status $attendees @(200) 'organizer attendees'
    $outsider=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/events/$eventId/attendees" -Cookie $outsiderCookie
    $checkInKey=[guid]::NewGuid().ToString(); $body=@{ticket_public_id=$saleId;token=$token}|ConvertTo-Json -Compress
    $withoutCsrf=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/check-ins" -Cookie $organizerCookie -Key $checkInKey -Body $body
    $forged=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/check-ins" -Cookie $organizerCookie -Csrf $organizerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ticket_public_id=$saleId;token=('A'*43)}|ConvertTo-Json -Compress)
    $checked=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/check-ins" -Cookie $organizerCookie -Csrf $organizerCsrf.Raw -Key $checkInKey -Body $body; Assert-Status $checked @(200) 'event check-in'
    $replayed=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/check-ins" -Cookie $organizerCookie -Csrf $organizerCsrf.Raw -Key $checkInKey -Body $body; Assert-Status $replayed @(200) 'event check-in replay'
    $second=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/check-ins" -Cookie $organizerCookie -Csrf $organizerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $body
    $walletAfter=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/event-tickets/$saleId" -Cookie $buyerCookie; Assert-Status $walletAfter @(200) 'checked wallet pass'
    $projection=Invoke-Database "SELECT (SELECT count(*) FROM community.event_ticket_check_in_events WHERE ticket_sale_id='$saleId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='event_ticket_sale' AND resource_public_id='$saleId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='event_ticket_sale' AND aggregate_id='$saleId')::text||'|'||(SELECT checked_in_by::text FROM community.event_ticket_sales WHERE id='$saleId'::uuid);" -Scalar
    $tokenLeaks=Invoke-Database "SELECT (SELECT count(*) FROM platform.idempotency_keys WHERE response_body::text LIKE '%$token%')+(SELECT count(*) FROM platform.audit_events WHERE changes::text LIKE '%$token%')+(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%$token%');" -Scalar
    $proof=[ordered]@{
        anonymous_wallet_status=$anonymous.Status; anonymous_refused=$anonymous.Status-eq401; wallet_status=$wallet.Status; wallet_total=[int]$wallet.Payload.meta.pagination.total; qr_is_fragment=$qr.StartsWith("/panel/events/check-in#event=$eventId&ticket=$saleId&token="); qr_token_length=$token.Length
        wallet_page_status=[int]$walletPage.StatusCode; wallet_page_renders=$walletPage.Content.Contains('Mes billets'); check_in_page_status=[int]$checkInPage.StatusCode; check_in_page_renders=$checkInPage.Content.Contains('Contrôle des entrées')
        attendee_status=$attendees.Status; pending_attendees=[int]$attendees.Payload.meta.pagination.total; outsider_status=$outsider.Status; outsider_refused=$outsider.Status-eq403
        csrf_missing_status=$withoutCsrf.Status; csrf_refused=$withoutCsrf.Status-eq403; forged_status=$forged.Status; forged_refused=$forged.Status-eq403
        check_in_status=$checked.Status; checked_buyer=[string]$checked.Payload.data.ticket.buyer_name; replay_status=$replayed.Status; replay_same_time=[string]$replayed.Payload.data.ticket.checked_in_at-eq[string]$checked.Payload.data.ticket.checked_in_at
        second_check_in_status=$second.Status; double_entry_refused=$second.Status-eq409; wallet_checked_in=[bool]$walletAfter.Payload.data.checked_in
        projection=$projection; exactly_one_audit=$projection-eq"1|1|1|$organizerId"; token_leaks=[string]$tokenLeaks; no_token_leak=[int]$tokenLeaks-eq0
    }
    $failures=@($proof.GetEnumerator()|Where-Object{$_.Value-eq$false}); if($failures.Count){throw "Event check-in proof failed: $($failures.Name -join ', ')"}
    $reportPath=Join-Path $PSScriptRoot '../../docs/migration-v3/reports/event-check-in-v3.json'; $proof|ConvertTo-Json -Depth 6|Set-Content -LiteralPath $reportPath -Encoding utf8
    [ordered]@{report=$reportPath;sha256=(Get-FileHash -LiteralPath $reportPath -Algorithm SHA256).Hash.ToLowerInvariant();event=$eventId;ticket=$saleId;projection=$projection}|ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM community.event_ticket_check_in_events WHERE event_id='$eventId'::uuid;
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$organizerId'::uuid,'$buyerId'::uuid,'$outsiderId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_type='event_ticket_sale' AND aggregate_id IN ('$saleId','$refundedSaleId');
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$organizerId'::uuid,'$buyerId'::uuid,'$outsiderId'::uuid);
DELETE FROM community.event_ticket_sales WHERE id IN ('$saleId'::uuid,'$refundedSaleId'::uuid);
DELETE FROM community.events WHERE id='$eventId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$organizerId'::uuid,'$buyerId'::uuid,'$outsiderId'::uuid);
"@ | Out-Null
}
