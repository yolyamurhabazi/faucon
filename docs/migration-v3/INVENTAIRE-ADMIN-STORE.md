# Inventaire du domaine `admin/store`

**Date :** 2026-11-14
**Objet :** étape 1 de la méthode par domaine — inventaire des routes, écrans,
tables, règles et dépendances avant toute migration.
**Source :** export réel du routeur Laravel (2 110 routes), catalogue de
données MySQL et schéma PostgreSQL appliqué (version 107).

## 1. Surface réelle

L'inventaire de sortie du repli comptait **50 routes GET**. La surface
complète, toutes méthodes confondues, est de **77 routes** réparties sur
**15 contrôleurs** :

| Méthode | Routes |
|---|---:|
| GET | 50 |
| POST | 27 |

| Contrôleur | Routes |
|---|---:|
| `ProductsController` | 15 |
| `OrderController` | 7 |
| `CategoryController` | 7 |
| `ProductSpecificationController` | 6 |
| `SpecificationController` | 6 |
| `FilterController` | 6 |
| `DiscountController` | 6 |
| `ProductTopCategoriesController` | 5 |
| `ProductFeaturedCategoriesController` | 5 |
| `ProductFileController` | 4 |
| `ReviewsController` | 4 |
| `ProductFaqController` | 3 |
| `ProductFilterController` | 1 |
| `SellersController` | 1 |
| `ProductFeaturedContentsController` | 1 |

Soit 77 routes sur 15 contrôleurs.

Treize routes GET sont des mutations historiques — `/delete`, `/approve`,
`/reject`, `/unpublish`, `/toggleStatus`, `/reply`, `/refund`. Conformément
aux tranches précédentes, elles ne seront pas reproduites : les anciennes URL
redirigeront en 308 vers l'écran natif correspondant.

## 2. Ce n'est pas un bloc homogène

Le libellé « `admin/store`, 50 routes » décrit un préfixe d'URL, pas un
domaine. Derrière, il y a **dix sous-domaines** aux dépendances propres :
taxonomie, spécifications, filtres, mises en avant, remises, FAQ, fichiers,
avis, produits et commandes. Les traiter en une seule tranche contredirait la
règle de sortie par domaine : données, règles, autorisations, API, interface,
tâches, preuves et retour arrière validés ensemble.

## 3. Données source : le périmètre est quasi vide

Le catalogue MySQL certifie des comptages **exacts** sur les 37 tables du
périmètre produits et spécifications. Total : **21 lignes**.

| Table | Lignes |
|---|---:|
| `product_translations` | 8 |
| `product_media` | 4 |
| `products` | 4 |
| `product_category_translations` | 3 |
| `product_categories` | 2 |
| les 32 autres | 0 |

Conséquence directe : ces tranches sont un travail de **schéma et de règles**,
pas de migration de données. Aucune donnée métier fictive ne doit être créée,
et chaque preuve devra certifier le comptage source nul comme l'ont fait les
tranches tags et catégories tendances.

## 4. Ce qui est déjà natif

Dix tables sur trente-sept existent déjà en PostgreSQL, et une partie du
domaine est migrée et prouvée :

- catalogue public : `GET /api/v3/products`, `/products/categories`,
  `/products/{identifier}` ;
- espace vendeur : `/api/v3/me/products` en création, modification, soumission,
  fichiers privés et livraisons ;
- modération : `GET /api/v3/admin/products/moderation` et
  `POST /api/v3/admin/products/{identifier}/moderate`, donc `approve` et
  `reject` sont **déjà couverts** ;
- badges produits : administration native complète ;
- panier, réservation de stock, paiement, droits numériques, livraison
  physique, registre financier et preuves fiscales.

Les tables `commerce.order_items` et `commerce.order_fulfillments` portent
déjà `item_kind='product'`, la quantité, le type de produit et une machine
d'état complète `available → pending → processing → shipped → delivered`,
plus `refunded` et `cancelled`.

## 5. Ce qui manque

**27 tables source sans équivalent PostgreSQL**, toutes à 0 ligne :

