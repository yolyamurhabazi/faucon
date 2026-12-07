param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/forum-workflow-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"

$accountId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$forumId = [guid]::NewGuid().ToString()
$forumTranslationId = [guid]::NewGuid().ToString()
$restrictedForumId = [guid]::NewGuid().ToString()
$restrictedTranslationId = [guid]::NewGuid().ToString()
$privateTopicId = [guid]::NewGuid().ToString()
$featuredId = [guid]::NewGuid().ToString()
$topicKey = [guid]::NewGuid().ToString()
$postKey = [guid]::NewGuid().ToString()
$token = "preuve$([guid]::NewGuid().ToString('N').Substring(0, 10))"
$forumSlug = "communaute-$token"
$restrictedSlug = "prive-$token"
$topicId = $null
$postId = $null
$seedAttempted = $false

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($bytes) } finally { $generator.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $hasher = [Security.Cryptography.SHA256]::Create()
    try { $digest = $hasher.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $hasher.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $DatabaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}', [int[]]$ExpectedStatus = @(200))
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    if ([int]$response.StatusCode -notin $ExpectedStatus) { throw "Unexpected HTTP $($response.StatusCode) from ${Uri}: $($response.Content)" }
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    $seedAttempted = $true
    Invoke-Database @"
INSERT INTO identity.accounts(id,display_name,username,email,status,contact_verified) VALUES('$accountId'::uuid,'Membre Forum $token','forum-$token','forum-$token@example.test','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$accountId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO community.forums(id,slug,status,display_order) VALUES('$forumId'::uuid,'$forumSlug','active',1),('$restrictedForumId'::uuid,'$restrictedSlug','active',2);
UPDATE community.forums SET legacy_role_id=99999 WHERE id='$restrictedForumId'::uuid;
INSERT INTO community.forum_translations(id,forum_id,locale,title,description) VALUES
('$forumTranslationId'::uuid,'$forumId'::uuid,'fr','Communauté vérifiée $token','Espace public de preuve pour la migration Next et Go.'),
('$restrictedTranslationId'::uuid,'$restrictedForumId'::uuid,'fr','Secret $token','Ce forum restreint ne doit pas apparaître.');
INSERT INTO community.forum_topics(id,creator_id,forum_id,slug,title,description,is_private) VALUES('$privateTopicId'::uuid,'$accountId'::uuid,'$forumId'::uuid,'discussion-privee-$token','Discussion privée $token','Cette discussion privée ne doit pas apparaître.',true);
"@ | Out-Null

    $initialForumCatalog = Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/forums?locale=fr"
    $anonymousMutation = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics" -Key ([guid]::NewGuid().ToString()) -Body (@{ forum_public_id = $forumId; title = "Discussion refusée $token"; description = 'Mutation anonyme.' } | ConvertTo-Json -Compress) -ExpectedStatus @(401,403)
    $csrfRejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body (@{ forum_public_id = $forumId; title = "Discussion sans CSRF $token"; description = 'Mutation sans CSRF.' } | ConvertTo-Json -Compress) -ExpectedStatus @(403)
    $topicBody = @{ forum_public_id = $forumId; title = "Innovation communautaire $token"; description = "Une discussion publique <b>$token</b> qui prouve le rendu sûr." } | ConvertTo-Json -Compress
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics" -Cookie $cookie -Csrf $csrf.Raw -Key $topicKey -Body $topicBody -ExpectedStatus @(201)
    $topicId = [string]$created.Payload.data.topic.public_id
    $topicSlug = [string]$created.Payload.data.topic.slug
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics" -Cookie $cookie -Csrf $csrf.Raw -Key $topicKey -Body $topicBody -ExpectedStatus @(200)
    $conflictBody = @{ forum_public_id = $forumId; title = "Contenu divergent $token"; description = 'Une clé ne doit pas créer deux discussions.' } | ConvertTo-Json -Compress
    $conflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics" -Cookie $cookie -Csrf $csrf.Raw -Key $topicKey -Body $conflictBody -ExpectedStatus @(422)
    Invoke-Database "INSERT INTO community.forum_featured_topics(id,topic_id,display_order) VALUES('$featuredId'::uuid,'$topicId'::uuid,1);" | Out-Null
    $postBody = @{ body = "Réponse vérifiée $token" } | ConvertTo-Json -Compress
    $post = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/$forumSlug/topics/$topicSlug/posts" -Cookie $cookie -Csrf $csrf.Raw -Key $postKey -Body $postBody -ExpectedStatus @(201)
    $postId = [string]$post.Payload.data.post.public_id
    $postReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/$forumSlug/topics/$topicSlug/posts" -Cookie $cookie -Csrf $csrf.Raw -Key $postKey -Body $postBody -ExpectedStatus @(200)
    $topicLike = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics/$topicId/like" -Cookie $cookie -Csrf $csrf.Raw
    $bookmark = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/topics/$topicId/bookmark" -Cookie $cookie -Csrf $csrf.Raw
    $postLike = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/forums/posts/$postId/like" -Cookie $cookie -Csrf $csrf.Raw
    $filtered = Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/forums/$forumSlug/topics?locale=fr&search=$token&sort=popular&per_page=12"
    $detail = Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/forums/$forumSlug/topics/$topicSlug/posts?locale=fr&per_page=20" -Cookie $cookie
    $global = Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/search?q=$token&type=forums&locale=fr"
    $finalForumCatalog = Invoke-JsonRequest -Method GET -Uri "$apiBaseUrl/api/v3/forums?locale=fr"
    $forumHomePage = Invoke-WebRequest -Uri "$WebBaseUrl/forums" -UseBasicParsing -SkipHttpErrorCheck
    $forumPage = Invoke-WebRequest -Uri "$WebBaseUrl/forums/$forumSlug/topics?search=$token&sort=popular" -UseBasicParsing -SkipHttpErrorCheck
    $detailPage = Invoke-WebRequest -Uri "$WebBaseUrl/forums/$forumSlug/topics/$topicSlug/posts" -Headers @{ Cookie = $cookie } -UseBasicParsing -SkipHttpErrorCheck

    Push-Location (Join-Path $root 'apps\backend')
    try {
        & wsl env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/forums ./internal/discovery -count=1
        if ($LASTEXITCODE -ne 0) { throw 'Forum visibility, interaction or discovery integration tests failed.' }
    }
    finally { Pop-Location }

    $visibleForums = @($finalForumCatalog.Payload.data.forums)
    $visibleForum = @($visibleForums | Where-Object { $_.public_id -eq $forumId })
    $restrictedForum = @($visibleForums | Where-Object { $_.public_id -eq $restrictedForumId })
    $filteredTopics = @($filtered.Payload.data)
    $globalItems = @($global.Payload.data.groups | Where-Object { $_.type -eq 'forums' } | ForEach-Object { $_.items })
    $privateNames = @('legacy_id','creator_id','forum_id','email','mobile','deleted_at','idempotency_key')
    $privateLeak = @($privateNames | Where-Object { $_ -in @($detail.Payload.data.topic.PSObject.Properties.Name) })
    $trace = Invoke-Database "SELECT (SELECT count(*) FROM community.forum_topics WHERE id='$topicId'::uuid AND idempotency_key='$topicKey'::uuid)::text||'|'||(SELECT count(*) FROM community.forum_topic_posts WHERE id='$postId'::uuid AND idempotency_key='$postKey'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id IN ('$topicId','$postId'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id IN ('$topicId','$postId'))::text;" -Scalar
    $counts = $trace.Split('|')
    $forumHomeHtml = [string]$forumHomePage.Content
    $forumHtml = [string]$forumPage.Content
    $detailHtml = [string]$detailPage.Content

    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $apiBaseUrl; web = $WebBaseUrl }
        public_catalog = [ordered]@{
            initial_status = $initialForumCatalog.Status
            final_status = $finalForumCatalog.Status
            visible_forum = $visibleForum.Count -eq 1
            restricted_forum_hidden = $restrictedForum.Count -eq 0
            private_topic_hidden = @($filteredTopics | Where-Object { $_.public_id -eq $privateTopicId }).Count -eq 0
            featured_topic_visible = @($finalForumCatalog.Payload.data.featured_topics | Where-Object { $_.public_id -eq $topicId }).Count -eq 1
            filtered_total = [int]$filtered.Payload.meta.pagination.total
        }
        mutations = [ordered]@{
            anonymous_rejected = $anonymousMutation.Status -in @(401,403)
            csrf_rejected = $csrfRejected.Status -eq 403
            create_status = $created.Status
            topic_replay_status = $replayed.Status
            topic_reused = [bool]$replayed.Payload.data.reused
            divergent_replay_rejected = $conflict.Status -eq 422
            post_status = $post.Status
            post_replay_status = $postReplay.Status
            post_reused = [bool]$postReplay.Payload.data.reused
            topic_like_active = [bool]$topicLike.Payload.data.active
            bookmark_active = [bool]$bookmark.Payload.data.active
            post_like_active = [bool]$postLike.Payload.data.active
        }
        detail = [ordered]@{
            status = $detail.Status
            posts = @($detail.Payload.data.posts).Count
            likes = [int]$detail.Payload.data.topic.metrics.likes
            viewer_liked = [bool]$detail.Payload.data.topic.viewer.liked
            viewer_bookmarked = [bool]$detail.Payload.data.topic.viewer.bookmarked
            private_fields_exposed = $privateLeak
        }
        discovery = [ordered]@{
            status = $global.Status
            forum_results = $globalItems.Count
            canonical_path = if ($globalItems.Count) { [string]$globalItems[0].canonical_url } else { '' }
        }
        rendering = [ordered]@{
            home_status = [int]$forumHomePage.StatusCode
            forum_status = [int]$forumPage.StatusCode
            detail_status = [int]$detailPage.StatusCode
            forum_title_present = $forumHomeHtml.Contains("Communauté vérifiée $token")
            topic_title_present = $forumHtml.Contains("Innovation communautaire $token")
            detail_reply_present = $detailHtml.Contains("Réponse vérifiée $token")
            raw_html_not_rendered = -not $detailHtml.Contains("<b>$token</b>")
            empty_image_absent = -not $forumHomeHtml.Contains('<img src=""') -and -not $forumHtml.Contains('<img src=""') -and -not $detailHtml.Contains('<img src=""')
        }
        persistence = [ordered]@{ topics = [int]$counts[0]; posts = [int]$counts[1]; outbox_events = [int]$counts[2]; audit_events = [int]$counts[3] }
        tests = 'passed'
    }

    if (-not $report.public_catalog.visible_forum -or -not $report.public_catalog.restricted_forum_hidden -or -not $report.public_catalog.private_topic_hidden `
        -or -not $report.public_catalog.featured_topic_visible -or $report.public_catalog.filtered_total -ne 1 `
        -or -not $report.mutations.anonymous_rejected -or -not $report.mutations.csrf_rejected -or $report.mutations.create_status -ne 201 `
        -or -not $report.mutations.topic_reused -or -not $report.mutations.divergent_replay_rejected -or -not $report.mutations.post_reused `
        -or -not $report.mutations.topic_like_active -or -not $report.mutations.bookmark_active -or -not $report.mutations.post_like_active `
        -or $report.detail.posts -ne 1 -or -not $report.detail.viewer_liked -or -not $report.detail.viewer_bookmarked -or $privateLeak.Count -ne 0 `
        -or $report.discovery.forum_results -ne 1 -or $report.discovery.canonical_path -ne "/forums/$forumSlug/topics/$topicSlug/posts" `
        -or $report.rendering.home_status -ne 200 -or $report.rendering.forum_status -ne 200 -or $report.rendering.detail_status -ne 200 `
        -or -not $report.rendering.forum_title_present -or -not $report.rendering.topic_title_present -or -not $report.rendering.detail_reply_present `
        -or -not $report.rendering.raw_html_not_rendered -or -not $report.rendering.empty_image_absent `
        -or $report.persistence.topics -ne 1 -or $report.persistence.posts -ne 1 -or $report.persistence.outbox_events -lt 2 -or $report.persistence.audit_events -lt 2) {
        throw "The forum runtime proof is incomplete: $($report | ConvertTo-Json -Depth 10 -Compress)"
    }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; forum = $visibleForum[0].title; topic = $topicId; post = $postId; global_results = $report.discovery.forum_results; rendering = "$($report.rendering.home_status)|$($report.rendering.forum_status)|$($report.rendering.detail_status)"; security = 'session+csrf+visibility+idempotency' } | ConvertTo-Json -Depth 5
}
finally {
    if ($seedAttempted) {
        try {
            $resourceIds = @($topicId, $postId) | Where-Object { $_ }
            if ($resourceIds.Count) {
                $quoted = ($resourceIds | ForEach-Object { "'$_'" }) -join ','
                Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_id IN ($quoted); DELETE FROM platform.audit_events WHERE resource_public_id IN ($quoted);" | Out-Null
            }
            Invoke-Database "DELETE FROM community.forums WHERE id IN ('$forumId'::uuid,'$restrictedForumId'::uuid); DELETE FROM identity.accounts WHERE id='$accountId'::uuid;" | Out-Null
        }
        catch { Write-Warning "Temporary forum proof cleanup failed: $($_.Exception.Message)" }
    }
}
