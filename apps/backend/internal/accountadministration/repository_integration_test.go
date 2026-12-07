package accountadministration

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func TestAdministrativeAccountCreation(t *testing.T) {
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
	actorID, groupID := uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	var userRoleID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.roles WHERE code='user'`).Scan(&userRoleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Account Creator','active',true)`, actorID, "creator-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_groups(id,creator_account_id,name,status) VALUES($1::uuid,$2::uuid,$3,'active')`, groupID, actorID, "QA group "+marker); err != nil {
		t.Fatal(err)
	}
	var createdID string
	defer func() {
		cleanup := context.Background()
		if createdID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_public_id=$2; DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$2; DELETE FROM identity.accounts WHERE id=$2::uuid`, actorID, createdID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid; DELETE FROM identity.account_groups WHERE id=$2::uuid; DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID, groupID)
	}()
	password := "Secure-admin-password-123"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	key := uuid.NewString()
	command := CreateCommand{ActorID: actorID, IdempotencyKey: key, DisplayName: "Created member " + marker, Username: "created-" + marker, Email: "created-" + marker + "@example.test", Mobile: "+24381000" + marker[:4], PasswordHash: string(hash), PasswordFingerprint: "opaque-test-fingerprint", Status: "active", ContactVerified: true, AccessContent: true, RoleIDs: []string{userRoleID}, PrimaryRoleID: userRoleID, GroupID: groupID, Locale: "fr", Timezone: "Africa/Johannesburg"}
	receipt, err := repository.Create(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	createdID = receipt.Account.PublicID
	if createdID == "" || receipt.Account.Email != command.Email || receipt.Account.PrimaryRoleID != userRoleID || receipt.Account.AdministrationVersion != 1 {
		t.Fatalf("unexpected created account: %#v", receipt.Account)
	}
	replay, err := repository.Create(ctx, command)
	if err != nil || !replay.Reused || replay.Account.PublicID != createdID {
		t.Fatalf("expected exact account creation replay, got %#v, %v", replay, err)
	}
	changed := command
	changed.DisplayName = "Different member"
	if _, err := repository.Create(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	duplicate := command
	duplicate.IdempotencyKey = uuid.NewString()
	duplicate.Username = "other-" + marker
	if _, err := repository.Create(ctx, duplicate); !errors.Is(err, ErrContactConflict) {
		t.Fatalf("expected contact conflict, got %v", err)
	}
	exported, err := repository.Export(ctx, Query{Search: marker, Role: "user"})
	if err != nil || len(exported) != 1 || exported[0].PublicID != createdID || exported[0].GroupName != "QA group "+marker {
		t.Fatalf("unexpected account export: %#v, %v", exported, err)
	}
	var encodedHash string
	var groupMembership, audits, events, leakedEvents int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT password_hash FROM identity.account_credentials WHERE account_id=$1::uuid),
(SELECT count(*)::int FROM identity.account_group_members WHERE account_id=$1::uuid AND group_id=$2::uuid),
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$3::uuid AND resource_public_id=$1::text AND action='identity.account.created'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1::text AND event_type='AccountAdministrationCreated'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1::text AND (payload::text ILIKE '%example.test%' OR payload::text ILIKE '%password%' OR payload::text ILIKE '%mobile%'))`, createdID, groupID, actorID).Scan(&encodedHash, &groupMembership, &audits, &events, &leakedEvents); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(encodedHash), []byte(password)) != nil || groupMembership != 1 || audits != 1 || events != 1 || leakedEvents != 0 {
		t.Fatalf("unexpected account creation persistence: membership=%d audits=%d events=%d leaks=%d", groupMembership, audits, events, leakedEvents)
	}
}