| Famille | Tables |
|---|---:|
| spécifications | 5 |
| filtres | 4 |
| sélections produit ↔ spécification ou filtre | 4 |
| FAQ | 2 |
| mises en avant et têtes de gondole | 2 |
| remises produits | 1 |
| avis produits | 1 |
| produits liés | 1 |
| lignes de commande produit | 1 |
| spécifications bancaires et règles tierces | 6 |
| **total** | **27** |

Deux familles sortent du périmètre :

- les six dernières (`offline_bank_specifications` et sa traduction,
  `*_rule_specification_items`, `subscribe_specification_items`) relèvent des
  reversements et des règles commerciales, pas de `admin/store` ;
- `product_orders` n'a pas besoin de table propre : `commerce.order_items`
  porte déjà la ligne de commande produit, avec `item_kind='product'`,
  `product_id`, la quantité et le type de produit figé.

Manque aussi un **code de suivi** : `commerce.order_fulfillments` n'a aucune
colonne de numéro de suivi ni de transporteur, alors que
`POST /admin/store/orders/{id}/productOrder/{order_id}/setTrackingCode`
existe côté Laravel.

## 6. Découpage proposé

Ordonné par dépendance puis par risque, le non financier d'abord.

| # | Tranche | Routes | Nouvelles tables | Dépend de |
|---|---|---:|---:|---|
| T1 | Catégories boutique | 7 | 0 (+1 migration) | — |
| T2 | Mises en avant et têtes de gondole | 10 | 1 | T1 |
| T3 | Spécifications produits | 6 | 8 | T1 |
| T4 | Filtres produits | 7 | 5 | T1 |
| T5 | FAQ et fichiers produits | 7 | 2 | T1 |
| T6 | Avis produits | 4 | 1 | T1 |
| T7 | Remises produits | 6 | 1 | T1 |
| T8 | Administration des produits | 15 | 1 | T1, T3, T4 |
| T9 | Commandes boutique | 7 | 0 (+1 colonne) | T8 |
| T10 | Vendeurs | 1 | 0 | — |
| | **total** | **70** | **19** | |

La table de T8 est `related_products`, qui porte les produits liés du
formulaire d'édition. La colonne de T9 est le code de suivi manquant sur
`commerce.order_fulfillments`.

**T1 en premier.** `commerce.product_categories` possède déjà `parent_id`,
`slug`, `icon`, `display_order`, `enabled`, `legacy_id` et ses traductions :
aucune table n'est à créer. Une migration reste nécessaire, et elle était
absente de cette estimation : la table n'avait ni jeton de version optimiste,
ni `created_by`, ni valeur par défaut pour `id` et `legacy_id`, donc rien pour
créer une ligne nativement. C'est l'objet de `00108`. T1 reste le coût
d'entrée le plus faible du lot et débloque la taxonomie dont T2, T3, T4 et T8
dépendent tous.

**T9 en dernier.** `refund` touche le registre financier immuable : il tombe
sous les règles de la porte G6, donc transaction, verrou, idempotence et
réconciliation sans écart.

## 7. Avancement

| # | Tranche | État | Preuve |
|---|---|---|---|
| T1 | Catégories boutique | **sortie** | 22/22 invariants |
| T2 | Mises en avant et têtes de gondole | **sortie** | 21/21 invariants |
| T3 | Spécifications produits | **sortie** | 19/19 invariants |
| T4 | Filtres produits | **sortie** | 17/17 invariants |
| T6 | Avis produits | **sortie** | 19/19 invariants |
| T7 | Remises produits | **sortie** | 25/25 invariants |
| T8 | Administration des produits | **sortie** | 30/30 invariants |
| T9 | Commandes boutique | **sortie** | 28/28 invariants |
| T10 | Vendeurs | **sortie** | 21/21 invariants |
| T11 | Réglages boutique | **sortie** | 24/24 invariants |

**Les 77 routes sont natives.** Le domaine `admin/store` est clos : dix tranches, dix preuves scellées, 226 invariants vérifiés. T2 n'en couvre que 10 sur les 11
annoncées : `/admin/store/featured-products` lit une clé de configuration et
part en T8 avec les réglages boutique. T2 n'a demandé qu'**une** table au lieu
de deux, les deux tables source jumelles ayant été réunies sous un
discriminant d'emplacement.

