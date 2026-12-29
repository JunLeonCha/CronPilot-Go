# Architecture et décisions

CronPilot est un monolithe modulaire Go assemblé dans plusieurs processus. Il conserve une seule base de données et déploie séparément API, scheduler et worker. Les opérations réseau n’occupent aucun verrou PostgreSQL.

```mermaid
flowchart LR
  UI[React / Vite] -->|JSON + cookie| API[Adaptateur HTTP Chi]
  API --> APP[Cas d’utilisation]
  APP --> D[Entités et politiques du domaine]
  APP --> PORTS[Ports Store / Sender / Verifier]
  PORTS --> PG[Adaptateur PostgreSQL pgx + sqlc]
  PORTS --> OUT[Transport HTTPS protégé]
  PG --> DB[(PostgreSQL)]
  SCH[Processus scheduler] --> APP
  WORK[Processus worker] --> APP
  OUT --> TARGET[Endpoint public vérifié]
```

## Modèle de domaine

Le workspace délimite l’appartenance, les autorisations et les quotas. L’inscription crée un administrateur et son espace. Le MVP associe chaque utilisateur à un seul espace ; il modélise aussi le rôle `developer`, mais ne propose pas encore d’invitations ou de gestion d’équipe.

Une destination possède un challenge aléatoire et une preuve de contrôle DNS TXT ou HTTPS. Une planification associe un domaine vérifié, une URL exacte sur cet hôte, une méthode, un intervalle et un état actif ou suspendu. Une occurrence représente un créneau d’exécution, conserve sa clé d’idempotence et possède au maximum trois tentatives persistées.

Le domaine contient les règles pures : validation, fréquences, calcul UTC et politique de retry. Les cas d’utilisation autorisent les actions et coordonnent les ports. L’adaptateur PostgreSQL assure les invariants transactionnels. Cette séparation applique les principes de Clean Architecture et un modèle de domaine explicite sans multiplier les couches sans besoin métier.

## Invariants transactionnels

- Le verrou du workspace sérialise création de tâches, déclenchements manuels, suppression et scheduler. Il empêche les dépassements de quotas concurrents. Un registre horaire indépendant de l’historique conserve les créations d’occurrences même après suppression d’une tâche ; ses entrées expirées sont purgées lors des mutations de cet espace.
- Chaque modification vérifie la version de la tâche ; le scheduler l’incrémente aussi. Une écriture périmée reçoit un conflit au lieu d’écraser une nouvelle échéance.
- Les relations SQL composites incluent le workspace. Les lectures privées sont systématiquement filtrées par espace.
- L’unicité `(schedule_id, scheduled_for)` empêche le doublon local d’un créneau. Le scheduler avance l’échéance dans la même transaction.
- Après une indisponibilité, une seule occurrence par tâche en retard est créée ; les créneaux intermédiaires sont regroupés et la prochaine échéance revient à la prochaine borne UTC.
- Les workers utilisent `FOR UPDATE SKIP LOCKED`, un lease de 45 secondes et un token de claim renouvelé. Une complétion portant un ancien token est refusée.
- L’appel HTTP est limité à 10 secondes. Une panne après envoi peut provoquer une retransmission : la garantie est at-least-once, avec `Idempotency-Key` stable par occurrence.

## Retry

Trois tentatives au total : immédiate, après 30 secondes, puis après 2 minutes. Les erreurs réseau, timeouts, HTTP 408, 429 et 5xx sont réessayés. Les autres 4xx, redirections et destinations bloquées sont terminales. L’attente supplémentaire de 10 minutes citée dans CP-05 nécessiterait une quatrième tentative : le plafond de trois prévaut.

Les quotas comptent les occurrences créées, manuelles et planifiées, et non les tentatives réseau. Une tâche en pause ne crée aucune nouvelle occurrence ; celles déjà enregistrées continuent leur traitement.

## Frontière réseau et sessions

Seuls HTTPS et le port 443 sont acceptés, sans credentials d’URL ni fragment. La connexion résout à nouveau le nom, refuse toute réponse comportant une adresse privée ou réservée et compose la connexion TCP avec l’IP vérifiée. TLS continue de valider le nom du domaine. Les connexions ne sont pas réutilisées et aucun proxy issu de l’environnement n’est utilisé. Aucune redirection n’est suivie. Le worker recontrôle l’appartenance et la vérification du domaine avant chaque envoi. Aucun corps de réponse n’est enregistré.

Les mots de passe utilisent bcrypt ; les sessions aléatoires expirent après 24 heures et seul leur SHA-256 est stocké. Les cookies sont HttpOnly, SameSite Strict et Secure lorsque configuré pour HTTPS. Les mutations contrôlent Origin et Sec-Fetch-Site, les corps JSON sont bornés, les tentatives d’authentification sont limitées. Les erreurs API portent un identifiant de requête.

## Démonstration et exploitation

Le mode démo est explicite et local : compte, historique et domaine `demo.cronpilot.test` synthétiques. Ce domaine ne déclenche aucun appel réseau. `/health` renvoie un succès simulé, `/fail` un HTTP 500 et `/redirect` un refus de redirection. Le transport le refuse si `DEMO_MODE=false`. Les domaines réels restent soumis aux contrôles ordinaires, même en démo.

Les migrations sont embarquées et appliquées sous verrou avant les services. Les images utilisent plusieurs étapes et un utilisateur non root. PostgreSQL n’expose aucun port sur l’hôte. La publication internet reste une opération d’exploitation distincte : reverse proxy TLS, politique egress, sauvegardes et rétention doivent être définis selon l’environnement.

## Compromis explicites

Les transactions complexes de scheduler/worker utilisent directement pgx pour garder les verrous lisibles ; sqlc génère une partie des requêtes d’authentification. OpenAPI est un contrat JSON embarqué maintenu avec les routes. Les pages d’historique sont bornées ; il n’y a pas de purge automatique des occurrences. La suppression d’une tâche supprime son historique en cascade et requiert confirmation dans l’interface. Les métriques du tableau de bord portent sur les dernières 24 heures.
