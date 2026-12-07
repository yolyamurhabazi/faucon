param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$adminId, $learnerId, $teacherId, $courseId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$adminSessionId = [guid]::NewGuid().ToString()
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$couponId = $null
$couponCode = "ADMIN_$suffix"

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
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
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$adminId'::uuid,'discount-admin-$suffix@example.test','Administrateur promotions QA','active',true),
('$learnerId'::uuid,'discount-learner-$suffix@example.test','Apprenant promotions QA','active',true),
('$teacherId'::uuid,'discount-teacher-$suffix@example.test','Formateur promotions QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$learnerId'::uuid,1),('$teacherId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at)
VALUES('$courseId'::uuid,$legacyId,'$teacherId'::uuid,'$teacherId'::uuid,'qa-discount-admin-$suffix','course','active',75,15000,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary)
VALUES($legacyId,'$courseId'::uuid,'fr','Cours promotion administrée','Contrôle runtime des promotions.');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/discount-codes?page=1"
    $startsAt = [DateTime]::UtcNow.AddMinutes(-1).ToString('o')
    $expiresAt = [DateTime]::UtcNow.AddDays(7).ToString('o')
    $createBody = @{
        title = 'Promotion privée runtime'; code = $couponCode; status = 'active'; discount_type = 'percentage'; source = 'course'; user_scope = 'special_users'; currency = 'USD'
        percent = 15; amount_minor = $null; max_amount_minor = 4000; minimum_order_minor = 5000; usage_limit = 3; first_purchase_only = $true; private = $true
        course_ids = @($courseId); account_ids = @($learnerId); starts_at = $startsAt; expires_at = $expiresAt
    } | ConvertTo-Json -Compress
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/discount-codes" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $createKey -Body $createBody
    Assert-Status $created @(201) 'discount create'
    $couponId = [string]$created.Payload.data.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/discount-codes" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $createKey -Body $createBody
    Assert-Status $replayed @(201) 'discount create replay'
    $duplicate = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/discount-codes" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $createBody

    $activeList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/discount-codes?status=active&search=$couponCode&page=1" -Cookie $adminCookie
    Assert-Status $activeList @(200) 'active discount list'
    $updateData = $createBody | ConvertFrom-Json
    $updateData.status = 'inactive'
    $updateData.percent = 25
    $updateBody = $updateData | ConvertTo-Json -Compress
    $updated = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/admin/discount-codes/$couponId" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updateBody
    Assert-Status $updated @(200) 'discount update'
    $inactiveList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/discount-codes?status=inactive&search=$couponCode&page=1" -Cookie $adminCookie
    Assert-Status $inactiveList @(200) 'inactive discount list'
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/discount-codes?search=$couponCode" -Headers @{ Cookie = $adminCookie }
    $privacy = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE changes::text LIKE '%$couponCode%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%$couponCode%' OR metadata::text LIKE '%$couponCode%')::text;" -Scalar
    $relations = Invoke-Database "SELECT (SELECT count(*) FROM commerce.discount_code_courses WHERE discount_code_id='$couponId'::uuid)::text||'|'||(SELECT count(*) FROM commerce.discount_code_accounts WHERE discount_code_id='$couponId'::uuid)::text;" -Scalar

    [ordered]@{
        anonymous_status = $anonymous.Status
        create_status = $created.Status
        replay_returns_same_code = [string]$replayed.Payload.data.public_id -eq $couponId
        duplicate_status = $duplicate.Status
        created_private = [bool]$created.Payload.data.private
        created_scope = [string]$created.Payload.data.user_scope
        relation_counts = $relations
        active_list_exact = @($activeList.Payload.data).Count -eq 1 -and [string]$activeList.Payload.data[0].public_id -eq $couponId
        update_status = $updated.Status
        updated_state = "$($updated.Payload.data.status)|$($updated.Payload.data.percent)"
        inactive_list_exact = @($inactiveList.Payload.data).Count -eq 1 -and [string]$inactiveList.Payload.data[0].status -eq 'inactive'
        private_code_not_logged = $privacy -eq '0|0'
        page_status = [int]$page.StatusCode
        page_renders_workspace = $page.Content.Contains('Codes promotionnels') -and $page.Content.Contains('discount-admin') -and $page.Content.Contains($couponCode)
    } | ConvertTo-Json -Depth 5
}
finally {
    $couponCleanup = if ($couponId) { "DELETE FROM commerce.discount_codes WHERE id='$couponId'::uuid;" } else { '' }
    Invoke-Database @"
BEGIN;
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_id='$couponId';
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
$couponCleanup
DELETE FROM learning.course_translations WHERE course_id='$courseId'::uuid;
DELETE FROM learning.courses WHERE id='$courseId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$learnerId'::uuid,'$teacherId'::uuid);
COMMIT;
"@ | Out-Null
}
