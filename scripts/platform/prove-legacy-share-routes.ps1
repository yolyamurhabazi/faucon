param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/legacy-share-routes-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$base = [Uri]$WebBaseUrl
$loopbackHosts = @('127.0.0.1', 'localhost', '::1')

function Get-Redirect([string]$Path) {
    $handler = [Net.Http.HttpClientHandler]@{ AllowAutoRedirect = $false }
    $client = [Net.Http.HttpClient]::new($handler)
    try {
        $response = $client.GetAsync([Uri]::new($base, $Path)).GetAwaiter().GetResult()
        $location = if ($response.Headers.Location) { [Uri]::new($base, $response.Headers.Location) } else { $null }
        $sameHost = $null -ne $location -and $location.Host -eq $base.Host
        $localAliases = $null -ne $location -and $loopbackHosts -contains $location.Host -and $loopbackHosts -contains $base.Host
        return [ordered]@{
            status = [int]$response.StatusCode
            location_path = if ($location) { $location.PathAndQuery } else { $null }
            safe_origin = $null -ne $location -and $location.Scheme -eq $base.Scheme -and $location.Port -eq $base.Port -and ($sameHost -or $localAliases)
        }
    }
    finally { $client.Dispose() }
}

$slug = 'migration-share-proof'
$course = Get-Redirect "/course/$slug/share-modal"
$bundle = Get-Redirect "/bundles/$slug/share-modal"
$upcoming = Get-Redirect "/upcoming_courses/$slug/share-modal"
$blog = Get-Redirect "/blog/$slug/share-modal"
$event = Get-Redirect "/events/$slug/share-modal"
$job = Get-Redirect "/jobs/$slug/share-modal"

$courseSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/app/course/[slug]/page.tsx')
$bundleSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/app/bundles/[slug]/page.tsx')
$upcomingSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/app/upcoming_courses/[slug]/page.tsx')
$blogSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/app/blog/[slug]/page.tsx')
$eventSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/app/events/[identifier]/page.tsx')
$jobSource = Get-Content -Raw -LiteralPath (Join-Path $root 'apps/web/src/components/career/JobWorkspace.tsx')

$assertions = [ordered]@{
    course_legacy_route_redirects = $course.status -eq 308 -and $course.location_path -eq "/course/$slug" -and $course.safe_origin
    bundle_legacy_route_redirects = $bundle.status -eq 308 -and $bundle.location_path -eq "/bundles/$slug" -and $bundle.safe_origin
    upcoming_legacy_route_redirects = $upcoming.status -eq 308 -and $upcoming.location_path -eq "/upcoming_courses/$slug" -and $upcoming.safe_origin
    blog_legacy_route_redirects = $blog.status -eq 308 -and $blog.location_path -eq "/blog/$slug" -and $blog.safe_origin
    event_legacy_route_redirects = $event.status -eq 308 -and $event.location_path -eq "/events/$slug" -and $event.safe_origin
    job_legacy_route_redirects = $job.status -eq 308 -and $job.location_path -eq "/jobs/$slug" -and $job.safe_origin
    canonical_course_has_share_action = $courseSource.Contains('<ShareButton title={course.title} url={course.canonical_path} />')
    canonical_bundle_has_share_action = $bundleSource.Contains('<ShareButton title={bundle.title} url={bundle.canonical_path} />')
    canonical_upcoming_has_share_action = $upcomingSource.Contains('<ShareButton title={course.title} url={course.canonical_path} />')
    canonical_blog_has_share_action = $blogSource.Contains('<BlogShareActions path={post.canonical_path} title={post.title} />')
    canonical_event_has_share_action = $eventSource.Contains('<EventActions identifier={item.public_id} title={item.title} />')
    canonical_job_has_share_action = $jobSource.Contains('<JobActions creatorID={job.creator.public_id} expired={job.expired} path={`/jobs/${job.slug}`}/>')
}
$passed = -not ($assertions.Values -contains $false)
$report = [ordered]@{
    schema_version = 1
    generated_at = [DateTime]::UtcNow.ToString('o')
    passed = $passed
    authority = [ordered]@{ ui = 'nextjs'; data = 'public_catalogue'; legacy_ui = 'retired' }
    routes = @('/course/{slug}/share-modal', '/bundles/{slug}/share-modal', '/upcoming_courses/{slug}/share-modal', '/blog/{slug}/share-modal', '/events/{slug}/share-modal', '/jobs/{slug}/share-modal')
    assertions = $assertions
    evidence = [ordered]@{ course = $course; bundle = $bundle; upcoming = $upcoming; blog = $blog; event = $event; job = $job }
}

$destination = if ([IO.Path]::IsPathRooted($ReportPath)) { $ReportPath } else { Join-Path $root $ReportPath }
$report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
$report | ConvertTo-Json -Depth 8
if (-not $passed) { exit 1 }
