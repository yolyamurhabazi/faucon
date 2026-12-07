param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/legacy-messaging-mutations-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$recipientId = '75476db1-8794-4de5-8a84-230da6fab23f'
$conversationId = '12d1481e-48e0-4253-af5f-da3193b5bb48'
$sessionId = 'd4000000-0000-4000-8000-000000000041'
$idempotencyKey = 'd4000000-0000-4000-8000-000000000042'
$missingCsrfKey = 'd4000000-0000-4000-8000-000000000043'
$originalVerification = $null
$participantState = $null
$conversationUpdatedAt = $null
$createdMessageId = ''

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

function Invoke-JsonRequest {
    param(
        [string]$Method,
        [string]$Path,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = '',
        [hashtable]$Form = @{}
    )
    $client = [Net.Http.HttpClient]::new()
    try {
        $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::new($Method), [Uri]::new([Uri]$WebBaseUrl, $Path))
        $request.Headers.Accept.ParseAdd('application/json')
        if ($Cookie) { $request.Headers.TryAddWithoutValidation('Cookie', $Cookie) | Out-Null }
        if ($Csrf) { $request.Headers.TryAddWithoutValidation('X-CSRF-Token', $Csrf) | Out-Null }
        if ($Key) { $request.Headers.TryAddWithoutValidation('Idempotency-Key', $Key) | Out-Null }
        if ($Form.Count -gt 0) {
            $content = [Net.Http.MultipartFormDataContent]::new()
            foreach ($entry in $Form.GetEnumerator()) {
                $content.Add([Net.Http.StringContent]::new([string]$entry.Value), [string]$entry.Key)
            }
            $request.Content = $content
        }
        elseif ($Method -ne 'GET') {
            $request.Content = [Net.Http.StringContent]::new('', [Text.Encoding]::UTF8, 'application/json')
        }
        $response = $client.SendAsync($request).GetAwaiter().GetResult()
        $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
        [pscustomobject]@{
            Status = [int]$response.StatusCode
            Payload = $payload
            CacheControl = [string]$response.Headers.CacheControl
        }
    }
    finally { $client.Dispose() }
}

function Convert-NullableTimestamp([string]$Value) {
    if ([string]::IsNullOrWhiteSpace($Value) -or $Value -eq 'NULL') { return 'NULL' }
    return "'$($Value.Replace("'", "''"))'::timestamptz"
}

$session = New-Secret
$csrf = New-Secret
$responses = [ordered]@{}

