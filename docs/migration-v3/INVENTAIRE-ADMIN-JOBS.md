# Inventaire du domaine `admin/jobs`

**Date :** 2026-11-15
**Objet :** étape 1 de la méthode par domaine — inventaire des routes, écrans,
tables, règles et dépendances avant toute migration.
**Source :** export réel du routeur Laravel (`storage/app/route_audit.json`,
1 916 routes), catalogue de données MySQL et schéma PostgreSQL appliqué
(version 117).

> L'export du routeur date du 12 août 2026. Il reste la vérité pour le côté
> Laravel, qu'on ne modifie pas : contrôle de cohérence, il donne exactement
> **77** routes pour `admin/store`, nombre vérifié tranche par tranche pendant
> la migration de ce domaine.

## 1. Surface réelle

L'audit des routes comptait **46 routes GET**. La surface complète, toutes
méthodes confondues, est de **68 routes** réparties sur **14 contrôleurs** :

| Méthode | Routes |
|---|---:|
| GET | 46 |
| POST | 22 |

| Contrôleur | Routes | Permission déclarée |
|---|---:|---|
| `JobsController` | 10 | `admin_jobs_lists`, `admin_jobs_create`, `admin_jobs_delete`, `admin_jobs_lists_export_excel` |
| `JobsCategoryController` | 7 | `admin_jobs_categories` |
| `JobsEmploymentTypeController` | 6 | `admin_jobs_employment_types` |
| `JobsExperienceLevelController` | 6 | `admin_jobs_experience_levels` |
| `JobsFilterController` | 6 | `admin_jobs_categories` |
| `JobsResponseReasonsController` | 6 | `admin_jobs_response_reasons` |
| `JobRequestsController` | 5 | `admin_jobs_requests_history` |
| `JobExtraDescriptionController` | 5 | `admin_jobs_create` |
| `JobFaqsController` | 5 | `admin_jobs_create` |
| `JobPrerequisitesController` | 5 | `admin_jobs_create` |
| `JobRequestDetailsController` | 3 | `admin_jobs_requests_details` |
| `JobsSettingsController` | 2 | `admin_jobs_settings` |
| `JobsFeaturedController` | 1 | `admin_jobs_featured` |
| `ProductFeaturedContentsController` | 1 | `admin_store_featured_products` |
| | **68** | |

**Périmètre.** Ce document couvre `admin/jobs` seulement. `panel/jobs` est un
domaine distinct — 32 routes, dont 24 GET — qui est le côté recruteur et
candidat, déjà partiellement natif (voir §4).

## 2. Ce qui existe déjà côté cible

C'est l'accélérateur de ce domaine : **le modèle de données principal est déjà
natif**, et un module Go le lit déjà.

Le schéma `professional` porte treize tables d'emploi : `jobs`,
`job_translations`, `job_categories`, `job_category_translations`,
`job_employment_types` et leurs traductions, `job_experience_levels` et leurs
traductions, `job_applications`, `job_application_events`, `job_interviews`,
`job_recruiters`, `job_skills`, `job_alerts`. `content.job_tags` existe aussi.

Le module `internal/career` (1 715 lignes) couvre le **côté public, candidat et
recruteur** — et rien de l'administration :

```
GET   /api/v3/jobs                                        liste publique
GET   /api/v3/jobs/{identifier}                           fiche publique
GET   /api/v3/me/jobs/{identifier}/application            contexte de candidature
POST  /api/v3/jobs/{identifier}/applications              candidater
GET   /api/v3/me/job-applications                         mes candidatures
POST  /api/v3/me/job-applications/{application}/withdraw  retirer
GET   /api/v3/recruiter/jobs/{identifier}/applications    file du recruteur
PATCH /api/v3/recruiter/jobs/{identifier}/applications/…  avancer le pipeline
POST  /api/v3/recruiter/jobs/{identifier}/applications/…/interviews
```

