# Réseau social professionnel

## Fonctionnalités livrées

- Fil public Blade sur `/network`, avec vues Pour vous, Abonnements, Récent et Vidéos.
- Brouillons privés, programmation, publications personnelles/startup/projet, hashtags, mentions, compétences, sondages et médias.
- Réactions, commentaires à deux niveaux, réactions aux commentaires, favoris, reposts, partage, suivi, blocage et signalement en AJAX.
- Pagination par curseur, défilement infini, History API et fonctionnement HTML classique sans JavaScript.
- Vidéo MP4 locale en développement et HLS multi-qualité lorsque FFmpeg est disponible.
- Pusher Channels ou Soketi, avec polling incrémental automatique en secours.
- API `/api/v2`, statistiques auteur et administration, métriques pseudonymisées et commandes de maintenance.

## Développement Laragon

```powershell
php artisan serve
php artisan queue:work --queue=social-default,media-scan,media-transcode,social-notifications,social-analytics
```

Sans FFmpeg, les MP4 validés restent lisibles directement. Installer `ffmpeg` et `ffprobe`, puis définir au besoin `FFMPEG_PATH` et `FFPROBE_PATH` pour activer HLS.

La connexion locale utilise le polling lorsque `BROADCAST_DRIVER` n'est pas défini. Le réseau reste entièrement utilisable dans cet état.

## Pusher Channels ou Soketi

```dotenv
BROADCAST_DRIVER=pusher
PUSHER_APP_ID=app-id
PUSHER_APP_KEY=app-key
PUSHER_APP_SECRET=app-secret
PUSHER_APP_CLUSTER=mt1
PUSHER_HOST=127.0.0.1
PUSHER_PORT=6001
PUSHER_SCHEME=http
```

Pour Pusher hébergé, omettre `PUSHER_HOST` et utiliser le cluster fourni. Pour Soketi, utiliser l'hôte, le port et le schéma du serveur. Après une modification de configuration :

```powershell
php artisan optimize:clear
```

## Production

- `QUEUE_CONNECTION=redis` et workers supervisés par file.
- stockage S3-compatible configuré via le disque social ; CDN devant les médias publics ; URLs autorisées pour les médias privés.
- FFmpeg/ffprobe et antivirus configurés avant d'autoriser la vidéo HLS.
- planificateur Laravel exécuté chaque minute pour les publications programmées et agrégations.
- Pusher/Soketi surveillé ; le client revient automatiquement au polling toutes les 15 secondes en cas de panne.

## Commandes d'exploitation

```powershell
php artisan social:publish-scheduled
php artisan social:aggregate-metrics
php artisan social:repair-counters
php artisan social:prune-analytics
```

Les compteurs matérialisés sont réparables depuis leurs tables sources. Les événements analytiques bruts sont pseudonymisés et leur rétention est configurable dans l'administration.

## Vérification

```powershell
php artisan migrate --force
php artisan test
npm run production
```

Les feature flags sont `ajax_foundation`, `social_feed_v2`, `social_video` et `social_realtime`. Les anciennes visites de `/panel/professional/feed` sont redirigées vers `/network`.
