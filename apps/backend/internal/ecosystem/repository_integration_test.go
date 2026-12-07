package ecosystem

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryFiltersAndHidesEcosystemResources(t *testing.T) {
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

	ownerID, profileID, skillID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	startupID, memberID, startupJobID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	projectID, privateProjectID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.project_skills WHERE project_id=ANY($1::uuid[])`, []string{projectID, privateProjectID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.projects WHERE id=ANY($1::uuid[])`, []string{projectID, privateProjectID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_translations WHERE job_id=$1::uuid`, startupJobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.jobs WHERE id=$1::uuid`, startupJobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.startup_members WHERE id=$1::uuid`, memberID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.startups WHERE id=$1::uuid`, startupID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=$1::uuid`, profileID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_translations WHERE skill_id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skills WHERE id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, ownerID)
	}()

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts (id,display_name,status,contact_verified) VALUES ($1::uuid,'Ada Ecosystem','active',true)`, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.profiles (id,account_id,slug,professional_title,availability,is_public) VALUES ($1::uuid,$2::uuid,$3,'Développeuse analytique','open_to_both',true)`, profileID, ownerID, "ada-ecosystem-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skills (id,slug) VALUES ($1::uuid,$2)`, skillID, "qa-analytics-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_translations (skill_id,locale,title) VALUES ($1::uuid,'fr','Analyse QA')`, skillID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.startups (id,owner_id,slug,name,tagline,pitch,sector,stage,country,pitch_deck_path,pitch_visibility,traction,status) VALUES ($1::uuid,$2::uuid,$3,$4,'Mesurer les résultats','Construire une plateforme vérifiable','EdTech','mvp','ZA','private/deck.pdf','private','{"learners":42}'::jsonb,'published')`, startupID, ownerID, "impact-qa-"+suffix, "Impact QA "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.startup_members (id,startup_id,account_id,role,title,status) VALUES ($1::uuid,$2::uuid,$3::uuid,'owner','Fondatrice','active')`, memberID, startupID, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.jobs (id,creator_id,startup_id,slug,work_arrangement,payment_type,status) VALUES ($1::uuid,$2::uuid,$3::uuid,$4,'remote','negotiable','published')`, startupJobID, ownerID, startupID, "impact-job-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.job_translations (job_id,locale,title,summary) VALUES ($1::uuid,'fr','Ingénieure impact QA','Construire des preuves de progression')`, startupJobID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.projects (id,owner_id,slug,title,summary,description,visibility,status,looking_for_collaborators) VALUES ($1::uuid,$2::uuid,$3,'Tableau analytique QA','Analyse Python','Projet de mesure','public','published',true),($4::uuid,$2::uuid,$5,'Projet privé QA','Secret','Ne jamais exposer','private','published',false)`, projectID, ownerID, "analytics-project-"+suffix, privateProjectID, "private-project-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.project_skills (project_id,skill_id,importance,target_level,weight) VALUES ($1::uuid,$2::uuid,'related',2,4)`, projectID, skillID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://localhost:3000")
	projects, err := repository.ListProjects(ctx, ProjectQuery{Search: "Python", Skill: "qa-analytics-" + suffix, Origin: "freelance", Collaborators: true, Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if projects.Page.Total != 1 || len(projects.Items) != 1 || projects.Items[0].PublicID != projectID || projects.Items[0].Origin != "freelance" || len(projects.Items[0].Skills) != 1 || projects.Items[0].Skills[0].Title != "Analyse QA" {
		t.Fatalf("unexpected projects %#v", projects)
	}
	project, err := repository.FindProject(ctx, "analytics-project-"+suffix, "fr")
	if err != nil || project.URL != "http://localhost:3000/projects/analytics-project-"+suffix || project.Owner.PortfolioSlug == "" {
		t.Fatalf("unexpected project %#v err=%v", project, err)
	}
	if _, err := repository.FindProject(ctx, "private-project-"+suffix, "fr"); err != ErrNotFound {
		t.Fatalf("private project visible: %v", err)
	}

	startups, err := repository.ListStartups(ctx, StartupQuery{Search: suffix, Sector: "EdTech", Stage: "mvp", Country: "za", Sort: "title"})
	if err != nil {
		t.Fatal(err)
	}
	if startups.Page.Total != 1 || len(startups.Items) != 1 || startups.Items[0].PublicID != startupID || startups.Items[0].Metrics.Members != 1 || startups.Items[0].Metrics.OpenJobs != 1 || startups.Items[0].Metrics.Opportunities != 1 {
		t.Fatalf("unexpected startups %#v", startups)
	}
	startup, err := repository.FindStartup(ctx, "impact-qa-"+suffix, "fr")
	if err != nil || len(startup.Members) != 1 || startup.Members[0].Title != "Fondatrice" || startup.PitchDeck != "" || startup.Traction["learners"] != float64(42) || len(startup.Jobs) != 1 || startup.Jobs[0].PublicID != startupJobID || startup.Jobs[0].Title != "Ingénieure impact QA" {
		t.Fatalf("unexpected startup %#v err=%v", startup, err)
	}
}
