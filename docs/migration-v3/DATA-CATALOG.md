# Catalogue de migration MySQL → PostgreSQL

> Rapport généré automatiquement. Une décision « review » doit être arbitrée avant migration ; aucune table n’est supprimée automatiquement.

- Généré le : `2026-09-23T12:15:33+00:00`
- Base source : `lms`
- Tables : **414**
- Comptages : **exacts**

## Répartition par décision

| Décision | Tables | Lignes |
|---|---:|---:|
| `archive` | 5 | 31 |
| `migrated` | 19 | 39 |
| `rebuild` | 6 | 538 |
| `transform` | 384 | 2057 |

## Répartition par domaine

| Domaine | Tables | Vague | Lignes |
|---|---:|---:|---:|
| `archive` | 5 | 8 | 31 |
| `commerce` | 99 | 5 | 67 |
| `community` | 44 | 6 | 4 |
| `configuration` | 19 | 7 | 28 |
| `content` | 43 | 6 | 22 |
| `identity` | 31 | 2 | 1499 |
| `lms` | 61 | 4 | 120 |
| `platform` | 7 | 0 | 538 |
| `professional` | 86 | 3 | 317 |
| `research` | 19 | 1 | 39 |

## Arbitrages requis

Aucune table non classée.

## Décisions matérialisées depuis la génération

- `reserve_meetings` est désormais transformée par la migration 84 vers
  `learning.meeting_bookings`. Les accès de séance sont chiffrés en AES-GCM,
  les montants sont stockés en unités mineures et les relations vers le
  créneau, l’apprenant et la vente sont vérifiées avant import. Le
  rapprochement courant confirme `0` ligne source et `0` ligne cible, sans
  donnée artificielle.
- `meetings` et `meeting_times` alimentent désormais le cycle natif de
  configuration protégé par la migration 85. Un formateur possède au plus un
  profil de rendez-vous, les créneaux exacts ne peuvent pas être dupliqués et
  une disponibilité référencée par une réservation ne peut pas être supprimée.
  Les contrôles de propriété, chevauchement, idempotence et audit sont appliqués
  par Go et prouvés sur PostgreSQL réel.
- `reserve_meetings` bénéficie depuis la migration 86 d’un cycle d’accès et de
  clôture natif. Les accès restent dans la charge AES-GCM de
  `learning.meeting_bookings`, leur consultation est auditée, et les nouveaux
  champs `access_configured_at`, `finished_at` et `finished_by` rendent les
  transitions explicites sans exposer le secret de séance.
- `meeting_packages` et `meeting_packages_sold` disposent depuis la migration
  87 d’un domaine PostgreSQL normalisé : traductions, montants mineurs,
  propriété formateur, achats et séances. Les deux tables source sont vides
  dans l’extraction courante ; aucune ligne artificielle n’est créée. Les accès
  des futures séances sont réservés à une charge chiffrée et la suppression
  d’une offre déjà vendue est bloquée par la base et par le service Go. Les
  espaces vendus et achetés interrogent désormais cette source PostgreSQL avec
  une portée stricte vendeur/acheteur, des états dérivés des séances et des
  compteurs agrégés sans coordonnées privées du participant. La planification,
  l’accès externe chiffré AES-GCM et la clôture sont gérés nativement ; chaque
  mutation est idempotente et chaque lecture du secret est auditée.
- la migration 88 rattache désormais un forfait de rendez-vous aux lignes
  `commerce.cart_items`, `commerce.order_items` et `commerce.sales`, avec des
  contraintes exclusives, des index et une classe fiscale dédiés. Les achats
  payants passent par le registre financier existant ; la capture crée la vente
  pédagogique et ses séances atomiquement, tandis qu’un remboursement expire
  la vente et annule les séances non terminées. Les activations gratuites
  restent un flux transactionnel distinct et idempotent, sans écriture
  artificielle de paiement.
- la migration 89 rattache chaque réservation publique payante aux mêmes
  registres `commerce.cart_items`, `commerce.order_items` et
  `commerce.sales`, au moyen d’une relation exclusive
  `meeting_booking_id`. `learning.meeting_bookings.checkout_expires_at`
  matérialise la retenue temporaire du créneau : elle est libérée après échec
  ou refus du paiement et devient une réservation durable seulement après la
  vente. Les remboursements annulent les séances non terminées tout en
  conservant l’historique financier et les événements d’audit.
