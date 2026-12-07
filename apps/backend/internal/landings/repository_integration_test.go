package landings

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLandingVisibilityLocaleComponentsAndEnrichment(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	suffix := fmt.Sprint(time.Now().UnixNano())
	legacyBase := time.Now().UnixMilli() * 100
	teacherID := uuid.NewString()
	visibleID, hiddenID := uuid.NewString(), uuid.NewString()
	heroID, statsID, instructorsID, disabledComponentID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM content.landings WHERE id=ANY($1::uuid[])`, []string{visibleID, hiddenID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, teacherID)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified) VALUES($1::uuid,$2,'Landing Teacher',$3,'active',true)`, teacherID, legacyBase, "landing-teacher-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT $1::uuid,id,true FROM identity.roles WHERE code='teacher'`, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_profiles(account_id,headline,avatar_path) VALUES($1::uuid,'Expert migration','/store/landing-teacher.jpg')`, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO content.landings(id,legacy_id,slug,enabled,preview_image) VALUES
($1::uuid,$3,$5,true,'/store/visible.jpg'),($2::uuid,$4,$6,false,NULL)`, visibleID, hiddenID, legacyBase+1, legacyBase+2, "landing-visible-"+suffix, "landing-hidden-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO content.landing_translations(landing_id,locale,title) VALUES
($1::uuid,'en','English landing'),($1::uuid,'fr','Accueil français'),($2::uuid,'fr','Invisible')`, visibleID, hiddenID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO content.landing_components(id,landing_id,component_key,category,enabled,position) VALUES
($1::uuid,$5::uuid,'two_columns_hero','hero',true,10),
($2::uuid,$5::uuid,'statistics','statistics',true,20),
($3::uuid,$5::uuid,'instructors','instructors',true,30),
($4::uuid,$5::uuid,'statistics','statistics',false,40)`, heroID, statsID, instructorsID, disabledComponentID, visibleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO content.landing_component_translations(landing_component_id,locale,content) VALUES
($1::uuid,'fr','{"title":"Bienvenue"}'::jsonb),
($2::uuid,'fr',$5::jsonb),
($3::uuid,'fr',$6::jsonb),
($4::uuid,'fr','{"title":"Do not expose"}'::jsonb)`, heroID, statsID, instructorsID, disabledComponentID,
		`{"statistics":[{"data_type":"manual","manual_data":"42","data_source":""},{"data_type":"semi_real","start_from":100,"data_source":"number_of_instructors"}]}`,
		fmt.Sprintf(`{"specific_instructors":[{"instructor_id":%d}]}`, legacyBase)); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	landing, err := repository.Find(ctx, "landing-visible-"+suffix, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if landing.Title != "Accueil français" || landing.CanonicalPath != "/landings/landing-visible-"+suffix || len(landing.Components) != 3 {
		t.Fatalf("unexpected landing: %#v", landing)
	}
	if landing.Components[0].Key != "two_columns_hero" || landing.Components[1].Key != "statistics" || landing.Components[2].Key != "instructors" {
		t.Fatalf("components are not ordered: %#v", landing.Components)
	}
	statistics, ok := landing.Components[1].Content["statistics"].([]any)
	if !ok || len(statistics) != 2 {
		t.Fatalf("statistics were not decoded: %#v", landing.Components[1].Content)
	}
	first := statistics[0].(map[string]any)
	second := statistics[1].(map[string]any)
	if first["resolved_value"] != "42" || second["resolved_value"].(int64) < 101 {
		t.Fatalf("statistics were not resolved: %#v", statistics)
	}
	if len(landing.Components[2].People) != 1 || landing.Components[2].People[0].PublicID != teacherID || landing.Components[2].People[0].Headline != "Expert migration" {
		t.Fatalf("instructor was not resolved safely: %#v", landing.Components[2].People)
	}
	english, err := repository.Find(ctx, "landing-visible-"+suffix, "de")
	if err != nil || english.Title != "Accueil français" {
		t.Fatalf("locale fallback failed landing=%#v err=%v", english, err)
	}
	if _, err := repository.Find(ctx, "landing-hidden-"+suffix, "fr"); err != ErrNotFound {
		t.Fatalf("disabled landing leaked: %v", err)
	}
}
