# ADR-0012 — Le thème du popup se lit dans le binaire, pas dans un drapeau des greffons

20 décembre 2026 — **acceptée**

## Contexte

Le popup impose son propre monde en 24 bits et en 256 couleurs : panneau `#0C131F`, texte
`#CBD2DE`, secondaire `#7C8598`. C'est ce qui le garde lisible sur n'importe quel thème,
et c'est ce qui fait surgir un pavé sombre à chaque frappe sur un thème clair
([#201](https://gitlab.yg-devworks.com/yves/jigger/-/issues/201)). Le profil 16 couleurs,
lui, s'en remet déjà au thème de l'utilisateur : pas de fond, texte par défaut, Faint pour
le secondaire, index de sens. Le réglage `JIGGER_THEME=terminal` sert cette palette-là
quel que soit le terminal.

Reste à savoir **comment le réglage atteint le rendu**. L'issue proposait le chemin de
`--color` : les greffons résolvent la variable et passent `--theme terminal` à `render`.

## Options considérées

**A — Un drapeau `--theme`, passé par les greffons.** Symétrique de `--color`. Mais
`--color` existe parce que le binaire ne *peut pas* savoir ce que vaut le terminal : sa
sortie est capturée. Le thème, lui, n'est pas deviné, c'est un réglage ; rien n'empêche
le binaire de le lire. Et le drapeau a deux défauts :

- **une panne silencieuse en cas de décalage de versions.** Un greffon récent qui passe
  `--theme` à un binaire qui ne le connaît pas fait échouer `render` (`flag` refuse le
  drapeau, code 2). Le greffon jette stderr et traite l'échec comme « rien à afficher » :
  le popup disparaît, sans un mot. C'est exactement le décalage que `JIGGER_BIN` rend
  courant pendant un développement ;
- **il n'atteint que `render`.** Le sélecteur plein écran (`pick`, `JIGGER_LIVE=0`), la
  désambiguïsation de la façade, la confirmation d'élévation, la vue paginée et l'écran de
  configuration dessinent la même palette sans passer par lui. Il aurait fallu une seconde
  lecture, dans l'environnement, pour eux — deux chemins à tenir d'accord.

**B — Le binaire lit le réglage, à chaque appel.** Environnement, puis fichier, puis défaut
(`config.Choisi`), comme les durées de cache. Une seule fonction, `appliquerProfil`, fixe le
profil de tous les points d'entrée qui dessinent.

## Décision

**B.** Le réglage `theme` est de portée `Binaire`. Les greffons ne le passent pas ; le
greffon zsh se contente de l'**exporter** quand l'utilisateur l'a posé, pour qu'un
`JIGGER_THEME=terminal` écrit sans `export` avant le `source` — la forme que la
documentation donne pour tous les réglages — parvienne au binaire. PowerShell n'a rien à
faire : `$env:` est déjà l'environnement des processus fils.

Le thème « terminal » se réalise en **plafonnant le profil à ANSI** (`ui.Profil`) : sa
palette est celle que le profil 16 couleurs sert déjà, il n'y en a pas de seconde à
entretenir, et `estompe` suit le thème sans le connaître.

## Justification

- **Pas de panne silencieuse.** Un binaire plus ancien ignore une variable qu'il ne lit
  pas : le popup reste sombre, mais il reste.
- **Tous les écrans suivent.** Un seul appel à `lipgloss.SetColorProfile` dans le binaire ;
  `TestAucunPointDEntreeNEchappeAuTheme` refuse le suivant.
- **Effet immédiat.** Un changement dans `jigger config` vaut dès la frappe suivante, sans
  rouvrir de shell : le fichier est relu à chaque appel, pour un coût mesuré en dizaines de
  microsecondes — le chemin de la frappe lit déjà la durée du catalogue winget de la même
  façon.

## Conséquences

- **La bande de la ligne courante disparaît sous ce thème**, puisqu'elle est un fond
  imposé. Le marqueur `▌` porte seul l'état : estompé au repos, cyan au focus, nom en gras.
  Ces attributs valent aussi en 16 couleurs, où le marqueur au repos et la puce des
  sous-commandes passent en Faint — les seules différences d'octets du banc
  `tests/render-golden.sh`, les profils 24 bits, 256 couleurs et sans couleur restant
  identiques.
- **La bordure ne distingue plus le focus** sous ce thème : lipgloss ne sait pas estomper
  une bordure, et aucune teinte n'est « plus éteinte » qu'une autre sur tous les thèmes.
  Le marqueur, le gras et le pied (`↓ parcourir` / `↑↓ naviguer`) y suffisent.
- **Le défaut des variables non exportées est général** : `JIGGER_PAGER` et
  `JIGGER_CACHE_DIR` en souffrent déjà
  ([#204](https://gitlab.yg-devworks.com/yves/jigger/-/issues/204)). L'export ajouté ici
  pour `JIGGER_THEME` en est un cas particulier ; la correction de fond le dérivera des
  déclarations.