- les tables source `become_instructors` et `registration_packages` sont
  désormais matérialisées par la migration 90 dans le domaine
  `identity.instructor_applications`. Les domaines d’expertise référencent le
  catalogue pédagogique normalisé et les documents d’identité ou de
  qualification sont stockés hors du répertoire Web avec checksum, état
  antivirus et suppression logique. L’extraction courante contient zéro
  candidature et zéro forfait actif ; la migration n’invente donc aucune
  ligne. Les futurs dossiers sont soumis par un flux Go propriétaire,
  idempotent, audité et verrouillé pendant la modération.
- les tables source `pages`, `page_translations`, `landings`,
  `landing_translations`, `landing_components`,
  `landing_component_translations` et `landing_builder_components` sont
  matérialisées par la migration 91 dans le schéma `content`. L’extraction
  active contient **0 page générique**, mais **1 landing publiée avec 3
  composants traduits**. Les identifiants deviennent des UUID déterministes,
  l’ordre et l’état de chaque composant sont normalisés, tandis que les charges
  de configuration restent en `jsonb` objet pour conserver exactement les
  médias et libellés du constructeur sans exécuter de HTML arbitraire.
- les tables source `settings`, `setting_translations`,
  `theme_colors_fonts`, `theme_headers_footers`,
  `theme_header_footer_translations` et `themes` sont matérialisées par la
  migration 92 dans le schéma `configuration`. L’extraction active contient
  exactement **10 réglages, 10 traductions, 2 ressources de thème, 2
  structures, 2 traductions de structure et 1 thème** lié à la landing
  `faucon-tech-home`. L’API publique n’expose qu’une projection explicitement
  autorisée ; la clé du réglage mobile, les coordonnées administratives et les
  autres valeurs privées restent absentes du contrat public.
- la migration 93 n’importe aucune nouvelle donnée métier. Elle ajoute
  `configuration.revisions`, une ligne technique de verrouillage optimiste qui
  versionne les modifications administratives du contrat public. Les valeurs
  restent stockées dans les tables normalisées de la migration 92 ; seules les
  clés publiques explicitement autorisées peuvent être modifiées, et les clés
  privées historiques sont préservées sans être renvoyées au navigateur.
- la migration 94 n’importe aucune nouvelle donnée métier. Elle ajoute
  `identity.accounts.administration_version`, initialisée à `1`, pour protéger
  les mutations administratives concurrentes, ainsi que des index de tri et de
  recherche sur l’état, la date, le nom et l’e-mail. Les credentials, secrets
  de session et documents privés restent dans leurs tables dédiées et ne font
  pas partie de la projection d’administration des comptes.
- la gestion native des suspensions réutilise strictement les colonnes
  importées `identity.accounts.banned`, `banned_from` et `banned_until` :
  aucune table ni suspension artificielle n’est ajoutée. Toute modification
  incrémente `administration_version` et `auth_version`, révoque les sessions
  actives et ne consigne dans l’audit que l’état et la période, jamais une
  coordonnée privée.
- la migration 95 n’importe aucune nouvelle donnée métier. Elle ajoute
  `identity.roles.administration_version` et `is_system`, puis marque `admin`,
  `organization`, `teacher` et `user` comme rôles système. Trois séquences
  négatives réservent les nouveaux identifiants techniques des rôles,
  traductions et attributions natives sans collision avec les identifiants
  MySQL positifs. Le catalogue des 683 permissions reste inchangé et aucune
  attribution historique n’est fabriquée.
- l’attribution native des rôles ne nécessite aucune table supplémentaire : elle
  réutilise la relation normalisée `identity.account_roles` et son index unique
  garantissant un seul rôle principal. Toute modification effective invalide
  les credentials par `auth_version`, tandis que les codes de rôles et
  identifiants publics seulement sont consignés dans l’audit ; aucune donnée
  personnelle ni permission calculée n’est copiée dans l’outbox.
- la migration 96 n’importe aucune donnée métier car les tables MySQL `groups`,
  `group_users`, `groups_registration_packages` et `user_commissions` ont toutes
  **0 ligne** dans l’extraction active. Elle crée les agrégats normalisés
  `identity.account_groups`, `identity.account_group_members`,
  `identity.account_group_commissions` et `identity.account_group_quotas`.
  L’unicité de `account_id` garantit l’appartenance à un seul groupe ; des
  séquences négatives isolent les futurs identifiants techniques des clés MySQL
  historiques sans fabriquer de ligne source.
