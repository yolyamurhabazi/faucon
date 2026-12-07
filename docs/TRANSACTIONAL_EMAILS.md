# Système d’e-mails transactionnels FAUCON TECH

## Architecture

Tous les e-mails applicatifs partagent le layout Blade `design_1.web.emails.layout`.
Les notifications métier passent par `TransactionalEmailService` et le registre
`EmailCategoryRegistry`. Le registre sélectionne automatiquement :

- le libellé et la couleur de catégorie ;
- le texte de sécurité ou de contexte ;
- le bouton et sa destination ;
- les informations importantes (cours, montant, résultat, code de billet, etc.) ;
- la version HTML responsive et la version texte brut.

Les catégories couvertes sont : compte, sécurité, formation, évaluation,
certification, finance, rendez-vous, commerce, carrière, projets, startups,
communauté, événements, récompenses, rappels, assistance, Recherche, messages,
administration et actualités.

## Annonces enrichies de découverte

Une première publication publique déclenche une annonce ciblée pour les offres
d’emploi, projets, startups et travaux de recherche. Une annonce peut contenir :

- une image intégrée au message, avec un visuel de remplacement si elle manque ;
- un résumé nettoyé et limité, les principales métadonnées et un bouton direct ;
- la typographie Montserrat du site, avec des polices de secours compatibles ;
- un lien signé permettant de désactiver uniquement la catégorie concernée.

Les destinataires proviennent des abonnements, connexions, alertes sauvegardées et
compétences pertinentes. L’auteur est exclu, tout comme les comptes bloqués ou
inactifs. La table `publication_email_deliveries` empêche un même événement d’être
envoyé deux fois au même destinataire.

## Priorité des contenus

1. Un modèle configuré dans **Administration → Paramètres → Notifications** reste prioritaire.
2. Si aucun modèle n’est configuré, un contenu bilingue sûr est généré depuis la clé métier.
3. Le type d’e-mail est toujours déterminé depuis la clé métier, même avec un modèle personnalisé.

Cette stratégie permet aux anciennes installations et aux bases sans modèles
administratifs d’envoyer quand même les certificats, rappels et notifications.

## Configuration

```dotenv
MAIL_NOTIFICATIONS_ENABLED=true
MAIL_VERIFICATION_ENABLED=true
MAIL_DISCOVERY_ENABLED=true
MAIL_CONTENT_ATTACHMENTS_ENABLED=true
MAIL_MAX_ATTACHMENT_KB=10240
MAIL_MAX_TOTAL_ATTACHMENT_KB=20480
MAIL_PUBLICATION_AUDIENCE_LIMIT=250
```

Les tests automatisés bloquent toujours les envois SMTP externes. En production,
`APP_URL` doit contenir le domaine HTTPS public afin que les boutons et liens signés
soient accessibles depuis tous les appareils.

## Sécurité

- expéditeur unique provenant de `MAIL_FROM_ADDRESS` et `MAIL_FROM_NAME` ;
- contenu HTML nettoyé avec HTML Purifier ;
- URLs limitées à HTTP/HTTPS ou aux chemins internes ;
- liens de confirmation et de désabonnement signés ;
- destinataires de masse jamais exposés en copie visible ;
- journal applicatif utilisant uniquement le hash de l’adresse destinataire ;
- version texte brut pour les clients qui bloquent le HTML ;
- pièces jointes limitées à cinq fichiers, à une liste blanche de formats et aux
  répertoires `public` ou `storage/app` de l’application ;
- aucun script, exécutable, HTML, SVG ou chemin extérieur au projet en pièce jointe ;
- limites individuelles et totales appliquées avant transmission au serveur SMTP ;
- aucune livraison SMTP pendant les tests.

## Parcours particuliers

- **Vérification d’adresse** : code visible et lien signé à durée limitée.
- **Mot de passe oublié** : lien unique avec expiration contrôlée en base.
- **Certificat** : lien sécurisé vers `panel/certificates/my-achievements` ; pas de pièce jointe lourde.
- **Recherche** : lien vers la recherche ou les filtres de l’alerte sauvegardée.
- **Support** : la dernière pièce jointe sûre est attachée ; une image est aussi
  prévisualisée dans le corps du message. Les autorisations du ticket restent
  contrôlées par l’application.
- **Découverte** : Emploi, Projet, Startup et Recherche utilisent les préférences
  séparées `new_jobs`, `new_projects`, `new_startups` et `new_research`.
- **Actualités** : envoi individualisé et lien de désabonnement signé.
- **Destinataire sans compte** : aucun bouton privé n’est affiché sans destination publique explicite.

## Exploitation

### Cible Go/PostgreSQL pendant la migration v3

Les nouveaux parcours d’identité Go publient `IdentityChallengeRequested`
dans `platform.outbox_events`. Le binaire `cmd/email-worker` déchiffre le code
uniquement en mémoire, vérifie l’intégrité de la destination, puis produit le
même langage visuel FAUCON TECH en texte brut et HTML. Les événements ne
contiennent jamais l’adresse, le code, le jeton ou le mot de passe.

Le worker est volontairement désactivé par défaut. Il exige
`LMS_SMTP_ENABLED=true`, STARTTLS ou TLS, et les variables `LMS_SMTP_*`
documentées dans `apps/backend/.env.example`. Les tentatives sont protégées par
un bail PostgreSQL, rejouées avec délai exponentiel et placées en échec terminal
après cinq tentatives. Un `Message-ID` stable limite les doublons côté
prestataire.

Exécution supervisée normale :

```bash
go run ./cmd/email-worker
```

Contrôle ponctuel d’un seul événement :

```bash
go run ./cmd/email-worker -once
```

Après une modification de configuration :

```bash
php artisan optimize:clear
```

Tests ciblés :

```bash
php artisan test --filter=TransactionalEmailSystemTest
php artisan test --filter=RichPublicationEmailTest
php artisan test --filter=AuthAccessExperienceTest
```
