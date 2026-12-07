param(
    [string]$PHPPath = 'C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe',
    [string]$ReportPath = 'docs/migration-v3/reports/route-migration-inventory.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$manifestPath = Join-Path $root 'apps/web/.next/server/app-paths-manifest.json'
$routesManifestPath = Join-Path $root 'apps/web/.next/routes-manifest.json'
if (-not (Test-Path -LiteralPath $PHPPath -PathType Leaf)) { throw "PHP executable not found: $PHPPath" }
if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) { throw 'Next build manifest is missing. Run npm run build first.' }
if (-not (Test-Path -LiteralPath $routesManifestPath -PathType Leaf)) { throw 'Next routes manifest is missing. Run npm run build first.' }

function Convert-LaravelPattern([string]$Uri) {
    $path = '/' + $Uri.Trim('/')
    if ($path -eq '/') { return '/' }
    return [regex]::Replace($path, '\{[^}/]+\}', '[]')
}

function Convert-NextPattern([string]$Path) {
    $path = $Path
    if ($path -eq '/page') { return '/' }
    if ($path.EndsWith('/page')) { $path = $path.Substring(0, $path.Length - 5) }
    if ($path.EndsWith('/route')) { $path = $path.Substring(0, $path.Length - 6) }
    return [regex]::Replace($path, '\[[^]]+\]', '[]')
}

function Convert-RedirectPattern([string]$Source) {
    $path = [regex]::Replace($Source, ':([A-Za-z0-9_]+)\([^)]*\)', '[]')
    $path = [regex]::Replace($path, ':([A-Za-z0-9_]+)[+*?]?', '[]')
    return $path
}

function Test-HandlerPattern([string]$LaravelPattern, [string]$HandlerPattern) {
    $legacy = @($LaravelPattern.Trim('/') -split '/')
    $handler = @($HandlerPattern.Trim('/') -split '/')
    if ($LaravelPattern -eq '/' -or $HandlerPattern -eq '/') { return $LaravelPattern -eq $HandlerPattern }
    if ($legacy.Count -ne $handler.Count) { return $false }
    for ($index = 0; $index -lt $legacy.Count; $index++) {
        if ($handler[$index] -eq '[]') { continue }
        if ($handler[$index] -ne $legacy[$index]) { return $false }
    }
    return $true
}

Push-Location $root
try {
    $routeJSON = & $PHPPath scripts/platform/export-laravel-routes.php | Out-String
    if ($LASTEXITCODE -ne 0) { throw 'Laravel route inventory failed.' }
}
finally { Pop-Location }
$parsedRoutes = $routeJSON | ConvertFrom-Json
# Windows PowerShell 5.1 writes a top-level JSON array as one pipeline object,
# while PowerShell 7 enumerates it. Normalize explicitly so the inventory is
# identical from `powershell.exe`, `pwsh.exe` and the Codex runtime.
$laravelRoutes = @()
foreach ($parsedRoute in $parsedRoutes) { $laravelRoutes += $parsedRoute }
$manifest = Get-Content -Raw -LiteralPath $manifestPath | ConvertFrom-Json
$routesManifest = Get-Content -Raw -LiteralPath $routesManifestPath | ConvertFrom-Json
$nextPagePaths = @($manifest.psobject.Properties.Name | Where-Object { $_ -eq '/page' -or $_.EndsWith('/page') } | Where-Object { $_ -notmatch '^/_(global-error|not-found)' })
$nextHandlerPaths = @($manifest.psobject.Properties.Name | Where-Object { $_.EndsWith('/route') -and $_ -notmatch '^/api/' })
$nextPagePatterns = @{}
foreach ($path in $nextPagePaths) { $nextPagePatterns[(Convert-NextPattern $path)] = $path }
$nextHandlerPatterns = @($nextHandlerPaths | ForEach-Object { [pscustomobject]@{ pattern = Convert-NextPattern $_; route = $_ } })
$nextRedirectPatterns = @($routesManifest.redirects | Where-Object { -not $_.internal } | ForEach-Object { [pscustomobject]@{ pattern = Convert-RedirectPattern ([string]$_.source); route = "redirect:$($_.source)" } })

