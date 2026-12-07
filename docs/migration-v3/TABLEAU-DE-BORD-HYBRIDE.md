# Tableau de bord de la migration hybride

## Décision de lancement

La cible de lancement migre toutes les surfaces publiques et le panel
utilisateur vers Next.js et Go. L'administration reste rendue par Laravel.
Rust reste limité aux traitements médias définis par l'ADR-002.

Le tableau de bord est disponible à l'adresse :

```text
/panel/admin/migration
```

Il exige la même session et la même autorisation d'exploitation que
`/panel/admin/operations`. Son API interne, protégée de la même manière, est :

```text
GET /api/v3/admin/migration-status
```

## Mesures affichées

- routes de navigation/lecture GET publiques et panel, natives et restantes ;
- progression par domaine, priorité de migration et niveau de risque ;
- matrice d'autorité Laravel/Next.js/Go/PostgreSQL/Redis/Rust ;
- jalons de lancement et preuves attendues ;
- administration explicitement exclue et conservée sous Laravel ;
- anciennes routes API Laravel encore à retirer ;
- contrôleurs Laravel entièrement couverts, partiels ou encore référencés ;
- fichiers suivis par Git et fichiers touchés depuis `master` ;
- changements courants non validés et fichiers non suivis ;
- modules et fichiers Go, Next.js et Rust ;
- migrations PostgreSQL, opérations OpenAPI, preuves et rapports ;
- résultats du dernier audit et de la dernière vérification ;
- dernière preuve scellée du pipeline Rust ;
- historique réel des commits de la branche.

Le nombre de fichiers inchangés n'est jamais présenté comme du travail restant.
Une route peut nécessiter plusieurs fichiers et un fichier peut couvrir plusieurs
routes. Le travail restant est donc mesuré par les routes et les contrôleurs,
tandis que les fichiers montrent l'activité réelle du dépôt.

La couverture des routes affichée est une couverture structurelle des routes
`GET`. Les mutations ne sont pas assimilées à des pages : elles sont suivies
par les opérations OpenAPI Go et les preuves de workflow. Cette séparation
évite de présenter une page Next.js comme la preuve qu'une écriture métier a
déjà quitté Laravel.

## Actualisation

L'écran relit l'état du dépôt toutes les dix secondes lorsque l'onglet est
visible. Il ne lance pas les suites de tests à chaque rafraîchissement.

Pour recalculer l'audit et enregistrer une vérification complète :

```powershell
cd C:\laragon\www\lms\apps\web
npm run migration:verify
```

Le rapport courant des tests est généré dans
`storage/app/migration-verification.json`. Il reste hors Git. L'audit courant
des routes est généré dans `storage/app/route-migration-current-audit.json`.
La matrice courante des domaines est générée dans
`storage/app/hybrid-route-matrix.json`.
Les rapports scellés destinés à Git restent dans
`docs/migration-v3/reports/`.

Options utiles pendant le développement :

```powershell
pwsh -File scripts/platform/verify-hybrid-migration.ps1 -SkipGoTests -SkipNextBuild -UseExistingNextBuild
```

Un contrôle ignoré apparaît comme `not_run`, jamais comme réussi. Si Cargo
n'est pas installé, Rust apparaît `unavailable` et la dernière preuve scellée
reste affichée séparément.

## Sécurité et exploitation

- aucune donnée personnelle, credential ou valeur métier n'est exposée ;
- la réponse est `no-store` ;
- une personne non connectée reçoit `401` sur l'API ;
- une personne sans permission d'exploitation reçoit `403` ;
- l'HTML échappe les sujets de commit et chemins relatifs affichés ;
- le tableau n'écrit ni dans MySQL ni dans PostgreSQL.
