package regions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const adminRegionSelect = `
SELECT region.id::text,region.legacy_id,region.region_type,region.title,
       COALESCE(country.id::text,''),COALESCE(country.title,''),
       COALESCE(province.id::text,''),COALESCE(province.title,''),
       COALESCE(city.id::text,''),COALESCE(city.title,''),
       CASE WHEN region.geo_center IS NULL THEN NULL ELSE region.geo_center[0] END,
       CASE WHEN region.geo_center IS NULL THEN NULL ELSE region.geo_center[1] END,
       region.administration_version,
       CASE region.region_type
         WHEN 'country' THEN (SELECT count(*)::int FROM platform.regions child WHERE child.region_type='province' AND child.country_id=region.id)
         WHEN 'province' THEN (SELECT count(*)::int FROM platform.regions child WHERE child.region_type='city' AND child.province_id=region.id)
         WHEN 'city' THEN (SELECT count(*)::int FROM platform.regions child WHERE child.region_type='district' AND child.city_id=region.id)
         ELSE 0
       END,
       region.created_at,region.updated_at
FROM platform.regions region
LEFT JOIN platform.regions country ON country.id=region.country_id
LEFT JOIN platform.regions province ON province.id=region.province_id
LEFT JOIN platform.regions city ON city.id=region.city_id`

