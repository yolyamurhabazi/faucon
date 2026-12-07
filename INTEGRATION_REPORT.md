# Rapport d'audit — édition pédagogique gratuite

Date : 12 août 2026

## État final

Le LMS est désormais une édition pédagogique gratuite. Son démarrage, ses modules intégrés et ses 348 routes anciennement protégées ne demandent plus de code d'achat. Les achats internes de cours, produits, abonnements ou rendez-vous restent présents : ils font partie des exercices métier du LMS et ne constituent pas une licence de l'application.

La racine de l'application est `C:\laragon\www\lms`. La base locale principale est `lms`.

## Architecture

- Laravel 9.52.20, PHP `^8.1`, testé avec PHP 8.3.30.
- Routes séparées par contexte : Web, Admin, Panel et API.
- Contrôleurs Web/Admin/Panel/API, logique métier dans `app/Services`, `app/Handlers`, `app/PaymentChannels` et `app/Models`.
- Interface Blade et assets Bootstrap/jQuery/Sass via Laravel Mix.
- Authentification Web, Sanctum/JWT, classes, certificats, forums, bundles, boutique, abonnements, événements, visioconférence et nombreuses passerelles de paiement.
- 1 907 routes actives après retrait des neuf routes commerciales de licence.

## Bundle intégré

- `plugin_bundle.zip` contenait 1 518 fichiers : 1 517 vues et `app/Models/PaymentChannel.php`.
- 1 367 étaient identiques ; 151 fichiers différents ont été intégrés.
- Le contrôle SHA-256 réalisé après intégration a confirmé 1 518/1 518 correspondances.
- Aucun placeholder `This is a paid plugin!` ne subsiste.
- Le bundle est un overlay sur les modules déjà présents, pas un paquet Composer autonome.

## Retrait de l'achat de l'application

- Suppression des routes `/purchase-code`, `/admin/licenses`, Plugin Bundle, Theme Builder et Mobile App License.
- Retrait des quatre fournisseurs de vérification de licence de `config/app.php`.
- Retrait des contrôleurs, services, modèle `PurchaseCode`, formulaires Blade et liens d'administration associés.
- Retrait de la table et de la migration `purchase_code`.
- Remplacement des quatre middlewares commerciaux par des ponts techniques neutres, nécessaires parce que les routes historiques les référencent encore.
- Neutralisation et retrait de trois gardes anti-modification dissimulés dans le bootstrap HTTP, un service provider et `config/streams.php`.
- Retrait des messages « Upgrade », Envato, Codecanyon et License Info visibles dans l'interface active.
- Aucun appel distant de validation de licence ne reste chargé par l'application.

Les fichiers commerciaux retirés et la sauvegarde initiale ont été placés hors du projet dans `C:\laragon\backups\lms_20260812`. Ils ne feront donc pas partie d'une copie du dossier `C:\laragon\www\lms` remise aux étudiants.

## Base de données

La base principale contient 321 tables et 495 migrations exécutées. Une nouvelle installation complète a aussi été testée dans une base isolée :

- 321 tables ;
- 495 migrations ;
- aucune table `purchase_code` ;
- 4 utilisateurs de démonstration ;
- 651 permissions d'administration.

## Validations

| Contrôle | Résultat |
|---|---:|
| Installation et seed sur base vierge | OK |
| Routes d'activation commerciales | 0 |
| Routes actives | 1 907 |
| Route `/purchase-code` | HTTP 404 |
| Accueil sans code d'achat | HTTP 200, contenu rendu |
| Connexion | HTTP 200 |
| Administration anonyme | redirection vers `/admin/login` |
| API de développement | HTTP 200 |
| Compilation des vues Blade | OK |
| Tests PHPUnit | 5/5 réussis |
| Table `purchase_code` | absente |

Trois tests spécifiques dans `tests/Feature/EducationalEditionTest.php` empêchent la réapparition des routes de licence, vérifient l'accueil sans achat et contrôlent les ponts middleware.

## Démarrage local

```powershell
cd C:\laragon\www\lms
php artisan serve
```

Ouvrir `http://127.0.0.1:8000`.

Compte administrateur pédagogique :

- e-mail : `admin@gmail.com`
- mot de passe : `123456`

Changer ces identifiants avant toute exposition réseau.

## Points de vigilance

1. Initialiser un dépôt Git avant les adaptations métier.
2. Étendre la couverture de tests aux cours, rôles, paiements internes, certificats, boutique et API.
3. Revoir les avertissements Composer liés aux anciennes classes Spatie dupliquées et aux quelques classes non conformes PSR-4.
4. Désactiver `APP_DEBUG` et configurer SMTP, queues et cron avant production.
5. Vérifier les droits de redistribution des dépendances et contenus tiers avant diffusion publique ; la gratuité technique ne remplace pas l'audit juridique des licences tierces.
