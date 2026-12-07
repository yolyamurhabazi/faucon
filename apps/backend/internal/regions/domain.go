package regions

import "context"

type Region struct {
	PublicID         string `json:"public_id"`
	LegacyID         *int64 `json:"legacy_id,omitempty"`
	Type             string `json:"type"`
	Title            string `json:"title"`
	CountryID        string `json:"country_id,omitempty"`
	CountryLegacyID  *int64 `json:"country_legacy_id,omitempty"`
	ProvinceID       string `json:"province_id,omitempty"`
	ProvinceLegacyID *int64 `json:"province_legacy_id,omitempty"`
	CityID           string `json:"city_id,omitempty"`
	CityLegacyID     *int64 `json:"city_legacy_id,omitempty"`
	GeoCenter        string `json:"geo_center,omitempty"`
	CreatedAt        string `json:"created_at"`
}

type Repository interface {
	Countries(context.Context) ([]Region, error)
	Provinces(context.Context, string) ([]Region, error)
	Cities(context.Context, string) ([]Region, error)
	Districts(context.Context, string) ([]Region, error)
}
