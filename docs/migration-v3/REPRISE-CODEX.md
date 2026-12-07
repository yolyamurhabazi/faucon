# Reprise de la migration — à lire avant d'écrire une ligne

**Dernière mise à jour :** 2026-11-15, commit `f450a62`.

Ce document existe pour qu'un agent qui arrive sans mémoire de ce qui précède
puisse reprendre sans rien casser ni rien refaire. Lis-le en entier, puis lis
les deux ADR et le README du même dossier. Ne saute pas la section
**Pièges** : chacun de ses points a coûté une erreur réelle.

---

## 1. Où en est le travail

| | |
|---|---|
| Branche de travail | `migration-v3` |
| `HEAD` | `4c4a7a8` |
| `master` | `317bd8c`, intact, pré-migration |
| Dépôt distant | **aucun**, rien n'est poussé |
| Migrations PostgreSQL | **119** appliquées sur `lms_v3` et `lms_v3_test` |
| Modules Go | 58 sous `apps/backend/internal/` |
| Opérations OpenAPI | **511** (`apps/backend/api/openapi.v3.json`) |
| Scripts de preuve | 119 sous `scripts/platform/prove-*.ps1` |
| Rapports scellés | 86 sous `docs/migration-v3/reports/` |

**Avancement mesuré** — `scripts/platform/audit-route-migration.ps1` :

| Surface | Total GET | Natif | Restant | Couverture |
|---|---:|---:|---:|---:|
| public | 201 | 70 | 131 | 34,8 % |
| admin | 637 | 132 | 505 | 20,7 % |
| panel | 296 | 26 | 270 | 8,8 % |
| api (legacy) | 161 | 0 | 161 | 0 % |
| **total** | **1 295** | **228** | **1 067** | **17,6 %** |

Les 161 routes `api` ne sont pas en retard : elles sont **dépassées**, pas
migrées. L'API Go expose 511 opérations sous `/api/v3` ; les anciennes `/api/*`
servent encore le front Laravel et disparaîtront avec lui.

Le domaine **`admin/store` est clos** : 77 routes sur 77, dix tranches, 226
invariants scellés. Voir `INVENTAIRE-ADMIN-STORE.md` pour le détail tranche
par tranche, et la section « Le domaine admin/store est clos » du README.