**Conséquence :** ce domaine n'a ni import ni réconciliation à faire pour ses
entités principales. Le travail est une couche d'administration par-dessus un
modèle existant, plus quelques tables manquantes.

## 3. Ce qui manque côté cible

Toutes les tables source listées ici sont à **0 ligne** : aucune reprise de
données, la conception cible est libre.

| Besoin | Source | État cible |
|---|---|---|
| Motifs de réponse | `job_response_reasons` + traductions | **absent** |
| Modération d'une candidature | colonnes de `job_requests` | **colonnes absentes** |
| Filtres par catégorie | `job_category_filters`, `_options`, leurs traductions, `job_selected_filter_options` | **absent** |
| FAQ d'une offre | `faqs` + `faq_translations` (partagées) | **absent** |
| Prérequis d'une offre | `prerequisites` (partagée) | **absent** |
| Descriptions additionnelles | `webinar_extra_descriptions` + traductions (partagées) | **absent** |
| Réglages du domaine | ligne JSON de `settings` | **absent** |
| Offres mises en avant | ligne JSON de `settings` | **absent** |
| CV téléchargeables | `user_resumes` + traductions | **absent**, voir §6 |
| Signalements | `job_reports` | **absent**, autre domaine |

### Deux écarts de colonnes à combler

`professional.jobs` ne porte pas `message_for_reviewer`, que le formulaire
d'édition écrit, ni de jeton de version optimiste
(`administration_version`) : aucune écriture administrative versionnée n'est
possible en l'état.

`professional.job_applications` ne porte aucune des quatre colonnes de
modération de la source — `moderator_id`, `job_reason_id`,
`reason_description`, `pinned` — ni le `pipeline_status` que
`job_application_events` remplace déjà. L'écran de modération est donc
inécrivable tel quel.

### Les trois tables partagées

`faqs`, `prerequisites` et `webinar_extra_descriptions` ne portent pas de
discriminant polymorphe : elles ont **une clé étrangère nullable par type de
propriétaire** — `webinar_id`, `bundle_id`, `upcoming_course_id`, `event_id`,
`job_id`. Elles sont donc partagées entre les cours, les lots, les cours à
venir, les événements et les offres.

Les trois étant à 0 ligne, la décision est la même que pour les FAQ produits
en T8 : **créer des tables natives par domaine** (`professional.job_faqs`,
`job_prerequisites`, `job_extra_descriptions`) plutôt que reproduire un modèle
partagé que rien n'oblige à garder. Les cours et les événements auront les
leurs quand leurs domaines viendront.

Noter que `prerequisites.prerequisite_id` pointe vers un autre élément : un
prérequis d'offre **est** une autre offre.

## 4. Défauts de la source, à corriger

### Une candidature peut être approuvée sans aucune permission

`JobRequestsController@storeModerateStatus` — `POST
admin/jobs/requests/{id}/moderate/store` — **n'appelle jamais `authorize()`**.
Le middleware `AdminAuthenticate` ne vérifie que `isAdmin()` ; les permissions
fines sont la responsabilité de chaque contrôleur. Donc **tout compte portant
un rôle d'administration peut approuver ou rejeter n'importe quelle
candidature**, sans détenir `admin_jobs_requests_history` ni aucune permission
d'emploi. L'action écrit `status`, `moderator_id`, `job_reason_id` et
`reason_description`.

C'est le défaut le plus grave relevé depuis le début de la migration. La cible
exigera `admin_jobs_requests_history`.

### Trois lectures échappent aussi au contrôle de permission

Même mécanisme, conséquence moindre : `JobsCategoryController@search`,
`JobsController@search` et `JobsController@getByCategoryId` n'appellent pas
`authorize()`. Elles rendent des titres de catégories, des titres d'offres et
les filtres d'une catégorie à tout administrateur.

### Dix mutations GET

