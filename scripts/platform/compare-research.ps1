param(
    [string]$Snapshot = 'storage/app/migration/research-v1.json',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081'
)

$ErrorActionPreference = 'Stop'

$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$snapshotPath = if ([System.IO.Path]::IsPathRooted($Snapshot)) {
    (Resolve-Path -LiteralPath $Snapshot).Path
}
else {
    (Resolve-Path -LiteralPath (Join-Path $workspaceRoot $Snapshot)).Path
}

$source = Get-Content -LiteralPath $snapshotPath -Raw | ConvertFrom-Json -Depth 100
$apiRoot = $ApiBaseUrl.TrimEnd('/')
$failures = [System.Collections.Generic.List[string]]::new()

function Add-ComparisonFailure {
    param([string]$Message)
    $failures.Add($Message)
}

function Assert-Equal {
    param(
        [string]$Label,
        $Expected,
        $Actual
    )
    if ([string]$Expected -cne [string]$Actual) {
        Add-ComparisonFailure "$Label expected '$Expected', received '$Actual'."
    }
}

$publicRecords = @($source.data.research_records | Where-Object {
    -not $_.deleted_at -and $_.status -in @('published', 'withdrawn', 'retracted') -and $_.published_at
})
$catalog = Invoke-RestMethod -Uri "$apiRoot/api/v3/research?locale=fr&per_page=100" -Headers @{ Accept = 'application/json' }

Assert-Equal 'catalog total' $publicRecords.Count $catalog.meta.pagination.total
Assert-Equal 'catalog row count' $publicRecords.Count @($catalog.data).Count

$sourceSubjects = @($source.data.research_subjects | Where-Object { [bool][int]$_.active })
$subjects = Invoke-RestMethod -Uri "$apiRoot/api/v3/research/subjects?locale=fr" -Headers @{ Accept = 'application/json' }
Assert-Equal 'active subjects count' $sourceSubjects.Count @($subjects.data).Count
foreach ($subject in $sourceSubjects) {
    $subjectRecordIds = @($source.data.research_record_subjects | Where-Object {
        [int]$_.research_subject_id -eq [int]$subject.id
    } | ForEach-Object { [int]$_.research_record_id })
    $expectedPublicCount = @($publicRecords | Where-Object { [int]$_.id -in $subjectRecordIds }).Count
    $apiSubject = @($subjects.data | Where-Object { $_.public_id -eq $subject.public_id }) | Select-Object -First 1
    Assert-Equal "subject $($subject.public_id) public records" $expectedPublicCount $apiSubject.records_count
}

foreach ($record in $publicRecords) {
    $translations = @($source.data.research_record_translations | Where-Object { [int]$_.research_record_id -eq [int]$record.id })
    $viewCount = @($source.data.research_metric_events | Where-Object { [int]$_.research_record_id -eq [int]$record.id -and $_.event_type -eq 'view' }).Count
    $downloadCount = @($source.data.research_metric_events | Where-Object { [int]$_.research_record_id -eq [int]$record.id -and $_.event_type -eq 'download' }).Count
    $recordComments = @($source.data.research_comments | Where-Object {
        [int]$_.research_record_id -eq [int]$record.id -and $_.status -eq 'published' -and -not $_.deleted_at
    })
    $commentCount = $recordComments.Count
    $reactionCount = @($source.data.research_reactions | Where-Object { [int]$_.research_record_id -eq [int]$record.id }).Count
    $bookmarkCount = @($source.data.research_bookmarks | Where-Object { [int]$_.research_record_id -eq [int]$record.id }).Count

    foreach ($locale in @('fr', 'en')) {
        $detail = Invoke-RestMethod -Uri "$apiRoot/api/v3/research/$($record.public_id)?locale=$locale" -Headers @{ Accept = 'application/json' }
        $expectedTranslation = $translations | Where-Object { $_.locale -eq $locale } | Select-Object -First 1
        if (-not $expectedTranslation) {
            $expectedTranslation = $translations | Where-Object { $_.locale -eq 'en' } | Select-Object -First 1
        }

        Assert-Equal "$($record.public_id) slug" $record.slug $detail.data.slug
        Assert-Equal "$($record.public_id) type" $record.type $detail.data.type
        Assert-Equal "$($record.public_id) status" $record.status $detail.data.status
        Assert-Equal "$($record.public_id) language" $record.language $detail.data.language
        Assert-Equal "$($record.public_id) licence" $record.license_code $detail.data.license.code
        Assert-Equal "$($record.public_id) $locale title" $expectedTranslation.title $detail.data.title
        Assert-Equal "$($record.public_id) $locale abstract" $expectedTranslation.abstract $detail.data.abstract
        Assert-Equal "$($record.public_id) views" $viewCount $detail.data.metrics.views
        Assert-Equal "$($record.public_id) downloads" $downloadCount $detail.data.metrics.downloads
        Assert-Equal "$($record.public_id) comments" $commentCount $detail.data.metrics.comments
        Assert-Equal "$($record.public_id) reactions" $reactionCount $detail.data.metrics.reactions
        Assert-Equal "$($record.public_id) bookmarks" $bookmarkCount $detail.data.metrics.bookmarks
        $rootCommentCount = @($recordComments | Where-Object { -not $_.parent_id }).Count
        Assert-Equal "$($record.public_id) root comment rows" $rootCommentCount @($detail.data.comments).Count

        foreach ($subjectRelation in @($source.data.research_record_subjects | Where-Object { [int]$_.research_record_id -eq [int]$record.id })) {
            $expectedSubjectCount = @($publicRecords | Where-Object {
                $candidateId = [int]$_.id
                @($source.data.research_record_subjects | Where-Object {
                    [int]$_.research_subject_id -eq [int]$subjectRelation.research_subject_id -and [int]$_.research_record_id -eq $candidateId
                }).Count -gt 0
            }).Count
            $apiRecordSubject = @($detail.data.subjects | Where-Object {
                $_.public_id -eq (@($source.data.research_subjects | Where-Object { [int]$_.id -eq [int]$subjectRelation.research_subject_id }) | Select-Object -First 1).public_id
            }) | Select-Object -First 1
            Assert-Equal "$($record.public_id) subject $($subjectRelation.research_subject_id) count" $expectedSubjectCount $apiRecordSubject.records_count
        }
    }
}

try {
    Invoke-WebRequest -Uri "$apiRoot/api/v3/research/not-a-uuid" -Headers @{ Accept = 'application/json' } -ErrorAction Stop | Out-Null
    Add-ComparisonFailure 'Invalid public identifier did not return an error.'
}
catch {
    if ([int]$_.Exception.Response.StatusCode -ne 404) {
        Add-ComparisonFailure "Invalid public identifier returned HTTP $([int]$_.Exception.Response.StatusCode) instead of 404."
    }
}

if ($failures.Count -gt 0) {
    $failures | ForEach-Object { Write-Error $_ }
    throw "Research parity comparison failed with $($failures.Count) difference(s)."
}

[pscustomobject]@{
    Status = 'PASS'
    Snapshot = $snapshotPath
    PublicRecords = $publicRecords.Count
    Subjects = $sourceSubjects.Count
    Locales = 'fr,en'
    ApiBaseUrl = $apiRoot
}
