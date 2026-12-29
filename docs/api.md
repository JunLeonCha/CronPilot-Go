# Utiliser l’API CronPilot

L’interface locale et son proxy API sont disponibles sur `http://localhost:5173`. L’API Go écoute aussi sur `http://localhost:8080` ; la base REST est `/api/v1`. Toutes les dates sont en UTC au format RFC 3339. Les exemples ci-dessous utilisent `curl` ; sous Windows, employer `curl.exe` pour éviter l’alias PowerShell.

## Session et espace de travail

Chaque inscription crée un utilisateur administrateur et son espace privé. Le MVP ne propose ni invitation, ni changement d’espace, ni administration des membres. Le modèle et les contrôles backend distinguent les rôles `admin` et `developer` ; le rôle administrateur est requis pour autoriser un domaine et supprimer une tâche. Un développeur peut créer et modifier les tâches et consulter leur historique.

```bash
curl -c cookies.txt --json '{"email":"alice@example.com","password":"A-long-local-password-2026!","workspaceName":"Mon équipe"}' http://localhost:5173/api/v1/auth/register

# Après une inscription, la session est déjà ouverte. Pour se reconnecter :
curl -c cookies.txt --json '{"email":"alice@example.com","password":"A-long-local-password-2026!"}' http://localhost:5173/api/v1/auth/login

curl -b cookies.txt http://localhost:5173/api/v1/auth/me
```

Les trois réponses contiennent `{ "user": { ... }, "demo": true|false }`. La session dure 24 heures. Le navigateur conserve un cookie `HttpOnly`, `SameSite=Strict`, `Secure` lorsque `COOKIE_SECURE=true`. Le jeton aléatoire est haché avant stockage serveur ; le mot de passe utilise bcrypt. Le fichier `cookies.txt` de cet exemple contient un jeton sensible : ne pas le versionner, le partager ou le conserver après usage.

```bash
curl -b cookies.txt -X POST http://localhost:5173/api/v1/auth/logout
```

La déconnexion renvoie `204` et révoque la session serveur. Le compte de démonstration est `demo@cronpilot.local`, mot de passe `CronPilot-Demo-2026!`, uniquement lorsque `DEMO_MODE=true`. Son adresse est réservée et ne peut pas être inscrite manuellement. Lorsque le mode démonstration est désactivé, sa connexion et ses anciennes sessions sont refusées. Les données et réponses de `demo.cronpilot.test` sont synthétiques ; aucun appel réseau n’est effectué vers ce domaine réservé. Les autres domaines passent par les contrôles réseau réels, même en mode démonstration.

## Autoriser un domaine

```bash
curl -b cookies.txt --json '{"hostname":"api.votre-domaine.fr"}' http://localhost:5173/api/v1/domains/challenge
```

La réponse est un objet domaine contenant `id`, `hostname`, `token`, `verifiedAt` et `createdAt`. Pour prouver le contrôle, publier exactement le `token` retourné dans l’un des emplacements suivants :

- Un enregistrement TXT `_cronpilot.api.votre-domaine.fr`.
- Un fichier `https://api.votre-domaine.fr/.well-known/cronpilot-verification`, qui renvoie `200` et le token en texte brut.

```bash
curl -b cookies.txt --json '{"method":"dns"}' http://localhost:5173/api/v1/domains/IDENTIFIANT_DOMAINE/verify
# Pour le fichier HTTPS, remplacer dns par https.
curl -b cookies.txt http://localhost:5173/api/v1/domains
```

La vérification renvoie l’objet domaine avec `verifiedAt` renseigné. La liste utilise `{ "items": [] }`. Un domaine autorise uniquement son hostname exact, pas ses sous-domaines. Un espace contient au maximum 100 domaines.

## Créer et modifier une tâche

```bash
curl -b cookies.txt --json '{"domainId":"IDENTIFIANT_DOMAINE","name":"Vérification de disponibilité","url":"https://api.votre-domaine.fr/health","method":"GET","intervalSeconds":300,"paused":false}' http://localhost:5173/api/v1/schedules

curl -b cookies.txt http://localhost:5173/api/v1/schedules

curl -b cookies.txt -X PATCH --json '{"paused":true}' http://localhost:5173/api/v1/schedules/IDENTIFIANT_TACHE
curl -b cookies.txt -X PATCH --json '{"paused":false,"intervalSeconds":900}' http://localhost:5173/api/v1/schedules/IDENTIFIANT_TACHE
```

Les méthodes sont `GET` et `POST`, sans payload ni en-tête secret personnalisable. Les intervalles possibles sont `300`, `900`, `3600` et `86400` secondes. Les prochaines échéances sont alignées sur les bornes UTC. Une réactivation reprend à la prochaine borne future ; elle ne rattrape pas les créneaux passés en pause. Une modification concurrente avec le scheduler peut renvoyer `409` : relire la tâche avant de réessayer.

