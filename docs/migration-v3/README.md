# Migration intégrale LMS v3

Ce dossier suit la reconstruction complète de l'application vers Go, Next.js,
PostgreSQL et Redis. Laravel reste la référence fonctionnelle jusqu'à la
validation de la parité de chaque domaine.

## Décisions verrouillées

- Go est l'autorité métier de la cible.
- Next.js App Router fournit le rendu Web et l'interactivité React.
- PostgreSQL devient la source de vérité.
- Redis reste un accélérateur et un transport éphémère, jamais la vérité
  financière ou contractuelle.
- L'API publique cible est versionnée sous `/api/v3`.
- Le backend commence sous forme de monolithe modulaire.
- Les écritures produisant des événements utiliseront une outbox PostgreSQL.
- Laravel n'est supprimé qu'après une version stable sans repli.
- Rust a désormais un périmètre explicite : le calcul en processus annexes,
  jamais l'autorité métier. Voir
  [`ADR-002-perimetre-rust.md`](./ADR-002-perimetre-rust.md), qui remplace la
  dernière conséquence de l'ADR-001.

Le programme détaillé, ses portes de validation, ses critères de sécurité et
sa séquence de bascule sont décrits dans
[`PLAN-MIGRATION-INTEGRALE.md`](./PLAN-MIGRATION-INTEGRALE.md).

Le suivi vivant de la stratégie de lancement — administration Laravel,
surfaces publiques et panel sous Next.js/Go — est documenté dans
[`TABLEAU-DE-BORD-HYBRIDE.md`](./TABLEAU-DE-BORD-HYBRIDE.md). Le tableau est
servi à `/panel/admin/migration` et se recalcule depuis Git, l'audit des routes
et les preuves du dépôt.

## État des portes

| Porte | Objet | État |
|---|---|---|
| G0 | Inventaire, sauvegarde et référence Laravel | Validé le 2026-09-23 |
| G1 | Socle Go/Next/PostgreSQL/Redis reproductible | Validé le 2026-09-23 |
| G2 | Tranche verticale Recherche | En cours — catalogue, gestion éditoriale, interopérabilité, fichiers natifs et interactions communautaires validés |
| G3 | Import complet MySQL vers PostgreSQL | Validé le 2026-10-06 — instantané, anonymisation, restauration et CDC supervisé éprouvés |
| G4 | Identité, sessions et permissions Go | Validé le 2026-10-06 — identité, MFA, autorisations et livraison SMTP réelle |
| G5 | Migration fonctionnelle par domaine | En cours — cours, packs, Blog, Forums, Événements, écosystème, carrière, Recherche, notifications et GPS professionnel natif validés |
| G6 | Commerce, paiements et registre financier | En cours — panier, commandes, promotions, paiements, webhooks, grand livre, rapprochement, reversements et preuves fiscales immuables validés ; certification prestataire/juridictions restante |
| G7 | Administration et exploitation | En cours — écrans natifs, audit, permissions et preuves d'exploitation livrés par domaine |
| G8 | Bascule générale et extinction de Laravel | Non commencé |

## Première fondation livrée

- serveur HTTP Go avec arrêt contrôlé ;
- endpoints `/health/live`, `/health/ready` et `/api/v3/meta` ;
- journalisation structurée et identifiants de requête ;
- en-têtes de sécurité de base ;
- tests unitaires du transport HTTP ;
- environnement de développement PostgreSQL 18 et Redis 8 isolé sur le réseau
  privé WSL.

## Avancement G2 du 23 septembre 2026

- schéma PostgreSQL Recherche de 23 tables appliqué, annulé puis réappliqué,
  y compris commentaires, réactions, favoris et signalements ;
- export Laravel sans donnée d’authentification sensible et import Go
  transactionnel, réconcilié et idempotent ;
- catalogue, domaines, détail, filtres, tri et pagination disponibles sous
  `/api/v3/research` ;
- contrat OpenAPI 3.1 publié dans `apps/backend/api/openapi.v3.json` ;
- catalogue et fiche Next.js rendus avec les assets, classes, polices,
  icônes et disposition exacts du thème Laravel existant ;
- instantané Recherche v2 réconcilié (SHA-256
  `1c3b06beee0f2ef76524c877396fe299b93b0e7af42a9c55a5d9ebbf8af6096c`),
  rejoué deux fois sans doublon ;
- comparaison MySQL/PostgreSQL réussie sur les publications, traductions,
  domaines, métriques, commentaires, réactions et favoris ;
- commentaire public et compteurs sociaux contrôlés dans le rendu Next réel ;
- test PostgreSQL dédié validant qu’un brouillon privé, son texte et ses
  fichiers privés ne traversent ni le catalogue, ni la recherche, ni le détail ;
- mesure locale sur 50 requêtes : p95 catalogue `27,36 ms`, p95 détail
  `33,57 ms`, sans échec ;
- lint, TypeScript strict, tests Go, `go vet` et build Next de production
  réussis ;
- Laravel reste la route publique de référence tant que les scénarios de
  confidentialité, les budgets de performance et le canari ne sont pas
  validés.

## Avancement G3 du 23 septembre 2026

- catalogue exact des **414 tables**, **2 665 lignes**, **687 clés étrangères**
  et **135 tables à risque** généré dans
  [`DATA-CATALOG.md`](./DATA-CATALOG.md) ;
- chaque table possède désormais un domaine, une décision, une vague, un
  schéma cible, une stratégie d’identifiant, ses dépendances et ses risques ;
- aucune table ne reste sans arbitrage et aucune suppression automatique n’est
  autorisée ;
- les conventions UTC, booléens, JSONB, UTF-8, montants en unités mineures,
  UUID publics et rejeu des deltas sont versionnées dans le catalogue ;
- export cohérent v2 sous verrou initial bref puis transaction
  `REPEATABLE READ` de **408 tables / 2 127 lignes** en 104 lots NDJSON, hors
  tables techniques à reconstruire ;
- position de reprise MySQL capturée avec l'instantané :
  `binlog.000091:1125623` ;
- chaque lot et le manifeste ont été contrôlés par SHA-256 et par nombre de
  lignes ; manifeste sécurisé hors du répertoire Web :
  `325a243d8b4a5a45f16f30872e4a9f0347189a495ea5adf2d66cc6f8b10cd765` ;
- chargement PostgreSQL idempotent du run
  `94db81e5-d924-4edd-ad25-479a161eba79`, puis matérialisation de l'état source
  courant sur **2 127 lignes** ;
- capture CDC MySQL chiffrée par TLS avec un compte dédié limité aux droits de
  réplication et configuration privée hors du répertoire Web ;
- test de continuité réversible : deux transactions capturées, appliquées une
  seule fois et rejouées sans doublon, checkpoint final
  `binlog.000092:2880`, backlog nul et donnée source restaurée à l'identique ;
- normalisation CDC explicite des types `ENUM`, `SET`, `BIT`, JSON et binaires
  afin que les images du binlog restent identiques au format de l'instantané ;
- **448 contrôles** de réconciliation réussis sur la migration, Recherche et
  Identité, sans quarantaine, dérive de schéma ni échec d'application ;
- rapport attesté par SHA-256 :
  [`reports/mysql-v2-94db81e5.json`](./reports/mysql-v2-94db81e5.json), empreinte
  `5f817ad5beb23177832925c52fbc7a888c4d4c0d34592938f5826bab029c134f` ;
- fondation Identité alimentée depuis l'état courant CDC : **7 comptes**,
  **4 rôles**, **683 permissions** et **793 attributions**, avec conservation
  exacte des empreintes de mot de passe et invalidation des anciens jetons de
  session persistants.
- instantané hors production anonymisé v3 reconstruit depuis zéro dans
  `lms_v3_test` : **408 tables / 2 127 lignes / 104 lots**, **45 lignes** et
  **79 champs** neutralisés ; empreinte du manifeste
  `7de14df6401a5cd0d9a407ad639ec6a621b9e4799bdedf13234dd1710857f15d` ;
- reconstruction PostgreSQL depuis cet instantané anonymisé validée avec le
  run `80515e47-9291-4ea5-879a-d1047f8d01d1` et le rapport
  [`reports/sanitized-restore-test-r2.json`](./reports/sanitized-restore-test-r2.json)
  d’empreinte
  `409d565eb890027a3e3ec6a8dcf6211e9b2aba8ba9c889538d68151af516ccf5`.

L'anonymisation hors production, le service CDC supervisé, les alertes
d'exploitation et l'exercice de reprise prolongé ont ensuite été livrés et
validés intégralement le 6 octobre 2026 dans les sections suivantes.

### Supervision continue de la migration CDC

- la migration réversible `00055_cdc_worker_heartbeats.sql` ajoute un registre
  opérationnel sans identifiant source, secret ni contenu métier. Son cycle
  réel `54 -> 55 -> 54 -> 55` a été validé sur `lms_v3_test`, puis la version
  55 a été appliquée à la base principale ;
- capture et application publient leur état, leur dernière réussite et des
  compteurs non sensibles. `cdc-watchdog` échoue en cas de capture absente,
  heartbeat périmé, backlog excessif, erreur d’application ou évolution de
  schéma non revue ;
- sous Windows/WSL, `start-cdc-windows.ps1` garde la distribution active avec
  un processus Windows caché. Le service systemd natif est livré pour Linux,
  mais reste désactivé sur WSL afin d’éviter une double capture ;
- `run-cdc-supervisor.sh` construit une seule fois les trois binaires, maintient
  capture et application continue, contrôle leur PID et exécute le watchdog
  toutes les quinze secondes. Une défaillance fait sortir le superviseur afin
  que l’hôte puisse le redémarrer et alerter ;
- la construction supervisée désactive explicitement l'estampillage VCS Go. Le
  grand arbre Laravel/Next modifié ne peut ainsi plus bloquer indéfiniment un
  redémarrage CDC sur un `git status`, sans changer le binaire métier ;
- l’exercice prolongé a observé deux heartbeats sains séparés de 53 secondes,
  un arrêt `SIGTERM` propre, l’application du backlog puis un état final sans
  retard, erreur ni dérive ;
- la preuve réversible réelle a modifié puis restauré `settings.id=1` dans
  MySQL. Les **2 transactions** ont été capturées et appliquées une seule fois,
  le checkpoint a avancé de `binlog.000092:2880` à `binlog.000094:822`, et les
  valeurs source/cible restaurées sont strictement égales ;
- `prove-cdc-runtime.ps1` vérifie le processus Windows, le watchdog, la file,
  le checkpoint et l’égalité source/cible, puis publie un rapport attesté dans
  [`reports/cdc-runtime-v3.json`](./reports/cdc-runtime-v3.json), empreinte
  `b0079d2235633c7156bb0668575de5273bcdcb418baaa979b807d501ffa33cef`.

### Exercice final de rotation et restauration G3

- `prove-cdc-binlog-rotation.ps1` a provoqué une rotation réelle et contrôlée
  de `binlog.000094` vers `binlog.000095`, puis une modification réversible de
  `settings.id=1`. Le checkpoint a suivi le nouveau fichier jusqu'à
  `binlog.000095:822`, les deux transactions ont été appliquées une seule fois
  et la valeur finale source/cible est identique ;
- la preuve de rotation est conservée dans
  [`reports/cdc-binlog-rotation-v3.json`](./reports/cdc-binlog-rotation-v3.json),
  empreinte
  `b2cb85b788ff478955cb40e5ed2c3675d1d8999945d65170616561bc8bb2db34` ;
- `prove-snapshot-restore.ps1` génère un catalogue exact neuf, capture un
  instantané cohérent hors du répertoire Web, le vérifie, l'anonymise avec une
  clé éphémère, recrée exclusivement `lms_v3_test`, réapplique les 55
  migrations et reconstruit Recherche puis Identité ;
- l'exercice final a restauré **408 tables / 2 127 lignes / 104 lots** depuis
  `binlog.000095:822`. **45 lignes** et **79 champs** ont été neutralisés, les
  448 contrôles de migration, Recherche et Identité ont réussi, sans ligne en
  quarantaine, backlog, échec d'application ou dérive de schéma ;
- le run restauré `454567dd-2a42-4234-b1d8-32753ffa3ed7` et ses huit assertions
  sont attestés dans
  [`reports/snapshot-restore-v3.json`](./reports/snapshot-restore-v3.json),
  empreinte
  `cbfcf60f9d20ea1678e100dac82c70a2620b5d69d1cbd5fe37fc19b701d80eca`.

La porte G3 est validée : le service CDC supervisé, son alerte fail-closed, la
rotation des binlogs et la restauration complète sont désormais reproductibles
et attestés.

## Avancement G4 du 23 septembre 2026

- sessions opaques dont seul le SHA-256 est stocké, jeton CSRF lié à la
  session, cookies `HttpOnly`/`SameSite`, rotation et révocation globale ;
- vérification directe des empreintes Laravel bcrypt et Argon2id conservées
  pendant l’import ; rôles et **683 permissions** relus exclusivement côté
  serveur ;
- limitation Redis des connexions et challenges avec réponse anti-énumération,
  contrôle d’origine et journalisation sans secret ;
- endpoints Go `/api/v3/auth/login`, `/me`, `/logout`, `/logout-all`,
  `/email/request`, `/email/verify`, `/password/forgot` et `/password/reset` ;
- challenges à usage unique : code à six chiffres et jeton de lien stockés sous
  forme de HMAC, contenu de livraison chiffré AES-GCM et expiration en base ;
- remplacement du mot de passe sous transaction, incrément de la version
  d’authentification et révocation de toutes les sessions existantes ;
- worker SMTP chiffré avec modèle FAUCON TECH texte/HTML, lien et code,
  traitement transactionnel de l’outbox, bail, reprise exponentielle et
  terminal d’échec après cinq tentatives ;
- migrations 9, 10 et 11 testées en cycle `up/down/up` dans `lms_v3_test`, puis
  appliquées sur `lms_v3` ;
- preuve d’exécution : connexion avec une empreinte Laravel existante, lecture
  du principal, déconnexion, refus de l’origine étrangère, limitation à la
  septième tentative et création d’un challenge HTTP `202` sans secret dans
  l’outbox ;
- tests Go complets et `go vet` verts après l’ajout des parcours d’identité et
  du transport SMTP.

À ce stade historique, G4 restait ouverte pour la matrice d’autorisation et la
livraison SMTP cible. Ces deux points sont désormais validés plus bas. L’envoi
externe du worker reste désactivé par défaut et exige toujours une activation
explicite par environnement.

### Inscription native et intégration Next.js

- migration 12 ajoutant les consentements versionnés, horodatés et auditables ;
- inscription native `POST /api/v3/auth/register` sous transaction sérialisable,
  sans passage par le contrôleur Laravel historique ;
- validation stricte du rôle public, de l’adresse, du mot de passe et de
  l’acceptation des conditions, avec limitation Redis et conflits normalisés ;
- empreinte bcrypt compatible avec les comptes importés, session provisoire
  opaque et challenge de vérification créé dans le même parcours ;
- reprise d’une inscription existante uniquement après authentification du mot
  de passe fourni, sans révéler l’existence d’un compte à un tiers ;
- formulaire d’inscription, connexion, vérification, oubli et réinitialisation
  réunis dans la même fenêtre Next.js, sans navigation vers une page isolée ;
- contrat OpenAPI v3 enrichi et validé, tests Go, `go vet`, lint, TypeScript et
  build Next.js réussis ;
- preuve réelle Next.js BFF → Go → PostgreSQL → Redis : création `201`, lecture
  `/me` `200`, deux cookies sécurisés, même principal non vérifié et challenge
  de confirmation présent ; le compte temporaire de contrôle a ensuite été
  supprimé proprement ;
- contrôle visuel desktop et mobile : panneau actif correctement aligné,
  panneaux inactifs retirés de l’accessibilité et contenu mobile défilable dans
  la hauteur disponible.

La vérification de l’adresse est désormais imposée par le middleware Go sur
les ressources métier protégées. Les validations finales de la matrice et du
transport SMTP sont documentées ci-dessous.

### Entrées d’authentification unifiées

- les accès directs `/login`, `/register`, `/forget-password`, l’alias
  `/forgot-password` et `/verification` sont désormais des routes Next
  natives qui renvoient vers l’unique fenêtre React montée sur l’accueil ;
- les clics internes vers ces mêmes chemins sont interceptés sans navigation
  et ouvrent directement le bon panneau. Les liens avec modificateur,
  externes ou explicitement exclus conservent leur comportement normal ;
- la vérification ouverte sans défi ne présente plus un formulaire
  inutilisable : elle demande l’adresse, émet le défi Go, puis affiche les six
  cases. Après validation sans session active, l’utilisateur revient au
  panneau de connexion avec une confirmation explicite ;
- les retours sont limités aux chemins locaux. Une tentative de `redirect`
  externe est supprimée ; le défi et son jeton sont retirés de la barre
  d’adresse dès leur transfert en mémoire React, puis le mode d’authentification
  est nettoyé à la fermeture de la fenêtre ;
- les anciennes URLs `reset-password/{token}` et les confirmations Laravel
  signées restent volontairement sur le repli historique tant que leur
  adaptateur de compatibilité cryptographique n’est pas validé ;
- `prove-auth-entry.ps1` contrôle les cinq entrées, l’alias, un retour local,
  le refus d’une redirection externe, la conservation d’un lien Go de
  vérification et la disponibilité de l’accueil modal. Le rapport
  [`reports/auth-entry-v3.json`](./reports/auth-entry-v3.json) est réussi et
  porte l’empreinte SHA-256
  `14de8433af3f89691066f28afebdffff5e44bebb103d960612ac91d8b4a93872` ;
- un contrôle Chrome sur le build de production confirme que `?auth=register`
  ouvre la bonne fenêtre à 390 px sans débordement horizontal et que
  `?auth=verification` expose l’adresse e-mail et l’action d’envoi du code ;
- les origines locales `127.0.0.1`, `localhost` et `lms.test` sont autorisées
  explicitement par le serveur Next de développement. Les ressources
  d’hydratation ne sont donc plus bloquées lorsque Laragon ou l’URL IP locale
  est utilisé.

### Appareils et sessions du compte

- les sessions actives peuvent désormais être consultées et révoquées depuis
  `/panel/security/sessions`, dans le shell et le design historiques. L’entrée
  « Appareils et sessions » n’apparaît dans la navigation que pour un compte
  authentifié ;
- `GET /api/v3/auth/sessions` place la session courante en premier et n’expose
  que l’UUID public et les horodatages. Jetons, empreintes, agent utilisateur
  et adresse IP ne traversent jamais le DTO ;
- `DELETE /api/v3/auth/sessions/{session}` exige cookie lié, origine autorisée
  et CSRF. La propriété est revérifiée sous transaction sérialisable, une
  session étrangère ou déjà révoquée retourne le même `404`, et la révocation
  de la session courante supprime les cookies ;
- chaque révocation réussie produit exactement un événement d’authentification
  et un audit sans donnée privée. La liste et la mutation utilisent toujours
  `Cache-Control: private, no-store`, y compris après passage dans le BFF ;
- le contrat OpenAPI 3.1, les tests HTTP, service et PostgreSQL couvrent le tri,
  l’isolation, le rejeu et les compteurs d’audit ;
