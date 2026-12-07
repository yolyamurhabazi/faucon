package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func importProductCatalog(ctx context.Context, tx pgx.Tx, runID string, generatedAt time.Time, currency string, factor int64) error {
	var invalid int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int FROM migration.active_source_rows row
WHERE row.run_id=$1::uuid AND (
  (row.table_name='products' AND (
    COALESCE(row.payload->>'type','') NOT IN ('virtual','physical') OR
    COALESCE(row.payload->>'status','') NOT IN ('active','pending','draft','inactive') OR
    COALESCE(row.payload->>'slug','') !~ '^[a-z0-9][a-z0-9-]{0,199}$' OR
    COALESCE(NULLIF(row.payload->>'price','')::numeric,0)<0 OR
    COALESCE(NULLIF(row.payload->>'inventory','')::integer,0)<0 OR
    COALESCE(NULLIF(row.payload->>'inventory_warning','')::integer,0)<0 OR
    COALESCE(NULLIF(row.payload->>'delivery_fee','')::numeric,0)<0 OR
    COALESCE(NULLIF(row.payload->>'delivery_estimated_time','')::integer,0)<0 OR
    NOT EXISTS(SELECT 1 FROM identity.accounts account WHERE account.legacy_id=(row.payload->>'creator_id')::bigint) OR
    (NULLIF(row.payload->>'category_id','') IS NOT NULL AND NOT EXISTS(
      SELECT 1 FROM migration.active_source_rows category
      WHERE category.run_id=row.run_id AND category.table_name='product_categories'
        AND category.payload->>'id'=row.payload->>'category_id'
    ))
  )) OR
  (row.table_name='product_translations' AND (
    btrim(COALESCE(row.payload->>'title',''))='' OR length(row.payload->>'title')>255 OR
    COALESCE(row.payload->>'locale','') !~ '^[A-Za-z]{2,3}([-_][A-Za-z0-9]{2,8})*$'
  )) OR
  (row.table_name='product_category_translations' AND (
    btrim(COALESCE(row.payload->>'title',''))='' OR length(row.payload->>'title')>255 OR
    COALESCE(row.payload->>'locale','') !~ '^[A-Za-z]{2,3}([-_][A-Za-z0-9]{2,8})*$'
  )) OR
  (row.table_name='product_media' AND (
    COALESCE(row.payload->>'type','') NOT IN ('thumbnail','image','video') OR
    btrim(COALESCE(row.payload->>'path',''))=''
  )) OR
  (row.table_name='product_files' AND (
    COALESCE(row.payload->>'file_type','') NOT IN ('pdf','power_point','powerpoint','sound','video','image','archive','document','project') OR
    COALESCE(row.payload->>'status','') NOT IN ('active','inactive') OR
    btrim(COALESCE(row.payload->>'path',''))='' OR row.payload->>'path' LIKE '%..%' OR row.payload->>'path' LIKE '%\\%' OR
    COALESCE(row.payload->>'path','') !~ '\\.[A-Za-z0-9]{1,15}$' OR
    COALESCE(row.payload->>'volume','') !~ '^[0-9]+([.][0-9]+)?$' OR
    NOT EXISTS(SELECT 1 FROM identity.accounts account WHERE account.legacy_id=(row.payload->>'creator_id')::bigint) OR
    NOT EXISTS(SELECT 1 FROM migration.active_source_rows product WHERE product.run_id=row.run_id AND product.table_name='products' AND product.payload->>'id'=row.payload->>'product_id')
  )) OR
  (row.table_name='product_file_translations' AND (
    btrim(COALESCE(row.payload->>'title',''))='' OR length(row.payload->>'title')>255 OR
    length(COALESCE(row.payload->>'description',''))>5000 OR
    COALESCE(row.payload->>'locale','') !~ '^[A-Za-z]{2,3}([-_][A-Za-z0-9]{2,8})*$'
  ))
)`, runID).Scan(&invalid); err != nil {
		return fmt.Errorf("validate legacy product catalogue: %w", err)
	}
	if invalid != 0 {
		return fmt.Errorf("%d legacy product catalogue rows require review", invalid)
	}

	if _, err := tx.Exec(ctx, `
WITH source AS (
  SELECT row.payload,
         COALESCE((
           SELECT translation.payload->>'title'
           FROM migration.active_source_rows translation
           WHERE translation.run_id=row.run_id AND translation.table_name='product_category_translations'
             AND translation.payload->>'product_category_id'=row.payload->>'id'
           ORDER BY CASE translation.payload->>'locale' WHEN 'en' THEN 0 WHEN 'fr' THEN 1 ELSE 2 END,
                    (translation.payload->>'id')::bigint
           LIMIT 1
         ),'category') AS source_title
  FROM migration.active_source_rows row
  WHERE row.run_id=$1::uuid AND row.table_name='product_categories'
), normalized AS (
  SELECT payload,
	COALESCE(NULLIF(trim(BOTH '-' FROM regexp_replace(lower(source_title),'[^a-z0-9]+','-','g')),''),'category')
		   || '-' || (payload->>'id') AS slug
  FROM source
)
INSERT INTO commerce.product_categories(id,legacy_id,slug,icon,display_order,enabled,created_at,updated_at)
SELECT md5('commerce-product-category:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,slug,
       NULLIF(payload->>'icon',''),COALESCE(NULLIF(payload->>'order','')::integer,0),true,$2::timestamptz,$2::timestamptz
FROM normalized
ON CONFLICT(legacy_id) DO UPDATE SET slug=EXCLUDED.slug,icon=EXCLUDED.icon,
  display_order=EXCLUDED.display_order,enabled=EXCLUDED.enabled,updated_at=EXCLUDED.updated_at`, runID, generatedAt); err != nil {
		return fmt.Errorf("import product categories: %w", err)
	}
	if _, err := tx.Exec(ctx, `
UPDATE commerce.product_categories category SET parent_id=parent.id
FROM migration.active_source_rows row
JOIN commerce.product_categories parent ON parent.legacy_id=NULLIF(row.payload->>'parent_id','')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_categories'
  AND category.legacy_id=(row.payload->>'id')::bigint`, runID); err != nil {
		return fmt.Errorf("link product category parents: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.product_category_translations(legacy_id,category_id,locale,title,subtitle,bottom_seo_title,bottom_seo_description)
SELECT (row.payload->>'id')::bigint,category.id,replace(lower(row.payload->>'locale'),'_','-'),
       btrim(row.payload->>'title'),NULLIF(btrim(row.payload->>'subtitle'),''),
       NULLIF(btrim(row.payload->>'bottom_seo_title'),''),NULLIF(btrim(row.payload->>'bottom_seo_description'),'')
FROM migration.active_source_rows row
JOIN commerce.product_categories category ON category.legacy_id=(row.payload->>'product_category_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_category_translations'
ON CONFLICT(legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,locale=EXCLUDED.locale,title=EXCLUDED.title,
  subtitle=EXCLUDED.subtitle,bottom_seo_title=EXCLUDED.bottom_seo_title,bottom_seo_description=EXCLUDED.bottom_seo_description`, runID); err != nil {
		return fmt.Errorf("import product category translations: %w", err)
	}

	if _, err := tx.Exec(ctx, `
WITH source AS (
  SELECT row.payload,
         COALESCE((SELECT sum(COALESCE(NULLIF(order_row.payload->>'quantity','')::integer,0))::int
                   FROM migration.active_source_rows order_row
                   WHERE order_row.run_id=row.run_id AND order_row.table_name='product_orders'
                     AND order_row.payload->>'product_id'=row.payload->>'id'
                     AND NULLIF(order_row.payload->>'sale_id','') IS NOT NULL
                     AND COALESCE(order_row.payload->>'status','') NOT IN ('pending','canceled')),0) AS sold_quantity,
         COALESCE((SELECT avg(LEAST(5,GREATEST(0,NULLIF(review.payload->>'rates','')::numeric)))
                   FROM migration.active_source_rows review
                   WHERE review.run_id=row.run_id AND review.table_name='product_reviews'
                     AND review.payload->>'product_id'=row.payload->>'id' AND review.payload->>'status'='active'),0) AS rating,
         COALESCE((SELECT count(*)::int FROM migration.active_source_rows review
                   WHERE review.run_id=row.run_id AND review.table_name='product_reviews'
                     AND review.payload->>'product_id'=row.payload->>'id' AND review.payload->>'status'='active'),0) AS review_count
  FROM migration.active_source_rows row
  WHERE row.run_id=$1::uuid AND row.table_name='products'
)
INSERT INTO commerce.products(
  id,legacy_id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,
  reward_points,unlimited_inventory,inventory,inventory_warning,sold_quantity,delivery_fee_minor,
  delivery_estimated_days,tax_basis_points,commission_basis_points,rating,review_count,published_at,created_at,updated_at
)
SELECT md5('commerce-product:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,creator.id,category.id,
       source.payload->>'slug',source.payload->>'type',source.payload->>'status',COALESCE(NULLIF(source.payload->>'ordering','')::integer,0)<>0,$4,
       round(COALESCE(NULLIF(source.payload->>'price','')::numeric,0)*$3)::bigint,
       NULLIF(source.payload->>'point','')::bigint,COALESCE(NULLIF(source.payload->>'unlimited_inventory','')::integer,0)<>0,
       NULLIF(source.payload->>'inventory','')::integer,NULLIF(source.payload->>'inventory_warning','')::integer,source.sold_quantity,
       CASE WHEN NULLIF(source.payload->>'delivery_fee','') IS NULL THEN NULL ELSE round((source.payload->>'delivery_fee')::numeric*$3)::bigint END,
       NULLIF(source.payload->>'delivery_estimated_time','')::integer,
       CASE WHEN NULLIF(source.payload->>'tax','') IS NULL THEN NULL ELSE round((source.payload->>'tax')::numeric*100)::int END,
       CASE WHEN NULLIF(source.payload->>'commission','') IS NULL THEN NULL ELSE round((source.payload->>'commission')::numeric*100)::int END,
       LEAST(5,GREATEST(0,round(source.rating,2))),source.review_count,
       CASE WHEN source.payload->>'status'='active' THEN COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz) END,
       COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz),
       COALESCE(to_timestamp(NULLIF(source.payload->>'updated_at','')::double precision),$2::timestamptz)
FROM source
JOIN identity.accounts creator ON creator.legacy_id=(source.payload->>'creator_id')::bigint
LEFT JOIN commerce.product_categories category ON category.legacy_id=NULLIF(source.payload->>'category_id','')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET creator_account_id=EXCLUDED.creator_account_id,category_id=EXCLUDED.category_id,
  slug=EXCLUDED.slug,product_type=EXCLUDED.product_type,status=EXCLUDED.status,ordering_enabled=EXCLUDED.ordering_enabled,
  currency=EXCLUDED.currency,price_minor=EXCLUDED.price_minor,reward_points=EXCLUDED.reward_points,
  unlimited_inventory=EXCLUDED.unlimited_inventory,inventory=EXCLUDED.inventory,inventory_warning=EXCLUDED.inventory_warning,
  sold_quantity=EXCLUDED.sold_quantity,delivery_fee_minor=EXCLUDED.delivery_fee_minor,
  delivery_estimated_days=EXCLUDED.delivery_estimated_days,tax_basis_points=EXCLUDED.tax_basis_points,
  commission_basis_points=EXCLUDED.commission_basis_points,rating=EXCLUDED.rating,review_count=EXCLUDED.review_count,
  published_at=CASE WHEN EXCLUDED.status='active' THEN COALESCE(products.published_at,EXCLUDED.published_at) ELSE NULL END,
  updated_at=EXCLUDED.updated_at`, runID, generatedAt, factor, currency); err != nil {
		return fmt.Errorf("import products: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.product_translations(legacy_id,product_id,locale,title,summary,description,seo_description)
SELECT (row.payload->>'id')::bigint,product.id,replace(lower(row.payload->>'locale'),'_','-'),btrim(row.payload->>'title'),
       NULLIF(btrim(row.payload->>'summary'),''),NULLIF(btrim(row.payload->>'description'),''),NULLIF(btrim(row.payload->>'seo_description'),'')
FROM migration.active_source_rows row
JOIN commerce.products product ON product.legacy_id=(row.payload->>'product_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_translations'
ON CONFLICT(legacy_id) DO UPDATE SET product_id=EXCLUDED.product_id,locale=EXCLUDED.locale,title=EXCLUDED.title,
  summary=EXCLUDED.summary,description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`, runID); err != nil {
		return fmt.Errorf("import product translations: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.product_media(id,legacy_id,product_id,media_type,path,display_order,created_at)
SELECT md5('commerce-product-media:'||(row.payload->>'id'))::uuid,(row.payload->>'id')::bigint,product.id,
       row.payload->>'type',btrim(row.payload->>'path'),COALESCE(NULLIF(row.payload->>'order','')::integer,0),
       COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz)
FROM migration.active_source_rows row
JOIN commerce.products product ON product.legacy_id=(row.payload->>'product_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_media'
ON CONFLICT(legacy_id) DO UPDATE SET product_id=EXCLUDED.product_id,media_type=EXCLUDED.media_type,path=EXCLUDED.path,
  display_order=EXCLUDED.display_order`, runID, generatedAt); err != nil {
		return fmt.Errorf("import product media: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.product_files(
 id,legacy_id,product_id,creator_account_id,display_order,file_kind,storage_disk,storage_path,original_name,
 mime_type,extension,checksum_sha256,size_bytes,online_viewer,scan_status,status,created_at,updated_at
)
SELECT md5('commerce-product-file:'||(row.payload->>'id'))::uuid,(row.payload->>'id')::bigint,product.id,creator.id,
       COALESCE(NULLIF(row.payload->>'order','')::integer,0),
       CASE row.payload->>'file_type' WHEN 'power_point' THEN 'powerpoint' ELSE row.payload->>'file_type' END,
       'legacy_public',ltrim(btrim(row.payload->>'path'),'/'),regexp_replace(btrim(row.payload->>'path'),'^.*/',''),
       'application/octet-stream',lower(regexp_replace(row.payload->>'path','^.*\\.','')),NULL,
       GREATEST(round((row.payload->>'volume')::numeric*1048576)::bigint,1),
       COALESCE(NULLIF(row.payload->>'online_viewer','')::integer,0)<>0,'pending',row.payload->>'status',
       COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz),$2::timestamptz
FROM migration.active_source_rows row
JOIN commerce.products product ON product.legacy_id=(row.payload->>'product_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id=(row.payload->>'creator_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_files'
ON CONFLICT(legacy_id) DO UPDATE SET product_id=EXCLUDED.product_id,creator_account_id=EXCLUDED.creator_account_id,
  display_order=EXCLUDED.display_order,file_kind=EXCLUDED.file_kind,storage_disk=EXCLUDED.storage_disk,
  storage_path=EXCLUDED.storage_path,original_name=EXCLUDED.original_name,mime_type=EXCLUDED.mime_type,
  extension=EXCLUDED.extension,checksum_sha256=NULL,size_bytes=EXCLUDED.size_bytes,online_viewer=EXCLUDED.online_viewer,
  scan_status='pending',status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`, runID, generatedAt); err != nil {
		return fmt.Errorf("import product files: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.product_file_translations(legacy_id,product_file_id,locale,title,description)
SELECT (row.payload->>'id')::bigint,file.id,replace(lower(row.payload->>'locale'),'_','-'),btrim(row.payload->>'title'),NULLIF(btrim(row.payload->>'description'),'')
FROM migration.active_source_rows row
JOIN commerce.product_files file ON file.legacy_id=(row.payload->>'product_file_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='product_file_translations'
ON CONFLICT(legacy_id) DO UPDATE SET product_file_id=EXCLUDED.product_file_id,locale=EXCLUDED.locale,title=EXCLUDED.title,description=EXCLUDED.description`, runID); err != nil {
		return fmt.Errorf("import product file translations: %w", err)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'commerce',source_table,legacy_id::text,'commerce',target_table,id FROM (
  SELECT 'product_categories' source_table,'product_categories' target_table,legacy_id,id FROM commerce.product_categories WHERE legacy_id IS NOT NULL
  UNION ALL SELECT 'products','products',legacy_id,id FROM commerce.products WHERE legacy_id IS NOT NULL
  UNION ALL SELECT 'product_media','product_media',legacy_id,id FROM commerce.product_media WHERE legacy_id IS NOT NULL
  UNION ALL SELECT 'product_files','product_files',legacy_id,id FROM commerce.product_files WHERE legacy_id IS NOT NULL
) mapped
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET target_schema=EXCLUDED.target_schema,
  target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return fmt.Errorf("map legacy product catalogue: %w", err)
	}

	checks := []struct{ name, source, target, expected, actual string }{
		{"legacy_product_categories_count", "product_categories", "commerce.product_categories", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_categories'`, `SELECT count(*)::int FROM commerce.product_categories WHERE legacy_id IS NOT NULL`},
		{"legacy_product_category_translations_count", "product_category_translations", "commerce.product_category_translations", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_category_translations'`, `SELECT count(*)::int FROM commerce.product_category_translations WHERE legacy_id IS NOT NULL`},
		{"legacy_products_count", "products", "commerce.products", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='products'`, `SELECT count(*)::int FROM commerce.products WHERE legacy_id IS NOT NULL`},
		{"legacy_product_translations_count", "product_translations", "commerce.product_translations", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_translations'`, `SELECT count(*)::int FROM commerce.product_translations WHERE legacy_id IS NOT NULL`},
		{"legacy_product_media_count", "product_media", "commerce.product_media", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_media'`, `SELECT count(*)::int FROM commerce.product_media WHERE legacy_id IS NOT NULL`},
		{"legacy_product_files_count", "product_files", "commerce.product_files", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_files'`, `SELECT count(*)::int FROM commerce.product_files WHERE legacy_id IS NOT NULL`},
		{"legacy_product_file_translations_count", "product_file_translations", "commerce.product_file_translations", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='product_file_translations'`, `SELECT count(*)::int FROM commerce.product_file_translations WHERE legacy_id IS NOT NULL`},
	}
	for _, check := range checks {
		var expected, actual int
		if err := tx.QueryRow(ctx, check.expected, runID).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, check.actual).Scan(&actual); err != nil {
			return err
		}
		passed := expected == actual
		if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results WHERE run_id=$1::uuid AND domain='commerce' AND check_name=$2`, runID, check.name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO migration.reconciliation_results(run_id,domain,check_name,source_table,target_table,expected_value,actual_value,passed,details) VALUES($1::uuid,'commerce',$2,$3,$4,jsonb_build_object('rows',$5::int),jsonb_build_object('rows',$6::int),$7,jsonb_build_object('currency',$8::text,'minor_factor',$9::bigint))`, runID, check.name, check.source, check.target, expected, actual, passed, currency, factor); err != nil {
			return err
		}
		if !passed {
			return fmt.Errorf("commerce product reconciliation failed for %s: source=%d target=%d", check.source, expected, actual)
		}
	}
	return nil
}
