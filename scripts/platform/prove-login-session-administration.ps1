param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/login-session-administration-v3.json'
)

$ErrorActionPreference='Stop'
$root=(Resolve-Path(Join-Path $PSScriptRoot '../..')).Path;$reportFile=Join-Path $root $ReportPath
$actorId,$targetId,$roleId,$actorSessionId,$targetSessionId,$expiredSessionId=([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString())
$revokeKey,$replayConflictKey,$selfKey=([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString()),([guid]::NewGuid().ToString());$legacyId=-[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds();$marker=$targetId.Substring(0,8)

function New-SessionSecret{$bytes=[byte[]]::new(32);$random=[Security.Cryptography.RandomNumberGenerator]::Create();try{$random.GetBytes($bytes)}finally{$random.Dispose()};$raw=[Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_');$sha=[Security.Cryptography.SHA256]::Create();try{$digest=$sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw))}finally{$sha.Dispose()};[pscustomobject]@{Raw=$raw;Hash=([BitConverter]::ToString($digest)-replace'-','').ToLowerInvariant()}}
function Invoke-Database([string]$Sql,[switch]$Scalar){$arguments=@('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q');if($Scalar){$arguments+=@('-A','-t')};$arguments+=@('-c',$Sql);$output=& wsl.exe @arguments;if($LASTEXITCODE-ne 0){throw'PostgreSQL command failed.'};if($Scalar){return($output|Out-String).Trim()};$output}
function Invoke-JsonRequest{param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='');$headers=@{Accept='application/json'};if($Cookie){$headers.Cookie=$Cookie};if($Csrf){$headers['X-CSRF-Token']=$Csrf};if($Key){$headers['Idempotency-Key']=$Key};$request=@{UseBasicParsing=$true;Method=$Method;Uri=$Uri;Headers=$headers};if($Body){$request.ContentType='application/json';$request.Body=$Body};try{$response=Invoke-WebRequest @request;$status=[int]$response.StatusCode;$raw=[string]$response.Content}catch{if(-not$_.Exception.Response){throw};$status=[int]$_.Exception.Response.StatusCode;if($_.ErrorDetails.Message){$raw=[string]$_.ErrorDetails.Message}else{$raw=''}};$payload=if($raw){$raw|ConvertFrom-Json}else{$null};[pscustomobject]@{Status=$status;Payload=$payload;Raw=$raw}}

$actorSession,$actorCsrf,$targetSession,$targetCsrf=$(New-SessionSecret),$(New-SessionSecret),$(New-SessionSecret),$(New-SessionSecret)
$actorCookie="lms_session_v3=$($actorSession.Raw); lms_csrf_v3=$($actorCsrf.Raw)";$targetCookie="lms_session_v3=$($targetSession.Raw); lms_csrf_v3=$($targetCsrf.Raw)"
try{
Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified,access_content) VALUES
('$actorId'::uuid,'session-admin-$($actorId.Substring(0,8))@example.test','Administrateur Sessions QA','active',true,true),
('$targetId'::uuid,'session-target-$marker@example.test','Compte Session $marker','active',true,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1),('$targetId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_session_admin_$marker',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions WHERE code IN('admin_user_login_history','admin_user_login_history_export','admin_user_login_history_end_session');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$actorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,created_at,last_seen_at,expires_at) VALUES
('$actorSessionId'::uuid,'$actorId'::uuid,decode('$($actorSession.Hash)','hex'),decode('$($actorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP-INTERVAL '5 minutes',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$targetSessionId'::uuid,'$targetId'::uuid,decode('$($targetSession.Hash)','hex'),decode('$($targetCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP-INTERVAL '20 minutes',CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP+INTERVAL '1 hour'),
('$expiredSessionId'::uuid,'$targetId'::uuid,decode(repeat('51',32),'hex'),decode(repeat('52',32),'hex'),1,CURRENT_TIMESTAMP-INTERVAL '2 days',CURRENT_TIMESTAMP-INTERVAL '25 hours',CURRENT_TIMESTAMP-INTERVAL '1 day');
"@|Out-Null
    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/login-sessions"
    $active=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/login-sessions?search=$marker&source=native&status=active&page=1" -Cookie $actorCookie
    $allTarget=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/login-sessions?search=$marker&source=native&page=1&per_page=20" -Cookie $actorCookie
    $legacy=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/login-sessions?source=legacy&page=1" -Cookie $actorCookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/login-sessions?search=$marker" -Headers @{Cookie=$actorCookie}
    $export=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/admin/login-sessions/export?search=$marker&source=native" -Headers @{Cookie=$actorCookie}
    $revoked=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/login-sessions/$targetSessionId/revoke" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $revokeKey -Body '{}'
    $replayed=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/login-sessions/$targetSessionId/revoke" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $revokeKey -Body '{}'
    $stale=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/login-sessions/$targetSessionId/revoke" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $replayConflictKey -Body '{}'
    $self=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/login-sessions/$actorSessionId/revoke" -Cookie $actorCookie -Csrf $actorCsrf.Raw -Key $selfKey -Body '{}'
    $targetAfter=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/auth/me" -Cookie $targetCookie
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM archive.user_login_histories)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='identity_session' AND resource_public_id='$targetSessionId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='identity_session' AND aggregate_id='$targetSessionId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='identity_session' AND aggregate_id='$targetSessionId' AND(payload::text ILIKE '%example.test%' OR payload::text ILIKE '%token%'))::text;" -Scalar
    $legacyList=(&curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/login-history"|Out-String).Trim()-split'\|',2
    $legacyEnd=(&curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/login-history/123/end-session"|Out-String).Trim()-split'\|',2
    $migration=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $parts=$journal -split '\|'
    $assertions=[ordered]@{
      migration_97_applied=$migration-ge 97
      nineteen_legacy_rows_are_privacy_reduced=[int]$parts[0] -eq 19 -and (Invoke-Database "SELECT count(*) FROM archive.user_login_histories WHERE octet_length(session_key_hash)=32 AND(ip_hash IS NULL OR octet_length(ip_hash)=32);" -Scalar) -eq '19'
      anonymous_administration_rejected=$anonymous.Status-eq 401
      native_filters_return_only_active_target=$active.Status-eq 200-and@($active.Payload.data).Count-eq 1-and[string]$active.Payload.data[0].public_id-eq$targetSessionId-and[bool]$active.Payload.data[0].can_revoke
      native_history_preserves_expired_sessions=$allTarget.Status -eq 200 -and @($allTarget.Payload.data).Count -eq 2 -and @($allTarget.Payload.data | Where-Object { $_.status -eq 'expired' }).Count -eq 1
      legacy_archive_is_read_only_and_safe=$legacy.Status-eq 200-and[int]$legacy.Payload.meta.pagination.total-eq 19-and-not$legacy.Raw.Contains('session_id')-and-not$legacy.Raw.Contains('ip_hash')
      next_page_uses_existing_design=$page.StatusCode-eq 200-and$page.Content.Contains('Historique des connexions')-and$page.Content.Contains("Compte Session $marker")-and$page.Content.Contains('Sessions Go actives')
      csv_export_is_filtered_and_safe=$export.StatusCode-eq 200-and$export.Headers['Content-Type']-like'text/csv*'-and$export.Content.Contains("Compte Session $marker")-and-not$export.Content.Contains($targetSession.Raw)
      active_session_is_revoked=$revoked.Status-eq 200-and[string]$revoked.Payload.data.session_id-eq$targetSessionId-and[string]$revoked.Payload.data.status-eq'revoked'
      exact_replay_is_idempotent=$replayed.Status-eq 200-and[bool]$replayed.Payload.data.reused
      repeated_new_action_is_rejected=$stale.Status-eq 409-and[string]$stale.Payload.error.code-eq'invalid_transition'
      administrator_self_lockout_is_rejected=$self.Status-eq 409-and[string]$self.Payload.error.code-eq'self_lockout'
      revoked_session_is_immediately_invalid=$targetAfter.Status-eq 401
      audit_and_outbox_are_safe=[int]$parts[1]-eq 1-and[int]$parts[2]-eq 1-and[int]$parts[3]-eq 0
      legacy_routes_redirect_without_get_mutation=[int]$legacyList[0]-eq 308-and[string]$legacyList[1]-eq"$WebBaseUrl/panel/admin/login-sessions"-and[int]$legacyEnd[0]-eq 308-and[string]$legacyEnd[1]-eq"$WebBaseUrl/panel/admin/login-sessions"
    }
    $passed=-not($assertions.Values -contains $false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migration;archived_legacy_rows=[int]$parts[0];target_session=$targetSessionId;audit_events=[int]$parts[1];outbox_events=[int]$parts[2];private_event_copies=[int]$parts[3]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -Path $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions} | ConvertTo-Json -Depth 10
    if(-not $passed){exit 1}
}finally{
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$actorId'::uuid AND resource_type='identity_session';DELETE FROM platform.outbox_events WHERE aggregate_type='identity_session' AND aggregate_id='$targetSessionId';DELETE FROM platform.idempotency_keys WHERE owner_public_id='$actorId'::uuid;DELETE FROM identity.accounts WHERE id IN('$actorId'::uuid,'$targetId'::uuid);DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
