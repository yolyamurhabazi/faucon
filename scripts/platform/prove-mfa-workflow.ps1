param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $accountId.Substring(0, 8)
$email = "mfa-runtime-$suffix@example.test"
$password = 'MfaRuntime!2026'

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [hashtable]$Body = @{}) {
    $headers = @{ Accept = 'application/json'; 'User-Agent' = 'LMS-MFA-Proof/1.0' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -eq 'POST') { $request.ContentType = 'application/json'; $request.Body = ($Body | ConvertTo-Json -Compress) }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content; CacheControl = [string]$response.Headers['Cache-Control']; SetCookie = [string]$response.Headers['Set-Cookie'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

function ConvertFrom-Base32([string]$Value) {
    $alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
    $buffer = 0; $bits = 0
    $output = [Collections.Generic.List[byte]]::new()
    foreach ($character in $Value.TrimEnd('=').ToUpperInvariant().ToCharArray()) {
        $index = $alphabet.IndexOf($character)
        if ($index -lt 0) { throw 'Invalid Base32 secret.' }
        $buffer = ($buffer -shl 5) -bor $index; $bits += 5
        while ($bits -ge 8) {
            $bits -= 8
            $output.Add([byte](($buffer -shr $bits) -band 255))
            if ($bits -eq 0) { $buffer = 0 } else { $buffer = $buffer -band ((1 -shl $bits) - 1) }
        }
    }
    return $output.ToArray()
}

function Get-Totp([string]$Secret, [long]$Step) {
    $counter = [BitConverter]::GetBytes($Step)
    if ([BitConverter]::IsLittleEndian) { [Array]::Reverse($counter) }
    $hmac = [Security.Cryptography.HMACSHA1]::new((ConvertFrom-Base32 $Secret))
    try { $hash = $hmac.ComputeHash($counter) } finally { $hmac.Dispose() }
    $offset = $hash[$hash.Length - 1] -band 15
    $binary = (([int]($hash[$offset] -band 127)) -shl 24) -bor (([int]$hash[($offset + 1)]) -shl 16) -bor (([int]$hash[($offset + 2)]) -shl 8) -bor ([int]$hash[($offset + 3)])
    return ($binary % 1000000).ToString('D6')
}

$session = New-SessionSecret; $csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$phpExecutable = Get-ChildItem 'C:\laragon\bin\php' -Recurse -Filter php.exe | Select-Object -First 1 -ExpandProperty FullName
if (-not $phpExecutable) { throw 'Laragon PHP is required to generate the temporary bcrypt proof hash.' }
$passwordHash = (& $phpExecutable -r "echo password_hash('MfaRuntime!2026', PASSWORD_BCRYPT);").Trim()
if (-not $passwordHash.StartsWith('$2')) { throw 'Unable to generate the temporary bcrypt proof hash.' }
$passwordHashHex = [Convert]::ToHexString([Text.Encoding]::UTF8.GetBytes($passwordHash)).ToLowerInvariant()
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$accountId'::uuid,'$email','MFA Runtime','active',true);
INSERT INTO identity.account_credentials(account_id,password_hash,password_algorithm,auth_version) VALUES('$accountId'::uuid,convert_from(decode('$passwordHashHex','hex'),'UTF8'),'bcrypt',1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $statusBefore = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/mfa" $cookie
    $enroll = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/totp/enroll" $cookie $csrf.Raw @{}
    Assert-Status $enroll @(201) 'begin MFA enrollment'
    $secret = [string]$enroll.Payload.data.secret
    $currentStep = [long][Math]::Floor(([DateTimeOffset]::UtcNow.ToUnixTimeSeconds()) / 30)
    $confirm = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/totp/confirm" $cookie $csrf.Raw @{ code = (Get-Totp $secret $currentStep) }
    Assert-Status $confirm @(200) 'confirm MFA enrollment'
    $recoveryCodes = @($confirm.Payload.data.recovery_codes)
    $statusEnabled = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/mfa" $cookie

    $passwordLogin = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/login" '' '' @{ identifier = $email; password = $password }
    Assert-Status $passwordLogin @(200) 'password stage'
    $challengeId = [string]$passwordLogin.Payload.data.challenge_id
    $badProof = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/login" '' '' @{ challenge_id = $challengeId; code = '000000' }
    $validProof = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/login" '' '' @{ challenge_id = $challengeId; code = (Get-Totp $secret ($currentStep + 1)) }
    Assert-Status $validProof @(200) 'TOTP login'
    $replay = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/login" '' '' @{ challenge_id = $challengeId; code = (Get-Totp $secret ($currentStep + 1)) }

    $recoveryPasswordLogin = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/login" '' '' @{ identifier = $email; password = $password }
    $recoveryChallenge = [string]$recoveryPasswordLogin.Payload.data.challenge_id
    $recoveryProof = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/login" '' '' @{ challenge_id = $recoveryChallenge; recovery_code = [string]$recoveryCodes[0] }
    Assert-Status $recoveryProof @(200) 'recovery login'
    $statusAfterRecovery = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/mfa" $cookie

    $disable = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/mfa/totp/disable" $cookie $csrf.Raw @{ recovery_code = [string]$recoveryCodes[1] }
    Assert-Status $disable @(200) 'disable MFA'
    $statusDisabled = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/mfa" $cookie
    $plainLogin = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/auth/login" '' '' @{ identifier = $email; password = $password }
    Assert-Status $plainLogin @(200) 'plain login after disable'
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/security/sessions" -Headers @{ Cookie = $cookie }
    $firstRecovery = ([string]$recoveryCodes[0]).Replace('-', '')
    $leakProof = Invoke-Database "SELECT (SELECT count(*) FROM identity.mfa_methods WHERE account_id='$accountId'::uuid AND encode(secret_ciphertext,'escape') LIKE '%$secret%')::text||'|'||(SELECT count(*) FROM identity.mfa_recovery_codes code JOIN identity.mfa_methods method ON method.id=code.method_id WHERE method.account_id='$accountId'::uuid AND encode(code.code_hash,'escape') LIKE '%$firstRecovery%')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid AND (changes::text LIKE '%$secret%' OR context::text LIKE '%$secret%' OR changes::text LIKE '%$firstRecovery%' OR context::text LIKE '%$firstRecovery%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid AND action='identity.mfa.enable')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid AND action='identity.mfa.login')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid AND action='identity.mfa.disable')::text;" -Scalar

    [ordered]@{
        status_before = $statusBefore.Status
        enroll_status = $enroll.Status
        enrollment_private = $enroll.CacheControl.Contains('private') -and $enroll.CacheControl.Contains('no-store')
        otpauth_uri = ([string]$enroll.Payload.data.otpauth_uri).StartsWith('otpauth://totp/')
        confirm_status = $confirm.Status
        recovery_codes = $recoveryCodes.Count
        enabled = [bool]$statusEnabled.Payload.data.enabled
        password_stage_requires_mfa = [bool]$passwordLogin.Payload.data.mfa_required
        password_stage_has_no_user = $null -eq $passwordLogin.Payload.data.user
        password_stage_has_no_cookie = [string]::IsNullOrWhiteSpace($passwordLogin.SetCookie)
        bad_proof_status = $badProof.Status
        totp_login_status = $validProof.Status
        totp_login_has_session_cookie = $validProof.SetCookie.Contains('lms_session_v3=')
        challenge_replay_status = $replay.Status
        recovery_login_status = $recoveryProof.Status
        recovery_remaining = [int]$statusAfterRecovery.Payload.data.recovery_codes_remaining
        disable_status = $disable.Status
        disabled = -not [bool]$statusDisabled.Payload.data.enabled
        plain_login_bypasses_no_factor = -not [bool]$plainLogin.Payload.data.mfa_required -and $null -ne $plainLogin.Payload.data.user
        panel_status = [int]$panel.StatusCode
        panel_renders_mfa = $panel.Content.Contains('Double authentification')
        secret_and_audit_proof = $leakProof
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid; DELETE FROM identity.authentication_events WHERE account_id='$accountId'::uuid; DELETE FROM identity.accounts WHERE id='$accountId'::uuid;" | Out-Null
}