La création et la modification renvoient directement la tâche. La liste utilise `{ "items": [] }` et contient au maximum 20 tâches. Le champ de sortie `version` permet d’observer les mises à jour ; ne pas le transmettre au PATCH, qui accepte uniquement les champs modifiables. Les écritures simultanées sont protégées par la version lue par le cas d’utilisation.

## Déclencher et investiguer

```bash
curl -b cookies.txt -X POST http://localhost:5173/api/v1/schedules/IDENTIFIANT_TACHE/run-now
curl -b cookies.txt 'http://localhost:5173/api/v1/executions?page=1&pageSize=20&status=FAILED'
curl -b cookies.txt 'http://localhost:5173/api/v1/executions?scheduleId=IDENTIFIANT_TACHE&page=1&pageSize=20'
curl -b cookies.txt http://localhost:5173/api/v1/executions/IDENTIFIANT_EXECUTION
curl -b cookies.txt http://localhost:5173/api/v1/executions/IDENTIFIANT_EXECUTION/attempts
curl -b cookies.txt http://localhost:5173/api/v1/overview
```

Le déclenchement renvoie `202` et l’occurrence créée. Une tâche en pause refuse ce déclenchement avec `409`. La limite de 100 occurrences sur une heure glissante s’applique aux créations manuelles et planifiées, avec contrôle transactionnel par espace.

L’historique utilise `{ "items": [], "page": 1, "pageSize": 20, "total": 0 }`. `pageSize` est compris entre 1 et 100. Les filtres possibles sont `scheduleId` et `status` (`PENDING`, `RUNNING`, `SUCCEEDED`, `FAILED`). Les tentatives sont retournées dans `{ "items": [] }`.

Une occurrence conserve le même `Idempotency-Key` à chaque tentative. Il y a trois tentatives au maximum : une immédiate, puis une après 30 secondes et une après 2 minutes. Les erreurs réseau, timeouts, `408`, `429` et `5xx` sont réessayés. Les redirections et destinations bloquées ne sont pas réessayées. Le timeout réseau est de 10 secondes ; le lease du worker expire après 45 secondes.

Une panne après envoi et avant validation peut entraîner un nouvel envoi : la cible doit dédupliquer la clé. Aucun corps de réponse n’est conservé. Le détail expose le code HTTP, la durée et une cause technique normalisée. Le tableau de bord agrège les dernières 24 heures.

```bash
# Action irréversible : supprime aussi l’historique de la tâche.
curl -b cookies.txt -X DELETE http://localhost:5173/api/v1/schedules/IDENTIFIANT_TACHE
```

## Contrats, limites et erreurs

Le contrat OpenAPI est accessible après connexion à `GET /api/v1/docs`. Les sondes publiques sont `GET /health/live` et `GET /health/ready` sur le port API `8080` ; la seconde répond `503` si PostgreSQL est indisponible.

Les corps sont limités à 16 Kio, doivent contenir un seul objet JSON et ne peuvent pas inclure de champ inconnu. Les mutations avec un en-tête `Origin` exigent sa correspondance exacte avec `APP_ORIGIN` ; `Sec-Fetch-Site: cross-site` est refusé. Les appels CLI sans `Origin` sont possibles avec un cookie valide. Le proxy de l’interface permet une utilisation même origine sans CORS permissif.

Les routes de connexion et d’inscription partagent une limite de 20 requêtes par tranche de cinq minutes et par adresse IP observée par l’API. Le limiteur est en mémoire, borné à 4096 adresses et propre à chaque processus ; avec un reverse proxy, plusieurs clients peuvent partager la même adresse observée. Il ne remplace pas un limiteur distribué pour un déploiement multi-instance.

Les destinations doivent être en HTTPS sur le port 443, sans credentials dans l’URL ni fragment. Les contrôles DNS et IP sont réappliqués à chaque connexion, la connexion utilise l’adresse contrôlée et aucune redirection n’est suivie. Les IP privées, locales, réservées et les réponses DNS mixtes public/privé sont refusées.

Toutes les erreurs applicatives utilisent cette forme et possèdent aussi un en-tête `X-Request-ID` :

```json
{
  "error": {
    "code": "CONFLICT",
    "message": "Réactivez la tâche avant de l’exécuter.",
    "requestId": "identifiant-de-la-requête"
  }
}
```

| HTTP | Sens |
| --- | --- |
| 400 | JSON, champ, filtre, destination ou challenge invalide |
| 401 | Session absente, expirée ou identifiants incorrects |
| 403 | Rôle ou origine refusé |
| 404 | Ressource absente ou appartenant à un autre espace |
| 409 | Doublon, pause ou modification concurrente |
| 413 | Corps trop volumineux |
| 429 | Quota d’espace ou limite d’authentification atteint |
| 500 | Échec interne sans détail sensible dans la réponse |

Conserver le `requestId` pour retrouver l’erreur structurée côté API. Les réponses ne révèlent ni SQL, ni mot de passe, ni détails de connexion à la base.
