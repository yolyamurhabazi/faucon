package freelance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Workspace(ctx context.Context, actorID string, page, perPage int) (Workspace, error) {
	page, perPage = bounded(page, 1, 100000, 1), bounded(perPage, 1, 48, 12)
	workspace := Workspace{Missions: []Mission{}, MyMissions: []Mission{}, MyServices: []Service{}, MyProposals: []Proposal{}, ReceivedProposals: []Proposal{}, Contracts: []Contract{}}

	rows, err := repository.pool.Query(ctx, missionSelect+`
WHERE mission.status='published' AND mission.deleted_at IS NULL
  AND (mission.visibility='public' OR mission.client_id=$1::uuid)
  AND NOT EXISTS (SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=mission.client_id) OR (block.blocker_id=mission.client_id AND block.blocked_id=$1::uuid))
ORDER BY mission.created_at DESC,mission.id DESC LIMIT $2 OFFSET $3`, actorID, perPage, (page-1)*perPage)
	if err != nil {
		return workspace, fmt.Errorf("list freelance missions: %w", err)
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		mission, count, scanErr := scanMission(rows, actorID)
		if scanErr != nil {
			return workspace, scanErr
		}
		total = count
		workspace.Missions = append(workspace.Missions, mission)
	}
	if err := rows.Err(); err != nil {
		return workspace, err
	}
	lastPage := int(math.Ceil(float64(total) / float64(perPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	workspace.Pagination = PageMeta{CurrentPage: page, LastPage: lastPage, PerPage: perPage, Total: total}

	rows, err = repository.pool.Query(ctx, missionSelect+` WHERE mission.client_id=$1::uuid AND mission.deleted_at IS NULL ORDER BY mission.created_at DESC,mission.id DESC`, actorID)
	if err != nil {
		return workspace, err
	}
	for rows.Next() {
		mission, _, scanErr := scanMission(rows, actorID)
		if scanErr != nil {
			rows.Close()
			return workspace, scanErr
		}
		workspace.MyMissions = append(workspace.MyMissions, mission)
	}
	rows.Close()

	if err := repository.loadServices(ctx, actorID, &workspace); err != nil {
		return workspace, err
	}
	if err := repository.loadProposals(ctx, actorID, &workspace); err != nil {
		return workspace, err
	}
	if err := repository.loadContracts(ctx, actorID, &workspace); err != nil {
		return workspace, err
	}
	return workspace, nil
}

const missionSelect = `SELECT mission.id::text,mission.slug,mission.title,mission.description,client.id::text,client.display_name,
COALESCE(profile.avatar_path,''),mission.budget_min_minor,mission.budget_max_minor,mission.currency,mission.budget_type,
COALESCE(mission.deadline::text,''),mission.visibility,mission.status,
(SELECT count(*)::int FROM professional.freelance_proposals proposal WHERE proposal.mission_id=mission.id),mission.created_at,count(*) OVER ()
FROM professional.freelance_missions mission JOIN identity.accounts client ON client.id=mission.client_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=client.id`

type rowScanner interface{ Scan(...any) error }

func scanMission(row rowScanner, actorID string) (Mission, int, error) {
	var mission Mission
	var minimum, maximum *int64
	var currency string
	var created time.Time
	var total int
	if err := row.Scan(&mission.PublicID, &mission.Slug, &mission.Title, &mission.Description, &mission.Client.PublicID, &mission.Client.Name,
		&mission.Client.AvatarPath, &minimum, &maximum, &currency, &mission.BudgetType, &mission.Deadline, &mission.Visibility, &mission.Status,
		&mission.ProposalsCount, &created, &total); err != nil {
		return mission, 0, fmt.Errorf("scan freelance mission: %w", err)
	}
	mission.Mine = mission.Client.PublicID == actorID
	if minimum != nil {
		value := money(*minimum, currency)
		mission.BudgetMin = &value
	}
	if maximum != nil {
		value := money(*maximum, currency)
		mission.BudgetMax = &value
	}
	mission.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	return mission, total, nil
}

func (repository *PostgresRepository) loadServices(ctx context.Context, actorID string, workspace *Workspace) error {
	rows, err := repository.pool.Query(ctx, `SELECT service.id::text,service.slug,service.title,service.description,COALESCE(service.cover_path,''),service.status,service.created_at
FROM professional.freelance_services service WHERE service.freelancer_id=$1::uuid AND service.deleted_at IS NULL ORDER BY service.created_at DESC,service.id DESC`, actorID)
	if err != nil {
		return fmt.Errorf("list freelance services: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var service Service
		var created time.Time
		if err := rows.Scan(&service.PublicID, &service.Slug, &service.Title, &service.Description, &service.CoverPath, &service.Status, &created); err != nil {
			return err
		}
		service.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		service.Packages = []ServicePackage{}
		packageRows, err := repository.pool.Query(ctx, `SELECT package.id::text,package.tier,package.title,COALESCE(package.description,''),package.price_minor,package.currency,
package.delivery_days,package.revisions,package.deliverables FROM professional.freelance_service_packages package WHERE package.service_id=$1::uuid
ORDER BY CASE package.tier WHEN 'basic' THEN 1 WHEN 'standard' THEN 2 ELSE 3 END`, service.PublicID)
		if err != nil {
			return err
		}
		for packageRows.Next() {
			var item ServicePackage
			var amount int64
			var currency string
			var deliverables []byte
			if err := packageRows.Scan(&item.PublicID, &item.Tier, &item.Title, &item.Description, &amount, &currency, &item.DeliveryDays, &item.Revisions, &deliverables); err != nil {
				packageRows.Close()
				return err
			}
			item.Price = money(amount, currency)
			_ = json.Unmarshal(deliverables, &item.Deliverables)
			if item.Deliverables == nil {
				item.Deliverables = []string{}
			}
			service.Packages = append(service.Packages, item)
		}
		packageRows.Close()
		workspace.MyServices = append(workspace.MyServices, service)
	}
	return rows.Err()
}

func (repository *PostgresRepository) loadProposals(ctx context.Context, actorID string, workspace *Workspace) error {
	rows, err := repository.pool.Query(ctx, `SELECT proposal.id::text,mission.id::text,mission.title,proposal.amount_minor,proposal.currency,proposal.delivery_days,
proposal.cover_letter,proposal.status,proposal.created_at FROM professional.freelance_proposals proposal
JOIN professional.freelance_missions mission ON mission.id=proposal.mission_id WHERE proposal.freelancer_id=$1::uuid ORDER BY proposal.created_at DESC,proposal.id DESC`, actorID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item Proposal
		var amount int64
		var currency string
		var created time.Time
		if err := rows.Scan(&item.PublicID, &item.Mission.PublicID, &item.Mission.Title, &amount, &currency, &item.DeliveryDays, &item.CoverLetter, &item.Status, &created); err != nil {
			return err
		}
		item.Amount, item.CreatedAt = money(amount, currency), created.UTC().Format(time.RFC3339Nano)
		workspace.MyProposals = append(workspace.MyProposals, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	received, err := repository.pool.Query(ctx, `SELECT proposal.id::text,mission.id::text,mission.title,proposal.amount_minor,proposal.currency,proposal.delivery_days,
proposal.cover_letter,proposal.status,proposal.created_at,freelancer.id::text,freelancer.display_name,COALESCE(profile.avatar_path,'')
FROM professional.freelance_proposals proposal JOIN professional.freelance_missions mission ON mission.id=proposal.mission_id
JOIN identity.accounts freelancer ON freelancer.id=proposal.freelancer_id LEFT JOIN identity.account_profiles profile ON profile.account_id=freelancer.id
WHERE mission.client_id=$1::uuid ORDER BY proposal.created_at DESC,proposal.id DESC`, actorID)
	if err != nil {
		return err
	}
	defer received.Close()
	for received.Next() {
		var item Proposal
		var amount int64
		var currency string
		var created time.Time
		var freelancer Party
		if err := received.Scan(&item.PublicID, &item.Mission.PublicID, &item.Mission.Title, &amount, &currency, &item.DeliveryDays, &item.CoverLetter,
			&item.Status, &created, &freelancer.PublicID, &freelancer.Name, &freelancer.AvatarPath); err != nil {
			return err
		}
		item.Amount, item.CreatedAt, item.Freelancer = money(amount, currency), created.UTC().Format(time.RFC3339Nano), &freelancer
		workspace.ReceivedProposals = append(workspace.ReceivedProposals, item)
	}
	return received.Err()
}

func (repository *PostgresRepository) loadContracts(ctx context.Context, actorID string, workspace *Workspace) error {
	rows, err := repository.pool.Query(ctx, `SELECT contract.id::text,contract.status,contract.total_minor,contract.currency,
client.id::text,client.display_name,COALESCE(client_profile.avatar_path,''),freelancer.id::text,freelancer.display_name,COALESCE(freelancer_profile.avatar_path,''),
COALESCE(mission.title,service.title,''),contract.created_at
FROM professional.freelance_contracts contract JOIN identity.accounts client ON client.id=contract.client_id
JOIN identity.accounts freelancer ON freelancer.id=contract.freelancer_id
LEFT JOIN identity.account_profiles client_profile ON client_profile.account_id=client.id
LEFT JOIN identity.account_profiles freelancer_profile ON freelancer_profile.account_id=freelancer.id
LEFT JOIN professional.freelance_missions mission ON mission.id=contract.mission_id
LEFT JOIN professional.freelance_services service ON service.id=contract.service_id
WHERE (contract.client_id=$1::uuid OR contract.freelancer_id=$1::uuid) AND contract.deleted_at IS NULL ORDER BY contract.created_at DESC,contract.id DESC`, actorID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item Contract
		var amount int64
		var currency string
		var created time.Time
		if err := rows.Scan(&item.PublicID, &item.Status, &amount, &currency, &item.Client.PublicID, &item.Client.Name, &item.Client.AvatarPath,
			&item.Freelancer.PublicID, &item.Freelancer.Name, &item.Freelancer.AvatarPath, &item.Subject, &created); err != nil {
			return err
		}
		item.Total, item.CreatedAt = money(amount, currency), created.UTC().Format(time.RFC3339Nano)
		if item.Client.PublicID == actorID {
			item.ViewerRole = "client"
		} else {
			item.ViewerRole = "freelancer"
		}
		item.Milestones = []Milestone{}
		milestoneRows, err := repository.pool.Query(ctx, `SELECT id::text,title,COALESCE(description,''),amount_minor,COALESCE(due_date::text,''),status,
COALESCE(delivery_note,''),COALESCE(delivery_url,''),COALESCE(submitted_at::text,''),COALESCE(approved_at::text,'')
FROM professional.freelance_milestones WHERE contract_id=$1::uuid ORDER BY created_at,id`, item.PublicID)
		if err != nil {
			return err
		}
		for milestoneRows.Next() {
			var milestone Milestone
			var milestoneAmount int64
			if err := milestoneRows.Scan(&milestone.PublicID, &milestone.Title, &milestone.Description, &milestoneAmount, &milestone.DueDate, &milestone.Status,
				&milestone.DeliveryNote, &milestone.DeliveryURL, &milestone.SubmittedAt, &milestone.ApprovedAt); err != nil {
				milestoneRows.Close()
				return err
			}
			milestone.Amount = money(milestoneAmount, currency)
			item.Milestones = append(item.Milestones, milestone)
		}
		milestoneRows.Close()
		workspace.Contracts = append(workspace.Contracts, item)
	}
	return rows.Err()
}

func (repository *PostgresRepository) CreateMission(ctx context.Context, command MissionCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.mission.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		id := uuid.NewString()
		slug := slug(command.Title, id)
		_, err := tx.Exec(ctx, `INSERT INTO professional.freelance_missions(id,client_id,slug,title,description,budget_min_minor,budget_max_minor,currency,budget_type,deadline,visibility,status)
VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,'')::date,$11,'published')`, id, command.ActorID, slug, command.Title, command.Description,
			command.BudgetMinMinor, command.BudgetMaxMinor, command.Currency, command.BudgetType, command.Deadline, command.Visibility)
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.mission.created", "freelance_mission", id, map[string]any{"visibility": command.Visibility}, "FreelanceMissionCreated"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "mission", PublicID: id, Status: "published"}, nil
	})
}

func (repository *PostgresRepository) CreateService(ctx context.Context, command ServiceCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.service.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		id, packageID := uuid.NewString(), uuid.NewString()
		_, err := tx.Exec(ctx, `INSERT INTO professional.freelance_services(id,freelancer_id,slug,title,description,cover_path,status)
VALUES($1::uuid,$2::uuid,$3,$4,$5,NULLIF($6,''),'published')`, id, command.ActorID, slug(command.Title, id), command.Title, command.Description, command.CoverPath)
		if err != nil {
			return MutationResult{}, err
		}
		deliverables, _ := json.Marshal(command.Deliverables)
		_, err = tx.Exec(ctx, `INSERT INTO professional.freelance_service_packages(id,service_id,tier,title,description,price_minor,currency,delivery_days,revisions,deliverables)
VALUES($1::uuid,$2::uuid,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10::jsonb)`, packageID, id, command.Tier, command.PackageTitle, command.PackageDescription,
			command.PriceMinor, command.Currency, command.DeliveryDays, command.Revisions, deliverables)
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.service.created", "freelance_service", id, map[string]any{"tier": command.Tier}, "FreelanceServiceCreated"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "service", PublicID: id, Status: "published"}, nil
	})
}

func (repository *PostgresRepository) UpsertProposal(ctx context.Context, command ProposalCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.proposal.submit", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var missionInternal, clientID, currency, status string
		if err := tx.QueryRow(ctx, `SELECT id::text,client_id::text,currency,status FROM professional.freelance_missions WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.MissionID).Scan(&missionInternal, &clientID, &currency, &status); err != nil {
			if err == pgx.ErrNoRows {
				return MutationResult{}, ErrNotFound
			}
			return MutationResult{}, err
		}
		if clientID == command.ActorID {
			return MutationResult{}, ErrForbidden
		}
		if status != "published" {
			return MutationResult{}, ErrInvalidState
		}
		var id, existingStatus string
		err := tx.QueryRow(ctx, `SELECT id::text,status FROM professional.freelance_proposals WHERE mission_id=$1::uuid AND freelancer_id=$2::uuid FOR UPDATE`, missionInternal, command.ActorID).Scan(&id, &existingStatus)
		if err == pgx.ErrNoRows {
			id = uuid.NewString()
			_, err = tx.Exec(ctx, `INSERT INTO professional.freelance_proposals(id,mission_id,freelancer_id,amount_minor,currency,delivery_days,cover_letter,status)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,'submitted')`, id, missionInternal, command.ActorID, command.AmountMinor, currency, command.DeliveryDays, command.CoverLetter)
		} else if err == nil {
			if existingStatus != "submitted" && existingStatus != "shortlisted" {
				return MutationResult{}, ErrInvalidState
			}
			_, err = tx.Exec(ctx, `UPDATE professional.freelance_proposals SET amount_minor=$3,currency=$4,delivery_days=$5,cover_letter=$6,status='submitted',updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND freelancer_id=$2::uuid`, id, command.ActorID, command.AmountMinor, currency, command.DeliveryDays, command.CoverLetter)
		}
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.proposal.submitted", "freelance_proposal", id, map[string]any{"mission_public_id": command.MissionID}, "FreelanceProposalSubmitted"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "proposal", PublicID: id, Status: "submitted"}, nil
	})
}

func (repository *PostgresRepository) AcceptProposal(ctx context.Context, command ResourceCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.proposal.accept", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var proposalID, missionID, freelancerID, proposalStatus, missionStatus, title, description, currency string
		var amount int64
		err := tx.QueryRow(ctx, `SELECT proposal.id::text,mission.id::text,proposal.freelancer_id::text,proposal.status,mission.status,mission.title,mission.description,proposal.currency,proposal.amount_minor
FROM professional.freelance_proposals proposal JOIN professional.freelance_missions mission ON mission.id=proposal.mission_id
WHERE proposal.id=$1::uuid AND mission.client_id=$2::uuid AND mission.deleted_at IS NULL FOR UPDATE OF proposal,mission`, command.ResourceID, command.ActorID).
			Scan(&proposalID, &missionID, &freelancerID, &proposalStatus, &missionStatus, &title, &description, &currency, &amount)
		if err == pgx.ErrNoRows {
			return MutationResult{}, ErrNotFound
		}
		if err != nil {
			return MutationResult{}, err
		}
		if proposalStatus != "submitted" || missionStatus != "published" {
			return MutationResult{}, ErrInvalidState
		}
		contractID := uuid.NewString()
		commission := amount / 10
		_, err = tx.Exec(ctx, `INSERT INTO professional.freelance_contracts(id,client_id,freelancer_id,mission_id,terms,total_minor,commission_minor,currency,status,client_accepted_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8,'pending_acceptance',CURRENT_TIMESTAMP)`, contractID, command.ActorID, freelancerID, missionID, description, amount, commission, currency)
		if err != nil {
			return MutationResult{}, ErrInvalidState
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.freelance_proposals SET status=CASE WHEN id=$1::uuid THEN 'accepted' ELSE 'rejected' END,updated_at=CURRENT_TIMESTAMP
WHERE mission_id=$2::uuid AND status IN ('submitted','shortlisted')`, proposalID, missionID); err != nil {
			return MutationResult{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.freelance_missions SET status='awarded',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, missionID); err != nil {
			return MutationResult{}, err
		}
		conversationID, messageID := uuid.NewString(), uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO professional.conversations(id,type,title,created_by) VALUES($1::uuid,'group',$2,$3::uuid)`, conversationID, title, command.ActorID); err != nil {
			return MutationResult{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO professional.conversation_participants(conversation_id,account_id,role) VALUES($1::uuid,$2::uuid,'owner'),($1::uuid,$3::uuid,'member')`, conversationID, command.ActorID, freelancerID); err != nil {
			return MutationResult{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO professional.messages(id,conversation_id,type,body) VALUES($1::uuid,$2::uuid,'system','Contract created. Both parties must accept before work begins.')`, messageID, conversationID); err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.contract.created", "freelance_contract", contractID, map[string]any{"mission_public_id": missionID}, "FreelanceContractCreated"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "contract", PublicID: contractID, Status: "pending_acceptance"}, nil
	})
}

func (repository *PostgresRepository) AcceptContract(ctx context.Context, command ResourceCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.contract.accept", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var clientID, freelancerID, status string
		var clientAccepted, freelancerAccepted *time.Time
		err := tx.QueryRow(ctx, `SELECT client_id::text,freelancer_id::text,status,client_accepted_at,freelancer_accepted_at FROM professional.freelance_contracts
WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.ResourceID).Scan(&clientID, &freelancerID, &status, &clientAccepted, &freelancerAccepted)
		if err == pgx.ErrNoRows {
			return MutationResult{}, ErrNotFound
		}
		if err != nil {
			return MutationResult{}, err
		}
		if command.ActorID != clientID && command.ActorID != freelancerID {
			return MutationResult{}, ErrForbidden
		}
		if status != "pending_acceptance" && status != "active" {
			return MutationResult{}, ErrInvalidState
		}
		if command.ActorID == clientID {
			_, err = tx.Exec(ctx, `UPDATE professional.freelance_contracts SET client_accepted_at=COALESCE(client_accepted_at,CURRENT_TIMESTAMP),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ResourceID)
			clientAccepted = timePointer()
		} else {
			_, err = tx.Exec(ctx, `UPDATE professional.freelance_contracts SET freelancer_accepted_at=COALESCE(freelancer_accepted_at,CURRENT_TIMESTAMP),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ResourceID)
			freelancerAccepted = timePointer()
		}
		if err != nil {
			return MutationResult{}, err
		}
		if clientAccepted != nil && freelancerAccepted != nil {
			status = "active"
			_, err = tx.Exec(ctx, `UPDATE professional.freelance_contracts SET status='active',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ResourceID)
		}
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.contract.accepted", "freelance_contract", command.ResourceID, map[string]any{"status": status}, "FreelanceContractAccepted"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "contract", PublicID: command.ResourceID, Status: status}, nil
	})
}

func (repository *PostgresRepository) CreateMilestone(ctx context.Context, command MilestoneCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.milestone.create", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var clientID, freelancerID, currency, status string
		var total, allocated int64
		err := tx.QueryRow(ctx, `SELECT client_id::text,freelancer_id::text,currency,status,total_minor,
COALESCE((SELECT sum(amount_minor) FROM professional.freelance_milestones WHERE contract_id=contract.id),0)
FROM professional.freelance_contracts contract WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.ContractID).
			Scan(&clientID, &freelancerID, &currency, &status, &total, &allocated)
		if err == pgx.ErrNoRows {
			return MutationResult{}, ErrNotFound
		}
		if err != nil {
			return MutationResult{}, err
		}
		if command.ActorID != clientID && command.ActorID != freelancerID {
			return MutationResult{}, ErrForbidden
		}
		if status != "pending_acceptance" && status != "active" {
			return MutationResult{}, ErrInvalidState
		}
		if command.AmountMinor <= 0 || allocated+command.AmountMinor > total {
			return MutationResult{}, ErrInvalidState
		}
		id := uuid.NewString()
		_, err = tx.Exec(ctx, `INSERT INTO professional.freelance_milestones(id,contract_id,title,description,amount_minor,due_date,status)
VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),$5,NULLIF($6,'')::date,'pending')`, id, command.ContractID, command.Title, command.Description, command.AmountMinor, command.DueDate)
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.milestone.created", "freelance_milestone", id, map[string]any{"contract_public_id": command.ContractID, "currency": currency}, "FreelanceMilestoneCreated"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "milestone", PublicID: id, Status: "pending"}, nil
	})
}

func (repository *PostgresRepository) SubmitMilestone(ctx context.Context, command SubmitCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.milestone.submit", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var status string
		err := tx.QueryRow(ctx, `SELECT milestone.status FROM professional.freelance_milestones milestone JOIN professional.freelance_contracts contract ON contract.id=milestone.contract_id
WHERE milestone.id=$1::uuid AND contract.id=$2::uuid AND contract.freelancer_id=$3::uuid AND contract.status='active' FOR UPDATE OF milestone`, command.MilestoneID, command.ContractID, command.ActorID).Scan(&status)
		if err == pgx.ErrNoRows {
			return MutationResult{}, ErrNotFound
		}
		if err != nil {
			return MutationResult{}, err
		}
		if status != "pending" && status != "funded" && status != "revision_requested" {
			return MutationResult{}, ErrInvalidState
		}
		_, err = tx.Exec(ctx, `UPDATE professional.freelance_milestones SET status='submitted',delivery_note=$2,delivery_url=NULLIF($3,''),submitted_at=CURRENT_TIMESTAMP,approved_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.MilestoneID, command.DeliveryNote, command.DeliveryURL)
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.milestone.submitted", "freelance_milestone", command.MilestoneID, map[string]any{"contract_public_id": command.ContractID}, "FreelanceMilestoneSubmitted"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "milestone", PublicID: command.MilestoneID, Status: "submitted"}, nil
	})
}

func (repository *PostgresRepository) ReviewMilestone(ctx context.Context, command ReviewCommand) (MutationResult, error) {
	return repository.mutate(ctx, "freelance.milestone.review", command.ActorID, command.IdempotencyKey, command, func(tx pgx.Tx) (MutationResult, error) {
		var status string
		err := tx.QueryRow(ctx, `SELECT milestone.status FROM professional.freelance_milestones milestone JOIN professional.freelance_contracts contract ON contract.id=milestone.contract_id
WHERE milestone.id=$1::uuid AND contract.id=$2::uuid AND contract.client_id=$3::uuid AND contract.status='active' FOR UPDATE OF milestone`, command.MilestoneID, command.ContractID, command.ActorID).Scan(&status)
		if err == pgx.ErrNoRows {
			return MutationResult{}, ErrNotFound
		}
		if err != nil {
			return MutationResult{}, err
		}
		if status != "submitted" {
			return MutationResult{}, ErrInvalidState
		}
		next := "revision_requested"
		approved := false
		if command.Action == "approve" {
			next, approved = "approved", true
		}
		_, err = tx.Exec(ctx, `UPDATE professional.freelance_milestones SET status=$2,approved_at=CASE WHEN $3::boolean THEN CURRENT_TIMESTAMP ELSE NULL END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.MilestoneID, next, approved)
		if err != nil {
			return MutationResult{}, err
		}
		if err := record(tx, ctx, command.ActorID, "freelance.milestone."+next, "freelance_milestone", command.MilestoneID, map[string]any{"contract_public_id": command.ContractID}, "FreelanceMilestoneReviewed"); err != nil {
			return MutationResult{}, err
		}
		return MutationResult{Kind: "milestone", PublicID: command.MilestoneID, Status: next}, nil
	})
}

