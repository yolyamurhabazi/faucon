# Plan d'exécution — Migration intégrale LMS v3

**Statut :** approuvé pour exécution progressive  
**Date de référence :** 2026-09-23  
**Cible :** Go, Next.js, PostgreSQL et Redis  
**Source de vérité transitoire :** application Laravel/MySQL existante

## 1. Objectif et règle de conduite

La migration couvre toute l'application : LMS, contenus, Recherche, identité,
profils, réseau professionnel, projets, emplois, freelance, startups,
messagerie, commerce, paiements, notifications, administration, API, médias et
outils d'exploitation.

Elle sera exécutée selon une stratégie d'étranglement progressif : Laravel
reste disponible comme référence fonctionnelle et solution de repli pendant
que chaque domaine est reconstruit, comparé puis basculé. Il n'y aura ni
réécriture simultanée de tous les écrans, ni double écriture métier durable
entre MySQL et PostgreSQL.

Un domaine n'est considéré comme migré que lorsque ses données, règles métier,
autorisations, API, interfaces, tâches asynchrones, notifications, tests,
observabilité et procédure de retour arrière sont validés.

## 2. Architecture cible verrouillée

```text
Navigateur / application mobile
             |
       Reverse proxy
       /            \
 Next.js          Laravel de repli
       |
 API Go modulaire (/api/v3)
       |          |             |
 PostgreSQL     Redis      Stockage objet
       |
 Outbox transactionnelle -> workers -> recherche / mail / temps réel
```

- **Go** porte toutes les règles métier, validations, autorisations et
  transactions de la cible.
- **Next.js App Router** porte le rendu Web, le SEO, les Server Components et
  les interfaces interactives.
- **PostgreSQL** est l'unique source de vérité de la cible.
- **Redis** sert uniquement au cache, aux verrous, aux files éphémères, à la
  présence et au temps réel ; aucune donnée financière n'en dépend seule.
- **Stockage S3-compatible** reçoit les médias privés et publics avec checksum,
  versionnement et URLs signées.
- **Recherche** commence avec PostgreSQL Full Text puis passe derrière un
  adaptateur Meilisearch ou OpenSearch lorsque la charge le justifie.
- **Rust** reste exclu du chemin principal ; il ne sera utilisé qu'après profil
  de performance démontrant un traitement spécialisé impossible à satisfaire
  raisonnablement en Go.
- Le backend reste un **monolithe modulaire**. Aucun microservice ne sera créé
  sans besoin mesuré d'isolation, de charge ou de déploiement indépendant.

## 3. État de départ validé

- G0 : sauvegarde MySQL restaurée avec 414 tables sur 414, médias vérifiés et
  worktree archivé.
- G1 : Go 1.27, Next.js 16.3.3, PostgreSQL 18.6 et Redis 8.0.5 opérationnels.
- API Go : santé, readiness réelle PostgreSQL/Redis, sécurité HTTP de base et
  arrêt contrôlé.
- Base cible : audit, idempotence et outbox déjà migrés et testés en
  `up/down/up`.
- Frontend cible : TypeScript strict, lint, build de production et contrôle
  navigateur validés.
- Audits runtime npm et binaire Go sans vulnérabilité connue au contrôle de
  référence.
- Docker Desktop n'est pas un prérequis : l'environnement validé utilise
  Windows pour Next.js et WSL pour Go, PostgreSQL et Redis.

## 4. Programme par portes de validation

### G2 — Tranche verticale Recherche

But : éprouver toute la chaîne avec un domaine public riche mais non financier.

Livrables :

- schéma PostgreSQL complet du dépôt scientifique ;
- import reproductible des publications, traductions, domaines, auteurs,
  affiliations, mots-clés, fichiers, versions, identifiants et références ;
- API `/api/v3/research` : catalogue, détail, filtres et pagination ;
- pages Next.js `/research` et `/research/[publicId]` ;
- préservation des URLs, métadonnées SEO, JSON-LD et règles de visibilité ;
- tests de contrat, sécurité, filtres combinés, traduction et absence de N+1 ;
- comparaison automatique MySQL/PostgreSQL et Laravel/Go sur un corpus figé ;
- activation interne puis canari avec retour Laravel immédiat.

**Sortie G2 :** catalogue et détail équivalents, données réconciliées à 100 %,
aucune fuite de document privé, budgets de performance respectés.

### G3 — Usine de migration des données

But : rendre les 414 tables migrables de façon répétable et observable.

Livrables :

- catalogue de données classant chaque table : migrer, transformer, archiver ou
  supprimer après justification ;
- mapping MySQL -> PostgreSQL versionné, gestion des fuseaux, encodages,
  booléens, JSON, montants et identifiants publics ;