- la migration 97 transforme les **19 lignes** de `user_login_histories` en une
  archive de sécurité immuable. Les liens vers les comptes sont préservés, ainsi
  que navigateur, appareil, système, pays, ville et horodatages lorsqu’ils sont
  présents. Les identifiants de session et adresses IP sont remplacés pendant la
  migration par des empreintes SHA-256 ; la géolocalisation brute n’est pas
  reprise. Les sessions natives restent dans `identity.sessions` après leur
  révocation ou expiration afin de former l’historique autoritatif futur.
- la migration 98 crée `identity.account_deletion_requests` pour remplacer le
  workflow Laravel de suppression de compte. La source active
  `delete_account_requests` contient **0 ligne** ; la migration l’affirme
  explicitement au lieu de fabriquer des demandes. Les décisions sont
  versionnées et auditables. Une approbation désactive l’accès et révoque les
  sessions, tout en conservant les écritures financières et d’audit soumises à
  conservation légale.
- la migration 99 crée `identity.ip_restrictions`. La table MySQL
  `ip_restrictions` contient **0 ligne** et la migration l’affirme explicitement.
  Les nouvelles règles utilisent des colonnes PostgreSQL `inet`/`cidr` ou un
  code pays ISO à deux lettres, une version d’administration et un auteur. Une
  adresse ou un réseau n’est jamais copié dans l’outbox ; le moteur Go conserve
  seulement son instantané compilé en mémoire et combine toutes les règles par
  une sémantique de blocage cumulative.
- le provisionnement administratif natif ne crée pas de table parallèle : il
  écrit atomiquement dans `identity.accounts`, `identity.account_credentials`,
  `identity.account_roles`, `identity.account_profiles`,
  `identity.account_preferences` et, lorsqu’il est sélectionné,
  `identity.account_group_members`. Les secrets sont limités à la table de
  credentials révoquée à `PUBLIC`; l’audit et l’outbox ne reçoivent que l’UUID,
  l’état et les codes de rôles non secrets.
- l’édition administrative native réutilise les mêmes agrégats. Elle modifie
  `identity.accounts`, `identity.account_preferences` et l’appartenance unique
  dans `identity.account_group_members` sous verrou de version. Tout changement
  d’identifiant de connexion incrémente `account_credentials.auth_version` ; un
  changement d’e-mail ou de mobile retire aussi `contact_verified`. L’audit ne
  conserve que des indicateurs booléens de champs modifiés, jamais le nom, les
  coordonnées, la devise, le fuseau ni le groupe sélectionné.
- la modération native des candidatures formateur réutilise
  `identity.instructor_applications`, `identity.instructor_application_occupations`
  et `identity.instructor_application_files`. La migration 100 ajoute seulement
  `administration_version` et un index de file. Les fichiers restent hors base
  sous stockage privé ; l’API administrative n’expose jamais `storage_path` ni
  `storage_disk`. Une acceptation écrit le rôle demandé dans
  `identity.account_roles`, invalide les anciennes sessions et conserve le
  motif uniquement dans la candidature et la notification privée, pas dans
  l’audit ni l’outbox.
- les tables MySQL `badges` et `badge_translations` contiennent **0 ligne** dans
  la source active. La migration 101 crée donc sans donnée artificielle
  `identity.badge_definitions`, ses traductions et `identity.account_badges`.
  Les dix types historiques sont contraints par la base, les paliers sont
  uniques par type et les attributions empêchent la suppression d’une preuve
  déjà délivrée. Les mutations administratives utilisent une version optimiste
  et ne copient aucun texte ni chemin d’image dans l’outbox. L’attribution et le
  retrait manuel passent désormais par `identity.account_badges`, avec unicité
  compte/badge, idempotence, audit, événements techniques minimaux et une
  notification privée au destinataire lors de l’attribution.
- les tables MySQL `product_badges`, `product_badge_translations` et
  `product_badge_contents` contiennent également **0 ligne**. La migration 102
  crée donc dans `commerce` les définitions visuelles traduisibles et les
  associations polymorphes contrôlées sans inventer de contenu. Chaque cible
  est validée dans sa table native (`learning.courses`, `learning.bundles`,
  `commerce.products`, `community.blog_posts`, `learning.upcoming_courses` ou
  `community.events`) avant écriture. Les périodes, couleurs et versions sont
  contraintes en base ; audit et outbox ne recopient aucun libellé, icône ou
  couleur.