try {
    $originalVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$accountId'::uuid;" -Scalar
    $recipient = Invoke-Database "SELECT username||'|'||legacy_id::text FROM identity.accounts WHERE id='$recipientId'::uuid;" -Scalar
    $recipientParts = $recipient.Split('|')
    if ($recipientParts.Count -ne 2) { throw 'The messaging recipient fixture is invalid.' }
    $recipientUsername, $recipientLegacyId = $recipientParts[0], $recipientParts[1]
    $replyLegacyId = Invoke-Database "SELECT legacy_id::text FROM professional.messages WHERE conversation_id='$conversationId'::uuid AND legacy_id IS NOT NULL AND deleted_at IS NULL ORDER BY created_at LIMIT 1;" -Scalar
    if ([string]::IsNullOrWhiteSpace($replyLegacyId)) { throw 'No legacy reply fixture is available.' }
    $participantState = Invoke-Database "SELECT COALESCE(last_read_at::text,'NULL')||'|'||COALESCE(muted_until::text,'NULL')||'|'||COALESCE(archived_at::text,'NULL') FROM professional.conversation_participants WHERE conversation_id='$conversationId'::uuid AND account_id='$accountId'::uuid;" -Scalar
    $conversationUpdatedAt = Invoke-Database "SELECT updated_at::text FROM professional.conversations WHERE id='$conversationId'::uuid;" -Scalar

    Invoke-Database @"
DELETE FROM platform.outbox_events WHERE event_type='ProfessionalMessageSent' AND payload->>'message_public_id' IN (SELECT id::text FROM professional.messages WHERE idempotency_key='$idempotencyKey'::uuid);
DELETE FROM platform.audit_events WHERE action='professional.message.sent' AND resource_public_id IN (SELECT id::text FROM professional.messages WHERE idempotency_key='$idempotencyKey'::uuid);
DELETE FROM professional.messages WHERE idempotency_key='$idempotencyKey'::uuid;
DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;
UPDATE identity.accounts SET contact_verified=true WHERE id='$accountId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id='$accountId'::uuid;
"@ | Out-Null

    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $responses.missingCsrf = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/$conversationId" -Cookie $cookie -Key $missingCsrfKey -Form @{ body = 'Ce message doit être refusé.' }
    $responses.startUsername = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/start/username/$([Uri]::EscapeDataString($recipientUsername))" -Cookie $cookie -Csrf $csrf.Raw
    $responses.startLegacy = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/start/$recipientLegacyId" -Cookie $cookie -Csrf $csrf.Raw
    $responses.send = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/$conversationId" -Cookie $cookie -Csrf $csrf.Raw -Key $idempotencyKey -Form @{ body = 'Mutation historique vérifiée.'; reply_to_id = $replyLegacyId }
    $responses.replay = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/$conversationId" -Cookie $cookie -Csrf $csrf.Raw -Key $idempotencyKey -Form @{ body = 'Ce texte ne doit pas remplacer le premier.' }
    $createdMessageId = [string]$responses.send.Payload.data.message.publicId
    $responses.preferences = Invoke-JsonRequest -Method PATCH -Path "/panel/professional/messages/$conversationId/preferences" -Cookie $cookie -Csrf $csrf.Raw -Form @{ muted = '1'; archived = '1' }
    $responses.restore = Invoke-JsonRequest -Method PATCH -Path "/panel/professional/messages/$conversationId/preferences" -Cookie $cookie -Csrf $csrf.Raw -Form @{ muted = '0'; archived = '0' }
    $responses.read = Invoke-JsonRequest -Method POST -Path "/panel/professional/messages/$conversationId/read" -Cookie $cookie -Csrf $csrf.Raw
    $responses.readAll = Invoke-JsonRequest -Method POST -Path '/panel/professional/messages/read-all' -Cookie $cookie -Csrf $csrf.Raw

    $trace = Invoke-Database "SELECT (SELECT count(*) FROM professional.messages WHERE idempotency_key='$idempotencyKey'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE event_type='ProfessionalMessageSent' AND payload->>'message_public_id'='$createdMessageId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE action='professional.message.sent' AND resource_public_id='$createdMessageId')::text;" -Scalar
    $traceCounts = $trace.Split('|')
    $privateResponses = @($responses.startUsername, $responses.startLegacy, $responses.send, $responses.replay, $responses.preferences, $responses.restore, $responses.read, $responses.readAll)
    $assertions = [ordered]@{
        missing_csrf_is_rejected = $responses.missingCsrf.Status -eq 403 -and $responses.missingCsrf.Payload.success -eq $false
        start_by_username_reuses_conversation = $responses.startUsername.Status -eq 200 -and $responses.startUsername.Payload.data.conversation_public_id -eq $conversationId
        start_by_legacy_id_reuses_conversation = $responses.startLegacy.Status -eq 200 -and $responses.startLegacy.Payload.data.conversation_public_id -eq $conversationId
        start_preserves_legacy_contract = $responses.startUsername.Payload.data.redirect_url -eq "/panel/professional/messages/$conversationId" -and $responses.startUsername.Payload.meta.adapter -eq 'legacy_messaging_v1'
        multipart_send_is_created = $responses.send.Status -eq 201 -and $responses.send.Payload.data.message.body -eq 'Mutation historique vérifiée.'
        legacy_reply_id_is_resolved = $null -ne $responses.send.Payload.data.message.replyTo -and $responses.send.Payload.data.message.replyTo.publicId
        send_preserves_legacy_contract = $responses.send.Payload.data.message.publicId -and $responses.send.Payload.data.message.sentAt -and $responses.send.Payload.meta.adapter -eq 'legacy_messaging_v1'
        idempotent_replay_reuses_message = $responses.replay.Status -eq 200 -and $responses.replay.Payload.data.message.publicId -eq $createdMessageId
        replay_preserves_original_body = $responses.replay.Payload.data.message.body -eq 'Mutation historique vérifiée.'
        preferences_apply = $responses.preferences.Status -eq 200 -and $responses.preferences.Payload.data.muted -and $responses.preferences.Payload.data.archived
        preferences_restore = $responses.restore.Status -eq 200 -and -not $responses.restore.Payload.data.muted -and -not $responses.restore.Payload.data.archived
        read_and_read_all_succeed = $responses.read.Status -eq 200 -and $responses.readAll.Status -eq 200 -and $responses.read.Payload.data.read -and $responses.readAll.Payload.data.read
        single_database_write = [int]$traceCounts[0] -eq 1
        audit_and_outbox_are_recorded = [int]$traceCounts[1] -eq 1 -and [int]$traceCounts[2] -eq 1
        private_responses_disable_caching = @($privateResponses | Where-Object { $_.CacheControl -notmatch 'no-store' }).Count -eq 0
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        passed = $passed
        authority = [ordered]@{ ui = 'nextjs'; writes = 'go'; data = 'postgresql'; dual_write = $false; laravel = 'retired_for_these_routes' }
        routes = @(
            'POST /panel/professional/messages/read-all',
            'POST /panel/professional/messages/{publicId}/read',
            'PATCH /panel/professional/messages/{publicId}/preferences',
            'POST /panel/professional/messages/{publicId}',
            'POST /panel/professional/messages/start/username/{username}',
            'POST /panel/professional/messages/start/{legacyId}'
        )
        assertions = $assertions
        evidence = [ordered]@{
            statuses = [ordered]@{
                missing_csrf = $responses.missingCsrf.Status
                start_username = $responses.startUsername.Status
                start_legacy = $responses.startLegacy.Status
                send = $responses.send.Status
                replay = $responses.replay.Status
                preferences = $responses.preferences.Status
                restore = $responses.restore.Status
                read = $responses.read.Status
                read_all = $responses.readAll.Status
            }
            message_public_id = $createdMessageId
            database_messages = [int]$traceCounts[0]
            outbox_events = [int]$traceCounts[1]
            audit_events = [int]$traceCounts[2]
        }
    }
    $destination = if ([IO.Path]::IsPathRooted($ReportPath)) { $ReportPath } else { Join-Path $root $ReportPath }
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    if ($createdMessageId) {
        Invoke-Database "DELETE FROM platform.outbox_events WHERE event_type='ProfessionalMessageSent' AND payload->>'message_public_id'='$createdMessageId'; DELETE FROM platform.audit_events WHERE action='professional.message.sent' AND resource_public_id='$createdMessageId'; DELETE FROM professional.messages WHERE id='$createdMessageId'::uuid;" | Out-Null
    }
    Invoke-Database "DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;" | Out-Null
    if ($participantState) {
        $state = $participantState.Split('|')
        Invoke-Database "UPDATE professional.conversation_participants SET last_read_at=$(Convert-NullableTimestamp $state[0]),muted_until=$(Convert-NullableTimestamp $state[1]),archived_at=$(Convert-NullableTimestamp $state[2]) WHERE conversation_id='$conversationId'::uuid AND account_id='$accountId'::uuid;" | Out-Null
    }
    if ($conversationUpdatedAt) { Invoke-Database "UPDATE professional.conversations SET updated_at='$($conversationUpdatedAt.Replace("'", "''"))'::timestamptz WHERE id='$conversationId'::uuid;" | Out-Null }
    if ($null -ne $originalVerification -and $originalVerification -ne '') { Invoke-Database "UPDATE identity.accounts SET contact_verified=$originalVerification WHERE id='$accountId'::uuid;" | Out-Null }
}
