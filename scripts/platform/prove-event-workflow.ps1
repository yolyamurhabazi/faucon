param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/event-workflow-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"
$creatorId = [guid]::NewGuid().ToString(); $reporterId = [guid]::NewGuid().ToString(); $sessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString(); $categoryTranslationId = [guid]::NewGuid().ToString()
$eventId = [guid]::NewGuid().ToString(); $privateEventId = [guid]::NewGuid().ToString(); $eventTranslationId = [guid]::NewGuid().ToString(); $privateTranslationId = [guid]::NewGuid().ToString()
$ticketId = [guid]::NewGuid().ToString(); $ticketTranslationId = [guid]::NewGuid().ToString(); $speakerId = [guid]::NewGuid().ToString(); $speakerTranslationId = [guid]::NewGuid().ToString(); $locationId = [guid]::NewGuid().ToString()
$reportKey = [guid]::NewGuid().ToString(); $reportId = $null; $token = "event$([guid]::NewGuid().ToString('N').Substring(0, 10))"; $slug = "rencontre-$token"; $legacyBase = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds() * 1000 + (Get-Random -Minimum 1 -Maximum 900)
$seedAttempted = $false

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($bytes) } finally { $generator.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_'); $hasher = [Security.Cryptography.SHA256]::Create()
    try { $digest = $hasher.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $hasher.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','/usr/bin/psql',$DatabaseUrl,'-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql); $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }; if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}',[int[]]$ExpectedStatus=@(200))
    $headers = @{ Accept='application/json'; 'Accept-Language'='fr' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; SkipHttpErrorCheck=$true; Method=$Method; Uri=$Uri; Headers=$headers }; if ($Method -ne 'GET') { $request.ContentType='application/json'; $request.Body=$Body }
    $response = Invoke-WebRequest @request; if ([int]$response.StatusCode -notin $ExpectedStatus) { throw "Unexpected HTTP $($response.StatusCode) from ${Uri}: $($response.Content)" }
    [pscustomobject]@{ Status=[int]$response.StatusCode; Payload=if($response.Content){$response.Content|ConvertFrom-Json}else{$null}; Raw=[string]$response.Content }
}

