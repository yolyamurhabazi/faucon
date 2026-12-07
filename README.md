# Faucon — Learn to Impact

**Faucon** est un environnement d’apprentissage et de développement professionnel conçu pour relier la formation à des résultats concrets. Il réunit, dans un même projet, des cours, des compétences, des travaux de recherche et des opportunités professionnelles.

> **En bref :** apprendre, pratiquer, démontrer ses compétences et trouver de nouvelles possibilités — sans perdre le lien entre ces étapes.

## Pourquoi ce projet ?

Dans de nombreux pays d’Afrique, des apprenants acquièrent des connaissances sans toujours disposer d’un moyen simple de montrer ce qu’ils savent faire, de trouver des opportunités adaptées ou de rencontrer les personnes qui peuvent les accompagner. Les travaux universitaires et les initiatives locales peuvent également manquer de visibilité au-delà de leur établissement ou de leur région.

Faucon veut contribuer à rapprocher **l’éducation, la recherche et le monde professionnel**. Le projet donne aux apprenants, aux enseignants, aux chercheurs, aux employeurs et aux entrepreneurs des espaces reliés entre eux, afin que la formation puisse conduire à des compétences démontrées, à des projets et à des perspectives d’avenir.

## À quoi sert Faucon ?

- **Apprendre :** accéder à des cours, suivre sa progression, réaliser des évaluations et conserver les certificats obtenus.
- **Montrer ses compétences :** construire un profil professionnel, présenter ses projets et réunir les preuves de son apprentissage.
- **Découvrir des opportunités :** consulter des emplois et des missions, et relier les besoins des recruteurs aux compétences recherchées.
- **Collaborer :** présenter des projets, trouver des collaborateurs et faire connaître des startups.
- **Partager la recherche :** déposer et découvrir des articles, mémoires, thèses, livres, rapports et autres productions scientifiques, avec leurs métadonnées et références.
- **Échanger :** utiliser les espaces de communication et de discussion prévus par les modules de la plateforme.

Les fonctionnalités disponibles dépendent de l’état d’avancement et de l’activation de chaque module. Faucon est en développement et en migration progressive : ce dépôt décrit le projet dans son état actuel, pas une promesse que chaque fonction est déjà ouverte à tous.

## Utilité visée en Afrique

Faucon est pensé pour soutenir des besoins importants dans les communautés éducatives africaines et francophones :

1. **Rendre les compétences plus visibles** grâce aux projets, certificats et réalisations que les apprenants peuvent présenter.
2. **Mieux relier les formations aux débouchés** en rapprochant les contenus d’apprentissage des besoins d’employeurs et de clients.
3. **Valoriser les recherches locales** et faciliter leur découverte par d’autres étudiants, enseignants, institutions et partenaires.
4. **Encourager l’entrepreneuriat et la collaboration** autour de projets et de startups, y compris au-delà d’un seul établissement.
5. **Réduire la fragmentation des parcours** en réunissant apprentissage, accompagnement, portfolio et possibilités professionnelles dans un même écosystème.

La priorité régionale est un objectif de conception, pas une affirmation que tous les pays, moyens de paiement ou contextes de connectivité sont déjà pris en charge. La couverture sera élargie et vérifiée progressivement avec les utilisateurs et partenaires locaux.

## Pour qui ?

- apprenants et étudiants qui souhaitent progresser et valoriser leurs réalisations ;
- enseignants et formateurs qui accompagnent des parcours d’apprentissage ;
- chercheurs et établissements qui souhaitent mieux diffuser leurs travaux ;
- employeurs et recruteurs qui recherchent des compétences ;
- freelances, équipes et startups qui veulent présenter leurs projets et trouver des collaborations.

## Principes du projet

- Un parcours cohérent entre apprentissage, pratique, preuves et opportunités.
- Des compétences et recommandations qui doivent rester compréhensibles et justifiables.
- Le respect de la confidentialité : les données privées ne doivent pas être exposées dans les profils ou publications publics.
- Une évolution progressive, avec tests et activation maîtrisée des nouveaux modules.
- Une attention particulière aux réalités éducatives, linguistiques et professionnelles africaines, sans limiter l’ambition du projet à une seule région.

## État et architecture

Le LMS historique est basé sur Laravel et reste notamment utilisé pour l’administration et certaines fonctions qui n’ont pas encore été migrées. Les nouvelles surfaces sont développées progressivement autour de Next.js et React, d’une API Go, de PostgreSQL et de Redis. Rust est réservé aux traitements de médias qui le nécessitent. Les deux environnements coexistent durant la migration, avec pour objectif de conserver une autorité d’écriture unique pour chaque domaine.

Les choix d’architecture, les preuves de migration et les décisions d’implémentation sont documentés sous [`docs/migration-v3/`](docs/migration-v3/). Le projet contient aussi des documents fonctionnels sur le [LMS et son intégration](INTEGRATION_REPORT.md), l’[écosystème professionnel](PROFESSIONAL_ECOSYSTEM.md) et le [dépôt de recherche](RESEARCH_REPOSITORY.md).

## Démarrage et configuration

Le dépôt contient plusieurs applications et services. Pour éviter une configuration trompeuse ou incomplète, consultez les guides du sous-projet concerné et les fichiers `.env.example` correspondants. Configurez les secrets localement, utilisez des bases de développement dédiées et ne publiez jamais de fichier `.env`, de clé de service ou de données réelles.

La modernisation étant en cours, les commandes de démarrage et les dépendances peuvent varier selon le parcours utilisé. Les versions et instructions propres à chaque composant sont indiquées dans ses manifestes (`composer.json`, `package.json`, `apps/backend/go.mod`) et dans la documentation associée.

## Données, sécurité et contribution

N’ajoutez pas au dépôt des comptes réels, exports de base de données, journaux contenant des données personnelles, identifiants d’accès, clés API ou fichiers de stockage privés. Utilisez des données de démonstration et signalez les problèmes de sécurité de manière responsable, sans publier d’informations exploitables dans une issue publique.

Les contributions et retours pédagogiques, scientifiques et professionnels sont les bienvenus. **Aucun fichier de licence n’est encore défini dans ce dépôt** : sa visibilité publique ne constitue donc pas, à elle seule, une autorisation de réutilisation ou de redistribution.

## Langues

Le français est la langue principale de cette présentation. Le projet vise également une expérience en anglais ; la disponibilité effective varie selon les modules.
