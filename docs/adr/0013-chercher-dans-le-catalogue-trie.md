# ADR-0013 — Une frappe cherche dans le catalogue trié, elle ne le reconstruit plus

24 décembre 2026 — **acceptée**

## Contexte

`pm.Manager.Load()` rend **tout** le catalogue d'un gestionnaire, et `jigger render` l'appelle
à chaque frappe d'une ligne qui attend un nom de paquet. Pour `yay -S fire`, cela lisait
147 198 lignes, remplissait une table de badges d'autant d'entrées, puis balayait le tout pour
garder huit noms : 64 ms par frappe, processus compris, sur un plancher de 4
([#215](https://gitlab.yg-devworks.com/yves/jigger/-/issues/215)). `jg install fire` en coûtait
81. Homebrew, lui, fusionnait et retriait à chaque fois deux listes déjà triées sur le disque.

Le budget que le projet se donne est de « quelques millisecondes au plus ». Le catalogue en
cache est déjà le résultat d'un travail fait hors de la frappe, par `jigger warm` ; ce qui
reste cher, c'est d'en refaire des tables Go dans un processus qui meurt aussitôt.

## Options pesées

**A — Accélérer `Load()`.** Des tables mieux dimensionnées, une seule grande chaîne découpée
sans copie, plusieurs cœurs. Le contrat ne bouge pas, et c'est ce qui la rendait tentante :
fusionner au réchauffement, en 0.14, avait déjà ramené la frappe de 70 à 28 ms. Mais le coût reste
proportionnel au catalogue, et l'AUR grandit. Le banc de cet ADR mesure encore 45 ms pour
bâtir un catalogue de 150 000 noms en une passe, sans aucun tri ni table en trop.

**B — Une base indexée (SQLite, bbolt).** Elle cherche bien, et saurait un jour chercher
autrement que par préfixe. Elle ajoute une dépendance — cgo ou une traduction de plusieurs
mégaoctets — à un binaire qui n'en a pas, un temps d'ouverture payé à chaque frappe puisque
chaque frappe est un processus, et un format que `less` ne lit plus.

**C — Un processus résident** qui garderait les tables en mémoire. Le plus rapide de tous. Il
faut alors un cycle de vie, un protocole, une détection de version et une réponse à « que se
passe-t-il quand il ne répond pas », sur trois systèmes et deux shells. `render` sans état est
ce qui rend jigger dépannable : on rejoue la ligne, on voit le cadre.

**D — Chercher dans un fichier trié.** Les noms qui commencent par un mot forment un intervalle
continu : une recherche dichotomique le trouve, dans le fichier même, et seules ses lignes sont
lues. Le format reste du texte, le code tient dans un fichier (`internal/pm/index.go`).

Pour le contrat, deux formes de D étaient défendables : **remplacer** `Load()` par
`Chercher(Recherche)`, ou **ajouter** `Chercher` à côté. Remplacer obligeait `ssh` et `scoop`,
qui lisent quelques fichiers sans rien mettre en cache, à filtrer eux-mêmes pour rien.

## Décision

**D, par un contrat optionnel.** Un gestionnaire qui implémente `pm.Chercheur` rend la seule
partie de son catalogue qu'une `pm.Recherche` désigne ; la complétion passe par `pm.Chercher`,
qui retombe sur `Load()` pour les autres.

- Le résultat est un `*pm.Catalog` ordinaire, **partiel** : badges, versions, qualifications et
  marques d'installé n'y sont que pour les noms retenus. `Insert` et l'affichage n'ont pas
  changé d'une ligne.
- `jigger warm` dépose un fichier `<gestionnaire>-index` trié, écrit par la seule fonction
  `pm.StoreTrie`, qui **trie elle-même** et pose une marque en première ligne. La recherche
  refuse un fichier sans la marque.
- Une expression rationnelle et un début accentué regardent tout, comme avant. Un mot vide
  aussi, sauf pour le popup : au-delà de 300 paquets il n'en affiche que le nombre, et la
  recherche le dit (`Recherche.Seuil`). L'index compte alors ses lignes, moins les renvois
  (ADR-0014), et y ajoute les installés qu'il ne connaît pas, sans bâtir de table
  (`Catalog.EnNombre`,
  [#225](https://gitlab.yg-devworks.com/yves/jigger/-/issues/225), 25 décembre 2026). Un
  gestionnaire peut ignorer le seuil et rendre ses noms : la complétion les compte.

## Conséquences

- **`yay -S fire` passe de 64 à 5 ms et `jg install fire` de 81 à 6**, processus compris, sur
  un plancher de 4. Le coût ne dépend plus de la taille du catalogue mais du nombre de noms
  retenus. Lire le fichier en entier avant d'y chercher en gardait 4 de trop : d'où la
  dichotomie par petits blocs. `go test ./internal/pm -bench 150000` refait la comparaison
  avec l'ancien balayage (0,2 ms contre 130).
- **Le danger est un tri faux.** Une recherche dichotomique dans un fichier mal rangé ne se
  trompe pas bruyamment : des candidats disparaissent. D'où un seul endroit qui écrit, la même
  règle de casse des deux côtés (`LessFold`), la marque — à changer avec la règle —, et un test
  qui compare la recherche à l'ancien balayage sur 150 000 noms.
- **Un catalogue rendu par `Chercher` ne répond pas aux questions qu'on ne lui a pas posées.**
  `cat.Installed["git"]` y est faux si l'on cherchait « fire ». Qui a besoin de tout — la
  façade, pour résoudre un nom et proposer ses voisins — appelle toujours `Load()`.
- **Les listes brutes restent dans le cache**, à côté de l'index : elles disent quand le
  gestionnaire a répondu pour la dernière fois, et servent tant que l'index n'est pas là. C'est
  ce qui fait que la première frappe après une mise à jour de jigger répond comme les autres.
  Le prix est de garder le catalogue deux fois sur le disque, 5 Mo sur la plus grosse machine.
- **Les anciens `yay-catalog`, `pacman-catalog` et `winget-catalog` ne sont pas supprimés** :
  un jigger plus ancien, installé à côté, les lit encore.
- **Ce qui rouvrirait la question** : une recherche ailleurs qu'au début du nom. Elle regarde
  chaque ligne, comme l'expression rationnelle ; si elle devait servir à chaque frappe, un
  fichier trié n'y suffirait plus.