func (repository *PostgresRepository) mutate(ctx context.Context, scope, actorID, key string, command any, operation func(pgx.Tx) (MutationResult, error)) (MutationResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (MutationResult, error) {
		return repository.mutateOnce(ctx, scope, actorID, key, command, operation)
	})
}

func (repository *PostgresRepository) mutateOnce(ctx context.Context, scope, actorID, key string, command any, operation func(pgx.Tx) (MutationResult, error)) (MutationResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	payload, err := json.Marshal(command)
	if err != nil {
		return MutationResult{}, err
	}
	digest := sha256.Sum256(payload)
	hash := hex.EncodeToString(digest[:])
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return MutationResult{}, err
	}
	if result.RowsAffected() == 0 {
		var storedHash, owner string
		var response []byte
		var completed *time.Time
		if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &response, &completed); err != nil {
			return MutationResult{}, err
		}
		if storedHash != hash || owner != actorID || completed == nil || len(response) == 0 {
			return MutationResult{}, ErrIdempotencyConflict
		}
		var replay MutationResult
		if json.Unmarshal(response, &replay) != nil {
			return MutationResult{}, ErrIdempotencyConflict
		}
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationResult{}, err
		}
		return replay, nil
	}
	mutation, err := operation(tx)
	if err != nil {
		return MutationResult{}, err
	}
	stored, _ := json.Marshal(mutation)
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=201,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, stored); err != nil {
		return MutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationResult{}, err
	}
	return mutation, nil
}

