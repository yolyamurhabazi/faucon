param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$LinuxApiBaseUrl = '',
    [string]$ReportPath = 'docs/migration-v3/reports/credential-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$mysql = 'C:\laragon\bin\mysql\mysql-8.4.3-winx64\bin\mysql.exe'
$php = 'C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe'

if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

$publicId = (& $mysql -uroot lms -N -e @'
SELECT evidence.public_id
FROM skill_evidences evidence
JOIN professional_profiles profile ON profile.user_id=evidence.user_id AND profile.is_public=1
JOIN user_skills user_skill ON user_skill.user_id=evidence.user_id AND user_skill.skill_id=evidence.skill_id AND user_skill.is_visible=1
WHERE evidence.verified_at IS NOT NULL
ORDER BY evidence.id
LIMIT 1;
'@ | Out-String).Trim()
$unverifiedId = (& $mysql -uroot lms -N -e "SELECT public_id FROM skill_evidences WHERE verified_at IS NULL ORDER BY id LIMIT 1;" | Out-String).Trim()
if ($publicId -notmatch '^[0-9a-f-]{36}$') { throw 'No public verified legacy credential is available.' }

$env:LMS_PROOF_CREDENTIAL_ID = $publicId
$phpCode = @'
require "vendor/autoload.php";
$app=require "bootstrap/app.php";
$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap();
$e=App\Models\SkillEvidence::where("public_id",getenv("LMS_PROOF_CREDENTIAL_ID"))->firstOrFail();
echo json_encode($app->make(App\Services\Impact\EvidencePassportService::class)->credential($e), JSON_UNESCAPED_SLASHES);
'@
$legacyRaw = (& $php -r $phpCode | Out-String).Trim()
$legacy = $legacyRaw | ConvertFrom-Json

function Request-Raw([string]$Url) {
    return Invoke-WebRequest -UseBasicParsing -TimeoutSec 15 $Url
}

$windows = Request-Raw "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/credentials/$publicId"
$linux = Request-Raw "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/credentials/$publicId"
$page = Request-Raw "$($WebBaseUrl.TrimEnd('/'))/credentials/$publicId"
$windowsEnvelope = $windows.Content | ConvertFrom-Json
$linuxEnvelope = $linux.Content | ConvertFrom-Json

$invalid = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/credentials/not-a-uuid"
$unverified = if ($unverifiedId -match '^[0-9a-f-]{36}$') {
    Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/credentials/$unverifiedId"
} else { $null }

$windowsData = $windowsEnvelope.data
$linuxData = $linuxEnvelope.data
$assertions = [ordered]@{
    windows_api_public = $windows.StatusCode -eq 200 -and $windowsEnvelope.success -eq $true
    linux_api_public = $linux.StatusCode -eq 200 -and $linuxEnvelope.success -eq $true
    runtime_contract_equal = ($windowsData | ConvertTo-Json -Depth 8 -Compress) -ceq ($linuxData | ConvertTo-Json -Depth 8 -Compress)
    legacy_digest_preserved = $windowsData.integrity.digest -ceq $legacy.integrity.digest
    legacy_canonical_fields_preserved = $windowsData.id -ceq $legacy.id -and $windowsData.holder -ceq $legacy.holder -and $windowsData.skill -ceq $legacy.skill -and $windowsData.type -ceq $legacy.type -and [int]$windowsData.level -eq [int]$legacy.level -and [int]$windowsData.score -eq [int]$legacy.score -and $windowsData.verified_at -ceq $legacy.verified_at
    next_page_native = $page.StatusCode -eq 200 -and $page.Content.Contains('Preuve professionnelle authentique') -and $page.Content.Contains('Intégrité cryptographique') -and $page.Content.Contains($legacy.integrity.digest)
    invalid_identifier_hidden = $invalid.StatusCode -eq 404
    unverified_credential_hidden = $null -eq $unverified -or $unverified.StatusCode -eq 404
    private_fields_absent = -not $windows.Content.Contains('"email"') -and -not $windows.Content.Contains('"phone"') -and -not $windows.Content.Contains('"metadata"') -and -not $windows.Content.Contains('legacy_id')
    verification_url_native = $windowsData.verification_url -ceq "$($WebBaseUrl.TrimEnd('/'))/credentials/$publicId"
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    public_id = $publicId
    windows_api = $WindowsApiBaseUrl
    linux_api = $LinuxApiBaseUrl
    web = $WebBaseUrl
    digest = $windowsData.integrity.digest
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 8
if (-not $passed) { exit 1 }
