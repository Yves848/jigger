# Analyse de jigger et propositions d'amélioration

24 décembre 2026 · issue #209 · état du code : `ba2a5ce`

*Analyse menée sur `dfcd47c`. #208 (coller n'ouvre plus le popup) a été fusionné entre-temps :
S-3 a été remesurée et réécrite en conséquence. Le reste ne change pas, le binaire qui dessine
le popup étant le même.*

Ce document décrit l'état de jigger sur trois axes (fonctionnel, visuel, vitesse), puis
propose des améliorations. **Il ne change rien au produit.** Chaque proposition se prend ou
se refuse seule : il suffit de citer son identifiant (« S-1, F-2 »). Une proposition acceptée
devient sa propre issue.

## 1. En bref

- **Vitesse.** Le shell n'est pas en cause : le greffon zsh coûte 5 à 6 ms par touche. Le
  temps part dans `jigger render`, qui recharge des catalogues entiers à chaque frappe :
  27 ms pour `brew install fire`, 82 ms pour `yay -S fire`, 95 ms pour `jg ` seul, alors que
  cette dernière ligne n'a besoin d'aucun catalogue.
- **Fonctionnel.** Le popup trouve les noms, mais aide peu à choisir : ordre alphabétique
  strict, aucune description, et `upgrade ⇥` propose tous les paquets installés.
- **Visuel.** Le popup est en bon état depuis la refonte d'octobre. Le retard est ailleurs :
  la vue paginée et les tableaux de `jg` n'ont pas suivi.
- **Un défaut passe avant toute proposition :** #211. `brew install python⏎` installe
  `python-argcomplete`, sans rien dire.