func record(tx pgx.Tx, ctx context.Context, actorID, action, resourceType, resourceID string, changes map[string]any, eventType string) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,$3,$4,$5::jsonb)`, actorID, action, resourceType, resourceID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES($1,$2,$3,jsonb_build_object('resource_public_id',$2::text,'actor_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, resourceType, resourceID, eventType, actorID)
	return err
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(title, id string) string {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if base == "" {
		base = "item"
	}
	if len(base) > 165 {
		base = strings.Trim(base[:165], "-")
	}
	return base + "-" + id[:8]
}

func money(minor int64, currency string) Money {
	currency = strings.ToUpper(currency)
	decimals := 2
	if _, ok := map[string]struct{}{"BIF": {}, "CLP": {}, "DJF": {}, "GNF": {}, "JPY": {}, "KMF": {}, "KRW": {}, "PYG": {}, "RWF": {}, "UGX": {}, "VND": {}, "VUV": {}, "XAF": {}, "XOF": {}, "XPF": {}}[currency]; ok {
		decimals = 0
	}
	if _, ok := map[string]struct{}{"BHD": {}, "IQD": {}, "JOD": {}, "KWD": {}, "LYD": {}, "OMR": {}, "TND": {}}[currency]; ok {
		decimals = 3
	}
	divisor := int64(math.Pow10(decimals))
	formatted := strconv.FormatInt(minor, 10)
	if decimals > 0 {
		whole, fraction := minor/divisor, minor%divisor
		if fraction < 0 {
			fraction = -fraction
		}
		formatted = fmt.Sprintf("%d.%0*d", whole, decimals, fraction)
	}
	return Money{Minor: minor, Currency: currency, Formatted: formatted}
}

func bounded(value, minimum, maximum, fallback int) int {
	if value < minimum {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}
func timePointer() *time.Time { now := time.Now(); return &now }