- extracteurs par lots, chargements idempotents et tables de correspondance
  d'identifiants ;
- contrôles de lignes, sommes, orphelins, unicité et relations ;
- anonymisation pour les environnements hors production ;
- import initial puis capture des deltas par journal/outbox ou binlog ;
- tableau de bord de progression et rapport de réconciliation signé.

La double écriture applicative MySQL/PostgreSQL est interdite. Les changements
seront rejoués de manière asynchrone et idempotente jusqu'à la fenêtre de
bascule.

**Sortie G3 :** un nouvel environnement PostgreSQL peut être reconstruit depuis
la sauvegarde et rattraper tous les deltas sans perte ni doublon.

### G4 — Identité, sessions et autorisations

Domaines : comptes, rôles, permissions, organisations, préférences,
vérification d'e-mail, récupération de mot de passe, blocages et consentements.

Points sensibles :

- vérifier les hash Laravel existants dans Go et les rehausser à la connexion ;
- préserver les identifiants publics et les liens stables ;
- cookies sécurisés, rotation de session, CSRF, rate limits et MFA prêt à être
  ajouté ;
- matrice RBAC/ABAC testée contre les Policies Laravel existantes ;
- invalidation explicite des sessions lors de la bascule finale ;
- journal d'audit pour connexion, permissions et actions administratives.

**Sortie G4 :** tous les parcours d'accès et de récupération fonctionnent, les
tests IDOR et d'escalade de privilèges sont verts, aucun secret n'arrive dans
Next.js.

### G5A — Catalogue public et gestion des contenus

Ordre : catégories, cours, bundles, formateurs, organisations, blog, forums,
événements, boutique non transactionnelle et recherche globale.

- conserver toutes les URLs publiques ou établir des redirections 301 ;
- conserver SSR, SEO, sitemap, Open Graph, traductions et accessibilité ;
- migrer les fichiers vers l'adaptateur objet avec checksum ;
- reconstruire l'administration correspondante ;
- valider les pages directes, filtres, tri, pagination et cache public.

### G5B — Moteur LMS

Ordre : inscriptions, progression, chapitres, vidéos, sessions, quiz, devoirs,
certificats, calendriers, ressources, notes et rapports pédagogiques.

- une machine d'état explicite remplace les statuts implicites ;
- progression et certificats sont recalculables depuis les événements sources ;
- toutes les validations critiques restent côté Go ;
- jobs idempotents pour e-mails, certificats, rappels et médias ;
- tests de concurrence pour tentative de quiz, remise de devoir et achèvement ;
- compatibilité des liens signés et des documents privés.

**Sortie G5B :** un apprenant peut acheter ou recevoir un accès, suivre un cours,
être évalué et obtenir son certificat sans dépendance fonctionnelle à Laravel.

### G5C — Écosystème professionnel

Ordre : profils/portfolios, compétences, emplois/candidatures, projets,
startups, freelance non financier, réseau social et messagerie.

- DTO et politiques explicites pour chaque ressource ;
- temps réel avec événements autorisés et rattrapage après déconnexion ;
- compteurs réparables, pagination par curseur et absence de doublons ;
- modération, signalements, blocages et confidentialité appliqués partout ;
- reprise fidèle du responsive, clair/sombre, RTL et accessibilité ;
- classement et matching explicables, jamais décision automatique opaque.

### G6 — Commerce, paiements et registre financier

Ce lot est volontairement dernier parmi les migrations fonctionnelles.

Domaines : panier, commandes, coupons, abonnements, commissions, factures,
wallet/ledger, contrats, jalons, remboursements, reversements, taxes et
webhooks.

Règles obligatoires :

- montants entiers en unités mineures et devise figée ;
- registre en partie double ou écritures financières immuables ;
- transaction PostgreSQL et verrou sur chaque transition financière ;
- idempotence des commandes et webhooks ;
- signature, anti-rejeu et réconciliation fournisseur ;
- aucune validation d'un paiement par simple redirection navigateur ;
- bascule avec courte fenêtre d'écriture gelée ;
- rapprochement avant/après sur soldes, commandes et transactions ;
- passerelles sans credentials invisibles et désactivées.

**Sortie G6 :** les tests de concurrence et de rejeu ne produisent aucun double
débit, crédit, remboursement ou reversement ; réconciliation à zéro écart.

### G7 — Administration et exploitation

- administration complète des domaines migrés ;
- paramètres, traductions, feature flags et permissions ;
- modération, audit, exports, tableaux de bord et outils de support ;
- observabilité : logs structurés, traces, métriques, alertes, SLO et runbooks ;
- sauvegardes PostgreSQL et objets, restauration chronométrée ;
- tâches planifiées et workers supervisés ;
- documentation opérateur et développeur.

