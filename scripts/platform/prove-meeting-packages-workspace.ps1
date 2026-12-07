param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-packages-workspace-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($bytes) } finally { $generator.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; TimeoutSec = 30; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/meetingpackages ./internal/commerce -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Meeting package integration tests failed.' }
}
finally { Pop-Location }

$teacherId, $otherId, $learnerId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$teacherSessionId, $otherSessionId, $learnerSessionId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$teacherSession = New-SessionSecret
$teacherCsrf = New-SessionSecret
$otherSession = New-SessionSecret
$otherCsrf = New-SessionSecret
$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$teacherCookie = "lms_session_v3=$($teacherSession.Raw); lms_csrf_v3=$($teacherCsrf.Raw)"
$otherCookie = "lms_session_v3=$($otherSession.Raw); lms_csrf_v3=$($otherCsrf.Raw)"
$learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
$createKey, $updateKey, $deleteKey = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$packageId, $saleId = '', [guid]::NewGuid().ToString()
$sessionIds = @([guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString())

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,username,display_name,status,contact_verified,banned) VALUES
('$teacherId'::uuid,'package-teacher-$($teacherId.Substring(0,8))','Package Teacher QA','active',true,false),
('$otherId'::uuid,'package-other-$($otherId.Substring(0,8))','Package Other QA','active',true,false),
('$learnerId'::uuid,'package-learner-$($learnerId.Substring(0,8))','Package Learner QA','active',true,false);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT account.id,role.id,true FROM identity.accounts account CROSS JOIN identity.roles role
WHERE account.id IN ('$teacherId'::uuid,'$otherId'::uuid,'$learnerId'::uuid) AND role.code='admin';
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$teacherId'::uuid,1),('$otherId'::uuid,1),('$learnerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$teacherSessionId'::uuid,'$teacherId'::uuid,decode('$($teacherSession.Hash)','hex'),decode('$($teacherCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$otherSessionId'::uuid,'$otherId'::uuid,decode('$($otherSession.Hash)','hex'),decode('$($otherCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$learnerSessionId'::uuid,'$learnerId'::uuid,decode('$($learnerSession.Hash)','hex'),decode('$($learnerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-packages"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-packages" -Cookie $teacherCookie
    Assert-Status $initial @(200) 'initial meeting packages'
    $body = @{ locale = 'fr'; title = 'Coaching carrière'; icon_path = ''; duration_quantity = 6; duration_unit = 'week'; session_count = 4; session_duration_minutes = 60; currency = 'USD'; price_minor = 12000; discount_percent = 25; enabled = $true } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-packages" -Cookie $teacherCookie -Key ([guid]::NewGuid().ToString()) -Body $body
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-packages" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $createKey -Body $body
    Assert-Status $created @(201) 'create meeting package'
    $packageId = [string]$created.Payload.data.package.public_id
    $replayed = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/meeting-packages" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $createKey -Body $body
    Assert-Status $replayed @(200) 'replay meeting package creation'
    $publicCatalog = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/meeting-packages?search=Coaching%20carri%C3%A8re&pricing=paid&sort=price_asc"
    $publicPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/meeting-packages?search=Coaching%20carri%C3%A8re&pricing=paid" -Headers @{ 'Accept-Language' = 'fr' }
    $paidAcquisition = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/meeting-packages/$packageId/acquire" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $cartAddKey = [guid]::NewGuid().ToString()
    $addedToCart = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/cart/meeting-packages/$packageId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $cartAddKey -Body '{}'
    Assert-Status $addedToCart @(201) 'add meeting package to cart'
    $cartItemId = [string]$addedToCart.Payload.data.item_public_id
    $learnerCart = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/cart" -Cookie $learnerCookie
    $removedFromCart = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/cart/items/$cartItemId" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $divergent = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/meeting-packages" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $createKey -Body ($body.Replace('Coaching carrière','Coaching avancé'))
    $otherList = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-packages" -Cookie $otherCookie
    $otherUpdate = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/me/meeting-packages/$packageId" -Cookie $otherCookie -Csrf $otherCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $body

    $updatedBody = $body.Replace('Coaching carrière','Coaching professionnel').Replace('"enabled":true','"enabled":false')
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/me/meeting-packages/$packageId" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $updateKey -Body $updatedBody
    Assert-Status $updated @(200) 'update meeting package'
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/packages" -Headers @{ Cookie = $teacherCookie; 'Accept-Language' = 'fr' }

    Invoke-Database "INSERT INTO learning.meeting_package_sales(id,meeting_package_id,learner_id,session_duration_minutes,currency,paid_amount_minor,paid_at,expires_at) VALUES('$saleId'::uuid,'$packageId'::uuid,'$learnerId'::uuid,60,'USD',9000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+INTERVAL '6 weeks');" | Out-Null
    Invoke-Database @"
INSERT INTO learning.meeting_package_sessions(id,meeting_package_sale_id,creator_id,sequence_number,scheduled_at,duration_minutes,status,finished_at,finished_by) VALUES
('$($sessionIds[0])'::uuid,'$saleId'::uuid,'$teacherId'::uuid,1,CURRENT_TIMESTAMP+INTERVAL '1 day',60,'active',NULL,NULL),
('$($sessionIds[1])'::uuid,'$saleId'::uuid,'$teacherId'::uuid,2,CURRENT_TIMESTAMP-INTERVAL '1 day',60,'finished',CURRENT_TIMESTAMP,'$teacherId'::uuid),
('$($sessionIds[2])'::uuid,'$saleId'::uuid,'$teacherId'::uuid,3,NULL,60,'draft',NULL,NULL),
('$($sessionIds[3])'::uuid,'$saleId'::uuid,'$teacherId'::uuid,4,NULL,60,'draft',NULL,NULL);
"@ | Out-Null
    $soldList = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-package-sales/sold?search=Package%20Learner&status=open&sort=paid_amount_desc" -Cookie $teacherCookie
    $purchasedList = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-package-sales/purchased?status=open" -Cookie $learnerCookie
    $outsiderPurchased = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-package-sales/purchased" -Cookie $otherCookie
    $soldPanel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/sold-packages" -Headers @{ Cookie = $teacherCookie; 'Accept-Language' = 'fr' }
    $purchasedPanel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/purchased-packages" -Headers @{ Cookie = $learnerCookie; 'Accept-Language' = 'fr' }
    $soldSessions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions" -Cookie $teacherCookie
    $purchasedSessions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions" -Cookie $learnerCookie
    $outsiderSessions = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions" -Cookie $otherCookie
    $scheduledAt = (Get-Date).ToUniversalTime().AddDays(2).ToString('o')
    $scheduleBody = @{ scheduled_at = $scheduledAt } | ConvertTo-Json -Compress
    $scheduleKey = [guid]::NewGuid().ToString()
    $scheduleMissingCsrf = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions/$($sessionIds[2])/schedule" -Cookie $teacherCookie -Key ([guid]::NewGuid().ToString()) -Body $scheduleBody
    $scheduled = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions/$($sessionIds[2])/schedule" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $scheduleKey -Body $scheduleBody
    $scheduleReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions/$($sessionIds[2])/schedule" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $scheduleKey -Body $scheduleBody
    $accessBody = @{ link = 'https://meet.example.test/package-qa'; password = 'QA-ROOM-7824' } | ConvertTo-Json -Compress
    $accessKey = [guid]::NewGuid().ToString()
    $configured = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/meeting-package-sales/sold/$saleId/sessions/$($sessionIds[2])/access" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $accessKey -Body $accessBody
    $learnerAccess = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions/$($sessionIds[2])/access" -Cookie $learnerCookie
    $outsiderAccess = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions/$($sessionIds[2])/access" -Cookie $otherCookie
    $cipherState = Invoke-Database "SELECT (access_details_encrypted IS NOT NULL)::text||'|'||(encode(access_details_encrypted,'escape') NOT LIKE '%QA-ROOM-7824%')::text||'|'||(access_details_digest IS NOT NULL)::text FROM learning.meeting_package_sessions WHERE id='$($sessionIds[2])'::uuid;" -Scalar
    $soldSessionsPanel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/sold-packages/$saleId/sessions" -Headers @{ Cookie = $teacherCookie; 'Accept-Language' = 'fr' }
    $purchasedSessionsPanel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/purchased-packages/$saleId/sessions" -Headers @{ Cookie = $learnerCookie; 'Accept-Language' = 'fr' }
    $finishKey = [guid]::NewGuid().ToString()
    $finished = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions/$($sessionIds[2])/finish" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $finishKey -Body '{}'
    $finishReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions/$($sessionIds[2])/finish" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $finishKey -Body '{}'
    $closedAccess = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/me/meeting-package-sales/purchased/$saleId/sessions/$($sessionIds[2])/access" -Cookie $learnerCookie
    $protectedDelete = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/me/meeting-packages/$packageId" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $deleteKey
    Invoke-Database "DELETE FROM learning.meeting_package_sales WHERE id='$saleId'::uuid;" | Out-Null
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/meeting-packages/$packageId" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $deleteKey
    Assert-Status $deleted @(200) 'delete meeting package'
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/me/meeting-packages/$packageId" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $deleteKey
    Assert-Status $deleteReplay @(200) 'replay meeting package deletion'

    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM learning.meeting_packages WHERE creator_id='$teacherId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$teacherId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id'='$teacherId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$learnerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id'='$learnerId')::text;" -Scalar
    $openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
    $assertions = [ordered]@{
        migration_version_88 = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 88
        session_required = $anonymous.Status -eq 401
        empty_workspace_is_authoritative = $initial.Status -eq 200 -and [int]$initial.Payload.data.summary.total -eq 0
        csrf_required = $missingCsrf.Status -eq 403
        package_created = $created.Status -eq 201 -and [int64]$created.Payload.data.package.discounted_price_minor -eq 9000
        create_replay_idempotent = $replayed.Status -eq 200 -and [bool]$replayed.Payload.data.reused -and [string]$replayed.Payload.data.package.public_id -eq $packageId
        public_catalog_and_page_native = $publicCatalog.Status -eq 200 -and @($publicCatalog.Payload.data | Where-Object { [string]$_.public_id -eq $packageId }).Count -eq 1 -and [int]$publicPage.StatusCode -eq 200 -and $publicPage.Content.Contains('Forfaits de rendez-vous') -and $publicPage.Content.Contains('Coaching carrière')
        paid_package_cannot_bypass_checkout = $paidAcquisition.Status -eq 422 -and [string]$paidAcquisition.Payload.error.code -eq 'meeting_package_requires_payment'
        paid_package_cart_is_realtime_and_removable = $addedToCart.Status -eq 201 -and [int]$addedToCart.Payload.data.cart.item_count -eq 1 -and $learnerCart.Status -eq 200 -and @($learnerCart.Payload.data.items | Where-Object { [string]$_.meeting_package.public_id -eq $packageId }).Count -eq 1 -and $removedFromCart.Status -eq 200 -and [int]$removedFromCart.Payload.data.cart.item_count -eq 0
        divergent_replay_rejected = $divergent.Status -eq 409
        owner_isolation = $otherList.Status -eq 200 -and [int]$otherList.Payload.data.summary.total -eq 0 -and $otherUpdate.Status -eq 404
        package_updated = $updated.Status -eq 200 -and [string]$updated.Payload.data.package.title -eq 'Coaching professionnel' -and -not [bool]$updated.Payload.data.package.enabled
        native_page_authenticated = [int]$panel.StatusCode -eq 200 -and $panel.Content.Contains('Forfaits de rendez-vous') -and $panel.Content.Contains('Coaching professionnel') -and -not $panel.Content.Contains('Search this section')
        sold_workspace_filtered = $soldList.Status -eq 200 -and [int]$soldList.Payload.data.summary.total -eq 1 -and @($soldList.Payload.data.items).Count -eq 1 -and [int]$soldList.Payload.data.items[0].finished_sessions -eq 1 -and [int]$soldList.Payload.data.items[0].unscheduled_sessions -eq 2
        purchased_workspace_scoped = $purchasedList.Status -eq 200 -and [int]$purchasedList.Payload.data.summary.total -eq 1 -and [string]$purchasedList.Payload.data.items[0].counterpart.public_id -eq $teacherId -and [int]$purchasedList.Payload.data.summary.total_duration_minutes -eq 240
        sales_outsider_isolated = $outsiderPurchased.Status -eq 200 -and [int]$outsiderPurchased.Payload.data.summary.total -eq 0 -and @($outsiderPurchased.Payload.data.items).Count -eq 0
        sold_and_purchased_pages_native = [int]$soldPanel.StatusCode -eq 200 -and $soldPanel.Content.Contains('Forfaits vendus') -and $soldPanel.Content.Contains('Coaching professionnel') -and [int]$purchasedPanel.StatusCode -eq 200 -and $purchasedPanel.Content.Contains('Forfaits achetés') -and $purchasedPanel.Content.Contains('Coaching professionnel')
        session_workspaces_scoped = $soldSessions.Status -eq 200 -and @($soldSessions.Payload.data.sessions).Count -eq 4 -and [string]$soldSessions.Payload.data.sale.counterpart.public_id -eq $learnerId -and $purchasedSessions.Status -eq 200 -and [string]$purchasedSessions.Payload.data.sale.counterpart.public_id -eq $teacherId -and $outsiderSessions.Status -eq 404
        session_schedule_idempotent = $scheduleMissingCsrf.Status -eq 403 -and $scheduled.Status -eq 200 -and [string]$scheduled.Payload.data.session.scheduled_at -ne '' -and $scheduleReplay.Status -eq 200 -and [bool]$scheduleReplay.Payload.data.reused
        session_access_encrypted_and_scoped = $configured.Status -eq 200 -and [bool]$configured.Payload.data.session.access_configured -and $learnerAccess.Status -eq 200 -and [string]$learnerAccess.Payload.data.password -eq 'QA-ROOM-7824' -and $outsiderAccess.Status -eq 409 -and $cipherState -eq 'true|true|true'
        session_pages_native = [int]$soldSessionsPanel.StatusCode -eq 200 -and $soldSessionsPanel.Content.Contains('Coaching professionnel') -and $soldSessionsPanel.Content.Contains('Planifiez les séances') -and [int]$purchasedSessionsPanel.StatusCode -eq 200 -and $purchasedSessionsPanel.Content.Contains('Coaching professionnel') -and $purchasedSessionsPanel.Content.Contains('Consultez vos séances')
        session_finish_idempotent_and_revokes_access = $finished.Status -eq 200 -and [string]$finished.Payload.data.session.status -eq 'finished' -and $finishReplay.Status -eq 200 -and [bool]$finishReplay.Payload.data.reused -and $closedAccess.Status -eq 409
        sold_package_protected = $protectedDelete.Status -eq 409 -and [string]$protectedDelete.Payload.error.code -eq 'meeting_package_already_sold'
        deletion_replay_idempotent = $deleted.Status -eq 200 -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused
        persistence_audited = $persistence -eq '0|5|5|4|1'
        openapi_seventeen_operations = $null -ne $openapi.paths.'/api/v3/meeting-packages'.get -and $null -ne $openapi.paths.'/api/v3/cart/meeting-packages/{identifier}'.post -and $null -ne $openapi.paths.'/api/v3/meeting-packages/{identifier}/acquire'.post -and $null -ne $openapi.paths.'/api/v3/me/meeting-packages'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-packages'.post -and $null -ne $openapi.paths.'/api/v3/me/meeting-packages/{identifier}'.patch -and $null -ne $openapi.paths.'/api/v3/me/meeting-packages/{identifier}'.delete -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/purchased'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold/{sale}/sessions'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/purchased/{sale}/sessions'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/schedule'.patch -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/access'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/access'.put -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/purchased/{sale}/sessions/{session}/access'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/finish'.post -and $null -ne $openapi.paths.'/api/v3/me/meeting-package-sales/purchased/{sale}/sessions/{session}/finish'.post
        repository_security_tests = $true
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{ schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o'); assertions = $assertions; evidence = [ordered]@{ persistence = $persistence; package_public_id = $packageId }; result = if ($passed) { 'passed' } else { 'failed' } }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database @"
DELETE FROM learning.meeting_package_sales WHERE learner_id='$learnerId'::uuid;
DELETE FROM learning.meeting_packages WHERE creator_id IN ('$teacherId'::uuid,'$otherId'::uuid);
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$teacherId'::uuid,'$otherId'::uuid,'$learnerId'::uuid);
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$teacherId'::uuid,'$otherId'::uuid,'$learnerId'::uuid);
DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ('$teacherId','$otherId','$learnerId');
DELETE FROM identity.accounts WHERE id IN ('$teacherId'::uuid,'$otherId'::uuid,'$learnerId'::uuid);
"@ | Out-Null
}