```
admin/jobs/{id}/delete
admin/jobs/categories/{id}/delete
admin/jobs/employment-types/{id}/delete
admin/jobs/experience-levels/{id}/delete
admin/jobs/filters/{id}/delete
admin/jobs/response-reasons/{id}/delete
admin/jobs/requests/{id}/delete
admin/jobs/{job_id}/faqs/{id}/delete
admin/jobs/{job_id}/prerequisites/{id}/delete
admin/jobs/{job_id}/extra-description/{id}/delete
```

Chacune redirigera en 308 vers l'écran natif, sans jamais muter sur un GET.

### Une route fourre-tout qui change un statut

`GET admin/jobs/{id}/{status}` → `JobsController@changeStatus`. N'importe quel
chemin de deux segments sous un identifiant d'offre change son statut, en
lecture. C'est à la fois une mutation GET et une route non bornée. La cible
exposera un `PATCH .../status` versionné et explicite.

### Supprimer un enfant ne demande que le droit de créer

Les trois contrôleurs enfants gardent leurs cinq actions, **suppression
comprise**, derrière `admin_jobs_create`, alors que `admin_jobs_delete`
existe. La cible rendra la suppression à `admin_jobs_delete`.

### Un écran d'emploi qui sert la boutique

`GET admin/jobs/featured/featured-products` est servie par
`ProductFeaturedContentsController@featuredProducts`, le contrôleur **de la
boutique**, qui autorise `admin_store_featured_products` et rend la vue des
produits mis en avant. C'est une erreur de routage de la source : l'écran des
offres mises en avant est `admin/jobs/featured`
(`JobsFeaturedController@index`). Cette route est déjà couverte, côté
comportement, par la tranche T11 d'`admin/store` ; elle redirigera vers
`/panel/admin/store-settings` et non vers un écran d'emploi.

### Pas de permission de filtre

`JobsFilterController` garde ses six routes derrière `admin_jobs_categories`.
Contrairement à la boutique, où `admin_store_discounts_edit` existait sans être
utilisée, **il n'existe pas de permission `admin_jobs_filters`** : c'est donc
un choix de la source, pas un défaut, et la cible le conserve.

## 5. Permissions disponibles

Quinze permissions d'administration existent déjà en base :

```
admin_jobs                        admin_jobs_employment_types
admin_jobs_categories             admin_jobs_experience_levels
admin_jobs_create                 admin_jobs_featured
admin_jobs_delete                 admin_jobs_lists
admin_jobs_lists_export_excel     admin_jobs_requests_details
admin_jobs_response_reasons       admin_jobs_requests_history
admin_jobs_settings               admin_job_comments
admin_job_send_notification
```

`admin_job_comments` appartient au domaine des commentaires, comme la réponse
aux avis produits. `admin_job_send_notification` garde deux actions de
`JobsController` qui **ne sont pas routées sous `admin/jobs`** et sortent donc
de ce périmètre.

## 6. Découpage proposé

Ordonné par dépendance puis par risque, le référentiel d'abord.

| # | Tranche | Routes | Nouvelles tables | Dépend de |
|---|---|---:|---:|---|
| J1 | Catégories d'offres | 7 | 0 | — |
| J2 | Types de contrat | 6 | 0 | — |
| J3 | Niveaux d'expérience | 6 | 0 | — |
| J4 | Filtres par catégorie | 6 | 5 | J1 |
| J5 | Motifs de réponse | 6 | 2 | — |
| J6 | Fiche de l'offre | 10 | 0 (+2 colonnes) | J1 à J4 |
| J7 | FAQ, prérequis, descriptions | 15 | 5 | J6 |
| J8 | Candidatures et modération | 8 | 0 (+4 colonnes) | J5, J6 |
| J9 | Réglages et mise en avant | 3 | 2 | J6 |
| | **total** | **67** | **14** | |

Les cinq tables de J4 sont `job_category_filters` et ses traductions,
`job_category_filter_options` et les leurs, et `job_selected_filter_options`.
Les cinq de J7 sont `job_faqs` et ses traductions, `job_prerequisites` — sans
traduction, la source n'en a pas, un prérequis pointant vers une autre offre —
et `job_extra_descriptions` avec les siennes.