func TestAdministrativeAccountLifecycle(t *testing.T) {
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
	actorID, targetID, roleID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	legacy := -time.Now().UnixNano()
	marker := uuid.NewString()[:8]
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Account Administrator','active',true),($3::uuid,$4,$5,'active',false)`, actorID, "account-admin-"+actorID+"@example.test", targetID, "managed-"+marker+"@example.test", "Managed "+marker)
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1)`, actorID, targetID)
	batch.Queue(`INSERT INTO identity.account_profiles(account_id,headline) VALUES($1::uuid,'Profil de contrôle')`, targetID)
	batch.Queue(`INSERT INTO identity.account_preferences(account_id,locale,currency,timezone) VALUES($1::uuid,'fr','USD','Africa/Johannesburg')`, targetID)
	batch.Queue(`INSERT INTO identity.roles(id,legacy_id,code) VALUES($1::uuid,$2,$3)`, roleID, legacy, "qa_managed_"+marker)
	batch.Queue(`INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true)`, targetID, roleID)
	batch.Queue(`INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES($1::uuid,$2::uuid,decode(repeat('11',32),'hex'),decode(repeat('22',32),'hex'),1,CURRENT_TIMESTAMP+INTERVAL '1 hour')`, sessionID, targetID)
	results := pool.SendBatch(ctx, batch)
	for range 7 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1`, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.roles WHERE id=$1::uuid`, roleID)
	}()

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: marker, Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != targetID || page.Items[0].Headline != "Profil de contrôle" {
		t.Fatalf("unexpected list result: %#v, %v", page, err)
	}
	key := uuid.NewString()
	receipt, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: key, ExpectedVersion: 1, Status: "inactive", ContactVerified: true, AccessContent: false})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Account.AdministrationVersion != 2 || receipt.Account.Status != "inactive" || !receipt.Account.ContactVerified || receipt.Account.AccessContent {
		t.Fatalf("unexpected updated account: %#v", receipt.Account)
	}
	replay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: key, ExpectedVersion: 1, Status: "inactive", ContactVerified: true, AccessContent: false})
	if err != nil || !replay.Reused {
		t.Fatalf("expected safe replay, got %#v, %v", replay, err)
	}
	_, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Status: "active", ContactVerified: true, AccessContent: true})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	_, err = repository.Update(ctx, UpdateCommand{ActorID: targetID, AccountID: targetID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Status: "inactive", ContactVerified: true, AccessContent: false})
	if !errors.Is(err, ErrSelfLockout) {
		t.Fatalf("expected self lockout, got %v", err)
	}

	revokeKey := uuid.NewString()
	revoked, err := repository.RevokeSessions(ctx, RevokeSessionsCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: revokeKey})
	if err != nil || revoked.RevokedSessions != 1 {
		t.Fatalf("unexpected session revocation: %#v, %v", revoked, err)
	}
	replayedRevocation, err := repository.RevokeSessions(ctx, RevokeSessionsCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: revokeKey})
	if err != nil || !replayedRevocation.Reused || replayedRevocation.RevokedSessions != 1 {
		t.Fatalf("expected exact session revocation replay, got %#v, %v", replayedRevocation, err)
	}
	var authVersion, audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$2::uuid AND resource_public_id=$1::text),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1::text)`, targetID, actorID).Scan(&authVersion, &audits, &events); err != nil {
		t.Fatal(err)
	}
	if authVersion != 3 || audits != 2 || events != 2 {
		t.Fatalf("unexpected journal state: auth=%d audits=%d events=%d", authVersion, audits, events)
	}
}

func TestAdministrativeAccountIdentityUpdate(t *testing.T) {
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
	actorID, targetID, duplicateID, groupID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	legacyID := time.Now().UnixNano()
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Identity Administrator','active',true),($3::uuid,$4,$5,'active',true),($6::uuid,$7,'Existing identity','active',true)`, actorID, "identity-admin-"+marker+"@example.test", targetID, "identity-target-"+marker+"@example.test", "Identity "+marker, duplicateID, "identity-duplicate-"+marker+"@example.test")
	batch.Queue(`UPDATE identity.accounts SET legacy_id=$2 WHERE id=$1::uuid`, targetID, legacyID)
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1),($3::uuid,1)`, actorID, targetID, duplicateID)
	batch.Queue(`INSERT INTO identity.account_preferences(account_id,locale,currency,timezone) VALUES($1::uuid,'en','USD','UTC')`, targetID)
	batch.Queue(`INSERT INTO identity.account_groups(id,creator_account_id,name,status) VALUES($1::uuid,$2::uuid,$3,'active')`, groupID, actorID, "Identity group "+marker)
	results := pool.SendBatch(ctx, batch)
	for range 5 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid; DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$2; DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, targetID, duplicateID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_groups WHERE id=$1::uuid; DELETE FROM identity.accounts WHERE id=$2::uuid`, groupID, actorID)
	}()

	repository := NewPostgresRepository(pool)
	key := uuid.NewString()
	command := UpdateIdentityCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: key, ExpectedVersion: 1, DisplayName: "Identity updated " + marker, Username: "identity-" + marker, Email: "identity-updated-" + marker + "@example.test", Mobile: "+24381000" + marker[:4], Locale: "fr", Timezone: "Africa/Johannesburg", Currency: "ZAR", GroupID: groupID}
	receipt, err := repository.UpdateIdentity(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Account.AdministrationVersion != 2 || receipt.Account.DisplayName != command.DisplayName || receipt.Account.Email != command.Email || receipt.Account.ContactVerified || receipt.Account.GroupID != groupID || receipt.Account.GroupName != "Identity group "+marker || receipt.Account.Currency != "ZAR" {
		t.Fatalf("unexpected identity update: %#v", receipt.Account)
	}
	replay, err := repository.UpdateIdentity(ctx, command)
	if err != nil || !replay.Reused || replay.Account.PublicID != targetID {
		t.Fatalf("expected exact identity update replay, got %#v, %v", replay, err)
	}
	resolved, err := repository.FindLegacy(ctx, legacyID)
	if err != nil || resolved.PublicID != targetID {
		t.Fatalf("unexpected legacy resolution: %#v, %v", resolved, err)
	}
	conflict := command
	conflict.IdempotencyKey = uuid.NewString()
	conflict.ExpectedVersion = 2
	conflict.Email = "identity-duplicate-" + marker + "@example.test"
	if _, err := repository.UpdateIdentity(ctx, conflict); !errors.Is(err, ErrContactConflict) {
		t.Fatalf("expected contact conflict, got %v", err)
	}
	invalidGroup := command
	invalidGroup.IdempotencyKey = uuid.NewString()
	invalidGroup.ExpectedVersion = 2
	invalidGroup.GroupID = uuid.NewString()
	if _, err := repository.UpdateIdentity(ctx, invalidGroup); !errors.Is(err, ErrInvalidGroup) {
		t.Fatalf("expected invalid group, got %v", err)
	}
	var authVersion, membership, audits, events, privateCopies int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),
