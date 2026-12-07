param(
    [string]$AuditPath = 'storage/app/route-migration-current-audit.json',
    [string]$ReportPath = 'storage/app/hybrid-route-matrix.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$auditFile = Join-Path $root $AuditPath
if (-not (Test-Path -LiteralPath $auditFile -PathType Leaf)) {
    throw "Route audit not found: $auditFile"
}

$audit = Get-Content -Raw -LiteralPath $auditFile | ConvertFrom-Json
$scope = @($audit.native_routes + $audit.fallback_routes | Where-Object { $_.surface -in @('public', 'panel') })

$profiles = @(
    [pscustomobject]@{ key = 'research'; label = 'Recherche scientifique'; priority = 2; risk = 'high'; pattern = '(?i)(^/research|research)' },
    [pscustomobject]@{ key = 'communications'; label = 'Messagerie et notifications'; priority = 1; risk = 'high'; pattern = '(?i)(message|conversation|notification|support)' },
    [pscustomobject]@{ key = 'meetings'; label = 'Réunions et mentorat'; priority = 3; risk = 'high'; pattern = '(?i)(meeting|reservation)' },
    [pscustomobject]@{ key = 'professional'; label = 'Carrière et écosystème'; priority = 2; risk = 'high'; pattern = '(?i)(portfolio|professional|freelance|startup|project|job|network|ecosystem|impact|skill)' },
    [pscustomobject]@{ key = 'store'; label = 'Boutique et produits'; priority = 3; risk = 'high'; pattern = '(?i)(product|store|seller|badge)' },
    [pscustomobject]@{ key = 'commerce'; label = 'Commerce et finance'; priority = 1; risk = 'critical'; pattern = '(?i)(accounting|payment|cart|installment|subscribe|subscription|order|sale|financial|payout|refund|tax|gift|reward)' },
    [pscustomobject]@{ key = 'community'; label = 'Communauté et événements'; priority = 2; risk = 'medium'; pattern = '(?i)(blog|forum|event|noticeboard|comment|review|contact)' },
    [pscustomobject]@{ key = 'identity'; label = 'Identité et sécurité'; priority = 1; risk = 'critical'; pattern = '(?i)(auth\\|usercontroller|login|verification|reset-password|password|google|facebook|github|logout|session|mfa|restriction|account)' },
    [pscustomobject]@{ key = 'organizations'; label = 'Organisations et formateurs'; priority = 3; risk = 'high'; pattern = '(?i)(organization|organmanage|instructor|become-instructor)' },
    [pscustomobject]@{ key = 'learning'; label = 'Apprentissage et cours'; priority = 1; risk = 'high'; pattern = '(?i)(course|webinar|bundle|quiz|assignment|certificate|lesson|chapter|curriculum|favorite|upcoming)' },
    [pscustomobject]@{ key = 'platform'; label = 'Plateforme et contenus généraux'; priority = 4; risk = 'medium'; pattern = '.*' }
)

function Get-Profile([object]$Route) {
    $haystack = "{0} {1}" -f ([string]$Route.uri), ([string]$Route.controller)
    foreach ($profile in $profiles) {
        if ($haystack -match $profile.pattern) { return $profile }
    }
    return $profiles[-1]
}

function Get-TargetRuntime([object]$Route) {
    $uri = [string]$Route.uri
    if ($uri -match '(?i)(^/payments/.+(callback|verify)|^/cron-jobs)') { return 'go_api' }
    return 'next_go'
}

$classified = foreach ($route in $scope) {
    $profile = Get-Profile $route
    [pscustomobject][ordered]@{
        uri = [string]$route.uri
        surface = [string]$route.surface
        controller = [string]$route.controller
        status = [string]$route.status
        next_route = $route.next_route
        domain = $profile.key
        domain_label = $profile.label
        priority = $profile.priority
        risk = $profile.risk
        target_runtime = Get-TargetRuntime $route
        data_authority = 'postgresql_via_go'
    }
}

$domains = foreach ($profile in $profiles) {
    $items = @($classified | Where-Object domain -eq $profile.key)
    if (-not $items.Count) { continue }
    $native = @($items | Where-Object status -eq 'native_next').Count
    $remaining = $items.Count - $native
    [pscustomobject][ordered]@{
        key = $profile.key
        label = $profile.label
        priority = $profile.priority
        risk = $profile.risk
        target_runtime = 'next_go'
        data_authority = 'postgresql_via_go'
        total = $items.Count
        native = $native
        remaining = $remaining
        percent = if ($items.Count) { [math]::Round(100 * $native / $items.Count, 2) } else { 100 }
        status = if ($remaining -eq 0) { 'completed' } elseif ($native -gt 0) { 'in_progress' } else { 'planned' }
    }
}

$domainTotals = @($domains | Measure-Object -Property total -Sum).Sum
$domainNative = @($domains | Measure-Object -Property native -Sum).Sum
$domainRemaining = @($domains | Measure-Object -Property remaining -Sum).Sum
if ($domainTotals -ne $scope.Count) { throw "Domain matrix mismatch: $domainTotals routes classified for $($scope.Count) routes." }

$public = @($classified | Where-Object surface -eq 'public')
$panel = @($classified | Where-Object surface -eq 'panel')
$publicNative = @($public | Where-Object status -eq 'native_next').Count
$panelNative = @($panel | Where-Object status -eq 'native_next').Count
$legacyAPI = @($audit.fallback_routes | Where-Object surface -eq 'api').Count

$milestones = @(
    [pscustomobject][ordered]@{ key = 'inventory'; label = "Inventaire et matrice d’autorité"; status = 'completed'; completed = $scope.Count; total = $scope.Count; percent = 100; evidence = @($AuditPath, $ReportPath) },
    [pscustomobject][ordered]@{ key = 'public'; label = 'Surface publique native'; status = if ($publicNative -eq $public.Count) { 'completed' } else { 'in_progress' }; completed = $publicNative; total = $public.Count; percent = if ($public.Count) { [math]::Round(100 * $publicNative / $public.Count, 2) } else { 100 }; evidence = @('Next.js build', 'Go OpenAPI') },
    [pscustomobject][ordered]@{ key = 'panel'; label = 'Panel utilisateur natif'; status = if ($panelNative -eq $panel.Count) { 'completed' } else { 'in_progress' }; completed = $panelNative; total = $panel.Count; percent = if ($panel.Count) { [math]::Round(100 * $panelNative / $panel.Count, 2) } else { 100 }; evidence = @('Next.js build', 'Go OpenAPI') },
    [pscustomobject][ordered]@{ key = 'legacy_api'; label = "Retrait de l’ancienne API Laravel"; status = if ($legacyAPI -eq 0) { 'completed' } else { 'planned' }; completed = 0; total = $legacyAPI; percent = if ($legacyAPI -eq 0) { 100 } else { 0 }; evidence = @('Audit routeur Laravel') },
    [pscustomobject][ordered]@{ key = 'parity_security'; label = 'Parité, sécurité et bascule'; status = 'in_progress'; completed = 0; total = $domainRemaining; percent = 0; evidence = @('Preuves par domaine requises avant bascule') }
)

$report = [ordered]@{
    schema_version = 1
    generated_at = [DateTime]::UtcNow.ToString('o')
    source_audit = $AuditPath
    measurement = [ordered]@{
        name = 'structural_get_routes'
        note = 'Navigation et lectures GET. Les mutations sont mesurées séparément par OpenAPI et les preuves de workflow.'
        total = $domainTotals
        native = $domainNative
        remaining = $domainRemaining
        percent = if ($domainTotals) { [math]::Round(100 * $domainNative / $domainTotals, 2) } else { 100 }
    }
    authority = [ordered]@{
        invariant = 'one_write_authority_per_domain'
        administration_ui = 'laravel'
        public_and_panel_ui = 'nextjs'
        business_api = 'go'
        primary_database = 'postgresql'
        cache_queues_locks = 'redis'
        media_compute = 'rust'
        mysql_role = 'legacy_read_source_during_transition'
        bidirectional_sync = $false
        dual_writes = $false
    }
    domains = @($domains | Sort-Object priority, @{ Expression = 'remaining'; Descending = $true }, label)
    milestones = $milestones
    remaining_routes = @($classified | Where-Object status -eq 'legacy_fallback' | Sort-Object priority,domain,surface,uri)
}

$destination = Join-Path $root $ReportPath
$parent = Split-Path -Parent $destination
if (-not (Test-Path -LiteralPath $parent)) { New-Item -ItemType Directory -Path $parent | Out-Null }
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding utf8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{
    report = $destination
    sha256 = $checksum
    total = $domainTotals
    native = $domainNative
    remaining = $domainRemaining
    domains = $domains.Count
    milestones = $milestones.Count
} | ConvertTo-Json -Depth 4
