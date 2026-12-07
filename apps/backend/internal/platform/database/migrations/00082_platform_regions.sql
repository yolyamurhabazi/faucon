-- +goose Up
CREATE TABLE platform.regions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    region_type varchar(16) NOT NULL,
    title varchar(255) NOT NULL,
    country_id uuid REFERENCES platform.regions(id) ON DELETE RESTRICT,
    province_id uuid REFERENCES platform.regions(id) ON DELETE RESTRICT,
    city_id uuid REFERENCES platform.regions(id) ON DELETE RESTRICT,
    geo_center point,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT platform_region_type_valid CHECK (region_type IN ('country','province','city','district')),
    CONSTRAINT platform_region_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT platform_region_hierarchy_valid CHECK (
        (region_type='country' AND country_id IS NULL AND province_id IS NULL AND city_id IS NULL) OR
        (region_type='province' AND country_id IS NOT NULL AND province_id IS NULL AND city_id IS NULL) OR
        (region_type='city' AND country_id IS NOT NULL AND province_id IS NOT NULL AND city_id IS NULL) OR
        (region_type='district' AND country_id IS NOT NULL AND province_id IS NOT NULL AND city_id IS NOT NULL)
    )
);

CREATE INDEX platform_regions_type_created_idx ON platform.regions(region_type,created_at DESC,id);
CREATE INDEX platform_regions_country_idx ON platform.regions(country_id,created_at DESC,id) WHERE region_type='province';
CREATE INDEX platform_regions_province_idx ON platform.regions(province_id,created_at DESC,id) WHERE region_type='city';
CREATE INDEX platform_regions_city_idx ON platform.regions(city_id,created_at DESC,id) WHERE region_type='district';

COMMENT ON TABLE platform.regions IS
    'Shared geographic reference used by public forms. Public APIs expose UUIDs while compatibility routes may retain legacy numeric identifiers.';

REVOKE ALL ON platform.regions FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS platform.regions;
