# Module Recherche — exploitation et architecture

## Positionnement

Le module est un dépôt documentaire modéré intégré au LMS. Il ne prétend ni attribuer des DOI, ni réaliser une évaluation scientifique par les pairs. Les statuts affichés distinguent explicitement dépôt communautaire, publication externe, contenu déclaré évalué par les pairs, correction, retrait et rétractation.

Le feature flag `research_repository` contrôle le catalogue, la navigation, le panel, l’API et OAI-PMH. Les métadonnées publiques restent consultables lorsqu’un fichier est privé ou sous embargo. Les fichiers ne sont jamais servis depuis un chemin public.

## Installation

```powershell
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan migrate --force
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan db:seed --class=ResearchRepositorySeeder --force
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan optimize:clear
```

Le seeder est idempotent. Il crée les permissions panel/admin, les domaines FR/EN, les paramètres et une notice de démonstration sans écraser une configuration existante.

## Parcours éditorial

1. L’utilisateur vérifié crée un brouillon et confirme les droits.
2. Les métadonnées, contributeurs, affiliations, identifiants, références et fichiers sont ajoutés.
3. Les fichiers sont placés sur le disque privé `research_private` et identifiés par SHA-256.
4. La soumission passe au statut `submitted` et devient non modifiable.
5. La modération peut approuver, demander des corrections ou refuser.
6. Après publication, seuls le retrait ou la rétractation motivés sont autorisés. L’URL reste permanente.
7. Une correction, traduction ou nouvelle version peut être déposée comme notice liée, sans effacer la notice originale.

Les transitions sont contrôlées dans `ResearchWorkflowService` et toutes les décisions alimentent l’historique éditorial, les notifications et le journal d’audit professionnel.

## Fichiers et antivirus

Les PDF principaux sont contrôlés par MIME réel. Les annexes suivent la liste administrable des extensions. Taille, quota, checksum, niveau d’accès et embargo sont contrôlés avant diffusion.

Par défaut, `require_antivirus` est désactivé et l’interface indique honnêtement `not_configured`. Pour rendre l’antivirus obligatoire, installer ClamAV et configurer le chemin absolu du binaire :

```dotenv
RESEARCH_ANTIVIRUS_BINARY="C:\Program Files\ClamAV\clamscan.exe"
```

Puis exécuter les workers et le scheduler :

```powershell
php artisan queue:work --queue=research,default
php artisan schedule:work
```

La commande `research:scan-pending` distribue les fichiers en quarantaine. Un fichier `pending`, `failed` ou `infected` n’est jamais téléchargeable lorsque l’antivirus est obligatoire. Aucun bouton administrateur ne peut marquer manuellement un fichier comme sain.

## Métriques

Les événements utilisent des empreintes HMAC non réversibles. Les vues sont dédupliquées sur 30 minutes ; les téléchargements et lectures de fichiers le sont par visiteur et par jour. La commande suivante produit les agrégats journaliers :

```powershell
php artisan research:aggregate-metrics --date=2026-08-14
```

Elle est planifiée chaque nuit. Les chiffres sont des métriques internes transparentes et ne sont pas présentés comme certifiés COUNTER.

## Interfaces

- Catalogue : `/research`
- Notice permanente : `/research/{publicId}/{slug?}`
- Panel déposant : `/panel/research`
- Administration : `/{adminPrefix}/research`
- API versionnée : `/api/v2/research`
- Moissonnage Dublin Core : `/oai/research`
- Recherche globale : `/search`

Le catalogue prend en charge recherche par métadonnée, pertinence explicite, domaines, auteurs, institutions, langue, pays, années, licence, statut, texte disponible et tris. Les filtres restent dans l’URL et peuvent être enregistrés.

## Interopérabilité

- exports BibTeX, RIS et CSL-JSON ;
- OAI-PMH avec `oai_dc` ;
- JSON-LD `ScholarlyArticle`, `Book` ou `Dataset` ;
- métadonnées de citation et Open Graph ;
- DOI, ISBN, ISSN, PMID et Handle externes ;
- ORCID déclaré distinct d’un ORCID authentifié ;
- affiliations compatibles ROR ;
- relations correction, rétractation, traduction, chapitre, supplément et nouvelle version.

Le module n’attribue aucun DOI. Une valeur ORCID n’est jamais marquée vérifiée sans un futur flux OAuth autorisé.

## Intégrations LMS

Une publication peut être associée à des compétences, au portfolio de son propriétaire, à un cours géré par le déposant, à un projet ou à une startup dont il est membre actif. Seules les ressources publiques associées apparaissent sur la notice publique.

Commentaires, réponses, réactions, favoris, signalements, blocages, notifications et audit réutilisent les composants polymorphes de l’écosystème professionnel.

## Vérification

```powershell
php artisan test --filter=ResearchRepositoryTest
php artisan test
php artisan view:cache
php artisan route:list --path=research
```

Les tests dédiés couvrent catalogue, confidentialité, blocage, API, OAI-PMH, citations, dépôt, validation par type, fichiers privés, modération, références, relations, métriques et écrans panel/admin.
