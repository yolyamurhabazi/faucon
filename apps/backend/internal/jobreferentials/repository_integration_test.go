package jobreferentials

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestBothReferentialsRefuseToBreakWhatIsUsed couvre J2 et J3 d'un seul tenant :
// les deux référentiels partagent le code, donc chaque invariant est vérifié
// sur les deux tables, pas sur une seule.
func TestBothReferentialsRefuseToBreakWhatIsUsed(t *testing.T) {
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

	marker := uuid.NewString()[:8]
	adminID, employerID := uuid.NewString(), uuid.NewString()
	for _, account := range []struct{ id, name string }{{adminID, "Admin referentiels QA " + marker}, {employerID, "Employeur QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "job-referential-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.jobs WHERE creator_id=$1::uuid`, employerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.job_employment_types WHERE created_by=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.job_experience_levels WHERE created_by=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('job_employment_type','job_experience_level')`)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, employerID})
	}()

	repository := NewPostgresRepository(pool)

	for _, kind := range Kinds() {
		t.Run(kind.Slug, func(t *testing.T) {
			before, listErr := repository.List(ctx, kind, Query{Page: 1, PerPage: 100})
			if listErr != nil {
				t.Fatal(listErr)
			}

			input := Input{Locale: "fr", IconPath: "jobs/qa/" + kind.Slug + ".svg", Active: true,
				Title: "Entree QA " + kind.Slug + " " + marker}
			created, createErr := repository.Create(ctx, kind, CreateCommand{ActorID: adminID,
				IdempotencyKey: uuid.NewString(), Input: input})
			if createErr != nil {
				t.Fatal(createErr)
			}
			if created.Entry.Version != 1 || created.Entry.Title != input.Title || created.Entry.JobCount != 0 {
				t.Fatalf("entree creee inattendue: %#v", created.Entry)
			}

			// Le titre est unique par langue, insensible à la casse et aux
			// espaces : la source acceptait deux entrées identiques.
			duplicate := input
			duplicate.Title = "  " + upper(input.Title) + "  "
			if _, duplicateErr := repository.Create(ctx, kind, CreateCommand{ActorID: adminID,
				IdempotencyKey: uuid.NewString(), Input: duplicate}); !errors.Is(duplicateErr, ErrDuplicateTitle) {
				t.Fatalf("un titre deja pris doit etre refuse, obtenu %v", duplicateErr)
			}

			// La même chaîne dans une autre langue reste légitime.
			translated := input
			translated.Locale = "en"
			translated.Title = input.Title
			if _, englishErr := repository.Update(ctx, kind, UpdateCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1,
				Input: translated}); englishErr != nil {
				t.Fatalf("le meme titre dans une autre langue doit etre accepte, obtenu %v", englishErr)
			}

			detail, findErr := repository.Find(ctx, kind, created.Entry.PublicID, "fr")
			if findErr != nil {
				t.Fatal(findErr)
			}
			if len(detail.Translations) != 2 {
				t.Fatalf("les deux langues doivent survivre, obtenu %#v", detail.Translations)
			}
			if detail.Version != 2 {
				t.Fatalf("la version doit avancer a chaque ecriture, obtenu %d", detail.Version)
			}

			// Version périmée.
			if _, staleErr := repository.Update(ctx, kind, UpdateCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1,
				Input: input}); !errors.Is(staleErr, ErrVersionConflict) {
				t.Fatalf("une version perimee doit etre refusee, obtenu %v", staleErr)
			}

			// Rejeu exact.
			replayKey := uuid.NewString()
			first, replayErr := repository.Update(ctx, kind, UpdateCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: replayKey, ExpectedVersion: 2, Input: input})
			if replayErr != nil {
				t.Fatal(replayErr)
			}
			second, replayErr := repository.Update(ctx, kind, UpdateCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: replayKey, ExpectedVersion: 2, Input: input})
			if replayErr != nil {
				t.Fatal(replayErr)
			}
			if !second.Reused || second.Entry.Version != first.Entry.Version {
				t.Fatalf("le rejeu doit rendre la meme fiche, obtenu %#v", second)
			}
			if _, conflictErr := repository.Update(ctx, kind, UpdateCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: replayKey, ExpectedVersion: 3,
				Input: input}); !errors.Is(conflictErr, ErrIdempotencyConflict) {
				t.Fatalf("une cle reutilisee pour autre chose doit etre refusee, obtenu %v", conflictErr)
			}

			// Une offre s'accroche : la suppression devient impossible. La
			// source supprimait, et la clef etrangere ON DELETE SET NULL
			// vidait le champ de l'offre sans bruit.
			jobID := uuid.NewString()
			if _, err = pool.Exec(ctx, `INSERT INTO professional.jobs(id,creator_id,slug,status,work_arrangement,payment_type,payment_period,currency,`+kind.jobColumn+`)
VALUES($1::uuid,$2::uuid,$3,'published','remote','fixed_amount','month','EUR',$4::uuid)`,
				jobID, employerID, "qa-offre-"+kind.Slug+"-"+marker, created.Entry.PublicID); err != nil {
				t.Fatal(err)
			}
			used, findErr := repository.Find(ctx, kind, created.Entry.PublicID, "fr")
			if findErr != nil {
				t.Fatal(findErr)
			}
			if used.JobCount != 1 {
				t.Fatalf("l'offre rattachee doit etre comptee, obtenu %d", used.JobCount)
			}
			if _, deleteErr := repository.Delete(ctx, kind, DeleteCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: uuid.NewString(),
				ExpectedVersion: used.Version}); !errors.Is(deleteErr, ErrEntryInUse) {
				t.Fatalf("une entree portee par une offre ne doit pas etre supprimable, obtenu %v", deleteErr)
			}
			var stillAttached int
			if err = pool.QueryRow(ctx, `SELECT count(*)::int FROM professional.jobs
WHERE id=$1::uuid AND `+kind.jobColumn+`=$2::uuid`, jobID, created.Entry.PublicID).Scan(&stillAttached); err != nil {
				t.Fatal(err)
			}
			if stillAttached != 1 {
				t.Fatal("l'offre doit garder son referentiel apres un refus")
			}

			// L'offre partie, la suppression passe.
			if _, err = pool.Exec(ctx, `DELETE FROM professional.jobs WHERE id=$1::uuid`, jobID); err != nil {
				t.Fatal(err)
			}
			receipt, deleteErr := repository.Delete(ctx, kind, DeleteCommand{ActorID: adminID,
				EntryID: created.Entry.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: used.Version})
			if deleteErr != nil {
				t.Fatal(deleteErr)
			}
			if receipt.EntryID != created.Entry.PublicID {
				t.Fatalf("recu de suppression inattendu: %#v", receipt)
			}
			if _, findErr = repository.Find(ctx, kind, created.Entry.PublicID, "fr"); !errors.Is(findErr, ErrNotFound) {
				t.Fatalf("l'entree supprimee doit etre introuvable, obtenu %v", findErr)
			}

			after, listErr := repository.List(ctx, kind, Query{Page: 1, PerPage: 100})
			if listErr != nil {
				t.Fatal(listErr)
			}
			if after.Page.Total != before.Page.Total {
				t.Fatalf("le referentiel doit retrouver sa taille: %d puis %d", before.Page.Total, after.Page.Total)
			}

			// Validations refusées sans toucher à la base.
			for name, invalid := range map[string]Input{
				"titre trop court": {Locale: "fr", IconPath: "jobs/qa/x.svg", Title: "ab"},
				"sans icone":       {Locale: "fr", IconPath: "   ", Title: "Entree QA valide"},
			} {
				if _, invalidErr := repository.Create(ctx, kind, CreateCommand{ActorID: adminID,
					IdempotencyKey: uuid.NewString(), Input: invalid}); !errors.Is(invalidErr, ErrInvalidInput) {
					t.Fatalf("%s doit etre refuse, obtenu %v", name, invalidErr)
				}
			}

			// Le journal ne porte pas le titre.
			var leaked int
			if err = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events
WHERE aggregate_type=$1 AND payload::text ILIKE '%'||$2||'%'`, kind.resource, "Entree QA").Scan(&leaked); err != nil {
				t.Fatal(err)
			}
			if leaked != 0 {
				t.Fatalf("aucun titre ne doit traverser l'outbox, obtenu %d", leaked)
			}
		})
	}
}

func upper(value string) string {
	runes := []rune(value)
	for index, letter := range runes {
		if letter >= 'a' && letter <= 'z' {
			runes[index] = letter - 32
		}
	}
	return string(runes)
}
