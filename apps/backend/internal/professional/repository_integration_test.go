package professional

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryFiltersAndHidesProfessionalProfiles(t *testing.T) {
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

	publicAccount, hiddenAccount := uuid.NewString(), uuid.NewString()
	publicProfile, hiddenProfile := uuid.NewString(), uuid.NewString()
	categoryID, skillID, userSkillID, evidenceID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_evidences WHERE id=$1::uuid`, evidenceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.user_skills WHERE id=$1::uuid`, userSkillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=ANY($1::uuid[])`, []string{publicProfile, hiddenProfile})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_translations WHERE skill_id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skills WHERE id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_category_translations WHERE category_id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{publicAccount, hiddenAccount})
	}()

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts (id,display_name,status,contact_verified) VALUES ($1::uuid,'Ada Runtime','active',true),($2::uuid,'Hidden Runtime','active',false)`, publicAccount, hiddenAccount); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_categories (id,slug) VALUES ($1::uuid,$2)`, categoryID, "qa-technology-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_category_translations (category_id,locale,title) VALUES ($1::uuid,'fr','Technologie QA')`, categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skills (id,category_id,slug) VALUES ($1::uuid,$2::uuid,$3)`, skillID, categoryID, "qa-python-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_translations (skill_id,locale,title) VALUES ($1::uuid,'fr','Python QA')`, skillID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.profiles (id,account_id,slug,professional_title,summary,availability,location,preferred_work_arrangement,is_public) VALUES ($1::uuid,$2::uuid,$3,'Développeuse Python','Construire des systèmes analytiques','open_to_both','Johannesburg','remote',true),($4::uuid,$5::uuid,$6,'Profil privé','Ne jamais exposer','open_to_both','Johannesburg','remote',false)`, publicProfile, publicAccount, "ada-runtime-"+suffix, hiddenProfile, hiddenAccount, "hidden-runtime-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.user_skills (id,account_id,skill_id,level,progress,status,is_visible) VALUES ($1::uuid,$2::uuid,$3::uuid,2,75,'demonstrated',true)`, userSkillID, publicAccount, skillID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_evidences (id,account_id,skill_id,evidence_type,level,score,verified_at) VALUES ($1::uuid,$2::uuid,$3::uuid,'project',2,75,CURRENT_TIMESTAMP)`, evidenceID, publicAccount, skillID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://localhost:3000")
	page, err := repository.List(ctx, DirectoryQuery{Search: "Python", Skill: "qa-python-" + suffix, Location: "Johannes", WorkArrangement: "remote", FreelancersOnly: true, Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != publicProfile || len(page.Items[0].Skills) != 1 || page.Items[0].Skills[0].Title != "Python QA" || !page.Items[0].Skills[0].Verified {
		t.Fatalf("unexpected directory %#v", page)
	}
	profile, err := repository.FindPublic(ctx, "ada-runtime-"+suffix, "fr")
	if err != nil || profile.Metrics.VisibleSkills != 1 || profile.Metrics.VerifiedEvidence != 1 || profile.URL != "http://localhost:3000/portfolio/ada-runtime-"+suffix {
		t.Fatalf("unexpected profile %#v err=%v", profile, err)
	}
	if _, err := repository.FindPublic(ctx, "hidden-runtime-"+suffix, "fr"); err != ErrNotFound {
		t.Fatalf("private profile visible: %v", err)
	}
	credential, err := repository.FindCredential(ctx, evidenceID, "fr")
	if err != nil || credential.ID != evidenceID || credential.Holder != publicProfile || credential.Skill != skillID || credential.SkillTitle != "Python QA" || credential.HolderName != "Ada Runtime" || credential.Score == nil || *credential.Score != 75 || !credential.Verified || len(credential.Integrity.Digest) != 64 || credential.VerificationURL != "http://localhost:3000/credentials/"+evidenceID {
		t.Fatalf("unexpected public credential %#v err=%v", credential, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE professional.user_skills SET is_visible=false WHERE id=$1::uuid`, userSkillID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.FindCredential(ctx, evidenceID, "fr"); err != ErrNotFound {
		t.Fatalf("credential for hidden skill visible: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE professional.user_skills SET is_visible=true WHERE id=$1::uuid`, userSkillID); err != nil {
		t.Fatal(err)
	}
	dashboard, err := NewPostgresDashboardRepository(pool, "http://localhost:3000").LoadDashboard(ctx, publicAccount, "fr")
	if err != nil || dashboard.Account.DisplayName != "Ada Runtime" || dashboard.Profile.Completion != 90 || dashboard.Counts.Skills != 1 || dashboard.Counts.VerifiedEvidence != 1 || len(dashboard.Skills) != 1 || dashboard.Skills[0].Title != "Python QA" {
		t.Fatalf("unexpected professional dashboard %#v err=%v", dashboard, err)
	}
}