$session=New-SessionSecret; $csrf=New-SessionSecret; $cookie="lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
try {
    $seedAttempted=$true
    Invoke-Database @"
INSERT INTO identity.accounts(id,display_name,username,email,status,contact_verified) VALUES
('$creatorId'::uuid,'Organisateur $token','organisateur-$token','organisateur-$token@example.test','active',true),
('$reporterId'::uuid,'Visiteur $token','visiteur-$token','visiteur-$token@example.test','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$reporterId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$reporterId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES('$categoryId'::uuid,$legacyBase,'categorie-$token',true);
INSERT INTO learning.category_translations(id,legacy_id,category_id,locale,title) VALUES('$categoryTranslationId'::uuid,$($legacyBase+1),'$categoryId'::uuid,'fr','Innovation $token');
INSERT INTO community.events(id,creator_id,category_id,slug,event_type,status,is_private,thumbnail_path,sales_count,capacity,duration_minutes,starts_at,ends_at,currency) VALUES
('$eventId'::uuid,'$creatorId'::uuid,'$categoryId'::uuid,'$slug','in_person','published',false,NULL,17,120,90,CURRENT_TIMESTAMP+INTERVAL '2 days',CURRENT_TIMESTAMP+INTERVAL '2 days 90 minutes','USD'),
('$privateEventId'::uuid,'$creatorId'::uuid,'$categoryId'::uuid,'secret-$token','online','published',true,NULL,99,10,30,CURRENT_TIMESTAMP+INTERVAL '3 days',CURRENT_TIMESTAMP+INTERVAL '3 days 30 minutes','USD');
INSERT INTO community.event_translations(id,event_id,locale,title,subtitle,summary,description) VALUES
('$eventTranslationId'::uuid,'$eventId'::uuid,'fr','Rencontre vérifiée $token','Construire et apprendre','Résumé public <b>$token</b>','Description professionnelle $token'),
('$privateTranslationId'::uuid,'$privateEventId'::uuid,'fr','Secret $token','Privé','Ne doit pas apparaître','Invisible');
INSERT INTO community.event_tickets(id,event_id,price_minor,currency,capacity,enabled,display_order) VALUES('$ticketId'::uuid,'$eventId'::uuid,12500,'USD',50,true,1);
INSERT INTO community.event_ticket_translations(id,ticket_id,locale,title,description,options) VALUES('$ticketTranslationId'::uuid,'$ticketId'::uuid,'fr','Accès standard','Billet de démonstration','["badge"]'::jsonb);
INSERT INTO community.event_speakers(id,event_id,enabled,display_order) VALUES('$speakerId'::uuid,'$eventId'::uuid,true,1);
INSERT INTO community.event_speaker_translations(id,speaker_id,locale,name,job_title,description) VALUES('$speakerTranslationId'::uuid,'$speakerId'::uuid,'fr','Aubin Démo','Ingénieur senior','Intervenant de preuve.');
INSERT INTO community.event_locations(id,event_id,address,zip_code) VALUES('$locationId'::uuid,'$eventId'::uuid,'Kinshasa','00000');
"@ | Out-Null
    $catalog=Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/events?locale=fr&search=$token&type=in_person&timing=upcoming&category=categorie-$token&sort=popular"
    $detail=Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/events/${slug}?locale=fr"
    $categories=Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/events/categories?locale=fr"
    $global=Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/search?q=$token&type=events&locale=fr"
    $anonymous=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/events/$eventId/reports" -Key ([guid]::NewGuid().ToString()) -Body (@{reason='other';message='Test anonyme'}|ConvertTo-Json -Compress) -ExpectedStatus @(401,403)
    $csrfRejected=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/events/$eventId/reports" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body (@{reason='other';message='Test sans CSRF'}|ConvertTo-Json -Compress) -ExpectedStatus @(403)
    $reportBody=@{reason='other';message="Signalement vérifié $token"}|ConvertTo-Json -Compress
    $reported=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/events/$eventId/reports" -Cookie $cookie -Csrf $csrf.Raw -Key $reportKey -Body $reportBody -ExpectedStatus @(201); $reportId=[string]$reported.Payload.data.public_id
    $replayed=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/events/$eventId/reports" -Cookie $cookie -Csrf $csrf.Raw -Key $reportKey -Body $reportBody -ExpectedStatus @(200)
    $conflict=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/events/$eventId/reports" -Cookie $cookie -Csrf $csrf.Raw -Key $reportKey -Body (@{reason='spam';message='Contenu divergent'}|ConvertTo-Json -Compress) -ExpectedStatus @(409)
    $listPage=Invoke-WebRequest -Uri "$WebBaseUrl/events?search=$token&type=in_person&timing=upcoming" -UseBasicParsing -SkipHttpErrorCheck
    $detailPage=Invoke-WebRequest -Uri "$WebBaseUrl/events/$slug" -UseBasicParsing -SkipHttpErrorCheck
    Push-Location (Join-Path $root 'apps\backend')
    try {
        & wsl env "LMS_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go run ./cmd/migrate -action up | Out-Null; if($LASTEXITCODE-ne 0){throw 'Test database migration failed.'}
        & wsl env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/events ./internal/discovery -count=1; if($LASTEXITCODE-ne 0){throw 'Event tests failed.'}
    } finally { Pop-Location }
    $items=@($catalog.Payload.data); $globalItems=@($global.Payload.data.groups|Where-Object{$_.type-eq'events'}|ForEach-Object{$_.items}); $categoryItems=@($categories.Payload.data|Where-Object{$_.public_id-eq$categoryId})
    $privateLeak=@('legacy_id','creator_id','category_id','reviewer_message','deleted_at','idempotency_key')|Where-Object{$_-in @($detail.Payload.data.PSObject.Properties.Name)}
    $trace=Invoke-Database "SELECT (SELECT count(*) FROM community.event_reports WHERE id='$reportId'::uuid AND idempotency_key='$reportKey'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$reportId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$reportId')::text;" -Scalar; $counts=$trace.Split('|')
    $listHtml=[string]$listPage.Content; $detailHtml=[string]$detailPage.Content
    $proof=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');endpoints=[ordered]@{api=$apiBaseUrl;web=$WebBaseUrl};catalog=[ordered]@{status=$catalog.Status;total=[int]$catalog.Payload.meta.pagination.total;public_visible=@($items|Where-Object{$_.public_id-eq$eventId}).Count-eq 1;private_hidden=@($items|Where-Object{$_.public_id-eq$privateEventId}).Count-eq 0;category_visible=$categoryItems.Count-eq 1};detail=[ordered]@{status=$detail.Status;tickets=@($detail.Payload.data.tickets).Count;speakers=@($detail.Payload.data.speakers).Count;location=[string]$detail.Payload.data.location.address;private_fields_exposed=@($privateLeak)};security=[ordered]@{anonymous_rejected=$anonymous.Status-in @(401,403);csrf_rejected=$csrfRejected.Status-eq 403;report_status=$reported.Status;replay_status=$replayed.Status;reused=[bool]$replayed.Payload.data.reused;conflict_rejected=$conflict.Status-eq 409};discovery=[ordered]@{status=$global.Status;results=$globalItems.Count;canonical=if($globalItems.Count){[string]$globalItems[0].canonical_url}else{''}};rendering=[ordered]@{list_status=[int]$listPage.StatusCode;detail_status=[int]$detailPage.StatusCode;title_present=$listHtml.Contains("Rencontre vérifiée $token");ticket_present=$detailHtml.Contains('Accès standard');speaker_present=$detailHtml.Contains('Aubin Démo');raw_html_not_rendered=-not $detailHtml.Contains("<b>$token</b>");empty_image_absent=-not $listHtml.Contains('<img src=""')-and-not $detailHtml.Contains('<img src=""')};persistence=[ordered]@{reports=[int]$counts[0];outbox=[int]$counts[1];audit=[int]$counts[2]};tests='passed'}
    if($proof.catalog.total-ne 1-or-not $proof.catalog.public_visible-or-not $proof.catalog.private_hidden-or-not $proof.catalog.category_visible-or $proof.detail.tickets-ne 1-or $proof.detail.speakers-ne 1-or $proof.detail.location-ne'Kinshasa'-or $privateLeak.Count-ne 0-or-not $proof.security.anonymous_rejected-or-not $proof.security.csrf_rejected-or $proof.security.report_status-ne 201-or-not $proof.security.reused-or-not $proof.security.conflict_rejected-or $proof.discovery.results-ne 1-or $proof.discovery.canonical-ne "/events/$slug"-or $proof.rendering.list_status-ne 200-or $proof.rendering.detail_status-ne 200-or-not $proof.rendering.title_present-or-not $proof.rendering.ticket_present-or-not $proof.rendering.speaker_present-or-not $proof.rendering.raw_html_not_rendered-or-not $proof.rendering.empty_image_absent-or $proof.persistence.reports-ne 1-or $proof.persistence.outbox-ne 1-or $proof.persistence.audit-ne 1){throw "Event proof incomplete: $($proof|ConvertTo-Json -Depth 10 -Compress)"}
    $destination=Join-Path $root $ReportPath; New-Item -ItemType Directory -Force -Path (Split-Path $destination)|Out-Null; $proof|ConvertTo-Json -Depth 10|Set-Content -LiteralPath $destination -Encoding UTF8; $checksum=(Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$destination;sha256=$checksum;event=$eventId;report_id=$reportId;rendering="$($proof.rendering.list_status)|$($proof.rendering.detail_status)";security='session+csrf+visibility+idempotency'}|ConvertTo-Json
} finally {
    if($seedAttempted){try{if($reportId){Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id='$reportId'; DELETE FROM platform.audit_events WHERE resource_public_id='$reportId';"|Out-Null};Invoke-Database "DELETE FROM community.events WHERE id IN ('$eventId'::uuid,'$privateEventId'::uuid); DELETE FROM learning.categories WHERE id='$categoryId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$creatorId'::uuid,'$reporterId'::uuid);"|Out-Null}catch{Write-Warning "Temporary event proof cleanup failed: $($_.Exception.Message)"}}
}
