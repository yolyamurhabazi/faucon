package impact

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryImpactWorkflowIsOwnedExplainableAndIdempotent(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ownerID := "da000000-0000-4000-8000-000000000010"
	outsiderID := "da000000-0000-4000-8000-000000000011"
	skillOne := "da000000-0000-4000-8000-000000000020"
	skillTwo := "da000000-0000-4000-8000-000000000021"
	userSkill := "da000000-0000-4000-8000-000000000030"
	evidenceID := "da000000-0000-4000-8000-000000000040"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='impact_goal' AND payload->>'actor_public_id' IN ($1,$2)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.professional_outcomes WHERE account_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.impact_goals WHERE account_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_evidences WHERE id=$1::uuid`, evidenceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.user_skills WHERE id=$1::uuid`, userSkill)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_translations WHERE skill_id IN ($1::uuid,$2::uuid)`, skillOne, skillTwo)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skills WHERE id IN ($1::uuid,$2::uuid)`, skillOne, skillTwo)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
	}
	cleanup()
	defer cleanup()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,email,display_name,status,contact_verified) VALUES($1::uuid,99007201,'impact-owner@example.test','Impact Owner','active',true),($2::uuid,99007202,'impact-outsider@example.test','Impact Outsider','active',true)`, ownerID, outsiderID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.skills(id,slug,active) VALUES($1::uuid,'impact-go-qa',true),($2::uuid,'impact-systems-qa',true)`, skillOne, skillTwo); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.skill_translations(skill_id,locale,title) VALUES($1::uuid,'fr','Go QA'),($2::uuid,'fr','Systèmes QA')`, skillOne, skillTwo); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.user_skills(id,account_id,skill_id,level,progress,status,is_visible) VALUES($1::uuid,$2::uuid,$3::uuid,1,50,'learning',true)`, userSkill, ownerID, skillOne); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.skill_evidences(id,account_id,skill_id,evidence_type,level,score,metadata,verified_at) VALUES($1::uuid,$2::uuid,$3::uuid,'project',1,60,'{}',CURRENT_TIMESTAMP)`, evidenceID, ownerID, skillTwo); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	createKey := uuid.NewString()
	command := CreateGoalCommand{ActorID: ownerID, IdempotencyKey: createKey, Locale: "fr", GoalType: "career_change", Title: "Devenir ingénieur Go", TargetRole: "Ingénieur Go", TargetCountry: "ZA", WorkArrangement: "remote", PreferredLanguage: "fr", Strategy: "remote", WeeklyHours: 8, Currency: "USD", SkillIDs: []string{skillOne, skillTwo}, InsightsEnabled: true}
	created, err := repository.CreateGoal(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	if created.Reused || created.Goal.PublicID == "" || len(created.Goal.Skills) != 2 || created.Goal.ActivePath == nil || len(created.Goal.ActivePath.Steps) < 3 || created.Goal.ProgressDetail.Score != created.Goal.Progress {
		t.Fatalf("created=%#v", created)
	}
	replayed, err := repository.CreateGoal(ctx, command)
	if err != nil || !replayed.Reused || replayed.Goal.PublicID != created.Goal.PublicID {
		t.Fatalf("replay=%#v err=%v", replayed, err)
	}
	command.Title = "Autre objectif"
	if _, err = repository.CreateGoal(ctx, command); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("divergent create err=%v", err)
	}
	if _, err = repository.FindGoal(ctx, outsiderID, created.Goal.PublicID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign goal err=%v", err)
	}
	step := created.Goal.ActivePath.Steps[0]
	updated, err := repository.UpdateStep(ctx, StepUpdateCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), PathID: created.Goal.ActivePath.PublicID, StepID: step.PublicID, Status: "completed", EvidenceID: evidenceID, Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Goal.ActivePath.Steps[0].Status != "completed" || updated.Goal.ActivePath.Steps[0].EvidencePublicID != evidenceID || updated.Goal.Progress <= created.Goal.Progress {
		t.Fatalf("updated=%#v", updated.Goal)
	}
	if _, err = repository.UpdateStep(ctx, StepUpdateCommand{ActorID: outsiderID, IdempotencyKey: uuid.NewString(), PathID: created.Goal.ActivePath.PublicID, StepID: step.PublicID, Status: "completed", Locale: "fr"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign step err=%v", err)
	}
	outcome, err := repository.AddOutcome(ctx, OutcomeCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), GoalID: created.Goal.PublicID, OutcomeType: "interview", Title: "Entretien technique", OccurredAt: "2026-10-17", Locale: "fr"})
	if err != nil || len(outcome.Goal.Outcomes) != 1 || outcome.Goal.Outcomes[0].VerificationStatus != "declared" {
		t.Fatalf("outcome=%#v err=%v", outcome, err)
	}
	regenerated, err := repository.RegeneratePath(ctx, ownerID, created.Goal.PublicID, uuid.NewString(), "fr")
	if err != nil || regenerated.Goal.ActivePath.Version != 2 {
		t.Fatalf("regenerated=%#v err=%v", regenerated, err)
	}
	workspace, err := repository.LoadWorkspace(ctx, ownerID, "fr", 1, 10)
	if err != nil || workspace.Pagination.Total != 1 || len(workspace.SkillCatalog) < 2 {
		t.Fatalf("workspace=%#v err=%v", workspace, err)
	}
	var audits, outbox int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='impact_goal')::int,(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='impact_goal' AND payload->>'actor_public_id'=$1::text)::int`, ownerID).Scan(&audits, &outbox); err != nil {
		t.Fatal(err)
	}
	if audits != 4 || outbox != 4 {
		t.Fatalf("audits=%d outbox=%d", audits, outbox)
	}
}