La soixante-huitième route est
`admin/jobs/featured/featured-products` : elle appartient à la boutique et est
déjà traitée (§4).

**J1 à J3 en premier.** Les trois tables et leurs traductions existent déjà
natives : ces tranches n'ont aucune migration, seulement un module, un écran et
une preuve. C'est le coût d'entrée le plus faible, et J4 puis J6 en dépendent.

**J8 porte le défaut de sécurité.** Sa preuve devra montrer qu'un compte
administrateur sans `admin_jobs_requests_history` reçoit **403** sur la
modération — ce que la source laissait passer.

**J7 est la plus large en routes** (quinze) mais la plus répétitive : trois
contrôleurs de cinq actions au même modèle. Un seul module Go peut porter les
trois enfants, comme `storeproducts` porte les FAQ produits.

## 7. Points de vigilance

- **Aucune mutation GET reproduite.** Dix anciennes routes doivent rediriger en
  308 vers l'écran natif, et la route fourre-tout `{id}/{status}` aussi.
- **Les CV ne sont pas migrés.** `JobRequestDetailsController@downloadResume`
  et `@downloadSharedItem` servent des fichiers depuis `user_resumes` et
  `job_request_share_items`, absentes de la cible ;
  `professional.job_applications.resume_legacy_id` n'est qu'un pointeur
  héritée. J8 devra soit créer ces tables, soit exposer le détail sans le
  téléchargement et le dire. À trancher sur pièces au moment de J8, pas
  maintenant.
- **Montants en unités mineures.** `professional.jobs` porte déjà
  `fixed_salary_minor`, `min_salary_minor`, `max_salary_minor` : la cible est
  correcte, ne pas la contourner.
- **Les exports sont bornés.** `JobsController@exportExcel` et
  `JobRequestsController@exportExcel` construisent un tableau sans limite ;
  les exports natifs plafonnent à 100 000 lignes et neutralisent l'injection de
  formule, comme ceux de la boutique.
- **Ne pas empiéter sur `career`.** Le module existant porte le côté candidat
  et recruteur. L'administration lit les mêmes tables mais n'a pas à réécrire
  ses lectures ; si un besoin se recoupe, exposer une fonction du dépôt
  existant plutôt que dupliquer la requête.

## 8. Avancement

| # | Tranche | État | Preuve |
|---|---|---|---|
| J1 | Catégories d'offres | **close**, 7/7 | `prove-job-category-administration.ps1`, 26/26 |
| J2 | Types de contrat | **close**, 6/6 | `prove-job-referential-administration.ps1`, 19/19 |
| J3 | Niveaux d'expérience | **close**, 6/6 | même preuve, chaque invariant sur les deux |
| J4 à J9 | — | à faire | — |

**19 routes sur 68.** J1 n'a créé aucune table : les quatre défauts qu'elle
corrige — suppression en cascade silencieuse, position calculée par
`count(*) + 1`, recherche sans contrôle d'autorisation, sous-titre d'une
sous-catégorie jamais validé — sont décrits dans le README, section
« Catégories natives des offres d'emploi ». La profondeur de l'arbre est
désormais bornée à deux niveaux par un déclencheur de la base.

J2 et J3 ont été prises ensemble, et c'est une décision à assumer : la source
en faisait deux contrôleurs **identiques** — même écran, même formulaire, même
validation — que seules deux permissions séparaient. Le module
`internal/jobreferentials` prend le référentiel en paramètre, un écran sert les
deux pages, et la preuve vérifie chaque invariant **sur les deux tables**. Les
deux permissions restent distinctes, vérifié par une session qui n'en porte
qu'une.

**Suite : J4** (filtres par catégorie), qui dépend de J1, puis **J6** (fiche de
l'offre). J4 est la première tranche du domaine à créer des tables : cinq,
toutes vides dans la source.
