# CronPilot

Planifiez des requêtes HTTP vers vos domaines vérifiés et suivez chaque exécution depuis une interface française. Le MVP est implémenté : API Go, PostgreSQL, interface React, scheduler et workers séparés, tests et démonstration Docker.

![Tableau de bord CronPilot](docs/screenshots/02-tableau-de-bord.png)

## Démarrer en local

Prérequis : Docker Desktop démarré avec les conteneurs Linux et Docker Compose v2. Go et Node.js ne sont pas nécessaires pour lancer l’application conteneurisée. Le premier build télécharge les images et les dépendances.

Depuis la racine du projet, sous PowerShell :

```powershell
Copy-Item .env.example .env
docker compose up --build -d --wait
docker compose ps
```

Sous Linux ou macOS, remplacer la première commande par `cp .env.example .env`. Si `.env` existe déjà, conserver sa configuration.

Ouvrir **[http://localhost:5173](http://localhost:5173)**.

| Accès de démonstration | Valeur |
| --- | --- |
| E-mail | `demo@cronpilot.local` |
| Mot de passe | `CronPilot-Demo-2026!` |
| Espace | Atelier Studio |
| Destination synthétique vérifiée | `demo.cronpilot.test` |

Le bouton **Essayer** remplit les identifiants ; cliquer ensuite sur **Se connecter**. Le premier démarrage crée quatre tâches et un historique synthétique. Les migrations et le seed sont automatiques et idempotents : un redémarrage ne réinitialise pas les comptes ou leurs modifications.

La démo n’envoie aucun appel réseau vers `demo.cronpilot.test`. Les domaines réels utilisent la vérification et le transport HTTPS ordinaires. La bannière de l’application identifie ce mode.

## Utilisation pas à pas

Les captures proviennent de l’application exécutée avec Docker. Les compteurs et les échéances évoluent ; les captures du parcours comportent aussi la tâche ajoutée pendant la démonstration.

### 1. Se connecter ou créer son espace

Utiliser le compte ci-dessus pour explorer les exemples. Pour un espace vide et privé, choisir **Créer un espace**, renseigner son nom, une adresse e-mail et un mot de passe d’au moins 12 caractères. L’inscription ouvre la session et crée un administrateur. Les données d’un autre espace restent invisibles.

![Écran de connexion](docs/screenshots/01-connexion.png)

### 2. Autoriser une destination

Pour le parcours de démo, `demo.cronpilot.test` est déjà vérifié : passer directement à l’étape 3.

Pour son propre endpoint, ouvrir **Destinations → Ajouter une destination**, puis saisir le hostname exact, par exemple `api.votre-domaine.fr`, sans protocole ni chemin. Remplacer cet exemple par un domaine que l’on contrôle.

Cliquer sur **Vérifier le domaine** et choisir une méthode :

- **DNS TXT** : publier le jeton affiché dans un enregistrement TXT nommé `_cronpilot.api.votre-domaine.fr`.
- **Fichier HTTPS** : publier ce jeton dans `https://api.votre-domaine.fr/.well-known/cronpilot-verification`, servi en texte brut avec un statut 200.

Cliquer sur **Vérifier maintenant**. Si le challenge n’est pas encore visible, contrôler la valeur et attendre la propagation DNS avant de réessayer. Chaque sous-domaine se vérifie séparément. Les IP privées et les redirections sont refusées.

![Challenge DNS d’une destination exemple](docs/screenshots/03-verification-domaine.png)

### 3. Créer une tâche

Ouvrir **Tâches planifiées → Nouvelle tâche** et renseigner :

| Champ | Exemple reproductible en démo |
| --- | --- |
| Nom | Vérifier mon service |
| Destination | `demo.cronpilot.test` |
| Méthode | GET |
| URL | `https://demo.cronpilot.test/health` |
| Fréquence | Toutes les 5 minutes |
| Activer la tâche | Coché |

Cliquer sur **Créer la tâche**. La prochaine échéance est calculée sur une borne UTC. Les autres fréquences sont 15 minutes, une heure et une fois par jour à minuit UTC. POST est également disponible, sans payload ni secret personnalisable.

![Formulaire de création d’une tâche](docs/screenshots/04-creation-tache.png)

### 4. Exécuter, modifier ou suspendre

Dans la ligne de la tâche :

- Le bouton **▶** déclenche une occurrence immédiate, traitée par un worker.
- Le bouton **pause** suspend les nouvelles occurrences ; **activer** reprend au prochain créneau UTC.
- Le **crayon** ouvre la modification du nom, de l’URL, de la méthode et de la fréquence.
- La **corbeille** demande confirmation avant de supprimer la tâche et son historique.

Une tâche en pause refuse aussi le déclenchement manuel. Les occurrences déjà créées continuent leur traitement. Un appel déjà envoyé peut parvenir à la cible même si la tâche est supprimée ensuite.

![Liste des tâches et actions](docs/screenshots/05-taches-planifiees.png)

### 5. Examiner le résultat et les tentatives

Ouvrir **Historique**, filtrer éventuellement par tâche ou statut, puis ouvrir une ligne. Le détail affiche le code HTTP, la durée de la dernière tentative, les erreurs techniques, les tentatives et la clé d’idempotence. **Actualiser les tentatives** recharge aussi l’état de l’occurrence. Les listes s’actualisent toutes les 15 secondes ; le bouton d’actualisation permet de le faire immédiatement.

![Exécution manuelle réussie et tentative HTTP 200](docs/screenshots/06-detail-execution.png)

Pour observer un échec réessayé, créer une tâche de démo vers `https://demo.cronpilot.test/fail` et la lancer : elle renvoie un HTTP 500 synthétique. Après trois tentatives au total, l’occurrence devient FAILED. Les attentes sont de 30 secondes puis 2 minutes, soit environ 2 minutes 30 avant le résultat final. `/redirect` simule une redirection refusée sans retry. Les tests automatisés vérifient ces règles sans attendre ces délais réels.

Le tableau de bord présente les résultats des dernières 24 heures. Aucun corps de réponse n’est conservé.

### 6. Utiliser l’application sur mobile

Le menu en haut à gauche ouvre la navigation. Les cartes s’adaptent à l’écran et les grandes tables disposent d’un défilement interne. Les dialogues gèrent le focus clavier et la touche Échap.

<img src="docs/screenshots/07-mobile.png" alt="Tableau de bord mobile à 390 × 844" width="390" />

## Architecture et garanties

| Couche | Implémentation |
| --- | --- |
| Interface | React, TypeScript, Vite, Tailwind CSS, composants et pages séparés |
| API | Go 1.26, Chi, sessions serveur et contrôle des rôles |
| Domaine | Entités et politiques pures : validation, fréquences UTC, retry et limites |
| Application | Cas d’utilisation et ports de persistance, d’envoi et de vérification |
| Infrastructure | PostgreSQL 17, pgx, requêtes sqlc et migrations embarquées |
| Exécution | Scheduler et workers indépendants, transactions courtes et leases |
| Livraison | Images multi-stage non root, Compose, healthchecks et workflow CI |

```text
backend/
  cmd/cronpilot/           Assemblage et modes api / scheduler / worker / migrate
  internal/domain/        Modèle métier et politiques sans dépendance infrastructure
  internal/application/   Cas d’utilisation et ports
  internal/httpapi/       Adaptateur HTTP et contrat OpenAPI embarqué
  internal/postgres/      Persistance, migrations, sqlc et tests d’intégration
  internal/outbound/      HTTPS, vérification DNS et protections SSRF
  internal/config/        Configuration validée au démarrage
frontend/
  src/pages/              Connexion, dashboard, tâches, historique, destinations
  src/components/         Composants et dialogues accessibles
  tests/                  Parcours Playwright sur l’application réelle
docs/                     Architecture, API, validation et captures
```

Le découpage suit Clean Architecture et un modèle de domaine explicite : les adaptateurs dépendent des ports et du cœur métier. Les transactions complexes de scheduler et worker utilisent pgx directement ; sqlc génère une partie des requêtes d’authentification.

Les garanties principales sont :

- Isolation des espaces dans les services, les requêtes et les clés étrangères composites.
- Maximum 20 tâches et 100 occurrences créées sur une heure glissante par espace. Un registre indépendant empêche de remettre le quota à zéro en supprimant une tâche.
- Unicité du créneau en base, scheduler transactionnel et protection des modifications concurrentes par version.
- Claim `SKIP LOCKED`, lease de 45 secondes et token empêchant un ancien worker d’acquitter une occurrence reprise.
- **At-least-once** vers la cible : chaque tentative conserve `Idempotency-Key: <execution_id>`. La cible doit dédupliquer cette clé ; une panne après envoi peut provoquer une retransmission.
- HTTPS sur le port 443, domaine vérifié, contrôle des IP à chaque connexion, DNS vérifié puis connexion à l’IP retenue, validation TLS et aucune redirection.
- Timeout de 10 secondes, trois tentatives persistées au maximum ; réseau, timeout, HTTP 408, 429 et 5xx éligibles au retry.
- bcrypt, sessions aléatoires hachées en base, cookies HttpOnly/SameSite Strict, contrôle d’origine, JSON borné et erreurs avec identifiant de requête.

CP-05 mentionne aussi un backoff de 10 minutes : avec un plafond de trois tentatives au total, seules les attentes de 30 secondes et 2 minutes s’appliquent. Ce choix est explicité dans [Claude.md](Claude.md) et les [décisions d’architecture](docs/architecture.md).

## Configuration et exploitation locale

| Variable | Valeur locale par défaut | Usage |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | `cronpilot-local-development` | Base locale ; interpolé dans une URL PostgreSQL, donc choisir une valeur compatible URL |
| `APP_ORIGIN` | `http://localhost:5173` | Origine exacte acceptée pour les mutations |
| `DEMO_MODE` | `true` | Seed et transport synthétique réservé |
| `COOKIE_SECURE` | `false` | `true` requis avec une origine HTTPS |
| `FRONTEND_PORT` | `5173` | Port local de l’interface |
| `API_PORT` | `8080` | Port local de l’API |

Si le port frontend change, adapter aussi `APP_ORIGIN`. Les ports publiés écoutent uniquement sur `127.0.0.1`. PostgreSQL n’expose aucun port sur l’hôte et conserve ses données dans un volume nommé. Le service `migrate` terminé avec le code 0 est normal.

L’API reçoit `DATABASE_URL` par Compose. Le binaire accepte aussi `HTTP_ADDR`, par défaut `:8080`. Les quotas et le timeout sont fixes dans ce MVP. Les sessions étant opaques et conservées côté serveur, elles ne nécessitent pas de variable `SESSION_SECRET`.

```bash
# Voir la disponibilité et les journaux
docker compose ps
docker compose logs -f api scheduler worker

# Arrêter les services en conservant les données
docker compose down

# Redémarrer les images déjà construites
docker compose up -d --wait
```

Sondes : [API prête](http://localhost:8080/health/ready) et [processus vivant](http://localhost:8080/health/live). Le contrat OpenAPI est accessible après connexion via **Documentation API**, à `/api/v1/docs`. Les [exemples d’API](docs/api.md) décrivent les appels JSON et les erreurs.

Pour travailler sans les fixtures, définir `DEMO_MODE=false` puis recréer les services avec `docker compose up --build -d --wait` et créer son propre espace. Le compte de démonstration et ses anciennes sessions sont alors refusés ; le domaine synthétique est bloqué. La désactivation ne supprime pas les données déjà présentes.

## Tests et développement

Tests Go, intégration PostgreSQL et détecteur de courses, sans installation de Go sur l’hôte :

```bash
docker compose -f compose.yml -f compose.test.yml run --build --rm test
docker compose -f compose.yml -f compose.test.yml run --rm test go vet ./...
```

Pour le frontend, installer Node.js 24 puis, depuis `frontend/` :

```bash
npm ci
npm run format:check
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

Les E2E attendent l’application Docker sur `http://localhost:5173`. Sous PowerShell, utiliser `npm.cmd` et `npx.cmd` si les scripts `.ps1` sont bloqués.

Pour développer l’interface avec rechargement automatique, conserver le backend Docker, arrêter le conteneur frontend avec `docker compose stop frontend`, puis exécuter `npm run dev` dans `frontend/`. Vite redirige `/api` et `/health` vers le backend sur le port 8080.

Validation réalisée le **2 novembre 2026** :

| Contrôle | Résultat |
| --- | --- |
| 55 fonctions de test Go, dont 10 tests PostgreSQL | Réussite avec `-race` |
| Analyse Go et formatage | Réussite |
| 15 tests unitaires frontend et build TypeScript/Vite | Réussite |
| 3 parcours E2E Chromium sur Docker | Réussite, aucune erreur JavaScript |
| Mobile 390 × 844, focus et Échap | Réussite, aucun débordement global |
| Build et démarrage Docker, migrations, readiness | Réussite |
| Audit npm | Aucune vulnérabilité signalée |
| Govulncheck | Aucune vulnérabilité atteignable ; avis OpenPGP non importé détaillé dans la validation |
| Lighthouse, snapshot Destinations | Accessibilité 100, bonnes pratiques 100 |

Les commandes, critères d’acceptation et limites des contrôles sont détaillés dans [docs/testing.md](docs/testing.md). La [CI](.github/workflows/ci.yml) reprend ces vérifications ; son exécution distante nécessite de publier le dépôt sur GitHub.

## Périmètre et limites

Le MVP propose un utilisateur associé à un espace, avec rôles backend `admin` et `developer`. L’inscription crée un administrateur ; les invitations et l’administration d’équipe ne sont pas exposées dans l’interface. La limite des domaines est de 100 par espace.

Après une interruption du scheduler, les créneaux manqués sont regroupés en une occurrence par tâche en retard ; il n’y a pas de rattrapage exhaustif. Les retries et retransmissions après panne ne constituent jamais une garantie exactly-once.

L’historique n’a pas de purge automatique ; supprimer une tâche supprime ses occurrences et tentatives. Le limiteur d’authentification est en mémoire et observe l’adresse du proxy dans Compose : plusieurs utilisateurs peuvent partager sa limite de 20 tentatives sur cinq minutes. Une exploitation internet demande une configuration TLS, egress, sauvegardes et rétention adaptée, décrite dans les décisions d’architecture.

Les expressions cron arbitraires, notifications, webhooks signés, destinations privées/VPN et secrets personnalisés restent hors MVP. Une vérification réelle de domaine nécessite de disposer de son DNS ou de son endpoint HTTPS.

## Documentation

- [Consignes de développement](Claude.md)
- [Spécification fonctionnelle initiale](FUNCTIONAL_SPEC.md)
- [Spécification technique initiale](TECHNICAL_SPEC.md)
- [Architecture et décisions](docs/architecture.md)
- [Guide API et OpenAPI](docs/api.md)
- [Tests et preuves de validation](docs/testing.md)

Les deux spécifications initiales sont conservées comme documents de conception. Aucune licence de publication n’a été attribuée automatiquement à ce projet.