T3 se révèle moitié moins large qu'annoncé : six de ses douze routes sont
portées par `ProductSpecificationController`, autorisées par
`admin_store_edit_product`, et manipulent la fiche d'un produit. Elles partent
en T8. Ses huit tables sont en revanche toutes créées, les trois tables de
sélection servant de cible aux protections.

T6 ajoute une correction que Laravel n'avait pas : la note et le nombre d'avis
affichés en vitrine suivent désormais la modération, par un déclencheur. Son
action « répondre » reste à faire : une réponse est une ligne de la table
polymorphe `content.comments`, qui appartient à la tranche `admin/comments`.

T10 est la seule tranche en lecture seule du lot : l'écran des vendeurs
n'écrit rien, car un compte s'administre depuis `admin/users`. Sa preuve porte
donc ailleurs — sur l'exactitude des agrégats, réconciliés contre une requête
de référence écrite autrement (agrégation groupée contre sous-requêtes
corrélées), et sur le fait qu'une lecture ne laisse ni audit ni sortie
d'outbox. Elle corrige au passage deux approximations de Laravel : le net d'un
vendeur excluait mal les ventes remboursées, désormais comptées à part, et un
compte sans produit pouvait apparaître dans la liste. Ses deux routes natives
(`store-sellers` et `store-sellers/filter-options`) couvrent l'unique route
historique : la seconde n'existait pas, Laravel chargeant tous les rôles et
tous les groupes de la base dans ses listes déroulantes, y compris ceux
qu'aucun vendeur ne porte.

T7 corrige deux défauts de la source, l'un financier et l'autre
d'autorisation. Le premier : « une seule remise active par produit » n'était
vérifié qu'à la création, jamais à la mise à jour, de sorte que deux remises
actives pouvaient se chevaucher et que la vitrine en appliquait une au hasard,
celle que `first()` ramenait. La cible rend l'invariant déclaratif par une
contrainte d'exclusion `EXCLUDE USING gist` restreinte aux remises actives :
création et modification sont couvertes par la même règle, et PostgreSQL la
fait respecter sous concurrence. Le second : la mise à jour était gardée par
`admin_store_discounts_create` et le formulaire d'édition par
`admin_product_discount_edit`, une permission d'un autre domaine, alors que
`admin_store_discounts_edit` existe — un compte qui ne pouvait que créer
pouvait modifier n'importe quelle remise. T7 ajoute aussi une colonne
`product_discount_id` sur `commerce.order_items`, sans quoi le plafond
d'utilisations de la source n'était pas calculable, et refuse de supprimer une
remise déjà consommée par une vente.

T8 absorbe T5 et les six routes que T3 lui avait laissées, soit 25 routes
historiques rendues par **15 opérations natives**. Elle corrige trois défauts
de la source. D'abord une autorisation : `update` était gardée par
`admin_store_delete_product`, de sorte que modifier une fiche exigeait le droit
de la supprimer, et que ce droit suffisait à tout réécrire. Ensuite les tris :
`sales_*`, `income_*` et `inventory_*` joignaient `product_orders` en jointure
interne, donc choisir un tri masquait silencieusement tout produit jamais
vendu ; la cible calcule ces agrégats par sous-requêtes corrélées, de sorte
qu'un tri ordonne sans jamais filtrer. Enfin la commission : la source rangeait
un pourcentage et un montant fixe dans la même colonne entière, le
`commission_type` seul disant comment la lire ; la cible sépare
`commission_basis_points` et `commission_fixed_minor`, et la base interdit de
renseigner les deux.

T8 supprime aussi trois mutations GET — `approve`, `reject`, `unpublish` —
remplacées par un seul `PATCH .../status` versionné qui trace son auteur et sa
note. Publier exige désormais une fiche vendable : catégorie, prix, contenu et
vignette. Laravel approuvait n'importe quelle fiche, même vide.

Deux corrections d'inventaire. `related_products` n'appartient pas à T8 :
c'est une relation du modèle `Product`, qu'aucune route d'administration
n'écrit, donc elle suivra la fonctionnalité de vitrine qui l'affiche. Et
`/admin/store/settings`, `/admin/store/settings` en écriture et
`/admin/store/featured-products` ne relèvent pas des produits : ce sont trois
clés de configuration, qui forment **T11** dans le domaine de la
configuration.

