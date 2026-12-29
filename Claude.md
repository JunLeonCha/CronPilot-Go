# Consignes de développement — CronPilot

## Sources et périmètre

Lire `FUNCTIONAL_SPEC.md` et `TECHNICAL_SPEC.md` avant toute évolution. Livrer le MVP P0 réel : authentification locale, isolation des espaces, domaines vérifiés, planifications, scheduler, workers, historique et tableau de bord. Ne pas implémenter les fonctionnalités V2 implicitement.

## Architecture

- Go : `internal/domain` pour les entités et politiques pures ; `internal/application` pour les cas d’utilisation et ports ; `internal/postgres`, `internal/httpapi` et `internal/outbound` pour les adaptateurs ; `cmd/cronpilot` pour l’assemblage.
- Le domaine ne dépend ni de HTTP, ni de PostgreSQL. Les dépendances pointent vers le cœur.
- Le workspace est la frontière d’autorisation et de quota. Toute lecture/écriture privée filtre son identifiant. Les contraintes composites protègent aussi les relations SQL.
- Garder les transactions courtes ; ne jamais maintenir un verrou pendant un appel réseau.
- Utiliser des requêtes paramétrées et les migrations versionnées. Documenter tout écart à la stack cible.

## Invariants

- HTTPS public sur le port 443 seulement, domaine vérifié, aucune redirection ; résolution DNS contrôlée et connexion à l’IP vérifiée pour éviter le rebinding.
- Intervalles 300/900/3600/86400 secondes, UTC ; aucune nouvelle occurrence pour une tâche en pause, y compris les déclenchements manuels.
- Maximum 20 tâches et 100 occurrences créées sur une heure glissante par espace, appliqués en transaction.
- Trois tentatives au total : première immédiate, deuxième après 30 s, troisième après 2 min. L’attente 10 min citée dans CP-05 ne peut pas s’appliquer sans quatrième tentative ; elle reste hors MVP.
- Lease récupérable, claim `SKIP LOCKED`, unicité du créneau, clé d’idempotence stable par occurrence. Garantie at-least-once, jamais exactly-once.
- Pas de corps de réponse conservé, pas de secrets ni d’URL sensibles dans les logs.
- Sessions serveur, mots de passe hachés, cookies HttpOnly/SameSite et Secure en production ; origine contrôlée pour les mutations.
- Les données de démonstration et leur transport synthétique sont explicitement isolés du transport réseau de production.

## Qualité et livraison

Tester les politiques métier, erreurs HTTP, autorisations, SSRF, retries, concurrence des schedulers, quotas et reprise de lease. Exécuter les tests PostgreSQL et un parcours navigateur réel. Vérifier le rendu desktop/mobile et produire de vraies captures.

Privilégier les changements utiles et lisibles aux abstractions sans usage. Fournir Docker Compose, healthchecks, migrations, OpenAPI et CI. Ne jamais déclarer un test exécuté s’il ne l’a pas été. Réécrire `README.md` seulement après l’implémentation et la validation ; y décrire les commandes réellement testées, le parcours illustré et les limites constatées.
