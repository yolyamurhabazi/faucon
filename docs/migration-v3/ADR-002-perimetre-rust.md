# ADR-002 — Périmètre de Rust dans la plateforme cible

**Statut :** accepté
**Date :** 2026-11-14
**Remplace :** la dernière conséquence de l'[ADR-001](./ADR-001-architecture-cible.md),
qui écartait Rust jusqu'à un profil de performance.

## Contexte

La cible demandée est **Go et Rust**. L'ADR-001 avait repoussé Rust sans lui
fixer de périmètre, ce qui revenait à ne jamais l'introduire. Dans le même
temps, le backend Go a atteint **99 462 lignes**, 45 modules, 331 opérations
`/api/v3` et une centaine de preuves scellées. Chaque porte validée repose sur
ce code.

Il faut donc une décision qui donne à Rust un périmètre réel et croissant, sans
détruire ce qui est déjà démontré.

## Décision

**Go reste l'autorité métier.** Règles, validations, autorisations,
transactions, outbox et audit restent en Go. Aucune ligne de logique métier
validée n'est réécrite en Rust : la réécrire invaliderait les preuves qui la
couvrent, sans rien apporter au produit.

**Rust prend le calcul.** Il est introduit comme **processus annexes** sur des
frontières explicites, pour les traitements liés au processeur, à la mémoire ou
à des formats binaires, où il apporte un gain mesurable et un modèle de
sûreté meilleur que Go.

Périmètre retenu, par ordre d'introduction :

1. **Pipeline médias et documents.** Dérivés d'images (produits, portfolios,
   couvertures, avatars), rendu PDF des factures, reçus, avoirs et certificats,
   reconnaissance réelle du type MIME et contrôle des téléversements. Décodage,
   redimensionnement, encodage et composition sont liés au processeur, isolables
   et durables. La tranche T9 des commandes boutique a besoin du rendu de
   facture : c'est le point d'entrée naturel.
2. **Indexation et classement de recherche.** Lorsque PostgreSQL Full Text
   atteindra ses limites, l'adaptateur de recherche pointera vers un moteur
   Rust plutôt que vers un service en Go.
3. **Vérifications de masse hors requête.** Réconciliation, recalcul de
   compteurs, contrôles d'intégrité sur de gros volumes.

## Règles de frontière

- Un composant Rust ne parle jamais le métier. Il reçoit un travail décrit, le
  calcule, rend un résultat vérifiable.
- La communication passe par l'**outbox PostgreSQL** et une table de travaux,
  plus le stockage objet. Jamais d'appel direct dans le chemin d'une requête
  HTTP utilisateur.
- Aucun composant Rust n'écrit dans une table métier. Go reste seul à écrire
  les faits.
- Aucune invariante financière ou contractuelle ne dépend d'un composant Rust.
  Son indisponibilité dégrade un rendu, jamais une transaction.
- Chaque composant Rust arrive avec sa preuve, au même format scellé que les
  tranches Go : `prove-*.ps1` et rapport JSON avec empreinte SHA-256.
- Un composant Rust qui ne démontre pas de gain mesuré face à la version Go est
  retiré.

## Conséquences

- l'espace de travail accueille un `apps/media` en Rust, avec son `Cargo.toml`
  et son propre pipeline de compilation ;
- le monolithe modulaire Go reste la cible de l'ADR-001 : Rust n'introduit pas
  de microservices métier ;
- la porte G7 gagne un critère : les processus Rust sont supervisés, bornés en
  mémoire et redémarrables sans perte de travail ;
- Laravel reste la référence fonctionnelle jusqu'à G8, sans changement.

## Alternatives rejetées

- **Réécrire le backend Go en Rust.** Détruirait 99 462 lignes validées et une
  centaine de preuves scellées, pour un produit identique.
- **Garder Rust hors du projet.** Ne répond pas à la cible demandée et laisse
  les traitements liés au processeur dans le même processus que les
  transactions.
- **Rust dans le chemin de requête.** Ajouterait une frontière réseau sur le
  parcours utilisateur sans gain démontré.
- **Deux autorités métier.** Deux implémentations des mêmes règles finissent
  toujours par divulguer deux comportements.
