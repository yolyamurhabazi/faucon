param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$teacherId = '75476db1-8794-4de5-8a84-230da6fab23f'
$learnerSessionId = [guid]::NewGuid().ToString()
$teacherSessionId = [guid]::NewGuid().ToString()
$postKey = [guid]::NewGuid().ToString()
$commentKey = [guid]::NewGuid().ToString()
$shareKey = [guid]::NewGuid().ToString()
$postId = $null
$commentId = $null
$learnerVerification = $null
$teacherVerification = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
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
    param(
        [string]$Method,
        [string]$Uri,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = '',
        [string]$Body = '{}'
    )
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

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$teacherSession = New-SessionSecret
$teacherCsrf = New-SessionSecret
$postBody = 'Publication temporaire de preuve du fil social natif.'

try {
    $learnerVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$learnerId'::uuid;" -Scalar
    $teacherVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$teacherId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid,'$teacherSessionId'::uuid);
DELETE FROM professional.blocks WHERE blocker_id='$teacherId'::uuid AND blocked_id='$learnerId'::uuid;
UPDATE identity.accounts SET contact_verified=true WHERE id IN ('$learnerId'::uuid,'$teacherId'::uuid);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$learnerSessionId'::uuid,'$learnerId'::uuid,decode('$($learnerSession.Hash)','hex'),decode('$($learnerCsrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$learnerId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$teacherSessionId'::uuid,'$teacherId'::uuid,decode('$($teacherSession.Hash)','hex'),decode('$($teacherCsrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$teacherId'::uuid;
"@ | Out-Null

    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $teacherCookie = "lms_session_v3=$($teacherSession.Raw); lms_csrf_v3=$($teacherCsrf.Raw)"
    $postBodyJson = @{ body = $postBody; language = 'fr'; visibility = 'public'; comments_enabled = $true } | ConvertTo-Json -Compress

    $anonymousFeed = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/social/feed?tab=latest&limit=2"
    $anonymousMutation = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts" -Key ([guid]::NewGuid().ToString()) -Body $postBodyJson
    $csrfRejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts" -Cookie $learnerCookie -Key ([guid]::NewGuid().ToString()) -Body $postBodyJson
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $postKey -Body $postBodyJson
    $postId = [string]$created.Payload.data.post.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $postKey -Body $postBodyJson
    $conflictBody = @{ body = 'Contenu divergent interdit.'; language = 'fr'; visibility = 'public'; comments_enabled = $true } | ConvertTo-Json -Compress
    $conflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $postKey -Body $conflictBody
    $reaction = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/reactions" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Body '{"type":"celebrate"}'
    $bookmark = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/bookmark" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $comment = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/comments" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $commentKey -Body '{"body":"Commentaire temporaire de preuve."}'
    $commentId = [string]$comment.Payload.data.comment.public_id
    $commentReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/comments" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $commentKey -Body '{"body":"Commentaire temporaire de preuve."}'
    $commentReaction = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/comments/$commentId/reactions" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Body '{"type":"support"}'
    $share = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/shares" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $shareKey -Body '{"type":"copy","destination":"runtime-proof"}'
    $shareReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/shares" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $shareKey -Body '{"type":"copy","destination":"runtime-proof"}'
    $detail = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/social/posts/$postId" -Cookie $learnerCookie
    $authenticatedFeed = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/social/feed?tab=latest&limit=12" -Cookie $learnerCookie
    $events = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/social/events?after=0&limit=100" -Cookie $learnerCookie

    Invoke-Database "INSERT INTO professional.blocks(blocker_id,blocked_id,reason) VALUES('$teacherId'::uuid,'$learnerId'::uuid,'runtime proof') ON CONFLICT(blocker_id,blocked_id) DO UPDATE SET reason=EXCLUDED.reason;" | Out-Null
    $blockedDetail = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/social/posts/$postId" -Cookie $teacherCookie
    $blockedReaction = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/social/posts/$postId/reactions" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Body '{"type":"like"}'
    Invoke-Database "DELETE FROM professional.blocks WHERE blocker_id='$teacherId'::uuid AND blocked_id='$learnerId'::uuid;" | Out-Null

    $homeResponse = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/"
    $detailPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/network/posts/$postId" -Headers @{ Cookie = $learnerCookie }
    $trace = Invoke-Database "SELECT (SELECT count(*) FROM professional.posts WHERE id='$postId'::uuid AND idempotency_key='$postKey'::uuid)::text||'|'||(SELECT count(*) FROM professional.comments WHERE id='$commentId'::uuid AND idempotency_key='$commentKey'::uuid)::text||'|'||(SELECT count(*) FROM professional.post_shares WHERE post_id='$postId'::uuid AND idempotency_key='$shareKey'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id IN ('$postId','$commentId'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id IN ('$postId','$commentId'))::text;" -Scalar
    $counts = $trace.Split('|')
    $feedPost = @($authenticatedFeed.Payload.data.posts | Where-Object { $_.public_id -eq $postId }) | Select-Object -First 1

    [pscustomobject]@{
        anonymous_feed_status = $anonymousFeed.Status
        public_feed_contains_posts = @($anonymousFeed.Payload.data.posts).Count -gt 0
        anonymous_mutation_status = $anonymousMutation.Status
        csrf_rejection_status = $csrfRejected.Status
        create_status = $created.Status
        post_created = $postId -match '^[0-9a-f-]{36}$'
        replay_status = $replayed.Status
        replay_reused = [bool]$replayed.Payload.data.reused
        replay_same_post = $replayed.Payload.data.post.public_id -eq $postId
        divergent_replay_status = $conflict.Status
        reaction_status = $reaction.Status
        reaction_active = [bool]$reaction.Payload.data.active
        bookmark_status = $bookmark.Status
        bookmark_active = [bool]$bookmark.Payload.data.active
        comment_status = $comment.Status
        comment_replay_status = $commentReplay.Status
        comment_replay_reused = [bool]$commentReplay.Payload.data.reused
        comment_reaction_status = $commentReaction.Status
        share_status = $share.Status
        share_replay_status = $shareReplay.Status
        share_replay_same_count = $share.Payload.data.count -eq $shareReplay.Payload.data.count
        detail_status = $detail.Status
        detail_has_comment = @($detail.Payload.data.post.comments | Where-Object { $_.public_id -eq $commentId }).Count -eq 1
        feed_has_viewer_reaction = $feedPost.viewer.reaction -eq 'celebrate'
        feed_has_viewer_bookmark = [bool]$feedPost.viewer.bookmarked
        events_status = $events.Status
        events_include_created_post = @($events.Payload.data | Where-Object { $_.subject_id -eq $postId }).Count -ge 1
        blocked_detail_status = $blockedDetail.Status
        blocked_mutation_status = $blockedReaction.Status
        home_status = [int]$homeResponse.StatusCode
        home_renders_social_feed = $homeResponse.Content.Contains('social-feed') -and $homeResponse.Content.Contains('Pour vous')
        detail_page_status = [int]$detailPage.StatusCode
        detail_page_renders_post = $detailPage.Content.Contains($postBody)
        database_posts = [int]$counts[0]
        database_comments = [int]$counts[1]
        database_shares = [int]$counts[2]
        database_outbox_events = [int]$counts[3]
        database_audit_events = [int]$counts[4]
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database "DELETE FROM professional.blocks WHERE blocker_id='$teacherId'::uuid AND blocked_id='$learnerId'::uuid; DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid,'$teacherSessionId'::uuid);" | Out-Null
    if ($postId) {
        $resourceIds = if ($commentId) { "'$postId','$commentId'" } else { "'$postId'" }
        Invoke-Database "DELETE FROM professional.social_events WHERE subject_id::text IN ($resourceIds); DELETE FROM platform.outbox_events WHERE aggregate_id IN ($resourceIds); DELETE FROM platform.audit_events WHERE resource_public_id IN ($resourceIds); DELETE FROM professional.posts WHERE id='$postId'::uuid;" | Out-Null
    }
    if ($learnerVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$learnerVerification WHERE id='$learnerId'::uuid;" | Out-Null }
    if ($teacherVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$teacherVerification WHERE id='$teacherId'::uuid;" | Out-Null }
}
