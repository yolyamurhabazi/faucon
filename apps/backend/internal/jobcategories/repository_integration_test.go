package jobcategories

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestJobCategoryAdministrationRefusesToBreakWhatIsUsed(t *testing.T) {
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
	for _, account := range []struct{ id, name string }{{adminID, "Admin emplois QA " + marker}, {employerID, "Employeur QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "job-category-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}

	var createdIDs []string
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.jobs WHERE creator_id=$1::uuid`, employerID)
		// Les enfants d'abord : la clef etrangere met le parent a NULL, pas en
		// cascade, donc une suppression desordonnee laisserait des orphelins.
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.job_categories WHERE parent_id=ANY($1::uuid[])`, createdIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM professional.job_categories WHERE created_by=$1::uuid OR id=ANY($2::uuid[])`, adminID, createdIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='job_category'`)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, employerID})
	}()

	repository := NewPostgresRepository(pool)

	// Empreinte des lignes preexistantes : le test ne doit toucher que ce
	// qu'il cree. Sur lms_v3 il y a une categorie reellement importee ; sur
	// lms_v3_test le schema est nu. Les deux cas sont couverts.
	fingerprint := func() map[string]int {
		rows, queryErr := pool.Query(ctx, `SELECT id::text,display_order FROM professional.job_categories`)
		if queryErr != nil {
			t.Fatal(queryErr)
		}
		defer rows.Close()
		seen := map[string]int{}
		for rows.Next() {
			var id string
			var order int
			if scanErr := rows.Scan(&id, &order); scanErr != nil {
				t.Fatal(scanErr)
			}
			seen[id] = order
		}
		return seen
	}
	existingBefore := fingerprint()

	before, err := repository.List(ctx, Query{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	rootsBefore := before.Page.Total

	// Creation avec deux sous-categories, posees dans l'ordre de la liste.
	created, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: Input{
		Locale: "fr", IconPath: "jobs/qa/icon.svg", Active: true,
		Title: "Informatique QA " + marker, Subtitle: "Sous-titre QA",
		BottomSEOTitle: "SEO QA", BottomSEODescription: "Description SEO QA",
		SubCategories: []SubCategoryInput{
			{IconPath: "jobs/qa/a.svg", Active: true, Title: "Developpement QA " + marker, Subtitle: "Sous-titre A"},
			{IconPath: "jobs/qa/b.svg", Active: false, Title: "Reseaux QA " + marker, Subtitle: "Sous-titre B"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	categoryID := created.Category.PublicID
	createdIDs = append(createdIDs, categoryID)
	if created.Category.Version != 1 || created.Category.SubCategoryCount != 2 {
		t.Fatalf("unexpected created category: %#v", created.Category)
	}
	// Un enregistrement natif ne porte pas d'identifiant herite.
	if created.Category.LegacyID != nil {
		t.Fatalf("a natively created category carries no legacy id: %#v", created.Category.LegacyID)
	}
	if len(created.Category.SubCategories) != 2 ||
		created.Category.SubCategories[0].DisplayOrder != 1 || created.Category.SubCategories[1].DisplayOrder != 2 {
		t.Fatalf("the list order makes the display order: %#v", created.Category.SubCategories)
	}
	// Le contenu SEO est conserve, ce que la cible ne savait pas faire.
	if created.Category.BottomSEOTitle != "SEO QA" || created.Category.BottomSEODescription != "Description SEO QA" {
		t.Fatalf("the seo content must survive: %#v", created.Category)
	}

	// La position est prise sous verrou, donc la nouvelle racine suit.
	second, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: Input{
		Locale: "fr", IconPath: "jobs/qa/second.svg", Active: true,
		Title: "Industrie QA " + marker, Subtitle: "Sous-titre QA",
	}})
	if err != nil {
		t.Fatal(err)
	}
	createdIDs = append(createdIDs, second.Category.PublicID)
	if second.Category.DisplayOrder <= created.Category.DisplayOrder {
		t.Fatalf("a new root takes the next position: %d then %d", created.Category.DisplayOrder, second.Category.DisplayOrder)
	}

	// Entrees invalides, refusees avant toute ecriture. La source lisait le
	// sous-titre d'une sous-categorie sans garde et plantait s'il manquait.
	for name, input := range map[string]Input{
		"titre trop court":               {Locale: "fr", IconPath: "a.svg", Title: "ab", Subtitle: "Sous-titre"},
		"sous-titre trop court":          {Locale: "fr", IconPath: "a.svg", Title: "Titre QA", Subtitle: "ab"},
		"icone absente":                  {Locale: "fr", IconPath: "", Title: "Titre QA", Subtitle: "Sous-titre"},
		"sous-categorie sans titre":      {Locale: "fr", IconPath: "a.svg", Title: "Titre QA", Subtitle: "Sous-titre", SubCategories: []SubCategoryInput{{IconPath: "b.svg", Subtitle: "Sous-titre"}}},
		"sous-categorie sans sous-titre": {Locale: "fr", IconPath: "a.svg", Title: "Titre QA", Subtitle: "Sous-titre", SubCategories: []SubCategoryInput{{IconPath: "b.svg", Title: "Titre enfant QA"}}},
		"sous-categorie sans icone":      {Locale: "fr", IconPath: "a.svg", Title: "Titre QA", Subtitle: "Sous-titre", SubCategories: []SubCategoryInput{{Title: "Titre enfant QA", Subtitle: "Sous-titre"}}},
	} {
		if _, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: input}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s doit etre refuse, obtenu %v", name, err)
		}
	}

	// Rejeu exact, puis conflit sur la meme cle avec un autre corps.
	replayKey := uuid.NewString()
	replayInput := Input{Locale: "fr", IconPath: "jobs/qa/replay.svg", Active: true,
		Title: "Rejeu QA " + marker, Subtitle: "Sous-titre QA"}
	first, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: replayInput})
	if err != nil {
		t.Fatal(err)
	}
	createdIDs = append(createdIDs, first.Category.PublicID)
	replayed, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: replayInput})
	if err != nil || !replayed.Reused || replayed.Category.PublicID != first.Category.PublicID {
		t.Fatalf("le rejeu doit etre exact: %#v %v", replayed, err)
	}
	conflicting := replayInput
	conflicting.Title = "Autre titre QA " + marker
	if _, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: conflicting}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("une cle reutilisee avec un autre corps doit entrer en conflit, obtenu %v", err)
	}

	// Reorganisation : l'ordre inverse est atomique, la contrainte etant
	// differable, et l'ordre intermediaire n'a pas a etre valide.
	detail, err := repository.Find(ctx, categoryID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	reversed := []SubCategoryInput{
		{PublicID: detail.SubCategories[1].PublicID, IconPath: "jobs/qa/b.svg", Active: true, Title: detail.SubCategories[1].Title, Subtitle: "Sous-titre B"},
		{PublicID: detail.SubCategories[0].PublicID, IconPath: "jobs/qa/a.svg", Active: true, Title: detail.SubCategories[0].Title, Subtitle: "Sous-titre A"},
	}
	reordered, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, CategoryID: categoryID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: Input{Locale: "fr", IconPath: "jobs/qa/icon.svg", Active: true,
			Title: detail.Title, Subtitle: "Sous-titre QA", SubCategories: reversed}})
	if err != nil {
		t.Fatal(err)
	}
	if reordered.Category.Version != 2 || len(reordered.Category.SubCategories) != 2 {
		t.Fatalf("unexpected reordering: %#v", reordered.Category)
	}
	if reordered.Category.SubCategories[0].PublicID != detail.SubCategories[1].PublicID {
		t.Fatalf("l'ordre voulu doit etre pose: %#v", reordered.Category.SubCategories)
	}

	// Version perimee refusee.
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, CategoryID: categoryID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: Input{Locale: "fr", IconPath: "a.svg", Title: detail.Title, Subtitle: "Sous-titre QA"}}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("une version perimee doit etre refusee, obtenu %v", err)
	}

	// Une offre rattachee a une sous-categorie empeche son retrait, la ou la
	// source la supprimait sans rien regarder.
	keptChild := reordered.Category.SubCategories[0].PublicID
	jobID := uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO professional.jobs(id,creator_id,category_id,slug,status,work_arrangement,payment_type,payment_period,currency)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,'published','remote','fixed_amount','month','EUR')`,
		jobID, employerID, keptChild, "qa-offre-"+marker); err != nil {
		t.Fatal(err)
	}
	onlyOne := []SubCategoryInput{reversed[1]}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, CategoryID: categoryID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 2, Input: Input{Locale: "fr", IconPath: "jobs/qa/icon.svg", Active: true,
			Title: detail.Title, Subtitle: "Sous-titre QA", SubCategories: onlyOne}}); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("retirer une sous-categorie qui porte une offre doit etre refuse, obtenu %v", err)
	}

	// Et la categorie parente ne se supprime pas non plus.
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: adminID, CategoryID: categoryID,
		IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("une categorie dont la branche porte une offre doit etre refusee, obtenu %v", err)
	}

	// Une racine libre se supprime, et le rejeu est exact.
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: adminID, CategoryID: second.Category.PublicID,
		IdempotencyKey: deleteKey, ExpectedVersion: 1})
	if err != nil || deleted.CategoryID != second.Category.PublicID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	replayedDeletion, err := repository.Delete(ctx, DeleteCommand{ActorID: adminID, CategoryID: second.Category.PublicID,
		IdempotencyKey: deleteKey, ExpectedVersion: 1})
	if err != nil || !replayedDeletion.Reused {
		t.Fatalf("le rejeu d'une suppression doit etre exact: %#v %v", replayedDeletion, err)
	}
	if _, err = repository.Find(ctx, second.Category.PublicID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("une categorie supprimee doit etre absente, obtenu %v", err)
	}

	// L'arbre ne depasse pas deux niveaux : le declencheur de la base le tient.
	if _, err = pool.Exec(ctx, `INSERT INTO professional.job_categories(parent_id,display_order,active) VALUES($1::uuid,99,true)`, keptChild); err == nil {
		t.Fatal("une petite-fille doit etre refusee par la base")
	}

	// La liste ne rend que les racines, et compte les offres de la branche.
	page, err := repository.List(ctx, Query{Search: "Informatique QA " + marker, Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected listing: %#v", page.Page)
	}
	if page.Items[0].JobCount != 0 || page.Items[0].JobCountWithSubCategories != 1 {
		t.Fatalf("l'offre d'une sous-categorie compte dans la branche: %#v", page.Items[0])
	}
	if page.Summary.Roots <= rootsBefore {
		t.Fatalf("la synthese doit suivre: %d puis %d", rootsBefore, page.Summary.Roots)
	}

	// La liste de choix offre les deux niveaux.
	options, err := repository.Options(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	var sawRoot, sawChild bool
	for _, option := range options {
		if option.PublicID == categoryID && option.ParentID == nil {
			sawRoot = true
		}
		if option.PublicID == keptChild && option.ParentID != nil && *option.ParentID == categoryID {
			sawChild = true
		}
	}
	if !sawRoot || !sawChild {
		t.Fatalf("la liste de choix offre les deux niveaux: racine=%t enfant=%t", sawRoot, sawChild)
	}

	// Journal complet, sans donnee personnelle ni contenu redactionnel.
	var audits, outbox, leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='job_category'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='job_category'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='job_category'
  AND (payload::text ILIKE '%informatique%' OR payload::text ILIKE '%seo qa%' OR payload::text ILIKE '%sous-titre%'))`, adminID).
		Scan(&audits, &outbox, &leaked); err != nil {
		t.Fatal(err)
	}
	if audits != 5 || outbox != 5 || leaked != 0 {
		t.Fatalf("unexpected journal: %d audits, %d outbox, %d leaked", audits, outbox, leaked)
	}

	// Enfin, aucune ligne preexistante n'a bouge, ni en presence ni en ordre.
	existingAfter := fingerprint()
	for id, order := range existingBefore {
		after, present := existingAfter[id]
		if !present {
			t.Fatalf("la categorie preexistante %s a disparu", id)
		}
		if after != order {
			t.Fatalf("la categorie preexistante %s a change de position : %d puis %d", id, order, after)
		}
	}
}
