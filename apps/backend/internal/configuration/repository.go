package configuration

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	assetPattern    = regexp.MustCompile(`^/(?:assets|store)/[A-Za-z0-9_./-]+$`)
	colorPattern    = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	keyPattern      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,99}$`)
	iconPattern     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,99}$`)
	slugPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,159}$`)
	localePattern   = regexp.MustCompile(`^[a-z]{2,12}$`)
	urlPattern      = regexp.MustCompile(`^/[A-Za-z0-9_/?=&%#.-]*$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

var colorKeys = map[string]bool{
	"primary": true, "primary_saturated": true, "secondary": true, "accent": true,
	"success": true, "info": true, "warning": true, "danger": true, "dark": true,
	"black": true, "white": true, "gray_100": true, "gray_200": true, "gray_300": true,
	"gray_400": true, "gray_500": true, "gray": true, "section_bg": true,
}

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Public(ctx context.Context, requestedLocale string) (PublicConfiguration, error) {
	locale := normalizeLocale(requestedLocale)
	general, err := repository.setting(ctx, "general", locale)
	if err != nil {
		return PublicConfiguration{}, err
	}
	currency, err := repository.setting(ctx, "currency_settings", locale)
	if err != nil {
		return PublicConfiguration{}, err
	}
	features, err := repository.setting(ctx, "features", locale)
	if err != nil {
		return PublicConfiguration{}, err
	}
	result := defaults()
	result.Brand.Name = limitedString(general["site_name"], result.Brand.Name, 120)
	result.Brand.Logo = safeAsset(general["logo"])
	result.Brand.DarkLogo = safeAsset(general["dark_mode_logo"])
	result.Brand.Mark = safeAsset(general["brand_mark"])
	result.Brand.DarkMark = safeAsset(general["brand_mark_dark"])
	result.Brand.Favicon = safeAsset(general["fav_icon"])
	result.Brand.DefaultLocale = normalizeLocale(limitedString(general["site_language"], "fr", 16))
	if result.Brand.DefaultLocale == "" {
		result.Brand.DefaultLocale = "fr"
	}
	result.Brand.SupportedLocales = localeList(general["user_languages"], result.Brand.DefaultLocale)
	result.Brand.RTLLocales = localeList(general["rtl_languages"], "")
	result.Brand.Timezone = limitedString(general["default_time_zone"], "UTC", 64)
	result.Brand.Currency = currencyCode(currency["currency"])
	result.Features = booleanMap(features)

	var colorRaw, fontRaw, headerRaw, footerRaw []byte
	var title, colorMode, homeSlug string
	err = repository.pool.QueryRow(ctx, `SELECT theme.title,theme.default_color_mode,COALESCE(color.content,'{}'::jsonb),COALESCE(font.content,'{}'::jsonb),COALESCE(header_translation.content,'{}'::jsonb),COALESCE(footer_translation.content,'{}'::jsonb),COALESCE(landing.slug,'')
FROM configuration.themes theme
LEFT JOIN configuration.theme_assets color ON color.id=theme.color_asset_id AND color.asset_type='color'
LEFT JOIN configuration.theme_assets font ON font.id=theme.font_asset_id AND font.asset_type='font'
LEFT JOIN content.landings landing ON landing.id=theme.home_landing_id AND landing.enabled
LEFT JOIN LATERAL(SELECT translation.content FROM configuration.theme_shell_translations translation WHERE translation.theme_shell_id=theme.header_id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) header_translation ON true
LEFT JOIN LATERAL(SELECT translation.content FROM configuration.theme_shell_translations translation WHERE translation.theme_shell_id=theme.footer_id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) footer_translation ON true
WHERE theme.enabled ORDER BY theme.is_default DESC,theme.created_at DESC,theme.id LIMIT 1`, locale).Scan(&title, &colorMode, &colorRaw, &fontRaw, &headerRaw, &footerRaw, &homeSlug)
	if err != nil && err != pgx.ErrNoRows {
		return PublicConfiguration{}, fmt.Errorf("query public theme: %w", err)
	}
	if err == nil {
		result.Theme.Title = title
		if colorMode == "dark" {
			result.Theme.DefaultColorMode = "dark"
		}
		var colors, fonts, header, footer map[string]any
		if err := decodeObject(colorRaw, &colors); err != nil {
			return PublicConfiguration{}, fmt.Errorf("decode theme colors: %w", err)
		}
		if err := decodeObject(fontRaw, &fonts); err != nil {
			return PublicConfiguration{}, fmt.Errorf("decode theme fonts: %w", err)
		}
		if err := decodeObject(headerRaw, &header); err != nil {
			return PublicConfiguration{}, fmt.Errorf("decode theme header: %w", err)
		}
		if err := decodeObject(footerRaw, &footer); err != nil {
			return PublicConfiguration{}, fmt.Errorf("decode theme footer: %w", err)
		}
		result.Theme.LightColors = colorsFor(object(colors["light"]))
		result.Theme.DarkColors = colorsFor(object(colors["dark"]))
		result.Theme.Fonts = fontsFor(fonts)
		result.Navigation = navigationFor(header)
		result.Footer.Copyright = limitedString(footer["copyright_text"], result.Footer.Copyright, 240)
		if slugPattern.MatchString(homeSlug) {
			result.HomeLandingSlug = homeSlug
		}
	}
	return result, nil
}

func (repository *PostgresRepository) setting(ctx context.Context, name, locale string) (map[string]any, error) {
	var raw []byte
	err := repository.pool.QueryRow(ctx, `SELECT translation.value FROM configuration.settings setting JOIN LATERAL(SELECT candidate.value FROM configuration.setting_translations candidate WHERE candidate.setting_id=setting.id ORDER BY (candidate.locale=$2) DESC,(candidate.locale='fr') DESC,(candidate.locale='en') DESC,candidate.locale LIMIT 1) translation ON true WHERE setting.name=$1`, name, locale).Scan(&raw)
	if err == pgx.ErrNoRows {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query public setting %s: %w", name, err)
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("decode public setting %s: %w", name, err)
	}
	return value, nil
}

func defaults() PublicConfiguration {
	return PublicConfiguration{
		Brand:      Brand{Name: "FAUCON TECH", DefaultLocale: "fr", SupportedLocales: []string{"fr", "en"}, RTLLocales: []string{}, Timezone: "UTC", Currency: "USD"},
		Theme:      Theme{Title: "Default", DefaultColorMode: "light", LightColors: map[string]string{}, DarkColors: map[string]string{}, Fonts: map[string]map[string]string{}},
		Navigation: Navigation{Links: []NavigationLink{}, Buttons: []NavigationLink{}}, Footer: Footer{Copyright: "© FAUCON TECH. Tous droits réservés."}, Features: map[string]bool{},
	}
}

func decodeObject(raw []byte, target *map[string]any) error {
	*target = map[string]any{}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func object(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return map[string]any{}
}

func colorsFor(source map[string]any) map[string]string {
	result := map[string]string{}
	for key, value := range source {
		color := strings.ToUpper(strings.TrimSpace(fmt.Sprint(value)))
		if colorKeys[key] && colorPattern.MatchString(color) {
			result[key] = color
		}
	}
	return result
}

func fontsFor(source map[string]any) map[string]map[string]string {
	result := map[string]map[string]string{}
	for _, direction := range []string{"main", "rtl"} {
		values := map[string]string{}
		for _, weight := range []string{"regular", "medium", "bold"} {
			if path := safeAsset(object(source[direction])[weight]); path != "" {
				values[weight] = path
			}
		}
		if len(values) > 0 {
			result[direction] = values
		}
	}
	return result
}

func navigationFor(source map[string]any) Navigation {
	result := Navigation{Links: links(source["specific_links"], false), Buttons: links(source["specific_buttons"], true)}
	result.ShowColorMode = stringValue(object(source["top_navbar"])["show_color_mode"]) == "on"
	return result
}

func links(source any, button bool) []NavigationLink {
	values, ok := source.([]any)
	if !ok {
		return []NavigationLink{}
	}
	result := make([]NavigationLink, 0, len(values))
	for _, raw := range values {
		entry := object(raw)
		title := limitedString(entry["title"], "", 80)
		url := safeURL(entry["url"])
		if title == "" || url == "" {
			continue
		}
		item := NavigationLink{Title: title, URL: url}
		if button {
			item.Icon = safeKey(entry["icon"])
			item.Role = safeKey(entry["user_role"])
		}
		result = append(result, item)
	}
	return result
}

func booleanMap(source map[string]any) map[string]bool {
	result := map[string]bool{}
	keys := make([]string, 0, len(source))
	for key := range source {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value, ok := source[key].(bool); ok && keyPattern.MatchString(key) {
			result[key] = value
		}
	}
	return result
}

func localeList(value any, fallback string) []string {
	seen := map[string]bool{}
	result := []string{}
	if values, ok := value.([]any); ok {
		for _, item := range values {
			locale := normalizeLocale(stringValue(item))
			if locale != "" && !seen[locale] {
				seen[locale] = true
				result = append(result, locale)
			}
		}
	}
	if len(result) == 0 && fallback != "" {
		result = append(result, normalizeLocale(fallback))
	}
	return result
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.Index(value, "-"); index >= 0 {
		value = value[:index]
	}
	if !localePattern.MatchString(value) {
		return ""
	}
	return value
}

func safeAsset(value any) string {
	path := stringValue(value)
	if assetPattern.MatchString(path) {
		return path
	}
	return ""
}

func safeURL(value any) string {
	path := stringValue(value)
	if urlPattern.MatchString(path) {
		return path
	}
	return ""
}

func safeKey(value any) string {
	key := stringValue(value)
	if iconPattern.MatchString(key) {
		return key
	}
	return ""
}

func currencyCode(value any) string {
	code := strings.ToUpper(stringValue(value))
	if currencyPattern.MatchString(code) {
		return code
	}
	return "USD"
}

func limitedString(value any, fallback string, maximum int) string {
	text := stringValue(value)
	if text == "" || len([]rune(text)) > maximum {
		return fallback
	}
	return text
}

func stringValue(value any) string { return strings.TrimSpace(fmt.Sprint(value)) }