| Id | Proposition | Type | Avis |
|---|---|---|---|
| [S-1](#s-1--ne-charger-que-ce-que-la-ligne-demande) | Ne charger que ce que la ligne demande | vitesse | **accepter** |
| [S-2](#s-2--chercher-dans-le-catalogue-trié-au-lieu-de-le-reconstruire) | Chercher dans le catalogue trié au lieu de le reconstruire | vitesse | **accepter** |
| [S-3](#s-3--un-seul-rendu-pour-une-rafale-de-touches) | Un seul rendu pour une rafale de touches (zsh) | vitesse | après S-2, si le besoin reste |
| [S-4](#s-4--couper-le-ramasse-miettes-pendant-un-rendu) | Couper le ramasse-miettes pendant un rendu | vitesse | seulement si S-2 est refusée |
| [S-5](#s-5--jg-list-lit-homebrew-sur-le-disque) | `jg list` lit Homebrew sur le disque | vitesse | mesurer sur le Mac d'abord |
| [F-1](#f-1--upgrade--ne-propose-que-ce-qui-est-en-retard) | `upgrade ⇥` ne propose que ce qui est en retard | amélioration | **accepter** |
| [F-2](#f-2--la-description-du-candidat-courant) | La description du candidat courant | **nouveauté** | **accepter** |
| [F-3](#f-3--les-dépôts-avant-laur) | Les dépôts avant l'AUR | amélioration | **accepter** |
| [F-4](#f-4--chercher-partout-quand-rien-ne-commence-par-le-mot) | Chercher partout quand rien ne commence par le mot | amélioration | **accepter** |
| [F-5](#f-5--classer-homebrew-par-popularité) | Classer Homebrew par popularité | **nouveauté** | après F-3, à l'usage |
| [V-1](#v-1--les-lettres-tapées-ressortent) | Les lettres tapées ressortent | visuel | **accepter** |
| [V-2](#v-2--un-ascenseur-sur-la-bordure) | Un ascenseur sur la bordure | visuel | facultatif |
| [V-3](#v-3--la-vue-paginée-rejoint-le-popup) | La vue paginée rejoint le popup | visuel | **accepter** |
| [V-4](#v-4--outdated-montre-ce-qui-change) | `outdated` montre ce qui change | visuel | **accepter** |

**Ordre conseillé :** #211, S-1, S-2, F-1, V-3, puis le reste.

## 2. Comment lire les mesures

- **Machine :** un poste Linux, partagé avec d'autres travaux pendant les mesures. Les
  chiffres sont donc plutôt hauts : lire le minimum à côté de la médiane, et comparer des
  lignes d'un même tableau plutôt que des valeurs absolues.
- **Catalogues :** les vrais, publics, au 24 décembre 2026. Homebrew : 8 803 formules et
  7 967 casks. Arch : 15 842 paquets des dépôts et 131 383 de l'AUR, soit 147 198 noms une
  fois réunis.
- **Paquets installés :** 250 paquets Homebrew fictifs. Les gestionnaires eux-mêmes sont
  remplacés par des programmes qui rendent la main aussitôt : on mesure jigger, pas eux.
- **« Processus »** désigne un `jigger render` complet, du lancement à la sortie, 40 fois.
  **« Bout en bout »** désigne le temps entre une touche et le popup redessiné, dans un vrai
  zsh avec le vrai greffon.
- **Rien n'a été mesuré sous Windows ni sur macOS.** Pour winget et scoop, les constats
  viennent de la lecture du code.

---

## 3. Vitesse

### 3.1 État actuel

La règle du dépôt tient : aucun gestionnaire de paquets n'est appelé pendant un rendu. Mais
lire un cache a aussi un prix, et il est payé en entier à chaque frappe.

| Ligne | Min (ms) | Médiane (ms) | Ce qui est chargé |
|---|---:|---:|---|
| `jigger --version` | 4,4 | 4,9 | rien : c'est le plancher |
| `ssh ` | 4,7 | 5,6 | `~/.ssh/config` |
| `pacman -S fire` | 12,7 | 14,9 | 15 842 noms |
| `brew ` | 21,4 | 26,8 | 16 770 noms, **pour afficher des sous-commandes** |
| `brew install fire` | 23,1 | 27,1 | 16 770 noms |
| `yay ` | 61,2 | 75,6 | 147 198 noms, **pour afficher des opérations** |
| `yay -S fire` | 66,5 | 82,3 | 147 198 noms |
| `jg ` | 79,8 | 95,3 | tous les catalogues, **pour afficher des verbes** |
| `jg install fire` | 91,0 | 104,3 | tous les catalogues |
| `jg list` | 85,9 | 101,9 | tous les catalogues, **sans en lire un nom** |

**Quelle partie est lente ?** Le détail d'un rendu de `yay -S fire`, mesuré dans le programme :

| Étape | Durée (ms) |
|---|---:|
| Lire le fichier et le découper en lignes | 26 à 30 |
| Reconstruire les tables de noms (`pacman.Relire`) | 28 à 43 |
| Filtrer sur « fire » | 8 à 9 |
| Dessiner le cadre | environ 0,5 |

Pour Homebrew, un chargement prend 16 à 17 ms, dont 9 à 10 pour réunir et retrier formules et
casks, déjà triés sur le disque.

Bout en bout, `brew install fire` prend 25 ms par touche et `yay -S fire` 71 ms, avec des
pointes à 167 ms ; après #208, 24 et 67 ms. Avec un binaire qui répond aussitôt, le même
trajet prend 6 ms : **tout gain est à chercher dans le binaire, pas dans le greffon.**

Le sélecteur plein écran n'est pas un problème : sur 147 198 noms, il s'ouvre en 18 ms et
réagit en 14 ms.

### S-1 — Ne charger que ce que la ligne demande

- **Besoin :** voir les verbes et les options sans attendre un catalogue qui n'y sert pas.
- **Opération visée :** `Load()`, appelé avant même de savoir ce que la ligne complète
  (`internal/complete/complete.go`, `CompleteAvec`). La façade fait de même pour des verbes
  sans nom de paquet, comme `list` et `outdated` (`main.go`, `runFacade`).
- **Changement :** analyser la ligne d'abord, puis charger le catalogue seulement si la
  position attend un nom de paquet.
- **Gain attendu :** `brew `, `yay ` et `jg ` descendent vers le plancher, 5 à 6 ms ;
  `jg list` et `jg outdated` perdent environ 80 ms, en plus du temps du gestionnaire. C'est
  une attente, pas une mesure.
- **Comment le mesurer :** le tableau ci-dessus, avant et après, sur ces cinq lignes. Un test
  peut aussi fixer la propriété sans chronomètre : un faux gestionnaire dont `Load()` échoue
  doit laisser `brew ` et `jg ` s'afficher.
- **Risque silencieux :** `Load()` relance aussi le rafraîchissement d'un cache périmé.
  Retardé au premier nom de paquet, il part un peu plus tard. À garder explicitement.
- **Dépend de :** rien.

### S-2 — Chercher dans le catalogue trié au lieu de le reconstruire

- **Besoin :** un popup qui suit la frappe sur un gros catalogue. C'est le cas quotidien de
  `yay` et de `jg install`.
- **Opération visée :** le chargement et le filtrage pour un mot en cours de frappe, soit 62
  à 82 ms par touche sur `yay`.
- **Changement :** le fichier de cache est déjà trié. Une recherche dichotomique donne
  directement la plage de noms qui commencent par le mot, sans construire aucune table.
- **Gain mesuré sur un prototype :** **1,2 ms** au lieu de 62 à 82, dans le programme. Le
  processus complet garde son plancher d'environ 5 ms. Les noms rendus sont identiques à ceux
  d'aujourd'hui sur 731 mots comparés.
- **Comment le mesurer :** `go test -bench` sur un catalogue de 150 000 noms fabriqués, à
  ajouter au dépôt, puis la ligne `yay -S fire` du tableau. `make test-golden`, capturé
  avant et vérifié après, prouve que l'affichage n'a pas bougé d'un octet.
- **Ce que cela touche :** le contrat `pm.Manager`, dont `Load()` rend un catalogue entier.
  Il faut une **décision d'architecture (ADR)**. Pour brew et winget, `warm` doit écrire un
  fichier déjà réuni et trié.
- **Ce qui ne gagne rien :** la recherche par regex et le mot vide, qui parcourent tout.
- **Risque silencieux :** un fichier mal trié ferait disparaître des candidats sans erreur.
  `warm` doit trier lui-même, avec la même règle de casse que la recherche, et un test doit
  comparer les deux chemins.
- **Dépend de :** rien. Rend S-4 inutile.

### S-3 — Un seul rendu pour une rafale de touches

- **Besoin :** ne pas voir le popup rejouer chaque lettre quand on tape plus vite qu'il ne se
  dessine.
- **Ce que #208 a déjà réglé :** à partir de six touches en attente, le greffon reconnaît un
  collage et ne dessine rien. Sous PowerShell, il reporte aussi le rendu quand une touche suit
  déjà. **Reste zsh, pour une à cinq touches d'avance.**
- **Opération visée :** le hook zsh `_jigger_redisplay` (`shell/jigger.plugin.zsh`), qui lance
  un rendu par touche même si d'autres attendent.
- **Changement :** ne rien rendre tant que zsh annonce des touches en attente
  (`KEYS_QUEUED_COUNT`, `PENDING`).
- **Gain mesuré sur un prototype**, cinq touches envoyées d'un coup, trois essais :

  | Ligne affichée, puis suite | Aujourd'hui | Prototype |
  |---|---:|---:|
  | `yay -S f`, puis `irefo` | 5 rendus, 337 à 372 ms | 1 rendu, 64 à 70 ms |
  | `brew install f`, puis `irefo` | 5 rendus, 133 à 136 ms | 1 rendu, 26 à 28 ms |

- **Comment le mesurer :** compter les rendus et le temps jusqu'au dernier affichage pour ces
  deux lignes, dans un pseudo-terminal.
- **Risque silencieux, constaté :** la version la plus simple, une ligne, est **dangereuse**.
  Quand ⏎ arrive dans la rafale, il se sert du candidat d'un rendu ancien :

  | Affiché, puis envoyé d'un bloc | Exécuté aujourd'hui | Exécuté avec la version simple |
  |---|---|---|
  | `brew u`, puis `p⏎` | `brew upgrade` | **`brew uninstall`** |
  | `brew upgrade act`, puis `io⏎` | `brew upgrade actionlint` | **`brew upgrade actio`** |

  La suite zsh du dépôt reste pourtant verte avec cette version. Il faut donc recalculer le
  candidat quand ⏎ ou ⇥ arrive sur une ligne qui n'a pas été rendue, comme #208 le fait déjà
  sous PowerShell. Le prototype mesuré ci-dessus le fait et exécute les bonnes commandes.
  **Ces cas doivent entrer dans `tests/zpty.zsh` avant le changement.**
- **Avis :** attendre S-2. Une fois chaque rendu ramené à quelques millisecondes, il ne restera
  presque rien à gagner ici, pour un risque réel. À prendre si S-2 est refusée.
- **Constat voisin :** sur `yay`, des touches envoyées toutes les 30 ms s'accumulent derrière
  les rendus et finissent par passer pour un collage : le popup se tait. À 60 ms, non. S-2
  supprime la cause.
- **Dépend de :** rien. Complète #174 (délai avant le popup) sans le remplacer.

### S-4 — Couper le ramasse-miettes pendant un rendu

- **Besoin :** moins de processeur consommé par frappe, sur batterie par exemple.
- **Opération visée :** le ramasse-miettes de Go, qui travaille pendant un `render` de
  quelques dizaines de millisecondes dont la mémoire est rendue juste après.
- **Changement :** le désactiver au début de `render`, et là seulement.
- **Gain mesuré sur `yay -S fire` :** temps processeur médian de 113 à 76 ms ; durée médiane
  de 82 à 76 ms seulement.
- **Contrepartie mesurée :** la mémoire au plus haut passe de 24 à 34 Mo, et de 31 à 42 Mo
  pour `jg install fire`.
- **Comment le mesurer :** la même ligne avec et sans `GOGC=off`, sans toucher au code.
- **Avis :** à prendre seulement si S-2 est refusée. S-2 supprime le travail au lieu de
  l'alléger.
- **Dépend de :** rien.

### S-5 — `jg list` lit Homebrew sur le disque

- **Besoin :** une liste des paquets installés qui s'affiche sans attendre le démarrage de
  Homebrew.
- **Opération visée :** `brew list --versions`, lancé par `jg list`. Un commentaire du dépôt
  l'évalue à environ 300 ms (`internal/brew/catalog.go`) ; **je ne l'ai pas mesuré.**
- **Changement :** réutiliser la lecture du Cellar et du Caskroom que le popup fait déjà
  (`installedFromDirs`).
- **Comment le mesurer :** sur le Mac, `time jg list` contre `time brew list --versions`.
- **Risque silencieux :** un paquet présent en plusieurs versions. Les deux chemins doivent
  rendre la même liste ; un test doit le vérifier.
- **Dépend de :** rien.

---

## 4. Fonctionnel

### 4.1 État actuel

jigger complète Homebrew, winget, scoop, pacman, yay et les hôtes SSH, et pilote les
gestionnaires de paquets par une syntaxe unique, `jg`. S'y ajoutent les plugins, l'élévation,
la pagination, l'écran de configuration et le bloc de prompt. L'étendue est là ; ce qui
manque se situe dans **l'aide au choix** :

- **L'ordre est alphabétique, sans exception.** Le paquet cherché est souvent loin :

  | Mot tapé | Paquet cherché | Rang aujourd'hui |
  |---|---|---:|
  | `yay -S fire` | firefox | 48 sur 710 |
  | `yay -S ne` | neovim | 304 sur 1 435 |
  | `yay -S doc` | docker | 51 sur 225 |
  | `brew install go` | google-chrome | 92 sur 151 |
  | `brew install vis` | visual-studio-code | 10 sur 14 |

- **Un nom ne dit pas ce qu'il installe.** Entre `firefly` et `firefly-shimmer`, il faut
  quitter la ligne pour chercher.
- **`brew upgrade ⇥` liste tous les paquets installés**, sans dire lesquels sont en retard.
  jigger le sait pourtant : `jigger prompt --refresh` lance déjà `brew outdated`, mais n'en
  garde que le nombre.
- **Le popup et le sélecteur plein écran ne cherchent pas pareil.** Le premier cherche au
  début du nom, le second partout.

### F-1 — `upgrade ⇥` ne propose que ce qui est en retard

**Type : amélioration de l'existant.**

- **Besoin :** choisir quoi mettre à jour sans lancer `brew outdated` puis recopier un nom.
- **Changement :** après `upgrade`, le popup liste les paquets en retard, avec la version
  installée et la nouvelle. `jigger prompt --refresh` garde les noms et les versions en plus
  des nombres.
- **Avant et après :**

  ![Aujourd'hui, brew upgrade liste 250 paquets installés. Proposé : 11 paquets en retard, avec l'ancienne et la nouvelle version.](2026-12-24-jigger-improvements/f1-mises-a-jour.png)

- **Risque silencieux :** cette liste vient d'un cache, qui peut avoir une demi-heure. Un
  paquet absent de la liste mais installé doit rester accepté dès qu'on tape son nom. Sans
  cache, on garde l'affichage actuel.
- **Dépend de :** rien.

### F-2 — La description du candidat courant

**Type : nouvelle fonction.**

- **Besoin :** savoir ce qu'est un paquet avant de l'installer, sans quitter la ligne.
- **Changement :** sur la ligne courante seulement, la place vide à droite du nom affiche la
  description. Le cadre ne grandit pas. L'idée vient de la critique du popup du 5 octobre.
- **Avant et après :**

  ![Aujourd'hui, la ligne firebase-cli est vide à droite. Proposé : « Firebase command-line tools » s'y affiche.](2026-12-24-jigger-improvements/f2-description.png)

- **Ce qui existe :** tous les paquets de Homebrew et des dépôts Arch ont une description.
  Elle tient en entier dans 42 % des cas pour Homebrew et 31 % pour Arch ; sinon elle est
  coupée par `…`. Il reste au moins 20 colonnes dans 97 % des cas ou plus.
- **Ce qui manque :** l'AUR et winget, dont les listes ne donnent que des noms. La place
  reste vide, comme aujourd'hui.
- **À vérifier avant de commencer :** sur le Mac, d'où tirer les descriptions Homebrew sans
  appel réseau.
- **Risque :** environ 1 Mo de cache en plus. Il ne doit pas être lu en entier à chaque
  frappe : une recherche dichotomique suffit pour une seule ligne.
- **Dépend de :** rien.

### F-3 — Les dépôts avant l'AUR

**Type : amélioration de l'existant.**

- **Besoin :** sur Arch, trouver le paquet officiel avant ses dizaines de variantes.
- **Changement :** à préfixe égal, les paquets des dépôts passent devant ceux de l'AUR. Rien
  à télécharger : l'information est déjà dans le cache.
- **Effet calculé sur les vrais catalogues :**

  | Mot | Paquet | Rang aujourd'hui | Rang proposé |
  |---|---|---:|---:|
  | `fire` | firefox | 48 | 3 |
  | `ff` | ffmpeg | 58 | 3 |
  | `rip` | ripgrep | 20 | 3 |
  | `no` | nodejs | 96 | 4 |
  | `doc` | docker | 51 | 10 |
  | `ne` | neovim | 304 | 24 |

- **Risque :** le premier candidat est celui que ⇥ insère et que ⏎ exécute. L'ordre change
  donc ce que font ces touches (point déjà noté en A-12). Un nom tapé en entier doit toujours
  passer premier.
- **Dépend de :** rien.

### F-4 — Chercher partout quand rien ne commence par le mot

**Type : amélioration de l'existant.**

- **Besoin :** trouver un paquet dont on connaît un mot, pas le début.
- **Aujourd'hui :** `brew install player` répond « rien ne commence par « player » » et
  propose `^R`, alors que 28 paquets contiennent ce mot.
- **Changement :** quand aucun nom ne commence par le mot, le popup montre ceux qui le
  contiennent, avec un pied qui le dit.
- **Avant :**

  ```text
  ╭─ brew install ───────────────────────────────────────────╮
  │  rien ne commence par « player »                         │
  ╰─ ^R chercher partout ────────────────────────────────────╯
  ```

- **Après :**

  ```text
  ╭─ brew install ───────────────────────────────────── –/28 ─╮
  │  ▣  5kplayer                                              │
  │  ▣  blu-ray-player                                        │
  │  ▣  blu-ray-player-pro                                    │
  │  ▣  dcp-o-matic-player                                    │
  │  ▣  dmidiplayer                                           │
  │  ◆  easyrpg-player                                        │
  ╰─ contient « player »  ↓ parcourir  ^G fermer ─────────────╯
  ```

- **Risque silencieux :** ⏎ ne doit **jamais** prendre un de ces candidats sans qu'on soit
  descendu dessus avec ↓. Sinon, une faute de frappe installerait un inconnu. Aucune ligne
  n'est donc courante au départ.
- **Limite :** `brew install chrome` a 6 noms qui commencent par ce mot ; `google-chrome`
  reste donc caché derrière `^R`.
- **Dépend de :** rien. V-1 le rend plus lisible.

### F-5 — Classer Homebrew par popularité

**Type : nouvelle fonction.**

- **Besoin :** le même que F-3, là où il n'y a pas d'AUR à écarter.
- **Changement :** `warm` télécharge les statistiques d'installation publiées par Homebrew,
  et le popup trie par nombre d'installations.
- **Effet calculé :** firefox de 9 à 1, google-chrome de 92 à 2, spotify de 94 à 1,
  visual-studio-code de 10 à 2, neovim de 30 à 2.
- **Risques :** un accès réseau de plus (813 Ko), que l'utilisateur doit pouvoir refuser ; un
  ordre qui change d'un jour à l'autre, donc une touche ⇥ moins prévisible.
- **Avis :** attendre le retour d'usage de F-3.
- **Dépend de :** rien.

---

## 5. Visuel

### 5.1 État actuel

- **Popup.** Refait le 5 octobre, puis doté d'un thème `terminal` (#201). Titre et touches
  dans les bordures, ligne courante marquée, compteur : l'essentiel est fait. Il manque deux
  repères, les lettres tapées et la position dans une longue liste.
- **Vue paginée** (`jg list`, `jg search`, `jg outdated`, `jg source`). Elle n'a pas suivi la refonte : pas de
  cadre, pas de nombre total. S'y ajoutent trois défauts d'affichage (#212).
- **Tableaux imprimés** (`jg outdated`). Du texte aligné, sans couleur. Il faut comparer deux
  colonnes de chiffres pour voir ce qui change.
- **Écran de configuration.** Lisible, mais coupé à 100 colonnes (#213).

**La référence de `make test-golden` peut-elle changer ?** Oui, si V-1, V-2, F-2 ou F-5
est acceptée : elles modifient des popups que ce banc compare. Il faut alors la recapturer
dans le même commit, après avoir vérifié que seules les lignes prévues ont bougé. V-3 et V-4
ne passent pas par `render`. S-1, S-2 et S-4 ne doivent rien changer : ce banc est justement
leur preuve.

### V-1 — Les lettres tapées ressortent

- **Besoin :** voir d'un coup d'œil pourquoi un nom est proposé, et où continuer à taper.
- **Affichages concernés :** le popup et le sélecteur plein écran.
- **Avant et après :**

  ![Aujourd'hui, les noms sont d'une seule couleur. Proposé : « fire » ressort en gras et en couleur d'accent au début de chaque nom.](2026-12-24-jigger-improvements/v1-lettres.png)

- **À soigner :** le gras double la couleur, pour rester lisible sans elle. Le contraste est à
  vérifier sur la bande de la ligne courante et avec le thème `terminal`. En mode regex, c'est
  la partie trouvée qui ressort.
- **Dépend de :** rien.

### V-2 — Un ascenseur sur la bordure

- **Besoin :** sentir où l'on est dans une longue liste. Le compteur le dit en chiffres ;
  l'ascenseur le montre.
- **Affichage concerné :** le popup, quand tout ne tient pas.
- **Avant et après :**

  ![Aujourd'hui, la bordure droite est uniforme. Proposé : un trait épais y marque la position, 41 sur 250.](2026-12-24-jigger-improvements/v2-ascenseur.png)

- **Avis :** facultatif. Le gain est réel mais petit, et le compteur suffit souvent.
- **Dépend de :** rien.

### V-3 — La vue paginée rejoint le popup

- **Besoin :** retrouver les mêmes repères partout, et savoir combien de lignes contient la
  liste.
- **Affichages concernés :** `jg list`, `jg search`, `jg outdated` et `jg source` paginés, et
  `--select`.
- **Avant et après :**

  ![Aujourd'hui : pas de cadre, en-têtes décalés de deux colonnes, « 1 cochées ». Proposé : le cadre du popup, une bande pleine largeur, les en-têtes alignés, « 1 cochée » et la position 4 sur 250.](2026-12-24-jigger-improvements/v3-vue-paginee.png)

- **Recoupement :** V-3 corrige #212 au passage. Si V-3 est refusée, #212 reste à corriger
  seule.
- **Dépend de :** rien.

### V-4 — `outdated` montre ce qui change

- **Besoin :** distinguer une mise à jour majeure d'un correctif sans comparer deux colonnes.
- **Affichage concerné :** le tableau imprimé de `jg outdated`. Reprend A-13 du
  [tableau des améliorations](../ameliorations.md).
- **Avant et après :**

  ![Aujourd'hui, deux colonnes de versions de même couleur. Proposé : la partie qui change est en vert, l'ancienne version est estompée, et un total suit le tableau.](2026-12-24-jigger-improvements/v4-outdated.png)

- **Risque silencieux :** des codes de couleur dans un fichier ou un tuyau casseraient les
  scripts qui lisent cette sortie. Couleur et ligne de total ne s'affichent que dans un
  terminal, jamais avec `--json` ni `NO_COLOR`. Un test doit comparer la sortie redirigée à
  celle d'aujourd'hui.
- **Dépend de :** rien.

---

## 6. Défauts trouvés pendant l'analyse

Ce sont des erreurs à corriger, pas des propositions. Chacune a son issue.

| Issue | Défaut | Gravité |
|---|---|---|
| #211 | ⏎ remplace un nom valide absent du catalogue par un autre paquet : `python` devient `python-argcomplete`, `gnome` devient `gnome-2048`. 54 alias ou anciens noms Homebrew et 44 groupes pacman sont touchés. Depuis #208, une commande **collée** y échappe ; une commande tapée, non. | **haute, silencieuse** |
| #212 | Vue paginée : la ligne courante passe sur deux lignes au-delà de 56 colonnes, les en-têtes sont décalés, « 1 cochées ». | moyenne |
| #213 | Écran de configuration à 100 colonnes : pied coupé, colonnes collées. | faible |

## 7. Ce qui est déjà au tableau

Ces sujets sont ouverts ailleurs. Je ne les repropose pas ; voici où je les placerais.

| Sujet | Avis |
|---|---|
| #192, un catalogue tronqué mais récent ne se répare jamais | à faire tôt : panne silencieuse |
| #171 et #168, échecs de scoop et échecs de droits mal signalés | à faire tôt : panne silencieuse |
| #174, délai avant le popup | utile avec ou sans S-3 |
| #173 et #175, écran de configuration | à traiter avec #213 |
| A-12, trier les colonnes | après V-3, qui en fixe l'affichage |
| A-16, autres gestionnaires | S-1 et S-2 d'abord : chaque catalogue ajouté ralentit `jg` |
| A-17, mode à blanc | bonne suite de #211 : montrer la commande avant de la lancer |

## 8. Réponses aux questions de l'issue

- **Quelle partie est lente ?** Le chargement des catalogues dans `jigger render`, à chaque
  frappe (§3.1).
- **Quels affichages sont concernés ?** Le popup pour V-1 et V-2, la vue paginée pour V-3, le
  tableau de `jg outdated` pour V-4 (§5.1).
- **La référence `test-golden` peut-elle changer ?** Oui, avec V-1, V-2, F-2 ou
  F-5 seulement (§5.1).
- **L'issue s'arrête-t-elle aux propositions ?** Oui. Ses critères ne portent que sur ce
  document.

Restent inconnus : les temps sur macOS et Windows, le temps réel de `brew list` (S-5), et la
source locale des descriptions Homebrew (F-2).
