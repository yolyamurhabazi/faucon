param(
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/authorization-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$backend = Join-Path $root 'apps\backend'
$report = Join-Path $root $ReportPath
$backendUri = [Uri]::new($backend.TrimEnd('\') + '\')
$reportUri = [Uri]::new($report)
$relativeReport = [Uri]::UnescapeDataString($backendUri.MakeRelativeUri($reportUri).ToString())

Push-Location $backend
try {
    & wsl env "LMS_POSTGRES_URL=$DatabaseUrl" /usr/local/go/bin/go run ./cmd/authorization-audit -output $relativeReport | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'The Go authorization audit failed.' }
}
finally {
    Pop-Location
}

$proof = Get-Content $report -Raw | ConvertFrom-Json
if ($proof.operations -ne 427) { throw "Expected 427 operations, got $($proof.operations)." }
if ($proof.missing_permissions.Count -ne 0) { throw 'At least one route permission is missing from PostgreSQL.' }
foreach ($parity in @($proof.permission_definitions, $proof.role_permission_grants, $proof.roles)) {
    if ($parity.source -ne $parity.target -or $parity.mismatches -ne 0) {
        throw 'Laravel/PostgreSQL authorization parity failed.'
    }
}

[ordered]@{
    operations = $proof.operations
    public = $proof.public_operations
    anonymous_challenges = $proof.anonymous_challenge_operations
    protected = $proof.protected_operations
    csrf_protected = $proof.csrf_protected_operations
    administrators = $proof.administrator_operations
    resource_guards = $proof.resource_guarded_operations
    required_permissions = $proof.required_permissions.Count
    missing_permissions = $proof.missing_permissions.Count
    permission_definitions = "$($proof.permission_definitions.source)|$($proof.permission_definitions.target)|$($proof.permission_definitions.mismatches)"
    role_permission_grants = "$($proof.role_permission_grants.source)|$($proof.role_permission_grants.target)|$($proof.role_permission_grants.mismatches)"
    roles = "$($proof.roles.source)|$($proof.roles.target)|$($proof.roles.mismatches)"
} | ConvertTo-Json
