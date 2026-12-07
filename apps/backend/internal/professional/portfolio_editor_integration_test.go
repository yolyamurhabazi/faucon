package professional

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresPortfolioEditorIsIdempotentAuditedAndProofPreserving(t *testing.T) {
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
	accountID, skillID := uuid.NewString(), uuid.NewString()
	profileKey, skillKey, visibilityKey := uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	var profileID string
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='professional_portfolio' AND payload->>'actor_public_id'=$1`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='professional_portfolio' AND actor_public_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, []string{profileKey, skillKey, visibilityKey})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_evidences WHERE account_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.user_skills WHERE account_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE account_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skill_translations WHERE skill_id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.skills WHERE id=$1::uuid`, skillID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,username,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, accountID, "portfolio-qa-"+suffix, "Portfolio QA"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skills(id,slug,active) VALUES($1::uuid,$2,true)`, skillID, "architecture-qa-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.skill_translations(skill_id,locale,title) VALUES($1::uuid,'fr','Architecture QA')`, skillID); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresPortfolioEditorRepository(pool, "http://localhost:3000")
	before, err := repository.LoadPortfolioEditor(ctx, accountID, "fr", true)
	if err != nil || before.Profile.Exists || before.Profile.Slug != "portfolio-qa-"+suffix || len(before.SkillCatalog) == 0 {
		t.Fatalf("before=%#v err=%v", before, err)
	}
	profileCommand := PortfolioUpdateCommand{ActorID: accountID, IdempotencyKey: profileKey, Slug: "portfolio-impact-" + suffix, ProfessionalTitle: "Architecte", Summary: "Preuves explicables", Availability: "open_to_both", Location: "Kinshasa", PreferredArrangement: "remote", PreferredCurrency: "USD", Public: true, AnalyticsConsent: true}
	created, err := repository.UpdatePortfolio(ctx, profileCommand)
	if err != nil || created.Reused || created.PublicID == "" {
		t.Fatalf("profile=%#v err=%v", created, err)
	}
	profileID = created.PublicID
	replayed, err := repository.UpdatePortfolio(ctx, profileCommand)
	if err != nil || !replayed.Reused || replayed.PublicID != profileID {
		t.Fatalf("profile replay=%#v err=%v", replayed, err)
	}
	divergent := profileCommand
	divergent.Summary = "Divergent"
	if _, err := repository.UpdatePortfolio(ctx, divergent); !errors.Is(err, ErrPortfolioIdempotency) {
		t.Fatalf("expected profile idempotency conflict, got %v", err)
	}
	skill, err := repository.AddPortfolioSkill(ctx, SkillAddCommand{ActorID: accountID, IdempotencyKey: skillKey, SkillID: skillID, Level: 2, Status: "learning"})
	if err != nil || skill.Status != "learning" {
		t.Fatalf("skill=%#v err=%v", skill, err)
	}
	hidden, err := repository.SetPortfolioSkillVisibility(ctx, SkillVisibilityCommand{ActorID: accountID, IdempotencyKey: visibilityKey, SkillID: skillID, Visible: false})
	if err != nil || hidden.Status != "hidden" {
		t.Fatalf("visibility=%#v err=%v", hidden, err)
	}
	after, err := repository.LoadPortfolioEditor(ctx, accountID, "fr", true)
	if err != nil || !after.Profile.Exists || after.Profile.PublicID != profileID || after.Profile.PublicURL != "http://localhost:3000/portfolio/portfolio-impact-"+suffix || len(after.Skills) != 1 || after.Skills[0].Visible || after.Skills[0].Progress != 25 || after.Skills[0].EvidenceCount != 1 {
		t.Fatalf("after=%#v err=%v", after, err)
	}
	var profiles, userSkills, evidences, audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM professional.profiles WHERE account_id=$1::uuid),(SELECT count(*) FROM professional.user_skills WHERE account_id=$1::uuid),(SELECT count(*) FROM professional.skill_evidences WHERE account_id=$1::uuid),(SELECT count(*) FROM platform.audit_events WHERE resource_type='professional_portfolio' AND actor_public_id=$1::uuid),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_portfolio' AND payload->>'actor_public_id'=$1::text)`, accountID).Scan(&profiles, &userSkills, &evidences, &audits, &events); err != nil {
		t.Fatal(err)
	}
	if profiles != 1 || userSkills != 1 || evidences != 1 || audits != 3 || events != 3 {
		t.Fatalf("counts profile=%d skill=%d evidence=%d audit=%d event=%d", profiles, userSkills, evidences, audits, events)
	}
}
