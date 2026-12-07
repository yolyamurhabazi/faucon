# Modernisation Laravel 13, React/Inertia et Redis

## État livré

Le socle applicatif fonctionne sous PHP 8.3 et Laravel 13. Le rendu public reste en Blade et le shell AJAX existant est conservé. React/Inertia n'est chargé que par le pilote d'analytique sociale. MySQL reste la source de vérité pour la recherche et les fichiers restent locaux tant que leurs interrupteurs ne sont pas activés.

Les interrupteurs sont désactivés par défaut :

- `react_frontend_pilot` ;
- `inertia_panel_pilot` ;
- `redis_runtime` ;
- `search_engine_v2`.

Les paiements externes actifs mais sans credentials sont automatiquement exclus des listes utilisables et refusés côté serveur. Le paiement hors ligne reste indépendant de ce filtre.

## Installation reproductible

Prérequis : PHP 8.3, Composer 2, Node 22, npm et MySQL.

```bash
composer install --no-interaction
npm ci
php artisan migrate --force
npm run build:all
php artisan test
composer run audit:security
composer run audit:secrets
npm run audit:security
npm run typecheck
npm run vite:budget
```

Ne jamais versionner `.env`, une clé privée, un dump ou un fichier utilisateur. La sauvegarde de pré-modernisation doit rester hors du répertoire Web.

## Activation de Redis

Redis reste facultatif et les valeurs sûres sont `CACHE_STORE=file`, `QUEUE_CONNECTION=sync` ou `database`, et `SESSION_DRIVER=file`.

1. Installer Redis 7 sur une machine non exposée à Internet.
2. Configurer authentification et TLS en production, puis renseigner les variables `REDIS_*`.
3. Lancer `php artisan modernization:redis-check --force`.
4. Activer d'abord le cache avec `REDIS_RUNTIME=true` et `CACHE_STORE=redis`.
5. Valider les verrous et rate limits.
6. Basculer les queues avec `QUEUE_CONNECTION=redis`, en surveillant les jobs échoués.
7. Activer les sessions en dernier avec `REDIS_SESSIONS=true`, `SESSION_DRIVER=redis` et `SESSION_CONNECTION=session`.

Retour arrière immédiat : remettre cache, queue et session sur `file`, `database`/`sync` et `file`, puis exécuter `php artisan optimize:clear`. Les files sont séparées par `emails`, `notifications`, `media`, `search` et `analytics`.

Horizon doit être installé et exploité sur l'environnement Linux de production avec `pcntl`. Il n'est pas installé sur Laragon/Windows, où cette extension n'est pas disponible.

## Pilote React/Inertia

Le pilote est accessible à `/panel/professional/social-analytics-v2`. Il exige simultanément les flags `react_frontend_pilot`, `inertia_panel_pilot` et la permission d'analytique sociale. Si l'un manque, la page Blade `/network/analytics/me` est restaurée automatiquement.

Le bundle React n'est référencé dans aucun layout public. Les propriétés Inertia sont des DTO explicites et ne contiennent ni e-mail, ni token, ni modèle Eloquent complet. L'historique est chiffré et nettoyé après déconnexion.

Avant activation :

```bash
npm run vite:build
npm run typecheck
npm run vite:budget
php artisan test --filter=ProfessionalSocialNetworkTest
```

## Stockage S3 progressif

`S3_NEW_UPLOADS=false` maintient le stockage local. Après configuration d'un bucket privé et de l'adaptateur `research_s3`, activer seulement les nouveaux dépôts avec `S3_NEW_UPLOADS=true`.

La migration des anciens fichiers est volontairement en deux temps :

```bash
php artisan modernization:migrate-research-files --from=research_private --to=research_s3 --limit=100
php artisan modernization:migrate-research-files --from=research_private --to=research_s3 --limit=100 --commit
```

Le mode `--commit` copie le flux, compare les checksums SHA-256, puis modifie la référence en transaction. La source n'est jamais supprimée automatiquement afin de permettre le retour arrière.

## Meilisearch progressif

MySQL est toujours la solution de repli. Aucun texte privé, sous embargo ou appartenant à un compte bloqué n'est envoyé dans le document de recherche. Le moteur externe ne renvoie que des identifiants publics ; Laravel réapplique ensuite les règles de visibilité et les filtres depuis MySQL.

1. Configurer `MEILISEARCH_HOST`, une clé non administrative dédiée et un préfixe d'environnement unique.
2. Définir `SCOUT_DRIVER=meilisearch`.
3. Activer `search_engine_v2` dans les paramètres.
4. Vérifier avec `php artisan modernization:search-check`.
5. Indexer par lots avec `php artisan modernization:search-import --limit=1000`.

Si Meilisearch échoue, la requête est automatiquement rejouée sur MySQL. Pour un arrêt immédiat, désactiver `search_engine_v2` ou remettre `SCOUT_DRIVER=database`.

## Déploiement et retour arrière

- Déployer local, staging sur copie anonymisée, puis production.
- Exécuter les migrations additives avant le nouveau code.
- Activer une seule capacité à la fois, puis canari interne, 5 %, 25 %, 50 % et 100 %.
- Surveiller 5xx, p95, authentification, jobs échoués, Redis, erreurs JavaScript et WebSockets.
- Désactiver le flag concerné avant tout rollback de code.
- Ne restaurer la base qu'après validation explicite ; la migration de feature flags est réversible et ne modifie aucune donnée métier.

Les routes de paiement, téléchargement, authentification et apprentissage restent des navigations Laravel classiques. Laravel demeure l'unique autorité pour les Policies, permissions, validation, blocages, compteurs et écritures financières.

## Validation locale du 21 août 2026

- Laravel `13.26.1`, PHP `8.3.30` et MySQL ;
- 122 tests réussis, 1 239 assertions ;
- migration de flags testée en rollback puis réappliquée ;
- audits runtime Composer et npm : aucune vulnérabilité connue ;
- scan des secrets : réussi ;
- compilation Laravel Mix et Vite : réussie ;
- vérification TypeScript : réussie ;
- chunk React/Inertia : 98,32 Kio gzip pour un budget de 150 Kio ;
- navigateur : SSR public, modale d'authentification, navigation centrale, page Recherche et responsive 390 px validés sans erreur console, image cassée ni débordement horizontal ;
- installation Composer et npm vérifiée depuis les lockfiles.

Les temps locaux observés sur Laragon pour les pages riches se situent entre 3,7 et 5,6 secondes à froid. Le cache des recommandations et le préchargement au survol ont été ajoutés, mais les objectifs LCP/INP/p95 doivent encore être mesurés sur le staging de production avec Redis et OPcache actifs. Le build historique Mix signale encore des avertissements Sass de dépréciation et une base Browserslist à actualiser ; ils ne bloquent pas la compilation mais constituent une dette frontend à traiter séparément.

Redis, Horizon, S3 et Meilisearch ne sont pas activés localement faute de services Linux/credentials. Leur code, contrôles de santé, tests de repli et commandes de migration sont présents, mais leur porte d'activation reste volontairement fermée jusqu'à validation sur staging.
