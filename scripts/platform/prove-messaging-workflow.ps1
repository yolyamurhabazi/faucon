param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$teacherId = '75476db1-8794-4de5-8a84-230da6fab23f'
$conversationId = '12d1481e-48e0-4253-af5f-da3193b5bb48'
$learnerSessionId = 'd4000000-0000-4000-8000-000000000011'
$teacherSessionId = 'd4000000-0000-4000-8000-000000000012'
$learnerKey = 'd4000000-0000-4000-8000-000000000021'
$teacherKey = 'd4000000-0000-4000-8000-000000000022'
$learnerVerification = $null
$teacherVerification = $null
$learnerParticipantState = $null
$teacherParticipantState = $null
$conversationUpdatedAt = $null
$createdMessageIds = @()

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

function Convert-NullableTimestamp([string]$Value) {
    if ([string]::IsNullOrWhiteSpace($Value) -or $Value -eq 'NULL') { return 'NULL' }
    return "'$($Value.Replace("'", "''"))'::timestamptz"
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret
$teacherSession = New-SessionSecret
$teacherCsrf = New-SessionSecret

try {
    $learnerVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$learnerId'::uuid;" -Scalar
    $teacherVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$teacherId'::uuid;" -Scalar
    $learnerParticipantState = Invoke-Database "SELECT COALESCE(last_read_at::text,'NULL')||'|'||COALESCE(muted_until::text,'NULL')||'|'||COALESCE(archived_at::text,'NULL') FROM professional.conversation_participants WHERE conversation_id='$conversationId'::uuid AND account_id='$learnerId'::uuid;" -Scalar
    $teacherParticipantState = Invoke-Database "SELECT COALESCE(last_read_at::text,'NULL')||'|'||COALESCE(muted_until::text,'NULL')||'|'||COALESCE(archived_at::text,'NULL') FROM professional.conversation_participants WHERE conversation_id='$conversationId'::uuid AND account_id='$teacherId'::uuid;" -Scalar
    $conversationUpdatedAt = Invoke-Database "SELECT updated_at::text FROM professional.conversations WHERE id='$conversationId'::uuid;" -Scalar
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
    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/conversations"
    $workspace = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/conversations?active=$conversationId" -Cookie $learnerCookie
    $recipientSearch = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/conversations/recipients?search=te" -Cookie $learnerCookie
    $start = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/messaging/contacts/$teacherId/conversation" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $send = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/messages" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $learnerKey -Body '{"body":"Message runtime natif vérifié."}'
    $replay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/messages" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key $learnerKey -Body '{"body":"Ce texte ne doit jamais remplacer le message initial."}'
    $learnerMessageId = [string]$send.Payload.data.message.public_id
    if ($learnerMessageId) { $createdMessageIds += $learnerMessageId }
    $replyBody = @{ body = 'Réponse runtime native vérifiée.'; reply_to_public_id = $learnerMessageId } | ConvertTo-Json -Compress
    $reply = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/messages" -Cookie $teacherCookie -Csrf $teacherCsrf.Raw -Key $teacherKey -Body $replyBody
    $teacherMessageId = [string]$reply.Payload.data.message.public_id
    if ($teacherMessageId) { $createdMessageIds += $teacherMessageId }
    $unread = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/conversations/unread-count" -Cookie $learnerCookie
    $search = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/search?search=runtime" -Cookie $teacherCookie
    $read = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/read" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw
    $mute = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/preferences" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Body '{"muted":true,"archived":true}'
    $restore = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/preferences" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Body '{"muted":false,"archived":false}'
    Invoke-Database "INSERT INTO professional.blocks(blocker_id,blocked_id,reason) VALUES('$teacherId'::uuid,'$learnerId'::uuid,'runtime proof') ON CONFLICT(blocker_id,blocked_id) DO UPDATE SET reason=EXCLUDED.reason;" | Out-Null
    $blocked = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/conversations/$conversationId/messages" -Cookie $learnerCookie -Csrf $learnerCsrf.Raw -Key 'd4000000-0000-4000-8000-000000000023' -Body '{"body":"Ce message doit être bloqué."}'
    Invoke-Database "DELETE FROM professional.blocks WHERE blocker_id='$teacherId'::uuid AND blocked_id='$learnerId'::uuid;" | Out-Null
    $basePage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/professional/messages" -Headers @{ Cookie = $learnerCookie }
    $detailPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/professional/messages/$conversationId" -Headers @{ Cookie = $learnerCookie }
    $trace = Invoke-Database "SELECT (SELECT count(*) FROM professional.messages WHERE idempotency_key IN ('$learnerKey'::uuid,'$teacherKey'::uuid))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE event_type='ProfessionalMessageSent' AND payload->>'message_public_id' IN ('$learnerMessageId','$teacherMessageId'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE action='professional.message.sent' AND resource_public_id IN ('$learnerMessageId','$teacherMessageId'))::text;" -Scalar
    $counts = $trace.Split('|')
    [pscustomobject]@{
        anonymous_status = $anonymous.Status
        workspace_status = $workspace.Status
        imported_conversation_loaded = $workspace.Payload.data.active_conversation.public_id -eq $conversationId
        imported_messages_loaded = @($workspace.Payload.data.active_conversation.messages).Count -ge 7
        recipient_search_status = $recipientSearch.Status
        recipient_found = @($recipientSearch.Payload.data.recipients).Count -ge 1
        existing_conversation_reused = $start.Payload.data.public_id -eq $conversationId
        send_status = $send.Status
        idempotent_replay_status = $replay.Status
        idempotent_replay_same_message = $replay.Payload.data.message.public_id -eq $learnerMessageId
        replay_preserved_original_body = $replay.Payload.data.message.body -eq 'Message runtime natif vérifié.'
        reply_status = $reply.Status
        reply_linked = $reply.Payload.data.message.reply_to.public_id -eq $learnerMessageId
        unread_count_status = $unread.Status
        learner_has_unread_reply = [int]$unread.Payload.data.unread -ge 1
        search_status = $search.Status
        search_found_runtime_messages = @($search.Payload.data.messages).Count -ge 2
        read_status = $read.Status
        mute_archive_status = $mute.Status
        mute_archive_applied = $mute.Payload.data.muted -and $mute.Payload.data.archived
        restore_status = $restore.Status
        restored = -not $restore.Payload.data.muted -and -not $restore.Payload.data.archived
        bilateral_block_status = $blocked.Status
        base_page_status = [int]$basePage.StatusCode
        detail_page_status = [int]$detailPage.StatusCode
        pages_render_native_workspace = $basePage.Content.Contains('Messages') -and $detailPage.Content.Contains('messaging-workspace')
        database_messages = [int]$counts[0]
        database_outbox_events = [int]$counts[1]
        database_audit_events = [int]$counts[2]
    } | ConvertTo-Json -Depth 8
}
finally {
    if ($createdMessageIds.Count -gt 0) {
        $quoted = ($createdMessageIds | ForEach-Object { "'$($_.Replace("'", "''"))'" }) -join ','
        Invoke-Database "DELETE FROM platform.outbox_events WHERE event_type='ProfessionalMessageSent' AND payload->>'message_public_id' IN ($quoted); DELETE FROM platform.audit_events WHERE action='professional.message.sent' AND resource_public_id IN ($quoted); DELETE FROM professional.messages WHERE id::text IN ($quoted);" | Out-Null
    }
    Invoke-Database "DELETE FROM professional.blocks WHERE blocker_id='$teacherId'::uuid AND blocked_id='$learnerId'::uuid; DELETE FROM identity.sessions WHERE id IN ('$learnerSessionId'::uuid,'$teacherSessionId'::uuid);" | Out-Null
    if ($learnerParticipantState) {
        $state = $learnerParticipantState.Split('|')
        Invoke-Database "UPDATE professional.conversation_participants SET last_read_at=$(Convert-NullableTimestamp $state[0]),muted_until=$(Convert-NullableTimestamp $state[1]),archived_at=$(Convert-NullableTimestamp $state[2]) WHERE conversation_id='$conversationId'::uuid AND account_id='$learnerId'::uuid;" | Out-Null
    }
    if ($teacherParticipantState) {
        $state = $teacherParticipantState.Split('|')
        Invoke-Database "UPDATE professional.conversation_participants SET last_read_at=$(Convert-NullableTimestamp $state[0]),muted_until=$(Convert-NullableTimestamp $state[1]),archived_at=$(Convert-NullableTimestamp $state[2]) WHERE conversation_id='$conversationId'::uuid AND account_id='$teacherId'::uuid;" | Out-Null
    }
    if ($conversationUpdatedAt) { Invoke-Database "UPDATE professional.conversations SET updated_at='$($conversationUpdatedAt.Replace("'", "''"))'::timestamptz WHERE id='$conversationId'::uuid;" | Out-Null }
    if ($learnerVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$learnerVerification WHERE id='$learnerId'::uuid;" | Out-Null }
    if ($teacherVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$teacherVerification WHERE id='$teacherId'::uuid;" | Out-Null }
}
