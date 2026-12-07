package startupworkspace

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

func TestPostgresStartupWorkspaceLifecycleIsAuthorizedIdempotentAndAudited(t *testing.T) {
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
	ownerID, memberID, mentorID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	createKey, inviteKey, respondKey, milestoneKey, programKey, applicationKey, decisionKey, mentorshipKey, mentorshipStatusKey := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	memberEmail := "startup-member-" + suffix + "@example.test"
	mentorEmail := "startup-mentor-" + suffix + "@example.test"
	var startupID, programID string
	defer func() {
		actors := []string{ownerID, memberID, mentorID, outsiderID}
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('professional_startup','incubation_program','mentorship_session') AND payload->>'actor_public_id'=ANY($1::text[])`, actors)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type IN ('professional_startup','incubation_program','mentorship_session') AND actor_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, actors)
		if programID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM professional.incubation_programs WHERE id=$1::uuid`, programID)
		}
		if startupID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM professional.startups WHERE id=$1::uuid`, startupID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,$3,'active',true),($4::uuid,$5,$6,'active',true),($7::uuid,$8,$9,'active',true),($10::uuid,$11,$12,'active',true)`,
		ownerID, "startup-owner-"+suffix+"@example.test", "Owner QA", memberID, memberEmail, "Member QA",
		mentorID, mentorEmail, "Mentor QA", outsiderID, "startup-outsider-"+suffix+"@example.test", "Outsider QA"); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool, "http://localhost:3000")
	command := CreateCommand{ActorID: ownerID, IdempotencyKey: createKey, Name: "Startup Impact " + suffix, Tagline: "Innovation", Pitch: "Un pitch vérifiable", Sector: "EdTech", Stage: "mvp", Country: "CD", Website: "https://example.test"}
	created, err := repository.Create(ctx, command)
	if err != nil || created.Reused || created.PublicID == "" || created.Status != "published" {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	startupID = created.PublicID
	replayed, err := repository.Create(ctx, command)
	if err != nil || !replayed.Reused || replayed.PublicID != startupID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	divergent := command
	divergent.Name = "Divergent"
	if _, err := repository.Create(ctx, divergent); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	invitation, err := repository.Invite(ctx, InviteCommand{ActorID: ownerID, IdempotencyKey: inviteKey, StartupID: startupID, Email: memberEmail, Role: "editor", Title: "CTO"})
	if err != nil || invitation.Status != "invited" {
		t.Fatalf("invitation=%#v err=%v", invitation, err)
	}
	memberBefore, err := repository.Load(ctx, memberID)
	if err != nil || len(memberBefore.Invitations) != 1 || memberBefore.Invitations[0].PublicID != startupID {
		t.Fatalf("member before=%#v err=%v", memberBefore, err)
	}
	accepted, err := repository.Respond(ctx, InvitationResponseCommand{ActorID: memberID, IdempotencyKey: respondKey, StartupID: startupID, Action: "accept"})
	if err != nil || accepted.Status != "active" {
		t.Fatalf("accepted=%#v err=%v", accepted, err)
	}
	if _, err := repository.Invite(ctx, InviteCommand{ActorID: memberID, IdempotencyKey: uuid.NewString(), StartupID: startupID, Email: memberEmail, Role: "member"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor invitation should be forbidden, got %v", err)
	}
	milestone, err := repository.CreateMilestone(ctx, MilestoneCommand{ActorID: memberID, IdempotencyKey: milestoneKey, StartupID: startupID, Title: "MVP", Description: "Version testée", TargetDate: "2027-01-15", Status: "completed"})
	if err != nil || milestone.Status != "completed" {
		t.Fatalf("milestone=%#v err=%v", milestone, err)
	}
	ownerWorkspace, err := repository.Load(ctx, ownerID)
	if err != nil || len(ownerWorkspace.Startups) != 1 || len(ownerWorkspace.Startups[0].Members) != 2 || len(ownerWorkspace.Startups[0].Milestones) != 1 || ownerWorkspace.Startups[0].Milestones[0].CompletedAt == "" || !ownerWorkspace.Startups[0].CanManageMembers {
		t.Fatalf("owner workspace=%#v err=%v", ownerWorkspace, err)
	}
	memberAfter, err := repository.Load(ctx, memberID)
	if err != nil || len(memberAfter.Startups) != 1 || len(memberAfter.Invitations) != 0 || !memberAfter.Startups[0].CanManageContent || memberAfter.Startups[0].CanManageMembers {
		t.Fatalf("member after=%#v err=%v", memberAfter, err)
	}
	program, err := repository.CreateProgram(ctx, ProgramCreateCommand{ActorID: ownerID, IdempotencyKey: programKey, Title: "Accélérateur QA " + suffix, Description: "Programme contrôlé", ApplicationsOpenAt: "2026-01-01", ApplicationsCloseAt: "2027-12-31", StartsAt: "2028-01-01", EndsAt: "2028-06-30", Capacity: 10})
	if err != nil || program.Status != "open" || program.PublicID == "" {
		t.Fatalf("program=%#v err=%v", program, err)
	}
	programID = program.PublicID
	application, err := repository.ApplyToProgram(ctx, ProgramApplyCommand{ActorID: ownerID, IdempotencyKey: applicationKey, ProgramID: programID, StartupID: startupID, Motivation: "Créer un impact professionnel mesurable."})
	if err != nil || application.Status != "submitted" {
		t.Fatalf("application=%#v err=%v", application, err)
	}
	decision, err := repository.ReviewApplication(ctx, ProgramDecisionCommand{ActorID: ownerID, IdempotencyKey: decisionKey, ProgramID: programID, ApplicationID: application.PublicID, Status: "accepted"})
	if err != nil || decision.Status != "accepted" {
		t.Fatalf("decision=%#v err=%v", decision, err)
	}
	if _, err := repository.ApplyToProgram(ctx, ProgramApplyCommand{ActorID: ownerID, IdempotencyKey: uuid.NewString(), ProgramID: programID, StartupID: startupID, Motivation: "Tentative de réouverture."}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("accepted application should not be reopened, got %v", err)
	}
	mentorship, err := repository.CreateMentorship(ctx, MentorshipCreateCommand{ActorID: ownerID, IdempotencyKey: mentorshipKey, StartupID: startupID, ProgramID: programID, MentorEmail: mentorEmail, ScheduledAt: "2030-06-01T10:00:00Z", DurationMinutes: 60, MeetingLink: "https://meet.example.test/session", Agenda: "Valider la stratégie produit."})
	if err != nil || mentorship.Status != "scheduled" || mentorship.PublicID == "" {
		t.Fatalf("mentorship=%#v err=%v", mentorship, err)
	}
	completed, err := repository.UpdateMentorshipStatus(ctx, MentorshipStatusCommand{ActorID: mentorID, IdempotencyKey: mentorshipStatusKey, SessionID: mentorship.PublicID, Status: "completed", Notes: "Objectifs atteints."})
	if err != nil || completed.Status != "completed" {
		t.Fatalf("completed mentorship=%#v err=%v", completed, err)
	}
	incubationWorkspace, err := repository.Load(ctx, ownerID)
	if err != nil || len(incubationWorkspace.Programs) != 1 || len(incubationWorkspace.Programs[0].MyApplications) != 1 || incubationWorkspace.Programs[0].MyApplications[0].StartupID != startupID || len(incubationWorkspace.Programs[0].Applications) != 1 || incubationWorkspace.Programs[0].Applications[0].Motivation == "" || len(incubationWorkspace.MentorshipSessions) != 1 || incubationWorkspace.MentorshipSessions[0].Status != "completed" || incubationWorkspace.MentorshipSessions[0].Notes == "" {
		t.Fatalf("incubation workspace=%#v err=%v", incubationWorkspace, err)
	}
	mentorWorkspace, err := repository.Load(ctx, mentorID)
	if err != nil || len(mentorWorkspace.MentorshipSessions) != 1 || !mentorWorkspace.MentorshipSessions[0].CanManage {
		t.Fatalf("mentor workspace=%#v err=%v", mentorWorkspace, err)
	}
	memberIncubationWorkspace, err := repository.Load(ctx, memberID)
	if err != nil || len(memberIncubationWorkspace.Programs) != 1 || len(memberIncubationWorkspace.Programs[0].Applications) != 0 || len(memberIncubationWorkspace.Programs[0].MyApplications) != 0 {
		t.Fatalf("private incubation application leaked=%#v err=%v", memberIncubationWorkspace.Programs, err)
	}
	outsiderWorkspace, err := repository.Load(ctx, outsiderID)
	if err != nil || len(outsiderWorkspace.MentorshipSessions) != 0 {
		t.Fatalf("outsider mentorship leakage=%#v err=%v", outsiderWorkspace.MentorshipSessions, err)
	}
	var startups, members, milestones, audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM professional.startups WHERE id=$1::uuid),(SELECT count(*) FROM professional.startup_members WHERE startup_id=$1::uuid),(SELECT count(*) FROM professional.startup_milestones WHERE startup_id=$1::uuid),(SELECT count(*) FROM platform.audit_events WHERE resource_type='professional_startup' AND resource_public_id=$1::text),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_startup' AND aggregate_id=$1::text)`, startupID).Scan(&startups, &members, &milestones, &audits, &events); err != nil {
		t.Fatal(err)
	}
	if startups != 1 || members != 2 || milestones != 1 || audits != 4 || events != 4 {
		t.Fatalf("counts startup=%d members=%d milestones=%d audits=%d events=%d", startups, members, milestones, audits, events)
	}
	var programs, applications, incubationAudits, incubationEvents int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM professional.incubation_programs WHERE id=$1::uuid),(SELECT count(*) FROM professional.incubation_applications WHERE program_id=$1::uuid),(SELECT count(*) FROM platform.audit_events WHERE resource_type='incubation_program' AND resource_public_id=$1::text),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='incubation_program' AND aggregate_id=$1::text)`, programID).Scan(&programs, &applications, &incubationAudits, &incubationEvents); err != nil {
		t.Fatal(err)
	}
	if programs != 1 || applications != 1 || incubationAudits != 3 || incubationEvents != 3 {
		t.Fatalf("incubation counts programs=%d applications=%d audits=%d events=%d", programs, applications, incubationAudits, incubationEvents)
	}
	var sessions, mentorshipAudits, mentorshipEvents int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM professional.mentorship_sessions WHERE startup_id=$1::uuid),(SELECT count(*) FROM platform.audit_events WHERE resource_type='mentorship_session' AND resource_public_id=$2),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='mentorship_session' AND aggregate_id=$2)`, startupID, mentorship.PublicID).Scan(&sessions, &mentorshipAudits, &mentorshipEvents); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || mentorshipAudits != 2 || mentorshipEvents != 2 {
		t.Fatalf("mentorship counts sessions=%d audits=%d events=%d", sessions, mentorshipAudits, mentorshipEvents)
	}
}