- la migration 103 n’importe aucune donnée géographique supplémentaire : la
  projection PostgreSQL `platform.regions` issue de la source active contient
  **0 ligne**. Elle ajoute seulement `administration_version`, `created_by`,
  `updated_at` et un index de recherche afin de rendre l’agrégat administrable
  nativement. Les relations pays → province → ville → district restent
  protégées par leurs clés étrangères ; les mutations valident toute la chaîne,
  utilisent une version optimiste et ne placent dans l’audit/outbox que l’UUID
  public et le type, jamais le titre ni les coordonnées.
- la migration 104 conserve intégralement les **1 catégorie**, **1 traduction**
  et **2 relations de cours** déjà présentes dans `learning`. Elle réserve des
  séquences négatives aux nouvelles catégories et traductions natives, ajoute
  seulement une version d’administration et un créateur, et limite la
  hiérarchie à deux niveaux dans le service Go. Les suppressions comptent les
  dépendances dans `learning.courses`, `learning.bundles`,
  `learning.upcoming_courses`, `community.events` et
  `identity.instructor_application_occupations` et, depuis la migration 105,
  `learning.course_filters`. L’audit et l’outbox ne
  contiennent ni titre, slug, SEO, icône ni chemin d’image.
- les tables MySQL `filters`, `filter_translations`, `filter_options`,
  `filter_option_translations`, `webinar_filter_option`,
  `bundle_filter_option`, `event_filter_options` et
  `upcoming_course_filter_option` contiennent toutes **0 ligne**. La migration
  105 crée donc sans donnée artificielle `learning.course_filters`, ses
  traductions, ses options traduites et les relations typées vers cours,
  bundles et cours à venir ; `community.event_filter_options` reçoit une clé
  native facultative. Les identifiants historiques négatifs évitent toute
  collision future. La version optimiste, les contraintes différables d’ordre
  et les clés étrangères empêchent doublons, suppressions d’options utilisées
  et incohérences pendant un réordonnancement. L’audit/outbox ne contient que
  l’UUID public et le nombre d’options.
- la table MySQL `tags` contient exactement **0 ligne** dans l’extraction
  active. La migration 106 crée donc sans donnée artificielle `content.tags`
  et remplace ses cinq colonnes polymorphes historiques par les relations
  typées `content.course_tags`, `content.bundle_tags`,
  `content.upcoming_course_tags`, `content.event_tags` et `content.job_tags`.
  Les futurs identifiants historiques sont négatifs, les modifications utilisent
  une version optimiste et les clés étrangères interdisent la suppression d’un
  tag utilisé. L’audit/outbox ne contient que l’UUID public et le compteur
  d’usage, jamais le titre.

## Tables à risque élevé

