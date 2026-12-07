param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-interactions-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $actorId, $hiddenId, $sessionId, $recordId, $hiddenCommentId, $hiddenBlockId, $ownerBlockId = 1..8 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $recordId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}')
    $headers = @{ Accept='application/json'; 'Accept-Language'='fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing=$true; SkipHttpErrorCheck=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Method -ne 'GET') { $request.ContentType='application/json'; $request.Body=$Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status=[int]$response.StatusCode; Payload=$payload; Raw=[string]$response.Content }
}

function Assert-Status($Response,[int]$Expected,[string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,$legacyId,'research-owner-$suffix@example.test','Auteur Recherche QA','qa-research-owner-$suffix','active',true),
('$actorId'::uuid,$($legacyId-1),'research-actor-$suffix@example.test','Lecteur Recherche QA','qa-research-actor-$suffix','active',true),
('$hiddenId'::uuid,$($legacyId-2),'research-hidden-$suffix@example.test','Commentateur masqué QA','qa-research-hidden-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$actorId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$actorId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO research.records(id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,published_at,created_at,updated_at)
VALUES('$recordId'::uuid,'$ownerId'::uuid,'qa-interactions-$suffix','journal_article','fr','published','community_deposit','public',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.record_translations(record_id,locale,title,abstract,description)
VALUES('$recordId'::uuid,'fr','Publication interactions QA $suffix','Résumé public de vérification','Cette publication valide les interactions React et Go.');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reactions" -Key ([guid]::NewGuid().ToString()) -Body '{"type":"like"}'
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reactions" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body '{"type":"like"}'
    $initial = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/research/$recordId" -Cookie $cookie
    Assert-Status $initial 200 'authenticated Research detail'

    $reactionKey = [guid]::NewGuid().ToString()
    $reaction = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reactions" -Cookie $cookie -Csrf $csrf.Raw -Key $reactionKey -Body '{"type":"like"}'
    $reactionReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reactions" -Cookie $cookie -Csrf $csrf.Raw -Key $reactionKey -Body '{"type":"like"}'
    $reactionConflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/reactions" -Cookie $cookie -Csrf $csrf.Raw -Key $reactionKey -Body '{"type":"support"}'

    $bookmarkKey = [guid]::NewGuid().ToString()
    $bookmark = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/bookmark" -Cookie $cookie -Csrf $csrf.Raw -Key $bookmarkKey
    $bookmarkReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/bookmark" -Cookie $cookie -Csrf $csrf.Raw -Key $bookmarkKey

    $commentKey = [guid]::NewGuid().ToString()
    $commentBody = 'Analyse QA corps-secret à ne jamais copier dans les journaux.'
    $commentPayload = @{ body=$commentBody; parent_public_id='' } | ConvertTo-Json -Compress
    $comment = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/comments" -Cookie $cookie -Csrf $csrf.Raw -Key $commentKey -Body $commentPayload
    Assert-Status $comment 201 'create Research comment'
    $commentId = [string]$comment.Payload.data.comment.public_id
    $commentReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/comments" -Cookie $cookie -Csrf $csrf.Raw -Key $commentKey -Body $commentPayload

    $replyPayload = @{ body='Réponse de second niveau'; parent_public_id=$commentId } | ConvertTo-Json -Compress
    $reply = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/comments" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $replyPayload
    Assert-Status $reply 201 'create Research reply'
    $replyId = [string]$reply.Payload.data.comment.public_id
    $thirdLevelPayload = @{ body='Niveau trois interdit'; parent_public_id=$replyId } | ConvertTo-Json -Compress
    $thirdLevel = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/comments" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $thirdLevelPayload
    $commentReaction = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/comments/$commentId/reactions" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"type":"insightful"}'

    Invoke-Database @"
INSERT INTO research.comments(id,record_id,author_id,body,status,created_at,updated_at)
VALUES('$hiddenCommentId'::uuid,'$recordId'::uuid,'$hiddenId'::uuid,'Commentaire masqué par blocage','published',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason)
VALUES('$hiddenBlockId'::uuid,'$actorId'::uuid,'$hiddenId'::uuid,'research runtime proof');
"@ | Out-Null

    $detail = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/research/$recordId" -Cookie $cookie
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/research/$recordId/qa-interactions-$suffix" -Headers @{ Cookie=$cookie; 'Accept-Language'='fr' }
    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM research.reactions WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.reactions WHERE comment_id='$commentId'::uuid)::text||'|'||(SELECT count(*) FROM research.bookmarks WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.comments WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId')::text||'|'||(SELECT count(*) FROM (SELECT changes::text value FROM platform.audit_events WHERE resource_public_id='$recordId' UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id='$recordId') entry WHERE value ILIKE '%corps-secret%')::text;" -Scalar

    Invoke-Database "INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES('$ownerBlockId'::uuid,'$actorId'::uuid,'$ownerId'::uuid,'research owner block proof');" | Out-Null
    $blockedDetail = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/research/$recordId" -Cookie $cookie
    $blockedMutation = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/research/$recordId/bookmark" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString())

    $proof = [ordered]@{
        schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');endpoints=[ordered]@{api=$ApiBaseUrl;web=$WebBaseUrl};fixture=[ordered]@{record=$recordId;root_comment=$commentId;reply=$replyId}
        security=[ordered]@{anonymous=$anonymous.Status;missing_csrf=$missingCsrf.Status;third_level=$thirdLevel.Status;blocked_detail=$blockedDetail.Status;blocked_mutation=$blockedMutation.Status;audit_body_leaks=($persistence.Split('|')[6])}
        viewer=[ordered]@{initial_authenticated=[bool]$initial.Payload.data.viewer.authenticated;initial_owner=[bool]$initial.Payload.data.viewer.owner;reaction=[string]$detail.Payload.data.viewer.reaction;bookmarked=[bool]$detail.Payload.data.viewer.bookmarked;visible_roots=@($detail.Payload.data.comments).Count;visible_replies=@($detail.Payload.data.comments[0].replies).Count;metric_comments=[int]$detail.Payload.data.metrics.comments}
        idempotency=[ordered]@{reaction_status=$reaction.Status;reaction_replay=$reactionReplay.Status;reaction_reused=[bool]$reactionReplay.Payload.data.reused;divergent_status=$reactionConflict.Status;bookmark_replay=$bookmarkReplay.Status;bookmark_reused=[bool]$bookmarkReplay.Payload.data.reused;comment_replay=$commentReplay.Status;comment_reused=[bool]$commentReplay.Payload.data.reused}
        rendering=[ordered]@{status=[int]$page.StatusCode;title=$page.Content.Contains("Publication interactions QA $suffix");discussion=$page.Content.Contains('Discussion');comment=$page.Content.Contains($commentBody)}
        persistence=$persistence
    }
    $valid = $proof.security.anonymous -eq 403 -and $proof.security.missing_csrf -eq 403 -and $proof.security.third_level -eq 422 -and $proof.security.blocked_detail -eq 404 -and $proof.security.blocked_mutation -eq 403 -and $proof.security.audit_body_leaks -eq '0' -and
        $proof.viewer.initial_authenticated -and -not $proof.viewer.initial_owner -and $proof.viewer.reaction -eq 'like' -and $proof.viewer.bookmarked -and $proof.viewer.visible_roots -eq 1 -and $proof.viewer.visible_replies -eq 1 -and $proof.viewer.metric_comments -eq 3 -and
        $proof.idempotency.reaction_status -eq 200 -and $proof.idempotency.reaction_replay -eq 200 -and $proof.idempotency.reaction_reused -and $proof.idempotency.divergent_status -eq 409 -and $proof.idempotency.bookmark_replay -eq 200 -and $proof.idempotency.bookmark_reused -and $proof.idempotency.comment_replay -eq 200 -and $proof.idempotency.comment_reused -and
        $proof.rendering.status -eq 200 -and $proof.rendering.title -and $proof.rendering.discussion -and $proof.rendering.comment -and $proof.persistence -eq '1|1|1|3|5|5|0'
    if (-not $valid) { throw "Research interactions proof incomplete: $($proof|ConvertTo-Json -Depth 10 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$destination;sha256=$checksum;interactions='reaction|bookmark|comment|reply';security='session|csrf|idempotency|block|audit-redaction';persistence=$persistence}|ConvertTo-Json
}
finally {
    try {
        Invoke-Database "BEGIN; DELETE FROM professional.blocks WHERE id=ANY(ARRAY['$hiddenBlockId'::uuid,'$ownerBlockId'::uuid]); DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId'; DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId'; DELETE FROM research.records WHERE id='$recordId'::uuid; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$actorId'::uuid; DELETE FROM identity.accounts WHERE id=ANY(ARRAY['$ownerId'::uuid,'$actorId'::uuid,'$hiddenId'::uuid]); COMMIT;" | Out-Null
    } catch { Write-Warning "Research interactions fixture cleanup failed: $($_.Exception.Message)" }
}
