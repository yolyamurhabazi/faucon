package configuration

import (
	"context"
	"errors"
)

var (
	ErrVersionConflict     = errors.New("configuration version conflict")
	ErrIdempotencyConflict = errors.New("configuration idempotency conflict")
	ErrLandingNotFound     = errors.New("configuration home landing not found")
)

type Brand struct {
	Name             string   `json:"name"`
	Logo             string   `json:"logo,omitempty"`
	DarkLogo         string   `json:"dark_logo,omitempty"`
	Mark             string   `json:"mark,omitempty"`
	DarkMark         string   `json:"dark_mark,omitempty"`
	Favicon          string   `json:"favicon,omitempty"`
	DefaultLocale    string   `json:"default_locale"`
	SupportedLocales []string `json:"supported_locales"`
	RTLLocales       []string `json:"rtl_locales"`
	Timezone         string   `json:"timezone"`
	Currency         string   `json:"currency"`
}

type Theme struct {
	Title            string                       `json:"title"`
	DefaultColorMode string                       `json:"default_color_mode"`
	LightColors      map[string]string            `json:"light_colors"`
	DarkColors       map[string]string            `json:"dark_colors"`
	Fonts            map[string]map[string]string `json:"fonts"`
}

type NavigationLink struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Icon  string `json:"icon,omitempty"`
	Role  string `json:"role,omitempty"`
}

type Navigation struct {
	ShowColorMode bool             `json:"show_color_mode"`
	Links         []NavigationLink `json:"links"`
	Buttons       []NavigationLink `json:"buttons"`
}

type Footer struct {
	Copyright string `json:"copyright"`
}

type PublicConfiguration struct {
	Brand           Brand           `json:"brand"`
	Theme           Theme           `json:"theme"`
	Navigation      Navigation      `json:"navigation"`
	Footer          Footer          `json:"footer"`
	Features        map[string]bool `json:"features"`
	HomeLandingSlug string          `json:"home_landing_slug,omitempty"`
}

type Repository interface {
	Public(context.Context, string) (PublicConfiguration, error)
}

type AdminConfiguration struct {
	Version       int64               `json:"version"`
	UpdatedAt     string              `json:"updated_at"`
	UpdatedBy     string              `json:"updated_by,omitempty"`
	Configuration PublicConfiguration `json:"configuration"`
	Reused        bool                `json:"reused,omitempty"`
}

type UpdateCommand struct {
	ActorID          string
	IdempotencyKey   string
	ExpectedVersion  int64
	Brand            Brand
	DefaultColorMode string
	LightColors      map[string]string
	DarkColors       map[string]string
	Navigation       Navigation
	Footer           Footer
	Features         map[string]bool
	HomeLandingSlug  string
}

type AdminRepository interface {
	Admin(context.Context, string) (AdminConfiguration, error)
	Update(context.Context, UpdateCommand, string) (AdminConfiguration, error)
}