func (repository *PostgresRepository) ListAdmin(ctx context.Context, query AdminQuery) (AdminPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 20
	}
	if query.PerPage > 100 {
		query.PerPage = 100
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.regions region WHERE region.region_type=$1 AND ($2='' OR region.title ILIKE '%'||$2||'%')`, query.Type, query.Search).Scan(&total); err != nil {
		return AdminPage{}, fmt.Errorf("count administrative regions: %w", err)
	}
	rows, err := repository.pool.Query(ctx, adminRegionSelect+` WHERE region.region_type=$1 AND ($2='' OR region.title ILIKE '%'||$2||'%') ORDER BY region.created_at DESC,region.id DESC LIMIT $3 OFFSET $4`, query.Type, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return AdminPage{}, fmt.Errorf("list administrative regions: %w", err)
	}
	defer rows.Close()
	items := make([]AdminRegion, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanAdminRegion(rows)
		if scanErr != nil {
			return AdminPage{}, fmt.Errorf("scan administrative region: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return AdminPage{}, fmt.Errorf("iterate administrative regions: %w", err)
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return AdminPage{Items: items, Page: AdminPageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) FindAdmin(ctx context.Context, identifier string) (AdminRegion, error) {
	item, err := scanAdminRegion(repository.pool.QueryRow(ctx, adminRegionSelect+` WHERE region.id::text=$1 OR region.legacy_id::text=$1`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminRegion{}, ErrAdminNotFound
	}
	if err != nil {
		return AdminRegion{}, fmt.Errorf("find administrative region: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) CreateAdmin(ctx context.Context, command AdminCreateCommand) (AdminMutationReceipt, error) {
	hash := adminHash(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := adminReserve(ctx, tx, "platform.region.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	if reused {
		return replayAdminMutation(ctx, tx, stored)
	}
	if err = validateAdminHierarchy(ctx, tx, command.Input, ""); err != nil {
		return AdminMutationReceipt{}, err
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO platform.regions(region_type,title,country_id,province_id,city_id,geo_center,created_by) VALUES($1,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,point($6,$7),$8::uuid) RETURNING id::text`, command.Input.Type, command.Input.Title, command.Input.CountryID, command.Input.ProvinceID, command.Input.CityID, command.Input.Latitude, command.Input.Longitude, command.ActorID).Scan(&id)
	if err != nil {
		return AdminMutationReceipt{}, fmt.Errorf("create region: %w", err)
	}
	if err = recordAdminRegion(ctx, tx, command.ActorID, id, "platform.region.created", "RegionCreated", command.Input.Type); err != nil {
		return AdminMutationReceipt{}, err
	}
	item, err := scanAdminRegion(tx.QueryRow(ctx, adminRegionSelect+` WHERE region.id=$1::uuid`, id))
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	receipt := AdminMutationReceipt{Region: item}
	if err = adminComplete(ctx, tx, "platform.region.create", command.IdempotencyKey, receipt); err != nil {
		return AdminMutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminMutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) UpdateAdmin(ctx context.Context, command AdminUpdateCommand) (AdminMutationReceipt, error) {
	hash := adminHash(command.RegionID, command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := adminReserve(ctx, tx, "platform.region.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	if reused {
		return replayAdminMutation(ctx, tx, stored)
	}
	var id, currentType string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,region_type,administration_version FROM platform.regions WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.RegionID).Scan(&id, &currentType, &version); errors.Is(err, pgx.ErrNoRows) {
		return AdminMutationReceipt{}, ErrAdminNotFound
	} else if err != nil {
		return AdminMutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return AdminMutationReceipt{}, ErrAdminVersionConflict
	}
	if command.Input.Type != currentType {
		var children int
		if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM platform.regions WHERE country_id=$1::uuid OR province_id=$1::uuid OR city_id=$1::uuid`, id).Scan(&children); err != nil {
			return AdminMutationReceipt{}, err
		}
		if children > 0 {
			return AdminMutationReceipt{}, ErrAdminRegionInUse
		}
	}
	if err = validateAdminHierarchy(ctx, tx, command.Input, id); err != nil {
		return AdminMutationReceipt{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.regions SET region_type=$2,title=$3,country_id=NULLIF($4,'')::uuid,province_id=NULLIF($5,'')::uuid,city_id=NULLIF($6,'')::uuid,geo_center=point($7,$8),administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Input.Type, command.Input.Title, command.Input.CountryID, command.Input.ProvinceID, command.Input.CityID, command.Input.Latitude, command.Input.Longitude)
	if err != nil {
		return AdminMutationReceipt{}, fmt.Errorf("update region: %w", err)
	}
	if err = recordAdminRegion(ctx, tx, command.ActorID, id, "platform.region.updated", "RegionUpdated", command.Input.Type); err != nil {
		return AdminMutationReceipt{}, err
	}
	item, err := scanAdminRegion(tx.QueryRow(ctx, adminRegionSelect+` WHERE region.id=$1::uuid`, id))
	if err != nil {
		return AdminMutationReceipt{}, err
	}
	receipt := AdminMutationReceipt{Region: item}
	if err = adminComplete(ctx, tx, "platform.region.update", command.IdempotencyKey, receipt); err != nil {
		return AdminMutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminMutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) DeleteAdmin(ctx context.Context, command AdminDeleteCommand) (AdminDeleteReceipt, error) {
	hash := adminHash(command.RegionID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AdminDeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := adminReserve(ctx, tx, "platform.region.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return AdminDeleteReceipt{}, err
	}
	if reused {
		var receipt AdminDeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return receipt, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return receipt, err
		}
		return receipt, nil
	}
	var id, kind string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,region_type,administration_version FROM platform.regions WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.RegionID).Scan(&id, &kind, &version); errors.Is(err, pgx.ErrNoRows) {
		return AdminDeleteReceipt{}, ErrAdminNotFound
	} else if err != nil {
		return AdminDeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return AdminDeleteReceipt{}, ErrAdminVersionConflict
	}
	if _, err = tx.Exec(ctx, `DELETE FROM platform.regions WHERE id=$1::uuid`, id); adminForeignKeyViolation(err) {
		return AdminDeleteReceipt{}, ErrAdminRegionInUse
	} else if err != nil {
		return AdminDeleteReceipt{}, err
	}
	if err = recordAdminRegion(ctx, tx, command.ActorID, id, "platform.region.deleted", "RegionDeleted", kind); err != nil {
		return AdminDeleteReceipt{}, err
	}
	receipt := AdminDeleteReceipt{RegionID: id}
	if err = adminComplete(ctx, tx, "platform.region.delete", command.IdempotencyKey, receipt); err != nil {
		return AdminDeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminDeleteReceipt{}, err
	}
	return receipt, nil
}

type adminRowScanner interface{ Scan(...any) error }

func scanAdminRegion(row adminRowScanner) (AdminRegion, error) {
	var item AdminRegion
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.Type, &item.Title, &item.CountryID, &item.CountryTitle, &item.ProvinceID, &item.ProvinceTitle, &item.CityID, &item.CityTitle, &item.Latitude, &item.Longitude, &item.Version, &item.ChildCount, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func validateAdminHierarchy(ctx context.Context, tx pgx.Tx, input AdminRegionInput, currentID string) error {
	for _, parent := range []string{input.CountryID, input.ProvinceID, input.CityID} {
		if parent != "" && parent == currentID {
			return ErrAdminInvalidHierarchy
		}
	}
	var valid bool
	switch input.Type {
	case "country":
		valid = input.CountryID == "" && input.ProvinceID == "" && input.CityID == ""
	case "province":
		if input.CountryID == "" || input.ProvinceID != "" || input.CityID != "" {
			return ErrAdminInvalidHierarchy
		}
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.regions WHERE id=$1::uuid AND region_type='country')`, input.CountryID).Scan(&valid)
		if err != nil {
			return err
		}
	case "city":
		if input.CountryID == "" || input.ProvinceID == "" || input.CityID != "" {
			return ErrAdminInvalidHierarchy
		}
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.regions province JOIN platform.regions country ON country.id=province.country_id WHERE province.id=$1::uuid AND province.region_type='province' AND country.id=$2::uuid AND country.region_type='country')`, input.ProvinceID, input.CountryID).Scan(&valid)
		if err != nil {
			return err
		}
	case "district":
		if input.CountryID == "" || input.ProvinceID == "" || input.CityID == "" {
			return ErrAdminInvalidHierarchy
		}
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.regions city JOIN platform.regions province ON province.id=city.province_id JOIN platform.regions country ON country.id=city.country_id WHERE city.id=$1::uuid AND city.region_type='city' AND province.id=$2::uuid AND province.region_type='province' AND country.id=$3::uuid AND country.region_type='country' AND province.country_id=country.id)`, input.CityID, input.ProvinceID, input.CountryID).Scan(&valid)
		if err != nil {
			return err
		}
	default:
		return ErrAdminInvalidHierarchy
	}
	if !valid {
		return ErrAdminInvalidHierarchy
	}
	return nil
}

func adminHash(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func adminReserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &completed, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || owner != actorID || completed == nil {
		return false, nil, ErrAdminIdempotencyConflict
	}
	return true, response, nil
}

func adminComplete(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}

func replayAdminMutation(ctx context.Context, tx pgx.Tx, stored []byte) (AdminMutationReceipt, error) {
	var receipt AdminMutationReceipt
	if err := json.Unmarshal(stored, &receipt); err != nil {
		return receipt, err
	}
	receipt.Reused = true
	if err := tx.Commit(ctx); err != nil {
		return receipt, err
	}
	return receipt, nil
}

func recordAdminRegion(ctx context.Context, tx pgx.Tx, actorID, regionID, action, event, kind string) error {
	changes, _ := json.Marshal(map[string]string{"type": kind})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'region',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, regionID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('region',$1,$2,jsonb_build_object('region_public_id',$1::text,'type',$3::text),'{"contains_private_data":false}'::jsonb)`, regionID, event, kind)
	return err
}

func adminForeignKeyViolation(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && (databaseError.Code == "23503" || databaseError.Code == "23001")
}
