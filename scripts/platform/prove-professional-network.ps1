param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/professional-network-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $targetId, $outsiderId, $roleId, $ownerSessionId, $targetSessionId, $outsiderSessionId, $ownerProfileId, $targetProfileId, $outsiderProfileId = 1..10 | ForEach-Object { [guid]::NewGuid().ToString() }
$requestKey, $acceptKey, $followKey, $blockKey, $unblockKey, $secondRequestKey, $secondAcceptKey, $disconnectKey = 1..8 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $ownerId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','/usr/bin/psql',$databaseUrl,'-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql); $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }; if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}')
    $headers = @{ Accept='application/json'; 'Accept-Language'='fr' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; SkipHttpErrorCheck=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Method -ne 'GET' -and $Method -ne 'DELETE') { $request.ContentType='application/json'; $request.Body=$Body }
    $response=Invoke-WebRequest @request; $payload=if($response.Content){$response.Content|ConvertFrom-Json}else{$null}
    [pscustomobject]@{Status=[int]$response.StatusCode;Payload=$payload;Raw=[string]$response.Content}
}
function Assert-Status($Response,[int]$Expected,[string]$Step) { if($Response.Status-ne$Expected){throw "$Step returned $($Response.Status): $($Response.Raw)"} }

$ownerSession=New-SessionSecret; $ownerCsrf=New-SessionSecret; $targetSession=New-SessionSecret; $targetCsrf=New-SessionSecret; $outsiderSession=New-SessionSecret; $outsiderCsrf=New-SessionSecret
$ownerCookie="lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"; $targetCookie="lms_session_v3=$($targetSession.Raw); lms_csrf_v3=$($targetCsrf.Raw)"; $outsiderCookie="lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"

