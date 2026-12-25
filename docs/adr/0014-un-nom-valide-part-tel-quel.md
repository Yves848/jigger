# ADR-0014 — Un nom que le gestionnaire accepte part tel quel

25 décembre 2026 — **acceptée**

## Contexte

`⏎` complète la dernière partie de la ligne, puis l'exécute (A-20). La règle suppose que le mot
tapé est le début d'un nom. Quand c'est déjà un nom, mais que le catalogue l'ignore, elle le
remplace par celui d'un autre paquet qui commence pareil, et l'installe
([#211](https://gitlab.yg-devworks.com/yves/jigger/-/issues/211)) : `brew install python`
installait `python-argcomplete`, `pacman -S gnome` installait `gnome-2048`.

Le catalogue ne portait que des noms de paquets. Les gestionnaires en acceptent d'autres,
comptés le 25 décembre 2026 :

| | noms acceptés, absents du catalogue | remplacés par ⏎ |
|---|---|---|
| Homebrew, alias et anciens noms (formules, casks) | 530 | 94, dont 65 par un autre paquet que le leur |
| pacman, groupes | 104 | 44 |
| pacman, noms fournis par un paquet (`vscode` → `code`) | 6 097 | 176 |

S'y ajoute un cas que le catalogue connaissait : `brew uninstall node`, quand seul `node-sass`
est installé, désinstallait `node-sass`.

## Options pesées

**A — Ne plus compléter un nom de paquet au ⏎**, seulement les verbes. La plus sûre : aucun nom
n'est jamais remplacé. Elle retire ce qu'A-20 a donné, et que l'issue demande de garder :
`brew install wge⏎`.

**B — Demander confirmation quand le mot n'est pas un candidat.** Elle ne demande rien au
catalogue. Mais tout nom commencé est dans ce cas : la question reviendrait à chaque ⏎, et l'on
apprendrait à y répondre sans lire.

**C — Faire connaître ces noms au catalogue.** Un nom connu, tapé en entier, passe déjà en tête
des candidats, et ⏎ l'insère à l'identique. Reste à savoir où les lire. Pour pacman, deux
commandes publiques suffisent (`-Sgg`, `-Si`). Homebrew n'en a pas : `brew info --json=v2`
exige tous les noms en argument et prend une vingtaine de secondes par liste.

## Décision

**C : un nom que le gestionnaire accepte est un nom du catalogue, et ⏎ ne le remplace jamais.**

- Un tel nom est un **renvoi** (`pm.Renvoi`) : le catalogue dit ce qu'il désigne, et le popup le
  montre à la place de la version, `→ python@3.15` ou `groupe de 58 paquets`. Il s'insère tel
  quel, sans `--cask` : le gestionnaire sait seul ce qu'il désigne.
- Un mot connu qu'aucun candidat ne porte — un paquet qui n'est pas installé, sur une ligne qui
  ne vise que des installés — **ne désigne personne** : ⏎ lance la ligne, et `↓` choisit.
- Les alias de Homebrew se lisent dans les fichiers que `brew update` dépose :
  `api/formula_aliases.txt`, dont le script de Homebrew se sert lui-même, le fichier
  `api/internal/packages.*.jws.json` pour les anciens noms de casks, et les taps locaux.
- Les noms fournis de pacman ne se proposent que **tapés en entier**. Les 6 097 noieraient la
  liste, et la plupart ne se tapent jamais.

## Conséquences

- **jigger dépend de fichiers internes de Homebrew**, dont la forme a déjà changé. S'ils
  bougent, les alias disparaissent du catalogue et le défaut revient sans un mot à l'écran.
  `jigger warm` rend donc une erreur quand il n'en trouve aucun, et garde ceux d'avant.
- **Treize alias de formules sont aussi des noms de casks** (`dash`, `rio`, `mediainfo`…).
  `brew install dash` y voit la formule `dash-shell`, et jigger insérait `--cask dash`. La ligne
  part désormais telle quelle, et le popup dit `→ dash-shell` : qui veut le cask écrit
  `--cask`. Le popup affiche alors encore `→ dash-shell`, à tort ; la ligne, elle, est juste.
- **Le catalogue trié de Homebrew et de pacman change de nom** (`brew-noms-index`,
  `pacman-noms-index`, `yay-noms-index`). Un jigger plus ancien, installé à côté, réécrit
  toujours `brew-index`, sans alias : sous un nom commun, le nouveau l'aurait cru à jour et le
  défaut serait revenu pour un jour. Le prix est un fichier de l'ancien qui reste, 3 Mo au plus.
- **`warm` relit 17 Mo de JSON** pour 250 anciens noms de casks : 0,3 s, en tâche de fond, une
  fois par jour. La frappe coûte moins d'une milliseconde de plus.
- **Restent inconnus** les noms que seuls des paquets de l'AUR fournissent, et ceux que Homebrew
  a déplacés vers un autre tap : `brew` les refuse, eux aussi.
- **Ce qui rouvrirait la question** : une commande de Homebrew qui donne ses alias. Elle
  remplacerait la lecture de ses fichiers.
