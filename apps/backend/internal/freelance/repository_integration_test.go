package freelance

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryFreelanceWorkflowIsTransactionalAndIdempotent(t *testing.T) {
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

	clientID, freelancerID := uuid.NewString(), uuid.NewString()
	missionKey, serviceKey, proposalKey := uuid.NewString(), uuid.NewString(), uuid.NewString()
	acceptKey, contractAcceptKey, milestoneKey, submitKey, reviewKey := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	missionTitle := "Mission workflow " + clientID[:8]
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.conversations WHERE created_by=$1::uuid AND title=$2`, clientID, missionTitle)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ($1,$2)`, clientID, freelancerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, clientID, freelancerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, clientID, freelancerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.freelance_contracts WHERE client_id=$1::uuid OR freelancer_id=$2::uuid`, clientID, freelancerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.freelance_missions WHERE client_id=$1::uuid`, clientID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.freelance_services WHERE freelancer_id=$1::uuid`, freelancerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, clientID, freelancerID)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES($1::uuid,'Client QA','active',true),($2::uuid,'Freelancer QA','active',true)`, clientID, freelancerID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	minimum, maximum := int64(10000), int64(30000)
	missionCommand := MissionCommand{ActorID: clientID, IdempotencyKey: missionKey, Title: missionTitle, Description: "Construire et livrer une preuve complète.", Currency: "USD", BudgetType: "fixed", Visibility: "public", BudgetMinMinor: &minimum, BudgetMaxMinor: &maximum}
	mission, err := repository.CreateMission(ctx, missionCommand)
	if err != nil || mission.PublicID == "" || mission.Reused {
		t.Fatalf("mission=%#v err=%v", mission, err)
	}
	replay, err := repository.CreateMission(ctx, missionCommand)
	if err != nil || !replay.Reused || replay.PublicID != mission.PublicID {
		t.Fatalf("mission replay=%#v err=%v", replay, err)
	}
	divergent := missionCommand
	divergent.Title = "Divergente"
	if _, err := repository.CreateMission(ctx, divergent); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected mission idempotency conflict, got %v", err)
	}

	service, err := repository.CreateService(ctx, ServiceCommand{ActorID: freelancerID, IdempotencyKey: serviceKey, Title: "Service QA", Description: "Service vérifiable", Tier: "basic", PackageTitle: "Essentiel", PriceMinor: 15000, Currency: "USD", DeliveryDays: 7, Revisions: 2, Deliverables: []string{"Code", "Documentation"}})
	if err != nil || service.PublicID == "" {
		t.Fatalf("service=%#v err=%v", service, err)
	}

	proposal, err := repository.UpsertProposal(ctx, ProposalCommand{ActorID: freelancerID, IdempotencyKey: proposalKey, MissionID: mission.PublicID, AmountMinor: 20000, DeliveryDays: 5, CoverLetter: "Je peux livrer ce projet."})
	if err != nil || proposal.PublicID == "" || proposal.Status != "submitted" {
		t.Fatalf("proposal=%#v err=%v", proposal, err)
	}
	if _, err := repository.UpsertProposal(ctx, ProposalCommand{ActorID: clientID, IdempotencyKey: uuid.NewString(), MissionID: mission.PublicID, AmountMinor: 20000, DeliveryDays: 5, CoverLetter: "Auto proposition"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("self proposal error=%v", err)
	}

	contract, err := repository.AcceptProposal(ctx, ResourceCommand{ActorID: clientID, IdempotencyKey: acceptKey, ResourceID: proposal.PublicID})
	if err != nil || contract.PublicID == "" || contract.Status != "pending_acceptance" {
		t.Fatalf("contract=%#v err=%v", contract, err)
	}
	accepted, err := repository.AcceptContract(ctx, ResourceCommand{ActorID: freelancerID, IdempotencyKey: contractAcceptKey, ResourceID: contract.PublicID})
	if err != nil || accepted.Status != "active" {
		t.Fatalf("accepted=%#v err=%v", accepted, err)
	}

	milestone, err := repository.CreateMilestone(ctx, MilestoneCommand{ActorID: clientID, IdempotencyKey: milestoneKey, ContractID: contract.PublicID, Title: "Livraison", Description: "Version finale", AmountMinor: 20000})
	if err != nil || milestone.Status != "pending" {
		t.Fatalf("milestone=%#v err=%v", milestone, err)
	}
	if _, err := repository.CreateMilestone(ctx, MilestoneCommand{ActorID: clientID, IdempotencyKey: uuid.NewString(), ContractID: contract.PublicID, Title: "Dépassement", AmountMinor: 1}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("allocation overflow error=%v", err)
	}

	submitted, err := repository.SubmitMilestone(ctx, SubmitCommand{ActorID: freelancerID, IdempotencyKey: submitKey, ContractID: contract.PublicID, MilestoneID: milestone.PublicID, DeliveryNote: "Livraison disponible.", DeliveryURL: "https://example.test/delivery"})
	if err != nil || submitted.Status != "submitted" {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	reviewed, err := repository.ReviewMilestone(ctx, ReviewCommand{ActorID: clientID, IdempotencyKey: reviewKey, ContractID: contract.PublicID, MilestoneID: milestone.PublicID, Action: "approve"})
	if err != nil || reviewed.Status != "approved" {
		t.Fatalf("reviewed=%#v err=%v", reviewed, err)
	}

	clientWorkspace, err := repository.Workspace(ctx, clientID, 1, 12)
	if err != nil || len(clientWorkspace.MyMissions) != 1 || len(clientWorkspace.ReceivedProposals) != 1 || clientWorkspace.ReceivedProposals[0].Freelancer == nil || len(clientWorkspace.Contracts) != 1 || clientWorkspace.Contracts[0].Status != "active" || len(clientWorkspace.Contracts[0].Milestones) != 1 || clientWorkspace.Contracts[0].Milestones[0].Status != "approved" {
		t.Fatalf("client workspace=%#v err=%v", clientWorkspace, err)
	}
	freelancerWorkspace, err := repository.Workspace(ctx, freelancerID, 1, 12)
	if err != nil || len(freelancerWorkspace.MyServices) != 1 || len(freelancerWorkspace.MyProposals) != 1 || len(freelancerWorkspace.Contracts) != 1 {
		t.Fatalf("freelancer workspace=%#v err=%v", freelancerWorkspace, err)
	}

	var outbox, audit, conversations int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ($1,$2)),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)),
(SELECT count(*) FROM professional.conversations WHERE created_by=$1::uuid AND title=$3)`, clientID, freelancerID, missionTitle).Scan(&outbox, &audit, &conversations); err != nil {
		t.Fatal(err)
	}
	if outbox != 8 || audit != 8 || conversations != 1 {
		t.Fatalf("outbox=%d audit=%d conversations=%d", outbox, audit, conversations)
	}
}