(SELECT count(*)::int FROM identity.account_group_members WHERE account_id=$1::uuid AND group_id=$2::uuid),
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$3::uuid AND resource_public_id=$1::text AND action='identity.account.profile.updated'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1::text AND event_type='AccountAdministrationProfileUpdated'),
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$3::uuid AND resource_public_id=$1::text AND (changes::text ILIKE '%example.test%' OR changes::text ILIKE '%243810%' OR changes::text ILIKE '%Identity updated%'))`, targetID, groupID, actorID).Scan(&authVersion, &membership, &audits, &events, &privateCopies); err != nil {
		t.Fatal(err)
	}
	if authVersion != 2 || membership != 1 || audits != 1 || events != 1 || privateCopies != 0 {
		t.Fatalf("unexpected identity update persistence: auth=%d membership=%d audits=%d events=%d private=%d", authVersion, membership, audits, events, privateCopies)
	}
}

func TestAdministrativeAccountSuspensionLifecycle(t *testing.T) {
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
	actorID, targetID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Suspension Administrator','active',true),($3::uuid,$4,$5,'active',true)`, actorID, "suspension-admin-"+marker+"@example.test", targetID, "suspension-target-"+marker+"@example.test", "Suspension "+marker)
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1)`, actorID, targetID)
	batch.Queue(`INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES($1::uuid,$2::uuid,decode(replace($1::text,'-','')||replace($1::text,'-',''),'hex'),decode(repeat('32',32),'hex'),1,CURRENT_TIMESTAMP+INTERVAL '2 hours')`, sessionID, targetID)
	results := pool.SendBatch(ctx, batch)
	for range 3 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid; DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$2; DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid; DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, actorID, targetID)
	}()

	repository := NewPostgresRepository(pool)
	startsAt, endsAt := time.Now().UTC().Truncate(time.Second), time.Now().UTC().Add(2*time.Hour).Truncate(time.Second)
	key := uuid.NewString()
	command := UpdateSuspensionCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: key, ExpectedVersion: 1, Banned: true, BannedFrom: &startsAt, BannedUntil: &endsAt}
	receipt, err := repository.UpdateSuspension(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Account.Banned || receipt.Account.BannedFrom == nil || receipt.Account.BannedUntil == nil || !receipt.Account.BannedFrom.Equal(startsAt) || !receipt.Account.BannedUntil.Equal(endsAt) || receipt.Account.ActiveSessions != 0 || receipt.Account.AdministrationVersion != 2 {
		t.Fatalf("unexpected suspended account: %#v", receipt.Account)
	}
	filtered, err := repository.List(ctx, Query{Search: marker, Suspension: "active", Page: 1, PerPage: 12})
	if err != nil || filtered.Page.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].PublicID != targetID {
		t.Fatalf("unexpected active suspension filter: %#v, %v", filtered, err)
	}
	replay, err := repository.UpdateSuspension(ctx, command)
	if err != nil || !replay.Reused || replay.Account.AdministrationVersion != 2 {
		t.Fatalf("expected exact suspension replay, got %#v, %v", replay, err)
	}
	changed := command
	changed.BannedUntil = nil
	if _, err := repository.UpdateSuspension(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected suspension idempotency conflict, got %v", err)
	}
	if _, err := repository.UpdateSuspension(ctx, UpdateSuspensionCommand{ActorID: targetID, AccountID: targetID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Banned: true, BannedFrom: &startsAt}); !errors.Is(err, ErrSelfLockout) {
		t.Fatalf("expected self suspension protection, got %v", err)
	}
	lifted, err := repository.UpdateSuspension(ctx, UpdateSuspensionCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2})
	if err != nil {
		t.Fatal(err)
	}
	if lifted.Account.Banned || lifted.Account.BannedFrom != nil || lifted.Account.BannedUntil != nil || lifted.Account.AdministrationVersion != 3 {
		t.Fatalf("unexpected lifted suspension: %#v", lifted.Account)
	}
	var authVersion, revoked, audits, events int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),
(SELECT count(*)::int FROM identity.sessions WHERE account_id=$1::uuid AND revoked_at IS NOT NULL),
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$2::uuid AND resource_public_id=$1::text AND action='identity.account.suspension.updated'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1::text AND event_type='AccountAdministrationSuspensionUpdated')`, targetID, actorID).Scan(&authVersion, &revoked, &audits, &events); err != nil {
		t.Fatal(err)
	}
	if authVersion != 3 || revoked != 1 || audits != 2 || events != 2 {
		t.Fatalf("unexpected suspension persistence: auth=%d revoked=%d audits=%d events=%d", authVersion, revoked, audits, events)
	}
}