Le domaine **`admin/jobs` est ouvert** : **J1** (catégories d'offres), **J2**
(types de contrat) et **J3** (niveaux d'expérience) sont closes, **19 routes
sur 68**, 45 invariants scellés. J2 et J3 partagent un module et une preuve :
la source en faisait deux contrôleurs identiques que seules deux permissions
séparaient. La suite est **J4** (filtres par catégorie), première tranche du
domaine à créer des tables — cinq, toutes vides dans la source.

---

## 2. L'architecture, qui n'est pas négociable

Les deux ADR sont des décisions verrouillées, pas des suggestions.

- **ADR-001** : Go est un monolithe modulaire et **la seule autorité métier**.
  Next.js App Router **rend**, il n'accède jamais à la base — uniquement des
  Route Handlers BFF qui relaient vers Go. PostgreSQL est la seule source de
  vérité. Redis est du cache et de l'éphémère, jamais une autorité.
- **ADR-002** : **Rust est réservé aux composants gourmands en calcul**, jamais
  à la logique métier. Un composant Rust ne parle pas métier, communique par
  l'outbox et le stockage objet, n'écrit aucune table métier, ne porte aucun
  invariant financier, livre avec une preuve scellée, et **est retiré s'il ne
  montre pas de gain mesuré**. Aujourd'hui : le pipeline de dérivés d'images
  (`apps/media`, 640 lignes).

Conséquence à dire au propriétaire s'il demande « tout en Rust » : la couche de
rendu est TypeScript **par décision**. L'objectif réel est *Go pour toute
l'autorité métier, Rust là où il se justifie, PostgreSQL seule vérité, plus
une ligne de PHP*. Réécrire l'interface en Rust serait un autre projet.

---

## 3. La méthode, par domaine, dans cet ordre

1. Inventorier les routes réelles **depuis l'export du routeur**, jamais depuis
   le souvenir ou le nom des fichiers.
2. Caractériser le comportement Laravel en lisant le contrôleur **et** la vue.
3. Publier le contrat OpenAPI avant d'écrire le dépôt.
4. Écrire la migration PostgreSQL **réversible**, et prouver le cycle
   `up → down → up` sur `lms_v3_test` avant de toucher `lms_v3`.
5. Importer et réconcilier si la table source a des lignes.
6. Écrire le domaine Go, le dépôt, le handler.
7. Écrire l'écran Next, le BFF, les redirections 308.
8. Écrire les tests : contrat + intégration.
9. Comparer au miroir Laravel.
10. Sceller une preuve `prove-*.ps1` et la commiter avec son rapport.

### Invariants exigés de **chaque** tranche

- session vérifiée, CSRF sur toute écriture ;
- clé d'idempotence UUID sur toute écriture, rejeu **exact**, conflit de clé en
  **409** ;
- version optimiste `administration_version`, version périmée en **409** ;
- audit immuable dans `platform.audit_events` ;
- outbox transactionnelle dans `platform.outbox_events`, avec
  `contains_private_data:false` et **aucun titre, slug, icône, SEO, nom,
  adresse, code de suivi ni donnée personnelle dans la charge utile** ;
- redirections **308** pour chaque ancienne URL ;
- **jamais reproduire une mutation GET historique** — la redirection mène à
  l'écran, où il faut une écriture explicite ;
- montants en **unités mineures entières**, taux en **points de base**, jamais
  de flottant ;
- la matrice d'autorisation `internal/authorization/catalog.go` liste chaque
  opération avec sa permission, et son test vérifie un **compte exact** : il
  faut le mettre à jour à chaque ajout.

---

## 4. Faire tourner le projet en local

PostgreSQL 18 et Redis 8 vivent dans WSL (Ubuntu) ; Go et Next tournent
nativement sous Windows. Des ponts TCP relient les deux.

```bash
# 1. les services dans WSL
wsl.exe -d Ubuntu -u root -- systemctl start postgresql
wsl.exe -d Ubuntu -u root -- systemctl start redis-server

# 2. les ponts (détachés, sinon ils meurent avec la commande)
wsl.exe -d Ubuntu -- sh -lc 'nohup python3 /mnt/c/laragon/www/lms/scripts/platform/wsl-tcp-bridge.py --listen-host 127.0.0.1 --listen-port 15432 --target-host 127.0.0.1 --target-port 54320 >/tmp/bridge-pg.log 2>&1 &
nohup python3 /mnt/c/laragon/www/lms/scripts/platform/wsl-tcp-bridge.py --listen-host 127.0.0.1 --listen-port 16379 --target-host 127.0.0.1 --target-port 63790 >/tmp/bridge-redis.log 2>&1 &'
```

**L'API d'abord, Next ensuite** — jamais l'inverse, `start-web-windows.ps1`
échoue si l'API ne répond pas.

```bash
cd apps/backend
export GOCACHE=/c/laragon/www/lms/storage/app/windows-go-runtime/cache
export GOTMPDIR=/c/laragon/www/lms/storage/app/windows-go-runtime/tmp
export LMS_HTTP_ADDRESS=127.0.0.1:8081
export LMS_POSTGRES_URL="postgres://lms:lms_local_only_change_me@127.0.0.1:15432/lms_v3?sslmode=disable"
export LMS_REDIS_ADDRESS=127.0.0.1:16379
export LMS_REDIS_PASSWORD=lms_redis_local_only_change_me
export LMS_PUBLIC_WEB_URL=http://127.0.0.1:3000
go run ./cmd/api
```

```bash
cd apps/web
export LMS_API_INTERNAL_URL=http://127.0.0.1:8081
export NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:8081
./node_modules/.bin/next start -p 3000   # après npm run build
```

Migrations : `go run ./cmd/migrate -action up|down|version|status`, avec
`LMS_POSTGRES_URL` pointant sur la base visée.

---

## 5. Pièges — chacun a coûté une erreur réelle

### Base de test contre base de développement

**`LMS_TEST_POSTGRES_URL` doit désigner `lms_v3_test`, jamais `lms_v3`.** Les
fonctions de maintenance QA des migrations `00037`, `00038`, `00040`, `00048`,
`00058`, `00063` et `00078` ne se déverrouillent que si
`current_database()` finit par `_test`. Sur `lms_v3`, le grand livre reste
immuable comme l'exige la porte G6 : les assertions passent, le nettoyage
échoue, le test est rouge, et **chaque exécution laisse des comptes, commandes,
ventes et transactions que plus rien ne peut supprimer**. C'est arrivé : il
reste dans `lms_v3` des comptes `@example.test` et des lignes financières
inamovibles. **Ne les « nettoie » pas en affaiblissant un garde-fou G6.**

### Lancer la suite Go

```bash
export LMS_TEST_POSTGRES_URL="postgres://lms:lms_local_only_change_me@127.0.0.1:15432/lms_v3_test?sslmode=disable"
go test -p 1 -count=1 ./...
go vet -p 1 ./...
```

`-p 1` est **obligatoire** : des paquets en parallèle sur une base partagée
provoquent des `40001` (échec de sérialisation). `-count=1` l'est aussi, sinon
le cache masque un test d'intégration nouvellement écrit. Attendu aujourd'hui :
**72 paquets verts**, `go vet` muet.

### Les preuves

- Elles exigent **PowerShell 7** : 44 des 117 scripts utilisent
  `[SHA256]::HashData`, absent de PowerShell 5.1. Chemin :
  `C:\Users\PC\AppData\Local\Microsoft\WindowsApps\pwsh.exe`.
- Une preuve qui **écrit au grand livre** doit tourner contre `lms_v3_test`,
  avec le runtime rebranché dessus le temps de l'exécution, puis remis sur
  `lms_v3`. Voir `prove-store-order-administration.ps1`, qui porte un paramètre
  `-Database` pour ça.
- Un `:` juste après une variable PowerShell est un séparateur de portée :
  écrire `$($var):suite`, pas `$var:suite`.
- Nettoyage : **l'ordre des suppressions suit l'inverse des dépendances**. Les
  documents fiscaux référencent les remboursements, qui référencent les
  transactions ; les tentatives de paiement se suppriment avant la commande.
- Après chaque preuve, **vérifie qu'elle n'a rien laissé** par une requête de
  comptage. Deux exécutions de suite doivent passer.

### Écrire des fichiers

N'utilise pas un *heredoc* bash pour un fichier contenant des échappements
(`\r`, `\n`, `\x00`, des antislashs) : ils se font manger et produisent des
caractères de contrôle réels dans le source. Écris un script Python dans le
répertoire temporaire et exécute-le, ou utilise l'outil d'écriture de fichier.

### PostgreSQL

- **Un paramètre déclaré mais jamais utilisé fait échouer la préparation** :
  `could not determine data type of parameter $1`. C'est arrivé parce que la
  requête de comptage partageait ses arguments avec le `SELECT` sans utiliser
  la langue. Numérote les paramètres par requête.
- Une **instruction qui échoue dans une transaction l'avorte** : pas de
  `ON CONFLICT` spéculatif suivi d'un repli. Fais le remplacement explicite.
- Vérifie les **valeurs par défaut** avant de supposer qu'une création native
  marche : `commerce.products.id` et `commerce.product_media.id` n'en avaient
  aucune, l'import fournissant toujours la sienne. C'est la migration `00115`
  qui les a ajoutées.
- Un même invariant peut porter **deux contraintes sous deux noms** (celle de
  la colonne et celle du domaine) : `refunds_method_check` **et**
  `commerce_refund_method_valid`. Cherche-les toutes avant de modifier.
- Un `down` doit être **idempotent** : supprime avant d'ajouter.

### Next.js

- `components/theme/Icon.tsx` expose une **union fermée** de noms d'icônes. Un
  nom inventé ne casse qu'au `npm run build`, parfois seulement après
  invalidation de `.next/dev/types`. Vérifie le nom dans le fichier.
- Un module `server-only` ne doit **jamais** être importé par un composant
  client : sors les constantes partagées dans un module neutre.
- Un fichier de page n'exporte que la page : mets le rendu partagé entre deux
  pages dans un composant serveur à côté.
- `apps/web/next-env.d.ts` est régénéré par `next dev` et par `next build` avec
  un contenu différent. Ne le commite pas : `git checkout -- apps/web/next-env.d.ts`.
- Le BFF `apps/web/src/app/api/v3/admin/[...path]/route.ts` est une
  **liste blanche explicite**, pas un relais générique. Chaque route ajoutée y
  est validée avant d'être relayée.
- Lis `apps/web/AGENTS.md` : cette version de Next a des ruptures d'API, la
  documentation est dans `node_modules/next/dist/docs/`.

### Discipline des données

- **Ne crée jamais de donnée métier fictive.** Les preuves certifient les
  comptes exacts de `docs/migration-v3/data-catalog.mysql.json`.
- Aucun secret réel n'est versionné : seuls des gabarits
  `*_local_only_change_me`. `apps/web/.env.local` et `infra/.env` restent
  ignorés par git.
- J'ai détruit une catégorie importée en ciblant « la première ligne par
  `legacy_id` » dans une preuve. Elle a été restaurée à l'identique en
  rejouant les expressions déterministes de `cmd/import-commerce`. **Une preuve
  ne touche que des lignes qu'elle a créées**, et empreinte les lignes
  importées avant et après.

### Résidus connus, à laisser tels quels

- Un fichier vide `id` à la racine du dépôt, non suivi. Signalé, jamais
  supprimé — ce n'est pas à un agent de le décider.
- Un module Go mort à la racine (`/go.mod`, `/cmd`, `/internal`), à supprimer
  un jour.
- Des comptes `@example.test` et des lignes financières dans `lms_v3`, venant
  de preuves d'octobre et d'une suite lancée sur la mauvaise base. Immuables
  par conception.

---

## 6. La prochaine cible : `admin/jobs`

**L'inventaire est fait** :
[`INVENTAIRE-ADMIN-JOBS.md`](./INVENTAIRE-ADMIN-JOBS.md). Surface réelle **68
routes** (46 GET + 22 POST) sur 14 contrôleurs, découpée en neuf tranches J1 à
J9. **J1, J2 et J3 sont closes** (catégories d'offres, types de contrat,
niveaux d'expérience : 19 routes, migrations `00118` et `00119` sans nouvelle
table, preuves 26/26 et 19/19) : reprends à **J4**, les filtres par catégorie.

`admin/financial` (59 routes GET) vient **en dernier** dans l'admin, comme
`refund` est venu en dernier dans la boutique.

Ce qui existe déjà et qu'il ne faut pas refaire :

- le schéma `professional` porte **16 tables natives** d'emploi : `jobs`,
  `job_translations`, `job_categories`, `job_category_translations`,
  `job_employment_types` et leurs traductions, `job_experience_levels` et leurs
  traductions, `job_applications`, `job_application_events`, `job_interviews`,
  `job_recruiters`, `job_skills`, `job_alerts` ;
- un module Go `internal/career` existe déjà — **lis-le avant d'écrire** pour
  savoir ce qu'il couvre côté candidat ;
- `content.job_tags` existe aussi.

Ce qui manque côté cible, d'après le catalogue source (toutes ces tables sont à
**0 ligne**, donc aucune reprise de données) : `job_category_filters` et ses
options et traductions, `job_response_reasons` et ses traductions,
`job_requests` avec `job_request_attachments` et `job_request_share_items`,
`job_pipeline_events`, `job_reports`, `job_selected_filter_options`,
`user_resumes` et `user_resume_translations`.

L'inventaire relève **un défaut de sécurité** à corriger en J8 :
`POST admin/jobs/requests/{id}/moderate/store` n'appelle jamais `authorize()`,
donc tout compte administrateur peut approuver ou rejeter une candidature sans
détenir aucune permission d'emploi. Lis la section 4 de l'inventaire avant de
toucher aux candidatures.

Garde en tête que les inventaires mentent : celui d'`admin/store` a dû être
corrigé trois fois sur pièces — 50 routes annoncées contre 77 réelles, une
tranche dissoute dans une autre, une table qui n'appartenait à aucune route.
Recoupe toujours avec l'export du routeur.

---

## 7. Conventions de commit

Un commit par tranche sortie, avec sa migration, son module, son écran, ses
tests, sa preuve, son rapport et sa documentation. Le message dit **ce que la
source faisait mal et ce que la cible corrige**, pas seulement ce qui a été
ajouté. Exemple de forme, en français, sujet court puis corps explicatif :

```
feat(v3): commandes natives de la boutique, 28/28 (admin/store T9)

La derniere tranche d'admin/store a toucher l'argent, et sa route la plus mal
faite : le remboursement etait une mutation GET, sans garde contre le second
appel. [...]
```

Les commits de cette série se terminent par une ligne `Co-Authored-By:`.
Adapte-la à ton propre outil, ou retire-la — mais reste cohérent sur toute la
série.

**Ne pousse rien** : il n'y a pas de dépôt distant, et `master` doit rester au
commit pré-migration jusqu'à décision du propriétaire.

---

## 8. Ce qu'il ne faut pas faire

- Supprimer du code Laravel. **Rien n'est retiré avant que son domaine ne soit
  clos et prouvé.** Le repli Laravel sert encore 1 079 routes.
- Affaiblir un garde-fou de la porte G6 pour faire passer un nettoyage.
- Déclarer une tranche sortie sans preuve scellée **et** sans vérifier qu'elle
  ne laisse aucun résidu.
- Faire confiance à un inventaire sans le recouper avec l'export du routeur.
- Lancer la suite d'intégration sur `lms_v3`.