$applicationRoutes = @($laravelRoutes | Where-Object { [string]$_.action -like 'App\*' })
$getRoutes = @($applicationRoutes | Where-Object { ([string]$_.method).Split('|') -contains 'GET' })
$uniqueGetRoutes = @($getRoutes | Group-Object uri | ForEach-Object { $_.Group[0] })
$classified = foreach ($route in $uniqueGetRoutes) {
    $uri = [string]$route.uri
    $pattern = Convert-LaravelPattern $uri
    $first = if ($uri -eq '/') { '(root)' } else { ($uri.Trim('/') -split '/')[0] }
    $nextRoute = $null
    if ($nextPagePatterns.ContainsKey($pattern)) {
        $nextRoute = [string]$nextPagePatterns[$pattern]
    }
    if ($null -eq $nextRoute) {
        $redirect = $nextRedirectPatterns | Where-Object pattern -eq $pattern | Select-Object -First 1
        if ($null -ne $redirect) { $nextRoute = [string]$redirect.route }
    }
    if ($null -eq $nextRoute) {
        $handler = $nextHandlerPatterns | Where-Object { Test-HandlerPattern $pattern $_.pattern } | Select-Object -First 1
        if ($null -ne $handler) { $nextRoute = [string]$handler.route }
    }
    $native = $null -ne $nextRoute
    [pscustomobject]@{
        uri = '/' + $uri.Trim('/')
        pattern = $pattern
        surface = if ($first -eq 'admin') { 'admin' } elseif ($first -eq 'panel') { 'panel' } elseif ($first -eq 'api') { 'api' } else { 'public' }
        prefix = $first
        controller = [string]$route.action
        next_route = $nextRoute
        status = if ($native) { 'native_next' } else { 'legacy_fallback' }
    }
}

$nativeRoutes = @($classified | Where-Object status -eq 'native_next')
$fallbackRoutes = @($classified | Where-Object status -eq 'legacy_fallback')
$prefixes = @($fallbackRoutes | Group-Object prefix | Sort-Object Count -Descending | ForEach-Object { [ordered]@{ prefix = $_.Name; routes = $_.Count } })
$surfaces = @($classified | Group-Object surface | Sort-Object Name | ForEach-Object {
    $items = @($_.Group); $native = @($items | Where-Object status -eq 'native_next').Count
    [ordered]@{ surface = $_.Name; total = $items.Count; native_next = $native; legacy_fallback = $items.Count - $native; coverage_percent = if ($items.Count) { [math]::Round(100 * $native / $items.Count, 2) } else { 100 } }
})

$report = [ordered]@{
    schema_version = 2
    generated_at = [DateTime]::UtcNow.ToString('o')
    source = [ordered]@{ laravel_application_operations = $applicationRoutes.Count; laravel_get_operations = $getRoutes.Count; laravel_unique_get_routes = $uniqueGetRoutes.Count; next_pages = $nextPagePaths.Count; next_public_route_handlers = $nextHandlerPaths.Count; next_redirects = $nextRedirectPatterns.Count }
    coverage = [ordered]@{ native_next = $nativeRoutes.Count; legacy_fallback = $fallbackRoutes.Count; percent = if ($classified.Count) { [math]::Round(100 * $nativeRoutes.Count / $classified.Count, 2) } else { 100 } }
    surfaces = $surfaces
    fallback_prefixes = $prefixes
    native_routes = @($nativeRoutes | Sort-Object surface,uri)
    fallback_routes = @($fallbackRoutes | Sort-Object surface,prefix,uri)
    notes = @('This is structural GET-route coverage, not functional parity.', 'Parameterized segment names are normalized before comparison.', 'Public Next route handlers and explicit redirects are included; API BFF handlers are excluded.', 'A dynamic route-handler segment may intentionally cover a fixed legacy suffix such as view or download.', 'POST/PATCH/DELETE operations require the OpenAPI and authorization inventory instead.')
}
$destination = Join-Path $root $ReportPath
$report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{ report = $destination; sha256 = $checksum; laravel_get_routes = $uniqueGetRoutes.Count; next_pages = $nextPagePaths.Count; next_public_route_handlers = $nextHandlerPaths.Count; native = $nativeRoutes.Count; fallback = $fallbackRoutes.Count; coverage_percent = $report.coverage.percent; top_fallback_prefixes = @($prefixes | Select-Object -First 12) } | ConvertTo-Json -Depth 5
