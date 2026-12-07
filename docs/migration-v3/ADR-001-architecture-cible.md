# ADR-001 — Architecture cible de la plateforme

**Statut :** accepté  
**Date :** 2026-09-22

## Contexte

Le produit Laravel existant regroupe le LMS, l'écosystème professionnel, la
recherche, le réseau social, la messagerie et le commerce. La cible demandée
est une migration intégrale, et non l'ajout de quelques services isolés.

## Décision

Construire un backend Go sous forme de monolithe modulaire, un frontend Next.js
App Router et une base PostgreSQL. Redis sera utilisé pour le cache, les
verrous, les files non financières, la présence et la diffusion temps réel.

Les modules seront séparés par des frontières métier et non par des répertoires
techniques globaux. Une extraction en service indépendant ne sera autorisée
qu'après mesure d'un besoin de déploiement ou de montée en charge autonome.

## Conséquences

- l'ancien code Laravel reste disponible comme oracle de comportement ;
- l'API v2 continue de fonctionner pendant la transition ;
- la nouvelle API est exposée sous `/api/v3` ;
- aucun accès direct à PostgreSQL n'est autorisé depuis Next.js ;
- la migration des paiements intervient après les domaines non financiers ;
- Rust n'est introduit que pour un traitement spécialisé justifié par des
  profils de performance.

## Alternatives rejetées

- réécriture simultanée de tous les modules ;
- microservices dès le premier jour ;
- Next.js comme unique backend métier ;
- Redis comme source de vérité ;
- partage permanent de la base entre Laravel et Go.
