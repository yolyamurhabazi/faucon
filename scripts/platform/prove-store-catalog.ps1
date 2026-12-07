param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$wslAddress = (& wsl -- hostname -I).Trim().Split(' ')[0]
$apiBaseUrl = "http://$wslAddress`:8081"

function Invoke-Json([string]$Uri) {
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}
function Assert-Status($Response, [int]$Expected, [string]$Step) { if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }
function Invoke-Database([string]$Sql) {
    $output = & wsl -- env PGPASSWORD=lms_local_only_change_me psql $databaseUrl -A -t -v ON_ERROR_STOP=1 -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    ($output | Out-String).Trim()
}

$catalog = Invoke-Json "$apiBaseUrl/api/v3/products?locale=fr&per_page=12"
Assert-Status $catalog 200 'product catalogue'
$categories = Invoke-Json "$apiBaseUrl/api/v3/products/categories?locale=fr"
Assert-Status $categories 200 'product categories'
$filtered = Invoke-Json "$apiBaseUrl/api/v3/products?locale=fr&search=Python&type=virtual&pricing=paid&availability=in_stock&sort=price_low&per_page=12"
Assert-Status $filtered 200 'filtered product catalogue'
$detail = Invoke-Json "$apiBaseUrl/api/v3/products/python-foundations-practical-book-demo?locale=fr"
Assert-Status $detail 200 'product detail'
$invalid = Invoke-Json "$apiBaseUrl/api/v3/products?type=private"
$missing = Invoke-Json "$apiBaseUrl/api/v3/products/not-a-product"
$catalogPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/products"
$detailPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/products/python-foundations-practical-book-demo"
$image = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/assets/admin/img/products/product-1.jpg"
$reconciliation = Invoke-Database "SELECT string_agg(check_name||':'||(expected_value->>'rows')||'/'||(actual_value->>'rows')||':'||passed::text,',' ORDER BY check_name) FROM migration.reconciliation_results WHERE run_id='94db81e5-d924-4edd-ad25-479a161eba79'::uuid AND check_name LIKE 'legacy_product%';"

$product = $detail.Payload.data
[ordered]@{
    catalog_status = $catalog.Status
    catalog_total = [int]$catalog.Payload.meta.pagination.total
    catalog_exact_four = @($catalog.Payload.data).Count -eq 4 -and [int]$catalog.Payload.meta.pagination.total -eq 4
    categories_status = $categories.Status
    translated_category_present = @($categories.Payload.data | Where-Object { $_.title -eq 'Livres et guides pratiques' }).Count -eq 1
    filtered_status = $filtered.Status
    filtered_exact_python = @($filtered.Payload.data).Count -eq 1 -and [string]$filtered.Payload.data[0].slug -eq 'python-foundations-practical-book-demo'
    invalid_filter_status = $invalid.Status
    missing_detail_status = $missing.Status
    detail_status = $detail.Status
    detail_localized = [string]$product.title -eq 'Fondations Python : guide pratique'
    detail_media_count = @($product.media).Count
    detail_in_stock = [bool]$product.in_stock
    api_hides_contact_data = -not $detail.Raw.Contains('email') -and -not $detail.Raw.Contains('mobile')
    catalogue_page_status = [int]$catalogPage.StatusCode
    catalogue_page_renders = ([string]$catalogPage.Content).Contains('Ressources et guides') -and ([string]$catalogPage.Content).Contains('Fondations Python')
    detail_page_status = [int]$detailPage.StatusCode
    detail_page_renders = ([string]$detailPage.Content).Contains('Fondations Python') -and ([string]$detailPage.Content).Contains('Catalogue migré et vérifié')
    image_status = [int]$image.StatusCode
    image_content_type = [string]$image.Headers['Content-Type']
    image_bytes = [int]$image.RawContentLength
    reconciliation = $reconciliation
} | ConvertTo-Json -Depth 5
