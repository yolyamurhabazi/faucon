package career

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryFiltersAndHidesJobs(t *testing.T) {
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
	ownerID, profileID, skillID, categoryID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	jobID, privateID, draftID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_skills WHERE job_id=ANY($1::uuid[])`, []string{jobID, privateID, draftID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_translations WHERE job_id=ANY($1::uuid[])`, []string{jobID, privateID, draftID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.jobs WHERE id=ANY($1::uuid[])`, []string{jobID, privateID, draftID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_category_translations WHERE category_id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=$1::uuid`, profileID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_translations WHERE skill_id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skills WHERE id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, ownerID)
	}()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES($1::uuid,'Recruiter QA','active',true)`, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.profiles(id,account_id,slug,professional_title,availability,is_public) VALUES($1::uuid,$2::uuid,$3,'Responsable talents','unavailable',true)`, profileID, ownerID, "recruiter-qa-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.skills(id,slug) VALUES($1::uuid,$2)`, skillID, "go-qa-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.skill_translations(skill_id,locale,title) VALUES($1::uuid,'fr','Go vérifié QA')`, skillID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.job_categories(id,active) VALUES($1::uuid,true)`, categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.job_category_translations(category_id,locale,title) VALUES($1::uuid,'fr','Technologie QA')`, categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.jobs(id,creator_id,category_id,slug,work_arrangement,payment_type,min_salary_minor,max_salary_minor,currency,payment_period,status,is_private,hiring_count) VALUES
		($1::uuid,$2::uuid,$3::uuid,$4,'remote','range',100000,200000,'USD','month','published',false,2),
		($5::uuid,$2::uuid,$3::uuid,$6,'remote','negotiable',NULL,NULL,'USD','month','published',true,1),
		($7::uuid,$2::uuid,$3::uuid,$8,'remote','negotiable',NULL,NULL,'USD','month','draft',false,1)`, jobID, ownerID, categoryID, "go-developer-"+suffix, privateID, "private-job-"+suffix, draftID, "draft-job-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.job_translations(job_id,locale,title,summary,description) VALUES
		($1::uuid,'fr','Développeur Go QA','Construire une API Go vérifiée','Description publique'),
		($2::uuid,'fr','Emploi privé QA','Secret','Secret'),($3::uuid,'fr','Brouillon QA','Brouillon','Brouillon')`, jobID, privateID, draftID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.job_skills(job_id,skill_id,importance,target_level,weight) VALUES($1::uuid,$2::uuid,'required',3,5)`, jobID, skillID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://localhost:3000")
	page, err := repository.ListJobs(ctx, Query{Search: "API Go", Skill: "go-qa-" + suffix, Category: "Technologie QA", WorkArrangement: "remote", PaymentType: "range", Sort: "salary", Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != jobID || len(page.Items[0].Skills) != 1 || page.Items[0].Skills[0].Title != "Go vérifié QA" || page.Items[0].Salary.MinMinor == nil || *page.Items[0].Salary.MinMinor != 100000 {
		t.Fatalf("unexpected page %#v", page)
	}
	job, err := repository.FindJob(ctx, "go-developer-"+suffix, "fr")
	if err != nil || job.URL != "http://localhost:3000/jobs/go-developer-"+suffix || job.Creator.PortfolioSlug == "" || job.Category == nil || job.Category.Title != "Technologie QA" {
		t.Fatalf("unexpected job %#v err=%v", job, err)
	}
	if _, err = repository.FindJob(ctx, "private-job-"+suffix, "fr"); err != ErrNotFound {
		t.Fatalf("private job visible: %v", err)
	}
	if _, err = repository.FindJob(ctx, "draft-job-"+suffix, "fr"); err != ErrNotFound {
		t.Fatalf("draft job visible: %v", err)
	}
}

func TestPostgresRepositoryRunsJobApplicationPipeline(t *testing.T) {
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

	ownerID, applicantID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	applicantProfileID, jobID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	jobSlug := "pipeline-job-" + suffix
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_interviews WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id=$1::uuid)`, jobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_application_events WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id=$1::uuid)`, jobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_applications WHERE job_id=$1::uuid`, jobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.job_translations WHERE job_id=$1::uuid`, jobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.jobs WHERE id=$1::uuid`, jobID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=$1::uuid`, applicantProfileID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{ownerID, applicantID, outsiderID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES
		($1::uuid,'Recruiter Pipeline','active',true),($2::uuid,'Candidate Pipeline','active',true),($3::uuid,'Outsider Pipeline','active',true)`, ownerID, applicantID, outsiderID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.profiles(id,account_id,slug,professional_title,availability,is_public) VALUES($1::uuid,$2::uuid,$3,'Ingénieure QA','open_to_both',true)`, applicantProfileID, applicantID, "candidate-pipeline-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.jobs(id,creator_id,slug,hiring_end_at,status,is_private,work_arrangement,payment_type) VALUES($1::uuid,$2::uuid,$3,CURRENT_TIMESTAMP+INTERVAL '7 days','published',false,'remote','negotiable')`, jobID, ownerID, jobSlug); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.job_translations(job_id,locale,title,summary) VALUES($1::uuid,'fr','Ingénieure pipeline QA','Tester un pipeline concurrent')`, jobID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://localhost:3000")
	contextView, err := repository.GetApplicationContext(ctx, applicantID, jobSlug, "fr")
	if err != nil || !contextView.CanApply || contextView.Application != nil {
		t.Fatalf("unexpected application context %#v err=%v", contextView, err)
	}
	if _, err := repository.SubmitApplication(ctx, SubmitApplicationCommand{JobIdentifier: jobSlug, ApplicantID: ownerID, SubmissionKey: uuid.NewString()}, "fr"); err != ErrOwnJob {
		t.Fatalf("owner application error=%v", err)
	}
	key := uuid.NewString()
	created, err := repository.SubmitApplication(ctx, SubmitApplicationCommand{JobIdentifier: jobSlug, ApplicantID: applicantID, SubmissionKey: key, CoverLetter: "Je souhaite contribuer."}, "fr")
	if err != nil || created.Reused || created.Application.Status != "received" || created.Application.Version != 1 {
		t.Fatalf("unexpected created application %#v err=%v", created, err)
	}
	replayed, err := repository.SubmitApplication(ctx, SubmitApplicationCommand{JobIdentifier: jobSlug, ApplicantID: applicantID, SubmissionKey: key, CoverLetter: "Texte rejoué"}, "fr")
	if err != nil || !replayed.Reused || replayed.Application.PublicID != created.Application.PublicID || replayed.Application.CoverLetter != "Je souhaite contribuer." {
		t.Fatalf("unexpected idempotent replay %#v err=%v", replayed, err)
	}
	if _, err := repository.SubmitApplication(ctx, SubmitApplicationCommand{JobIdentifier: jobSlug, ApplicantID: applicantID, SubmissionKey: uuid.NewString()}, "fr"); err != ErrAlreadyApplied {
		t.Fatalf("duplicate application error=%v", err)
	}
	if _, err := repository.ListRecruiterApplications(ctx, outsiderID, jobSlug, ApplicationQuery{Locale: "fr"}); err != ErrApplicationDenied {
		t.Fatalf("outsider recruiter access error=%v", err)
	}
	updated, err := repository.UpdatePipeline(ctx, PipelineCommand{JobIdentifier: jobSlug, ApplicationID: created.Application.PublicID, ActorID: ownerID, Status: "shortlisted", Note: "Profil pertinent", Version: 1, PrivateNotes: stringPointer("Entretien prioritaire")}, "fr")
	if err != nil || updated.Status != "shortlisted" || updated.Version != 2 || updated.PrivateNotes != "Entretien prioritaire" || updated.Applicant == nil || updated.Applicant.PublicID != applicantID {
		t.Fatalf("unexpected pipeline update %#v err=%v", updated, err)
	}
	if _, err := repository.UpdatePipeline(ctx, PipelineCommand{JobIdentifier: jobSlug, ApplicationID: created.Application.PublicID, ActorID: ownerID, Status: "rejected", Version: 1}, "fr"); err != ErrVersionConflict {
		t.Fatalf("stale pipeline update error=%v", err)
	}
	interviewed, err := repository.ScheduleInterview(ctx, InterviewCommand{JobIdentifier: jobSlug, ApplicationID: created.Application.PublicID, ActorID: ownerID, ScheduledAt: time.Now().Add(24 * time.Hour), Duration: 45, Mode: "video", MeetingURL: "https://meet.example.test/qa", CandidateNote: "Préparer un exemple", PrivateNote: "Évaluer la communication", Version: 2}, "fr")
	if err != nil || interviewed.Status != "interview" || interviewed.Version != 3 || len(interviewed.Interviews) != 1 || interviewed.Interviews[0].PrivateNote != "Évaluer la communication" {
		t.Fatalf("unexpected interview %#v err=%v", interviewed, err)
	}
	applicantPage, err := repository.ListApplicantApplications(ctx, applicantID, ApplicationQuery{Status: "interview", Search: "pipeline", Locale: "fr"})
	if err != nil || applicantPage.Page.Total != 1 || len(applicantPage.Items) != 1 || applicantPage.Items[0].PrivateNotes != "" || applicantPage.Items[0].Applicant != nil || applicantPage.Items[0].Interviews[0].PrivateNote != "" {
		t.Fatalf("applicant privacy failure %#v err=%v", applicantPage, err)
	}
	withdrawn, err := repository.WithdrawApplication(ctx, applicantID, created.Application.PublicID, 3, "fr")
	if err != nil || withdrawn.Status != "withdrawn" || withdrawn.Version != 4 {
		t.Fatalf("unexpected withdrawal %#v err=%v", withdrawn, err)
	}
	resubmitted, err := repository.SubmitApplication(ctx, SubmitApplicationCommand{JobIdentifier: jobSlug, ApplicantID: applicantID, SubmissionKey: uuid.NewString(), CoverLetter: "Nouvelle candidature"}, "fr")
	if err != nil || resubmitted.Reused || resubmitted.Application.Status != "received" || resubmitted.Application.Version != 5 {
		t.Fatalf("unexpected resubmission %#v err=%v", resubmitted, err)
	}
}

func stringPointer(value string) *string { return &value }