- `prove-session-security.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, liste privée `200`, **2 sessions**, SSR `200`, révocation
  `200`, rejeu `404`, session d’un autre compte `404`, **1 session restante**
  et preuve persistée `1|1|1|1`. Les données temporaires sont supprimées en fin
  de preuve.

Les suites Go et `go vet`, ESLint, TypeScript strict et le build Next de
production sont verts. L’audit npm des dépendances runtime ne remonte aucune
vulnérabilité connue. La matrice de parité qui manquait alors est désormais
validée plus bas.

### MFA TOTP et codes de secours

- la migration réversible `00054_identity_totp_mfa.sql` crée méthodes TOTP,
  codes de secours et défis de connexion. Son cycle réel
  `53 -> 54 -> 53 -> 54` a été validé sur `lms_v3_test`, puis la version 54 a
  été appliquée à la base principale ;
- le secret TOTP de 160 bits est chiffré par AES-256-GCM avec association au
  compte. La clé provient de `LMS_MFA_ENCRYPTION_KEY`, obligatoire en
  production ; aucun secret brut n’est persisté, journalisé ou réaffiché après
  confirmation ;
- l’activation exige une session, le CSRF lié, une adresse vérifiée et un code
  TOTP valide. Dix codes de secours aléatoires sont révélés une seule fois,
  puis seulement conservés sous HMAC-SHA-256 ;
- une connexion avec mot de passe valide ne crée plus de session lorsqu’une
  méthode active existe. Elle émet un défi de cinq minutes, lié aux empreintes
  réseau et navigateur, puis exige TOTP ou un code de secours. Le défi est
  limité à cinq échecs et protégé par Redis ;
- le même pas TOTP ne peut jamais être rejoué. Chaque code de secours est à
  usage unique, la version d’authentification invalide les défis après un
  changement de mot de passe, et l’activation/désactivation révoque les autres
  sessions ;
- la fenêtre de connexion Next bascule vers l’étape MFA sans quitter la page.
  L’espace « Appareils et authentification » permet configuration par QR code,
  confirmation, copie ponctuelle des codes de secours et désactivation selon
  le design existant ;
- sept routes et leurs schémas sont publiés dans OpenAPI. Les tests Go couvrent
  enrôlement, chiffrement, TOTP, code erroné, anti-rejeu, secours, désactivation,
  audit et retour au login simple ;
- `prove-mfa-workflow.ps1` traverse réellement Next BFF → Go → Redis →
  PostgreSQL : enrôlement `201`, confirmation `200`, **10 codes**, étape mot de
  passe sans cookie, code erroné `422`, TOTP `200`, rejeu `422`, secours `200`,
  **9 codes restants**, désactivation `200`, écran SSR `200` et absence de
  secret brut dans la base/audit. La preuve d’audit attendue est
  **1 activation / 2 connexions MFA / 1 désactivation**.

À ce stade, la dernière sous-partie d’autorisation de G4 est traitée par la
matrice ci-dessous ; la validation SMTP cible reste ensuite le seul verrou.

### Matrice d’autorisation Laravel → Go

- les **421 opérations** publiées par OpenAPI sont désormais classées dans une
  matrice calculée et testée : accès public, défi anonyme, session vérifiée,
  permission, administration et politique de ressource ;
- le contrat refuse toute nouvelle opération non classée, toute mutation
  authentifiée sans CSRF annoncé et toute route administrative sans permission
  Laravel explicite ;
- les routes de gouvernance des inscriptions déclarent maintenant les droits
  historiques précis : consultation, ajout manuel, blocage et restauration ;
- les invariants de propriété sont documentés route par route pour les cours,
  candidatures, conversations, contrats freelance, startups, produits,
  commandes, contenus sociaux, Forums et Événements ;
- `authorization-audit` compare la matrice aux données PostgreSQL et à l’état
  MySQL matérialisé. La preuve du 5 novembre 2026 confirme **683/683 définitions
  de permissions**, **793/793 attributions** et **4/4 rôles**, sans divergence
  ni permission manquante ;
- le rapport complet est conservé dans
  [`reports/authorization-v3.json`](./reports/authorization-v3.json) et la
  preuve, d’empreinte
  `29b9c8886fd595a5f3bb639379dfb0d533d84232b247cb45fcb72fce7ca916a5`, est reproductible avec
  `scripts/platform/prove-authorization-parity.ps1`.

La parité d’autorisation G4 est donc validée.

### Livraison SMTP Go vers Brevo

- la compatibilité avec la convention Laravel est explicite : `tls` et
  `starttls` utilisent STARTTLS après la bannière SMTP ; `ssl` et
  `implicit_tls` utilisent TLS dès la connexion. Cette distinction corrige le
  risque d’échec sur les ports Brevo 587/2525 ;
- `prove-smtp-delivery.ps1` crée un compte de preuve éphémère, demande un code
  au travers de Next BFF → API Go, puis exécute le worker Go avec les variables
  Brevo existantes, sans imprimer les identifiants SMTP ;
- la preuve réelle du 6 octobre 2026 a reçu `202`, puis l’acceptation SMTP sur
  `smtp-relay.brevo.com:2525` avec STARTTLS. L’événement a été publié en une
  seule tentative (`1|1|1|1|1`) ; le code et le jeton sont restés chiffrés et
  aucune adresse ni secret brut n’a été placé dans l’outbox (`1|1|1`) ;
- l’adresse de preuve utilisait un alias du destinataire Gmail déjà validé. Le
  compte, le challenge et l’événement temporaires ont été nettoyés, et la file
  de livraison est revenue à zéro ;
- le transport reste opt-in avec `LMS_SMTP_ENABLED=false` par défaut. La liste
  documentée des variables accepte les valeurs Laravel existantes sans modifier
  leur sens.

G4 est maintenant validée intégralement : identité, sessions, vérification,
récupération, MFA, autorisations et livraison transactionnelle réelle.

## Avancement G5 du 23 septembre 2026

### Catalogue public des cours

- migration 13 réversible créant le schéma normalisé `learning` : catégories,
  traductions, cours, chapitres et éléments de chapitre, avec UUID publics,
  prix en unités mineures, index de visibilité et recherche PostgreSQL ;
- cycle `up/down/up` validé dans `lms_v3_test`, puis migration appliquée à
  `lms_v3` ;
- import idempotent depuis l’état MySQL courant matérialisé par le CDC :
  **1 catégorie, 2 cours, 2 chapitres et 5 éléments**, réconciliés exactement
  après plusieurs exécutions ;
- endpoints Go publics `/api/v3/courses`, `/api/v3/courses/categories` et
  `/api/v3/courses/{identifier}`, avec filtres, tri, pagination, traductions et
  chargement du programme ;
- exclusion serveur des cours privés, réservés aux étudiants, inactifs ou
  supprimés, démontrée par un test d’intégration PostgreSQL autonome ;
- aucune clé primaire historique, coordonnée privée ou modèle de persistance
  brut exposé par les DTO publics ;
- pages Next.js `/classes` et `/course/{slug}` rendues avec les mêmes classes,
  composants, SVG Iconsax, espacements et feuilles de style que Laravel ;
- médias historiques servis directement par Next sous les mêmes chemins
  `/store/...` au moyen d’une jonction Windows ou d’un lien POSIX, avec copie
  sûre en repli : les pages ne dépendent plus du serveur Laragon pour leurs
  images ;
- preuve HTTP réelle : catalogue, détail, programme et JPEG accessibles avec
  Laragon arrêté ; filtres gratuit, payant et catégorie conformes ;
- mesure locale sur 50 requêtes de catalogue : p95 `8,39 ms`, sans échec ;
- tests Go incluant PostgreSQL, `go vet`, validation OpenAPI, lint, TypeScript
  strict et build Next.js de production réussis.

### Inscriptions, contenus et progression

- migration 14 réversible séparant explicitement les droits pédagogiques du
  futur registre financier : inscriptions, leçons, sessions, quiz, questions,
  réponses, devoirs, tentatives, validations, dernière consultation et temps
  d’étude ;
- aucun secret de visioconférence, clé fournisseur, lien hôte ou réponse
  correcte n’est présent dans les DTO apprenant ;
- projection traçable des ventes historiques vers les droits d’accès, sans
  faire de `sales` la table d’autorisation de la nouvelle plateforme ;
- import exact et idempotent : **2 inscriptions, 2 leçons, 1 session, 1 quiz,
  1 question, 3 réponses, 1 devoir, 2 tentatives, 1 validation et 84 sessions
  d’activité** ;
- endpoint protégé `/api/v3/me/courses` et espace
  `/api/v3/learning/{identifier}` exigeant session active, adresse vérifiée et
  inscription non révoquée/non expirée ;
- mutation de progression protégée par cookie de session, CSRF, contrôle
  d’accès serveur et transaction sérialisable ; les quiz et devoirs ne peuvent
  jamais être validés manuellement ;
- contenu HTML historique conservé en base mais rendu comme texte inerte dans
  cette première tranche, afin qu’aucun balisage auteur non assaini ne soit
  exécuté par le nouveau frontend ;
- événements d’outbox et audits générés uniquement lors d’un changement réel :
  preuve HTTP de rejeu donnant **1 événement et 1 audit** après deux requêtes
  identiques ;
- preuve HTTP réelle sur un compte inscrit : 2 cours accessibles, validation
  puis réouverture d’une leçon, progression temporaire recalculée à **50 %**,
  et état de contrôle entièrement restauré après le test ;
- contrat OpenAPI enrichi, tests d’authentification, vérification, CSRF et
  idempotence ajoutés, suite Go complète et `go vet` réussis.
- lecteur Next.js initial `/course/{slug}/learning` branché sur la session Go,
  avec le composant et les classes historiques `learning-page`, programme
  responsive, progression en direct et ouverture de la fenêtre de connexion
  intégrée lorsqu’aucune session n’est disponible ;
- proxy Next strictement limité aux routes pédagogiques autorisées, corps de
  mutation plafonné à 8 Kio et transfert des cookies/CSRF sans jeton JWT dans
  le navigateur ;
- preuve SSR authentifiée : page `200`, titre, leçon et progression présents,
  BFF `200`; sans session, la même page reste `200` et ouvre l’accès sécurisé,
  tandis que le BFF retourne `401`.

### Exécution sécurisée des quiz

- migration 15 réversible validée en cycle `up/down/up`, y compris avec une
  tentative native ouverte conservée puis transformée en état `expired`,
  ajoutant les tentatives natives, la sélection immuable des questions et les
  réponses structurées sans altérer la tentative historique importée ;
- tentative créée sous verrou transactionnel par apprenant et quiz : cinq
  répétitions du test concurrent démontrent que deux démarrages simultanés
  retournent un seul identifiant et ne consomment qu’une tentative ;
- limites historiques conservées : tentative comptée au démarrage, reprise
  d’une tentative ouverte, nouvelle tentative interdite après réussite,
  seuil, pénalité, limite de temps, nombre maximal de tentatives et expiration
  liée à l’inscription ;
- questions limitées ou aléatoires figées au démarrage afin qu’un
  rafraîchissement ne change jamais l’épreuve en cours ;
- aucune propriété de correction n’est envoyée avant la soumission ; les
  questions descriptives passent en attente de revue humaine ;
- correction, validation de progression, outbox et audit exécutés dans la
  même transaction ; une soumission rejouée rend le résultat fermé sans
  doubler note, événement ou validation ;
- endpoints protégés d’aperçu, démarrage/reprise, lecture et soumission,
  documentés dans OpenAPI, avec session vérifiée, CSRF, appartenance de la
  tentative et corps plafonné à 256 Kio ;
- interface React intégrée au lecteur Next existant, sans nouvelle charte :
  cartes, boutons, responsive, couleurs et SVG Iconsax du thème sont réutilisés,
  avec minuterie locale et serveur autoritaire, réponses, feedback et nouvelle
  tentative sans rechargement de page ;
- proxy Next adapté aux UUID déterministes importés tout en conservant une
  allowlist hexadécimale canonique stricte ;
- preuve HTTP Next BFF → Go → PostgreSQL : 1 question, aucune fuite avant
  soumission, résultat `passed` à **10/10**, progression **66,67 %**, rejeu
  volontaire avec une mauvaise réponse restant **10/10**, et compteurs
  **2 événements / 2 audits / 1 validation** ; toutes les données de contrôle
  ont ensuite été restaurées.

### Revue formateur des réponses descriptives

- migration 17 réversible ajoutant réviseur, commentaire pédagogique, date de
  revue, mise à jour et clé d’idempotence à chaque réponse descriptive ; cycle
  réel `down/up` validé sur la base de test ;
- une réponse descriptive omise vaut désormais zéro et ne peut plus bloquer une
  tentative indéfiniment dans l’état `waiting` ; seules les réponses réellement
  rédigées rejoignent la file de correction ;
- file formateur paginée et filtrable, détail privé et notation par question,
  tous limités aux quiz dont le compte connecté est le créateur ; aucune adresse
  ou coordonnée privée de l’apprenant n’est exposée ;
- la dernière correction recalcule atomiquement la note globale, le seuil de
  réussite et la validation pédagogique ; une renotation insuffisante ne retire
  que la validation `quiz_passed` concernée ;
- même clé et même note : rejeu sans écriture ; même clé et contenu différent :
  conflit `409` ; les mutations utilisent CSRF, limite de corps, UUID publics,
  verrou transactionnel, événement d’outbox et audit ;
- page React `/panel/quizzes/reviews` dans le design existant : recherche,
  filtres, liste, réponse en texte inerte, note, commentaire et mise à jour sans
  rechargement ; le lecteur apprenant interroge la correction toutes les 15
  secondes uniquement lorsque l’onglet est visible ;
- preuve runtime Next BFF → Go → PostgreSQL : soumission `waiting`, file à **1**,
  page formateur `200`, correction **8/10**, feedback restitué à l’apprenant,
  statut `passed`, progression **100 %**, rejeu stable et compteurs **3
  événements / 3 audits / 1 validation** ; nettoyage final exact.

### Soumission et correction sécurisées des devoirs

- migration 16 réversible ajoutant le fil privé apprenant–formateur, les
  horodatages de correction, le réviseur et les clés d’idempotence de
  soumission et de notation ; une tentative native sans identifiant Laravel a
  été conservée lors d’un cycle réel `up/down/up` ;
- import idempotent des historiques et messages Laravel, avec réconciliation
  exacte et conservation des métadonnées de pièces jointes sans exposer leurs
  chemins de stockage dans les DTO ;
- un seul historique par apprenant et devoir, créé sous verrou transactionnel,
  avec échéance liée à l’inscription, accès différé, nombre de tentatives et
  verrouillage après réussite appliqués côté Go ;
- deux soumissions concurrentes portant la même clé créent un seul message et
  ne consomment qu’une tentative ; un rejeu de notation ne crée ni second
  feedback, ni second événement, ni nouvelle validation ;
- seul le créateur UUID du devoir peut noter la copie concernée ; la note est
  bornée par le barème, une réussite crée la validation pédagogique et une
  révision insuffisante ne retire que la validation issue de ce devoir ;
- endpoints apprenant et formateur protégés par session vérifiée, CSRF,
  appartenance, clés d’idempotence et plafonds de corps, documentés dans le
  contrat OpenAPI ;
- interface React intégrée au lecteur Next sans changer le thème : statut,
  barème, échéance, tentatives, échanges, envoi sans rechargement, conservation
  du texte en cas d’erreur et actualisation de la correction toutes les 15
  secondes lorsque l’onglet est visible ;
- file de correction formateur React `/panel/assignments/reviews`, rendue dans
  le shell public existant : recherche, filtre par statut, pagination, détail
  privé, historique des échanges et notation sans rechargement ; les requêtes
  sont limitées aux devoirs créés par le formateur connecté et passent par un
  BFF Next à liste blanche ;
- test PostgreSQL réel avec deux identités distinctes : auto-notation refusée,
  note formateur **15/20**, progression créée une fois, **1 tentative / 2
  messages / 1 validation / 2 événements / 2 audits** ; suite Go complète,
  `go vet`, lint, TypeScript strict et build Next.js réussis ;
- preuve runtime complète via les pages et BFF Next : page apprenant `200`,
  soumission `pending`, rejeu limité à **1 tentative**, file formateur à **1
  résultat**, page de correction `200`, résultat final `passed` à **15/20** et
  progression **100 %** ; le nettoyage laisse **0** cours, tentative, session
  ou message de contrôle, sans modifier la tentative Laravel importée.

### Pièces jointes privées des devoirs

- migration 19 réversible ajoutant les ressources fournies avec un devoir ; le
  cycle PostgreSQL réel `19 -> 18 -> 19` est validé sur la base de test et la
  migration est appliquée sur la base principale ;
- import idempotent de `webinar_assignment_attachments` avec réconciliation
  exacte ; un chemin vide est conservé comme ressource indisponible au lieu
  d'être silencieusement perdu ; la source actuelle contient zéro ressource et
  zéro pièce jointe de fil à reprendre ;
- dépôt multipart apprenant jusqu'à 25 Mo par défaut, liste blanche
  d'extensions, comparaison extension/MIME réel, nom aléatoire, permissions
  privées, SHA-256 et stockage hors du répertoire public ;
- les réponses JSON n'exposent jamais `storage_disk` ou `storage_path` : elles
  retournent seulement le nom, le MIME, la taille et une route contrôlée ;
- téléchargement autorisé côté Go pour l'apprenant concerné, le créateur du
  devoir ou une permission administrative explicite ; le BFF Next transmet le
  flux et les plages HTTP avec `private, no-store` et `nosniff` ;
- interface React conservant le thème existant : sélection de fichier,
  validation de taille, titre, envoi `FormData` sans rechargement, documents du
  devoir et liens de téléchargement dans les deux fils apprenant/formateur ;
- tests unitaires du stockage, du MIME, de la taille, de la traversée de chemin
  et du téléchargement, plus test PostgreSQL réel d'autorisation des deux
  participants et refus d'un compte tiers ;
- preuve runtime Next BFF → Go → PostgreSQL : une seule soumission après rejeu,
  checksum exact, chemin masqué, téléchargement **200** pour l'apprenant et le
  formateur, **401** sans session et **404** pour un tiers ; notation finale
  **15/20**, progression **100 %**, puis nettoyage de la base et du fichier
  physique à **0**.

### Ressources pédagogiques privées des cours

- migration 20 réversible créant les fichiers pédagogiques et leurs
  traductions, avec source, accessibilité, droit de téléchargement, délai
  d'accès, état antivirus, checksum et métadonnées techniques ; cycle réel
  `20 -> 19 -> 20` validé sur la base de test puis version 20 appliquée aux
  bases de test et principale ;
- import idempotent des tables Laravel `files` et `file_translations`, avec
  réconciliation exacte ; la source actuelle ne contient aucun fichier de
  cours à reprendre et les deux cibles restent donc exactement à zéro après
  import ;
- le lecteur charge maintenant les éléments `file`, leur traduction et leur
  disponibilité, sans exposer `source_kind`, `storage_disk`, `storage_path` ou
  l'URL externe ; seule une route de téléchargement contrôlée est fournie
  lorsque la ressource est effectivement accessible ;
- l'accès est décidé côté Go : apprenant avec inscription active et délai
  écoulé, créateur/formateur du cours ou permission administrative ; les
  fichiers locaux sont diffusés en `private, no-store` et les redirections
  externes refusent tout protocole autre que HTTP(S) ainsi que les URLs avec
  identifiants intégrés ;
- le BFF Next transmet les flux binaires et les plages HTTP sans suivre la
  redirection côté serveur ; l'interface React du lecteur réutilise Iconsax et
  le thème existant pour afficher le type, la taille annoncée, l'état différé
  et l'action de téléchargement ;
- tests unitaires, contrat OpenAPI et test PostgreSQL réel couvrent
  traduction, absence de fuite, accès apprenant/formateur, refus d'un tiers et
  délai futur ; suites Go et `go vet` réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : page et action en **200**,
  octets et checksum exacts, **401** sans session, **404** pour un tiers,
  progression **100 %**, fichier masqué pendant le délai (**404**) mais encore
  accessible au formateur (**200**) ; nettoyage final exact de la base, des
  sessions et du fichier physique.

### Sessions en direct et preuve de présence

- migration 21 réversible séparant les destinations privées des métadonnées
  pédagogiques et ajoutant une présence dédupliquée par session et apprenant ;
  cycle PostgreSQL réel `21 -> 20 -> 21` validé sur la base de test puis
  version 21 appliquée aux deux bases ;
- import idempotent des liens HTTPS des sessions Laravel et des éventuelles
  lignes `session_attendance`, avec réconciliation exacte ; la source actuelle
  contient **1 session / 1 destination / 0 présence**, comme chacune des deux
  cibles après import ;
- l'aperçu autorisé expose fournisseur, horaire, durée, fenêtre et route
  interne, mais jamais l'URL du fournisseur ; apprenant inscrit, délai d'accès,
  formateur, administrateur, date d'ouverture et date de fermeture sont
  revérifiés par Go ;
- la jonction est une mutation CSRF : elle ne retourne qu'une URL HTTP(S)
  validée sans identifiants intégrés, crée au plus une présence, un événement
  d'outbox et un audit, et distingue clairement preuve d'accès et participation
  complète ;
- composant React intégré au lecteur existant : horaire localisé, état
  verrouillé/programmé/ouvert/terminé, rafraîchissement discret toutes les 60
  secondes lorsque l'onglet est visible, et ouverture sans recharger le LMS ;
- tests handler, URL dangereuse et intégration PostgreSQL réelle couvrent CSRF,
  traduction, absence de fuite, formateur, tiers, rejeu et fenêtre future ; le
  contrat OpenAPI décrit l'aperçu et la mutation ;
- preuve runtime Next BFF → Go → PostgreSQL : aperçu `joinable`, destination
  masquée, **401** sans session, **404** pour un tiers, premier accès créant
  exactement **1 présence / 1 événement / 1 audit**, rejeu sans doublon,
  progression **100 %**, puis état futur `scheduled` et jonction refusée en
  **409** ; nettoyage final exact.

### Notes personnelles privées par contenu

- migration 22 réversible créant une note unique par apprenant et contenu,
  avec texte, pièce jointe privée, checksum, état de contrôle et dates ; cycle
  PostgreSQL réel `22 -> 21 -> 22` validé sur la base de test puis appliqué aux
  bases de test et principale ;
- import idempotent de `course_personal_notes`, avec résolution stricte du type
  polymorphe Laravel vers l'élément pédagogique PostgreSQL et réconciliation
  exacte ; la source actuelle contient zéro note, donc les deux cibles restent
  exactement à zéro après import ;
- lecture, création, modification et suppression limitées au propriétaire ayant
  encore une inscription active au cours ; absence et refus d'accès utilisent
  la même réponse afin de ne pas révéler l'existence d'une note ;
- pièces jointes jusqu'à 25 Mo dans le stockage privé, contrôle extension/MIME,
  SHA-256, nom aléatoire, permissions `0600`, route de téléchargement liée au
  cours et réponses sans disque ni chemin physique ;
- remplacement transactionnel de la référence puis suppression de l'ancien
  objet, suppression de la note et de son fichier, nettoyage des fichiers
  multipart temporaires, journal d'audit et événement d'outbox à chaque
  mutation ;
- composant React intégré sous chaque contenu du lecteur sans modifier le
  thème : zone repliable, compteur, ajout/remplacement/retrait de fichier,
  conservation du document lors d'une simple modification JSON, confirmation
  avant suppression et aucune recharge de page ;
- tests handler et PostgreSQL réel couvrant CSRF, isolement entre comptes,
  absence de fuite, remplacement, suppression et compteurs d'audit ; contrat
  OpenAPI complété ;
- preuve runtime Next BFF → Go → PostgreSQL : page `200`, création depuis un
  état `404`, octets exacts, téléchargement propriétaire **200**, anonyme
  **401**, tiers **404**, même UUID après remplacement, premier fichier supprimé
  au remplacement, second supprimé avec la note, puis retour à `404` et
  exactement **4 événements / 4 audits** ; nettoyage final à zéro.

### Calendrier pédagogique privé et dérivé

- reprise fidèle du contrôleur Laravel : le calendrier reste un agrégat calculé
  et aucune table mutable en double n'est créée ; la V1 Go couvre les données
  dont la migration est déjà autoritative dans PostgreSQL ;
- endpoint authentifié `GET /api/v3/me/calendar`, avec bornes journalières
  converties depuis un fuseau IANA, intervalle maximal de 370 jours et réponse
  `private, no-store` ;
- cinq événements issus de la source pédagogique : début de cours, fin d'accès,
  session en direct, expiration de quiz et échéance de devoir ; titres
  localisés, état de preuve et route interne contrôlée, sans URL de fournisseur
  ni secret de session ;
- requête unique paginée par période, dernière inscription retenue par cours,
  isolation par compte dès la première CTE et chargement sans N+1 ;
- page Next.js `/panel/calendar` dans le shell et le thème existants : grille
  mensuelle, agenda du jour, filtres par type, mois précédent/suivant,
  actualisation sans rechargement et adaptation au fuseau du navigateur ;
- tests handler pour l'authentification, le fuseau et les bornes, contrat
  OpenAPI, et test PostgreSQL réel des cinq types, des preuves terminées, des
  chemins contrôlés et du refus d'un autre compte ;
- preuve runtime Next BFF → Go → PostgreSQL : page **200**, exactement **5**
  événements pour le cours de contrôle, **3** preuves terminées, aucun lien de
  fournisseur exposé, **0** événement pour le compte tiers et **401** sans
  session ; nettoyage final exact du cours et des sessions temporaires.

### Carnet unifié de résultats

- endpoint authentifié `GET /api/v3/me/results` réunissant les tentatives de
  quiz et les devoirs remis, avec filtres type, statut, recherche, cours, tri et
  pagination bornée ;
- statuts Laravel normalisés sans perdre leur sens : réussi, échoué, en
  correction, en cours et expiré ; conservation de la note brute, du barème,
  du seuil, du numéro de tentative et calcul transparent du pourcentage ;
- statistiques globales calculées sur les données autoritatives : total,
  réussites, échecs, éléments en attente/en cours, expirations et moyenne des
  évaluations effectivement notées ;
- identité du formateur limitée à son nom d'affichage ; aucun e-mail,
  téléphone, chemin de stockage ou réponse privée n'est exposé dans la liste ;
- page Next.js `/panel/results` conforme au thème : indicateurs, filtres et
  navigation client sans rechargement complet, cartes responsives et accès au
  cours concerné ; ajout de « Mes résultats » à la navigation Apprendre ;
- tests handler, contrat OpenAPI et test PostgreSQL réel couvrant les deux
  types, le pourcentage, le filtre par cours, la pagination et l'isolation d'un
  compte tiers ;
- preuve runtime : page **200**, exactement **2 résultats** (quiz et devoir),
  chacun à **80 %**, aucune coordonnée privée, **0** résultat pour le tiers et
  **401** sans session ; nettoyage final exact.

### Rapport pédagogique privé du formateur

- nouvel annuaire privé `GET /api/v3/instructor/courses` et page Next.js
  `/panel/courses` reprenant « Mes cours » : recherche, statut, type, tri,
  pagination, synthèse globale, nombre d'apprenants, cours terminés et
  corrections en attente ; lien « Mes cours formateur » visible uniquement aux
  rôles formateur, organisation et administrateur dans le shell ;
- calcul de la liste en deux requêtes agrégées fixes, sans boucle SQL par cours,
  et délégation globale strictement fondée sur le rôle administrateur ; une
  permission de panel ordinaire ne permet jamais de consulter les cours d'un
  autre formateur ;
- inventaire du contrôleur Laravel `WebinarStatisticController` puis séparation
  explicite des indicateurs pédagogiques et des données de ventes/visites, qui
  restent réservées à leurs futurs domaines financiers et analytiques ;
- endpoint Go `GET /api/v3/instructor/courses/{identifier}/report` accessible
  seulement au créateur, au formateur du cours ou à un administrateur ayant la
  délégation globale liée à son rôle ; une permission de panel ordinaire ne
  contourne jamais la propriété du cours, et un tiers reçoit `404` afin de ne
  pas révéler l'existence d'un rapport privé ;
- progression dérivée des complétions, activité mensuelle, temps total, états
  quiz/devoirs, moyennes normalisées, sessions en direct et présence, avec
  liste d'apprenants filtrable et paginée ; les calculs sont agrégés en trois
  requêtes fixes au lieu des requêtes N+1 historiques par apprenant ;
- DTO volontairement minimal : UUID public et nom d'affichage uniquement ;
  aucun e-mail, téléphone, réponse d'évaluation, fichier ou chemin de stockage
  ne traverse l'API ;
- page Next.js `/panel/courses/{identifier}/report`, BFF privé `no-store`,
  indicateurs, graphique annuel léger, filtres client, pagination, cartes
  responsives et liens vers les files de correction, en conservant le shell,
  Iconsax, les couleurs et les espacements du LMS ;
- tests handler, contrat OpenAPI et test PostgreSQL réel couvrant autorisation,
  permission administrative, progression, activité, quiz, devoir, présence,
  filtres et refus d'un compte tiers ; suites Go, `go vet`, ESLint, TypeScript
  strict et build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : page **200**, progression
  **100 %**, temps **60 minutes**, moyennes quiz/devoir **80 %**, présence
  comptée, aucune donnée de contact, compte apprenant refusé en **404** et
  anonyme en **401** ; l'annuaire formateur retourne exactement le cours de
  contrôle et **0** cours à l'apprenant ; nettoyage final exact à zéro.

### Gouvernance autoritative des inscriptions

- migration 23 réversible enrichissant `learning.enrollments` avec acteur de
  révocation, motif borné, dernier administrateur de durée et date de changement
  d'état ; cycle réel `22 -> 23 -> 22 -> 23` validé sur la base de test puis
  version 23 appliquée aux bases de test et principale ;
- abandon du détournement historique d'une vente manuelle comme droit d'accès :
  l'inscription pédagogique PostgreSQL est désormais la source autoritative,
  tandis que ventes et paiements restent dans leur futur domaine financier ;
- six routes Go réservées strictement au rôle `admin` pour lister/rechercher,
  accorder, limiter, révoquer avec motif et restaurer un accès ; une permission
  de panel portée par un formateur ne donne jamais cette délégation ;
- toutes les mutations utilisent CSRF, JSON strict borné, UUID publics,
  transaction sérialisable, verrou consultatif et clé d'idempotence liée à
  l'acteur et au contenu exact de la requête ; le rejeu retourne la même
  inscription et une clé réutilisée avec un autre contenu produit `409` ;
- interdiction d'inscrire le créateur ou le formateur à son propre cours,
  détection de l'accès actif en double, expiration effective calculée sans tâche
  différée, restauration contrôlée et durée explicite ou dérivée des jours
  d'accès du cours ;
- audit immuable et outbox transactionnelle pour chaque changement ; aucune
  adresse e-mail, téléphone ou donnée de paiement n'est retournée aux listes ou
  sélecteurs ;
- écran Next.js `/panel/admin/enrollments` conforme au shell, au thème et aux
  icônes existants : indicateurs, filtres partageables, recherche d'apprenant et
  de cours, formulaires accessibles, actions AJAX et mise en page responsive ;
  le lien n'apparaît dans la navigation qu'au rôle administrateur ;
- contrat OpenAPI complété et tests handler/PostgreSQL réel couvrant rôle strict,
  CSRF, payload inconnu, idempotence, doublon, propriétaire, durée, révocation,
  perte d'accès, restauration, audit et outbox ; suites Go, `go vet`, ESLint,
  TypeScript strict et build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : page **200**, création active,
  rejeu avec le même UUID, liste/options à **1**, accès apprenant **1 → 0 → 1**
  autour de la révocation/restauration, exactement **4 événements / 4 audits**,
  non-admin **403**, anonyme **401** et nettoyage final `0|0|0|0`.

### Inscription gratuite sans vente fictive

- migration 24 réversible créant `learning.course_prerequisites`, avec relation
  unique, interdiction d'un cours prérequis de lui-même, ordre d'affichage et
  index dans les deux sens ; cycles PostgreSQL réels `23 → 24 → 23 → 24`
  validés sur la base de test puis version 24 appliquée à la base principale ;
- import `import-learning` étendu aux prérequis historiques avec résolution par
  identifiant de cours et réconciliation dédiée ; le catalogue source actuel
  contient **0** relation, mais la structure est prête pour les deltas et les
  futures créations natives sans ignorer la règle métier ;
- remplacement de l'ancienne route Laravel `/course/{slug}/free`, qui créait
  une vente à montant zéro, par `POST /api/v3/courses/{identifier}/enroll-free`
  écrivant exclusivement dans `learning.enrollments` avec `source_kind=free` ;
- règles d'admission vérifiées dans une transaction sérialisable : cours actif
  et public, prix nul, utilisateur différent du créateur/formateur, inscription
  non dupliquée, capacité disponible, session en direct encore ouverte et tous
  les prérequis obligatoires accessibles ; les accès expirés sont exclus ;
- mutation protégée par session vérifiée, CSRF, corps JSON vide strict et borné,
  UUID d'idempotence lié au compte et au cours, verrou consultatif, audit et
  outbox transactionnels ; le rejeu retourne la même inscription sans seconde
  ligne ni second événement ;
- fiche Next.js enrichie avec prérequis reliés, état obligatoire/recommandé et
  bouton React « S'inscrire gratuitement » ; la BFF transmet uniquement la
  route autorisée, le bouton conserve sa clé lors d'un échec, ouvre la fenêtre
  de connexion si nécessaire et accède directement au lecteur après succès,
  sans rechargement de la fiche ni changement du thème ;
- contrat OpenAPI et tests handler/PostgreSQL réel couvrant CSRF, JSON inconnu,
  règle de prérequis, tarif payant, capacité, propriétaire, doublon, durée,
  idempotence, audit, outbox et apparition dans l'espace d'apprentissage ;
  suites Go, `go vet`, ESLint, TypeScript strict et build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : fiche et prérequis **200**, refus
  initial **409 `course_prerequisite_required`**, création **201**, accès dérivé
  de **10 jours**, rejeu avec le même UUID, exactement **1 inscription / 1
  événement / 1 audit**, source `free`, cours et lecteur visibles, aucune table
  de vente dans le domaine PostgreSQL et anonyme refusé **403** ; nettoyage
  final exact `0|0|0|0|0`.

### Panier de cours autoritatif et temps réel

- inventaire du panier Laravel, de ses règles `checkCourseForSale` et de ses
  dépendances commerciales ; les tables source `cart`, `orders` et
  `order_items` contiennent actuellement **0 ligne**, tandis que les deux ventes
  historiques restent hors de cette tranche et ne sont ni modifiées ni
  réinterprétées ;
- migration 25 réversible créant le domaine PostgreSQL `commerce` et
  `commerce.cart_items`, avec UUID public, propriété stricte par compte,
  unicité compte/cours, quantité forcée à un pour les cours et clés étrangères
  autoritatives ; cycle réel `24 → 25 → 24 → 25` validé sur la base de test,
  puis version 25 appliquée à la base principale ;
- routes privées `GET /api/v3/me/cart`,
  `POST /api/v3/cart/courses/{identifier}` et
  `DELETE /api/v3/cart/items/{identifier}` ; session et e-mail vérifiés, CSRF,
  corps JSON vide strict, UUID d'idempotence lié au compte et à la charge utile,
  transactions sérialisables, verrou par cours, audit et outbox ;
- prix, devise, titre et admissibilité sont toujours relus depuis PostgreSQL :
  le navigateur n'envoie aucun montant ; cours gratuit, propriétaire/formateur,
  accès déjà possédé, cours fermé, capacité atteinte et prérequis manquant sont
  refusés avant toute écriture ; plusieurs devises sont totalisées séparément
  afin de ne jamais produire une addition financière incorrecte ;
- conservation de la sémantique historique `updateOrCreate` : ajouter deux fois
  le même cours ne duplique pas la ligne ; rejouer exactement une mutation
  retourne le même résultat, alors qu'une clé réutilisée pour une autre charge
  utile reçoit `409` ; ajout et retrait produisent chacun un événement et un
  audit, sans créer de commande, vente ou paiement prématuré ;
- fiche de cours Next.js branchée sur un bouton React « Ajouter au panier »,
  sans rechargement ; le compteur de l'en-tête est actualisé immédiatement par
  événement local, puis réconcilié depuis l'API ; page `/cart` conforme au
  shell et au thème, prix formaté, retrait instantané et état vide ;
- contrat OpenAPI, tests handler et PostgreSQL réel couvrant session, CSRF,
  JSON strict, tarif gratuit, propriétaire, capacité, prix serveur, totals,
  update-or-create, rejeu d'ajout et de retrait, audit et outbox ; suites Go,
  `go vet`, ESLint, TypeScript strict et build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : compteur initial **0**, fiche
  **200**, ajout **201**, prix serveur **8 500** unités mineures, compteur
  **1**, même élément au rejeu, page panier **200**, retrait **200**, compteur
  final **0**, exactement **2 événements / 2 audits**, anonyme refusé en
  **401/403** et nettoyage final `0|0|0|0`.

### Préparation autoritative des commandes

- migration 26 réversible créant `commerce.orders`,
  `commerce.order_items` et `commerce.payment_attempts` ; tous les montants
  utilisent des unités mineures entières, les lignes de commande conservent un
  snapshot serveur immuable, une seule commande en attente est admise par
  compte et un cycle réel `25 → 26 → 25 → 26` a été validé sur PostgreSQL ;
- routes privées `POST /api/v3/checkout/orders` et
  `GET /api/v3/me/orders/{identifier}` ; la création n'accepte que la devise,
  rejette tout champ ou total fourni par le navigateur et relit dans une
  transaction sérialisable le panier, les prix, l'accès existant, la capacité,
  la date du direct et les prérequis ;
- empreinte SHA-256 du contenu et des prix, verrou consultatif et clé
  d'idempotence liée au compte et au corps : un rejeu retourne exactement la
  même commande, un devis identique encore valable est réutilisé et un devis
  modifié remplace proprement l'ancien avec audit/outbox transactionnels ;
- la préparation ne vide pas le panier, ne crée aucune inscription et ne crée
  aucune tentative de paiement ; la commande expire après 30 minutes et reste
  lisible uniquement par son propriétaire via UUID public ou référence
  `FT-XXXXXXXXXXXX` ;
- le panier Next.js prépare désormais une commande par devise sans recharger la
  page, puis ouvre `/checkout/{publicId}` dans le même shell et le même thème ;
  la page affiche les titres/prix figés, le total, la référence et l'échéance ;
  puisque les 44 passerelles inventoriées n'ont aucun credential exploitable,
  elle indique explicitement « Aucun moyen de paiement configuré » au lieu de
  simuler une transaction ;
- contrat OpenAPI enrichi, tests handler et PostgreSQL réel couvrant JSON
  strict, panier vide, devise absente, isolation propriétaire, snapshots,
  rejeu, remplacement de devis, absence d'effets financiers et nettoyage ;
  suites complètes `go test ./...`, `go vet ./...`, ESLint, TypeScript strict et
  build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : panier **200**, commande **201**,
  snapshot **8 500** unités mineures encore identique après passage du prix
  catalogue à **15 000**, rejeu sur le même UUID, page checkout **200**, panier
  conservé, exactement **1 commande / 1 ligne / 1 événement / 1 audit**, **0
  inscription / 0 tentative de paiement**, anonyme refusé en **403/401** et
  nettoyage final exact `0|0|0|0|0`.

### Paiement hors ligne contrôlé et inscription atomique

- migrations réversibles `00035_commerce_offline_payments.sql` et
  `00036_commerce_offline_reference_uniqueness.sql` : comptes de réception
  traduisibles, preuves privées, décision administrative, unicité insensible à
  la casse des références et index de file de contrôle ; cycles réels de
  retour arrière validés sur la base de test, puis version 36 appliquée aux
  bases de test et principale ; la source MySQL contient **0 compte / 0 preuve
  historique**, donc aucune donnée financière fictive n'a été importée ;
- la commande en attente expose uniquement les comptes actifs compatibles avec
  sa devise. L'apprenant transmet référence et date au moyen d'une mutation
  CSRF et idempotente ; la commande passe à `processing`, les lignes concernées
  quittent le panier, mais **aucune inscription n'est accordée avant contrôle** ;
- une approbation autorisée verrouille la preuve et exécute dans la même
  transaction sérialisable : tentative `captured`, commande `paid`, insertion
  unique de l'inscription `purchase` et incrément unique du compteur de vente ;
  un rejet produit `failed` sans droit pédagogique, et toute seconde décision
  divergente reçoit `409` ;
- référence et chemin de preuve restent privés : ils ne sont jamais copiés
  dans l'audit ni dans l'outbox. Les réponses apprenant sont isolées par
  propriétaire ; la file complète est réservée au rôle administrateur et aux
  permissions financières historiques ;
- checkout Next.js enrichi sans rechargement avec comptes, instructions,
  déclaration de paiement et actualisation silencieuse toutes les **15
  secondes** quand la preuve est en contrôle ; nouvel écran responsive
  `/panel/admin/offline-payments` avec filtres, création de compte et décisions
  explicites, construit avec le shell, le thème et les icônes existants ;
- contrat OpenAPI, tests handler stricts et test PostgreSQL réel couvrent CSRF,
  rôles, confidentialité, isolation, rejeu et accès créé exactement une fois ;
  preuve runtime Next BFF → Go → PostgreSQL : anonyme **401**, création compte
  **201**, commande **201**, CSRF absent **403**, preuve **201**, rejeu
  identique, divergence **409**, état avant approbation `processing|0 panier|0
  inscription|0 fuite audit|0 fuite outbox`, approbation et rejeu **200**,
  seconde décision **409**, état final `paid|captured|1 inscription|1 vente` ;
  les pages checkout et administration répondent **200** et le nettoyage
  restitue exactement `0|0|0|0` pour les données QA ;
- suites globales `go test ./...`, `go vet ./...`, ESLint, TypeScript strict,
  build Next.js et audit npm runtime sans vulnérabilité sont réussis.

### Journal financier immuable et ventes historiques

- migration 37 réversible créant `commerce.ledger_accounts`,
  `commerce.ledger_transactions`, `commerce.ledger_entries` et
  `commerce.sales` : montants entiers, devise explicite, débits/crédits
  strictement positifs, transaction équilibrée obligatoire avant passage à
  `posted`, unicité par événement source et blocage PostgreSQL des mises à jour
  ou suppressions ultérieures ; cycle réel `36 → 37 → 36 → 37` validé ;
- migration 38 réversible conservant l'immutabilité en production et limitant
  la maintenance locale aux seules commandes QA reconnaissables par compte et
  cours de test. La preuve automatisée peut ainsi être rejouée sans polluer la
  base, mais aucune écriture financière réelle ne devient supprimable ;
- l'approbation hors ligne inscrit désormais, dans **la même transaction** que
  la capture et l'accès pédagogique, une vente par ligne de commande, un débit
  du compte de compensation et les crédits des dettes vendeur/taxe. Un défaut
  d'équilibre annule capture, vente et inscription ;
- la commande `cmd/import-commerce` importe et réconcilie les **2 ventes
  historiques sur 2**. La devise source a été lue dans le snapshot comme USD ;
  les deux montants sont exactement nuls et restent donc des preuves de vente
  sans fausse écriture de trésorerie. Tout montant historique non nul bloque
  volontairement l'import jusqu'à validation d'un solde d'ouverture ;
- les tests PostgreSQL démontrent le refus d'une transaction déséquilibrée,
  le gel d'une transaction publiée, l'absence de doublon au rejeu et
  l'équilibre exact. La preuve runtime donne
  `posted|1 vente|2 écritures|12 500 débit|12 500 crédit`, puis restaure
  **2 ventes historiques, 0 transaction QA, 0 écriture QA et 0 compte QA**.
- migrations 39 et 40 réversibles : remboursement hors ligne confirmé,
  horodatage de la commande, contrainte d'unicité de la référence privée et
  maintenance QA compatible avec les contre-écritures ; cycles `up/down/up`
  validés sur la base de test puis versions appliquées à la base principale ;
- route protégée et idempotente
  `POST /api/v3/admin/offline-payments/{publicId}/refund`, réservée au rôle
  administrateur et à `admin_sales_refund`. Elle exige référence, date et
  motif, puis verrouille paiement/commande/journal avant de créer la
  contre-écriture, marquer vente et paiement remboursés, révoquer l'inscription
  achetée et décrémenter le compteur une seule fois ;
- écran Next.js de contrôle enrichi sans rechargement : filtre `Remboursés`,
  badge, action et dialogue de confirmation avec référence, date et motif,
  tout en conservant le shell et les styles existants ;
- preuve runtime du remboursement : création **201**, rejeu identique **201**,
  seconde tentative **409**, état final
  `refunded|refunded|revoked|refunded|0 vente active|1 remboursement`, aucune
  référence privée dans audit/outbox et contre-écriture exacte
  `posted|2 écritures|12 500 débit|12 500 crédit` ; nettoyage final
  **2 ventes historiques / 0 remboursement / 0 transaction / 0 écriture / 0
  compte QA**.
- `GET /api/v3/me/purchases` fournit maintenant l'historique privé paginé du
  compte, avec filtre actif/remboursé, snapshots de cours et montants en unités
  mineures, sans référence de paiement privée. La page Next.js
  `/panel/purchases` conserve le shell et le thème existants et reflète un
  remboursement sans recalcul côté navigateur ;
- `GET /api/v3/admin/financial/transactions`, protégé par le rôle admin et la
  permission historique `admin_sales_list`, expose un journal strictement en
  lecture seule avec devise, type d'événement, recherche, contre-écriture et
  lignes débit/crédit. La page `/panel/admin/financial-journal` permet de
  développer chaque transaction tout en gardant les références sensibles hors
  des DTO ;
- le contrat OpenAPI publie les deux lectures et leurs trois DTO explicites.
  Les tests handler vérifient filtres et autorisations, le test PostgreSQL
  vérifie capture puis remboursement, et la preuve runtime confirme : achat
  actif visible, capture à **2 écritures**, achat remboursé visible,
  contre-écriture à **2 écritures**, pages SSR **200** et accès anonyme au
  journal refusé en **401** ;
- validation globale dans l'environnement Linux autoritatif : toutes les
  suites Go et `go vet` réussissent ; côté Windows, ESLint, TypeScript strict
  et le build Next.js de production réussissent également.

### Profils professionnels, compétences et portfolios

- migration 27 réversible créant le domaine PostgreSQL `professional` :
  catégories et traductions de compétences, compétences et synonymes,
  profils, compétences utilisateur, preuves et relations ; identifiants UUID,
  statuts/visibilités contraints, index de recherche et suppression logique
  préservent les règles du LMS ; cycle réel `26 → 27 → 26 → 27` validé sur la
  base de test puis version 27 appliquée à la base principale ;
- commande `cmd/import-professional` transactionnelle, sérialisable et protégée
  par verrou consultatif ; ses upserts déterministes peuvent être rejoués et
  réconcilient strictement la source chargée : **3/3 catégories**, **6/6
  traductions de catégories**, **8/8 compétences**, **16/16 traductions**, **1/1
  profil**, **5/5 compétences utilisateur** et **5/5 preuves** ;
- routes publiques Go `GET /api/v3/profiles`, `GET /api/v3/freelancers` et
  `GET /api/v3/profiles/{identifier}` avec pagination, localisation et filtres
  combinables par texte, compétence, disponibilité, lieu, mode de travail et
  tri ; seuls les comptes actifs, profils publics et compétences visibles sont
  retournés, sans e-mail, téléphone, credential ni contenu de preuve privé ;
- pages Next.js `/portfolios`, `/freelancers` et `/portfolio/{slug}` intégrées
  au shell public et au thème existants ; cartes, filtres partageables,
  compétences, progression, preuves et statistiques sont responsifs, sans
  réécrire le design ;
- QR permanent désormais servi nativement par Next.js via
  `/qr/{publicId}/image.svg` et `/qr/{publicId}` : SVG local mis en cache,
  validation préalable du profil public et redirection **307** vers le slug
  actuel ; le QR reste donc stable après un changement de slug et ne dépend
  plus du serveur Laravel historique ;
- contrôle visuel réel aux largeurs desktop et **390 px** : aucune image cassée,
  aucun débordement horizontal, QR visible, navigation basse mobile et cartes
  conformes au thème ;
- preuve automatisée
  `scripts/platform/prove-professional-directory-workflow.ps1` : double import
  idempotent, réconciliation `3:3|6:6|8:8|16:16|1:1|5:5|5:5`, filtres combinés
  et freelance **200**, fiches Next **200**, QR SVG **200**, redirection **307**,
  profil privé absent de la liste et de la fiche (**404**), coordonnées source
  absentes de toutes les réponses publiques et nettoyage final exact `0|0`.

### Projets et startups publics

- migration 28 réversible étendant le domaine PostgreSQL `professional` avec
  startups, membres, jalons, projets, membres, médias et compétences ; UUID,
  statuts, visibilité, rôles, pays, JSON et relations sont contraints, avec
  index dédiés aux annuaires et recherches ; cycle réel
  `27 → 28 → 27 → 28` validé sur la base de test puis version 28 appliquée à
  la base principale ;
- `cmd/import-professional` reprend désormais les startups, leurs membres, les
  projets et leurs compétences dans la même transaction sérialisable et
  idempotente ; la source chargée se réconcilie exactement à
  `1:1|1:1|1:1|2:2` ;
- routes publiques Go `GET /api/v3/projects`,
  `GET /api/v3/projects/{identifier}`, `GET /api/v3/startups` et
  `GET /api/v3/startups/{identifier}` ; filtres combinables, pagination,
  identifiants UUID ou slug, origine explicite et relations préchargées sans
  N+1 ; seuls projets publics publiés, startups publiées, comptes actifs et
  membres actifs sont exposés ;
- les pitch decks ne sont émis que lorsque leur visibilité est `public` ;
  brouillons, projets privés, comptes inactifs, e-mail et téléphone sont exclus
  par le dépôt Go et jamais seulement masqués dans l'interface ;
- pages Next.js `/projects`, `/projects/{slug}`, `/startups` et
  `/startups/{slug}` intégrées au shell et au thème existants : filtres
  partageables, badges d'origine, recherche de collaborateurs, compétences,
  équipe, traction, jalons, galerie et actions protégées par authentification ;
  le menu latéral n'indique plus simultanément toutes les rubriques Carrière ;
- liens externes limités aux protocoles HTTP/HTTPS, textes utilisateur rendus
  sans HTML injecté, aucune nouvelle bibliothèque de composants ni changement
  de design ; contrôle visuel réel à **390 px** et **1440 px**, aucune image
  cassée et aucun débordement horizontal ;
- preuve automatisée
  `scripts/platform/prove-ecosystem-directory-workflow.ps1` : double import,
  réconciliation exacte, filtres projet/startup combinés, résolution par UUID,
  origine freelance, deux compétences, membre actif, traction, pages Next en
  **200**, projets privés et brouillons absents en **404**, pitch deck privé
  absent, coordonnées non divulguées et nettoyage final exact `0|0|0`.

### Catalogue public des emplois

- migration 29 réversible créant catégories/traductions, types d’emploi,
  niveaux d’expérience, offres/traductions, compétences requises, recruteurs,
  candidatures, historique de pipeline, entretiens et alertes ; montants en
  unités mineures, devises, statuts, rôles et visibilités sont contraints ;
  cycle PostgreSQL réel `28 → 29 → 28 → 29` validé sur la base de test et la
  base principale ;
- l’import professionnel reprend la catégorie bilingue, l’offre bilingue et
  ses trois compétences ; salaire historique converti de `1200.00–2200.00`
  vers `120000–220000` unités mineures USD, timestamps Unix convertis en UTC
  et réconciliation stricte `1:1|2:2|1:1|2:2|3:3` après double exécution ;
- routes Go publiques `GET /api/v3/jobs` et
  `GET /api/v3/jobs/{identifier}` avec UUID ou slug, traduction de repli,
  pagination et filtres combinables par texte, compétence, catégorie, mode de
  travail, type de rémunération, pays et tri ; seules les offres publiées,
  non privées et rattachées à un compte actif sont exposées ;
- contrat OpenAPI enrichi avec `ProfessionalJob` et `JobSalary`, tests handler
  et intégration PostgreSQL couvrant les filtres, traductions, rémunération,
  compétences, profil employeur et invisibilité des offres privées/brouillons ;
- pages Next.js `/jobs` et `/jobs/{slug}` intégrées au shell, au menu Carrière
  et au thème existants ; filtres partageables, compétences, employeur,
  rémunération et échéance sont affichés sans changement graphique ; une offre
  historique expirée reste consultable comme dans Laravel mais la candidature
  est explicitement clôturée, jamais réactivée par le frontend ;
- contrôle visuel réel à **1440 px** et **390 px** : une seule rubrique
  Carrière active, aucune image cassée, aucun débordement et navigation mobile
  intacte ;
- preuve automatisée `scripts/platform/prove-jobs-directory-workflow.ps1` :
  double import, réconciliation exacte, filtres combinés, résolution UUID,
  trois compétences, salaire serveur, expiration, pages Next **200**, offres
  privées/brouillons absentes en **404**, aucune coordonnée divulguée et
  nettoyage final exact `0|0`.

### Candidatures et pipeline recruteur

- migration 30 réversible complétant le domaine Emplois avec une clé de
  soumission UUID, une version de concurrence optimiste, le créateur des
  entretiens et les données structurées de rendez-vous ; cycle réel
  `29 → 30 → 29 → 30` validé sur la base de test, puis version 30 appliquée à
  la base principale ;
- l'import professionnel reprend désormais `job_requests`,
  `job_pipeline_events` et `job_interviews`, conserve les identifiants et
  statuts historiques et réconcilie strictement chaque table ; la source
  actuelle contient zéro ligne dans ces trois tables, mais l'import complet a
  été exécuté avec succès ;
- parcours candidat protégés `GET /api/v3/me/jobs/{identifier}/application`,
  `POST /api/v3/jobs/{identifier}/applications`,
  `GET /api/v3/me/job-applications` et retrait versionné ; parcours recruteur
  protégés pour la liste, la transition du pipeline et la programmation d'un
  entretien ;
- chaque mutation exige session vérifiée, CSRF, permissions serveur et UUID
  publics ; la soumission est idempotente, les transitions sont explicites,
  les écritures concurrentes obsolètes retournent `409` et chaque changement
  produit un événement immuable ;
- les notes recruteur et les notes privées d'entretien ne traversent jamais
  les réponses candidat ; seuls le propriétaire et les recruteurs autorisés
  accèdent au pipeline, le rôle `viewer` restant en lecture seule ;
- les réunions vidéo n'acceptent que des URL HTTP/HTTPS possédant un domaine,
  et refusent notamment `javascript:`, `data:` et les URL relatives ;
- pages Next `/jobs/{slug}/apply`, `/panel/jobs/applications` et
  `/panel/jobs/{identifier}/applications` dans le shell et le thème existants,
  avec soumission, retrait, transition et entretien sans rechargement ; la
  fiche publique affiche automatiquement « Gérer les candidatures » au
  propriétaire et « Postuler » aux autres visiteurs ;
- preuve automatisée
  `scripts/platform/prove-job-application-workflow.ps1` : création `201`,
  rejeu stable `200`, lettre originale conservée, accès recruteur autorisé,
  utilisateur tiers refusé, présélection, conflit de version `409`, entretien,
  URL de réunion dangereuse refusée en `422`, confidentialité candidat,
  retrait, rendu des trois pages **200**, puis
  nettoyage exact ;
- validation finale du 28 septembre 2026 : `go test ./...`, `go vet ./...`,
  contrat OpenAPI, ESLint, TypeScript strict, build Next de production et audit
  npm réussis ; bases principale et de test toutes deux en migration **30**.

### Messagerie professionnelle native

- migration 31 réversible créant les connexions, blocages, conversations,
  participants et messages sous le schéma `professional`, avec index de
  curseur, lecture, recherche et idempotence ; le cycle réel
  `30 → 31 → 30 → 31` a été validé sur la base de test et les bases principale
  et de test sont désormais toutes deux en version **31** ;
- l’import professionnel reprend et réconcilie les connexions historiques,
  abonnements utilisables comme relations, blocages, conversations,
  participants, messages et réponses ; la conversation historique actuelle et
  ses **7 messages** sont présents à l’identique dans les deux bases ;
- API Go privée couvrant espace de travail, conversation, pagination par
  curseur, compteur non lu, recherche de contacts et de messages, démarrage
  direct, envoi avec clé d’idempotence, réponses, lecture, archivage et
  sourdine ; le contrat OpenAPI publie les dix routes et leurs DTO explicites ;
- chaque route exige une session vérifiée et la permission historique
  `panel_professional_messages` ; les mutations exigent aussi CSRF, les
  appartenances sont revérifiées côté serveur, les blocages sont bilatéraux et
  aucune donnée de message n’est placée dans les journaux d’audit ou les
  événements publics ;
- interface Next.js aux URLs historiques
  `/panel/professional/messages` et
  `/panel/professional/messages/{publicId}` : liste à gauche, discussion à
  droite, envoi optimiste sans rechargement, réponses, recherche, compteur,
  nouveau contact, messages antérieurs, sourdine et archivage ; sur mobile la
  liste et la discussion basculent sans quitter la page ;
- l’en-tête et la navigation Carrière pointent maintenant vers la route Next et
  le compteur non lu est rafraîchi toutes les 15 secondes lorsque l’onglet est
  visible ; le polling de la conversation suit la même cadence en attendant le
  transport WebSocket natif Go ;
- preuve automatisée `scripts/platform/prove-messaging-workflow.ps1` : accès
  anonyme refusé `401`, données importées visibles, relation existante
  réutilisée, envoi `201`, rejeu stable `200`, réponse liée, recherche,
  compteur, lecture, préférences aller/retour, blocage `403`, pages SSR `200`,
  exactement **2 messages / 2 événements / 2 audits**, puis nettoyage et
  restauration exacts ;
- contrôle visuel réel : à **1440 × 1000**, largeur document `1440/1440`, une
  conversation et 7 bulles visibles ; à **390 × 844**, largeur `390/390`,
  discussion, composer et barre basse visibles, retour vers la liste et menu
  d’actions fonctionnels ; zéro image cassée, aucun débordement, aucun texte
  parasite « Loading content » ;
- validation du 28 septembre 2026 : test d’intégration PostgreSQL de la
  messagerie, toutes les suites Go, `go vet`, contrat OpenAPI, ESLint,
  TypeScript strict et build Next de production réussis.

### Accueil et fil social natifs

- migration 32 réversible créant publications, médias, commentaires,
  réactions, favoris, partages, stories et journal d’événements sous le schéma
  `professional` ; le cycle réel `31 → 32 → 31 → 32` a été validé sur la base
  de test et les bases principale et de test sont toutes deux en version 32 ;
- l’import professionnel reprend sans doublon les données sociales Laravel :
  **13 publications, 6 médias, 4 commentaires, 4 réactions, 1 partage et
  4 stories** dans chaque base ; les relations de réponse et de republication
  sont résolues en seconde passe et la réconciliation stricte passe après
  double exécution ;
- API Go publique pour le fil, le détail, les événements incrémentaux et les
  médias avec HTTP Range ; mutations privées pour publication, réactions,
  favoris, commentaires, réponses et partages ; UUID publics, curseurs,
  limites bornées et contrat OpenAPI couvrant les onze routes et leurs DTO ;
- visibilité publique, connexions ou privée calculée côté serveur, exclusion
  bilatérale des comptes bloqués, compte vérifié, permission historique
  `panel_professional_network`, CSRF, idempotence des créations, compteurs
  transactionnels et événements/audits sans contenu rédigé par l’utilisateur ;
- la route `/` conserve le shell et le thème existants mais sa colonne centrale
  est désormais un fil React : onglets, composer texte, réactions optimistes,
  commentaires sur deux niveaux, favoris, partage natif avec copie de secours,
  défilement infini, polling 15 secondes, stories, vidéo automatique unique et
  descriptions repliables à 5 lignes desktop / 3 lignes mobile ;
- la fiche `/network/posts/{publicId}` réutilise exactement la même carte en
  mode détail ; les requêtes passent par le BFF Next vers Go sans exposer de
  jeton, les cookies de session et le CSRF restant autoritatifs dans Laravel/Go
  durant la migration ;
- preuve automatisée `scripts/platform/prove-social-feed-workflow.ps1` : lecture
  anonyme `200`, mutation anonyme et CSRF absente refusées `403`, création
  `201`, rejeu stable `200`, conflit divergent `422`, réaction, favori,
  commentaire, réaction au commentaire et partage réussis, blocage bilatéral
  en `404`, pages SSR `200`, puis restauration et nettoyage exacts ;
- validation du 28 septembre 2026 : intégration PostgreSQL sociale, toutes les
  suites Go, `go vet`, contrat OpenAPI, ESLint, TypeScript strict et build Next
  de production réussis ; après la preuve, les comptes importés restent
  exactement à **13 / 6 / 4 / 4 / 1 / 4 / 0** pour publications, médias,
  commentaires, réactions, partages, stories et favoris.

### Espace privé de gestion des projets

- l’espace `/panel/professional/projects` n’est plus dépendant du contrôleur
  Laravel/Inertia : la lecture et la création utilisent PostgreSQL et Go, puis
  sont rendues par une page Next.js intégrée au shell et au thème existants ;
- routes privées `GET|POST /api/v3/me/projects` avec session vérifiée,
  permission historique `panel_professional_projects`, CSRF, validation stricte
  des tailles et URL HTTP/HTTPS, pagination et UUID publics ;
- la création est idempotente via `platform.idempotency_keys`, transactionnelle
  et produit exactement un événement outbox et un audit sans recopier le texte
  du projet dans les journaux techniques ; un rejeu identique retourne le même
  projet et un corps divergent avec la même clé retourne `409` ;
- le formulaire Next conserve le contenu en cas d’erreur, publie sans recharger,
  insère immédiatement la nouvelle carte, gère les visibilités et la recherche
  de collaborateurs, puis expose la fiche publique uniquement lorsque le
  projet est effectivement public ;
- le projet historique importé reste visible dans l’espace du propriétaire et
  aucun changement de schéma supplémentaire n’a été nécessaire : la migration
  28 possédait déjà les invariants métier, tandis que la fondation de la
  migration 1 fournissait l’idempotence, l’outbox et l’audit ;
- preuve automatisée `scripts/platform/prove-project-workspace.ps1` : anonyme
  `401`, absence de CSRF `403`, création `201`, rejeu stable `200`, divergence
  `409`, URL dangereuse `422`, liste privée, page panel et fiche publique `200`,
  exactement **1 projet / 1 clé / 1 événement / 1 audit**, puis nettoyage et
  restauration de la base à son projet historique unique.

### Espace Freelance transactionnel non financier

- la migration PostgreSQL 33 réversible reprend les missions, services,
  forfaits, propositions, contrats, jalons, écritures de paiement et litiges ;
  les montants sont stockés en unités mineures et les relations contractuelles
  ne peuvent pas être supprimées en cascade ;
- l'import professionnel réconcilie les huit tables avec MySQL avant et après
  chargement. L'état historique courant est exactement de **1 mission,
  1 service et 1 forfait**, sans proposition, contrat, jalon, écriture
  financière ni litige importé ;
- `/panel/freelance` utilise désormais Next.js et les routes Go privées
  `/api/v3/me/freelance/*` pour les missions, services, propositions, contrats
  et jalons, tout en conservant le shell, les composants et les icônes du thème
  existant ;
- chaque mutation vérifie la session, la permission métier, le CSRF et une clé
  d'idempotence UUID. Les transactions sérialisables, verrous et contraintes
  empêchent une double attribution, un auto-contrat ou des jalons dépassant le
  montant contractuel ;
- l'acceptation d'une proposition crée le contrat et une conversation privée,
  puis l'acceptation du freelance active le contrat. Les soumissions,
  approbations et demandes de révision sont auditées sans recopier les contenus
  privés dans l'outbox ;
- aucun fonds n'est détenu ou libéré dans cette tranche : l'interface l'indique
  explicitement et la future comptabilité marketplace restera séparée derrière
  un prestataire agréé ;
- preuve automatisée `scripts/platform/prove-freelance-workspace.ps1` : accès
  anonyme `401`, CSRF absent `403`, création et rejeu idempotent, divergence
  `409`, mission, service, proposition, contrat actif, jalon soumis puis
  approuvé, rendu SSR `200`, exactement **1 mission / 1 service / 1 proposition
  / 1 contrat / 1 jalon / 8 événements / 8 audits** temporaires, puis nettoyage
  restaurant les seules données historiques **1 / 1 / 1 / 0 / 0 / 0 / 0 / 0**.

### Tableau de bord professionnel natif

- `/panel/professional` est désormais une page Next.js rendue côté serveur dans
  le shell public persistant ; un lien « Tableau professionnel » apparaît dans
  le groupe Carrière sans charger ce code sur les pages non concernées ;
- `GET /api/v3/me/professional/dashboard` exige une session vérifiée et la
  permission historique `panel_professional`, répond en `private, no-store` et
  ne retourne que des identifiants publics et des DTO bornés ;
- l'agrégat PostgreSQL regroupe complétude explicable du portfolio, compétences
  visibles, preuves vérifiées, certificats, projets, candidatures, missions,
  services, contrats, startups, publications, messages non lus et actions
  freelance en attente ;
- les opportunités proposées reposent uniquement sur la couverture pondérée
  des compétences demandées. Le pourcentage est présenté comme une
  « correspondance compétences », avec le nombre de compétences reliées, et
  n'est jamais transformé en note de recrutement opaque ;
- les blocages bilatéraux, offres privées, offres expirées et offres du compte
  lui-même sont exclus des recommandations ; le profil affiche les critères
  précis de sa complétude au lieu d'un score inexpliqué ;
- preuve automatisée `scripts/platform/prove-professional-dashboard.ps1` :
  accès anonyme `401`, session autorisée `200`, cache privé désactivé, contrat
  de données complet, rendu SSR `200`, puis suppression de la session et
  restauration exacte de la vérification du compte.

### Éditeur privé du portfolio professionnel

- `/panel/professional/portfolio` remplace l’ancien formulaire Laravel par une
  page Next.js rendue côté serveur, intégrée au même shell, aux mêmes cartes,
  champs, couleurs, icônes et règles responsive ; le groupe Carrière expose
  désormais un lien distinct « Mon portfolio » ;
- `GET|PUT /api/v3/me/professional/profile`,
  `POST /api/v3/me/professional/skills` et
  `PUT /api/v3/me/professional/skills/{skill}/visibility` sont servis par Go et
  PostgreSQL, sans sérialiser un modèle interne ni une donnée de contact ;
- chaque lecture exige une session vérifiée et les permissions historiques,
  répond en `private, no-store`, tandis que chaque écriture exige aussi CSRF,
  corps JSON strict et clé d’idempotence UUID ;
- la mise à jour crée le profil si nécessaire, protège l’unicité du slug et
  conserve l’identifiant public permanent utilisé par le QR ; la visibilité
  d’une compétence est définie explicitement et peut donc être rejouée sans
  inversion accidentelle ;
- l’ajout d’une compétence ne diminue jamais un niveau déjà acquis et crée au
  plus une preuve déclarative non vérifiée : aucune auto-déclaration ne peut
  obtenir un badge de vérification ;
- les mutations sont exécutées en transaction sérialisable avec reprise
  bornée des conflits PostgreSQL, écrivent une clé d’idempotence, un audit et
  un événement outbox ne contenant ni résumé privé ni texte utilisateur ;
- preuve automatisée
  `scripts/platform/prove-professional-profile-editor.ps1` : anonyme `401`,
  lecture privée `200`, CSRF absent `403`, création `201`, rejeu `200`, conflit
  divergent `409`, compétence et visibilité `201`, page Next `200`, exactement
  **1 profil / 1 compétence / 1 preuve / 3 audits / 3 événements**, puis
  suppression complète du compte et des données temporaires ;
- validation globale : suites Go, `go vet`, contrat OpenAPI JSON, ESLint,
  TypeScript strict, build Next de production et audit npm sans vulnérabilité
  réussis.

### Gestion privée des startups et des équipes

- `/panel/startups` est désormais une page Next.js native intégrée au shell et
  au thème existants ; le menu Carrière distingue l’annuaire public
  « Startups » de l’espace privé « Mes startups » ;
- `GET|POST /api/v3/me/startups` et les mutations
  `/invitations`, `/invitation-response`, `/milestones`, `/programs` et
  `/programs/{program}/applications` sont servis par Go et PostgreSQL, avec DTO
  explicites, identifiants UUID publics et cache privé désactivé ;
- la création publie la startup et crée atomiquement le membre propriétaire ;
  les slugs sont stables, lisibles et protégés contre les collisions par un
  suffixe dérivé de l’UUID ;
- un propriétaire ou administrateur peut inviter un compte actif existant
  sans exposer son adresse dans les réponses, audits ou événements ; le membre
  doit accepter avant d’accéder à l’équipe et un membre actif ne peut pas être
  rétrogradé par une nouvelle invitation ;
- les rôles propriétaire/administrateur gèrent l’équipe, tandis que
  propriétaire/administrateur/éditeur gèrent les jalons ; toutes ces règles
  sont revérifiées dans la transaction PostgreSQL, jamais déduites seulement
  de l’interface ;
- chaque mutation exige session vérifiée, permission historique, CSRF et clé
  d’idempotence UUID, s’exécute en transaction sérialisable avec reprise bornée
  et produit un audit plus un événement outbox sans texte privé ;
- la migration réversible `00034_professional_incubation.sql` crée les
  programmes, candidatures et sessions de mentorat ; le cycle PostgreSQL réel
  `34 -> 33 -> 34` est validé et le catalogue MySQL source confirme exactement
  **0 programme / 0 candidature / 0 session**, donc aucune donnée historique
  n’a été inventée ;
- seuls une organisation ou un formateur autorisés peuvent ouvrir un programme ;
  une candidature ne peut être déposée qu’au nom d’une startup dont la session
  est propriétaire ou administratrice. La motivation reste strictement privée
  et n’est visible que par l’organisation propriétaire du programme ; elle
  n’est jamais copiée dans les audits ou événements outbox ;
- l’organisation peut présélectionner, accepter ou refuser chaque candidature.
  Après acceptation, l’organisation ou l’équipe administratrice peut planifier
  une session avec un compte mentor existant ; seuls le mentor, le créateur,
  l’organisation et l’équipe concernée voient le lien, l’ordre du jour et les
  notes privées, et seuls les gestionnaires autorisés changent son statut ;
- preuve automatisée `scripts/platform/prove-startup-workspace.ps1` avec deux
  comptes : anonyme `401`, CSRF absent `403`, création `201`, rejeu `200`,
  divergence `409`, invitation/acceptation/jalon/programme/candidature/décision/
  mentorat/clôture `201`, rôle éditeur appliqué, visibilité vérifiée pour le
  mentor et le propriétaire, page Next `200`, exactement **1 startup / 2 membres /
  1 jalon / 1 programme / 1 candidature / 1 session / 9 audits / 9 événements**,
  puis retour exact aux données historiques **1 / 1 / 0 / 0 / 0 / 0**.

### Certificats immuables et vérification publique

- migration 18 réversible créant les modèles de certificats, leurs traductions
  et les certificats émis avec instantanés du bénéficiaire, de l'émetteur, du
  titre et du résultat ; le cycle PostgreSQL réel `18 -> 17 -> 18` est validé ;
- import idempotent des tables Laravel `certificates_templates`,
  `certificate_template_translations` et `certificates`, avec conservation des
  métadonnées historiques et réconciliation exacte ; la source actuelle ne
  contient aucun certificat à reprendre ;
- émission transactionnelle unique après achèvement intégral d'un cours, après
  réussite automatique d'un quiz, après correction d'une réponse descriptive
  ou après validation d'un devoir ; les index partiels empêchent tout double
  certificat de cours ou de tentative de quiz ;
- une réouverture ultérieure du contenu ne détruit ni ne réécrit la preuve déjà
  émise ; une révocation conserve le document, sa raison et sa date ;
- endpoints Go authentifiés pour « Mes certificats » et public pour la
  vérification par UUID, avec filtres bornés, pagination, UUID publics et DTO
  sans e-mail, téléphone ni chemin de stockage ; contrat OpenAPI validé ;
- pages Next.js `/panel/certificates/my-achievements`,
  `/certificate_validation/{code}` et `/certificates/{code}/print`, intégrées
  au shell et au thème existants ; le lecteur affiche immédiatement la preuve
  obtenue sans rechargement ;
- test d'intégration PostgreSQL : une complétion, un rejeu et une réouverture
  produisent toujours **1 certificat / 1 événement / 1 audit** ; suites Go,
  `go vet`, ESLint, TypeScript strict et build Next.js réussis ;
- preuve runtime Next BFF → Go → PostgreSQL : progression **100 %**, certificat
  retourné immédiatement, rejeu stable, pages publique/privée/imprimable en
  `200`, aucune donnée de contact publique et preuve toujours vérifiable après
  retour de la progression à **0 %** ; nettoyage final exact.

La tranche cours reste ouverte pour les règles avancées de progression et les
opérations commerciales, qui seront migrées séparément afin
de préserver les invariants pédagogiques et financiers. Les réunions,
échéances financières et événements commerciaux
rejoindront le calendrier uniquement après migration de leurs domaines
autoritatifs.

### Boutique publique non transactionnelle

- migration réversible `00043_store_product_catalog.sql` créant catégories,
  traductions, produits, médias, prix en unités mineures, stock et règles de
  publication ; le cycle PostgreSQL réel `43 -> 42 -> 43` a été validé dans
  `lms_v3_test` ;
- `cmd/import-commerce` reprend désormais le catalogue Laravel avec UUID
  publics déterministes et réconciliation exacte : **2/2 catégories**,
  **3/3 traductions de catégories**, **4/4 produits**, **8/8 traductions de
  produits** et **4/4 médias** ;
- l'API Go expose `GET /api/v3/products`,
  `GET /api/v3/products/categories` et
  `GET /api/v3/products/{identifier}` avec recherche, filtres, tri,
  pagination et chargement localisé ; produits inactifs ou dont la commande
  est désactivée restent invisibles ;
- les DTO publics n'exposent que l'identifiant, le nom et le nom public du
  vendeur : aucune adresse électronique ni aucun téléphone n'est envoyé ;
- Next.js rend `/products` et `/products/[slug]` dans le shell et le design
  historiques. Le script de synchronisation copie aussi les médias historiques
  de la boutique afin d'éviter toute image cassée et toute dépendance au serveur
  Laravel ; l'image de preuve répond en JPEG `200` avec **21 422 octets** ;
- `prove-store-catalog.ps1` valide en exécution réelle le catalogue de quatre
  produits, les catégories traduites, les filtres, les erreurs `422/404`, la
  fiche localisée, les médias, les pages SSR et l'absence de coordonnées
  privées ;
- tests unitaires et d'intégration PostgreSQL, contrat OpenAPI 3.1, `go vet`,
  ESLint, TypeScript strict, build Next de production et audit npm runtime sont
  réussis.

Le catalogue est désormais relié au panier produit et aux réservations décrits
plus bas. La capture financière reste séparément fermée jusqu'à validation du
registre de ventes et de la livraison.

### Création vendeur et modération des produits

- migration réversible `00044_store_product_editorial_workflow.sql` ajoutant
  soumission, publication, modérateur et motif de décision, ainsi que les index
  de file éditoriale et l'unicité insensible à la casse des slugs ; cycle réel
  PostgreSQL `44 -> 43 -> 44` validé dans `lms_v3_test` ;
- espace vendeur Next `/panel/products` : création et modification de
  brouillons, validation immédiate et soumission sans rechargement, dans le
  shell et avec les composants du design historique ;
- file administrateur `/panel/admin/products/moderation` : recherche,
  approbation et rejet motivé, avec permissions contrôlées exclusivement par
  Go ;
- toute modification d'un produit publié le replace automatiquement en
  brouillon et le retire du catalogue jusqu'à une nouvelle approbation ;
- mutations sérialisables, idempotentes et productrices d'un audit et d'un
  événement outbox ; ni l'identité privée du vendeur ni les coordonnées du
  modérateur ne traversent les DTO publics ;
- la preuve réelle `prove-product-editorial-workflow.ps1` valide anonyme
  `401`, création `201`, rejeu identique, brouillon public `404`, soumission,
  refus de modération vendeur `403`, file administrateur, publication `200`,
  retrait après édition, rejet avec retour visible au propriétaire et compte
  exact de **6 audits / 6 événements** ;
- contrat OpenAPI 3.1, tests d'intégration PostgreSQL, suites Go complètes,
  `go vet`, ESLint, TypeScript strict, build Next de production et audit npm
  runtime sans vulnérabilité sont réussis.

Ce lot n'active seul aucun paiement produit : publication et transaction restent
deux droits indépendants.

### Fichiers privés et droits de livraison numérique

- migration réversible `00045_store_product_files.sql` créant fichiers,
  traductions, entitlements et événements de téléchargement ; cycle réel
  `45 -> 44 -> 45` validé dans les deux bases locales ;
- les nouveaux binaires sont stockés hors du répertoire Web avec droits de
  fichier privés, nom aléatoire, limite de taille, détection MIME, extension
  contrôlée et empreinte SHA-256 ; les chemins internes et checksums sont
  exclus des DTO ;
- les anciens fichiers Laravel seront importés en état `pending` jusqu'à leur
  contrôle et leur empreinte réelle. La source courante contient **0/0 fichier**
  et **0/0 traduction**, réconciliés sans donnée synthétique ;
- une ressource numérique sans fichier actif et contrôlé ne peut plus être
  soumise à la modération ; toute création, modification ou suppression de
  fichier replace le produit en brouillon ;
- endpoints vendeur pour lister, téléverser, activer/désactiver et supprimer,
  avec flux multipart diffusé par Next vers Go sans charger intégralement le
  fichier en mémoire ;
- téléchargement autorisé uniquement au propriétaire ou à un compte possédant
  un entitlement actif et non expiré, avec réponse `private, no-store`, nom de
  fichier sûr et journal d'accès ; une absence de droit répond `404` afin de ne
  pas révéler l'existence du fichier ;
- le panneau `/panel/products` gère désormais les fichiers sans rechargement,
  conserve le design historique, indique le nombre de ressources prêtes et
  bloque visuellement une soumission numérique incomplète ;
- `prove-product-file-delivery.ps1` valide réellement création `201`, refus de
  soumission sans fichier `409`, upload et rejeu idempotent, un seul binaire,
  aucune fuite de stockage, anonyme `401`, acheteur sans droit `404`,
  propriétaire et acheteur autorisé `200`, **2 téléchargements** journalisés,
  suppression physique et **2 audits / 2 événements** ;
- tests unitaires du stockage, tests d'intégration PostgreSQL, contrat OpenAPI,
  suites Go complètes, `go vet`, lint, TypeScript strict et build Next de
  production sont réussis.

Les entitlements sont prêts pour les futures captures de commandes, mais aucun
droit d'achat n'est créé tant que le registre financier associé n'est pas
implémenté atomiquement.

### Panier produits et réservation autoritative du stock

- migration réversible `00046_store_cart_inventory_reservations.sql` étendant
  les paniers et commandes existants au type `product`, sans créer un second
  moteur commercial ; cycle réel `46 -> 45 -> 46` validé dans
  `lms_v3_test`, puis migration appliquée à la base principale ;
- une ligne cible exactement un cours ou un produit. Les quantités cours
  restent figées à **1**, celles des produits sont bornées entre **1 et 99**,
  avec index d'unicité distincts et contraintes PostgreSQL ;
- ajout et modification de quantité sont sérialisables et idempotents. Prix,
  propriétaire, publication et stock sont toujours relus dans PostgreSQL ; le
  navigateur ne transmet aucun montant ;
- la présence dans le panier ne bloque pas le stock. La préparation d'une
  commande produit crée une réservation de **30 minutes** et un snapshot
  immuable du prix, du type, des taxes et de la livraison ; toute commande
  précédente annulée ou expirée libère ses réservations ;
- le catalogue public et le panier déduisent les réservations actives du stock
  disponible, empêchant une vente concurrente au-delà de l'inventaire ;
- Next expose le même panier pour cours et produits, compteur total en temps
  réel, quantité par icônes, regroupement par type/devise et pages de commande
  adaptées, sans changer les cartes ni les tokens du thème historique ;
- les commandes produit exposent le paiement hors ligne uniquement lorsqu'un
  compte actif est configuré dans leur devise. L'activation financière et la
  livraison sont décrites dans le lot suivant ;
- `prove-product-cart-reservation.ps1` traverse réellement
  Next → Go → PostgreSQL : page produit `200`, ajout `201`, rejeu identique,
  quantité **2 → 3**, compteur unifié **3**, commande `201`, snapshot
  **3 000 + 300 taxes + 200 livraison = 3 500**, réservation **3**, stock
  public restant **2**, réutilisation du devis et comptes exacts
  **2 audits/2 événements panier** et **1 audit/1 événement commande** ;
- tests d'intégration couvrant également deux acheteurs concurrents, contrat
  OpenAPI 3.1, suites Go complètes, `go vet`, lint, TypeScript strict et build
  Next de production sont réussis. Les preuves historiques panier/checkout
  cours restent vertes.

### Paiement produit, droits numériques et livraison physique

- migration réversible `00047_product_sales_fulfillment.sql` étendant le
  registre de ventes aux produits, ajoutant les snapshots de commission, les
  droits numériques, les adresses chiffrées, les livraisons physiques et les
  états de réservation `active/held/consumed/released/expired` ; cycle réel
  `47 -> 46 -> 47` validé dans `lms_v3_test` avant application principale ;
- migration `00048_product_financial_qa_maintenance.sql`, elle aussi validée
  `48 -> 47 -> 48`, ne modifie aucune règle métier. Elle maintient
  l'immutabilité du grand livre et autorise seulement le nettoyage local des
  preuves dont le compte est `product-buyer-…@example.test` et dont toutes les
  lignes visent des produits `qa-*` ;
- toute commande physique exige une adresse normalisée. Elle est chiffrée
  AES-GCM avec données associées liées à l'identifiant de commande ; aucune
  adresse, référence privée ou identité complète n'est copiée dans l'audit ou
  l'outbox ;
- la soumission d'une preuve hors ligne place les réservations en `held` et
  vide le panier. L'approbation consomme le stock, incrémente les ventes, poste
  le grand livre, crée le droit numérique et la livraison physique dans la
  même transaction sérialisable ;
- le remboursement contre-passe le registre, révoque le droit numérique et
  marque les livraisons remboursées. Le restock physique exige une décision
  administrateur explicite, tandis que le produit numérique est toujours
  révoqué et restocké ;
- le vendeur dispose de `/panel/products/fulfillments` et des endpoints privés
  `GET|PATCH /api/v3/me/product-fulfillments[/{identifier}]`. PostgreSQL limite
  la lecture au propriétaire du produit et n'autorise que les transitions
  `pending -> processing|shipped -> delivered` ; les réponses contenant
  l'adresse imposent `Cache-Control: private, no-store` ;
- Next conserve le design historique, ajoute la file vendeur, les filtres et
  les actions AJAX « Préparer / Expédier / Livrée ». L'acheteur voit en parallèle
  l'état de livraison dans `/panel/purchases` ;
- `prove-product-payment-fulfillment.ps1` traverse réellement
  Next BFF → Go → PostgreSQL : commande mixte **2 900**, adresse chiffrée,
  réservation conservée, deux ventes, droit numérique, livraison physique,
  grand livre équilibré **2 900/2 900**, isolement vendeur et absence de fuite
  **0/0**, puis remboursement, révocation et restock **2/1/2/0/0**. Le script
  nettoie entièrement ses comptes, commandes et écritures QA ;
- tests d'intégration, autorisations HTTP, contrat OpenAPI 3.1, suites Go,
  `go vet`, ESLint, TypeScript strict et build Next.js 16.3.8 sont réussis ;
  le nettoyage financier du test d'intégration contrôle désormais chaque
  suppression, utilise des types PostgreSQL explicites et laisse exactement
  **0 compte / 0 produit / 0 commande QA** après une suite complète ;
- le layout Next déclare le favicon déjà livré dans le thème. Il est servi
  localement en `image/png` avec un statut **200**, sans repli vers l'ancien
  serveur Laravel lorsqu'il est arrêté.

### Création et édition native des cours formateur

- migration réversible `00049_learning_course_authoring.sql` permettant aux
  nouveaux cours et traductions d'être créés directement avec leurs UUID, sans
  identifiant Laravel artificiel ; cycle réel `49 -> 48 -> 49` validé dans
  `lms_v3_test`, puis version **49** appliquée aux deux bases ;
- endpoints Go privés `GET /api/v3/instructor/courses/options`,
  `POST /api/v3/instructor/courses`,
  `GET|PATCH /api/v3/instructor/courses/{identifier}/editor` et
  `POST /api/v3/instructor/courses/{identifier}/submit` ; e-mail vérifié,
  permission formateur, CSRF, UUID d'idempotence et propriété du cours sont
  contrôlés côté serveur ;
- les brouillons acceptent cours, direct et cours texte, catégorie, textes,
  planification, prix en unités mineures, visibilité, fonctionnalités et URLs
  média sûres. Un cours soumis passe à `pending` et devient non modifiable
  jusqu'à la décision éditoriale ;
- l'éditeur Next sous `/panel/courses/new` et
  `/panel/courses/{identifier}/edit` conserve le shell et les composants du
  thème : sauvegarde AJAX sans rechargement, conservation des champs en cas
  d'erreur, action idempotente, état non enregistré et affichage responsive ;
- les listes formateur proposent désormais directement « Créer un cours » et
  l'icône d'édition. Aucun retour vers un formulaire Laravel historique n'est
  nécessaire pour cette étape ;
- le contrat OpenAPI 3.1 décrit les options, entrées, brouillons et mutations.
  Les audits et événements ne contiennent jamais description, résumé privé ni
  texte SEO ;
- `prove-course-authoring.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  options `200`, création `201`, rejeu `200` avec `reused=true`, isolation d'un
  autre formateur `404`, page SSR `200`, mise à jour `200`, soumission
  `pending`, nouvelle modification refusée `409`, persistance native
  **1/1**, fuite audit/outbox **0/0** et exactement **3 audits/3 événements** ;
- suites Go complètes, `go vet`, ESLint, TypeScript strict, build Next.js
  16.3.8, audit npm runtime et contrôle de résidus QA sont réussis.

### Programme natif des cours : chapitres et leçons texte

- migration réversible `00050_learning_curriculum_authoring.sql` autorisant
  les chapitres, éléments et leçons texte natifs par UUID tout en conservant
  les contenus Laravel importés ; cycle PostgreSQL réel `50 -> 49 -> 50`
  validé sur `lms_v3_test`, puis version **50** appliquée aux deux bases ;
- endpoints Go privés pour lire le programme, créer, modifier et archiver un
  chapitre ou une leçon texte, ainsi que réordonner les chapitres et contenus.
  La propriété du cours, l'e-mail vérifié, la permission formateur, le CSRF et
  l'idempotence sont revérifiés sur chaque mutation ;
- toutes les écritures utilisent une transaction sérialisable. Un cours en
  validation (`pending`) est verrouillé avec un conflit `409`, et un autre
  formateur reçoit un `404` sans révéler l'existence du contenu ;
- l'éditeur `/panel/courses/{identifier}/edit` intègre le programme avec les
  composants, couleurs et icônes existants : formulaires AJAX, réorganisation,
  archivage confirmé, états accessibles et disposition mobile. Les fichiers,
  directs, quiz et devoirs déjà importés restent visibles sans édition jusqu'à
  leur lot métier dédié ;
- les textes de leçon ne sont jamais injectés comme HTML exécutable et ne sont
  jamais copiés dans l'audit ou l'outbox. Les requêtes du programme regroupent
  les relations par lots afin d'éviter les N+1 ;
- le contrat OpenAPI 3.1 couvre les sept routes de programme, leurs entrées et
  réponses. Les tests HTTP et d'intégration couvrent validation, CSRF,
  propriété, rejeu, ordre, archivage, verrouillage et confidentialité ;
- `prove-course-curriculum.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  chapitres `201/201`, rejeu `200` avec `reused=true`, deux leçons `201/201`,
  deux réorganisations `200`, modification et archivages `200`, page SSR
  `200`, isolation `404`, verrouillage `409`, persistance native **2/2/2**,
  fuite audit/outbox **0/0** et exactement **9 audits/9 événements**.

### Activités pédagogiques natives

- migration réversible `00051_learning_activity_authoring.sql` ouvrant les
  UUID natifs pour sessions, quiz, questions, réponses et devoirs, ajoutant
  l'horodatage de modification des devoirs ainsi que des contraintes et index
  actifs ; cycle réel `51 -> 50 -> 51` validé avant application aux deux bases ;
- l'éditeur de programme crée, modifie et archive désormais les ressources
  externes, sessions en direct, quiz et devoirs depuis le même écran Next. Les
  formulaires conservent les composants, icônes, espacements, responsive et
  couleurs du thème historique ;
- douze routes Go privées couvrent les quatre types. Propriété, permission,
  vérification de contact, CSRF, UUID d'idempotence, validation stricte et
  verrouillage d'un cours `pending` restent autoritatifs côté serveur ;
- les liens de ressources et de réunion sont validés en HTTP(S). Le lien de
  réunion reste dans la table restreinte `live_session_access`, n'est rendu
  qu'au formateur autorisé et n'est jamais copié dans audit ou outbox ;
- les activités importées restent éditables sans duplication. La lecture du
  programme charge leurs paramètres en une requête agrégée, et le tri exclut
  uniformément les activités archivées ;
- le contrat OpenAPI 3.1 décrit les huit couples de routes et les quatre
  schémas d'entrée. Les tests couvrent chaque type, URL dangereuse, barèmes
  incohérents, propriété, rejeu, confidentialité, CSRF et archivage ;
- `prove-course-activities.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  créations **201/201/201/201**, rejeu `200` avec `reused=true`, mises à jour
  **200/200/200/200**, rendu SSR `200`, isolement `404`, archivages
  **200/200/200/200**, verrouillage `409`, persistance native **1/1/1/1**,
  fuite audit/outbox **0/0** et exactement **13 audits/13 événements**.

### Constructeur natif de questions de quiz

- l'éditeur de quiz gère désormais les questions à choix unique, vrai/faux et
  réponse descriptive, avec barème, pénalité, médias contrôlés, réponse
  indicative, ajout/retrait de choix et sélection explicite de l'unique bonne
  réponse ; le total du quiz est recalculé exclusivement côté serveur ;
- les créations, modifications, suppressions et réorganisations passent par
  quatre routes Go privées avec contact vérifié, permission, CSRF, UUID
  d'idempotence, propriété et validation stricte. Toute modification est
  bloquée dès qu'une tentative apprenant existe ;
- la migration réversible `00052_quiz_answer_order.sql` ajoute un ordre stable
  aux réponses. Son cycle réel `52 -> 51 -> 52` a été validé dans la base de
  test avant application à la base principale ;
- la lecture privée du programme charge questions et réponses en deux requêtes
  groupées, sans N+1. Les bonnes réponses ne sont accessibles qu'au propriétaire
  autorisé et ne sont jamais copiées dans l'audit ou l'outbox ;
- le contrat OpenAPI 3.1 publie les trois chemins de questions et six schémas
  associés. Les tests couvrent les trois types, les combinaisons invalides,
  URLs dangereuses, CSRF, ordre, rejeu, isolement et verrouillage après tentative ;
- `prove-course-quiz-questions.ps1` traverse réellement Next BFF → Go →
  PostgreSQL : créations **201/201**, rejeu `200` avec `reused=true`, mise à
  jour et réorganisation `200`, rendu SSR `200`, isolation `404`, verrouillages
  **409/409**, archivage `200`, persistance **1 question/3 réponses/4 points**,
  fuite audit/outbox **0/0** et exactement **7 audits/7 événements**.

### Fichiers privés natifs des cours

- l'éditeur de programme accepte maintenant un véritable fichier local en plus
  d'un lien externe. Le téléversement multipart traverse le BFF Next puis Go,
  sans convertir le contenu binaire en JSON et sans exposer le disque, le
  chemin interne ou le checksum au navigateur ;
- le serveur limite le document à **25 Mo**, identifie son type réel, calcule
  son checksum et le place dans le stockage privé du cours. Les métadonnées
  publiques restent limitées au nom original, au type MIME, à la taille et à
  l'état de traitement. Aucun antivirus n'est prétendu tant qu'un moteur de
  scan n'est pas branché ;
- création, modification des métadonnées et archivage conservent propriété,
  permission formateur, contact vérifié, CSRF, UUID d'idempotence et
  verrouillage du cours en validation. Un rejeu multipart supprime la copie
  physique surnuméraire au lieu de laisser un fichier orphelin ;
- le téléchargement réutilise le contrôleur protégé existant : cours actif et
  propriétaire, enseignant, administrateur ou apprenant inscrit. Il n'existe
  aucune URL publique directe vers le stockage ;
- le contrat OpenAPI 3.1 couvre le multipart et la mise à jour sûre des
  métadonnées. Les tests HTTP et PostgreSQL vérifient validation, rejeu,
  suppression de la copie rejouée, confidentialité, isolation, archivage et
  absence de données sensibles dans audit/outbox ;
- `prove-course-file-upload.ps1` traverse réellement navigateur/BFF Next → Go
  → stockage privé → PostgreSQL : upload `201`, rejeu `200` avec
  `reused=true`, modification `200`, rendu SSR `200`, isolation `404`,
  téléchargement PDF autorisé `200`, verrouillage `409`, archivage `200`,
  fuite de stockage **0**, persistance native privée **1** et exactement
  **4 audits/4 événements**.

### Ressources privées des devoirs

- la migration réversible `00053_assignment_resource_authoring.sql` ajoute
  état, ordre stable, horodatage et archivage logique aux ressources de devoir
  déjà importées. Son cycle réel `52 -> 53 -> 52 -> 53` a été validé dans la
  base de test avant application à la base principale ;
- un devoir natif peut désormais recevoir plusieurs documents privés depuis
  le même éditeur Next : téléversement multipart, renommage, réorganisation et
  archivage sans rechargement, avec les cartes, icônes, couleurs et responsive
  du thème historique ;
- Go contrôle type réel, taille maximale **25 Mo**, checksum, contact vérifié,
  permission, propriété, CSRF et idempotence. Le rejeu d'un upload supprime sa
  copie physique surnuméraire et aucune donnée de stockage n'est sérialisée ;
- la lecture du programme charge toutes les ressources des devoirs en une
  requête groupée, sans N+1. Le téléchargement existant revérifie formateur,
  administration ou inscription active et refuse immédiatement une ressource
  archivée ;
- quatre routes privées et leurs schémas figurent dans le contrat OpenAPI 3.1.
  Les tests couvrent le multipart, le rejeu, le renommage, l'ordre, l'archive,
  l'isolation et l'absence de fuite dans audit/outbox ;
- `prove-assignment-resource-authoring.ps1` traverse réellement Next BFF → Go
  → stockage privé → PostgreSQL : uploads **201/201**, rejeu `200` avec
  `reused=true`, renommage et ordre `200`, SSR `200`, tiers `404`, téléchargement
  `200`, verrouillage `409`, archive `200`, ancien téléchargement `404`,
  persistance **2 total/1 active/2 prêtes**, checksum **64**, fuite **0/0** et
  exactement **7 audits/7 événements**.

### Recherche globale native

- la route publique Go `GET /api/v3/search` recherche en une seule requête
  PostgreSQL les cours, packs de cours, articles du Blog, publications
  scientifiques, emplois, portfolios, formateurs, organisations, projets,
  startups et produits ; les résultats sont groupés, classés et
  limités par famille sans requête N+1 ;
- les règles de publication de chaque domaine sont appliquées dans la requête :
  brouillons, ressources privées, propriétaires inactifs et contenus des deux
  côtés d'un blocage sont exclus avant sérialisation ; seuls les UUID publics,
  métadonnées sûres et URLs canoniques sortent de Go ;
- le BFF Next `/api/v3/search` transmet la session Laravel/Go sans exposer de
  jeton au navigateur, impose un délai maximal et interdit la mise en cache
  partagée. La page SSR `/search` reste utilisable directement puis filtre en
  React avec temporisation, annulation des requêtes obsolètes et History API ;
- les cartes reprennent le shell, les SVG Iconsax, les variables du thème et
  le responsive existants. Elles utilisent volontairement une icône de domaine
  plutôt qu'une image distante susceptible d'être absente ;
- `prove-global-search.ps1` a vérifié la chaîne réelle Go → PostgreSQL et
  navigateur → Next → Go : **12 résultats dans 8 groupes**, parité exacte API/BFF,
  filtre de type, validations `422`, requête vide, rendu SSR `200` et tests
  d'intégration de visibilité/blocage ;
- le rapport est conservé dans
  [`reports/global-search-v3.json`](./reports/global-search-v3.json), empreinte
  SHA-256 `35c0751187bc2d87077341b96c16b52163b80af3363d655fbad2f87fa3b682c9`.

### Formateurs et organisations

- les anciennes URLs publiques `/instructors`, `/organizations` et
  `/users/{username}/profile` sont maintenant servies nativement par Next,
  sans casser les liens historiques ni modifier le thème ;
- Go expose `GET /api/v3/instructors`, `GET /api/v3/organizations` et
  `GET /api/v3/people/{identifier}`. Recherche, contact vérifié, présence de
  cours, tri et pagination sont calculés dans PostgreSQL ;
- les compteurs publics de cours, apprenants, formateurs et produits sont
  produits côté serveur. Le détail hydrate au plus six cours publics sans
  exposer adresse, e-mail, téléphone ou identifiant hérité ;
- comptes supprimés, inactifs, bannis et bloqués dans les deux sens sont exclus
  avant sérialisation. Les formateurs et organisations sont aussi disponibles
  dans la recherche globale par type explicite ;
- le rendu réutilise le shell, les cartes, variables responsive et SVG Iconsax.
  Le composant d'image résilient remplace immédiatement un média absent ou en
  erreur par une icône : aucun marqueur d'image cassée n'est rendu ;
- `prove-people-directory.ps1` vérifie les deux catalogues, leurs filtres, les
  deux fiches SSR, les cours liés, l'absence de champs privés et les tests
  PostgreSQL de bannissement/blocage. Les quatre pages répondent `200` et le
  rapport [`reports/people-directory-v3.json`](./reports/people-directory-v3.json)
  porte l'empreinte SHA-256
  `fc08e3d777391b6b5863b2b1593d90809a0d545adba290fd95c831bcabedc9f7`.

### Packs de cours publics

- la migration réversible `00056_learning_bundles.sql` crée les packs, leurs
  traductions et l'ordre des cours inclus. Le cycle réel `55 -> 56 -> 55 -> 56`
  a été validé dans `lms_v3_test`, puis appliqué à `lms_v3` ;
- `import-learning` importe désormais `bundles`, `bundle_translations` et
  `bundle_webinars`, supprime les lignes héritées disparues et réconcilie les
  trois totaux. Le run principal conserve une parité stricte **0/0** pour la
  source actuellement vide ;
- Go expose `GET /api/v3/bundles` et `GET /api/v3/bundles/{identifier}` avec
  recherche, catégorie, prix, certificat, tri et pagination. Le détail charge
  les cours publics inclus, le formateur, la durée et la valeur cumulée sans
  N+1 ni identifiant hérité ;
- brouillons, packs privés ou réservés, enseignants inactifs et blocages
  réciproques sont exclus avant sérialisation. Les packs participent aussi à
  la recherche globale avec leur URL canonique `/bundles/{slug}` ;
- Next sert nativement le catalogue et la fiche, garde le shell et le thème
  historiques, ajoute les filtres partageables, le SEO et une image Iconsax de
  secours ;
- les migrations réversibles `00057_commerce_bundle_checkout.sql` et
  `00058_bundle_financial_qa_maintenance.sql` rendent les packs natifs dans le
  panier, les lignes de commande, les ventes et la provenance exacte des
  inscriptions. Les cycles réels `56 -> 57 -> 56 -> 57` et
  `57 -> 58 -> 57 -> 58` ont été validés dans `lms_v3_test`, puis appliqués à
  `lms_v3` ;
- `POST /api/v3/cart/bundles/{identifier}` contrôle publication, cours inclus,
  blocages, propriété et achat antérieur. Le checkout `item_kind=bundle`
  conserve un prix immuable, le paiement crée une vente équilibrée et une
  inscription traçable par cours ; un remboursement ne révoque que les accès
  issus de la ligne de commande concernée ;
- la fiche affiche maintenant une vraie action AJAX « Ajouter le pack au
  panier ». Le compteur global, `/cart`, `/checkout/{id}` et `/panel/purchases`
  prennent en charge le pack sans changer le thème historique ;
- `prove-bundle-catalog.ps1` crée un pack de contrôle éphémère, vérifie API,
  filtres, détail, recherche globale, rendu SSR, absence de média cassé et
  confidentialité, exécute les tests PostgreSQL de visibilité/blocage, puis
  supprime la donnée. Les pages répondent `200`, le détail contient **1 cours**
  et le rapport [`reports/bundle-catalog-v3.json`](./reports/bundle-catalog-v3.json)
  porte l'empreinte SHA-256
  `97951d29ae215c540ed2e0c46e20aa89f02373a5cdf74e12d419540c9fe463d4`.
- `prove-bundle-commerce.ps1` vérifie le parcours HTTP réel Next BFF → Go →
  PostgreSQL : accès anonyme refusé, ajout/rejeu idempotent, SSR fiche/panier/
  checkout/achats, paiement différé, **2 inscriptions exactes**, grand livre
  `posted|1|12500|12500`, remboursement et **2 révocations exactes**. Le rapport
  [`reports/bundle-commerce-v3.json`](./reports/bundle-commerce-v3.json) porte
  l'empreinte SHA-256
  `9e5025c8b74899e775d6675364ef5849237e961f277b51d40f1da5c9914560dc`.

### Blog communautaire public

- la migration réversible `00059_community_blog.sql` crée le domaine
  PostgreSQL `community`, les catégories et traductions, les articles
  localisés, leurs relations et les catégories mises en avant. Son cycle réel
  `58 -> 59 -> 58 -> 59` a été validé sur `lms_v3_test`, puis la version 59 a
  été appliquée à `lms_v3` ;
- `import-community` importe de manière idempotente les six tables Laravel du
  Blog depuis l'état MySQL réconcilié, utilise des UUID déterministes, supprime
  les lignes héritées disparues et vérifie chaque total. La source actuelle
  étant vide, la parité stricte reste **0/0** sans créer de fausse donnée ;
- Go expose `GET /api/v3/blog`, `GET /api/v3/blog/categories` et
  `GET /api/v3/blog/{identifier}` avec recherche, catégorie, auteur, tri,
  pagination, repli de langue, compteurs et articles associés, sans requête
  N+1 ni identifiant privé ;
- seuls les articles publiés dont l'auteur est actif sortent de PostgreSQL.
  Les brouillons, suppressions, comptes bannis et contenus bloqués dans les
  deux sens sont exclus avant sérialisation. Les articles participent à la
  recherche globale sous le type `blog` et gardent `/blog/{slug}` comme URL
  canonique ;
- Next sert nativement `/blog` et `/blog/{slug}` dans le shell public et le
  thème historique : filtres partageables, pagination, SEO/Open Graph,
  responsive, modes du thème, partage natif et média Iconsax de secours. Le
  HTML hérité est volontairement transformé en texte sûr au lieu d'être injecté
  dans React ;
- `prove-blog-catalog.ps1` crée trois articles éphémères, démontre que les deux
  publications sortent dans le bon catalogue tandis que le brouillon répond
  `404`, vérifie catégorie, article associé, UUID, recherche globale, absence
  de champs privés, neutralisation d'un script hérité et rendu SSR `200/200`,
  puis nettoie toutes les données ;
- le rapport [`reports/blog-catalog-v3.json`](./reports/blog-catalog-v3.json)
  porte l'empreinte SHA-256
  `311a83225a4354dab981283ce91a1113f66d52c1e004cbe77be37cebe7b8aae0`.

### Forums communautaires natifs

- la migration réversible `00060_community_forums.sql` crée les forums
  hiérarchiques et localisés, discussions, réponses, pièces jointes, likes,
  favoris, signalements, recommandations, mises en avant et visites. Son cycle
  réel `59 -> 60 -> 59 -> 60` a été validé dans `lms_v3_test`, puis appliqué à
  `lms_v3` ;
- `import-community` reprend de manière idempotente les treize tables Forums de
  Laravel avec UUID déterministes, relations parent/enfant en deux passes,
  suppression des lignes héritées disparues et recalcul des compteurs. La
  source actuelle est vide et reste donc en parité stricte **0/0**, sans donnée
  artificielle persistante ;
- Go expose les accueils, recherche, listes et détails publics ainsi que la
  création de discussions, réponses, likes et favoris. Les mutations utilisent
  session vérifiée, CSRF, clé d'idempotence lorsque nécessaire, transaction,
  audit et outbox ; les forums fermés et discussions fermées sont appliqués par
  le serveur ;
- la visibilité est évaluée avant sérialisation : forum de rôle ou groupe,
  discussion privée, compte inactif ou banni et blocage réciproque sont exclus.
  Le contenu des réponses n'entre jamais dans les événements ou audits ;
- les discussions publiques participent à la recherche globale sous le type
  `forums`, avec URL canonique stable. Next sert nativement `/forums`,
  `/forums/search`, `/forums/{forum}/topics` et le détail des réponses dans le
  shell et le thème existants ; filtres, pagination, création, réponses,
  appréciations, favoris et partage fonctionnent sans rechargement complet ;
- `prove-forum-workflow.ps1` crée un compte, une session, deux forums et des
  contenus éphémères, traverse Next BFF → Go → PostgreSQL, vérifie refus anonyme
  et CSRF, rejeu idempotent, conflit divergent, filtres, recherche globale,
  visibilité privée/restreinte, rendu SSR `200/200/200`, absence de champ privé
  et neutralisation du HTML, puis nettoie l'ensemble ;
- le rapport [`reports/forum-workflow-v3.json`](./reports/forum-workflow-v3.json)
  porte l'empreinte SHA-256
  `1dc78d0a9f7c16665a61af957f517d0fb7f3f20bf75e0b656501f45228fa31d8`.

### Événements publics natifs

- la migration réversible `00061_community_events.sql` conserve événements et
  traductions, billets et tarifs en unités mineures, intervenants, lieu,
  options de filtre, signalements et billets vendus. Le cycle réel
  `60 -> 61 -> 60 -> 61` est validé sur PostgreSQL ;
- `import-community` reprend les dix sources Laravel associées de façon
  transactionnelle, idempotente et réconciliée. La source actuelle est vide et
  reste en parité stricte **0/0**, sans laisser de donnée de démonstration ;
- Go expose `GET /api/v3/events`, les catégories et le détail localisé, avec
  recherche, format, période, catégorie, tri et pagination. Seuls les contenus
  publiés et publics d'un organisateur actif sortent ; comptes bannis et
  blocages réciproques sont appliqués avant sérialisation ;
- billets activés, capacité disponible, intervenants et adresse sont chargés
  sans requête N+1. Les événements entrent aussi dans la recherche globale sous
  le type `events` et gardent `/events/{slug}` comme URL canonique ;
- Next sert nativement `/events` et `/events/{identifier}` dans le shell et le
  thème existants : filtres partageables, pagination, SEO/Open Graph, médias de
  secours sans image cassée, billets, intervenants, lieu, partage et signalement
  sans rechargement ;
- le signalement exige session vérifiée, CSRF, motif, message et clé
  d'idempotence. Il produit une seule écriture, un audit et un événement outbox ;
  un rejeu divergent retourne `409`. Aucune donnée privée ne sort du DTO ;
- `prove-event-workflow.ps1` traverse Next BFF → Go → PostgreSQL, vérifie
  filtres combinés, contenu privé masqué, détail, recherche globale, refus
  anonyme/CSRF, rejeu, rendu SSR `200/200`, neutralisation du HTML et nettoyage
  complet des données éphémères ;
- le rapport [`reports/event-workflow-v3.json`](./reports/event-workflow-v3.json)
  porte l'empreinte SHA-256
  `167bdfd09b8533ef84efb585d813f7856b897fd19b36e2657162c89b945a9be2`.

### Billetterie événementielle transactionnelle

- la migration réversible `00062_commerce_event_ticketing.sql` rattache les
  billets au panier, aux lignes de commande et aux ventes existantes. Son cycle
  réel `61 -> 62 -> 61 -> 62` a été validé dans `lms_v3_test`, puis appliqué à
  `lms_v3` ; aucun second système de paiement n'a été créé ;
- la migration `00063_event_ticket_financial_qa_maintenance.sql` conserve
  l'immutabilité du registre et autorise seulement le nettoyage local des
  commandes QA composées exclusivement de billets `qa-event-commerce-*`. Son
  cycle `62 -> 63 -> 62 -> 63` est également validé sur PostgreSQL ;
- `POST /api/v3/cart/event-tickets/{identifier}` contrôle côté Go publication,
  calendrier de vente, organisateur, blocages, capacité du tarif, capacité de
  l'événement et limite par acheteur. La quantité est bornée et les mutations
  sont protégées par session, CSRF, idempotence et verrous transactionnels ;
- le prix remisé effectif est calculé par PostgreSQL et figé dans la commande.
  Les places sont réservées pendant 30 minutes, maintenues pendant l'examen
  d'un paiement hors ligne, consommées uniquement après approbation, puis
  libérées lors d'un refus ou d'une expiration ;
- chaque unité achetée reçoit un code de billet unique rattaché à la vente et à
  la ligne de commande. Le remboursement révoque tous les billets concernés,
  diminue le compteur de participants et conserve la contrepassation équilibrée
  dans le registre financier ;
- les billets gratuits terminent la commande sans faux paiement ni écriture de
  grand livre, tout en émettant les billets et en consommant correctement la
  réservation ;
- Next affiche l'achat AJAX sur la fiche événement, actualise immédiatement le
  compteur du panier, gère les quantités et expose billets/commandes dans
  `/cart`, `/checkout/{id}` et `/panel/purchases`, sans rechargement complet ;
- le test PostgreSQL `TestEventTicketPaymentIssuesAndRefundsCapacitySafeTickets`
  valide une remise de 25 %, deux réservations, leur passage `active -> held ->
  consumed`, deux codes uniques, un grand livre `1800/1800`, l'historique
  d'achat puis le remboursement et le retour du compteur à zéro. Les suites Go
  complètes, le contrat OpenAPI, la parité des **228 opérations**, ESLint,
  TypeScript strict et le build Next de production sont verts.
- `prove-event-commerce.ps1` traverse réellement navigateur → Next BFF → Go →
  PostgreSQL : refus anonyme, ajout et rejeu idempotent, prix remisé **900**,
  commande **1 800**, réservation `held` sans émission anticipée, approbation,
  **2 codes actifs**, grand livre `posted|1800|1800`, affichage des achats,
  remboursement et **2 billets révoqués**. Le rapport
  [`reports/event-commerce-v3.json`](./reports/event-commerce-v3.json) porte
  l'empreinte SHA-256
  `d8343e49b37e9aa993afcba3ce6ef8cc70a7f540559fda6d98b9397a361f6896`.

### Portefeuille de billets et contrôle d’entrée

- la migration réversible `00064_community_event_check_ins.sql` ajoute une
  projection de contrôle au billet et un journal append-only séparé ; le cycle
  **63 → 64 → 63 → 64** a été validé sur la base de test et la version 64 est
  appliquée à la base principale ;
- le portefeuille privé `/panel/event-tickets` expose uniquement les billets
  du compte. Chaque QR est signé par HMAC à partir de la clé privée du domaine
  Commerce et place sa preuve dans le fragment `#` de l’URL : elle ne traverse
  donc ni Next, ni Go, ni les journaux HTTP lors de l’ouverture du scanner ;
- `/panel/events/check-in` charge les participants par AJAX, réserve la
  validation au propriétaire de l’événement ou à un administrateur, exige une
  confirmation explicite, CSRF et une clé d’idempotence, puis met l’interface à
  jour sans rechargement ; un billet remboursé, falsifié ou déjà contrôlé est
  refusé ;
- `TestEventPassWalletAndCheckInAreOwnerScopedAndIdempotent` valide la propriété
  acheteur, l’accès organisateur, la signature, le rejeu idempotent, le refus du
  second passage et l’absence de double audit ;
- `prove-event-check-in.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, tiers `403`, CSRF absent `403`, QR falsifié `403`, premier
  contrôle `200`, rejeu identique `200`, second contrôle `409`, exactement
  **1 journal / 1 audit / 1 événement outbox**, et **0 fuite** de la preuve QR.
  Le rapport [`reports/event-check-in-v3.json`](./reports/event-check-in-v3.json)
  porte l’empreinte SHA-256
  `9f66202a90a36d04e436d837feb716c94e3ed098da3c1bb4da6452b7c9447c61`.

### Création et modération natives des événements

- la migration réversible `00065_community_event_editorial_workflow.sql`
  ajoute soumission, publication, contrôle éditorial et décisions append-only.
  Son cycle **64 → 65 → 64 → 65** est validé sur `lms_v3_test` et les bases
  principale et de test sont en version **65** ;
- les organisateurs disposent maintenant de `/panel/events`,
  `/panel/events/new` et `/panel/events/{publicId}/edit` pour créer et modifier
  un brouillon complet : métadonnées, calendrier, accès, billets, avantages,
  intervenants et lieu. La soumission verrouille le dossier jusqu’à la décision ;
- les administrateurs traitent la file sur
  `/panel/admin/events/moderation`. Une approbation publie atomiquement la fiche
  publique ; un refus conserve son motif pour l’organisateur. Toute décision
  reste immuable et auditée ;
- les listes de gestion hydratent billets, intervenants et lieux en **trois
  requêtes groupées**, sans N+1. Les modifications économiques sont refusées
  dès qu’une vente ou réservation existe ;
- huit opérations Web sont ajoutées au contrat OpenAPI. Elles utilisent les
  permissions Laravel historiques `panel_events_lists` et
  `panel_events_create`, des DTO explicites, CSRF, Policies de ressource et
  clés d’idempotence ; la matrice compte désormais **228 opérations** sans
  permission manquante ;
- `TestManagedEventEditorialWorkflowIsScopedIdempotentAndAudited` couvre
  propriété, rejouabilité, conflit, verrouillage, relations groupées,
  modération, visibilité publique et absence de fuite ;
- `prove-event-authoring.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, CSRF absent `403`, tiers `404`, création `201`, rejeu `200`,
  divergence `409`, soumission, verrouillage `409`, organisateur refusé en
  modération `403`, approbation et rejeu, seconde décision `409`, rendu SSR des
  quatre pages `200`, puis exactement **1 événement / 1 billet / 1 intervenant
  / 1 lieu / 1 décision / 4 audits / 4 événements outbox** et **0 fuite** du
  texte privé. Le rapport
  [`reports/event-authoring-v3.json`](./reports/event-authoring-v3.json) porte
  l’empreinte SHA-256
  `e3bd71282edb0bc8f82e282cff941b1fe88f6d27b41986072d694397bb0dc549`.

### Dépôt et modération natifs des recherches

- la migration réversible `00066_research_editorial_authoring.sql` autorise les
  identités UUID natives sans altérer les identifiants historiques, ajoute le
  message du réviseur, la file éditoriale indexée et des décisions append-only.
  Le cycle de retour a été validé sur `lms_v3_test` ; les bases principale et de
  test ont validé ce cycle avant l’ajout des migrations suivantes ; les deux
  bases sont maintenant en version **70** ;
- les chercheurs disposent de `/panel/research`, `/panel/research/new` et
  `/panel/research/{publicId}/edit`. Le même formulaire contrôlé couvre les huit
  types documentaires, métadonnées localisées, domaines, mots-clés, auteurs,
  affiliations, ORCID/ROR, DOI/ISBN et confirmation des droits ;
- la soumission exige au minimum droits confirmés, domaine et auteur puis
  verrouille le dossier. `/panel/admin/research/moderation` permet publication,
  demande de correction ou refus ; aucune décision éditoriale ne peut être
  modifiée ou supprimée en exploitation ;
- les relations sont chargées par lots pour les listes et la file, les UUID
  publics sont seuls exposés, les DTO n'incluent ni propriétaire interne ni
  secret. Chaque mutation utilise session, CSRF, clé d'idempotence, transaction
  sérialisable, audit et outbox dépourvus de contenu scientifique privé ;
- huit opérations ont été ajoutées au contrat OpenAPI. Les permissions Laravel
  historiques `panel_research`, `panel_research_create`,
  `panel_research_manage` et `admin_research_moderation` sont appliquées côté
  Go ; les opérations restent toutes classées sans permission manquante ;
- `TestManagedResearchEditorialWorkflowIsScopedIdempotentAndAudited` et la
  suite Go complète valident propriété, rejouabilité, conflits, relations,
  verrouillage, modération, publication et absence de fuite ; `go vet`, ESLint,
  TypeScript strict et le build Next de production sont également verts ;
- `prove-research-authoring.ps1` traverse réellement Next BFF → Go →
  PostgreSQL : anonyme `401`, CSRF absent `403`, tiers `404`, création `201`,
  rejeu `200`, divergence `409`, modification, soumission, verrouillage `409`,
  auteur refusé en modération `403`, approbation et rejeu, seconde décision
  `409`, API et quatre rendus SSR `200`. La persistance observée est exactement
  **1 publication / 1 domaine / 2 mots-clés / 1 auteur / 1 affiliation / 1
  identifiant / 1 version / 2 décisions / 4 audits / 4 événements outbox**, avec
  **0 fuite** du texte privé ;
- le rapport
  [`reports/research-authoring-v3.json`](./reports/research-authoring-v3.json)
  porte l'empreinte SHA-256
  `a2505b65e622bc5433556202f6a7ec0cb209bff83ab73ee1dbbf7c4a42052fed`.

### Citations et interopérabilité scientifique

- les fiches Recherche produisent maintenant de vrais fichiers **BibTeX**,
  **RIS** et **CSL-JSON** depuis l’API Go, avec type MIME, nom de fichier
  neutralisé, `nosniff` et uniquement les métadonnées publiques autorisées ;
- Next.js relaie ces exports sans modifier les octets. Les boutons de la fiche
  utilisent les routes canoniques
  `/research/{publicId}/citations/{bib|ris|json}` et les anciennes URLs
  `cite.*` conservent leur compatibilité au moyen d’une redirection permanente
  HTTP 308 ;
- `/oai/research` implémente les six verbes OAI-PMH 2.0 nécessaires :
  `Identify`, `ListMetadataFormats`, `ListSets`, `ListIdentifiers`,
  `ListRecords` et `GetRecord`. Le format `oai_dc`, les filtres de dates et de
  type, les identifiants persistants et les erreurs protocolaires sont
  contrôlés ;
- les publications retirées ou rétractées restent signalées par un en-tête
  persistant `status="deleted"`, sans métadonnées. Les brouillons, documents
  privés et publications non publiées sont exclus à la source PostgreSQL ;
- l’opération publique de citation est décrite dans OpenAPI. Après ajout des
  opérations de fichiers natives, la matrice compte **240 opérations**, dont
  **42 publiques** et **191 protégées**, sans permission manquante ;
- les tests unitaires couvrent les trois formats, l’échappement XML, Dublin
  Core, les suppressions persistantes et les erreurs OAI. La suite Go complète
  et `go vet` passent sous Linux ; ESLint, TypeScript strict et le build Next
  passent également ;
- `prove-research-interoperability.ps1` crée deux notices isolées, valide la
  parité Go/Next des trois citations, la redirection historique, les six verbes
  OAI, le XML, les erreurs et l’absence du brouillon privé, puis nettoie ses
  données. Le rapport
  [`reports/research-interoperability-v3.json`](./reports/research-interoperability-v3.json)
  porte l’empreinte SHA-256
  `945ba56269f7ef3c1b46d20f98c532a6978924a78307952184d76ce997f20ace`.

### Livraison sécurisée des fichiers Recherche

- la migration réversible `00067_research_file_metrics.sql` autorise les
  événements métriques natifs Go sans identifiant Laravel et impose une
  unicité journalière par publication, fichier, action et visiteur. Son cycle
  `up → down → up` a réussi sur `lms_v3_test`, puis les bases principale et de
  test ont été portées en version **67** à cette étape, puis en version **68**
  lors de l’ajout du dépôt natif ;
- `GET /api/v3/research/{publicId}/files/{fileId}/{view|download}` résout les
  objets dans un stockage borné, interdit toute traversée de chemin et sert
  les octets avec `nosniff`, CSP restrictive, `no-store` et disposition
  neutralisée. Les requêtes partielles HTTP `Range` restent disponibles pour
  les lecteurs PDF ;
- l'autorisation combine état éditorial, accès public/authentifié/embargo/privé,
  analyse antivirus, propriétaire, administration et blocage réciproque. Une
  ressource refusée reste indistinguable d'une ressource absente ;
- Next.js relaie le flux binaire, les cookies et les plages d'octets sans
  charger le fichier en mémoire. La fiche SSR n'affiche que les fichiers
  publics, publiés, propres et effectivement accessibles ;
- les vues et téléchargements sont pseudonymisés et dédupliqués. Le compteur
  matérialisé n'augmente qu'à la première insertion d'un téléchargement et
  reste reconstructible depuis les événements sources ;
- les tests couvrent accès, blocage, antivirus, embargo, propriétaire,
  authentification, traversée de chemin, noms de fichiers et en-têtes. La suite
  Go complète, `go vet`, ESLint, TypeScript strict et le build Next sont verts ;
- `prove-research-file-delivery.ps1` valide réellement Go et Next sur lecture,
  téléchargement, rejeu, `Range`, compte vérifié et cinq refus de sécurité,
  contrôle la persistance **1 téléchargement / 2 vues publiques / compteur 1**,
  puis supprime base et fichiers temporaires. Le rapport
  [`reports/research-file-delivery-v3.json`](./reports/research-file-delivery-v3.json)
  porte l'empreinte SHA-256
  `982494a9892321c2fea33e62b12f20b06f77bc29e449cf2cb3844d044340061a`.

### Dépôt natif des fichiers Recherche

- la migration réversible `00068_research_native_files.sql` permet aux fichiers
  créés par Go de ne plus dépendre d’un identifiant Laravel. Son cycle
  `up → down → up` est validé sur `lms_v3_test` et les bases principale et de
  test sont toutes deux en version **68** ;
- `POST /api/v3/me/research/{identifier}/files` enregistre un flux multipart
  sans charger le document en mémoire. Le stockage local écrit d’abord un
  fichier temporaire en mode privé, calcule SHA-256 pendant la copie puis fait
  un renommage atomique dans un chemin borné par UUID ;
- les rôles principal, annexe et données, les accès hérités/public/authentifié/
  embargo/privé, les dates d’embargo, la limite de **50 Mo** et le maximum de
  **10 fichiers actifs** sont validés côté Go. Le fichier principal doit être un
  PDF et chaque format autorisé est confronté à sa signature réelle ;
- la signature de test EICAR est rejetée avant persistance. Avec antivirus exigé,
  un dépôt reste `pending` jusqu’au verdict du scanner ; en développement sans
  scanner il est explicitement marqué `not_configured`, état que la production
  peut interdire par configuration ;
- l’écriture est sérialisable, propriétaire ou administrateur seulement,
  limitée aux brouillons et demandes de correction, protégée par CSRF et clé
  d’idempotence. Le même rejeu retourne le fichier initial, un checksum déjà
  actif est refusé et toute erreur de base déclenche la suppression compensatoire
  de l’objet nouvellement écrit ;
- `DELETE /api/v3/me/research/{identifier}/files/{fileId}` effectue une
  suppression logique idempotente et auditée. L’objet physique est conservé
  pour la politique de rétention et n’est plus livrable ; audits et outbox ne
  contiennent ni document ni texte scientifique privé ;
- le formulaire Next.js de gestion Recherche affiche, ajoute, consulte et retire
  les fichiers avec les composants et icônes du thème existant. Son BFF relaie
  le corps multipart en streaming et conserve session, CSRF et idempotence ;
- les deux nouvelles opérations portent la matrice à **240 opérations** :
  **42 publiques**, **7 défis anonymes**, **191 protégées**, **128 avec CSRF**,
  **22 administratives**, **191 gardes de ressource** et **39 permissions**,
  sans aucune permission absente ;
- les tests couvrent MIME falsifié, EICAR, propriété, rejeu, doublon, hydratation,
  suppression et verrouillage après soumission. La suite Go complète, `go vet`,
  ESLint, TypeScript strict et le build Next de production sont verts ;
- `prove-research-file-authoring.ps1` traverse réellement Next BFF → Go →
  PostgreSQL et stockage : anonyme `403`, dépôt PDF `201`, rejeu `200`, doublon
  `409`, PDF falsifié et format interdit `422`, accès propriétaire `200`, accès
  anonyme `404`, éditeur SSR `200`, suppression et rejeu `200`, puis accès
  `404`. Avant retrait, la persistance est exactement **1 fichier actif / 2
  audits / 2 événements outbox** ; après retrait elle est **0 actif / 1 supprimé
  / 3 audits / 3 événements outbox**, sans résidu de données ou répertoire QA ;
- le rapport
  [`reports/research-file-authoring-v3.json`](./reports/research-file-authoring-v3.json)
  porte l’empreinte SHA-256
  `59b7adfbc235610d5b9045c215d44ef203ee4c422713091d58ff32646645051e`.

### Interactions communautaires Recherche

- la migration réversible `00069_research_native_interactions.sql` autorise
  commentaires, réactions et favoris créés nativement par Go sans identifiant
  Laravel. Son cycle réel `68 → 69 → 68 → 69` a réussi sur `lms_v3_test`, puis
  la version **69** a été appliquée aux bases principale et de test ;
- la fiche publique personnalise désormais son état pour le lecteur connecté
  sans exposer de donnée privée : réaction courante, favori et propriété. Les
  utilisateurs bloqués sont exclus des contenus, commentaires et mutations ;
- quatre mutations natives sont disponibles : réaction à une publication,
  favori, commentaire/réponse et réaction à un commentaire. Elles exigent une
  session vérifiée, CSRF et une clé UUID d’idempotence ; un rejeu identique
  retourne l’état autoritatif, tandis qu’une réutilisation divergente répond
  `409` ;
- les réponses sont limitées à deux niveaux. Chaque écriture est sérialisable,
  auditée et placée dans l’outbox, mais le corps des commentaires n’est jamais
  copié dans les journaux ni dans les événements ;
- la fiche Next.js fournit réactions optimistes avec restauration en erreur,
  favori, commentaire, réponse et réactions aux commentaires, sans recharger
  la page. Un visiteur est renvoyé vers la fenêtre de connexion existante ;
- le contrat OpenAPI et la matrice comptent maintenant **244 opérations** :
  **42 publiques**, **7 défis anonymes**, **195 protégées**, **132 avec CSRF**,
  **22 administratives**, **195 gardes de ressource** et **39 permissions**,
  sans permission manquante ;
- les tests PostgreSQL couvrent idempotence, changement/retrait de réaction,
  blocage réciproque, profondeur des réponses, visibilité et exactitude des
  audits. La suite Go complète, `go vet`, ESLint, TypeScript strict et le build
  Next de production sont verts ;
- `prove-research-interactions.ps1` traverse réellement Next BFF → Go →
  PostgreSQL : anonyme et CSRF absent `403`, mutations et replays `200/201`,
  divergence `409`, troisième niveau `422`, blocage `403/404` et page SSR
  `200`. La persistance contrôlée est exactement **1 réaction publication / 1
  réaction commentaire / 1 favori / 3 commentaires / 5 audits / 5 événements
  outbox / 0 fuite du corps** ;
- le rapport
  [`reports/research-interactions-v3.json`](./reports/research-interactions-v3.json)
  porte l’empreinte SHA-256
  `3da7f00848d8a268d72f8180324dad98469e9d00ee213b00e26d02c1fe1385a8`.

### Signalements et modération communautaire Recherche

- la migration réversible `00070_research_report_moderation.sql` étend les
  signalements importés aux publications et commentaires natifs, ajoute clés
  d’idempotence, unicité des dossiers actifs et décisions administratives
  append-only. Son cycle réel `69 → 70 → 69 → 70` est validé sur la base de
  test et les deux bases sont en version **70** ;
- un utilisateur vérifié peut signaler une publication ou un commentaire pour
  spam, harcèlement, lien dangereux, droit d’auteur, désinformation, vie privée
  ou autre motif. Il ne peut ni signaler son propre contenu, ni ouvrir deux
  dossiers actifs sur la même cible ; blocages et visibilité sont revérifiés ;
- la file `/panel/admin/research/reports` est protégée par la permission
  Laravel historique `admin_research_moderation`, triée par risque et filtrable
  par état. Le modérateur peut examiner, rejeter, résoudre ou masquer un
  commentaire ; une décision terminale ne peut plus être remplacée ;
- le bouton Iconsax « Signaler » et sa modale sont intégrés à la fiche et aux
  commentaires sans rechargement. La file administrative réutilise le shell,
  les cartes, boutons et modes du thème existant ;
- les détails et notes de modération restent dans les tables autorisées et ne
  sont jamais copiés dans l’audit ni l’outbox. Le masquage retire immédiatement
  le commentaire public et empêche toute nouvelle réaction ;
- quatre opérations portent la matrice à **248 opérations** : **42 publiques**,
  **7 défis anonymes**, **199 protégées**, **135 avec CSRF**, **24
  administratives**, **199 gardes de ressource** et **39 permissions**, sans
  permission absente ;
- `prove-research-report-moderation.ps1` valide réellement anonyme `403`, accès
  administrateur refusé `403`, création/rejeux `200/201`, doublon et seconde
  décision `409`, file et écran admin `200`, risque prioritaire **120**, puis
  masquage public. La persistance est exactement **2 signalements / 1 décision
  / 1 commentaire masqué / 3 audits / 3 événements outbox / 0 fuite privée** ;
- le rapport
  [`reports/research-report-moderation-v3.json`](./reports/research-report-moderation-v3.json)
  porte l’empreinte SHA-256
  `c710fd748a5a0743ec56de36e138a7be6fdb40c422f0a3a0b394473138ed677e`.

### Centre de notifications privé

- la migration réversible `00071_platform_notifications.sql` crée les
  notifications adressées et leurs reçus de lecture/suppression dans le schéma
  `platform`. Les bases principale et de test sont toutes deux en version
  **71** ;
- l’importeur `import-notifications` reprend les notifications Laravel
  individuelles et leurs statuts dans une transaction sérialisable. Deux
  exécutions successives conservent exactement **2 sources / 2 cibles**. Les
  anciennes diffusions globales sont volontairement refusées en mode strict
  tant qu’une politique d’expansion d’audience n’est pas définie ;
- cinq opérations privées permettent de lister, compter les non-lues, marquer
  une notification ou toutes les notifications comme lues et masquer une
  notification. Elles exigent une session vérifiée, la permission historique
  `panel_notifications_lists` et le CSRF pour chaque mutation ;
- la page Next `/panel/notifications` fournit filtres, pagination et mises à
  jour optimistes. L’en-tête affiche le compteur non lu, actualisé au montage,
  après chaque mutation et toutes les trente secondes, sans exposer le contenu
  d’un autre destinataire ;
- les commentaires et réponses Recherche avertissent les auteurs concernés,
  les signalements avertissent les modérateurs et les décisions avertissent le
  déclarant. Ces écritures sont atomiques avec l’action source et ne copient
  jamais le commentaire, le détail du signalement ni la note du modérateur ;
- après intégration de la supervision opérationnelle, la matrice compte **284 opérations** :
  **43 publiques ou signées**, **7 défis anonymes**, **234 protégées**, **155 avec CSRF**,
  **35 administratives**, **235 gardes de ressource** et **46 permissions**,
  sans permission absente ;
- `prove-notifications-workflow.ps1` traverse réellement Next BFF → Go →
  PostgreSQL : anonyme `401`, CSRF absent `403`, ressource étrangère `404`,
  lecture et lecture globale `200`, masquage `200`, écran SSR `200` et aucune
  fuite de contenu étranger. La persistance contrôlée est exactement **2 reçus
  / 2 lus / 1 masqué** ;
- le rapport
  [`reports/notifications-v3.json`](./reports/notifications-v3.json) porte
  l’empreinte SHA-256
  `53cd140e46c26cc2fcb73961ca20d6724c3711aec84426a49652b72b48eee085`.

### GPS professionnel et graphe d’impact

- la migration réversible `00072_professional_impact_goals.sql` crée objectifs,
  compétences visées, itinéraires versionnés, étapes et résultats
  professionnels. Son cycle réel `71 → 72 → 71 → 72` est validé sur la base de
  test et les bases principale et de test sont en version **72** ;
- `import-professional` reprend maintenant les cinq ensembles Laravel. Deux
  exécutions strictes successives conservent exactement **1/1 objectif**,
  **3/3 compétences**, **1/1 itinéraire**, **5/5 étapes** et **0/0 résultat** ;
- six opérations privées permettent de lister, créer et consulter ses objectifs,
  régénérer une nouvelle version d’itinéraire, mettre à jour une étape avec une
  preuve possédée et déclarer un résultat. Elles exigent une session vérifiée,
  la permission historique `panel_professional_impact`, le CSRF sur les
  mutations et une clé UUID d’idempotence ;
- le calcul de progression est déterministe et affiché : **60 % compétences,
  25 % étapes, 15 % preuves**. Les niveaux, écarts, entrées et pondérations
  restent consultables ; aucune IA ni note cachée n’est nécessaire au résultat ;
- les pages Next `/panel/professional/impact` et
  `/panel/professional/impact/{goalID}` réutilisent le shell, Iconsax, les
  couleurs, cartes, responsive et modes du thème existant. Création, statut des
  étapes, preuve, résultat et régénération s’exécutent sans rechargement ;
- `prove-impact-workflow.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, CSRF absent `403`, objectif et étape étrangers `404`, création
  `201`, rejeu stable `200`, rejeu divergent `409`, étape `200`, résultat `201`,
  version **2** et deux écrans SSR `200`. Le rôle de preuve n’est pas
  administrateur et ne possède que la permission explicite du module ;
- la persistance contrôlée est exactement **1 objectif / 2 itinéraires / 1
  résultat / 4 audits / 4 événements outbox**. Le rapport
  [`reports/impact-goals-v3.json`](./reports/impact-goals-v3.json) porte
  l’empreinte SHA-256
  `5362cc19fc5c9ba7e7ec7912d49326466c02ce2698d8f48322283fb3c95243aa`.

### Réseau professionnel natif

- la migration réversible `00073_professional_network_native.sql` autorise les
  relations Go natives sans identifiant Laravel, distingue connexions et
  abonnements et impose leur unicité directionnelle. Son cycle réel
  `72 → 73 → 72 → 73` est validé et les bases principale et de test sont en
  version **73** ;
- `import-professional` reste strictement idempotent : deux exécutions
  successives conservent **1/1 connexion historique**, **2/2 abonnements** et
  **0/0 blocage** ;
- sept opérations privées gèrent espace réseau, invitations, décisions,
  retrait, abonnement, blocage et déblocage. Toutes exigent la permission
  historique `panel_professional_network`; les six mutations exigent CSRF et
  une clé UUID d’idempotence ;
- les écritures sérialisables utilisent un verrou de paire de comptes. Les
  contrôles de blocage sont bilatéraux, une réponse à une invitation est
  réservée au destinataire et un déblocage ne restaure jamais une relation ;
- la page Next `/panel/professional/network` réutilise le shell, Iconsax, le
  thème clair/sombre et le responsive existants. Les portfolios exposent les
  actions connecter, suivre, discuter, proposer une mission et bloquer sans
  rechargement ;
- `prove-professional-network.ps1` traverse réellement Next BFF → Go →
  PostgreSQL avec trois comptes et un rôle non administrateur : anonyme `401`,
  CSRF absent `403`, décision étrangère `404`, rejeu stable `200`, divergence
  `409`, blocage bilatéral `403` et écran SSR `200` ;
- la persistance contrôlée est exactement **3 relations / 0 blocage final / 8
  audits / 8 événements outbox / 4 notifications**. Le motif privé de blocage
  n’apparaît ni dans l’audit ni dans l’outbox. Le rapport
  [`reports/professional-network-v3.json`](./reports/professional-network-v3.json)
  porte l’empreinte SHA-256
  `1e96101ff43f873ed02116d1b38009ce006c66d3944aa0c4610b7dc0352f58ca`.

## Avancement G6 du 29 septembre 2026

### Panier, commandes et codes promotionnels

- migrations réversibles `00041_commerce_discount_codes.sql` et
  `00042_commerce_discount_currency.sql` : codes, périmètres cours/comptes,
  consommations, réservations et devise contractuelle ; cycle PostgreSQL réel
  `42 -> 41 -> 42` validé dans `lms_v3_test` ;
- import Go idempotent des tables Laravel `discounts`, `discount_courses` et
  `discount_users`, avec refus explicite des sources ou collisions ambiguës ;
  réconciliation du run `94db81e5-d924-4edd-ad25-479a161eba79` réussie sur
  **0/0 code**, **0/0 rattachement cours**, **0/0 rattachement compte** et
  **2/2 ventes historiques** ;
- validation serveur `POST /api/v3/cart/coupons/validate`, puis recalcul
  autoritatif pendant le checkout : fenêtre temporelle, devise, premier achat,
  minimum, périmètre utilisateur/cours et capacité sont revérifiés sous
  transaction ;
- réservation à la création de commande, libération à l'expiration ou à
  l'annulation, capture au paiement et état remboursé lors d'un remboursement ;
  la répartition des remises entre lignes reste déterministe ;
- une remise de 100 % termine atomiquement une commande sans créer de faux
  paiement ni écriture comptable : accès pédagogique, vente à montant nul,
  compteur du cours et consommation du code sont néanmoins cohérents ;
- administration native Go/Next sous `/panel/admin/discount-codes` et
  `GET|POST /api/v3/admin/discount-codes`,
  `PATCH /api/v3/admin/discount-codes/{identifier}` : recherche, statut,
  pourcentage/montant fixe, plafonds, dates, devise, restrictions, cours et
  comptes ; permissions, CSRF et idempotence restent contrôlés côté Go ;
- les codes privés ne sont jamais copiés dans les audits ni dans l'outbox.
  La preuve runtime `prove-discount-administration.ps1` valide anonyme `401`,
  création `201`, rejeu identique, doublon `409`, relations **1/1**, mise à
  jour `active -> inactive`, page SSR `200` et absence de fuite **0/0**.

### Paiement hors ligne, achats et registre financier

- le scénario `prove-offline-payment.ps1` valide réellement Next BFF → Go →
  PostgreSQL : panier **12 500**, remise privée **2 500**, commande **10 000**,
  preuve de paiement, contrôle administrateur, inscription différée, capture,
  historique d'achat, puis remboursement et révocation ;
- chaque capture et remboursement produit exactement une transaction équilibrée
  de deux lignes débit/crédit ; la preuve observée est
  `posted|1|2|10000|10000`, puis `posted|2|10000|10000` pour la contrepassation ;
- les références de paiement et codes privés restent absents des audits et de
  l'outbox, tandis que les métadonnées sûres permettent le rapprochement ;
- les rejeux avec la même clé sont stables et une seconde décision divergente
  retourne `409`, sans double vente, inscription, remboursement ou écriture ;
- `/panel/purchases`, `/panel/admin/offline-payments` et
  `/panel/admin/financial-journal` sont rendus par Next avec le design historique
  et ont été contrôlés en HTTP `200` avec les données temporaires attendues ;
- validation globale du lot : suites Go PostgreSQL, `go vet`, contrat OpenAPI
  3.1, ESLint, TypeScript strict, build Next de production et audit npm runtime
  sans vulnérabilité réussis.

### Paiement hébergé et webhooks signés

- les migrations réversibles `00074_commerce_online_payments.sql` et
  `00075_commerce_provider_clearing.sql` ajoutent les reçus de webhooks
  dédupliqués, sans charge utile brute, et distinguent comptablement le compte
  de compensation d’un prestataire en ligne ;
- l’adaptateur Go est volontairement indépendant du fournisseur et reste
  désactivé tant que nom, URL HTTPS et secret d’au moins 32 caractères ne sont
  pas configurés. Il crée une tentative et une redirection hébergée, mais le
  retour navigateur ne peut jamais capturer la commande ;
- le webhook vérifie un HMAC SHA-256 en temps constant sur `timestamp.body`,
  refuse les événements de plus de cinq minutes, contrôle montant et devise,
  puis déduplique `(provider, provider_event_id)` dans une transaction
  sérialisable ;
- la capture, la vente, l’écriture comptable équilibrée et l’accès pédagogique
  sont atomiques. Échec ou annulation libère remises et réservations ; un rejeu
  ne crée aucune seconde vente, inscription ou écriture ;
- la page Next de commande détecte la capacité serveur, conserve le thème
  historique et ouvre le checkout via un BFF protégé par session, CSRF et clé
  d’idempotence. Le paiement hors ligne reste disponible en parallèle ;
- `prove-online-payment.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, CSRF absent `403`, signature invalide `401`, montant divergent
  `409`, retour navigateur sans capture, puis capture et rejeu `200`. La preuve
  finale est exactement
  `paid|captured|1|2|1|1|1|1|2|18900|18900|provider_clearing` ; un événement
  signé mais incohérent reste journalisé `failed`, et son rejeu demeure refusé ;
- le rapport
  [`reports/online-payment-v3.json`](./reports/online-payment-v3.json) porte
  l’empreinte SHA-256
  `6bc5984f07d285e57174a640733a54ff7a2e45b6a860d9991a008f398f9d6aae`.

### Rapprochement prestataire immuable

- la migration réversible `00076_payment_reconciliation.sql` ajoute les
  instantanés et lignes de rapprochement append-only. Son cycle réel
  `75 → 76 → 75 → 76` est validé sur `lms_v3_test`; les bases principale et de
  test sont en version **76** ;
- les routes administratives
  `GET|POST /api/v3/admin/payment-reconciliations` et
  `GET /api/v3/admin/payment-reconciliations/{identifier}` exigent session
  vérifiée, rôle administrateur et permission `admin_sales_list`; l'import
  exige en plus CSRF et clé d'idempotence ;
- le moteur compare les références, états, montants et devises du relevé aux
  tentatives internes terminales. Il distingue explicitement correspondance,
  absence côté LMS, absence côté prestataire et divergence de montant, état
  ou devise, sans capturer, rembourser ni modifier une commande ;
- `/panel/admin/payment-reconciliation` conserve le shell et le design du LMS,
  accepte CSV ou JSON (2 000 lignes au maximum), filtre et pagine côté serveur,
  puis charge le détail sans rechargement via le BFF Next protégé ;
- `prove-payment-reconciliation.ps1` traverse réellement Next BFF → Go →
  PostgreSQL : anonyme `401`, CSRF absent `403`, doublon de ligne `422`,
  doublon de relevé `409`, rejeu stable `201`, page SSR `200` et `UPDATE` SQL
  refusé. La persistance contrôlée est exactement
  `review_required|4|4|1|4|851|700|5|amount_mismatch:1,currency_mismatch:1,matched:1,missing_internal:1,missing_provider:1` ;
- le rapport
  [`reports/payment-reconciliation-v3.json`](./reports/payment-reconciliation-v3.json)
  porte l'empreinte SHA-256
  `13c2cb657849ac1c076687300fcc6dc4a630fee6bd93a4aeb104438deed48660` ;
- validation globale : tests Go/PostgreSQL séquentiels, `go vet`, contrat
  OpenAPI, matrice d'autorisation, ESLint, TypeScript strict, build Next de
  production et audit npm runtime sans vulnérabilité réussis.

### Reversements vendeurs et réservation de solde

- la migration réversible `00077_commerce_seller_payouts.sql` ajoute une file
  append-only de demandes vendeur, la preuve de décision et le lien vers la
  transaction comptable de sortie. Son cycle réel `76 → 77 → 76 → 77` est
  validé sur `lms_v3_test`; les bases principale et de test sont en version
  **77** ;
- les trois opérations vendeur calculent le solde, listent ses seules demandes
  et réservent atomiquement un montant. Les trois opérations administratives
  listent la file et permettent uniquement de confirmer un transfert externe
  réellement exécuté ou de rejeter avec justification ;
- les routes exigent session vérifiée, permissions historiques dédiées, CSRF
  et clé UUID d'idempotence pour chaque mutation. Le rôle administrateur reste
  obligatoire pour confirmer ou rejeter ;
- la réservation verrouille le compte `seller_payable` et déduit les demandes
  en attente. Deux demandes concurrentes ne peuvent donc jamais dépasser le
  solde. Une confirmation débite le payable vendeur et crédite le compte de
  compensation du prestataire dans une transaction publiée et équilibrée ;
- la référence brute du prestataire n'est jamais persistée, auditée ni placée
  dans l'outbox : seules son empreinte SHA-256 et ses quatre derniers caractères
  sont conservés pour l'anti-doublon et l'affichage ;
- `/panel/financial/payouts` et `/panel/admin/payouts` conservent le shell,
  Iconsax, les couleurs, cartes, clair/sombre et responsive du LMS. Le vendeur
  voit son disponible et dépose sans rechargement; l'administrateur filtre et
  décide dans une modale explicite, sans succès optimiste financier ;
- `prove-seller-payouts.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonymes `401`, non-administrateur `403`, CSRF absent `403`, preuve invalide
  `422`, découvert `409`, référence externe dupliquée `409`, rejeux stables,
  pages vendeur/admin `200` et `UPDATE` SQL refusé ;
- la preuve finale est exactement **2 demandes** (`completed:6000` et
  `rejected:1000`), **2 écritures** équilibrées `6000/6000`, un solde final
  **4 000**, aucune réservation pendante, **4 audits**, **4 événements métier**
  et **1 événement comptable**, sans fuite de référence brute ;
- le rapport
  [`reports/seller-payouts-v3.json`](./reports/seller-payouts-v3.json) porte
  l'empreinte SHA-256
  `dbd655beb40f0be2f155e728d3552b7c3f4db2e02ffd05d5b52ef4728c679261` ;
- validation globale : **278 opérations** OpenAPI/autorisations sans permission
  manquante, suites Go/PostgreSQL séquentielles, `go vet`, ESLint, TypeScript
  strict, build Next de production et audit npm runtime sans vulnérabilité.

### Règles fiscales, reçus et avoirs immuables

- la migration réversible `00078_commerce_tax_evidence.sql` ajoute les règles
  fiscales versionnées, les preuves de pays, les snapshots de calcul, les reçus,
  les avoirs et leurs lignes. Le cycle réel `78 → 77 → 78` est validé sur
  `lms_v3_test`; les bases principale et de test sont en version **78** ;
- une règle active est choisie par pays, classe fiscale, devise et période,
  avec refus SQL des chevauchements. Les commandes conservent la règle, le taux,
  le pays et la source de preuve effectivement utilisés ;
- la capture émet un reçu `RCT-YYYY-########` et le remboursement un avoir
  `CRN-YYYY-########`. Les documents et lignes sont immuables, numérotés
  séquentiellement et portent une empreinte SHA-256 du contenu canonique ;
- l'administration peut créer, versionner, filtrer et désactiver les règles,
  puis consulter le résumé brut/net. La lecture acheteur est limitée à ses
  commandes et les achats historiques sans reçu n'affichent aucun faux lien ;
- `/panel/admin/tax` et `/panel/orders/{identifier}/receipt` conservent le shell,
  Iconsax, le thème, le responsive et une impression/PDF propre. Le panier exige
  le pays fiscal et rappelle que le total final est calculé par le serveur ;
- `prove-tax-evidence.ps1` traverse réellement Next BFF → Go → PostgreSQL :
  anonyme `401`, CSRF absent `403`, idempotence, chevauchement `409`, calcul
  **10 000 + 1 500 = 11 500**, accès étranger `404`, immutabilité SQL, reçu,
  avoir, résumé net inchangé et pages SSR `200` ;
- le rapport
  [`reports/tax-evidence-v3.json`](./reports/tax-evidence-v3.json) porte
  l'empreinte SHA-256
  `08c8c2d68c8b62bac6e2170a89853f417731a17965221c795ff4613e7eab6883` ;
- validation globale : **284 opérations** OpenAPI/autorisations, aucune permission
  manquante, suites Go/PostgreSQL séquentielles, `go vet`, ESLint, TypeScript
  strict, build Next de production et audit npm runtime à **0 vulnérabilité**.

G6 reste ouverte pour brancher et certifier un prestataire réel et faire valider
les règles/documents par chaque juridiction cible. Aucun fournisseur non configuré
n'est considéré actif et aucune navigation navigateur ne peut, seule, changer
un état financier.

## Avancement G7 du 20 octobre 2026

### Sauvegarde et restauration de contrôle PostgreSQL/stockage privé

- `prove-v3-backup-restore.ps1` crée un dump PostgreSQL cohérent au format
  custom et une archive des disques privés `v3-private` et `research`, toujours
  sous `C:\laragon\backups\lms-v3` et jamais dans le répertoire Web ;
- la cible destructive est générée sous la forme stricte
  `lms_v3_restore_check_YYYYMMDDHHMMSS`. Elle est créée exclusivement sur le
  PostgreSQL local gardé par le port `54320`, restaurée, contrôlée puis supprimée
  même lorsqu'un contrôle échoue ;
- l'exercice réel restaure la migration **78**, compare exactement les lignes
  des **227 tables**, puis compare chemin, taille et SHA-256 de chaque fichier
  privé. Le fichier contrôlé représente **886 915 octets** ;
- les contrôles complémentaires confirment **0 clé étrangère non validée**, **0
  transaction comptable déséquilibrée** et **0 empreinte fiscale invalide** ;
- le rapport
  [`reports/v3-backup-restore.json`](./reports/v3-backup-restore.json) porte
  l'empreinte SHA-256
  `b422d2bb33a7834ce8ab78cc9fa55fcb34c8bfa935e1b1a703339c86793b6965` ;
- cette preuve locale indique volontairement `encrypted=false` et
  `production_eligible=false`. La porte production exigera chiffrement KMS,
  rétention, copie hors site, restauration chronométrée sur staging et alertes
  automatiques avant toute bascule générale.

### Distribution durable de l’outbox

- `cmd/outbox-worker` revendique les événements PostgreSQL par lots avec
  `FOR UPDATE SKIP LOCKED`, bail nominatif, tentatives bornées, reprise
  exponentielle et état terminal explicite ; plusieurs workers peuvent donc
  fonctionner sans revendiquer simultanément le même événement ;
- les événements sont publiés dans le flux Redis persistant
  `lms:v3:events`. Le contrat est volontairement **at-least-once** : chaque
  consommateur doit dédupliquer avec `event_id` avant tout effet externe ;
- le worker ne journalise jamais la charge utile et ne marque la vérité
  PostgreSQL comme publiée qu’après acceptation Redis. Le service systemd
  durci `infra/systemd/lms-outbox-worker.service` fournit redémarrage,
  confinement et arrêt gracieux ;
- `prove-outbox-worker.ps1` crée un événement isolé dans `lms_v3_test`, lance
  le vrai worker, contrôle l’identité dans Redis, le marqueur PostgreSQL,
  l’unique tentative et l’absence de charge utile dans les journaux ;
- le rapport
  [`reports/outbox-worker-v3.json`](./reports/outbox-worker-v3.json) porte
  l’empreinte SHA-256
  `2e67eeb3b20c344656826ee17dc5aaa7a74e02665ef36da8cefcc25a8efa9475`.

### Supervision opérationnelle native

- `GET /api/v3/admin/operations/health` est protégé par session vérifiée,
  rôle administrateur strict et permission historique
  `admin_general_dashboard_show`. Il n’expose que des agrégats : aucune charge
  utile outbox, identité, référence de paiement ou donnée secrète ;
- le snapshot mesure PostgreSQL, Redis et son flux durable, version de
  migration, connexions, taille de base, file outbox, webhooks en échec,
  rapprochements à revoir, reversements demandés et maintenance des clés
  d’idempotence ;
- `/panel/admin/operations` réutilise exactement le shell, Iconsax, les cartes,
  le clair/sombre et le responsive existants. L’écran s’actualise toutes les
  **15 secondes** lorsque l’onglet est visible et conserve la dernière mesure
  valide si une dépendance tombe ;
- la preuve réelle refuse l’anonyme en `401`, le non-administrateur en `403`,
  sert l’administrateur et la page SSR en `200`, vérifie les agrégats contre
  PostgreSQL et confirme PostgreSQL/Redis `ready`, migration **78** ;
- au moment de la preuve, la supervision détecte sans mutation surprise **70
  événements en attente**, **0 échec terminal**, **1 webhook en échec**, **2
  rapprochements à revoir** et **16 clés expirées**. Ces signaux sont visibles
  pour traitement mais aucun historique métier n’est publié automatiquement ;
- le rapport
  [`reports/operations-health-v3.json`](./reports/operations-health-v3.json)
  porte l’empreinte SHA-256
  `6010444becc45cd9e857761cebaed985df8f62e1f16a2f44293403d79a738b88`.

### Maintenance bornée des clés d’idempotence

- `cmd/maintenance-worker` supprime par petits lots uniquement les clés restées
  expirées au-delà d’une grâce configurable, **24 heures** par défaut. Le
  verrouillage `FOR UPDATE SKIP LOCKED` évite les verrous de table et permet
  plusieurs instances supervisées ;
- chaque lot réussi produit un audit système agrégé avec le nombre supprimé et
  la durée de grâce. Les clés, empreintes de requête et réponses mémorisées ne
  sont ni journalisées ni recopiées dans l’audit ;
- une configuration dangereuse est refusée : lot nul ou supérieur à 10 000,
  grâce inférieure à une heure et intervalle inférieur à une minute ; le
  service durci `infra/systemd/lms-maintenance-worker.service` est prêt pour
  l’exploitation ;
- la preuve réelle sur `lms_v3_test` retire les deux clés anciennes, conserve
  exactement la clé expirée depuis seulement une heure, vérifie l’audit sans
  données privées et n’altère pas la base principale ;
- le rapport
  [`reports/maintenance-worker-v3.json`](./reports/maintenance-worker-v3.json)
  porte l’empreinte SHA-256
  `49bb02dffca98ce3d2a34f0a0f84e170348afd63c5c07a824c56d0e36ef418d9`.

### Catalogue natif des cours à venir

- la migration réversible `00079_learning_upcoming_courses.sql` introduit les
  cours à venir, leurs traductions et leurs abonnés dans PostgreSQL sans
  modifier les tables historiques ; le cycle réel `78 -> 79 -> 78 -> 79` a
  été validé avant de laisser la base principale en version 79 ;
- l’import Learning reprend désormais `upcoming_courses`,
  `upcoming_course_translations` et `upcoming_course_followers`. Le contrôle
  strict distingue les identifiants MySQL positifs des identifiants négatifs
  réservés aux preuves locales, et l’import complet se réconcilie sans écart ;
- les API Go `GET /api/v3/upcoming-courses` et
  `GET /api/v3/upcoming-courses/{identifier}` appliquent recherche, type,
  catégorie, tri, pagination, repli linguistique, statut public et blocages ;
- les pages Next `/upcoming_courses` et `/upcoming_courses/[slug]` reprennent
  les cartes, icônes, couleurs et structure du thème existant. Les filtres ont
  été adaptés à la largeur réelle du shell central et contrôlés sans
  débordement sur desktop et mobile ;
- les anciennes mutations GET de suivi et favori n’ont volontairement pas été
  reproduites. Elles seront remplacées par des mutations authentifiées,
  idempotentes et protégées par CSRF ;
- MySQL ne contient actuellement aucun cours à venir. Une preuve temporaire
  PostgreSQL vérifie donc la liste, le détail, les contrats identiques Windows
  et Linux et l’invisibilité des brouillons, puis supprime intégralement ses
  données. Le rapport
  [`reports/upcoming-course-runtime-v3.json`](./reports/upcoming-course-runtime-v3.json)
  porte l’empreinte SHA-256
  `caba6696fc4637bb50f71e190e29b542106180ce19a3412d8a8be6f20c6848eb`.

### Contact public natif et traçable

- la migration réversible `00080_platform_contact.sql` introduit la
  configuration de contact et les messages entrants dans PostgreSQL. Le cycle
  réel `79 -> 80 -> 79 -> 80` a été validé ; la migration d’administration
  suivante place désormais la base principale en version **81** ;
- les API Go `GET /api/v3/contact` et `POST /api/v3/contact` servent les
  coordonnées publiques et acceptent une demande sans exposer de donnée
  privée. Chaque mutation exige un jeton signé à durée courte, une clé UUID
  d’idempotence, une origine exacte et passe par une limitation Redis ;
- la soumission refuse les champs inconnus, limite le corps à 32 Kio, contrôle
  le piège anti-robot et rejoue sans doublon une requête identique. Une même
  clé avec un contenu différent est refusée en `409` ;
- l’événement outbox `ContactMessageSubmitted` contient uniquement
  l’identifiant public du message. Nom, adresse électronique, téléphone, sujet
  et texte ne sont jamais recopiés dans le journal d’événements ;
- la page Next `/contact` et son BFF conservent le shell, les cartes, Iconsax,
  le clair/sombre et la navigation mobile du thème existant. Le formulaire est
  envoyé sans rechargement, garde ses valeurs lors d’une erreur et renouvelle
  son jeton après une réussite ;
- l’importeur `cmd/import-contact` réconcilie les anciens messages Laravel par
  identifiants déterministes. L’import strict réel est réussi et le contrôle
  visuel a été validé sur desktop et sur une largeur mobile de 520 px ;
- la preuve croisée Windows/WSL vérifie le même contrat de lecture, la création,
  le rejeu idempotent, le conflit, le rejet cross-origin, une seule écriture
  PostgreSQL et une seule écriture outbox sûre, puis supprime ses données de
  test. Le rapport
  [`reports/contact-runtime-v3.json`](./reports/contact-runtime-v3.json) porte
  l’empreinte SHA-256
  `78f3cf87895fa097d76844ebcc312ec58e6593b20dfca02a7d171ebb4c985cd9`.

### Administration Contact native

- la migration réversible `00081_platform_contact_administration.sql` ajoute
  le suivi de livraison des réponses, le bail de traitement, l’idempotence et
  la suppression logique auditée sans dupliquer les données privées ;
- les quatre opérations Go de liste, détail, réponse et suppression exigent
  une session vérifiée et des permissions distinctes. Les mutations exigent en
  plus CSRF et une clé UUID d’idempotence ;
- la réponse ne peut effectuer que la transition `pending -> replied`. Elle est
  placée en file PostgreSQL puis livrée par `email-worker` avec bail, reprise,
  backoff et nombre maximal de tentatives. La suppression annule une livraison
  encore en attente ;
- les événements d’audit et d’outbox ne contiennent que les identifiants
  publics et états : ni adresse électronique, ni message, ni réponse ne sont
  copiés dans ces journaux ;
- la page Next `/panel/admin/contact-messages` conserve le thème, Iconsax, le
  responsive et le clair/sombre. Sa disposition à deux volets permet de
  rechercher, filtrer, lire, répondre et supprimer sans rechargement ;
- l’ancienne route `/admin/contacts` redirige explicitement vers cette page et
  n’est plus servie par le repli Laravel. Le contrat OpenAPI courant contient
  **325 opérations** avec une politique exacte pour chacune ;
- la preuve fonctionnelle crée un administrateur temporaire, soumet un message,
  vérifie les refus anonymes, la réponse idempotente, le conflit de seconde
  réponse, la file de livraison, l’audit sûr, la suppression logique et la
  redirection historique, puis nettoie toutes ses données. Le rapport
  [`reports/contact-administration-v3.json`](./reports/contact-administration-v3.json)
  porte l’empreinte SHA-256
  `ce3c007cea9c5c413fb25eb03b06dd4a193d3a6bae898aadd1b553d034b3c4b9` ;
- la même tranche est compilée et testée avec PostgreSQL réel sous Ubuntu WSL.
  Le rapport
  [`reports/contact-administration-linux-v3.json`](./reports/contact-administration-linux-v3.json)
  porte l’empreinte SHA-256
  `f1db68271efcf591a004c59aaa46b8221096fc65955f3c04cfe707dc31543505`.

### Annuaires scientifiques natifs

- les anciennes routes `/research/subjects/{slug}` et
  `/research/authors/{publicId}` sont maintenant rendues par Next dans le shell
  public, avec les mêmes cartes, la pagination, Iconsax, le responsive et les
  modes clair/sombre ;
- les cartes scientifiques relient désormais leurs auteurs et domaines à ces
  pages natives au lieu de laisser des badges ou noms sans action ;
- `GET /api/v3/research/authors/{publicId}` retourne uniquement un contributeur
  rattaché à une publication publique autorisée, ses affiliations publiques et
  sa page de publications. Un auteur présent seulement dans un brouillon reste
  introuvable ;
- le filtre auteur PostgreSQL distingue maintenant la recherche partielle sur
  le nom de l’égalité stricte ORCID ou UUID. Il ne transforme plus un ORCID en
  motif contenant des jokers ;
- le contrat OpenAPI comporte **285 opérations** et la matrice d’autorisation
  confirme explicitement que cette nouvelle lecture est publique ;
- la preuve temporaire croisée crée un auteur public, un auteur de brouillon et
  un domaine, vérifie la parité Windows/WSL, l’invisibilité privée, l’ORCID
  exact et les deux pages SSR, puis supprime toutes ses données. Le rapport
  [`reports/research-directories-v3.json`](./reports/research-directories-v3.json)
  porte l’empreinte SHA-256
  `44b7f1fca9e743c947950d4ad2997c094fc75d92d9238302b4603cbb259aa261`.

### Passeport de preuve public natif

- l’ancienne route `/credentials/{publicId}` est maintenant rendue par Next
  dans le shell public, avec les cartes, Iconsax, clair/sombre, rail contextuel
  et barre basse responsive du thème existant ;
- `GET /api/v3/credentials/{publicId}` ne retourne qu’une preuve vérifiée dont
  le portfolio et la compétence sont publics. Adresse électronique, téléphone,
  métadonnées internes et identifiant historique ne quittent jamais Go ;
- le DTO public contient le titulaire, la compétence, le niveau, le score,
  l’émetteur public éventuel, les dates, l’URL permanente et l’empreinte
  SHA-256 des attributs canoniques. Une compétence masquée ou une preuve non
  vérifiée répond en `404` ;
- la réconciliation des preuves met désormais aussi à jour `created_at` à
  partir de la source UTC. Pour les preuves Laravel déjà publiées, Go conserve
  exactement la représentation temporelle historique utilisée dans leur
  digest : l’empreinte existante reste donc vérifiable après la migration ;
- les contrôles visuels réels sont conformes sur desktop et à 390 px, sans
  débordement ni changement de typographie ou de palette ;
- la preuve croisée compare Windows et WSL, le contrat Laravel historique, la
  page Next, les refus `404`, l’absence de champs privés et l’URL permanente.
  Le rapport
  [`reports/credential-runtime-v3.json`](./reports/credential-runtime-v3.json)
  porte l’empreinte SHA-256
  `fc8854e3932ae4dde7d6d6ee21ae52d01861605295cf04ec8dbc4d728907a814`.

### Référentiel géographique natif

- la migration réversible `00082_platform_regions.sql` introduit dans
  PostgreSQL le référentiel pays, provinces, villes et districts. Son cycle
  réel `82 -> 81 -> 82` est validé sur `lms_v3_test` et les bases principale
  et de test restent en version **82** ;
- `cmd/import-regions` réconcilie la table Laravel `regions` en respectant
  l’ordre de la hiérarchie, des UUID déterministes et une suppression des
  anciennes lignes du bas vers le haut. La source MySQL contrôlée contient
  actuellement zéro région : ce cas vide est importé strictement sans créer
  de données fictives ;
- quatre lectures Go publiques exposent les pays et les descendants d’un
  parent désigné par UUID public ou identifiant historique positif. Les
  identifiants mal formés répondent en `404` avant toute requête SQL ;
- les Route Handlers Next `/regions/countries`,
  `/regions/provincesByCountry/{countryId}`,
  `/regions/citiesByProvince/{provinceId}` et
  `/regions/districtsByCity/{cityId}` conservent exactement les URL et
  collections JSON attendues par les formulaires existants, tout en lisant
  désormais PostgreSQL via Go ;
- la preuve croisée crée une hiérarchie temporaire, contrôle Windows, WSL,
  UUID, identifiants historiques, les quatre contrats de compatibilité,
  l’absence de champs internes et les refus d’identifiants invalides, puis
  supprime toutes les données. Le rapport
  [`reports/region-runtime-v3.json`](./reports/region-runtime-v3.json) porte
  l’empreinte SHA-256
  `a9ec2f116c6780684421cf4cb9bef732c155abfe3b23228c322104deb0ce2ec2`.

### Avatar public SVG natif

- `GET /api/v3/avatars/{identifier}` génère maintenant les avatars par Go à
  partir d’un UUID, d’un ancien identifiant positif ou d’un profil générique.
  Les couleurs déjà présentes dans `identity.account_profiles.avatar_settings`
  sont reprises sans exposer le reste du JSON ni aucune coordonnée privée ;
- les dimensions, le nombre d’initiales et le rapport typographique sont
  bornés. Les couleurs sont limitées à six chiffres hexadécimaux, le texte est
  échappé avant insertion dans le SVG et une palette déterministe remplace
  l’ancienne écriture aléatoire en base déclenchée par une requête GET ;
- le Route Handler Next `/getDefaultAvatar` conserve l’URL et les paramètres
  historiques utilisés dans tout le thème. Il relaie uniquement une liste
  blanche de paramètres, conserve l’ETag et ajoute `nosniff` ainsi qu’une CSP
  restrictive propre au SVG ;
- la preuve Windows/WSL/Next vérifie le même octet SVG, les styles demandés,
  un compte historique, le bornage à 512 px, l’échappement d’une tentative
  d’injection XML, le cache immuable et l’absence de données privées. Le
  rapport [`reports/avatar-runtime-v3.json`](./reports/avatar-runtime-v3.json)
  porte l’empreinte SHA-256
  `f99c6c45b8b2ac78530a5b0b60213524a4fd075f694c67b55452c4c3db671569`.

### Assistant React natif de recherche de formateur

- `/instructor-finder/wizard` est désormais une page Next/React native dans le
  shell public existant. Le parcours conserve quatre étapes compactes et
  accessibles : expertise, zone, confiance et récapitulatif ;
- les domaines sont rendus côté serveur depuis `learning.categories`. Les pays,
  provinces, villes et districts utilisent le référentiel Go partagé et se
  chargent à la demande sans rechargement. Lorsque le référentiel source est
  vide, le parcours reste utilisable en recherche mondiale et ne fabrique
  aucune région fictive ;
- les choix ne sont pas décoratifs : `category`, `country`, `province`, `city`,
  `district`, `verified`, `with_courses` et `sort` sont propagés à l’annuaire,
  conservés dans son formulaire puis appliqués dans la requête PostgreSQL Go.
  Les identifiants publics UUID et historiques sont tous deux acceptés sans
  conversion SQL non contrôlée ;
- la migration PostgreSQL 83 et `import-meetings` couvrent désormais la
  configuration tarifaire, le mode en ligne/présentiel, les groupes et les
  créneaux hebdomadaires. Les montants sont convertis en unités mineures, le
  libellé horaire original est conservé et seules les plages valides sont
  matérialisées en colonnes `time` ;
- les préférences rendez-vous, format, jour et plage horaire sont maintenant
  appliquées par des sous-requêtes paramétrées. La source MySQL contient pour
  l’instant zéro `meeting` et zéro `meeting_time` : le rapprochement strict
  conserve donc zéro ligne au lieu de fabriquer des disponibilités ;
- le contrôle navigateur a validé le parcours complet, l’absence de
  débordement à 390 px, la barre mobile et la navigation finale partageable.
  La preuve Windows/WSL/Next et les tests PostgreSQL réels sont consignés dans
  [`reports/instructor-finder-wizard-v3.json`](./reports/instructor-finder-wizard-v3.json),
  empreinte SHA-256
  `483992671433e6dfc90a9bf4536c7ef46e3c686c2289ebb0318ea8ec8c22e3ab`.

La migration 83 a été appliquée, annulée puis réappliquée sur `lms_v3_test`,
puis appliquée sur `lms_v3`. L’import idempotent, les deux contrôles de
rapprochement et les filtres réels avec fixtures temporaires sont consignés
dans [`reports/meeting-availability-v3.json`](./reports/meeting-availability-v3.json).
Son empreinte SHA-256 est
`de32d69f4740f15059a87266919e2c8429be585ff4df5ccbfb96c7fc37fe4bc5`.

### Réservations de rendez-vous natives

- la migration réversible `00084_learning_meeting_bookings.sql` matérialise
  les réservations historiques dans `learning.meeting_bookings`, avec UUID
  public, références vers le créneau, l’apprenant et la vente, montants en
  unités mineures, statut et index d’unicité des créneaux actifs ;
- `import-meeting-bookings` valide strictement les dates, montants, remises,
  participants, types de rendez-vous et références avant une transaction
  sérialisable. Les liens et mots de passe de séance sont chiffrés en AES-GCM
  avec l’UUID de réservation comme donnée authentifiée et ne sont jamais
  conservés en clair ;
- l’import est idempotent : un rejeu identique conserve le même texte chiffré,
  détecte les altérations, réconcilie les suppressions et journalise ses
  correspondances. La source actuelle contient zéro réservation ; la cible
  reste donc exactement à zéro sans fabriquer de données de démonstration ;
- `GET /api/v3/me/meeting-bookings/reservations` isole les réservations de
  l’apprenant et `GET /api/v3/me/meeting-bookings/requests` les demandes du
  formateur. Les permissions historiques, la session vérifiée, les blocages,
  les filtres et la pagination sont contrôlés côté Go ; les secrets d’accès
  ne figurent dans aucun DTO public ;
- les pages Next natives `/panel/meetings/reservation` et
  `/panel/meetings/requests` conservent le shell, le thème, Iconsax, le
  responsive et les modes clair/sombre. Elles filtrent et paginent via le BFF
  sans rechargement, tout en conservant les paramètres dans l’URL et le
  fonctionnement Retour/Avance ;
- la migration 84 a été appliquée, annulée puis réappliquée sur `lms_v3_test`,
  puis appliquée sur `lms_v3`. La preuve d’import et de chiffrement
  [`reports/meeting-bookings-v3.json`](./reports/meeting-bookings-v3.json)
  porte l’empreinte SHA-256
  `39b228706d1eb9ed0d42b3621aa5400b027fda32b36e4db302ef43a384dead20` ;
- la preuve fonctionnelle Windows/WSL/Next, incluant l’isolation apprenant,
  formateur et tiers, les filtres, la pagination et l’absence de fuite des
  accès privés, est conservée dans
  [`reports/meeting-booking-workspace-v3.json`](./reports/meeting-booking-workspace-v3.json),
  empreinte SHA-256
  `6975f5a63f6cfae6bd73b6216071336d863d812663351debdf4363a5648bba0c`.

### Configuration native des rendez-vous

- la migration réversible `00085_learning_meeting_settings.sql` consolide les
  réglages tarifaires et les disponibilités des formateurs. Elle garantit un
  seul profil de rendez-vous par formateur et interdit les créneaux exacts
  dupliqués sans modifier les réservations existantes ;
- `GET` et `PATCH /api/v3/me/meeting-settings`, ainsi que la création et la
  suppression de créneaux sous `/api/v3/me/meeting-settings/slots`, exigent une
  session vérifiée et la permission historique `panel_meetings_settings`. Les
  mutations ajoutent CSRF, clé UUID d’idempotence, transaction sérialisable,
  audit et événement outbox sans donnée privée ;
- les prix, remises, capacités de groupe, types de séance, jours et heures sont
  validés strictement. Deux disponibilités qui se chevauchent sont refusées,
  un tiers ne peut supprimer le créneau d’un autre formateur et un créneau déjà
  réservé ne peut être retiré ;
- la page Next native `/panel/meetings/settings` conserve le shell, Iconsax,
  les variables du thème, le clair/sombre et le responsive. Le formateur y
  modifie ses tarifs et ses disponibilités sans rechargement, avec confirmations
  explicites et reprise idempotente après une erreur réseau ;
- la migration 85 a été appliquée, annulée puis réappliquée sur `lms_v3_test`,
  puis appliquée sur `lms_v3`. Les tests PostgreSQL réels couvrent création,
  rejeu, conflit, chevauchement, isolation des propriétaires, réservation et
  suppression ;
- la preuve croisée Windows/WSL/Next est conservée dans
  [`reports/meeting-settings-workspace-v3.json`](./reports/meeting-settings-workspace-v3.json),
  empreinte SHA-256
  `0240ffc60d4b2b937184cc62f6ab0710e852973aa968f37ed15f70cc6fbc9022`.

### Cycle sécurisé des rendez-vous

- la migration réversible `00086_learning_meeting_booking_lifecycle.sql` ajoute
  les horodatages de configuration et de clôture ainsi que l’auteur de la
  clôture, sans recopier le lien ni le mot de passe de séance en clair ;
- cinq opérations Go distinctes séparent strictement la vue apprenant de la vue
  formateur : révélation de l’accès pour chaque participant, configuration par
  le propriétaire du calendrier et clôture par l’une des deux parties. Les
  permissions historiques, la propriété de la réservation, CSRF et
  l’idempotence sont contrôlés côté serveur ;
- seules les URL HTTPS sont acceptées, avec HTTP limité au développement local.
  Le lien et le mot de passe utilisent le même chiffrement AES-GCM authentifié
  que l’import historique. Ils ne figurent ni dans les listes, ni dans les
  audits, ni dans l’outbox ;
- l’accès n’est disponible que pour une séance en ligne ouverte. Une clôture le
  révoque immédiatement, mémorise son auteur et refuse toute nouvelle transition
  avec une autre clé ;
- les cartes Next des pages `/panel/meetings/requests` et
  `/panel/meetings/reservation` proposent maintenant les actions configurer,
  rejoindre et terminer dans des modales du thème, sans rechargement. Les
  fragments restent utilisables au clavier, en mobile et en clair/sombre ;
- la migration 86 a été appliquée, annulée puis réappliquée sur `lms_v3_test`,
  puis appliquée sur `lms_v3`. La preuve croisée Windows/WSL/Next vérifie les
  deux participants, le refus d’un tiers, les rejeux, CSRF, le chiffrement, la
  révocation et les traces sûres ;
- le rapport
  [`reports/meeting-booking-lifecycle-v3.json`](./reports/meeting-booking-lifecycle-v3.json)
  porte l’empreinte SHA-256
  `26414412ed0f3b67b0cf10b1add9cd8426286e2a2154d91fb7a7e8f602e2dc2e`.

### Gestion native des forfaits de rendez-vous

- la migration réversible `00087_learning_meeting_packages.sql` crée les
  forfaits multilingues, leurs ventes et leurs séances. Les montants utilisent
  des unités mineures entières et les accès des séances disposent dès
  l’origine de colonnes AES-GCM, sans champ de secret en clair ;
- les quatre opérations Go de lecture, création, modification et suppression
  appliquent la permission historique `panel_meetings_settings`, une session
  vérifiée, CSRF, une clé UUID d’idempotence et une propriété stricte du
  formateur. Une offre déjà vendue ne peut pas être supprimée ;
- `/panel/meetings/packages` et ses deux BFF Next utilisent le shell, les
  variables visuelles et Iconsax existants. La création, la modification et la
  suppression s’effectuent sans rechargement, avec le même rendu clair/sombre
  et responsive que la configuration des rendez-vous ;
- deux opérations Go supplémentaires exposent les ventes du formateur et les
  achats de l’apprenant avec les permissions historiques distinctes
  `panel_meetings_settings` et `panel_meetings_my_reservation`. Les filtres par
  recherche, état, offre et dates, le tri, les compteurs de séances et la
  pagination sont calculés côté serveur, sans exposer d’adresse électronique ni
  de numéro de téléphone ;
- `/panel/meetings/sold-packages` et
  `/panel/meetings/purchased-packages` sont désormais des pages Next natives.
  Elles conservent le thème et filtrent sans rechargement ; un compte tiers ne
  peut consulter ni une vente ni un achat qui ne lui appartient pas ;
- huit opérations Go couvrent désormais le détail du forfait, la planification,
  la configuration et la lecture de l’accès, puis la clôture côté formateur ou
  apprenant. Les mutations utilisent CSRF et idempotence ; le lien et le code
  sont stockés uniquement en AES-GCM et leur révélation produit une trace
  d’audit sans recopier le secret ;
- les pages Next natives
  `/panel/meetings/sold-packages/{id}/sessions` et
  `/panel/meetings/purchased-packages/{id}/sessions` réutilisent le même thème,
  les modales, Iconsax et les états responsive. La planification, la mise à jour
  de l’accès, la jonction et la clôture fonctionnent sans rechargement ;
- la source Laravel ne contient actuellement aucun forfait ni achat. La
  migration n’invente donc aucune ligne : elle ouvre un stockage natif sûr
  pour les nouvelles offres et conserve les tables de vente/séance nécessaires
  à la prochaine tranche ;
- la migration réversible `00088_commerce_meeting_packages.sql` relie les
  forfaits aux paniers, commandes et ventes du commerce. Le catalogue public
  `/meeting-packages` est rendu nativement par Next avec le shell et le thème
  existants ; recherche, prix, tri, pagination, navigation et achats restent
  fonctionnels sans rechargement. Un compte connecté ne voit pas les offres
  d’un utilisateur bloqué ;
- un forfait gratuit est activé par une transaction idempotente qui crée la
  vente et toutes les séances. Un forfait payant ne peut pas contourner le
  panier : le montant remisé est recalculé au checkout, les séances ne sont
  créées qu’après capture/approbation réelle et un remboursement révoque
  l’accès en annulant les séances non terminées ;
- le cycle `87 -> 88 -> 87 -> 88` a réussi sur `lms_v3_test`, puis la version
  88 a été appliquée à `lms_v3`. La preuve réelle vérifie session, CSRF,
  idempotence, conflit, isolation entre comptes, prix remisé, protection après
  vente, catalogue public, ajout/retrait du panier en temps réel, interdiction
  du contournement de paiement, audit/outbox, listes vendues/achetées,
  chiffrement réel, refus d’un tiers, révocation après clôture et rendu SSR des
  pages publiques et privées ;
- le rapport
  [`reports/meeting-packages-workspace-v3.json`](./reports/meeting-packages-workspace-v3.json)
  porte l’empreinte SHA-256
  `b16800e8179f33a34fb073058f770a52f68e0309e85fe3d2391054db90c3f9aa`.

### Réservation publique native d’un rendez-vous

- la migration réversible `00089_public_meeting_booking_commerce.sql`
  rattache une réservation individuelle au panier, à la commande et à la
  vente. Un créneau payant est retenu pendant 30 minutes ; seul un paiement
  réellement capturé ou approuvé rend la réservation durable ;
- `GET /api/v3/instructors/{username}/meetings` expose uniquement les
  disponibilités futures d’un formateur actif. Le prix, la remise, le type de
  rendez-vous et les limites de groupe sont recalculés côté Go, sans faire
  confiance au navigateur ;
- `POST /api/v3/instructors/{username}/meeting-bookings` exige une session
  vérifiée, le double jeton CSRF et une clé UUID d’idempotence. La réservation,
  la retenue du créneau, la ligne de panier, l’audit et l’événement outbox sont
  créés dans une seule transaction sérialisable ;
- les pages Next natives `/users/{username}/meetings` et
  `/users/{username}/meetings/overview` conservent le shell, les composants,
  les couleurs, Iconsax, le clair/sombre et le responsive du LMS existant. Le
  BFF transmet la session et le CSRF sans exposer de jeton applicatif au
  navigateur ;
- le panier affiche désormais les rendez-vous avec le formateur, la date,
  l’heure, le nombre de participants et le montant serveur. La quantité d’un
  rendez-vous reste fixée à un ;
- un paiement hors ligne rejeté ou un paiement en ligne annulé libère la
  retenue. Un remboursement annule les rendez-vous encore ouverts et conserve
  la trace financière, sans double écriture ;
- la preuve réelle crée un formateur et un apprenant temporaires, interroge
  l’API Windows, rend la page Next, réserve via le BFF, rejoue la même requête,
  vérifie PostgreSQL, puis nettoie toutes ses données. Les tests couvrent aussi
  paiement, approbation, vente, refus et remboursement ;
- le rapport
  [`reports/public-meeting-reservations-v3.json`](./reports/public-meeting-reservations-v3.json)
  porte l’empreinte SHA-256
  `8e9695498cd30a035dd0e7bdb12b469fd5ac11dc7266a6b98a995919f3bd0297`.

### Candidature native « Devenir formateur »

- la migration réversible `00090_identity_instructor_applications.sql` crée
  les candidatures, domaines d’expertise, documents privés et forfaits
  multilingues. La source Laravel ne contient actuellement ni candidature ni
  forfait actif : aucune donnée ou offre fictive n’est créée ;
- les cinq opérations Go permettent de lire l’espace, enregistrer un brouillon,
  ajouter ou retirer un justificatif et soumettre le dossier. Elles exigent une
  session vérifiée ; chaque mutation exige CSRF et une clé UUID d’idempotence,
  applique une propriété stricte du compte et verrouille un dossier soumis ;
- les PDF, JPG et PNG sont contrôlés par extension, signature réelle, taille,
  checksum et signature EICAR. Ils sont écrits sous permissions privées hors du
  répertoire Web ; aucun chemin de stockage ne traverse l’API, l’audit ou
  l’outbox ;
- les pages Next natives `/become-instructor` et
  `/become-instructor/packages` réutilisent le shell, Iconsax, les cartes, les
  couleurs, le clair/sombre et le responsive actuels. Le parcours en quatre
  étapes reste dans l’architecture visuelle existante et affiche honnêtement
  l’absence de forfait lorsque la source n’en fournit aucun ;
- le cycle `89 -> 90 -> 89 -> 90` a réussi sur `lms_v3_test`, puis la version
  90 a été appliquée à `lms_v3`. La preuve réelle couvre rendu SSR, BFF Next,
  API Go, PostgreSQL, document physique privé, CSRF, idempotence, conflit,
  identifiant invalide, isolation entre comptes, verrouillage, audit et outbox ;
- le rapport
  [`reports/instructor-application-v3.json`](./reports/instructor-application-v3.json)
  porte l’empreinte SHA-256
  `5024913cf5fbe754551815b14ed29095ae14405ee72ce7cc9bd906d7a8389239`.

### Page d’atterrissage composable native

- la migration réversible `00091_content_landings.sql` crée le domaine
  `content` pour les pages et landings multilingues, leurs composants ordonnés
  et leurs charges JSON contrôlées. Le cycle réel `90 -> 91 -> 90 -> 91` a
  réussi sur `lms_v3_test`, puis la version 91 a été appliquée à `lms_v3` ;
- `cmd/import-content` matérialise exactement la source active : **1 landing,
  1 traduction, 3 composants et 3 traductions de composants**, sans inventer
  les pages génériques actuellement absentes. Deux imports successifs donnent
  les mêmes comptes et retirent proprement toute ligne historique devenue
  obsolète ;
- `GET /api/v3/landings/{slug}` n’expose que les landings et composants actifs,
  applique la langue demandée avec repli français/anglais et conserve des UUID
  publics. Les statistiques `semi_real` sont résolues côté serveur depuis les
  domaines Go normalisés ; les profils formateurs ne contiennent ni e-mail ni
  téléphone ;
- la page Next native `/landings/{landingUrl}` rend les trois composants réels
  `two_columns_hero`, `statistics` et `instructors` dans le shell public, les
  couleurs, les espacements, le mode sombre et Iconsax existants. Les chemins
  de média et liens sont filtrés, les images défaillantes reçoivent un état de
  secours et aucune charge métier n’est injectée comme HTML exécutable ;
- le contrôle visuel du 30 octobre confirme le hero complet, ses médias, les
  quatre compteurs et le formateur dans la grille persistante gauche/centre/
  droite. L’accès direct répond `200`, un slug inconnu répond `404` côté API et
  côté Next, et les anciens assets restent servis sous leurs chemins `/store` ;
- le rapport
  [`reports/landing-page-v3.json`](./reports/landing-page-v3.json) porte
  l’empreinte SHA-256
  `b623a0035d36457587ebcb8bbc297d9232a7f472d22121f186ca81554f21a099`.

### Configuration publique et identité visuelle autoritatives

- la migration réversible `00092_configuration_theme.sql` crée le domaine
  `configuration` pour les réglages, traductions, palettes, polices, en-têtes,
  pieds de page et thèmes. Le cycle `91 -> 92 -> 91 -> 92` a réussi sur
  `lms_v3_test`, puis la version 92 a été appliquée à `lms_v3` ;
- `cmd/import-configuration` matérialise exactement **10 réglages, 10
  traductions, 2 ressources de thème, 2 structures d’en-tête/pied de page, 2
  traductions de structure et 1 thème**. Deux imports successifs préservent les
  mêmes comptes, le thème par défaut et la landing liée ;
- `GET /api/v3/configuration/public` projette seulement l’identité FAUCON TECH,
  les locales, les palettes clair/sombre, les polices, la navigation, le pied
  de page et les feature flags booléens. Les clés API, adresses privées,
  téléphones et réglages internes ne quittent jamais PostgreSQL ;
- le layout Next et le shell public consomment cette projection pour le logo,
  le favicon, le nom, la langue, le sens d’écriture, les variables CSS et le
  copyright. Le design existant reste donc piloté par les données historiques
  au lieu d’être réinventé dans le nouveau frontend ;
- le rapport
  [`reports/public-configuration-v3.json`](./reports/public-configuration-v3.json)
  porte l’empreinte SHA-256
  `de095916cc698ef6e2717ec8edad2d445beef85feb6d9602ad3372e5f8a28d0d`.

### Administration native de la configuration publique

- la migration réversible `00093_configuration_administration.sql` ajoute une
  révision optimiste unique au domaine `configuration`. Le cycle réel
  `92 -> 93 -> 92 -> 93` a réussi sur `lms_v3_test`, puis la version 93 a été
  appliquée à `lms_v3` ;
- `GET` et `PATCH /api/v3/admin/configuration/public` exigent une session
  vérifiée et les permissions historiques `admin_settings_general` et
  `admin_themes`. Toute écriture exige en plus CSRF, UUID d’idempotence et
  version courante ; un rejeu exact est sûr, tandis qu’un contenu différent ou
  une version périmée reçoit `409` ;
- l’écran Next natif `/panel/admin/configuration` administre identité, locales,
  devise, palettes clair/sombre, navigation, pied de page et feature flags déjà
  connus. Il réutilise le shell, Iconsax, les variables du thème et le
  responsive existants ; aucune donnée privée ni nouvelle identité visuelle
  n’est inventée ;
- les anciennes routes `/admin/settings`, `/admin/settings/general`,
  `/admin/settings/personalization` et `/admin/themes` redirigent vers cet
  écran. Chaque modification produit un audit et un événement outbox ne
  contenant aucun secret ;
- `prove-configuration-administration.ps1` vérifie réellement Next BFF → Go →
  PostgreSQL, l’accès anonyme refusé, la projection publique, l’idempotence,
  les conflits, l’audit, le rendu SSR, les redirections et la restauration de
  la configuration initiale. Le rapport
  [`reports/configuration-administration-v3.json`](./reports/configuration-administration-v3.json)
  porte l’empreinte SHA-256
  `d13ef7204ddace956952ba6eb4f6caff7e5c2cf9334aa4cc806dcfbb80109671`.

### Administration native des comptes utilisateurs

- la migration réversible `00094_identity_administration.sql` ajoute une
  version administrative optimiste aux comptes ainsi que les index de
  recherche et de tri nécessaires. Le cycle réel `93 -> 94 -> 93 -> 94` a
  réussi sur `lms_v3_test`, puis la version 94 a été appliquée à `lms_v3` ;
- `GET /api/v3/admin/accounts` et son détail exposent seulement les données
  nécessaires à l’administration : identité, rôles, préférences non sensibles,
  état d’accès et nombre agrégé de sessions. Aucun mot de passe, jeton, hash ou
  document privé n’est sérialisé ;
- `PATCH /api/v3/admin/accounts/{identifier}` exige session vérifiée,
  `admin_users_edit`, CSRF, UUID d’idempotence et version courante. Le service
  interdit le retrait d’une vérification confirmée, l’auto-verrouillage et le
  blocage du dernier administrateur actif. Couper un accès incrémente la
  version d’authentification ;
- la révocation des sessions est atomique, auditée et rejouable : le même UUID
  renvoie exactement la réponse initiale, y compris le compteur, tandis qu’un
  contenu différent reçoit `409`. Les événements outbox ne contiennent que
  l’identifiant public du compte ;
- `PATCH /api/v3/admin/accounts/{identifier}/suspension` programme une
  suspension temporaire ou sans date de fin, ou la lève. La mutation est
  versionnée, idempotente et auditée ; elle révoque les sessions existantes,
  empêche l’auto-suspension et protège le dernier administrateur actif. Les
  catalogues, annuaires, forums, événements et achats appliquent désormais la
  même période effective : une suspension future ne masque rien avant son
  début et une suspension échue ne continue pas à bloquer le compte ;
- l’écran Next natif `/panel/admin/accounts` fournit recherche, filtres,
  pagination, détail, édition de l’identité, préférences, groupe et contrôles
  dans le shell, les couleurs, Iconsax, le mode sombre et le responsive
  existants. Changer l’e-mail, le mobile ou l’identifiant invalide les sessions
  et un changement de contact retire la vérification jusqu’à une nouvelle
  preuve. Le même écran affiche et modifie la période de suspension sans
  quitter le design existant. Les anciennes listes utilisateurs,
  apprenants, formateurs, organisations, administrateurs et accès bloqués
  redirigent vers cet écran ; l’ancienne route `admin/users/{id}/edit` résout
  également l’identifiant historique avant de sélectionner le compte natif ;
- `prove-account-administration.ps1` traverse réellement Next BFF → Go →
  PostgreSQL et contrôle **33/33 invariants** : accès anonyme, filtres, SSR,
  modification privée de l’identité, groupes actifs, résolution historique,
  conflits de version et d’idempotence, invalidation de session,
  suspension temporaire, levée de suspension, auto-verrouillage, audit, outbox
  et redirections. Le rapport
  [`reports/account-administration-v3.json`](./reports/account-administration-v3.json)
  porte l’empreinte SHA-256
  `f0c192308be769af002d579ede3b81002945fd7eca8f57b43fe9b88bc882ac74`.

### Administration native des rôles et permissions

- la migration réversible `00095_role_administration.sql` ajoute les versions
  optimistes, marque les quatre rôles système et fournit des identifiants
  techniques négatifs pour les nouveaux rôles, traductions et attributions.
  Le cycle réel `94 -> 95 -> 94 -> 95` a réussi sur `lms_v3_test`, puis la
  version 95 a été appliquée à `lms_v3` ;
- les six opérations Go listent les rôles, chargent le catalogue hiérarchique
  des **683 permissions**, créent et modifient des rôles puis suppriment
  uniquement un rôle personnalisé qui n’est attribué à aucun compte. Chaque
  action exige la permission Laravel historique précise ;
- les quatre rôles système importés sont immuables et impossibles à supprimer
  pendant la sortie contrôlée de Laravel ; les rôles natifs utilisent des
  identifiants techniques négatifs et n’altèrent donc pas la preuve de parité
  historique. Les écritures appliquent CSRF, UUID d’idempotence,
  version courante, transaction sérialisable, audit et outbox sans libellé ni
  donnée personnelle ;
- l’écran Next `/panel/admin/roles` réunit liste, recherche, création, édition,
  sélection groupée des permissions et suppression dans le shell, les couleurs,
  Iconsax, le mode sombre et le responsive existants. Les quatre anciennes
  routes GET de gestion des rôles redirigent vers cet espace ;
- `prove-role-administration.ps1` vérifie réellement Next BFF → Go →
  PostgreSQL, le catalogue, le SSR, les versions, les rejeux exacts, le conflit
  d’idempotence, le rôle racine protégé, le rôle attribué non supprimable,
  l’audit et les redirections. Le rapport
  [`reports/role-administration-v3.json`](./reports/role-administration-v3.json)
  porte l’empreinte SHA-256
  `ed1463580660e1883cd1a200f3dbd138e1e84d7c39c383e727e5a2470b1084a4`.

### Attribution native des rôles aux comptes

- l’administration des comptes expose désormais les identifiants de rôles et
  le rôle principal, puis charge un catalogue d’attribution localisé avec
  `GET /api/v3/admin/account-role-options`. Les rôles système comme les rôles
  personnalisés sont filtrables et attribuables depuis le même écran Next ;
- `PATCH /api/v3/admin/accounts/{identifier}` accepte facultativement un à
  trente-deux rôles et un rôle principal inclus dans la sélection. La mutation
  reste rétrocompatible avec les appels qui ne modifient que l’état du compte,
  et conserve version optimiste, CSRF, idempotence exacte, audit et outbox ;
- un changement d’ensemble de rôles incrémente immédiatement
  `identity.account_credentials.auth_version`, rendant les sessions émises
  avec les anciennes permissions inutilisables. La transaction sérialisable
  refuse un rôle inconnu, l’auto-retrait de `admin_users_edit` et le retrait du
  rôle système `admin` au dernier administrateur actif ;
- l’interface `/panel/admin/accounts` permet la sélection multiple et le choix
  explicite du rôle principal, sans changer le shell, les couleurs, Iconsax,
  le responsive ni le mode sombre existants. La sauvegarde des rôles est une
  action explicite afin d’éviter une modification accidentelle à chaque clic ;
- le contrat compte désormais **388 opérations** autorisées, dont **324
  protégées**, sans permission absente. Le rapport d’administration des comptes
  [`reports/account-administration-v3.json`](./reports/account-administration-v3.json)
  porte l’empreinte SHA-256
  `f0c192308be769af002d579ede3b81002945fd7eca8f57b43fe9b88bc882ac74`.

### Administration native des groupes d’utilisateurs

- la migration réversible `00096_account_groups.sql` introduit les groupes,
  l’appartenance exclusive d’un compte, les commissions par source et les
  quotas de publication. Le cycle réel `95 -> 96 -> 95 -> 96` a réussi sur
  `lms_v3_test` puis sur `lms_v3`. L’extraction MySQL contient **0 groupe, 0
  appartenance, 0 package de groupe et 0 commission utilisateur** : aucune
  donnée métier artificielle n’a donc été créée ;
- sept opérations Go couvrent liste, détail, options de membres, création,
  modification, quotas et suppression. Elles appliquent les cinq permissions
  Laravel historiques, CSRF, identifiants d’idempotence, versions optimistes,
  transactions sérialisables, audit et outbox sans information personnelle ;
- la règle héritée « un compte dans un seul groupe » est garantie par la base.
  Les commissions acceptent les sept sources historiques, avec montant fixe ou
  pourcentage, tandis que les limites vides restent réellement illimitées ;
- l’écran Next `/panel/admin/account-groups` permet recherche, filtres,
  création, sélection des membres, remises, commissions, quotas et suppression
  dans le shell, Iconsax, le responsive et le mode sombre actuels. Les anciennes
  routes `/admin/users/groups*` redirigent vers cet écran ;
- `prove-account-group-administration.ps1` traverse réellement Next BFF → Go →
  PostgreSQL et contrôle les droits, le SSR, les filtres, les membres, les
  versions, les quatre mutations rejouables, le conflit obsolète, l’audit,
  l’outbox et les redirections. Le rapport
  [`reports/account-group-administration-v3.json`](./reports/account-group-administration-v3.json)
  porte l’empreinte SHA-256
  `d5e9c8a1eb2e63404157bf6453ab6ef088bcaa3673eb49ec453b348602d50603`.

### Historique natif des connexions et révocation administrative

- la migration réversible `00097_login_session_history.sql` archive exactement
  les **19 historiques de connexion Laravel** dans `archive`, liés aux comptes
  transformés. Les identifiants de session et adresses IP sources ne sont jamais
  conservés en clair : seules des empreintes SHA-256 de 32 octets subsistent ;
- les sessions Go expirées ou révoquées ne sont plus supprimées à la connexion
  suivante. Elles alimentent désormais un historique de sécurité durable, avec
  états actif, révoqué et expiré, tandis que les anciennes lignes Laravel sont
  clairement marquées comme archives immuables ;
- trois opérations Go listent et filtrent les sessions, exportent la sélection
  en CSV UTF-8 et révoquent une session native précise. Les trois permissions
  Laravel historiques sont conservées ; la mutation applique CSRF, UUID
  d’idempotence, transaction sérialisable, audit et outbox sans secret ;
- l’administrateur ne peut pas révoquer sa propre session depuis cet écran et
  doit utiliser son espace de sécurité personnel. Toute ancienne action GET de
  suppression ou de révocation redirige vers la page sans déclencher de
  mutation ; le journal de sécurité n’est plus effaçable depuis l’interface ;
- `/panel/admin/login-sessions` fournit recherche, source, état, période,
  pagination, export et révocation instantanée dans le shell, Iconsax, le mode
  sombre et le responsive actuels. `prove-login-session-administration.ps1`
  valide **15/15 invariants** à travers Next BFF → Go → PostgreSQL. Le rapport
  [`reports/login-session-administration-v3.json`](./reports/login-session-administration-v3.json)
  porte l’empreinte SHA-256
  `bdf177878dd6ab8df83a57be1b7cb29ddd5f8c2ccd614eedd1b1fb898ba67a35`.

### Demandes natives de suppression de compte

- la migration réversible `00098_account_deletion_requests.sql` crée un cycle
  de décision versionné dans `identity.account_deletion_requests`. La table
  MySQL `delete_account_requests` contient **0 ligne** dans l’extraction active ;
  une assertion de migration empêche qu’un futur rafraîchissement non vide soit
  silencieusement ignoré. Le cycle 97 → 98 → 97 → 98 a été validé avant le
  passage ultérieur des deux bases aux versions 99 puis 100 ;
- l’utilisateur peut consulter, soumettre, annuler puis soumettre à nouveau sa
  demande depuis `/panel/security/account-deletion`. L’administration filtre la
  file dans `/panel/admin/account-deletion-requests`, puis approuve ou rejette
  avec motif, version optimiste, CSRF et UUID d’idempotence ;
- l’approbation est volontairement une désactivation contrôlée : toutes les
  sessions sont révoquées, `auth_version` est incrémentée, l’accès au contenu
  est retiré et le compte reçoit `deleted_at`. Les factures, paiements,
  contrats et journaux légalement requis ne sont jamais détruits par cette
  opération. L’auto-approbation et la suppression du dernier administrateur
  actif sont refusées ;
- les anciennes actions GET `/admin/users/delete-account-requests*` redirigent
  seulement vers la nouvelle file et ne mutent rien. Le script
  `prove-account-deletion.ps1` valide **17/17 invariants** à travers Next BFF →
  Go → PostgreSQL, y compris rejeu exact, conflit de version, révocation de
  session, audit et outbox sans donnée personnelle. Le rapport
  [`reports/account-deletion-v3.json`](./reports/account-deletion-v3.json)
  porte l’empreinte SHA-256
  `18fb8f898ff6d6ce7cc34351fa3988a646d04de0b1349c4fe32174bbb9fbb855` ;
- la matrice courante compte **421 opérations**, **357 protégées**, **222 protégées par
  CSRF**, **122 administratives**, **358 gardes de ressources** et **103
  permissions requises**, sans permission absente. Son rapport porte
  l’empreinte SHA-256
  `29b9c8886fd595a5f3bb639379dfb0d533d84232b247cb45fcb72fce7ca916a5`.

### Restrictions réseau natives et voie de récupération

- la migration réversible `00099_ip_restrictions.sql` crée
  `identity.ip_restrictions` avec adresses exactes PostgreSQL `inet`, réseaux
  `cidr`, codes pays ISO, activation, version optimiste et créateur. La source
  Laravel `ip_restrictions` contient **0 ligne** ; une assertion refuse tout
  rafraîchissement futur non vide non examiné. Le cycle réel
  **98 → 99 → 98 → 99** a réussi sur `lms_v3_test`, puis la version 99 a été
  appliquée à `lms_v3`, avant le passage ultérieur à la version 100 ;
- le résolveur Go ignore entièrement `X-Forwarded-For` et l’en-tête pays lorsque
  le pair immédiat n’appartient pas à `LMS_TRUSTED_PROXY_CIDRS`. Il parcourt la
  chaîne depuis le proxy le plus proche, accepte IPv4/IPv6, normalise les CIDR
  et convertit encore les anciens masques IPv4 `*`. Les règles sont combinées
  par **OU** : toute correspondance bloque, ce qui corrige le défaut Laravel où
  la dernière règle pouvait annuler une précédente ;
- le middleware Go protège l’API directe et `proxy.ts` protège les pages et BFF
  Next avant rendu. En production, l’échec du contrôle est fermé par défaut ;
  en développement il est configurable. `/panel/admin/ip-restrictions` et son
  BFF constituent la seule voie de récupération réseau : ils échappent au
  filtre mais exigent toujours session vérifiée, CSRF et les quatre permissions
  Laravel historiques ;
- l’interface Next conserve le shell, Iconsax, les variables de thème, le mode
  sombre et le responsive existants. Elle crée, filtre, modifie, désactive et
  supprime sans rechargement, signale l’absence d’un fournisseur pays fiable et
  recharge immédiatement le moteur Go après chaque mutation ;
- `prove-ip-restrictions.ps1` valide **14/14 invariants** à travers Next Proxy →
  BFF → Go → PostgreSQL : refus anonyme, rejeu idempotent, doublon, conflit de
  version, blocage API/page, récupération administrative, désactivation
  immédiate, journal et outbox sans copie d’adresse. Le rapport
  [`reports/ip-restrictions-v3.json`](./reports/ip-restrictions-v3.json) porte
  l’empreinte SHA-256
  `fe9fe1fb05fb3230677d0d1f4818f1e17244ddd5062a5cfe072becbffe12c0fa`.

### Provisionnement natif des comptes administratifs

- `POST /api/v3/admin/accounts` remplace la création Laravel par une transaction
  sérialisable unique : compte, identifiants bcrypt, rôles, rôle principal,
  profil, préférences et groupe facultatif sont tous validés puis écrits ou
  tous annulés. Aucun nouveau schéma n’était nécessaire, les tables d’identité
  et de groupes natives couvrant déjà exactement ce cycle ;
- la mutation exige la permission historique `admin_users_create`, une session
  vérifiée, CSRF et une clé UUID d’idempotence. Un HMAC du secret participe à la
  détection d’un rejeu divergent, tandis que ni le mot de passe, ni son
  empreinte, ni les coordonnées ne sont copiés dans l’audit ou l’outbox ;
- l’e-mail, le mobile normalisé et l’identifiant public restent uniques. Les
  rôles doivent exister, le rôle principal doit être sélectionné et un groupe
  facultatif doit être actif. Le compte provisionné peut immédiatement
  s’authentifier avec le mot de passe bcrypt fourni par l’administrateur ;
- `/panel/admin/accounts?mode=create` ajoute le formulaire au même shell,
  Iconsax, thème sombre et responsive que l’administration existante. La
  soumission se fait sans rechargement, sélectionne le nouveau compte et ne
  réaffiche jamais son mot de passe. `/admin/users/create` redirige désormais
  vers cette interface Next ;
- `GET /api/v3/admin/accounts/export` produit un CSV UTF-8 privé limité à
  100 000 comptes, soumis à `admin_users_export_excel` et aux mêmes filtres que
  la liste. Les cellules pouvant déclencher une formule sont neutralisées,
  aucun secret n’est exporté et les quatre anciennes URLs Excel redirigent vers
  cet export natif ;
- `prove-account-provisioning.ps1` valide **14/14 invariants** à travers Next
  BFF → Go → PostgreSQL : autorisations, options, rendu Next, création, rejeu,
  conflits, groupe, authentification réelle, export CSV sûr, redirections,
  atomicité et journaux sûrs. Le
  rapport [`reports/account-provisioning-v3.json`](./reports/account-provisioning-v3.json)
  porte l’empreinte SHA-256
  `992289062b9c7f5a07de7fe5fe3c885905c759519a35c75b2b2402c84e0d5e6a`.

### Modération native des candidatures formateur

- la migration réversible `00100_instructor_application_administration.sql`
  ajoute uniquement une version optimiste et l’index de la file de modération
  à l’agrégat existant `identity.instructor_applications`. Elle est appliquée à
  `lms_v3` et `lms_v3_test` en version **100**, avant leur passage contrôlé à
  la version 101 ; le cycle réel **99 → 100 → 99 → 100** a été contrôlé sur la
  base de test. Aucun dossier
  parallèle ni duplication de pièce privée n’a été créé ;
- six opérations Go couvrent la liste filtrée, le détail, la consultation
  protégée d’un PDF ou d’une image et les décisions accepter, demander des
  corrections ou refuser. Elles conservent les permissions historiques
  `admin_become_instructors_list`, `admin_become_instructors_reject` et
  `admin_users_edit`, plus session vérifiée, CSRF, UUID d’idempotence et version
  courante ;
- une acceptation attribue réellement `teacher` ou `organization` comme rôle
  principal, incrémente `auth_version` et révoque les sessions actives afin que
  les nouvelles permissions ne dépendent jamais d’un état navigateur périmé.
  Chaque décision crée une notification privée, un audit et un événement
  outbox ; ni description, ni motif de revue, ni chemin de stockage n’entrent
  dans les journaux techniques ;
- les pièces restent sous `apps/backend/var/private/instructor-applications`.
  Leur chemin et leur disque ne sont jamais sérialisés ; un contrôleur Go
  autorisé résout le fichier, impose `no-store`, `nosniff` et un bac à sable CSP,
  puis le transmet par le BFF Next ;
- `/panel/admin/instructor-applications` fournit recherche, état, rôle,
  pagination, domaines, documents et décisions sans rechargement dans le shell,
  Iconsax, le thème sombre et le responsive existants. Les anciennes listes et
  actions GET Laravel redirigent vers cette file sans reproduire de mutation
  destructive par URL ;
- `prove-instructor-application-administration.ps1` valide **16/16 invariants**
  à travers Next BFF → Go → PostgreSQL : refus anonyme, permission, filtres,
  rendu SSR, document privé, correction, rejeu exact, conflit d’idempotence,
  resoumission, acceptation, rôle, révocation, notifications et gouvernance.
  Le rapport
  [`reports/instructor-application-administration-v3.json`](./reports/instructor-application-administration-v3.json)
  porte l’empreinte SHA-256
  `ca298d288e38c7602e6a2fff284fe8708260aef1c73f62e33c56ca7cd9974400`.
  La preuve utilisateur complémentaire reste verte avec **22/22 invariants** et
  l’empreinte
  `5024913cf5fbe754551815b14ed29095ae14405ee72ce7cc9bd906d7a8389239`.

### Administration native des badges et seuils

- la migration réversible `00101_badge_administration.sql` crée les définitions
  traduisibles, dix types de progression historiques et les attributions liées
  aux comptes. Elle a porté les deux bases à la version **101**, avant leur
  passage contrôlé à la version 102.
  Le cycle réel **100 → 101 → 100 → 101** a réussi sur la base de test.
  La source MySQL contient **0 badge et 0 traduction** : aucune donnée fictive
  n’a été injectée pendant la sortie de Laravel ;
- huit opérations Go couvrent liste filtrée, détail, création, modification,
  suppression, lecture des attributions d’un compte, attribution et retrait.
  Elles conservent `admin_users_badges`,
  `admin_users_badges_edit` et `admin_users_badges_delete`, avec session
  vérifiée, CSRF, UUID d’idempotence, transaction sérialisable, version
  optimiste, audit et outbox sans titre, description ni chemin d’image ;
- les seuils sont explicites (`condition_from`, `condition_to`), le type devient
  immuable après création et un couple type/seuil ne peut pas être dupliqué. Un
  badge déjà attribué est protégé par clé étrangère et ne peut plus être effacé,
  afin de préserver les preuves et portfolios futurs ;
- `/panel/admin/badges` fournit recherche, filtre par type, aperçu, création,
  modification et suppression sans rechargement dans le shell, Iconsax, le
  thème sombre et le responsive existants. Les anciennes routes
  `/admin/users/badges*` redirigent vers cette interface sans reproduire les
  mutations GET dangereuses ;
- la fiche d’un compte dans `/panel/admin/accounts` charge aussi ses badges et
  les définitions encore disponibles. L’administrateur peut attribuer ou
  retirer une preuve sans rechargement ; l’attribution est unique par compte,
  notifie le destinataire, exige `admin_users_edit` et journalise les deux
  mutations sans recopier le titre, la description ou l’image dans l’outbox ;
- `prove-badge-administration.ps1` valide **23/23 invariants** à travers Next
  BFF → Go → PostgreSQL : permissions, SSR, filtres, création, rejeux exacts,
  conflit divergent, version obsolète, options par compte, attribution,
  doublon refusé, notification, retrait, protection avant retrait, suppression,
  audit, outbox, redirection et santé des deux runtimes. Le rapport
  [`reports/badge-administration-v3.json`](./reports/badge-administration-v3.json)
  porte l’empreinte SHA-256
  `ab98a76b29bec7aa6379b1286ce0078278c1a93c2ca883078ea65b38dfa3e9f2`.

### Administration native des badges produits

- la migration réversible `00102_product_badge_administration.sql` crée dans
  `commerce` les badges visuels traduisibles et leurs associations aux cours,
  packs, produits, articles, cours à venir et événements. Les sources MySQL
  `product_badges`, `product_badge_translations` et
  `product_badge_contents` contiennent **0 ligne** : aucune donnée métier
  artificielle n’a été créée. Le cycle réel **101 → 102 → 101 → 102** a réussi
  sur la base de test avant le passage contrôlé des deux bases à la version
  **103** ;
- huit opérations Go couvrent liste filtrée, détail, options de contenus,
  création, modification, suppression, association et retrait. Les quatre
  permissions Laravel `admin_product_badges_*` sont conservées avec session
  vérifiée, CSRF, UUID d’idempotence, version optimiste, audit et outbox. Les
  événements techniques n’exposent ni titre, ni icône, ni couleur ;
- le dépôt valide réellement l’existence de chaque cible dans sa table native
  avant l’association. Le détail résout tous les titres dans une seule requête
  SQL, sans N+1, selon la locale demandée puis les replis français et anglais ;
- `/panel/admin/product-badges` fournit recherche, état, aperçu, couleurs,
  icônes Iconsax, période, création et gestion AJAX des associations dans le
  shell, le thème sombre et le responsive actuels. Les anciennes routes
  `/admin/product-badges*` redirigent vers cette interface et les anciennes
  actions GET destructives ne déclenchent plus aucune mutation ;
- `prove-product-badge-administration.ps1` valide **19/19 invariants** à travers
  Next BFF → Go → PostgreSQL : permissions, rendu SSR, filtres, création,
  rejeux, conflit d’idempotence, options, association, doublon, résolution du
  détail, version obsolète, retraits, suppressions, gouvernance et redirections.
  Le rapport
  [`reports/product-badge-administration-v3.json`](./reports/product-badge-administration-v3.json)
  porte l’empreinte SHA-256
  `411f4cd331fc4b246fd4bcb7bdc82121df2551c64276595bc3c7d10bdce1b615`.

### Administration native du référentiel géographique

- la migration réversible `00103_region_administration.sql` étend la table
  native `platform.regions` avec version optimiste, créateur, date de mise à
  jour et index de recherche. Les sources déjà importées contiennent **0
  région** : aucune géographie fictive n’a été ajoutée. Le cycle réel **102 →
  103 → 102 → 103** a réussi sur la base de test avant le passage ultérieur de
  `lms_v3` et `lms_v3_test` à la version **104** ;
- huit opérations Go remplacent les six routes d’administration Laravel :
  listes séparées des pays, provinces, villes et districts, détail, création,
  modification et suppression. Les sept permissions `admin_regions_*` sont
  conservées avec session vérifiée, CSRF, UUID d’idempotence et politiques
  serveur explicites ;
- la hiérarchie est contrôlée transactionnellement. Une province exige un pays,
  une ville exige une province du même pays et un district exige une ville de
  la même chaîne. Les clés étrangères empêchent la suppression d’un parent
  encore utilisé, tandis que les mises à jour exigent la version courante ;
- `/panel/admin/regions` fournit onglets, recherche, pagination, coordonnées,
  sélecteurs parents en cascade, création, modification et suppression sans
  rechargement dans le shell, Iconsax, le thème sombre et le responsive
  actuels. Les anciennes URL `/admin/regions*` redirigent sans reproduire les
  mutations GET destructives ;
- `prove-region-administration.ps1` valide **17/17 invariants** à travers Next
  BFF → Go → PostgreSQL : permissions, SSR, hiérarchie complète, incohérence,
  filtres, détail, rejeux, versions obsolètes, dépendances, catalogue public,
  audit/outbox sûrs, redirections et santé. Le rapport
  [`reports/region-administration-v3.json`](./reports/region-administration-v3.json)
  porte l’empreinte SHA-256
  `8eea1b4ccc5d836a7eeb1f5dc77d79352497d8d9a32181ca2f63a1f920f3971f`.

### Administration native des catégories pédagogiques

- la migration réversible `00104_category_administration.sql` rend les tables
  natives `learning.categories` et `learning.category_translations`
  administrables avec identifiants historiques négatifs réservés, version
  optimiste, créateur et index hiérarchique. Le cycle réel **103 → 104 → 103 →
  104** a réussi sur `lms_v3_test`, puis les deux bases ont été portées à
  **106** par les tranches suivantes ;
- la catégorie importée `Digital Skills` conserve exactement son UUID, son
  `legacy_id` 1, son slug, sa traduction anglaise, son ordre et ses **2 cours**.
  Les nouvelles écritures n’entrent donc jamais en collision avec les clés
  MySQL positives et aucune catégorie métier artificielle n’est conservée ;
- six opérations Go couvrent liste filtrée, parents admissibles, détail,
  création, modification et suppression. Les quatre permissions historiques
  `admin_categories_*` sont appliquées avec session vérifiée, CSRF,
  idempotence et version optimiste. Deux niveaux sont admis ; un troisième
  niveau, un cycle ou la suppression d’une catégorie liée à un cours, bundle,
  cours à venir, événement ou candidature formateur sont refusés ;
- `/panel/admin/categories` conserve le shell, les cartes, Iconsax, les
  couleurs, le mode sombre et le responsive existants. Recherche, état,
  pagination, parent, traduction, ordre, médias et SEO sont modifiés sans
  rechargement. Les quatre anciennes URL `/admin/categories*` redirigent sans
  reproduire l’ancienne suppression GET ;
- `prove-category-administration.ps1` valide **18/18 invariants** via Next BFF
  → Go → PostgreSQL, dont rejeux exacts, slug unique, hiérarchie, concurrence,
  dépendances, conservation des données importées, audit/outbox sans texte ni
  média et nettoyage. Le rapport
  [`reports/category-administration-v3.json`](./reports/category-administration-v3.json)
  porte l’empreinte SHA-256
  `6136b0f7b8691ce4f50796471fb8ff9f26664296ab06dac187ce813541321c90`.

### Administration native des filtres pédagogiques

- la migration réversible `00105_course_filter_administration.sql` introduit
  les filtres, traductions, options ordonnées et relations typées vers cours,
  bundles, cours à venir et événements. Les huit tables MySQL historiques
  contiennent toutes **0 ligne** : aucune donnée, option ou association fictive
  n’a été créée. Le cycle réel **104 → 105 → 104 → 105** a réussi sur
  `lms_v3_test`, puis les deux bases ont été portées à **106** par la tranche
  suivante ;
- six opérations Go couvrent liste filtrée, catégories disponibles, détail,
  création, modification et suppression avec les permissions historiques
  `admin_filters_*`, session vérifiée, CSRF, idempotence et version optimiste.
  Le réordonnancement est transactionnel ; une option ou un filtre utilisé et
  la catégorie qui le porte restent impossibles à supprimer ;
- `/panel/admin/course-filters` réutilise le shell, les cartes, Iconsax, le
  clair/sombre et le responsive actuels. Recherche, filtre de catégorie,
  création, réordonnancement et suppression fonctionnent sans rechargement.
  Les cinq anciennes URL `/admin/filters*` redirigent vers cet écran sans
  reproduire les mutations GET historiques ;
- `prove-course-filter-administration.ps1` valide **15/15 invariants** via Next
  BFF → Go → PostgreSQL : pagination, rendu SSR, rejeu exact, conflit,
  catégorie invalide, détail, options, concurrence, dépendances, audit/outbox
  minimal, redirections et nettoyage. Le rapport
  [`reports/course-filter-administration-v3.json`](./reports/course-filter-administration-v3.json)
  porte l’empreinte SHA-256
  `16be9ed7cae6ac8429015198cf79c54bd68ff10d0ee8c9a846f32b743caf1e67`.

### Administration native des tags de contenu

- la migration réversible `00106_tag_administration.sql` remplace la table
  Laravel dénormalisée par `content.tags` et cinq relations typées vers cours,
  bundles, cours à venir, événements et emplois. Le catalogue MySQL certifie
  exactement **0 tag source** : aucune donnée métier fictive n’a été créée. Le
  cycle réel **105 → 106 → 105 → 106** a réussi sur `lms_v3_test`, puis
  `lms_v3` a été porté à **106** ;
- cinq opérations Go couvrent liste paginée, recherche, détail, création,
  modification et suppression avec les quatre permissions historiques
  `admin_tags_*`, session vérifiée, CSRF, UUID d’idempotence et version
  optimiste. Les cinq relations sont comptées à chaque lecture et empêchent la
  suppression d’un tag encore utilisé ;
- `/panel/admin/tags` conserve le shell, les cartes, Iconsax, les modes
  clair/sombre et le responsive existants. Recherche, pagination et mutations
  fonctionnent sans rechargement. Les quatre anciennes URL `/admin/tags*`
  redirigent vers ce nouvel écran sans reproduire la suppression GET ;
- `prove-tag-administration.ps1` valide **15/15 invariants** via Next BFF → Go
  → PostgreSQL : source vide certifiée, permissions, SSR, pagination, rejeux,
  conflit d’idempotence, recherche, version obsolète, usage protégé,
  audit/outbox sans titre, redirections, santé et nettoyage. Le rapport
  [`reports/tag-administration-v3.json`](./reports/tag-administration-v3.json)
  porte l’empreinte SHA-256
  `deee144216a0340f0d4682f1f9fcea448638810ef54a06089f1e8972615fc1ec`.

### Administration native des catégories tendances

- la migration réversible `00107_trending_category_administration.sql` remplace
  la table Laravel `trend_categories` par `content.trending_categories`, dont
  chaque ligne référence une catégorie pédagogique existante. Le catalogue
  MySQL certifie exactement **0 tendance source** : aucune donnée métier
  fictive n’a été créée. `lms_v3` et `lms_v3_test` sont tous deux à **107** ;
- six opérations Go couvrent liste paginée, recherche, options de catégories,
  détail, création, modification et suppression avec les quatre permissions
  historiques `admin_trending_categories`, `admin_create_trending_categories`,
  `admin_edit_trending_categories` et `admin_delete_trending_categories`,
  session vérifiée, CSRF, UUID d’idempotence et version optimiste. Une
  catégorie encore mise en avant reste impossible à supprimer : la suppression
  renvoie `category_in_use` ;
- `/panel/admin/trending-categories` conserve le shell, les cartes, Iconsax,
  les modes clair/sombre et le responsive existants. Les quatre anciennes URL
  `/admin/categories/trends*` redirigent en 308 vers cet écran sans reproduire
  la création ni la suppression GET historiques ;
- `prove-trending-category-administration.ps1` valide **16/16 invariants** via
  Next BFF → Go → PostgreSQL : source vide certifiée, migration appliquée,
  rejet anonyme, pagination, rendu SSR, création et rejeu exact, conflit
  d’idempotence, catégorie invalide, recherche/détail/options, modification
  versionnée et rejouable, version obsolète, dépendance protégée, suppression
  et rejeu exacts, audit et outbox sans donnée sensible, redirections, santé
  des deux services et nettoyage. Le rapport
  [`reports/trending-category-administration-v3.json`](./reports/trending-category-administration-v3.json)
  porte l’empreinte SHA-256
  `82bc30e2d3df91a129e8716f7d083a4e904fae9ab6b5e08140be4267c13519e8`. La
  preuve a réussi **trois fois** de suite. Après la dernière exécution,
  `content.trending_categories`, les comptes, rôles et catégories de test,
  les audits et les événements d’outbox de la tranche sont tous à zéro, et
  la base reste en version **107** ;
- le nettoyage vit dans un bloc `finally`. Une exécution interrompue avant
  sa fin laisse donc derrière elle son compte QA, son rôle, ses audits et
  ses clés d’idempotence ; ils doivent alors être supprimés à la main, en
  ciblant le seul `actor_public_id` concerné pour ne pas toucher aux clés
  d’idempotence des autres tranches ;
- cette preuve n’avait jamais été exécutée. Trois défauts d’analyse
  d’arguments PowerShell l’en empêchaient : un nom de commande, un opérateur
  de comparaison et trois littéraux étaient collés à leur valeur, ce que
  PowerShell concatène en un seul argument. Ils sont corrigés et les
  invariants contrôlés sont inchangés.

### Exigence de runtime des preuves

Les scripts `prove-*.ps1` requièrent **PowerShell 7**. **44** des **106**
appellent `[Security.Cryptography.SHA256]::HashData`, absent du .NET
Framework de Windows PowerShell 5.1, où ils échouent avant toute
vérification. Sur ce poste, PowerShell 7.7.0 est installé en paquet
utilisateur :

```powershell
& "$env:LOCALAPPDATA\Microsoft\WindowsApps\pwsh.exe" -NoProfile -File .\scripts\platform\prove-trending-category-administration.ps1
```

### Administration native des catégories boutique

Première tranche du programme `admin/store` décrit dans
[`INVENTAIRE-ADMIN-STORE.md`](./INVENTAIRE-ADMIN-STORE.md).

- la migration réversible `00108_store_category_administration.sql` n'ajoute
  aucune table : `commerce.product_categories` et ses traductions existaient
  déjà depuis l'import. Elle leur donne ce qui manquait pour créer une ligne
  nativement — jeton `administration_version`, `created_by`, valeur par défaut
  `gen_random_uuid()` sur `id` et séquences négatives sur les deux `legacy_id`,
  afin que les lignes natives ne puissent jamais heurter un identifiant
  Laravel. Le cycle réel **107 → 108 → 107 → 108** a réussi sur `lms_v3_test`,
  puis `lms_v3` a été porté à **108** ;
- le catalogue MySQL certifie exactement **2 catégories source**, comptage
  exact. Aucune donnée métier fictive n'a été créée ;
- six opérations Go couvrent liste paginée et filtrable, options de parent,
  détail, création, modification et suppression, avec les quatre permissions
  historiques `admin_store_categories_list`, `admin_store_categories_create`,
  `admin_store_categories_edit` et `admin_store_categories_delete`, session
  vérifiée, CSRF, UUID d'idempotence et version optimiste. Les six opérations
  sont inscrites dans la matrice d'autorisation, qui compte désormais **433**
  opérations ;
- la taxonomie reste à **deux niveaux** : un parent doit être une racine, une
  catégorie qui porte déjà des enfants ne peut pas devenir fille, et une
  catégorie ne peut pas être son propre parent. Le slug est unique et dérivé du
  titre lorsqu'il est laissé vide ;
- **Laravel supprimait en cascade.** `CategoryController@destroy` effaçait les
  sous-catégories puis la catégorie, sans regarder les produits, qui se
  retrouvaient sans rayon. La version native refuse : une catégorie qui porte
  encore une sous-catégorie ou un produit renvoie `category_in_use`. C'est un
  écart de comportement assumé, en faveur de l'intégrité ;
- `/panel/admin/store-categories` conserve le shell, les cartes, Iconsax, les
  modes clair/sombre et le responsive existants. Les quatre anciennes URL
  `/admin/store/categories*` redirigent en 308 vers cet écran sans reproduire
  la suppression GET historique ;
- `prove-store-category-administration.ps1` valide **22/22 invariants** via
  Next BFF → Go → PostgreSQL : source exacte, migration appliquée, rejet
  anonyme, pagination, rendu SSR, création et rejeu exact, conflit
  d'idempotence, sous-titre trop court, icône absente, slug en doublon,
  troisième niveau refusé, recherche/détail/options, modification versionnée et
  rejouable, version obsolète, dépendance enfant, dépendance produit,
  dépendance sur une ligne importée, suppression et rejeu exacts, instantané
  importé inchangé, audit et outbox sans donnée sensible, redirections et santé
  des deux services. Le rapport
  [`reports/store-category-administration-v3.json`](./reports/store-category-administration-v3.json)
  porte l'empreinte SHA-256
  `a2ebe4abed74efa826af4a806e8db3be9b71b0800fba2df1ac22667ea3a81c57`. La preuve
  a réussi **trois fois** de suite ; après la dernière exécution, `lms_v3`
  conserve ses **2 catégories importées**, **3 traductions** et **4 produits**,
  sans compte, rôle, audit ni événement d'outbox résiduel ;
- le test d'intégration Go rejoue le même cycle directement sur PostgreSQL,
  sur `lms_v3_test` comme sur `lms_v3`, et vérifie que la ligne importée
  ressort identique. `go test -p 1 ./...` et `go vet ./...` passent sur
  **63 paquets**. Le lint, TypeScript strict et le build Next de production
  passent également ;
- **la première version de cette preuve a supprimé une catégorie importée.**
  Elle choisissait sa cible par `ORDER BY legacy_id LIMIT 1` sans vérifier
  qu'elle portait des dépendances ; la ligne `legacy_id 1` n'en avait aucune,
  donc la suppression a réussi au lieu d'être refusée. La ligne a été
  restaurée à l'identique en rejouant les expressions de `import-commerce`
  depuis `migration.active_source_rows`, identifiant déterministe compris, et
  la preuve ne tente désormais la suppression que sur une ligne importée qui
  porte réellement une dépendance. Elle compare en plus l'empreinte complète
  de toutes les lignes importées avant et après.

### Pipeline médias Rust

Premier composant Rust du dépôt, dans le périmètre de
[`ADR-002`](./ADR-002-perimetre-rust.md) : Rust prend le calcul, Go garde
l'autorité.

- la migration réversible `00109_media_derivative_pipeline.sql` crée un schéma
  `media` qui est la **seule surface d'écriture** du worker. `derivative_jobs`
  porte la file décidée par Go, avec machine d'état sous contrainte, tentatives
  bornées à cinq, report `retry_after` et index partiel de réclamation.
  `derivatives` porte la sortie : largeur demandée, largeur et hauteur
  produites, chemin, taille, SHA-256 et identité du worker. La contrainte
  `width <= requested_width` interdit l'agrandissement **dans la base**, pas
  seulement dans le code. Cycle réel **108 → 109 → 108 → 109** sur
  `lms_v3_test`, puis `lms_v3` porté à **109** ;
- `cmd/media-enqueue` décide du travail depuis `commerce.product_media` et
  normalise les largeurs demandées. Sur `lms_v3` : **4 travaux** depuis les
  4 médias produits réels, puis **0 au rejeu** ;
- `apps/media` est compilé par **Rust 1.100.0** en profil release, avec
  `cargo fmt --check` propre et **14 tests unitaires**. Il réclame par
  `FOR UPDATE SKIP LOCKED`, refuse toute source qui sortirait de sa racine,
  borne les pixels décodés contre les bombes de décompression, encode en WebP
  sans perte et écrit par fichier temporaire puis renommage, de sorte qu'aucun
  lecteur ne voie un dérivé à moitié écrit ;
- `prove-media-pipeline.ps1` valide **18/18 invariants** : catalogue exact,
  migration appliquée, schéma `media` unique surface, build release, format,
  tests unitaires, file décidée par Go, idempotence, file vidée, chaque largeur
  enregistrée, chaque travail réclamé une seule fois, fichiers présents avec
  empreintes concordantes, aucun agrandissement, déterminisme du rejeu,
  réclamation exclusive sous deux workers concurrents, source hors racine
  refusée avec report posé, aucune table métier écrite par Rust, et chaque
  dérivé déclarant son worker. Le rapport
  [`reports/media-pipeline-v3.json`](./reports/media-pipeline-v3.json) porte
  l'empreinte SHA-256
  `c93150a3a4d68ef801c5dc7c66f8ff1d56494999ea32cd72698b406fb3f96d82`.
  Mesure : **12 dérivés** pour 4 médias et 3 largeurs, 12 fichiers vérifiés
  octet par octet ;
- deux défauts ont été corrigés en route. Le premier : le worker n'agrandit
  jamais, donc une source de 200 px à qui l'on demande 320 px produit 200 px,
  et le contrôle « ce dérivé manque-t-il ? » réenfilait indéfiniment le même
  travail. D'où la colonne `requested_width`, distincte de `width`. Le second :
  un travail en échec repassait à `pending` et était réclamé dans la même
  boucle, épuisant ses cinq tentatives en **17 ms**. D'où `retry_after`, qui
  étale les tentatives de trente secondes multipliées par leur rang ;
- les dérivés sont écrits hors du répertoire Web, dans
  `storage/app/media-derivatives`. Leur service par l'API reste à faire : ce
  composant les produit et les décrit, il ne les publie pas.

### Administration native des mises en avant boutique

Tranche T2 du programme `admin/store`.

- Laravel portait **deux contrôleurs jumeaux**,
  `ProductFeaturedCategoriesController` et `ProductTopCategoriesController`,
  identiques ligne pour ligne à quelques traductions près, sur deux tables au
  schéma identique. Le catalogue certifie **0 ligne source** pour les deux :
  rien à préserver, donc la migration réversible
  `00110_store_category_highlights.sql` les réunit dans
  `commerce.product_category_highlights`, discriminée par `placement`. Cycle
  réel **109 → 110 → 109 → 110** sur `lms_v3_test`, `lms_v3` porté à **110** ;
- la base garantit maintenant l'unicité par (emplacement, catégorie) que
  Laravel ne vérifiait qu'en applicatif, et `category_id` est en
  `ON DELETE RESTRICT` : une catégorie mise en avant n'est plus supprimable,
  exactement comme une catégorie qui porte des produits ;
- les deux emplacements gardent leur **permission historique distincte**,
  `admin_store_featured_categories` et `admin_store_top_categories`, chacun sur
  son sous-arbre de routes littéral pour que la matrice d'autorisation reste
  statique. Douze opérations ajoutées, matrice portée à **445** ;
- `/panel/admin/store-highlights/featured` et `/top` partagent un seul écran
  sur le shell existant, avec bascule d'un emplacement à l'autre. Les six
  anciennes URL `/admin/store/featured-categories*` et
  `/admin/store/top-categories*` redirigent en 308 sans reproduire la
  suppression GET historique ;
- `prove-store-highlight-administration.ps1` valide **21/21 invariants** via
  Next BFF → Go → PostgreSQL : source vide certifiée, migration, rejet anonyme,
  **cloisonnement des permissions** vérifié avec deux comptes distincts,
  pagination, rendu SSR des deux écrans, création et rejeu exact, conflit
  d'idempotence, catégorie en doublon, catégorie invalide, image absente, même
  catégorie admise sur l'autre emplacement, **étanchéité des emplacements** en
  lecture comme en écriture, options signalant ce qui est déjà mis en avant,
  modification versionnée et rejouable, version obsolète, **catégorie mise en
  avant non supprimable**, suppression et rejeu exacts, audit et outbox sans
  donnée sensible, six redirections et santé des deux services. Le rapport
  [`reports/store-highlight-administration-v3.json`](./reports/store-highlight-administration-v3.json)
  porte l'empreinte SHA-256
  `15f10c543e6f56153700cf826f978ee6d50b6f4ed939bc7610e6f5f4ff0224f3` ;
- la onzième route du lot, `/admin/store/featured-products`, lit une clé de
  configuration et part en T8 avec les réglages boutique.

### Résidu observé dans les preuves antérieures

`lms_v3` conserve **23 comptes** `@example.test` datés des 18 et 20 octobre,
laissés par les preuves fiscales, de paiement en ligne, de reversements et de
rapprochement. Les tranches T1, T2 et le pipeline médias ne laissent rien
après exécution. Ce résidu est signalé ici pour être nettoyé lorsque ces
preuves seront rejouées, et non supprimé à l'aveugle.

### Administration native des filtres boutique

Tranche T4 du programme `admin/store`. Même forme que les filtres pédagogiques
de la migration `00105`, appliquée au catalogue produits.

- la migration réversible `00111_store_filter_administration.sql` crée les cinq
  tables que Laravel portait vides : filtres, leurs traductions, options
  ordonnées, traductions d'options et sélection par produit. Le catalogue
  certifie **0 ligne source** sur les cinq, comptages exacts. Cycle réel
  **110 → 111 → 110 → 111** sur `lms_v3_test`, `lms_v3` porté à **111** ;
- six opérations Go sous `/api/v3/admin/store-filters` avec les quatre
  permissions historiques `admin_store_filters_*`, session vérifiée, CSRF,
  idempotence, version optimiste et audit sans titre d'option. Matrice
  d'autorisation portée à **451** opérations ;
- une seule mutation versionnée suffit à réordonner, renommer, ajouter et
  retirer des options. Une option inventée ou étrangère au filtre est refusée
  avec `invalid_option`, et l'unicité de l'ordre dans un filtre est garantie
  par une contrainte différée, de sorte qu'une permutation reste atomique ;
- **trois protections** s'enchaînent dès qu'un produit choisit une option :
  l'option ne peut plus être retirée, le filtre qui la porte ne peut plus être
  supprimé, et la catégorie qui porte le filtre non plus. Laravel supprimait
  les trois sans rien vérifier ;
- `/panel/admin/store-filters` réutilise l'écran et la feuille de style des
  filtres pédagogiques. Les cinq anciennes URL redirigent en 308, y compris la
  route AJAX `/admin/store/products/filters/get-by-category-id/:id` qui
  devient un filtrage par catégorie sur l'écran natif ;
- `prove-store-filter-administration.ps1` valide **17/17 invariants** via Next
  BFF → Go → PostgreSQL. Le rapport
  [`reports/store-filter-administration-v3.json`](./reports/store-filter-administration-v3.json)
  porte l'empreinte SHA-256
  `00b949728d29e3a104fd7f5b1dfe2c6dcd2a80b6fa98301a4c99d883bdd4c66c` ;
- la preuve des filtres pédagogiques a été rejouée après ces changements —
  BFF, redirections et matrice sont partagés — et reste à **15/15**.

### Administration native des spécifications boutique

Tranche T3 du programme `admin/store`. L'inventaire annonçait 12 routes ;
seules **6** relèvent de cette tranche. Les six autres, portées par
`ProductSpecificationController`, sont autorisées par
`admin_store_edit_product` et manipulent la fiche d'un produit : elles partent
en T8 avec l'administration des produits.

- la migration réversible `00112_store_specification_administration.sql` crée
  les **huit** tables que Laravel portait vides, en deux familles : le
  catalogue administrable d'un côté, la sélection par produit de l'autre. Les
  trois tables de sélection sont créées dès maintenant parce qu'elles sont la
  cible des protections. Cycle réel **111 → 112 → 111 → 112** sur
  `lms_v3_test`, `lms_v3` porté à **112** ;
- six opérations Go sous `/api/v3/admin/store-specifications` avec les quatre
  permissions historiques, dont `admin_store_specifications` sans suffixe pour
  la liste, telle que Laravel la nommait. Matrice portée à **457** opérations ;
- une spécification porte un **type d'entrée** — texte libre ou valeurs
  multiples déclarées — et s'applique à une ou plusieurs catégories boutique.
  Une seule mutation versionnée remplace les catégories, réordonne, renomme,
  ajoute et retire des valeurs ;
- **quatre protections** s'enchaînent dès qu'un produit renseigne la
  spécification : la valeur choisie ne peut plus être retirée, la spécification
  ne peut plus être supprimée, la catégorie rattachée non plus, et le type
  d'entrée ne peut plus basculer. Une fois le produit libéré, la bascule en
  texte libre est acceptée et abandonne les valeurs. Laravel ne vérifiait
  aucune des quatre ;
- la distinction entre les deux refus est explicite : une contradiction dans le
  document — texte libre avec des valeurs, valeurs multiples sans aucune —
  répond **422** ; un conflit avec ce qu'un produit a déjà renseigné répond
  **409 `input_type_mismatch`** ;
- `/panel/admin/store-specifications` réutilise l'écran et la feuille de style
  des filtres, avec en plus le sélecteur de type et les cases des catégories.
  Les cinq anciennes URL redirigent en 308, y compris la route AJAX
  `/admin/store/products/specifications/get-by-category-id/:id` ;
- `prove-store-specification-administration.ps1` valide **19/19 invariants**
  via Next BFF → Go → PostgreSQL, deux exécutions de suite. Le rapport
  [`reports/store-specification-administration-v3.json`](./reports/store-specification-administration-v3.json)
  porte l'empreinte SHA-256
  `878b7f943a5345800f6cf8668bacd353e83137ad0ddb7b51ad6956f6d7fb7a49` ;
- les six autres preuves ont été rejouées sans régression : filtres boutique
  17/17, catégories boutique 22/22, mises en avant 21/21, pipeline médias
  18/18, filtres pédagogiques 15/15.

### Modération native des avis produits

Tranche T6 du programme `admin/store`.

- la migration réversible `00113_store_review_administration.sql` crée
  `commerce.product_reviews` avec les **quatre notes de détail** de la source —
  qualité du produit, rapport qualité-prix, livraison, vendeur — et l'agrégat
  qu'elle stockait. Un acheteur ne note qu'une fois le même produit, et toute
  modération laisse sa trace. Cycle réel **112 → 113 → 112 → 113** sur
  `lms_v3_test`, `lms_v3` porté à **113** ;
- **l'invariant central n'existait pas dans Laravel.** `commerce.products`
  portait déjà `rating` et `review_count`, mais la modération ne les
  recalculait jamais : un avis retiré continuait de compter dans la note
  affichée en vitrine. La migration installe un déclencheur qui réaligne les
  deux colonnes sur les seuls avis publiés, à chaque insertion, modification ou
  suppression. La preuve le vérifie quatre fois : à l'arrivée de l'avis en
  attente, à sa publication, à son retrait et à sa suppression ;
- quatre opérations Go sous `/api/v3/admin/store-reviews` avec les quatre
  permissions historiques `admin_store_products_reviews*`. Matrice portée à
  **461** opérations. L'écran reprend la synthèse de Laravel — note moyenne,
  publiés, en attente, produits sans avis — calculée sur l'ensemble des avis et
  non sur la page courante ;
- **l'administration modère, elle ne rédige pas.** Aucune opération de création
  ni de mise à jour du texte n'est exposée : un test de contrat le vérifie sur
  le contrat lui-même, et la preuve constate qu'un `POST` sur la collection
  répond **405**. Le journal ne porte ni le texte de l'avis ni le nom de son
  auteur, un avis étant une donnée personnelle ;
- `/panel/admin/store-reviews` reprend le shell existant. Les quatre anciennes
  URL redirigent en 308 sans reproduire les trois mutations GET historiques
  — `toggleStatus`, `delete` et `reply` ;
- la réponse à `/admin/store/reviews/{id}/reply` redirige vers l'écran natif,
  mais **l'action de répondre n'est pas encore implémentée** : une réponse est
  une ligne de `content.comments`, table polymorphe partagée avec les cours, le
  blog et les emplois, et la permission `admin_reviews_reply` appartient au
  domaine des commentaires. Elle arrivera avec la tranche `admin/comments` ;
- `prove-store-review-administration.ps1` valide **19/19 invariants**, deux
  exécutions de suite. Le rapport
  [`reports/store-review-administration-v3.json`](./reports/store-review-administration-v3.json)
  porte l'empreinte SHA-256
  `cbee1443dcaa2a8bdedaf162baa67a7372a68f6a9d293224db03655e70600d78`.

### Vendeurs natifs de la boutique

Tranche T10 du programme `admin/store`, et la seule du lot en **lecture
seule** : un compte s'administre depuis `admin/users`, jamais depuis cet
écran. Aucune table, aucune migration.

- deux opérations Go sous `/api/v3/admin/store-sellers`, toutes deux en `GET`,
  sous l'unique permission historique `admin_store_products_sellers`. Matrice
  portée à **463** opérations. Un test de contrat interdit qu'une écriture
  apparaisse un jour sur ce préfixe, et un second exige que tout champ en
  `_minor` reste un entier : la preuve constate `405` sur la collection et
  `404` sur un vendeur donné, aucune route d'écriture n'étant déclarée ;
- **le net d'un vendeur exclut désormais les remboursements.** Les montants
  viennent de `commerce.sales` en unités mineures entières, ventilés par type
  de produit, et les ventes remboursées sont comptées à part au lieu d'être
  confondues avec les actives. Les livraisons à traiter viennent de
  `commerce.order_fulfillments` aux états `pending` et `processing` ;
- **un compte sans produit n'est jamais un vendeur.** La requête part des
  comptes qui possèdent au moins un produit, là où Laravel listait des comptes
  puis comptait leurs produits, faisant apparaître des lignes vides ;
- `legacy_id` est **nullable** sur un vendeur : `identity.accounts` n'impose un
  identifiant hérité qu'aux lignes importées, et un vendeur né nativement n'en
  a pas. Le contrat le déclare, le domaine le porte en pointeur ;
- `store-sellers/filter-options` n'existait pas. Laravel chargeait tous les
  rôles et tous les groupes de la base dans ses listes déroulantes, y compris
  ceux qu'aucun vendeur ne porte ; la cible n'offre que les filtres qui peuvent
  rendre une ligne, avec leur nombre de vendeurs ;
- `/panel/admin/store-sellers` reprend le shell existant, et
  `/admin/store/sellers` redirige en 308. Les fiches de T6 et de T10 reçoivent
  au passage leurs règles de style : elles avaient été livrées en s'appuyant
  sur les seules classes partagées `role-admin__*`, sans règle pour leurs
  propres classes ;
- la preuve d'une tranche en lecture seule porte ailleurs que sur l'écriture :
  elle **réconcilie** chaque agrégat contre une requête de référence écrite
  autrement — agrégation groupée avec `FILTER` contre les sous-requêtes
  corrélées du dépôt Go — et elle constate qu'une lecture ne laisse **ni audit
  ni sortie d'outbox**, en comparant les deux compteurs avant et après la
  totalité des appels ;
- `prove-store-seller-administration.ps1` valide **21/21 invariants**. Le
  rapport
  [`reports/store-seller-administration-v3.json`](./reports/store-seller-administration-v3.json)
  porte l'empreinte SHA-256
  `65867e51cde2b78762d0f3e5c9312f2149947e1f5dc60c527d7a446609be786f`.

### Remises produits natives

Tranche T7 du programme `admin/store`.

- la migration réversible `00114_store_discount_administration.sql` crée
  `commerce.product_discounts` — le catalogue certifie **0 ligne source** — et
  ajoute `product_discount_id` sur `commerce.order_items`. Cycle réel
  **113 → 114 → 113 → 114** sur `lms_v3_test`, `lms_v3` porté à **114** ;
- **l'invariant financier devient déclaratif.** Laravel ne vérifiait « une
  seule remise active par produit » qu'à la création, jamais à la mise à
  jour : deux remises actives pouvaient donc se chevaucher sur le même
  produit, et la vitrine en appliquait une au hasard — celle que `first()`
  ramenait. La cible installe `EXCLUDE USING gist (product_id WITH =,
  tstzrange(starts_at, ends_at) WITH &&) WHERE (status = 'active')`. La preuve
  le vérifie deux fois : refus à la création, et refus à l'activation d'une
  remise inactive qui chevauchait déjà ;
- **la permission de créer ne donne plus celle de modifier.** La mise à jour
  était gardée par `admin_store_discounts_create`, et le formulaire d'édition
  par `admin_product_discount_edit`, une permission d'un autre domaine, alors
  que `admin_store_discounts_edit` existe dans la base. La preuve ouvre une
  session avec un rôle qui ne porte que la lecture et la création, et constate
  **403** sur la modification, la suppression et la lecture détaillée ;
- six opérations Go sous `/api/v3/admin/store-discounts`. Matrice portée à
  **469** opérations. Les montants restent des entiers en unités mineures : le
  prix remisé est calculé par troncature, jamais en flottant, et deux tests de
  contrat l'imposent sur le contrat lui-même ;
- **le plafond d'utilisations était incalculable.** La source le portait sur
  `product_orders.discount_id` ; la cible porte la même information sur la
  ligne de commande, et compte les ventes non remboursées comme Laravel le
  faisait. Une remise dont le plafond est épuisé cesse d'être `live` sans être
  désactivée, et une remise déjà consommée par une vente ne se supprime plus —
  Laravel la supprimait, laissant la vente sans sa remise ;
- **une date sans fuseau est refusée.** Laravel recevait une date locale et la
  convertissait avec le fuseau de la plateforme, de sorte qu'une même remise
  commençait à une heure différente selon qui la créait. L'API n'accepte que
  du RFC 3339 explicitement fuseauté ;
- `/panel/admin/store-discounts` reprend le shell existant, et distingue les
  quatre situations réelles d'une remise — en cours, programmée, expirée,
  inactive — là où la source n'affichait que son champ `status`. Les quatre
  anciennes URL redirigent en 308 sans reproduire les deux mutations GET
  historiques, `edit` et `delete` ;
- `prove-store-discount-administration.ps1` valide **25/25 invariants**. Le
  rapport
  [`reports/store-discount-administration-v3.json`](./reports/store-discount-administration-v3.json)
  porte l'empreinte SHA-256
  `26e173b548a913d7962811fe2d2b00067cc41de9bc57fa0cbef389a8ed9016b8`.

### Produits natifs de la boutique

Tranche T8 du programme `admin/store`, la plus large : 25 routes historiques
rendues par 15 opérations natives.

- la migration réversible `00115_store_product_administration.sql` crée
  `commerce.product_faqs` et `commerce.product_faq_translations` — le
  catalogue certifie **0 ligne source** pour les deux — et complète
  `commerce.products` de ce que le formulaire écrivait sans avoir où le
  mettre : `message_for_reviewer`, `inventory_updated_at`,
  `administration_version`, et la commission à montant fixe. Cycle réel
  **114 → 115 → 114 → 115** sur `lms_v3_test`, `lms_v3` porté à **115** ;
- **rien ne pouvait créer un produit nativement.** `commerce.products.id` et
  `commerce.product_media.id` n'avaient aucune valeur par défaut, l'import
  fournissant toujours la sienne. Les deux colonnes en reçoivent une ;
- **la permission de supprimer ne donne plus celle de modifier.** La source
  gardait `update` derrière `admin_store_delete_product` : modifier une fiche
  exigeait le droit de la supprimer, et ce droit suffisait à tout réécrire. La
  preuve ouvre deux sessions — un rôle qui peut modifier sans supprimer, un
  rôle qui peut supprimer sans modifier — et constate **200** pour le premier
  sur la modification, **403** pour le second, et **403** pour le premier sur
  la suppression ;
- **un tri n'exclut plus personne.** `sales_*`, `income_*` et `inventory_*`
  joignaient `product_orders` en jointure interne, donc choisir un tri faisait
  disparaître tout produit jamais vendu — sans rien dire. La cible calcule ces
  agrégats par sous-requêtes corrélées : la preuve compare le total rendu par
  trois tris à celui de la liste non triée, et les quatre sont égaux ;
- **une commission appartient à son type.** La source rangeait un pourcentage
  et un montant fixe dans la même colonne entière. La cible sépare
  `commission_basis_points` et `commission_fixed_minor`, et la contrainte
  `commerce_products_commission_matches_its_type` interdit de renseigner les
  deux. Un corps qui envoie les deux reçoit **422** ;
- **trois mutations GET disparaissent.** `approve`, `reject` et `unpublish`
  deviennent un seul `PATCH .../status` versionné, idempotent, qui écrit
  `moderated_by` et la note de modération. Un test de contrat interdit que ces
  trois mots redeviennent des routes. Publier exige une fiche vendable —
  catégorie, prix, contenu, vignette — là où Laravel approuvait une fiche
  vide ;
- **ce qui a été vendu n'est plus effacé.** Un produit référencé par une ligne
  de commande ou une vente est archivé (`deleted_at`, statut `inactive`) et
  quitte l'administration ; un produit jamais vendu est réellement supprimé.
  De même, un fichier de produit est archivé, car `product_download_events`
  garde la trace de qui l'a téléchargé ;
- une option de filtre ou une spécification étrangère à la catégorie du
  produit est refusée nommément (`invalid_filter_option`,
  `invalid_specification`), et une spécification à valeurs multiples sans
  valeur l'est aussi. Laravel enregistrait n'importe quel identifiant ;
- `/admin/store/in-house-products` garde sa permission propre
  (`admin_store_in_house_products`), comme l'export
  (`admin_store_export_products`). L'export est un CSV dont chaque cellule est
  neutralisée contre l'injection de formule, et borné à 100 000 lignes : la
  source construisait un tableau en mémoire sans borne ;
- matrice portée à **484** opérations. `/panel/admin/store-products` et
  `/panel/admin/store-products/in-house` reprennent le shell existant, et les
  quinze anciennes URL redirigent en 308 sans reproduire les mutations GET ;
- `prove-store-product-administration.ps1` valide **30/30 invariants**. Le
  rapport
  [`reports/store-product-administration-v3.json`](./reports/store-product-administration-v3.json)
  porte l'empreinte SHA-256
  `ec73ff93f561c672bd8e2558c046f08d8170791477687c7135309fc545bc8faf`.

### Commandes natives de la boutique

Tranche T9 du programme `admin/store`, la dernière à toucher l'argent.

- **le remboursement était une mutation GET.** `/admin/store/orders/{id}/refund`
  remboursait sur une simple visite de lien, sans garde contre le second appel,
  et sans vérifier que la vente n'était pas déjà remboursée. Deux requêtes
  remboursaient deux fois. La cible en fait un `POST` idempotent, et un test de
  contrat interdit qu'un chemin contenant `refund` redevienne accessible en
  `GET` ;
- **la réversion est exacte et partielle.** La transaction de capture crédite,
  pour chaque ligne, le payable du vendeur de son net, la commission de la
  plateforme et la taxe à payer, et débite la trésorerie du total de la
  commande. Rembourser une ligne poste le miroir de sa seule contribution. La
  preuve vérifie que la transaction de réversion s'équilibre **au centime sur
  le total de la ligne**, et que la capture **reste postée** : on
  contre-balance, on ne réécrit pas. L'écriture vit dans le paquet `commerce`,
  avec le grand livre ; `storeorders` ne fait que l'exposer ;
- **trois unicités encodaient « un remboursement par commande ».**
  `commerce.refunds` interdisait deux remboursements d'une même commande, d'une
  même transaction de capture et d'une même tentative de paiement — vrai tant
  que seul le remboursement hors ligne existait, qui porte sur la commande
  entière. La source remboursait une **ligne**. Les trois tombent, remplacées
  par un index unique sur `(method, lower(external_reference))`, qui interdit de
  rembourser deux fois la même ligne, et par un déclencheur
  `commerce.guard_refund_total` qui borne la somme des remboursements au total
  de la commande, quel que soit le chemin d'écriture ;
- une commande partiellement remboursée **reste payée** ; elle ne passe
  remboursée que lorsque sa dernière ligne l'est. Un produit virtuel remboursé
  perd son droit d'accès, tracé avec son auteur ; un produit physique rend son
  stock si l'administrateur le demande, et une seule fois ;
- la migration réversible `00116_store_order_administration.sql` ne crée
  aucune table. Elle ajoute le **code de suivi** sur
  `commerce.order_fulfillments`, désormais tracé avec son auteur et sa date —
  la source le stockait sans jamais dire qui l'avait saisi — et le **message de
  l'acheteur** sur `commerce.order_items`, que l'écran affichait et que la
  cible aurait perdu. Cycle réel **115 → 116 → 115 → 116** sur `lms_v3_test`,
  `lms_v3` porté à **116** ;
- sept opérations Go sous `/api/v3/admin/store-orders`, chacune gardée par la
  permission historique correspondante : la preuve ouvre une session qui ne
  porte que `admin_store_products_orders` et constate **403** sur le
  remboursement, l'expédition, l'export, la facture et les commandes maison.
  Matrice portée à **491** opérations ;
- la facture rend des **données**, là où la source rendait une vue HTML, et
  seules les deux adresses de courriel y figurent, pour l'administrateur seul ;
- **cette preuve tourne contre `lms_v3_test`**, et c'est une nécessité, non un
  confort : elle poste au grand livre, immuable sur `lms_v3`, où ses écritures
  ne pourraient jamais être retirées. Le runtime y est relié le temps de son
  exécution, et son nettoyage, ordonné à l'inverse des dépendances, ne laisse
  rien — vérifié sur deux exécutions de suite ;
- `prove-store-order-administration.ps1` valide **28/28 invariants**. Le
  rapport
  [`reports/store-order-administration-v3.json`](./reports/store-order-administration-v3.json)
  porte l'empreinte SHA-256
  `b55dceaf0c188831ab787062bd62c17a30db12926d7f2d2ca6e8ae5343459481`.

### Réglages natifs de la boutique

Tranche T11 du programme `admin/store`, la dernière : elle clôt le domaine.

- la migration réversible `00117_store_settings_administration.sql` crée
  `commerce.store_settings`, un **singleton typé**, et
  `commerce.store_featured_products`, une étagère ordonnée. Cycle réel
  **116 → 117 → 116 → 117** sur `lms_v3_test`, `lms_v3` porté à **117** ;
- **dix réglages dans un sac JSON deviennent dix colonnes.** La source les
  rangeait dans une seule valeur de `settings`, dupliquée par langue : rien
  n'était typé, et une clé mal orthographiée était silencieusement ignorée. La
  cible les type, les borne, et **refuse** une clé inconnue au lieu de la
  perdre — la preuve envoie `exchangeable_unit`, un reste de validation morte
  de la source, et reçoit **422** ;
- **les taux passent en points de base.** La source stockait des pourcentages
  entiers, donc 15 pour 15 %, ce qui interdisait toute commission
  fractionnaire. La cible exprime 5,5 % comme 550, comme partout ailleurs dans
  le schéma (`commerce.products.commission_basis_points`) ;
- **trois absurdités deviennent impossibles.** Une URL de suivi n'est acceptée
  qu'en `http` ou `https` — la source prenait `javascript:alert(1)` — une
  boutique doit autoriser au moins un type de produit, et une adresse
  facultative doit d'abord être demandée. Les deux dernières sont des
  contraintes déclaratives de la base, pas des vérifications applicatives ;
- **l'étagère n'accepte qu'un produit publié.** La source offrait tous les
  produits, brouillons et rejetés compris, de sorte qu'une vitrine pouvait
  mettre en avant un produit invisible. La sélection est posée entière par un
  `PUT`, car c'est son ordre qui compte, et sa réorganisation est atomique :
  la contrainte d'unicité des positions est différable, donc l'ordre
  intermédiaire n'a pas à être valide ;
- les réglages et l'étagère restent **deux droits distincts**, comme dans la
  source : la preuve ouvre une session qui ne porte que
  `admin_store_featured_products` et constate **403** sur les réglages, **200**
  sur l'étagère. Matrice portée à **495** opérations ;
- les réglages étant un singleton, la preuve **restaure l'état qu'elle a
  trouvé** : version, taux, drapeaux et URL reviennent à leur valeur d'origine,
  vérifié après exécution ;
- `prove-store-settings-administration.ps1` valide **24/24 invariants**. Le
  rapport
  [`reports/store-settings-administration-v3.json`](./reports/store-settings-administration-v3.json)
  porte l'empreinte SHA-256
  `57a3b2473d178a57059adf962d5d4d9aa2e8d6c219b0a1022bc042187162c725`.

### Reprise par un autre agent

[`REPRISE-CODEX.md`](./REPRISE-CODEX.md) rassemble ce qu'un agent sans
memoire de la session precedente doit savoir avant d'ecrire une ligne :
l'etat chiffre, la methode, la recette de demarrage local, la prochaine
cible, et surtout les pieges qui ont chacun coute une erreur reelle.

### Le domaine `admin/store` est clos

**Les 77 routes du domaine sont natives**, réparties en dix tranches, chacune
prouvée et scellée : 226 invariants vérifiés au total. Treize mutations GET
historiques ont disparu, remplacées par des écritures explicites, versionnées
et idempotentes ; trois erreurs d'autorisation ont été corrigées, dont deux où
une permission en donnait une autre ; et le remboursement, qui s'exécutait sur
une simple visite de lien, est devenu une écriture au grand livre équilibrée au
centime.

| Tranche | Invariants |
|---|---:|
| T1 Catégories | 22 |
| T2 Mises en avant | 21 |
| T3 Spécifications | 19 |
| T4 Filtres | 17 |
| T6 Avis | 19 |
| T7 Remises | 25 |
| T8 Produits | 30 |
| T9 Commandes | 28 |
| T10 Vendeurs | 21 |
| T11 Réglages | 24 |
| **total** | **226** |

### Catégories natives des offres d'emploi

Tranche J1 du programme `admin/jobs`, la première du domaine. Les sept routes
de `JobsCategoryController` sont natives.

- la migration réversible `00118_job_category_administration.sql` **ne crée
  aucune table** : `professional.job_categories` et ses traductions existaient
  déjà. Elle ajoute `administration_version` et `created_by` à l'arbre, les
  deux champs SEO de bas de page aux traductions, renumérote les positions
  existantes, puis pose les trois gardes ci-dessous. Cycle réel
  **117 → 118 → 117 → 118** sur `lms_v3_test`, `lms_v3` porté à **118** ;
- **la position d'affichage ne peut plus entrer en collision.** La source la
  calculait par `count(*) + 1`, donc deux créations simultanées recevaient la
  même. La cible la tient d'une contrainte
  `UNIQUE NULLS NOT DISTINCT (parent_id, display_order)` **différable**, ce qui
  rend la renumérotation d'une branche atomique sans que l'ordre intermédiaire
  ait à être valide ;
- **la profondeur de l'arbre est bornée à deux niveaux par la base.** Rien ne
  la bornait dans la source : un déclencheur
  `professional.guard_job_category_depth()` refuse désormais un petit-enfant.
  La preuve l'attaque en SQL direct, pas par l'API, pour mesurer la garde
  elle-même ;
- **supprimer une catégorie n'efface plus ce qui s'y rattache.** La source ne
  posait aucune question : la suppression effaçait les sous-catégories en
  cascade et laissait les offres rattachées sans catégorie. La cible répond
  **409 `category_in_use`**, et refuse de la même façon de retirer, par un
  simple envoi de formulaire, une sous-catégorie qui porte une offre ;
- **la recherche sans contrôle disparaît.** `JobsCategoryController@search`
  n'appelait jamais `authorize()` : tout compte portant un rôle
  d'administration lisait les titres des catégories. Son remplacement,
  `GET /api/v3/admin/job-categories/options`, exige
  `admin_jobs_categories` — la preuve ouvre une session qui porte
  `admin_jobs_lists` et constate **403**. Matrice portée à **501** opérations ;
- **le sous-titre d'une sous-catégorie est enfin exigé.** La source le lisait
  sans le valider, alors qu'elle l'imposait au niveau supérieur : trois
  caractères au minimum, aux deux niveaux, comme le titre et l'icône ;
- la branche est **posée entière** : une sous-catégorie absente de l'envoi est
  retirée, les positions sont renumérotées sans trou, et une sous-catégorie
  d'une autre branche ne peut pas être adoptée (**422
  `invalid_sub_category`**) ;
- les quatre URL GET historiques redirigent en **308**, la mutation par GET
  `admin/jobs/categories/{id}/delete` comprise : la preuve compte les lignes
  avant et après l'avoir visitée, et constate qu'elle n'a rien muté ;
- `prove-job-category-administration.ps1` valide **26/26 invariants** contre
  `lms_v3_test`, et vérifie après nettoyage que l'empreinte des catégories
  préexistantes n'a pas changé. Le rapport
  [`reports/job-category-administration-v3.json`](./reports/job-category-administration-v3.json)
  porte l'empreinte SHA-256
  `3bf4b6fa9c879279181c7f8733c99b87f149be72a715592104e0d3092edcab54`.

### Referentiels natifs des offres : contrats et experience

Tranches J2 et J3 d'admin/jobs, prises ensemble. Les douze routes des deux
controleurs sont natives.

- **la source avait deux controleurs identiques.** Meme ecran, meme
  formulaire, meme validation, six actions chacun, et deux permissions
  distinctes. La cible garde les deux permissions separees — la preuve ouvre
  une session qui ne porte que `admin_jobs_employment_types` et constate
  **200** sur les types de contrat, **403** sur les niveaux d'experience — mais
  n'ecrit la logique qu'une fois : le referentiel est un parametre du module
  `internal/jobreferentials`, pas une copie. Un seul ecran sert les deux
  pages, comme pour les produits de la boutique et les produits maison ;
- la migration reversible `00119_job_referential_administration.sql` **ne cree
  aucune table** : les quatre tables existent et sont **vides des deux cotes**,
  zero ligne dans la source comme dans la cible, donc rien n'est repris. Cycle
  reel **118 -> 119 -> 118 -> 119** sur `lms_v3_test`, `lms_v3` porte a **119** ;
- **supprimer une entree ne vide plus les offres.** La clef etrangere des
  offres est `ON DELETE SET NULL`, et la source supprimait sans rien
  demander : chaque offre qui portait le type supprime perdait son champ, en
  silence. La cible repond **409 `referential_in_use`**, et la preuve verifie
  qu'apres le refus l'offre porte toujours son referentiel. La clef etrangere
  reste `SET NULL` — c'est la derniere securite, que l'API n'atteint plus ;
- **deux entrees ne partagent plus un titre dans une langue.** La source
  acceptait deux fois « Temps plein », ce qui rend le choix d'une offre
  ambigu. Un index unique sur `(locale, lower(btrim(title)))` le refuse, et la
  meme chaine dans une autre langue reste legitime : la preuve pose les deux
  cas ;
- **l'icone devient obligatoire en base.** Le formulaire la validait comme
  requise, la colonne la laissait nulle : une entree sans icone etait donc
  possible, et la vitrine l'affichait vide. Les tables etant vides, la colonne
  devient `NOT NULL` sans risque, et la preuve attaque la garde en SQL direct ;
- **le titre retrouve sa largeur.** La source validait `max:255` sur une
  colonne de 255 caracteres ; la cible l'avait retrecie a 120. Un titre de 200
  caracteres, accepte par la source, aurait ete refuse ici ;
- la liste est **triee explicitement** par titre : la source paginait sans
  aucun ordre, donc deux pages pouvaient cacher une entree. Matrice portee a
  **511** operations ;
- les douze anciennes URL redirigent en **308**, les deux mutations par GET
  `admin/jobs/{referentiel}/{id}/delete` comprises ;
- `prove-job-referential-administration.ps1` valide **19/19 invariants**, et
  chacun est verifie **sur les deux referentiels**, pas sur un seul. Le rapport
  [`reports/job-referential-administration-v3.json`](./reports/job-referential-administration-v3.json)
  porte l'empreinte SHA-256
  `2f0c745c2e2feca22f39da9b66a8a99590f0209d85287bf8936939c99686b5e1`.

### Inventaire de sortie du repli Laravel

- `audit-route-migration.ps1` compare les routes GET applicatives Laravel aux
  manifestes produits par le build Next en normalisant leurs segments
  dynamiques. Les pages, Route Handlers publics et redirections de
  compatibilité explicites sont comptés ; les BFF `/api` et le repli générique
  vers Laravel restent exclus. Il s’agit d’un indicateur structurel de
  couverture, jamais d’une déclaration de parité fonctionnelle ;
- l’inventaire courant compte **1 295 routes GET Laravel uniques**, **155 pages
  Next**, **10 Route Handlers publics**, **228 correspondances structurelles** et
  **1 067 replis**, soit **17,61 %** de couverture brute. Ce faible ratio est attendu : il inclut
  571 routes d’administration, 161 routes API historiques et de nombreuses
  actions GET de plugins qui doivent être supprimées, consolidées ou migrées
  sans être reproduites aveuglément ;
- le rapport détaillé
  [`reports/route-migration-inventory.json`](./reports/route-migration-inventory.json)
  porte l’empreinte SHA-256
  `d02e632e986e901c1746582ee6e2ec8e6c415fabb43edd562d2c7e0ef708349d`
  et sert désormais à prioriser les prochaines tranches de sortie de Laravel ;
- le premier préfixe pris dans cet ordre est `admin/store`. Son inventaire
  complet, son écart de schéma et son découpage en dix tranches sont décrits
  dans [`INVENTAIRE-ADMIN-STORE.md`](./INVENTAIRE-ADMIN-STORE.md) ; le domaine
  est clos ;
- le deuxième est `admin/jobs`, **68 routes sur 14 contrôleurs**, découpé en
  neuf tranches dans
  [`INVENTAIRE-ADMIN-JOBS.md`](./INVENTAIRE-ADMIN-JOBS.md).

## Validation G1 du 23 septembre 2026

- Go `1.27.0` et Next.js `16.3.8` installés et verrouillés ;
- PostgreSQL `18.6` et Redis `8.0.5` actifs dans Ubuntu WSL ;
- connexion Windows → WSL validée par requête SQL et `PONG` Redis ;
- `/health/ready` retourne PostgreSQL et Redis à l'état `ready` ;
- tests Go et `go vet` réussis sous Linux ;
- migration fondation appliquée, annulée puis réappliquée avec succès ;
- tables `platform.audit_events`, `platform.idempotency_keys` et
  `platform.outbox_events` vérifiées ;
- lint, TypeScript strict et build de production Next.js réussis ;
- audits runtime npm et binaire Go : aucune vulnérabilité connue ;
- page Next.js contrôlée dans le navigateur avec API Go disponible.

## Validation G0 du 23 septembre 2026

Les sauvegardes sont stockées hors du répertoire Web dans
`C:\laragon\backups\lms-migration\2026-09-23`.

- base MySQL `lms` : 414 tables exportées et 414 restaurées dans la base de
  contrôle `lms_migration_restore_20260923` ;
- dump SQL : SHA-256
  `5A0A92D21C6768AEAC04ECC10E2BCACFAE6E6EDFAE58436734BAE5DB03331699` ;
- médias : 1 610 fichiers à la source et dans l'archive ;
- archive médias : SHA-256
  `C52DD303A3821FE42F6A816C02A3E0668EAFA09C30C746E05BD08C7E1AB03539` ;
- configuration privée copiée avec héritage ACL supprimé et accès limité au
  compte Windows courant ;
- worktree complet sauvegardé depuis le commit de référence
  `317bd8cce28ec9749cbe7e0597af2bad46e304bf` ;
- archive worktree : SHA-256
  `15C4211F777A717FA1D05E8F6FA8CF2AA32AFA1C70B9C1BF106B24179741EE65`.

## Exécution locale Windows retenue

Docker Desktop reste optionnel. Sur ce poste, son moteur Linux échoue dans son
gestionnaire d'inférence et la stratégie Windows de contrôle d'application
bloque la DLL PL/pgSQL de l'installeur PostgreSQL natif. Aucune protection
Windows n'est désactivée ou contournée.

L'environnement validé est donc :

- Next.js et Go 1.27 natifs Windows ;
- PostgreSQL 18.6 et Redis 8.0 restent dans la distribution Ubuntu WSL
  existante ;
- deux relais TCP strictement loopback relient l’API Windows aux services WSL ;
- PostgreSQL protégé par SCRAM et Redis par mot de passe.

```powershell
.\scripts\platform\start-api-windows.ps1
```

Dans un second terminal :

```powershell
.\scripts\platform\start-web-windows.ps1
```

L'API et Next.js doivent partager exactement la même origine publique. Si le
port 3000 est déjà occupé, lancer les deux processus avec l'origine 3001 :

```powershell
# Terminal API
.\scripts\platform\start-api-windows.ps1 -PublicWebURL http://127.0.0.1:3001

# Terminal Web
.\scripts\platform\start-web-windows.ps1 -Port 3001
```

Cette origine explicite protège les mutations de session contre les requêtes
inter-sites sans bloquer la connexion locale lorsque le port de développement
change.

### Double exécution Go Windows et WSL

Docker Desktop n’est pas requis pour le développement local. PostgreSQL et
Redis restent isolés dans Ubuntu WSL, tandis que l’API Go peut désormais être
exécutée simultanément dans WSL et nativement sous Windows :

```powershell
# Terminal 1 : API WSL et dépendances
.\scripts\platform\start-v3-windows.ps1 -RunBackend

# Terminal 2 : même API compilée/exécutée par Go Windows
.\scripts\platform\start-api-windows.ps1

# Terminal 3 : Next.js choisit Windows, puis WSL en repli
.\scripts\platform\start-web-windows.ps1
```

Le lanceur API Windows vérifie PostgreSQL et Redis dans WSL, puis ouvre deux relais
TCP strictement loopback (`15432` et `16379`) avant de compiler l’API. Ce
mécanisme corrige les variantes WSL où les services démarrés par `systemd` ne
sont pas publiés sur `localhost`, sans Docker, sans exposer les bases sur le
réseau et sans désactiver le pare-feu. Il utilise des chemins de stockage
Windows absolus et refuse de remplacer silencieusement un processus qui occupe déjà le port. Le
lanceur Next teste d’abord `127.0.0.1:8081`, puis l’API WSL ; il échoue
explicitement si aucune API n’est prête.

Le contrôle réseau est actif localement. L’adresse cliente n’est transmise au
Go que lorsque `LMS_FORWARD_CLIENT_IP=true`, et Go ne lui fait confiance que si
le pair Next appartient aux CIDR explicitement autorisés. En production,
`LMS_TRUSTED_PROXY_CIDRS` et, si les règles pays sont utilisées,
`LMS_TRUSTED_COUNTRY_HEADER` doivent décrire exclusivement le reverse proxy
contrôlé par l’exploitant.

`prove-dual-api-runtime.ps1` contrôle les deux réponses de santé, PostgreSQL,
Redis, le BFF Next et l’égalité des cinq premiers identifiants publics du fil
social. Le rapport réussi
[`reports/dual-api-runtime-v3.json`](./reports/dual-api-runtime-v3.json) porte
l’empreinte SHA-256
`58a689269e1f517a4ab4f6d1f115cbfa00e5e87dff42e9445d78a1084880db9f`.

La validation native Windows utilise un cache et un répertoire temporaire Go
isolés dans `storage/app/windows-go-runtime`. Cette isolation évite qu’un cache
Go global Windows corrompu ou partagé avec un autre projet rende la compilation
non déterministe :

```powershell
.\scripts\platform\test-go-windows.ps1
```

Le script exécute séquentiellement `go test -p 1 ./...` puis
`go vet -p 1 ./...` depuis `apps/backend`. Le rapport réussi
[`reports/go-windows-runtime-v3.json`](./reports/go-windows-runtime-v3.json)
porte l’empreinte SHA-256
`1a8341ff7f616080c7a7bdb810c470c90a2f0b96ce10064cfabc65c971200f07`.
Les tests d’intégration qui exigent `LMS_TEST_POSTGRES_URL` restent
volontairement optionnels dans ce script ; le runtime Windows est cependant
contrôlé contre les PostgreSQL et Redis réels de WSL par la preuve double
ci-dessus, et la suite d’intégration complète demeure exécutée sous WSL.

**`LMS_TEST_POSTGRES_URL` doit désigner `lms_v3_test`, jamais `lms_v3`.** Ce
n’est pas une convention de confort : les fonctions de maintenance QA des
migrations `00037`, `00038`, `00040`, `00048`, `00058`, `00063` et `00078` ne
se déverrouillent que si `current_database()` se termine par `_test`. Sur
`lms_v3`, le grand livre reste immuable comme l’exige la porte G6, donc le
nettoyage des tests financiers échoue en fin de test : les assertions passent,
le test est rouge, et chaque exécution laisse derrière elle des comptes, des
commandes, des ventes, des transactions de grand livre et des remboursements
que plus rien ne peut supprimer. La commande correcte est

```powershell
$env:LMS_TEST_POSTGRES_URL = 'postgres://lms:lms_local_only_change_me@127.0.0.1:15432/lms_v3_test?sslmode=disable'
go test -p 1 -count=1 ./...
```

`-p 1` est obligatoire — les paquets en parallèle sur une base partagée
provoquent des échecs de sérialisation `40001` — et `-count=1` l’est aussi,
sans quoi le cache masque les tests d’intégration nouvellement écrits.

Le serveur Next de développement utilise explicitement webpack. Sur la version
16.3.8 installée, Turbopack en mode `dev` transmet les routes dynamiques
`[...path]` au fallback Laravel avant leur Route Handler ; le build de
production ne présente pas ce défaut. Ce verrou évite des réponses `500` sur
les BFF dynamiques sans modifier le rendu ni le bundle de production.

## Exécution Docker optionnelle

```powershell
Copy-Item infra/.env.example infra/.env
docker compose --env-file infra/.env -f infra/compose.dev.yml up -d

Set-Location apps/backend
go test ./...
go run ./cmd/api
```

Le frontend Next.js est verrouillé sur la version Active LTS corrigée 16.3.8.

## Invariants de sécurité

- aucun secret réel n'est versionné ;
- PostgreSQL et Redis sont liés à `127.0.0.1` en développement ;
- aucune donnée privée ne traverse une réponse de santé ;
- toutes les futures mutations devront être validées et autorisées dans Go ;
- toute opération financière devra être transactionnelle, idempotente et
  auditée.