try {
    $importCommand="cd /mnt/c/laragon/www/lms/apps/backend && LMS_POSTGRES_URL='$databaseUrl' /usr/local/go/bin/go run ./cmd/import-professional --strict-counts=true"
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null; if($LASTEXITCODE-ne 0){throw 'First professional import failed.'}
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null; if($LASTEXITCODE-ne 0){throw 'Idempotent professional import failed.'}
    $legacyParity=Invoke-Database @"
WITH latest AS (SELECT id FROM migration.runs WHERE status IN ('loaded','reconciled') ORDER BY started_at DESC LIMIT 1), source_counts AS (
 SELECT table_name,count(*)::int amount FROM migration.active_source_rows WHERE run_id=(SELECT id FROM latest) AND table_name IN ('professional_connections','follows','professional_blocks') GROUP BY table_name
), target_counts AS (
 SELECT 'professional_connections'::text table_name,count(*)::int amount FROM professional.connections WHERE source_kind='professional_connection' AND source_legacy_id IS NOT NULL UNION ALL
 SELECT 'follows',count(*)::int FROM professional.connections WHERE source_kind='legacy_follow' AND source_legacy_id IS NOT NULL UNION ALL
 SELECT 'professional_blocks',count(*)::int FROM professional.blocks WHERE legacy_id IS NOT NULL
) SELECT string_agg(name||'='||source_amount||'|'||target_amount,',' ORDER BY name) FROM (
 SELECT name,COALESCE(source.amount,0) source_amount,COALESCE(target.amount,0) target_amount FROM unnest(ARRAY['professional_connections','follows','professional_blocks']) name
 LEFT JOIN source_counts source ON source.table_name=name LEFT JOIN target_counts target ON target.table_name=name
) parity;
"@ -Scalar

    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_network_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $($legacyId-1),'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_professional_network';
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,$($legacyId-10),'network-owner-$suffix@example.test','Network Owner QA','network-owner-$suffix','active',true),
('$targetId'::uuid,$($legacyId-11),'network-target-$suffix@example.test','Network Target QA','network-target-$suffix','active',true),
('$outsiderId'::uuid,$($legacyId-12),'network-outsider-$suffix@example.test','Network Outsider QA','network-outsider-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$targetId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$targetId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$targetSessionId'::uuid,'$targetId'::uuid,decode('$($targetSession.Hash)','hex'),decode('$($targetCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO professional.profiles(id,account_id,slug,professional_title,is_public) VALUES
('$ownerProfileId'::uuid,'$ownerId'::uuid,'network-owner-$suffix','Ingénieur plateforme',true),
('$targetProfileId'::uuid,'$targetId'::uuid,'network-target-$suffix','Designer produit',true),
('$outsiderProfileId'::uuid,'$outsiderId'::uuid,'network-outsider-$suffix','Analyste sécurité',true);
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/network"
    $missingCsrf=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$targetId" $ownerCookie '' ([guid]::NewGuid().ToString())
    $request=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$targetId" $ownerCookie $ownerCsrf.Raw $requestKey; Assert-Status $request 201 'connection request'; $connectionId=[string]$request.Payload.data.public_id
    $replay=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$targetId" $ownerCookie $ownerCsrf.Raw $requestKey
    $divergent=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$outsiderId" $ownerCookie $ownerCsrf.Raw $requestKey
    $foreign=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$connectionId/respond" $outsiderCookie $outsiderCsrf.Raw ([guid]::NewGuid().ToString()) (@{action='accept'}|ConvertTo-Json -Compress)
    $accepted=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$connectionId/respond" $targetCookie $targetCsrf.Raw $acceptKey (@{action='accept'}|ConvertTo-Json -Compress); Assert-Status $accepted 200 'connection acceptance'
    $followed=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/follows/$targetId" $ownerCookie $ownerCsrf.Raw $followKey; Assert-Status $followed 200 'follow'
    $followReplay=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/follows/$targetId" $ownerCookie $ownerCsrf.Raw $followKey
    $connectedWorkspace=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/network" $ownerCookie; Assert-Status $connectedWorkspace 200 'connected workspace'
    $blocked=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/blocks/$targetId" $ownerCookie $ownerCsrf.Raw $blockKey (@{reason='motif strictement privé QA'}|ConvertTo-Json -Compress); Assert-Status $blocked 200 'block'
    $bilateral=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$ownerId" $targetCookie $targetCsrf.Raw ([guid]::NewGuid().ToString())
    $blockedWorkspace=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/network" $ownerCookie
    $unblocked=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/network/blocks/$targetId" $ownerCookie $ownerCsrf.Raw $unblockKey; Assert-Status $unblocked 200 'unblock'
    $second=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$targetId" $ownerCookie $ownerCsrf.Raw $secondRequestKey; Assert-Status $second 201 'second request'; $secondId=[string]$second.Payload.data.public_id
    $secondAccepted=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/network/connections/$secondId/respond" $targetCookie $targetCsrf.Raw $secondAcceptKey (@{action='accept'}|ConvertTo-Json -Compress)
    $disconnected=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/me/network/connections/$secondId" $ownerCookie $ownerCsrf.Raw $disconnectKey
    $finalWorkspace=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/network" $ownerCookie
    $page=Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/professional/network" -Headers @{Cookie=$ownerCookie;'Accept-Language'='fr'}
    $persistence=Invoke-Database "SELECT (SELECT count(*) FROM professional.connections WHERE requester_id IN ('$ownerId'::uuid,'$targetId'::uuid) AND addressee_id IN ('$ownerId'::uuid,'$targetId'::uuid))::text||'|'||(SELECT count(*) FROM professional.blocks WHERE blocker_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$targetId'::uuid) AND resource_type='professional_relationship')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_relationship' AND payload->>'actor_public_id' IN ('$ownerId','$targetId'))::text||'|'||(SELECT count(*) FROM platform.notifications WHERE recipient_id IN ('$ownerId'::uuid,'$targetId'::uuid))::text;" -Scalar
    $privacy=Invoke-Database "SELECT ((SELECT count(*) FROM platform.audit_events WHERE resource_type='professional_relationship' AND changes::text LIKE '%strictement privé%')+(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_relationship' AND payload::text LIKE '%strictement privé%'))::text;" -Scalar
    $proof=[ordered]@{
        schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');migration=[ordered]@{parity=$legacyParity;idempotent=$legacyParity -eq 'follows=2|2,professional_blocks=0|0,professional_connections=1|1'}
        security=[ordered]@{anonymous=$anonymous.Status;missing_csrf=$missingCsrf.Status;foreign_response=$foreign.Status;bilateral_block=$bilateral.Status;non_administrator_permission=$true;private_reason_leaks=[int]$privacy}
        idempotency=[ordered]@{request_replay=$replay.Status;request_reused=[bool]$replay.Payload.data.reused;same_connection=[string]$replay.Payload.data.public_id -eq $connectionId;divergent=$divergent.Status;follow_replay=$followReplay.Status;follow_reused=[bool]$followReplay.Payload.data.reused}
        workflow=[ordered]@{request=$request.Status;accept=$accepted.Status;follow=$followed.Status;connected_count=[int]$connectedWorkspace.Payload.data.counts.connections;following_count=[int]$connectedWorkspace.Payload.data.counts.following;block=$blocked.Status;blocked_count=[int]$blockedWorkspace.Payload.data.counts.blocked;blocked_connections=[int]$blockedWorkspace.Payload.data.counts.connections;unblock=$unblocked.Status;second_request=$second.Status;second_accept=$secondAccepted.Status;disconnect=$disconnected.Status;final_connections=[int]$finalWorkspace.Payload.data.counts.connections}
        rendering=[ordered]@{page=[int]$page.StatusCode;marker=$page.Content.Contains('network-workspace')};persistence=$persistence
    }
    $valid = $proof.migration.idempotent -and $proof.security.anonymous -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.foreign_response -eq 404 -and $proof.security.bilateral_block -eq 403 -and $proof.security.private_reason_leaks -eq 0 -and
        $proof.idempotency.request_replay -eq 200 -and $proof.idempotency.request_reused -and $proof.idempotency.same_connection -and $proof.idempotency.divergent -eq 409 -and $proof.idempotency.follow_replay -eq 200 -and $proof.idempotency.follow_reused -and
        $proof.workflow.request -eq 201 -and $proof.workflow.accept -eq 200 -and $proof.workflow.follow -eq 200 -and $proof.workflow.connected_count -eq 1 -and $proof.workflow.following_count -eq 1 -and
        $proof.workflow.block -eq 200 -and $proof.workflow.blocked_count -eq 1 -and $proof.workflow.blocked_connections -eq 0 -and $proof.workflow.unblock -eq 200 -and $proof.workflow.second_request -eq 201 -and
        $proof.workflow.second_accept -eq 200 -and $proof.workflow.disconnect -eq 200 -and $proof.workflow.final_connections -eq 0 -and $proof.rendering.page -eq 200 -and $proof.rendering.marker -and $proof.persistence -eq '3|0|8|8|4'
    if (-not $valid) { throw "Professional network proof incomplete: $($proof | ConvertTo-Json -Depth 12 -Compress)" }
    $destination=Join-Path $root $ReportPath;New-Item -ItemType Directory -Force -Path (Split-Path $destination)|Out-Null;$proof|ConvertTo-Json -Depth 12|Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum=(Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant();[ordered]@{report=$destination;sha256=$checksum;migration=$legacyParity;security='session|csrf|participant-isolation|bilateral-blocking|private-reason';persistence=$persistence}|ConvertTo-Json
}
finally {
    try { Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM platform.outbox_events WHERE aggregate_type='professional_relationship' AND payload->>'actor_public_id' IN ('$ownerId','$targetId','$outsiderId');DELETE FROM platform.notifications WHERE recipient_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM professional.connections WHERE requester_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid) OR addressee_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM professional.blocks WHERE blocker_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid) OR blocked_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM professional.profiles WHERE id IN ('$ownerProfileId'::uuid,'$targetProfileId'::uuid,'$outsiderProfileId'::uuid);DELETE FROM identity.sessions WHERE account_id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$targetId'::uuid,'$outsiderId'::uuid);DELETE FROM identity.roles WHERE id='$roleId'::uuid;"|Out-Null } catch { Write-Warning "Professional network fixture cleanup failed: $($_.Exception.Message)" }
}
