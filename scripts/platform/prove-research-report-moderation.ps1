param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-report-moderation-v3.json'
)

$ErrorActionPreference='Stop'
$root=(Resolve-Path(Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl='postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId,$reporterId,$moderatorId,$roleId,$reporterSessionId,$moderatorSessionId,$recordId,$commentId=1..8|ForEach-Object{[guid]::NewGuid().ToString()}
$suffix=$recordId.Substring(0,8);$legacyId=-[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function New-SessionSecret {
    $bytes=[byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw=[Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_')
    $digest=[Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{Raw=$raw;Hash=[Convert]::ToHexString($digest).ToLowerInvariant()}
}
function Invoke-Database([string]$Sql,[switch]$Scalar) {
    $arguments=@('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','/usr/bin/psql',$databaseUrl,'-v','ON_ERROR_STOP=1','-q')
    if($Scalar){$arguments+=@('-A','-t')}; $arguments+=@('-c',$Sql); $output=& wsl @arguments
    if($LASTEXITCODE -ne 0){throw 'PostgreSQL command failed.'}
    if($Scalar){return ($output|Out-String).Trim()}
    return $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}')
    $headers=@{Accept='application/json';'Accept-Language'='fr'}
    if($Cookie){$headers.Cookie=$Cookie};if($Csrf){$headers['X-CSRF-Token']=$Csrf};if($Key){$headers['Idempotency-Key']=$Key}
    $request=@{UseBasicParsing=$true;SkipHttpErrorCheck=$true;Method=$Method;Uri=$Uri;Headers=$headers}
    if($Method -ne 'GET'){$request.ContentType='application/json';$request.Body=$Body}
    $response=Invoke-WebRequest @request; $payload=if($response.Content){$response.Content|ConvertFrom-Json}else{$null}
    [pscustomobject]@{Status=[int]$response.StatusCode;Payload=$payload;Raw=[string]$response.Content}
}
function Assert-Status($Response,[int]$Expected,[string]$Step){if($Response.Status -ne $Expected){throw "$Step returned $($Response.Status): $($Response.Raw)"}}

$reporterSession=New-SessionSecret;$reporterCsrf=New-SessionSecret;$moderatorSession=New-SessionSecret;$moderatorCsrf=New-SessionSecret
$reporterCookie="lms_session_v3=$($reporterSession.Raw); lms_csrf_v3=$($reporterCsrf.Raw)";$moderatorCookie="lms_session_v3=$($moderatorSession.Raw); lms_csrf_v3=$($moderatorCsrf.Raw)"
try{
Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_research_report_admin_$suffix',true);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $($legacyId-1),'$roleId'::uuid,id,true FROM identity.permissions WHERE code='admin_research_moderation';
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,$($legacyId-10),'report-owner-$suffix@example.test','Auteur Signalement QA','qa-report-runtime-owner-$suffix','active',true),
('$reporterId'::uuid,$($legacyId-11),'report-reader-$suffix@example.test','Lecteur Signalement QA','qa-report-runtime-reader-$suffix','active',true),
('$moderatorId'::uuid,$($legacyId-12),'report-admin-$suffix@example.test','Modérateur Signalement QA','qa-report-runtime-admin-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$reporterId'::uuid,1),('$moderatorId'::uuid,1);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$moderatorId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$reporterSessionId'::uuid,'$reporterId'::uuid,decode('$($reporterSession.Hash)','hex'),decode('$($reporterCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$moderatorSessionId'::uuid,'$moderatorId'::uuid,decode('$($moderatorSession.Hash)','hex'),decode('$($moderatorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO research.records(id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,published_at,created_at,updated_at) VALUES('$recordId'::uuid,'$ownerId'::uuid,'qa-report-runtime-$suffix','journal_article','fr','published','community_deposit','public',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.record_translations(record_id,locale,title,abstract) VALUES('$recordId'::uuid,'fr','Gouvernance scientifique QA $suffix','Résumé public');
INSERT INTO research.comments(id,record_id,author_id,body,status,created_at,updated_at) VALUES('$commentId'::uuid,'$recordId'::uuid,'$ownerId'::uuid,'Commentaire avec lien à contrôler','published',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

$anonymous=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reports" -Key ([guid]::NewGuid().ToString()) -Body '{"reason":"spam","details":"x"}'
$recordKey=[guid]::NewGuid().ToString();$recordBody='{ "reason":"spam", "details":"rapport-secret réservé aux modérateurs" }'
$recordReport=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reports" -Cookie $reporterCookie -Csrf $reporterCsrf.Raw -Key $recordKey -Body $recordBody;Assert-Status $recordReport 201 'record report'
$recordReplay=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reports" -Cookie $reporterCookie -Csrf $reporterCsrf.Raw -Key $recordKey -Body $recordBody
$duplicate=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reports" -Cookie $reporterCookie -Csrf $reporterCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":"privacy","details":"Autre signalement"}'
$commentReport=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/comments/$commentId/reports" -Cookie $reporterCookie -Csrf $reporterCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"reason":"dangerous_link","details":"URL à contrôler"}';Assert-Status $commentReport 201 'comment report';$commentReportId=[string]$commentReport.Payload.data.public_id
$readerAdmin=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/research/reports?status=open&search=$suffix&page=1" -Cookie $reporterCookie
$queue=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/research/reports?status=open&search=$suffix&page=1" -Cookie $moderatorCookie;Assert-Status $queue 200 'admin report queue'
$adminPage=Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/research/reports?status=open&search=$suffix" -Headers @{Cookie=$moderatorCookie;'Accept-Language'='fr'}

$decisionKey=[guid]::NewGuid().ToString();$decisionBody='{ "action":"hide_comment", "note":"note-secret : lien dangereux confirmé" }'
$decision=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/reports/$commentReportId/decide" -Cookie $moderatorCookie -Csrf $moderatorCsrf.Raw -Key $decisionKey -Body $decisionBody
$decisionReplay=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/reports/$commentReportId/decide" -Cookie $moderatorCookie -Csrf $moderatorCsrf.Raw -Key $decisionKey -Body $decisionBody
$secondDecision=Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/reports/$commentReportId/decide" -Cookie $moderatorCookie -Csrf $moderatorCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"action":"dismiss","note":"Décision opposée"}'
$detail=Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/research/$recordId" -Cookie $reporterCookie
$resolved=Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/research/reports?status=resolved&search=$suffix&page=1" -Cookie $moderatorCookie
$persistence=Invoke-Database "SELECT (SELECT count(*) FROM research.reports report LEFT JOIN research.comments comment ON comment.id=report.comment_id WHERE COALESCE(report.record_id,comment.record_id)='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.report_decisions decision JOIN research.reports report ON report.id=decision.report_id LEFT JOIN research.comments comment ON comment.id=report.comment_id WHERE COALESCE(report.record_id,comment.record_id)='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.comments WHERE id='$commentId'::uuid AND status='hidden')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId')::text||'|'||(SELECT count(*) FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id='$recordId' UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id='$recordId') entry WHERE value ILIKE '%rapport-secret%' OR value ILIKE '%note-secret%')::text;" -Scalar
$publicCommentCount = if ($null -eq $detail.Payload.data.comments) { 0 } else { @($detail.Payload.data.comments).Count }

$proof=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');fixture=[ordered]@{record=$recordId;comment=$commentId;report=$commentReportId};security=[ordered]@{anonymous=$anonymous.Status;reader_admin=$readerAdmin.Status;duplicate=$duplicate.Status;second_terminal_decision=$secondDecision.Status;audit_detail_leaks=$persistence.Split('|')[5]};idempotency=[ordered]@{report_replay=$recordReplay.Status;report_reused=[bool]$recordReplay.Payload.data.reused;decision=$decision.Status;decision_replay=$decisionReplay.Status;decision_reused=[bool]$decisionReplay.Payload.data.reused};moderation=[ordered]@{queue=$queue.Status;queue_total=[int]$queue.Payload.meta.pagination.total;highest_risk=[int]$queue.Payload.data[0].risk_score;admin_page=[int]$adminPage.StatusCode;admin_page_content=$adminPage.Content.Contains('Signalements Recherche');resolved=$resolved.Status;resolved_total=[int]$resolved.Payload.meta.pagination.total;public_comment_count=$publicCommentCount};persistence=$persistence}
$valid = $proof.security.anonymous -eq 403 -and $proof.security.reader_admin -eq 403 -and $proof.security.duplicate -eq 409 -and $proof.security.second_terminal_decision -eq 409 -and $proof.security.audit_detail_leaks -eq '0' -and
    $proof.idempotency.report_replay -eq 200 -and $proof.idempotency.report_reused -and $proof.idempotency.decision -eq 200 -and $proof.idempotency.decision_replay -eq 200 -and $proof.idempotency.decision_reused -and
    $proof.moderation.queue -eq 200 -and $proof.moderation.queue_total -eq 2 -and $proof.moderation.highest_risk -eq 120 -and $proof.moderation.admin_page -eq 200 -and $proof.moderation.admin_page_content -and
    $proof.moderation.resolved -eq 200 -and $proof.moderation.resolved_total -eq 1 -and $proof.moderation.public_comment_count -eq 0 -and $proof.persistence -eq '2|1|1|3|3|0'
if (-not $valid) { throw "Research report moderation proof incomplete: $($proof | ConvertTo-Json -Depth 10 -Compress)" }
$destination=Join-Path $root $ReportPath;New-Item -ItemType Directory -Force -Path(Split-Path $destination)|Out-Null;$proof|ConvertTo-Json -Depth 10|Set-Content -LiteralPath $destination -Encoding UTF8;$checksum=(Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant();[ordered]@{report=$destination;sha256=$checksum;workflow='report|queue|moderate|hide';security='csrf|permission|idempotency|redaction';persistence=$persistence}|ConvertTo-Json
}finally{
try { Invoke-Database "BEGIN; SELECT set_config('lms.research_report_qa_cleanup','on',true); DELETE FROM research.report_decisions WHERE report_id IN (SELECT report.id FROM research.reports report LEFT JOIN research.comments comment ON comment.id=report.comment_id WHERE COALESCE(report.record_id,comment.record_id)='$recordId'::uuid); DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId'; DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId'; DELETE FROM research.records WHERE id='$recordId'::uuid; DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY(ARRAY['$reporterId'::uuid,'$moderatorId'::uuid]); DELETE FROM identity.accounts WHERE id=ANY(ARRAY['$ownerId'::uuid,'$reporterId'::uuid,'$moderatorId'::uuid]); DELETE FROM identity.roles WHERE id='$roleId'::uuid; COMMIT;" | Out-Null } catch { Write-Warning "Research report fixture cleanup failed: $($_.Exception.Message)" }
}