### G8 — Bascule générale et extinction de Laravel

1. répétition générale sur copie anonymisée ;
2. import complet puis rattrapage continu des deltas ;
3. comparaison en lecture miroir sans influencer l'utilisateur ;
4. canari interne, puis 5 %, 25 %, 50 % et 100 % ;
5. gel court des écritures restantes ;
6. dernier delta et réconciliation ;
7. PostgreSQL et Go deviennent autorités ;
8. Laravel passe en lecture seule pendant une période de sécurité ;
9. retrait des routes, workers, cron et secrets Laravel ;
10. archivage légal et technique après une version stable complète.

Un retour vers Laravel reste possible tant qu'aucune écriture incompatible n'a
été acceptée. Après le point de non-retour, le retour se fait par restauration
et replay contrôlé, jamais par improvisation.

## 5. Méthode identique pour chaque domaine

1. inventorier routes, écrans, tables, commandes, jobs, événements et règles ;
2. capturer le comportement Laravel dans des tests de caractérisation ;
3. publier le contrat OpenAPI et les machines d'état ;
4. créer la migration PostgreSQL réversible ;
5. importer puis réconcilier les données ;
6. implémenter domaine, application et adaptateurs en Go ;
7. construire l'interface Next.js sans accès direct à la base ;
8. exécuter tests unitaires, intégration, contrat, sécurité et navigateur ;
9. comparer les réponses et données en mode miroir ;
10. activer par feature flag, mesurer, puis retirer le chemin Laravel après une
    version stable.

## 6. Exigences non négociables

### Sécurité

- validation serveur, autorisation par ressource et refus par défaut ;
- secrets hors Git, rotation et séparation par environnement ;
- CSRF, CSP, cookies Secure/HttpOnly/SameSite et rate limiting ;
- antivirus, MIME réel, quotas et URLs signées pour les fichiers ;
- chiffrement des données sensibles au repos et en transit ;
- audit immuable des opérations administratives, contractuelles et financières ;
- SAST, analyse de dépendances, tests IDOR et revue de menace à chaque porte ;
- aucune donnée privée dans les caches partagés, logs ou propriétés frontend.

### Performance et résilience

- p95 API lecture < 300 ms hors traitement lourd ;
- p95 mutation simple < 500 ms ;
- LCP < 2,5 s, INP < 200 ms et CLS < 0,1 sur parcours principaux ;
- aucune requête N+1 et toutes les listes paginées ;
- jobs lourds hors requête HTTP ;
- cache désactivable sans perte de vérité ;
- Redis, moteur de recherche, e-mail et temps réel peuvent tomber sans casser
  les transactions principales ;
- objectifs initiaux : RPO <= 15 minutes et RTO <= 2 heures, à confirmer par
  exercices de restauration.

### Qualité

- couverture ciblée sur règles critiques plutôt qu'un pourcentage artificiel ;
- contrats OpenAPI validés automatiquement ;
- migrations testées `up/down/up` quand le domaine le permet ;
- tests d'accessibilité WCAG 2.2 AA sur parcours essentiels ;
- tests desktop/mobile, français/anglais et RTL ;
- tests de charge avant chaque canari important ;
- aucune porte ne passe avec régression connue critique ou élevée.

## 7. Organisation et durée réaliste

La durée dépend de l'équipe réellement affectée et du volume de règles cachées.
Une estimation de pilotage, à recalibrer après G2 et G3, est :

| Capacité | Fourchette réaliste |
|---|---:|
| 1 ingénieur senior à temps plein | 20 à 30 mois |
| Équipe de 4 à 5 personnes | 12 à 18 mois |
| Équipe de 7 à 9 personnes expérimentées | 8 à 12 mois |

Équipe recommandée : deux ingénieurs Go, deux ingénieurs Next.js, un ingénieur
données/plateforme, un QA automatisation, un spécialiste produit/métier et une
revue sécurité ponctuelle. Les lots peuvent se chevaucher après G3, mais les
portes de données, identité et finance ne peuvent pas être sautées.

Le calendrier ne constitue jamais le critère de sortie. La parité démontrée,
la réconciliation des données, la sécurité et le retour arrière le sont.

## 8. Séquence immédiate

1. terminer l'inventaire du module Recherche existant ;
2. créer le schéma PostgreSQL Recherche et son import idempotent ;
3. publier les contrats API v3 catalogue/détail ;
4. implémenter les endpoints Go et les tests ;
5. construire les pages Next.js et préserver SEO/URLs ;
6. comparer Laravel/MySQL et Go/PostgreSQL ;
7. valider G2, puis généraliser l'usine de données G3 ;
8. ne lancer aucune nouvelle fonctionnalité métier avant G2 et G3 validés.

