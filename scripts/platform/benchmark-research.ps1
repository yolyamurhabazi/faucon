param(
    [Parameter(Mandatory = $true)]
    [string]$ApiBaseUrl,
    [Parameter(Mandatory = $true)]
    [string]$PublicId,
    [ValidateRange(10, 1000)]
    [int]$Requests = 50,
    [ValidateRange(0, 100)]
    [int]$Warmup = 5
)

$ErrorActionPreference = 'Stop'
$apiRoot = $ApiBaseUrl.TrimEnd('/')
$targets = [ordered]@{
    catalog = "$apiRoot/api/v3/research?locale=fr&per_page=12"
    detail = "$apiRoot/api/v3/research/${PublicId}?locale=fr"
}

function Get-Percentile {
    param([double[]]$Values, [double]$Percentile)
    $ordered = @($Values | Sort-Object)
    $index = [Math]::Max(0, [Math]::Ceiling($Percentile * $ordered.Count) - 1)
    return [Math]::Round($ordered[$index], 2)
}

$results = foreach ($target in $targets.GetEnumerator()) {
    for ($index = 0; $index -lt $Warmup; $index++) {
        Invoke-RestMethod -Uri $target.Value -Headers @{ Accept = 'application/json' } | Out-Null
    }

    $samples = [System.Collections.Generic.List[double]]::new()
    for ($index = 0; $index -lt $Requests; $index++) {
        $stopwatch = [System.Diagnostics.Stopwatch]::StartNew()
        $response = Invoke-RestMethod -Uri $target.Value -Headers @{ Accept = 'application/json' }
        $stopwatch.Stop()
        if (-not $response.success) {
            throw "Research $($target.Key) request $index failed."
        }
        $samples.Add($stopwatch.Elapsed.TotalMilliseconds)
    }

    [pscustomobject]@{
        Target = $target.Key
        Requests = $Requests
        P50Ms = Get-Percentile -Values $samples.ToArray() -Percentile 0.50
        P95Ms = Get-Percentile -Values $samples.ToArray() -Percentile 0.95
        MaximumMs = [Math]::Round(($samples | Measure-Object -Maximum).Maximum, 2)
        Failures = 0
    }
}

$results
