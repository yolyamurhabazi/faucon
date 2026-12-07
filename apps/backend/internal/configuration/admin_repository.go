package configuration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) Admin(ctx context.Context, requestedLocale string) (AdminConfiguration, error) {
	configuration, err := repository.Public(ctx, requestedLocale)
	if err != nil {
		return AdminConfiguration{}, err
	}
	var result AdminConfiguration
	var updatedAt time.Time
	if err := repository.pool.QueryRow(ctx, `SELECT version,updated_at,COALESCE(updated_by::text,'') FROM configuration.revisions WHERE id=1`).Scan(&result.Version, &updatedAt, &result.UpdatedBy); err != nil {
		return AdminConfiguration{}, fmt.Errorf("load configuration revision: %w", err)
	}
	result.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	result.Configuration = configuration
	return result, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand, requestedLocale string) (AdminConfiguration, error) {
	hash, err := updateCommandHash(command)
	if err != nil {
		return AdminConfiguration{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AdminConfiguration{}, err
	}
	defer tx.Rollback(context.Background())
	reused, err := reserveConfigurationIdempotency(ctx, tx, command, hash)
	if err != nil {
		return AdminConfiguration{}, err
	}
	if reused {
		if err := tx.Commit(ctx); err != nil {
			return AdminConfiguration{}, err
		}
		result, err := repository.Admin(ctx, requestedLocale)
		result.Reused = true
		return result, err
	}

	var currentVersion int64
	if err := tx.QueryRow(ctx, `SELECT version FROM configuration.revisions WHERE id=1 FOR UPDATE`).Scan(&currentVersion); err != nil {
		return AdminConfiguration{}, fmt.Errorf("lock configuration revision: %w", err)
	}
	if currentVersion != command.ExpectedVersion {
		return AdminConfiguration{}, ErrVersionConflict
	}

	general, generalID, err := loadSettingForUpdate(ctx, tx, "general")
	if err != nil {
		return AdminConfiguration{}, err
	}
	currency, currencyID, err := loadSettingForUpdate(ctx, tx, "currency_settings")
	if err != nil {
		return AdminConfiguration{}, err
	}
	features, featuresID, err := loadSettingForUpdate(ctx, tx, "features")
	if err != nil {
		return AdminConfiguration{}, err
	}
	setValues(general, map[string]any{
		"site_name": command.Brand.Name, "logo": command.Brand.Logo, "dark_mode_logo": command.Brand.DarkLogo,
		"brand_mark": command.Brand.Mark, "brand_mark_dark": command.Brand.DarkMark, "fav_icon": command.Brand.Favicon,
		"site_language": command.Brand.DefaultLocale, "user_languages": command.Brand.SupportedLocales,
		"rtl_languages": command.Brand.RTLLocales, "default_time_zone": command.Brand.Timezone,
	})
	currency["currency"] = command.Brand.Currency
	for key := range features {
		if value, exists := command.Features[key]; exists {
			features[key] = value
		}
	}
	if err := updateSettingValue(ctx, tx, generalID, general); err != nil {
		return AdminConfiguration{}, err
	}
	if err := updateSettingValue(ctx, tx, currencyID, currency); err != nil {
		return AdminConfiguration{}, err
	}
	if err := updateSettingValue(ctx, tx, featuresID, features); err != nil {
		return AdminConfiguration{}, err
	}

	var themeID, colorAssetID, headerTranslationID, footerTranslationID string
	var colorsRaw, headerRaw, footerRaw []byte
	if err := tx.QueryRow(ctx, `SELECT theme.id::text,color.id::text,COALESCE(color.content,'{}'::jsonb),header_translation.id::text,header_translation.content,footer_translation.id::text,footer_translation.content
FROM configuration.themes theme
JOIN configuration.theme_assets color ON color.id=theme.color_asset_id AND color.asset_type='color'
JOIN configuration.theme_shell_translations header_translation ON header_translation.theme_shell_id=theme.header_id AND header_translation.locale='en'
JOIN configuration.theme_shell_translations footer_translation ON footer_translation.theme_shell_id=theme.footer_id AND footer_translation.locale='en'
WHERE theme.enabled ORDER BY theme.is_default DESC,theme.created_at DESC,theme.id LIMIT 1 FOR UPDATE OF theme,color,header_translation,footer_translation`).Scan(&themeID, &colorAssetID, &colorsRaw, &headerTranslationID, &headerRaw, &footerTranslationID, &footerRaw); err != nil {
		return AdminConfiguration{}, fmt.Errorf("load active theme for update: %w", err)
	}
	colors, header, footer := map[string]any{}, map[string]any{}, map[string]any{}
	if err := json.Unmarshal(colorsRaw, &colors); err != nil {
		return AdminConfiguration{}, err
	}
	if err := json.Unmarshal(headerRaw, &header); err != nil {
		return AdminConfiguration{}, err
	}
	if err := json.Unmarshal(footerRaw, &footer); err != nil {
		return AdminConfiguration{}, err
	}
	colors["light"], colors["dark"] = stringMapAny(command.LightColors), stringMapAny(command.DarkColors)
	header["specific_links"], header["specific_buttons"] = linksPayload(command.Navigation.Links, false), linksPayload(command.Navigation.Buttons, true)
	topNavbar := object(header["top_navbar"])
	if command.Navigation.ShowColorMode {
		topNavbar["show_color_mode"] = "on"
	} else {
		topNavbar["show_color_mode"] = "off"
	}
	header["top_navbar"] = topNavbar
	footer["copyright_text"] = command.Footer.Copyright
	if err := updateJSON(ctx, tx, `UPDATE configuration.theme_assets SET content=$2::jsonb WHERE id=$1::uuid`, colorAssetID, colors); err != nil {
		return AdminConfiguration{}, err
	}
	if err := updateJSON(ctx, tx, `UPDATE configuration.theme_shell_translations SET content=$2::jsonb WHERE id=$1::uuid`, headerTranslationID, header); err != nil {
		return AdminConfiguration{}, err
	}
	if err := updateJSON(ctx, tx, `UPDATE configuration.theme_shell_translations SET content=$2::jsonb WHERE id=$1::uuid`, footerTranslationID, footer); err != nil {
		return AdminConfiguration{}, err
	}

	var landingID any
	if command.HomeLandingSlug != "" {
		var value string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM content.landings WHERE slug=$1 AND enabled`, command.HomeLandingSlug).Scan(&value); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return AdminConfiguration{}, ErrLandingNotFound
			}
			return AdminConfiguration{}, err
		}
		landingID = value
	}
	if _, err := tx.Exec(ctx, `UPDATE configuration.themes SET default_color_mode=$2,home_landing_id=$3::uuid WHERE id=$1::uuid`, themeID, command.DefaultColorMode, landingID); err != nil {
		return AdminConfiguration{}, fmt.Errorf("update active theme: %w", err)
	}

	newVersion := currentVersion + 1
	if _, err := tx.Exec(ctx, `UPDATE configuration.revisions SET version=$1,updated_at=CURRENT_TIMESTAMP,updated_by=$2::uuid WHERE id=1`, newVersion, command.ActorID); err != nil {
		return AdminConfiguration{}, fmt.Errorf("advance configuration revision: %w", err)
	}
	changes, _ := json.Marshal(map[string]any{"from_version": currentVersion, "to_version": newVersion, "brand": command.Brand.Name, "home_landing_slug": command.HomeLandingSlug, "features": len(command.Features)})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,'configuration.public.updated','public_configuration','singleton',$2::jsonb,'{"contains_private_data":false}'::jsonb)`, command.ActorID, changes); err != nil {
		return AdminConfiguration{}, fmt.Errorf("audit configuration update: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('public_configuration','singleton','PublicConfigurationUpdated',jsonb_build_object('version',$1::bigint,'actor_public_id',$2::text),'{"contains_private_data":false}'::jsonb)`, newVersion, command.ActorID); err != nil {
		return AdminConfiguration{}, fmt.Errorf("publish configuration update: %w", err)
	}
	if err := completeConfigurationIdempotency(ctx, tx, command.IdempotencyKey, newVersion); err != nil {
		return AdminConfiguration{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminConfiguration{}, err
	}
	result, err := repository.Admin(ctx, requestedLocale)
	return result, err
}

func loadSettingForUpdate(ctx context.Context, tx pgx.Tx, name string) (map[string]any, string, error) {
	var id string
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT translation.id::text,translation.value FROM configuration.settings setting JOIN configuration.setting_translations translation ON translation.setting_id=setting.id AND translation.locale='en' WHERE setting.name=$1 FOR UPDATE OF setting,translation`, name).Scan(&id, &raw)
	if err != nil {
		return nil, "", fmt.Errorf("load setting %s for update: %w", name, err)
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, "", err
	}
	return value, id, nil
}

func updateSettingValue(ctx context.Context, tx pgx.Tx, translationID string, value map[string]any) error {
	if err := updateJSON(ctx, tx, `UPDATE configuration.setting_translations SET value=$2::jsonb WHERE id=$1::uuid`, translationID, value); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE configuration.settings SET updated_at=CURRENT_TIMESTAMP WHERE id=(SELECT setting_id FROM configuration.setting_translations WHERE id=$1::uuid)`, translationID)
	return err
}

func updateJSON(ctx context.Context, tx pgx.Tx, query, id string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, query, id, encoded)
	return err
}

func setValues(target map[string]any, values map[string]any) {
	for key, value := range values {
		target[key] = value
	}
}

func stringMapAny(values map[string]string) map[string]any {
	result := make(map[string]any, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func linksPayload(values []NavigationLink, button bool) []map[string]any {
	result := make([]map[string]any, 0, len(values))
	for _, value := range values {
		entry := map[string]any{"title": value.Title, "url": value.URL}
		if button {
			entry["icon"], entry["user_role"] = value.Icon, value.Role
		}
		result = append(result, entry)
	}
	return result
}

func updateCommandHash(command UpdateCommand) (string, error) {
	copy := command
	copy.IdempotencyKey = ""
	encoded, err := json.Marshal(copy)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func reserveConfigurationIdempotency(ctx context.Context, tx pgx.Tx, command UpdateCommand, hash string) (bool, error) {
	const scope = "configuration.public.update"
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return false, err
	}
	if result.RowsAffected() == 1 {
		return false, nil
	}
	var storedHash, ownerID string
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, command.IdempotencyKey).Scan(&storedHash, &ownerID, &completedAt); err != nil {
		return false, err
	}
	if storedHash != hash || ownerID != command.ActorID || completedAt == nil {
		return false, ErrIdempotencyConflict
	}
	return true, nil
}

func completeConfigurationIdempotency(ctx context.Context, tx pgx.Tx, key string, version int64) error {
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=jsonb_build_object('version',$3::bigint),completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, "configuration.public.update", key, version)
	return err
}