T9 ferme le domaine sur sa route la plus mal faite : le remboursement était
une **mutation GET** (`/admin/store/orders/{id}/refund`), sans garde contre le
second appel. Deux requêtes remboursaient deux fois, et un préchargement de
lien pouvait rembourser tout seul. La source ne vérifiait pas non plus que la
vente n'était pas déjà remboursée.

La cible en fait un `POST` idempotent, et pose au grand livre le miroir exact
de la seule ligne remboursée : crédit de la trésorerie du total de la ligne,
débit du payable vendeur de son net, de la commission de sa part et de la taxe
de la sienne. La transaction de capture reste postée — on contre-balance, on ne
réécrit pas. L'écriture vit dans le paquet `commerce`, avec le grand livre :
`storeorders` ne fait que l'exposer, l'autorité financière ne se déléguant pas.

Trois unicités de `commerce.refunds` encodaient « un remboursement par
commande » — `order_id`, `original_transaction_id`, `payment_attempt_id` —
vrai tant que seul le remboursement hors ligne existait. La source, elle,
remboursait **une ligne**. Les trois tombent, remplacées par une référence
unique par méthode, qui interdit de rembourser deux fois la même ligne, et par
un déclencheur qui borne la somme des remboursements au total de la commande,
quel que soit le chemin d'écriture.

T9 conserve aussi deux données que la cible aurait perdues : le code de suivi,
désormais tracé avec son auteur et sa date, et le message de l'acheteur au
vendeur, qui n'avait nulle part où aller.

T11 ferme le domaine. La source rangeait ses dix réglages dans une seule
valeur JSON d'une ligne de `settings`, dupliquée par langue : rien n'était
typé, un pourcentage et un booléen partageaient le même sac de chaînes, et une
clé mal orthographiée était silencieusement ignorée. Elle acceptait aussi
n'importe quelle chaîne comme URL de suivi — `javascript:` compris — une
boutique qui n'autorisait aucun type de produit, et une adresse facultative
jamais demandée.

La cible fait de chaque réglage une colonne typée et bornée, et exprime les
taux en **points de base**, comme partout ailleurs dans le schéma : 550 vaut
5,5 %, ce que la source ne pouvait pas stocker. Deux contraintes déclaratives
refusent une boutique qui ne vend rien et une adresse facultative jamais
demandée. Une clé inconnue reçoit un 422 au lieu d'être ignorée.

La mise en avant devient une étagère ordonnée, posée entière par un `PUT` :
seul un produit publié y entre — la source offrait tous les produits,
brouillons compris, de sorte qu'une vitrine pouvait mettre en avant un produit
invisible — et sa réorganisation est atomique, la contrainte d'unicité des
positions étant différable.

Écart de comportement commun aux cinq tranches : Laravel supprimait sans
regarder les dépendances. La cible refuse, avec `category_in_use`, qu'une
catégorie portant une sous-catégorie, un produit, une mise en avant, un
filtre ou une spécification soit supprimée ; avec `filter_in_use`, qu'une
option choisie par un produit soit retirée ; et avec `specification_in_use`,
qu'une valeur renseignée par un produit disparaisse.

## 8. Points de vigilance

- **Aucune mutation GET reproduite.** Treize anciennes routes doivent
  rediriger en 308 vers l'écran natif, jamais muter sur un GET.
- **Montants en unités mineures.** T7 porte des prix : entiers, devise figée,
  jamais de flottant.
- **Exports.** `orders/export` et `products/excel` produisent des fichiers :
  ils sortent de la requête HTTP si le volume le justifie, et ne doivent
  jamais exposer de donnée privée d'acheteur sans autorisation explicite.
- **`getProductOrder`, `getByCategoryId`, `getItem`, `search`.** Ce sont des
  points d'appel AJAX internes de l'interface Laravel. Ils ne survivront pas
  tels quels : ils deviennent des lectures du BFF Next, pas des routes
  publiques.
- **Spécifications à valeurs multiples.** La famille T3 compte sept tables
  dont deux niveaux de traduction et des valeurs multiples sélectionnées par
  produit. C'est la modélisation la plus lourde du lot : elle mérite son
  propre contrat OpenAPI avant toute migration.