func TestAdministrativeRoleAssignmentInvalidatesAuthentication(t *testing.T) {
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
	actorID, targetID, customRoleID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	var userRoleID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.roles WHERE code='user'`).Scan(&userRoleID); err != nil {
		t.Fatal(err)
	}
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Role Administrator','active',true),($3::uuid,$4,$5,'active',true)`, actorID, "role-admin-"+marker+"@example.test", targetID, "role-target-"+marker+"@example.test", "Role target "+marker)
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1)`, actorID, targetID)
	batch.Queue(`INSERT INTO identity.roles(id,code,is_administrator) VALUES($1::uuid,$2,false)`, customRoleID, "qa_assignment_"+marker)
	batch.Queue(`INSERT INTO identity.role_translations(role_id,locale,caption) VALUES($1::uuid,'fr',$2)`, customRoleID, "Rôle QA "+marker)
	batch.Queue(`INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true)`, targetID, userRoleID)
	results := pool.SendBatch(ctx, batch)
	for range 5 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='account' AND aggregate_id=$1`, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.roles WHERE id=$1::uuid`, customRoleID)
	}()

	repository := NewPostgresRepository(pool)
	options, err := repository.RoleOptions(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, option := range options {
		if option.PublicID == customRoleID && option.Caption == "Rôle QA "+marker && !option.IsSystem {
			found = true
		}
	}
	if !found {
		t.Fatal("custom role is missing from account role options")
	}
	key := uuid.NewString()
	command := UpdateCommand{ActorID: actorID, AccountID: targetID, IdempotencyKey: key, ExpectedVersion: 1, Status: "active", ContactVerified: true, AccessContent: true, ChangeRoles: true, RoleIDs: []string{userRoleID, customRoleID}, PrimaryRoleID: customRoleID}
	receipt, err := repository.Update(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Account.PrimaryRoleID != customRoleID || len(receipt.Account.RoleIDs) != 2 || receipt.Account.AdministrationVersion != 2 {
		t.Fatalf("unexpected role assignment: %#v", receipt.Account)
	}
	replay, err := repository.Update(ctx, command)
	if err != nil || !replay.Reused || replay.Account.PrimaryRoleID != customRoleID {
		t.Fatalf("expected exact role assignment replay, got %#v, %v", replay, err)
	}
	var authVersion, grants, primary int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),
(SELECT count(*)::int FROM identity.account_roles WHERE account_id=$1::uuid),
(SELECT count(*)::int FROM identity.account_roles WHERE account_id=$1::uuid AND is_primary AND role_id=$2::uuid)`, targetID, customRoleID).Scan(&authVersion, &grants, &primary); err != nil {
		t.Fatal(err)
	}
	if authVersion != 2 || grants != 2 || primary != 1 {
		t.Fatalf("unexpected role assignment persistence: auth=%d grants=%d primary=%d", authVersion, grants, primary)
	}
	invalid := command
	invalid.IdempotencyKey = uuid.NewString()
	invalid.ExpectedVersion = 2
	invalid.RoleIDs = []string{uuid.NewString()}
	invalid.PrimaryRoleID = invalid.RoleIDs[0]
	if _, err := repository.Update(ctx, invalid); !errors.Is(err, ErrInvalidRoles) {
		t.Fatalf("expected invalid roles error, got %v", err)
	}
}
