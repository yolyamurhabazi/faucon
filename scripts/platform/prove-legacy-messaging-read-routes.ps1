param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/legacy-messaging-read-routes-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$recipientId = '75476db1-8794-4de5-8a84-230da6fab23f'
$conversationId = '12d1481e-48e0-4253-af5f-da3193b5bb48'
$sessionId = 'd4000000-0000-4000-8000-000000000031'
$originalVerification = $null

function New-Secret {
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

function Invoke-JsonGet([string]$Path, [string]$Cookie = '') {
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri ([Uri]::new([Uri]$WebBaseUrl, $Path)) -Headers $headers
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{
        Status = [int]$response.StatusCode
        Payload = $payload
        CacheControl = [string]$response.Headers['Cache-Control']
    }
}

$session = New-Secret
$csrf = New-Secret
$responses = [ordered]@{}

try {
    $originalVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$accountId'::uuid;" -Scalar
    $recipientUsername = Invoke-Database "SELECT username FROM identity.accounts WHERE id='$recipientId'::uuid;" -Scalar
    if ([string]::IsNullOrWhiteSpace($recipientUsername)) { throw 'The messaging proof recipient is missing.' }
    $recipientSearch = if ($recipientUsername.Length -gt 2) { $recipientUsername.Substring(0, 2) } else { $recipientUsername }

    Invoke-Database @"
DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;
UPDATE identity.accounts SET contact_verified=true WHERE id='$accountId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id='$accountId'::uuid;
"@ | Out-Null

    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $responses.anonymous = Invoke-JsonGet '/panel/professional/messages/data'
    $responses.workspace = Invoke-JsonGet "/panel/professional/messages/data?active=$conversationId&limit=20" $cookie
    $responses.unread = Invoke-JsonGet '/panel/professional/messages/unread-count' $cookie
    $responses.recipients = Invoke-JsonGet "/panel/professional/messages/recipients?search=$([Uri]::EscapeDataString($recipientSearch))&limit=20" $cookie
    $responses.conversation = Invoke-JsonGet "/panel/professional/messages/$conversationId/data?limit=20" $cookie

    $message = @($responses.conversation.Payload.data.messages | Where-Object { -not [string]::IsNullOrWhiteSpace([string]$_.body) } | Select-Object -First 1)
    $searchTerm = if ($message.Count -gt 0) { ([string]$message[0].body -split '\s+' | Where-Object { $_.Length -ge 2 } | Select-Object -First 1) } else { '' }
    if ([string]::IsNullOrWhiteSpace($searchTerm)) { throw 'No searchable fixture message was found.' }
    $searchTerm = $searchTerm.Substring(0, [Math]::Min(40, $searchTerm.Length))
    $responses.search = Invoke-JsonGet "/panel/professional/messages/$conversationId/search?search=$([Uri]::EscapeDataString($searchTerm))&limit=20" $cookie

    $privateResponses = @($responses.workspace, $responses.unread, $responses.recipients, $responses.conversation, $responses.search)
    $assertions = [ordered]@{
        anonymous_is_rejected_by_go_session = $responses.anonymous.Status -eq 401 -and $responses.anonymous.Payload.success -eq $false
        workspace_returns_go_v3_contract = $responses.workspace.Status -eq 200 -and $responses.workspace.Payload.success -and $responses.workspace.Payload.meta.api_version -eq 'v3'
        workspace_preserves_legacy_contract = $responses.workspace.Payload.meta.adapter -eq 'legacy_messaging_v1' -and $responses.workspace.Payload.data.activeConversation.publicId -eq $conversationId -and $null -ne $responses.workspace.Payload.data.unreadTotal
        unread_count_returns_go_v3_contract = $responses.unread.Status -eq 200 -and $responses.unread.Payload.meta.api_version -eq 'v3' -and $null -ne $responses.unread.Payload.data.unread
        recipient_search_returns_go_v3_contract = $responses.recipients.Status -eq 200 -and $responses.recipients.Payload.meta.api_version -eq 'v3'
        recipient_search_preserves_legacy_contract = $responses.recipients.Payload.meta.adapter -eq 'legacy_messaging_v1' -and @($responses.recipients.Payload.data.recipients | Where-Object { $_.publicId -eq $recipientId -and $_.name }).Count -eq 1
        conversation_detail_returns_go_v3_contract = $responses.conversation.Status -eq 200 -and $responses.conversation.Payload.meta.api_version -eq 'v3'
        conversation_detail_preserves_legacy_contract = $responses.conversation.Payload.meta.adapter -eq 'legacy_messaging_v1' -and $responses.conversation.Payload.data.publicId -eq $conversationId -and $null -ne $responses.conversation.Payload.data.updatedAt
        message_search_returns_go_v3_contract = $responses.search.Status -eq 200 -and $responses.search.Payload.meta.api_version -eq 'v3'
        message_search_preserves_legacy_contract = $responses.search.Payload.meta.adapter -eq 'legacy_messaging_v1' -and @($responses.search.Payload.data.messages | Where-Object { $_.publicId -and $_.sentAt }).Count -ge 1
        message_search_returns_a_match = @($responses.search.Payload.data.messages).Count -ge 1
        private_responses_disable_caching = @($privateResponses | Where-Object { $_.CacheControl -notmatch 'no-store' }).Count -eq 0
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        passed = $passed
        authority = [ordered]@{ ui = 'nextjs'; api = 'go'; data = 'postgresql'; laravel = 'retired_for_these_routes' }
        routes = @(
            '/panel/professional/messages/data',
            '/panel/professional/messages/unread-count',
            '/panel/professional/messages/recipients',
            '/panel/professional/messages/{publicId}/data',
            '/panel/professional/messages/{publicId}/search'
        )
        assertions = $assertions
        evidence = [ordered]@{
            statuses = [ordered]@{
                anonymous = $responses.anonymous.Status
                workspace = $responses.workspace.Status
                unread = $responses.unread.Status
                recipients = $responses.recipients.Status
                conversation = $responses.conversation.Status
                search = $responses.search.Status
            }
            conversation_public_id = $conversationId
            search_term = $searchTerm
        }
    }
    $destination = if ([IO.Path]::IsPathRooted($ReportPath)) { $ReportPath } else { Join-Path $root $ReportPath }
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database "DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;" | Out-Null
    if ($null -ne $originalVerification -and $originalVerification -ne '') {
        Invoke-Database "UPDATE identity.accounts SET contact_verified=$originalVerification WHERE id='$accountId'::uuid;" | Out-Null
    }
}