| Table | Domaine | Décision | Lignes | Risques |
|---|---|---|---:|---|
| `password_resets` | `platform` | `rebuild` | 1 | no_primary_key, authentication_secret, personal_data |
| `user_firebase_sessions` | `platform` | `rebuild` | 0 | authentication_secret, personal_data |
| `users` | `identity` | `transform` | 7 | authentication_secret, personal_data, financial, polymorphic_relation, soft_deletes |
| `verifications` | `identity` | `transform` | 3 | personal_data |
| `user_bank_specification_translations` | `identity` | `transform` | 0 | financial |
| `user_bank_specifications` | `identity` | `transform` | 0 | financial |
| `user_bank_translations` | `identity` | `transform` | 0 | financial |
| `user_banks` | `identity` | `transform` | 0 | financial |
| `user_commissions` | `identity` | `transform` | 0 | financial |
| `user_selected_bank_specifications` | `identity` | `transform` | 0 | financial |
| `user_selected_banks` | `identity` | `transform` | 0 | financial |
| `users_zoom_api` | `identity` | `transform` | 0 | authentication_secret |
| `freelance_missions` | `professional` | `transform` | 1 | financial, polymorphic_relation, soft_deletes |
| `freelance_service_packages` | `professional` | `transform` | 1 | financial, complex_payload |
| `impact_goals` | `professional` | `transform` | 1 | financial, complex_payload, polymorphic_relation |
| `impact_paths` | `professional` | `transform` | 1 | financial, complex_payload |
| `jobs` | `professional` | `transform` | 1 | financial, polymorphic_relation |
| `professional_connections` | `professional` | `transform` | 1 | personal_data |
| `professional_profiles` | `professional` | `transform` | 1 | financial, complex_payload |
| `freelance_contracts` | `professional` | `transform` | 0 | financial, soft_deletes |
| `freelance_milestones` | `professional` | `transform` | 0 | financial |
| `freelance_proposals` | `professional` | `transform` | 0 | financial |
| `webinars` | `lms` | `transform` | 2 | financial, soft_deletes |
| `sessions` | `lms` | `transform` | 1 | authentication_secret, soft_deletes |
| `meeting_packages` | `lms` | `transform` | 0 | financial, polymorphic_relation |
| `meeting_packages_sold` | `lms` | `transform` | 0 | financial |
| `meetings` | `lms` | `transform` | 0 | financial |
| `reserve_meetings` | `lms` | `transform` | 0 | authentication_secret, financial, polymorphic_relation |
| `upcoming_courses` | `lms` | `transform` | 0 | financial |
| `waitlists` | `lms` | `transform` | 0 | personal_data |
| `payment_channels` | `commerce` | `transform` | 44 | financial |
| `products` | `commerce` | `transform` | 4 | financial, polymorphic_relation |
| `sales` | `commerce` | `transform` | 2 | financial |
| `abandoned_cart_rules` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `accounting` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `bundles` | `commerce` | `transform` | 0 | financial |
| `cashback_rules` | `commerce` | `transform` | 0 | financial |
| `currencies` | `commerce` | `transform` | 0 | financial |
| `discounts` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `gifts` | `commerce` | `transform` | 0 | personal_data |
| `installment_order_attachments` | `commerce` | `transform` | 0 | financial |
| `installment_order_payments` | `commerce` | `transform` | 0 | financial |
| `installment_orders` | `commerce` | `transform` | 0 | financial |
| `installment_steps` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `jazzcash_transactions` | `commerce` | `transform` | 0 | financial, complex_payload |
| `marketplace_payment_ledger` | `commerce` | `transform` | 0 | financial, complex_payload |
| `offline_bank_specification_translations` | `commerce` | `transform` | 0 | financial |
| `offline_bank_specifications` | `commerce` | `transform` | 0 | financial |
| `offline_bank_translations` | `commerce` | `transform` | 0 | financial |
| `offline_banks` | `commerce` | `transform` | 0 | financial |
| `offline_payments` | `commerce` | `transform` | 0 | financial |
| `order_items` | `commerce` | `transform` | 0 | financial |
| `orders` | `commerce` | `transform` | 0 | financial |
| `payku_payments` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `payku_transactions` | `commerce` | `transform` | 0 | personal_data, financial |
| `payment_provider_coverages` | `commerce` | `transform` | 0 | financial, complex_payload |
| `payment_webhook_events` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `payouts` | `commerce` | `transform` | 0 | financial |
| `payu_transactions` | `commerce` | `transform` | 0 | financial, polymorphic_relation, soft_deletes |
| `product_orders` | `commerce` | `transform` | 0 | financial |
| `registration_packages` | `commerce` | `transform` | 0 | financial |
| `rewards_accounting` | `commerce` | `transform` | 0 | financial |
| `sales_log` | `commerce` | `transform` | 0 | financial |
| `selected_installment_steps` | `commerce` | `transform` | 0 | financial, polymorphic_relation |
| `subscribes` | `commerce` | `transform` | 0 | financial |
| `contacts` | `community` | `transform` | 0 | personal_data |
| `event_tickets` | `community` | `transform` | 0 | financial |
| `event_tickets_sold` | `community` | `transform` | 0 | financial |
| `newsletters` | `community` | `transform` | 0 | personal_data |
| `promotions` | `content` | `transform` | 0 | financial |
| `purchase_notifications` | `content` | `transform` | 0 | financial |
| `specific_locations` | `configuration` | `transform` | 0 | personal_data, polymorphic_relation |
| `user_login_histories` | `archive` | `archive` | 19 | personal_data, polymorphic_relation |
| `newsletters_history` | `archive` | `archive` | 0 | personal_data |

Le détail complet des colonnes, index et clés étrangères est dans [`data-catalog.mysql.json`](./data-catalog.mysql.json).
