# jigger.plugin.zsh — assistance aux gestionnaires de paquets dans zsh (Homebrew,
# pacman, yay).
#
# Deux modes, complémentaires :
#
#   • popup vivant — dès que la ligne courante est une commande brew, le sélecteur
#     s'affiche sous le prompt et suit la frappe, sans rien demander. ↓ (ou ^N) fait
#     entrer dans la liste, ↑ (ou ^P) en ressort et rend l'historique, ⇥ insère le
#     candidat courant, ⏎ le pose et exécute la ligne dans la même frappe, ^G ferme le
#     popup pour la ligne en cours. Un texte collé ne l'ouvre pas ; la frappe suivante, si.
#   • Tab classique — quand le popup vivant est éteint (JIGGER_LIVE=0), ⇥ ouvre le
#     sélecteur interactif plein écran (`jigger pick`, avec son filtre en sous-chaîne).
#
# L'affichage est écrit directement sur /dev/tty, sous la ligne de commande. `zle -M`,
# qui aurait laissé zsh gérer l'affichage, n'est pas utilisable : il échappe les
# caractères de contrôle du message, donc les séquences de couleur s'afficheraient en
# clair (« ^[[38;2;… »). On dessine donc à la main, et pour ne jamais faire défiler
# l'écran sous les pieds de zsh — ce qui décalerait tout son affichage — on demande
# d'abord au terminal où est le curseur (DSR) et on n'affiche que ce qui tient dessous.
#
# Installation :
#   source /chemin/vers/jigger.plugin.zsh   # dans ~/.zshrc
# (le binaire `jigger` doit être dans le PATH.)

# Les réglages du fichier de configuration, dictés par le binaire (ADR-0003). Une seule
# implémentation de la préséance existe, et elle est en Go : le greffon ne lit pas le
# fichier, il demande. L'export n'émet que ce que le fichier a fixé — jamais un défaut,
# jamais ce qui est déjà posé, exporté ou non, qui garde le dernier mot (#206).
#
# Il transmet aussi au binaire les réglages que lui lit — JIGGER_PAGER, JIGGER_CACHE_DIR,
# JIGGER_THEME, les durées de cache… — quand ils sont posés sans `export` avant le source,
# comme les guides le disent : une variable de shell n'atteint pas un processus fils (#204).
# La liste vient des déclarations du binaire ; il n'y a rien à ajouter ici pour le prochain.
#
# L'export passe AVANT les défauts : sans quoi ils gagneraient, et le fichier ne servirait à
# rien. Silencieux si le binaire est absent ou trop ancien — il est alors redemandé quand le
# binaire paraît (cf. _jigger_rattraper, #207).
#
# À chaque nouvelle lecture (`source ~/.zshrc`, ou ce rattrapage), les valeurs que le
# greffon avait posées lui-même sont d'abord retirées : rien ne les distinguerait sinon d'un
# choix de l'utilisateur, et un défaut l'emporterait sur le fichier. Une valeur changée
# depuis n'est pas la nôtre, on la garde.
typeset -gA _jigger_poses
typeset -gi _jigger_lus=0       # 1 si l'export a répondu : les réglages sont les bons

# _jigger_defaut <nom> <valeur> pose un défaut et le retient. Tout réglage déclaré côté
# binaire (internal/config/reglages.go) passe par elle, jamais par « : ${X:=…} ».
_jigger_defaut() {
  [[ -n ${(P)1-} ]] && return 0
  typeset -g "$1=$2"
  _jigger_poses[$1]=$2
}

# Le dossier de cache, résolu comme os.UserCacheDir() côté Go — qui sur macOS ignore
# XDG_CACHE_HOME. `jigger prompt --path` donnerait le chemin exact, mais l'interroger
# coûterait un fork, et ce greffon en refuse un au chargement du shell.
_jigger_cache_dir() {
  [[ -n ${JIGGER_CACHE_DIR-} ]] && return
  if [[ $OSTYPE == darwin* ]]; then
    _jigger_defaut JIGGER_CACHE_DIR "$HOME/Library/Caches/jigger"
  else
    _jigger_defaut JIGGER_CACHE_DIR "${XDG_CACHE_HOME:-$HOME/.cache}/jigger"
  fi
}

# _jigger_lire_reglages pose tous les réglages : le shell, puis le fichier, puis les défauts.
# Des `if` plutôt que des `&&` : elle se joue aussi dans un widget, chez qui a pu poser
# `err_exit`.
_jigger_lire_reglages() {
  local nom lignes
  for nom in ${(k)_jigger_poses}; do
    if [[ ${(P)nom-} == "$_jigger_poses[$nom]" ]]; then unset $nom; fi
  done
  _jigger_poses=()

  # Le nom du binaire est donné ici sans être posé : le fichier a le droit de le fixer (bin).
  if lignes=$(command "${JIGGER_BIN:-jigger}" config --export 2>/dev/null); then
    _jigger_lus=1
  else
    _jigger_lus=0
  fi
  eval "$lignes"

  # Le binaire à employer.
  _jigger_defaut JIGGER_BIN jigger
  # Touche du sélecteur classique / d'insertion (par défaut Tab). Surcharge possible avant
  # le source :  JIGGER_KEY='^ '   # Ctrl-Espace
  _jigger_defaut JIGGER_KEY '^I'
  # Popup vivant. JIGGER_LIVE=0 revient au comportement « Tab seulement » — utile pour
  # isoler un conflit avec un autre plugin de ligne d'édition.
  _jigger_defaut JIGGER_LIVE 1
  # Candidats affichés dans le popup vivant.
  _jigger_defaut JIGGER_ROWS 8
  # En dessous de cette largeur de terminal, le cadre n'a plus de sens : on n'affiche rien.
  _jigger_defaut JIGGER_MIN_COLUMNS 30
  # Poser « sudo » en tête d'une opération pacman qui exige root, au moment de l'exécuter.
  # JIGGER_SUDO=0 le désarme — pour une règle sudoers sans mot de passe, un alias maison,
  # ou une machine où l'on est déjà root (cf. _jigger_besoin_sudo).
  _jigger_defaut JIGGER_SUDO 1
  _jigger_cache_dir
  # Les commandes qui arment le popup (cf. _jigger_armer_commandes).
  _jigger_defaut JIGGER_COMMANDS 'brew pacman yay ssh scp sftp'
  # Le bloc de prompt, et l'âge du cache (secondes) au-delà duquel il relance un
  # rafraîchissement détaché.
  _jigger_defaut JIGGER_PROMPT 0
  _jigger_defaut JIGGER_PROMPT_TTL 1800
}
_jigger_lire_reglages

# La langue des messages du greffon. Même ordre que le binaire : JIGGER_LANG, puis les
# variables POSIX, puis l'anglais.
#
# L'export n'est pas décoratif : les réglages de jigger se posent sans lui (JIGGER_ROWS=12
# avant le source) parce que le greffon les lit lui-même, mais celui-ci doit atteindre le
# *binaire*, sans quoi le popup parlerait une autre langue que ces messages.
#
# Gardes ${VAR-} plutôt que $VAR nu : sous `setopt nounset` (que certains utilisateurs
# posent), référencer une variable non définie est une erreur.
#
# Même découpage que côté binaire (internal/i18n/i18n.go, fonction depuisCode) : on
# minuscule avant de couper, et on coupe au premier `_`, `-` ou `.` — pas seulement `_`
# et `.` — sans quoi « FR » ou « fr-FR » resteraient anglais ici tout en étant français
# pour le binaire.
#
# La résolution doit aussi *continuer* d'une variable à l'autre quand celle-ci ne porte
# pas un code reconnu — exactement ce que fait depuisCode(), appelée en boucle par
# resoudre() côté binaire (internal/i18n/i18n.go). Un simple ${JIGGER_LANG:-${LC_ALL:-…}}
# s'arrêtait à la première variable *non vide*, reconnue ou pas : avec JIGGER_LANG=ja (une
# langue que jigger ne sait pas traduire) et LANG=fr_FR.UTF-8, le binaire retombait sur
# LANG et parlait français, tandis que le greffon restait bloqué sur « ja » → anglais sans
# même regarder LANG. La tâche 7 (vérification croisée sous plusieurs locales) l'a
# débusqué : la « valeur inconnue » de son tableau de parité (ja) est justement le cas que
# l'ancien code manquait.
_jigger_choisir_langue() {
  local candidat code
  typeset -g _jigger_lang=en
  if [[ -n ${JIGGER_LANG-} ]]; then
    export JIGGER_LANG
  fi
  for candidat in "${JIGGER_LANG-}" "${LC_ALL-}" "${LC_MESSAGES-}" "${LANG-}"; do
    # depuisCode commence par un TrimSpace ; `read` sans -r n'existe pas ici, mais IFS=…
    # read -r fait le même office sans extendedglob ni dépendance externe — un aller-retour
    # par un here-string, qui laisse IFS à sa valeur normale une fois la commande finie
    # (l'affectation ne porte que sur elle).
    IFS=$' \t\n' read -r candidat <<< "$candidat"
    [[ -n $candidat ]] || continue
    code=${${(L)candidat}%%[_.-]*}
    if [[ $code == fr || $code == en ]]; then
      _jigger_lang=$code
      break
    fi
  done
}
_jigger_choisir_langue

# ── Vérifications d'installation, faites à l'USAGE ────────────────────────────────────

# Ces deux vérifications — le binaire est joignable, et sa version comprend ce que ce
# greffon lui demande — se faisaient au CHARGEMENT, et désarmaient le greffon par un
# `return` pour toute la vie du shell.
#
# C'était un piège silencieux. Le binaire absent à cet instant précis — formule Homebrew
# déliée, PATH pas encore complet, chantier en cours, `make install` qui va suivre — et le
# popup ne revenait plus jamais, alors que le message qui l'annonçait avait défilé depuis
# longtemps. Il ne restait que le symptôme : « le sélecteur SSH ne marche plus ». Rouvrir
# un terminal réparait, ce qui rendait la cause d'autant plus difficile à relier à l'effet.
# (#184)
#
# Elles sont donc faites à l'usage, et le verdict POSITIF seul est mémorisé : une fois le
# binaire vu et sa version acceptée, le coût retombe à une comparaison d'entier. Le verdict
# négatif n'est jamais mémorisé — c'est précisément ce qui fait qu'un `make install`, un
# `brew link` ou un PATH corrigé en cours de session est pris en compte dès la frappe
# suivante, sans rouvrir de terminal.
#
# `$JIGGER_BIN`, et non « jigger » en dur : ce réglage existe précisément pour désigner un
# binaire que le PATH ne donne pas. Le test en dur rendait le greffon inactif en annonçant
# un binaire « introuvable » qui, lui, marchait très bien : tous les autres appels du
# fichier honoraient JIGGER_BIN, celui-ci seul l'ignorait. (#172)

# La version que ce greffon exige du binaire. À relever **avec** la version du binaire, à
# chaque fois que le greffon se met à demander quelque chose de neuf : 0.9.0 pour le
# bilinguisme, 0.11.0 pour « render --regex », que le greffon passe dès qu'on bascule en
# expression rationnelle. Un binaire 0.8.0 ne parle que français, tandis que ce greffon
# sait dire ses messages dans les deux langues : les deux parleraient alors des langues
# différentes dans la même fenêtre — précisément ce que l'internationalisation existe pour
# empêcher.
typeset -g JIGGER_VERSION_REQUISE=0.11.0
autoload -Uz is-at-least

typeset -g _jigger_bon=0        # 1 dès que binaire et version ont été acceptés
typeset -g _jigger_vu=0         # 1 si le verdict NÉGATIF a déjà été rendu sur cette ligne
typeset -g _jigger_dit=''       # la dernière plainte émise, pour ne pas la répéter

# _jigger_plainte dit une fois ce qui ne va pas, là où l'utilisateur regarde.
#
# `zle -M` et non `print -u2` quand on est dans un widget : écrire sur stderr depuis zle
# abîme la ligne en cours d'édition. Hors widget — au chargement, si quelque chose appelle
# de là — stderr reste le bon canal.
#
# Une seule fois par MESSAGE, et non par shell : si le binaire réapparaît puis se révèle
# trop ancien, la seconde raison mérite d'être dite. Répéter la même, en revanche, serait
# du harcèlement à chaque frappe.
_jigger_plainte() {
  [[ $_jigger_dit == "$1" ]] && return 0
  _jigger_dit=$1
  if zle 2>/dev/null; then
    zle -M -- "$1"
  else
    print -u2 -- "$1"
  fi
}

# _jigger_utilisable rend vrai si le binaire est joignable ET assez récent.
#
# Trois granularités, et chacune répond à un coût précis :
#
#   • verdict POSITIF, mémorisé pour toujours — une fois le binaire vu et sa version
#     acceptée, plus rien n'est mesuré : le coût retombe à une comparaison d'entier ;
#   • verdict NÉGATIF, mémorisé pour la LIGNE en cours seulement — sans quoi un binaire
#     trop ancien ferait payer un `--version`, donc un sous-processus, à CHAQUE frappe.
#     La ligne est la bonne granularité : un `make install` ou un `brew link` se fait
#     entre deux invites, jamais au milieu d'une frappe ;
#   • la plainte, dite une fois par message (cf. _jigger_plainte).
#
# Le négatif n'est donc jamais définitif, et c'est tout l'objet de #184 : le popup repart
# à la ligne suivante, sans rouvrir de terminal.
_jigger_utilisable() {
  (( _jigger_bon )) && return 0
  (( _jigger_vu )) && return 1
  _jigger_vu=1

  if ! command -v "$JIGGER_BIN" >/dev/null 2>&1; then
    if [[ $_jigger_lang == fr ]]; then
      _jigger_plainte "jigger : binaire « $JIGGER_BIN » introuvable. Le popup reste en veille ; il repart dès que le binaire est là."
    else
      _jigger_plainte "jigger: binary \"$JIGGER_BIN\" not found. The popup stays idle; it resumes as soon as the binary is there."
    fi
    return 1
  fi

  local v=${${(z)"$(command "$JIGGER_BIN" --version 2>/dev/null)"}[2]}
  # Seul un numéro se compare. `brew install --HEAD` annonce « HEAD-<commit> », dont
  # is-at-least comparait les chiffres : le popup marchait ou non selon le commit (#229).
  # Une version qui n'est pas un nombre est une compilation de développement : acceptée.
  if [[ $v == [0-9]* ]] && ! is-at-least $JIGGER_VERSION_REQUISE $v; then
    if [[ $_jigger_lang == fr ]]; then
      _jigger_plainte "jigger : le binaire $(command -v "$JIGGER_BIN") est en $v, or ce greffon en demande $JIGGER_VERSION_REQUISE. Recompile-le (« make install »), désigne-en un autre par JIGGER_BIN, ou remplace celui du PATH."
    else
      # Le message nomme le binaire fautif ET les deux façons d'en changer : refaire
      # l'installation, ou désigner un autre binaire par JIGGER_BIN. Sans cette seconde
      # mention, quelqu'un dont le PATH privilégie un jigger plus ancien n'a aucune piste.
      _jigger_plainte "jigger: the binary at $(command -v "$JIGGER_BIN") is $v, but this plugin requires $JIGGER_VERSION_REQUISE. Rebuild it (\"make install\"), set JIGGER_BIN to another one, or replace the one in PATH."
    fi
    return 1
  fi

  _jigger_bon=1
  if (( ! _jigger_lus )); then
    _jigger_rattraper || return 1
  fi
  return 0
}

# _jigger_rattraper lit la configuration quand le binaire n'était pas là pour la donner au
# chargement (#207), et refait ce que le chargement avait déduit des seuls défauts : la
# langue, les commandes surveillées, les touches, le bloc de prompt. Une seule fois, au
# premier verdict positif. Rend non-zéro si le fichier désigne un autre binaire (`bin`) et
# que celui-là n'est pas utilisable.
_jigger_rattraper() {
  local bin=$JIGGER_BIN cle=$JIGGER_KEY vivant=$JIGGER_LIVE
  local -i eteint=0
  # Zéro parmi nos propres valeurs : le popup a été éteint parce que ce terminal ne répond
  # pas (_jigger_eteindre). C'est un constat, pas un défaut : il survit à la lecture.
  if [[ ${_jigger_poses[JIGGER_LIVE]-} == 0 ]]; then eteint=1; fi

  _jigger_lire_reglages
  if (( eteint )); then _jigger_eteindre; fi
  _jigger_choisir_langue
  _jigger_armer_commandes

  if [[ $JIGGER_KEY != "$cle" ]]; then
    _jigger_rendre "$cle"
    _jigger_prendre "$JIGGER_KEY" _jigger_widget
  fi
  # `live = 0` dans le fichier : lues à temps, ces touches n'auraient pas été prises.
  if (( vivant && ! JIGGER_LIVE )); then
    for cle in ${(k)_jigger_avant}; do
      if [[ $cle != "$JIGGER_KEY" ]]; then _jigger_rendre "$cle"; fi
    done
  fi
  if (( JIGGER_PROMPT )); then _jigger_armer_prompt; fi

  if [[ $JIGGER_BIN != "$bin" ]]; then
    _jigger_bon=0
    _jigger_vu=0
    _jigger_utilisable
    return
  fi
  return 0
}

# jg : l'alias court de la façade. Ajouté à la liste des commandes qui arment le popup —
# sans quoi le widget ne se déclencherait que sur « jigger » en toutes lettres.
alias jg=jigger

autoload -Uz add-zle-hook-widget

# Candidat courant ; -1 : rien n'est choisi. `render` désigne alors le premier — sauf dans une
# liste de noms qui contiennent le mot sans commencer par lui, où personne ne l'a choisi (#220).
typeset -g _jigger_sel=-1
typeset -g _jigger_selline=''   # ligne pour laquelle _jigger_sel a un sens
typeset -g _jigger_dismissed=0  # ^G : popup fermé jusqu'à la fin de la ligne
# Mode de filtre du popup : 0 = préfixe (le comportement historique), 1 = expression
# rationnelle. Il vaut pour la session et non pour la ligne : le titre du cadre affiche
# « [regex] » tant qu'il est actif, donc on ne l'oublie pas — et le rallumer à chaque
# commande serait pénible pour qui s'en sert.
typeset -g _jigger_regex=0
typeset -g _jigger_count=0      # candidats du dernier rendu
typeset -g _jigger_left=''      # LBUFFER après insertion du candidat courant
typeset -g _jigger_ligne=''     # LBUFFER que ce dernier rendu décrit (cf. _jigger_a_jour)
typeset -gi _jigger_enter=1     # ⏎ pose-t-il le candidat ? (champ enter= de render)
typeset -g _jigger_frame=''     # cadre déjà rendu (évite un fork par redisplay)
typeset -g _jigger_key=''       # signature du dernier rendu
typeset -g _jigger_shown=0      # un cadre est-il actuellement à l'écran ?
typeset -g _jigger_row_value='' # ligne écran du curseur (réponse au DSR)
typeset -gi _jigger_dsr_misses=0 # DSR restés sans réponse d'affilée
typeset -gi _jigger_focused=0   # le popup a-t-il le clavier ? (cf. _jigger_step)
typeset -gi _jigger_colle=0     # la ligne vient d'un collage : le popup se tait (#208)
typeset -gi _jigger_rafale=0    # un collage sans balises est en train d'arriver
typeset -gF _jigger_rafale_fin=0 # quand le dernier s'est achevé
typeset -g _jigger_vue=''       # la ligne entière au redessin précédent
typeset -g _jigger_up_widget='' _jigger_down_widget='' # ce que les flèches faisaient
typeset -g _jigger_accept_widget=''                    # ce que ⏎ faisait

# Commandes qui arment le popup vivant. Même réglage et même idiome que les autres —
# posé avant le `source`, il gagne — et mêmes règles que sous PowerShell, où
# JIGGER_COMMANDS existe depuis la façade. Les noms se séparent par des espaces ou des
# virgules, indifféremment : le module PowerShell accepte les deux, ce greffon aussi.
#
# `ssh`, `scp` et `sftp` sont dans le DÉFAUT, pas dans la liste toujours armée du bloc
# suivant. Ce n'est pas un oubli : ce sont des commandes TIERCES, que l'utilisateur peut
# légitimement ne pas vouloir voir interceptées — c'est justement à quoi sert ce réglage
# (ADR-0005). Jusqu'ici la liste était figée par un `typeset -ga` inconditionnel : une
# valeur posée dans ~/.zshrc était écrasée, et le seul recours était ^G, ligne par ligne.
#
# La liste diffère de celle de PowerShell parce que les machines diffèrent : `brew`,
# `pacman` et `yay` ici, `winget` et `scoop` là-bas. Elle ne dépend pas de la
# distribution : un `pacman` tapé sur macOS reste complété — au pire sur un catalogue
# vide —, exactement comme un `brew` tapé sous Windows (cf. managers.All).
#
# Les gestionnaires apportés par un PLUGIN ne peuvent pas figurer dans le défaut : ils
# dépendent de ce qui est installé sur la machine. `jigger warm` les dépose dans
# `plugin-commands`, un mot par ligne, et on les lit ici avec le seul builtin `$(<…)` —
# aucun fork. Un plugin installé mais jamais réchauffé n'est donc pas armé, ce qui est
# cohérent : `jigger warm --all` est la dernière étape de son installation (#140).
#
# JIGGER_PLUGIN_COMMANDS=0 refuse cet armement sans obliger à réécrire JIGGER_COMMANDS en
# entier. C'est l'esprit de l'ADR-0005 : l'utilisateur garde la main sur ce que jigger
# intercepte, et `git` est une commande qu'on peut légitimement vouloir laisser tranquille.
#
# « jigger » et son alias « jg » (posé plus haut) s'ajoutent TOUJOURS à ce que
# l'utilisateur a posé : ce sont les commandes DE jigger, les éteindre serait un défaut,
# et le module PowerShell les force de la même façon. L'expansion d'alias n'a pas encore
# eu lieu tant que la ligne n'est pas exécutée, $LBUFFER contient donc « jg » tel quel —
# c'est lui qu'il faut reconnaître, pas « jigger ».
: "${JIGGER_PLUGIN_COMMANDS:=1}"
_jigger_armer_commandes() {
  local cmd
  typeset -ga _jigger_commands=( ${=JIGGER_COMMANDS//,/ } )
  if (( JIGGER_PLUGIN_COMMANDS )) && [[ -r $JIGGER_CACHE_DIR/plugin-commands ]]; then
    for cmd in ${(f)"$(<$JIGGER_CACHE_DIR/plugin-commands)"}; do
      [[ -n $cmd ]] || continue
      (( ${_jigger_commands[(I)$cmd]} )) || _jigger_commands+=( $cmd )
    done
  fi
  for cmd in jigger jg; do
    (( ${_jigger_commands[(I)$cmd]} )) || _jigger_commands+=( $cmd )
  done
}
_jigger_armer_commandes

_jigger_is_watched() {
  local c
  for c in $_jigger_commands; do
    [[ $LBUFFER == $c || $LBUFFER == "$c "* ]] && return 0
  done
  return 1
}

# Le profil couleur ne peut pas être deviné par jigger : sa sortie est capturée. C'est
# donc le shell, qui connaît $COLORTERM et $TERM, qui tranche.
_jigger_color() {
  # NO_COLOR (no-color.org) : le marqueur ▌ suffit à désigner la ligne courante sans couleur.
  if [[ -n ${NO_COLOR-} ]]; then print -r -- never; return; fi
  case ${COLORTERM-} in
    (*truecolor*|*24bit*) print -r -- truecolor; return ;;
  esac
  case ${TERM-} in
    (*256color*) print -r -- 256 ;;
    (dumb)       print -r -- never ;;
    (*)          print -r -- 16 ;;
  esac
}

# _jigger_fetch appelle le binaire et met à jour l'état. Renvoie non-zéro s'il n'y a rien
# à afficher.
_jigger_fetch() {
  # Seul endroit du popup vivant qui appelle le binaire : le test paresseux y a sa place
  # (#184), même si _jigger_redisplay l'a d'ordinaire déjà fait. Un échec rend non-zéro, ce que l'appelant traite déjà comme « rien
  # à afficher » — la dégradation était donc déjà écrite, il lui manquait ce garde-fou.
  _jigger_utilisable || return 1
  local rows=${1:-$JIGGER_ROWS} out focus=false
  (( _jigger_focused )) && focus=true
  local -a extra=()
  (( _jigger_regex )) && extra=( --regex )
  _jigger_ligne=$LBUFFER
  # JIGGER_PARTOUT dit au binaire que ce greffon sait ne rien choisir (sel=-1) : sans elle,
  # il ne rend pas de liste où aucun candidat n'est désigné (cf. runRender).
  out=$(JIGGER_PARTOUT=1 command "$JIGGER_BIN" render --line "$LBUFFER" --sel "$_jigger_sel" --cols "$COLUMNS" \
        --rows "$rows" --color "$(_jigger_color)" --focus=$focus $extra 2>/dev/null) || return 1

  local -a lines
  lines=("${(@f)out}")
  (( ${#lines} > 1 )) || return 1

  # Métadonnées : des champs clé=valeur séparés par des tabulations, `left=` en dernier
  # car c'est le seul qui peut contenir des espaces.
  local meta=$lines[1]
  _jigger_left=${meta#*$'\t'left=}
  local -A m
  local kv
  for kv in ${(ps:\t:)${meta%$'\t'left=*}}; do m[${kv%%=*}]=${kv#*=}; done
  _jigger_count=${m[count]:-0}
  _jigger_sel=${m[sel]:-0}   # jigger a ramené l'index dans les bornes
  _jigger_enter=${m[enter]:-1}   # absent (binaire plus ancien) : le comportement d'avant
  # Des candidats, et aucun de choisi : le popup n'a pas le clavier. ↑ reste l'historique.
  (( _jigger_count > 0 && _jigger_sel < 0 )) && _jigger_focused=0

  _jigger_frame=${(F)lines[2,-1]}
  return 0
}

# _jigger_eteindre éteint le popup vivant pour CE shell. La variable cesse d'être exportée :
# le terminal muet est celui-ci, pas ceux qu'on lancera d'ici (tmux, une autre fenêtre), où
# le popup resterait éteint sans que rien ne dise pourquoi.
_jigger_eteindre() {
  typeset -g +x JIGGER_LIVE=0
  _jigger_poses[JIGGER_LIVE]=0
}

# _jigger_row demande au terminal la ligne écran du curseur (DSR 6n) et la renvoie.
# Vide si le terminal ne répond pas — on s'abstient alors d'afficher plutôt que de
# dessiner à l'aveugle. Les octets lus qui ne font pas partie de la réponse sont des
# frappes de l'utilisateur arrivées entre-temps : on les rend à zle plutôt que de les
# perdre.
# Le résultat passe par une variable, pas par une substitution de commande : `zle -U`
# doit s'exécuter dans le shell du widget pour rendre les frappes rattrapées — dans un
# sous-shell, elles seraient purement perdues.
_jigger_row() {
  setopt local_options extendedglob
  _jigger_row_value=''
  local reply='' c
  print -n $'\e[6n' >/dev/tty
  # La fin se reconnaît à la réponse entière, pas à son seul « R » : un R tapé ou collé
  # pendant l'attente arrêtait la lecture trop tôt, et tout ce qui était lu se perdait.
  while read -r -t 0.15 -k 1 c 2>/dev/null; do
    reply+=$c
    [[ $c == 'R' && $reply == *$'\e['[0-9]##';'[0-9]##'R' ]] && break
  done
  if [[ $reply == (#b)(*)$'\e['([0-9]##)';'[0-9]##'R' ]]; then
    [[ -n $match[1] ]] && zle -U -- "$match[1]"   # frappes arrivées entre-temps
    _jigger_row_value=$match[2]
    _jigger_dsr_misses=0
    return 0
  fi
  [[ -n $reply ]] && zle -U -- "$reply"   # pas de réponse : ce ne sont que des frappes
  # Un terminal qui ne répond pas coûterait le délai d'attente à chaque frappe : au bout
  # de deux essais, on éteint le popup vivant pour la session (⇥ reste disponible).
  (( _jigger_dsr_misses += 1 ))
  if (( _jigger_dsr_misses >= 2 )); then
    _jigger_eteindre
    _jigger_erase
  fi
  return 1
}

# _jigger_draw écrit le cadre sous la ligne de commande puis remet le curseur là où il
# l'a pris (DECSC/DECRC). Le contenu déjà là, sous le cadre, est effacé (ED) : un cadre
# précédent plus haut ne laisse donc pas de résidu.
_jigger_draw() {
  local frame=$1
  { print -n $'\e7\r\n'
    print -rn -- ${frame//$'\n'/$'\e[K\r\n'}
    print -n $'\e[K\e[J\e8'
  } >/dev/tty
  _jigger_shown=1
}

# _jigger_room fait la place sous la ligne de commande en poussant l'écran de <n> lignes,
# et rend 0 si la place est faite.
#
# Sans cela, le popup ne s'afficherait pour ainsi dire jamais : dans un terminal en usage,
# le prompt occupe la dernière ligne de l'écran, et il n'y a rien en dessous. On fait donc
# ce que fait n'importe quel sélecteur en incrustation (fzf --height, entre autres) : on
# défile.
#
# Le curseur, lui, doit rester sur la ligne de commande — laquelle a monté de <n>. D'où le
# `\e[nA` final : `\e8` (DECRC) ramène à la position *absolue* mémorisée, que le
# défilement a laissée <n> lignes trop bas. Rien de tout cela ne trouble zle, qui se
# déplace en relatif à partir de là où il a laissé le curseur.
_jigger_room() {
  local -i n=$1
  (( n > 0 )) || return 0
  # On ne pousse jamais la ligne de commande hors de l'écran : le prompt, qui peut tenir
  # sur plusieurs lignes, doit rester lisible — et c'est là que zle redessine.
  (( n > _jigger_row_value - 1 )) && n=$(( _jigger_row_value - 1 ))
  (( n > 0 )) || return 1
  { print -n $'\e7\e['$LINES';1H'
    repeat $n print -n $'\n'
    print -n $'\e8\e['$n'A'
  } >/dev/tty
  # La ligne de commande a monté, et le cadre déjà dessiné avec elle : il est toujours
  # juste en dessous, donc toujours à effacer le moment venu (_jigger_shown ne bouge pas).
  _jigger_row_value=$(( _jigger_row_value - n ))
  return 0
}

# _jigger_erase efface tout ce qui est sous la ligne de commande.
_jigger_erase() {
  (( _jigger_shown )) || return
  print -n $'\e7\r\n\e[J\e8' >/dev/tty
  _jigger_shown=0
}

# _jigger_collage rend 0 si la ligne vient d'un collage, et que le popup doit donc se
# taire. Coller, c'est poser un texte déjà écrit : il n'y a rien à compléter, et ⏎ ne doit
# rien y changer (#208). Le silence dure tant que la ligne reste telle que collée ; la
# première modification à la main rend le popup, et ⇥ aussi (cf. _jigger_widget).
#
# Deux sortes de collage :
#
#   • balisé — le cas ordinaire : le terminal encadre le texte et zsh le pose d'un coup par
#     le widget `bracketed-paste`. On lit son NOM dans $LASTWIDGET plutôt que d'envelopper
#     le widget : oh-my-zsh et d'autres le remplacent, parfois après nous, mais gardent ce
#     nom.
#   • nu — le terminal ne balise pas, et le texte arrive comme une frappe très rapide. On
#     le reconnaît à ce qui attend déjà derrière le caractère qu'on vient d'insérer. Six
#     octets, et non un seul : à un ou deux caractères d'avance, c'est quelqu'un qui tape
#     plus vite que le popup ne se dessine. Un collage plus court que cela passe donc pour
#     une frappe.
_jigger_collage() {
  local avant=$_jigger_vue
  local -i attente=$(( PENDING + KEYS_QUEUED_COUNT ))
  _jigger_vue=$BUFFER

  if (( ! _jigger_rafale )); then
    [[ $BUFFER == "$avant" ]] && return $(( ! _jigger_colle ))
    if [[ ${LASTWIDGET-} != bracketed-paste ]]; then
      # Un long collage nu arrive en plusieurs morceaux : ce qui suit la fin du précédent
      # de trop près pour une main en est la suite.
      if [[ ${LASTWIDGET-} == *self-insert* ]] && (( ${#BUFFER} > ${#avant} )) &&
         (( attente >= 6 || EPOCHREALTIME - _jigger_rafale_fin < 0.03 )); then
        _jigger_rafale=1
      else
        _jigger_colle=0
        return 1
      fi
    fi
  fi
  if (( _jigger_rafale && attente == 0 )); then
    _jigger_rafale=0
    _jigger_rafale_fin=$EPOCHREALTIME
  fi

  # Ce que le popup savait d'avant le collage ne vaut plus pour cette ligne.
  _jigger_colle=1
  _jigger_focused=0
  _jigger_count=0
  _jigger_frame=''
  _jigger_key=''
  return 0
}

# Popup effectivement à l'écran ?
_jigger_active() {
  (( JIGGER_LIVE )) || return 1
  (( _jigger_dismissed || _jigger_colle )) && return 1
  _jigger_is_watched || return 1
  (( _jigger_count > 0 ))
}

# _jigger_a_jour : le dernier rendu décrit-il bien la ligne ? Sinon il est refait.
#
# Il a une frappe de retard quand le terminal n'a pas dit à temps où est le curseur : rien
# n'a été redessiné, et `left` porte encore le candidat du mot d'avant. « brew install pla »,
# un « y » dans ce trou, et ⏎ lançait `brew install plan9port`.
_jigger_a_jour() {
  [[ $_jigger_ligne == "$LBUFFER" ]] && return 0
  _jigger_sel=-1
  _jigger_selline=$LBUFFER
  if ! _jigger_fetch; then
    _jigger_frame=''
    _jigger_count=0
  fi
  _jigger_active
}

# Hook de redisplay : c'est lui qui fait vivre le popup. Il est appelé à chaque redessin
# de la ligne, donc à chaque frappe ; on ne relance le binaire que si la ligne, la
# sélection ou la géométrie ont bougé — le reste du temps, on réaffiche le cadre déjà
# rendu.
_jigger_redisplay() {
  (( JIGGER_LIVE )) || return
  # En premier : cette fonction suit la ligne d'un redessin à l'autre, même quand elle
  # n'est pas celle d'un gestionnaire.
  if _jigger_collage; then
    _jigger_erase
    return
  fi
  # Avant toute mesure : le premier verdict positif peut lire la configuration (#207), et le
  # premier cadre doit déjà avoir la hauteur qu'elle donne — ou ne pas paraître du tout.
  if (( ! _jigger_bon && ! _jigger_dismissed )) && _jigger_is_watched; then
    if ! _jigger_utilisable; then
      _jigger_erase
      return
    fi
  fi
  if (( ! JIGGER_LIVE || _jigger_dismissed )) || ! _jigger_is_watched || (( COLUMNS < JIGGER_MIN_COLUMNS )); then
    _jigger_erase
    return
  fi

  # Où est le curseur ? De sa position dépend le nombre de lignes qu'on peut occuper
  # sans faire défiler l'écran (ce qui décalerait tout l'affichage de zsh).
  _jigger_row || return
  # 2 lignes de décor : les bordures, qui portent le titre et les touches (cf. Frame.Render).
  local -i fits=$(( LINES - _jigger_row_value - 2 ))
  # Pas la place : on la fait, en poussant l'écran. Si le défilement échoue, on se
  # contente de ce qu'il reste — et de rien du tout s'il ne reste rien.
  if (( fits < JIGGER_ROWS )); then
    _jigger_room $(( JIGGER_ROWS - fits ))
    fits=$(( LINES - _jigger_row_value - 2 ))
  fi
  if (( fits < 1 )); then
    _jigger_erase
    return
  fi
  local -i rows=$(( fits < JIGGER_ROWS ? fits : JIGGER_ROWS ))

  # Changer la ligne change la liste : ce qui était choisi ne l'est plus.
  if [[ $LBUFFER != $_jigger_selline ]]; then
    _jigger_sel=-1
    _jigger_selline=$LBUFFER
  fi

  # La clé porte TOUT ce dont le cadre dépend — le mode de filtre compris, sans quoi
  # une bascule ^R ne redessinerait rien : la ligne, elle, n'a pas changé.
  local reste="$COLUMNS|$rows|$_jigger_regex"
  if [[ "$LBUFFER|$_jigger_sel|$_jigger_focused|$reste" != $_jigger_key ]]; then
    _jigger_key="$LBUFFER|$_jigger_sel|$_jigger_focused|$reste"
    _jigger_fetch $rows || { _jigger_frame=''; _jigger_count=0; _jigger_erase; return }
    # Le rendu a dit quel candidat est courant : la clé le suit, sans quoi le redessin
    # suivant relancerait le binaire pour le même cadre.
    _jigger_key="$LBUFFER|$_jigger_sel|$_jigger_focused|$reste"
  fi
  [[ -n $_jigger_frame ]] && _jigger_draw "$_jigger_frame"
}

# _jigger_step décide de ce que fait une flèche, et rend 0 si le popup l'a prise. C'est
# là que vit le focus, et la règle tient en deux phrases :
#
#   • ↓ fait entrer dans la liste (et y descend). Le popup a dès lors le clavier. Là où
#     rien n'était choisi, elle va sur le premier candidat : c'est ce geste qui choisit.
#   • ↑ y remonte, et rend la main dès qu'on est déjà sur le premier candidat.
#
# Hors focus, les deux flèches restent l'historique — c'est le point : on ne perd pas
# l'historique parce qu'un popup est ouvert. Le cadre montre où en est le focus (ligne
# courante soulignée ou au repos), sans quoi la règle serait invisible.
_jigger_step() {
  _jigger_active || return 1
  if (( $1 > 0 )); then
    _jigger_focused=1
    (( _jigger_sel++ ))
  else
    (( _jigger_focused )) || return 1   # popup ouvert, mais pas au clavier
    if (( _jigger_sel > 0 )); then
      (( _jigger_sel-- ))
    else
      _jigger_focused=0
    fi
  fi
  _jigger_selline=$LBUFFER
  return 0
}

# ↑↓ : au popup s'il a (ou prend) le clavier, sinon au widget qui les tenait avant nous —
# celui de l'historique, ou celui qu'un autre plugin y a mis.
_jigger_down() { _jigger_step 1  || zle ${_jigger_down_widget:-.down-line-or-history} }
_jigger_up()   { _jigger_step -1 || zle ${_jigger_up_widget:-.up-line-or-history} }

# ^N / ^P : les mêmes, pour qui les préfère aux flèches.
# ^R bascule le mode de filtre — mais seulement quand le popup est là pour en profiter.
# Sinon la touche retourne à ce qu'elle faisait : la recherche inverse dans l'historique.
# C'est la règle générale de jigger (A-19) : prendre une touche tant qu'on a le clavier,
# et la rendre sinon.
_jigger_toggle_regex() {
  # Le bon critère est « le popup vaut pour cette ligne », pas « il y a des candidats » :
  # c'est justement quand la liste est vide qu'on veut changer de mode.
  if (( JIGGER_LIVE )) && (( ! _jigger_dismissed && ! _jigger_colle )) && _jigger_is_watched; then
    _jigger_regex=$(( ! _jigger_regex ))
    _jigger_sel=-1
    zle -R
    return 0
  fi
  zle ${_jigger_regex_widget:-.history-incremental-search-backward}
}

_jigger_next() { _jigger_step 1  || zle .down-line-or-history }
_jigger_prev() { _jigger_step -1 || zle .up-line-or-history }

# _jigger_bound_widget rend le widget déjà lié à une séquence, pour le lui rendre quand
# le popup n'a pas le focus. Échoue si la touche est libre — ou si elle est déjà à nous,
# ce qui arriverait en re-sourçant le plugin : on s'appellerait en boucle.
_jigger_bound_widget() {
  local -a champs
  champs=( ${(z)"$(bindkey -- "$1" 2>/dev/null)"} )
  (( ${#champs} >= 2 )) || return 1
  local w=${(Q)champs[2]}
  [[ -z $w || $w == undefined-key || $w == _jigger_* ]] && return 1
  print -r -- $w
}

# _jigger_prendre <touche> <widget> lie une touche, et retient ce qu'elle faisait ;
# _jigger_rendre <touche> le lui rend. Seulement si elle est encore à nous : qui l'a reprise
# depuis la garde. `bindkey -L` écrit la commande qui refait la liaison, macros comprises.
#
# On ne retient que si la configuration n'a pas pu être lue : c'est le seul cas où une touche
# se rend (cf. _jigger_rattraper), et chaque relevé coûte un fork à l'ouverture du shell.
typeset -gA _jigger_avant
_jigger_prendre() {
  local avant
  if (( ! _jigger_lus )); then
    avant=$(bindkey -L -- "$1")
    if [[ $avant != *' _jigger_'* ]]; then _jigger_avant[$1]=$avant; fi
  fi
  bindkey "$1" $2
}
_jigger_rendre() {
  if [[ -n ${_jigger_avant[$1]-} && $(bindkey -L -- "$1") == *' _jigger_'* ]]; then
    eval "$_jigger_avant[$1]"
  fi
}

# _jigger_completable : ⏎ a-t-il un candidat à poser dans la ligne avant de l'exécuter ?
#
# La règle vaut pour tout l'arbre de sélection, et à tous ses niveaux — sous-commande,
# option, nom de paquet : ⏎ complète la dernière partie, puis exécute, en **une seule
# frappe**. « brew u ⏎ » lance donc `brew uninstall`. Presser ⏎, c'est dire « pars », et
# la ligne part — complétée si un candidat était désigné, telle quelle sinon, sans qu'on
# se demande à sa place si elle est correcte.
#
# Sauf quand rien n'a été choisi, et `render` le dit (enter=0) : au mot vide sans le focus —
# `brew uninstall ␣⏎` part telle quelle au lieu de désinstaller le premier paquet venu —, et
# dans une liste de noms qui contiennent le mot, tant que ↓ n'y est pas entrée.
#
# Reste à ne pas réécrire une ligne qui porte déjà son candidat : c'est tout ce que dit la
# comparaison ci-dessous.
#
# $LBUFFER est cité, et il le faut : à droite d'un `!=` dans un `[[ ]]`, zsh traite son
# opérande comme un **motif**. Une ligne qui porte un `*` ou un `[` — « scoop update * »,
# entre autres — se comparerait alors par glob, et la règle se tromperait.
_jigger_completable() {
  _jigger_active && _jigger_a_jour || return 1
  (( _jigger_enter )) || return 1
  [[ -n $_jigger_left && $_jigger_left != "$LBUFFER" ]]
}

# ⏎ : pose le candidat courant s'il y en a un, puis accepte la ligne — toujours. Accepter,
# c'est rendre la touche au widget qui la tenait avant nous — accept-line, ou ce qu'un
# autre greffon y a mis (zsh-autosuggestions enveloppe le sien) : c'est la règle générale
# de jigger (A-19), prendre une touche tant qu'on a le clavier, et la rendre autrement.
#
# Un `if`, et non `_jigger_completable && _jigger_insert` : chez qui pose `setopt
# err_exit`, une condition qui échoue dans un `&&` n'est pas exempte — la condition d'un
# `if`, elle, l'est toujours.
_jigger_accept() {
  if _jigger_completable; then
    _jigger_insert
  fi
  _jigger_elever
  zle ${_jigger_accept_widget:-.accept-line}
}

# ^G : ferme le popup jusqu'à la fin de la ligne. Sans popup, c'est l'abandon habituel.
_jigger_dismiss() {
  if _jigger_active; then
    _jigger_dismissed=1
    _jigger_focused=0
    _jigger_frame=''
    _jigger_erase
  else
    zle .send-break
  fi
}

# _jigger_insert pose le candidat courant dans la ligne : c'est le geste de ⇥, et celui que
# ⏎ emprunte avant d'exécuter (cf. _jigger_completable). Une seule écriture de $LBUFFER,
# donc, pour les deux touches.
_jigger_insert() {
  LBUFFER=$_jigger_left
  # zsh-autosuggestions garde sa proposition dans POSTDISPLAY et ne la recalcule qu'aux
  # widgets qu'il enveloppe — les nôtres n'en sont pas. Sans cette ligne, la suggestion
  # calculée AVANT l'insertion reste affichée telle quelle, collée derrière le candidat
  # qu'on vient de poser : « ssh aquarium » suivi d'un « debian13 » périmé se lit
  # « ssh aquariumdebian13 ». La commande exécutée reste juste — POSTDISPLAY n'est pas la
  # ligne — mais on ne demande pas à l'utilisateur de le savoir. (#185)
  #
  # POSTDISPLAY plutôt que ZSH_AUTOSUGGEST_CLEAR_WIDGETS : la variable zle existe
  # toujours dans un widget, l'effacer ne coûte rien quand aucun greffon ne l'utilise, et
  # cela ne dépend ni de la présence de zsh-autosuggestions ni de l'ordre dans lequel il
  # est sourcé. Le tableau, lui, doit être garni AVANT son initialisation.
  POSTDISPLAY=''
  _jigger_key=''          # la ligne a changé : le cadre est à refaire
  _jigger_selline=$LBUFFER
  _jigger_sel=-1
}

# ⇥ : insère le candidat courant s'il y en a un — pas dans une liste où rien n'est choisi :
# ⇥⏎ est un réflexe, et y installerait un inconnu. Sinon sélecteur classique sur une
# ligne brew (ou popup refermé), et complétion zsh normale partout ailleurs.
_jigger_widget() {
  if _jigger_active && _jigger_a_jour && (( _jigger_sel >= 0 )); then
    _jigger_insert
    return
  fi

  if ! _jigger_is_watched; then
    zle expand-or-complete
    return
  fi

  if (( JIGGER_LIVE )); then
    # Popup fermé par ^G, ou tu par un collage : ⇥ le rouvre. Pas une tabulation prise
    # DANS un collage, en revanche : personne ne l'a frappée.
    if (( _jigger_dismissed || (_jigger_colle && ! _jigger_rafale) )); then
      _jigger_dismissed=0
      _jigger_colle=0
      _jigger_key=''
      return
    fi
    # Popup allumé mais sans rien à insérer — aucun candidat, aucun de choisi, ou pas la
    # place de l'afficher. ⇥ rend alors la main à la complétion du shell. Surtout pas au sélecteur
    # plein écran : il dessinerait par-dessus le prompt et attendrait une touche, ce qui
    # n'a rien à voir avec ce qu'on vient de demander.
    zle expand-or-complete
    return
  fi

  # JIGGER_LIVE=0 : le sélecteur plein écran, celui qu'on a explicitement choisi. Il
  # possède le terminal le temps du choix.
  # Même test qu'en popup vivant, l'autre chemin qui lance le binaire. Sans lui, ⇥ sur un
  # binaire absent lancerait une substitution de commande vide et poserait une ligne vide.
  if ! _jigger_utilisable; then
    zle expand-or-complete
    return
  fi

  local out ret
  out="$(command "$JIGGER_BIN" pick "$LBUFFER")"
  ret=$?

  # 2 = annulé, ou sortie vide : on ne touche à rien.
  if (( ret == 2 )) || [[ -z "$out" ]]; then
    zle reset-prompt
    return
  fi

  LBUFFER="$out"
  POSTDISPLAY=''          # même suggestion périmée qu'en popup vivant (#185)
  zle reset-prompt

  # 10 = la commande est complète → on l'exécute directement (↩ dans le sélecteur).
  # Même élévation qu'en popup vivant : les deux chemins qui LANCENT la portent, et eux
  # seuls. Un `if` plutôt qu'un `&&`, pour la même raison que dans _jigger_accept.
  if (( ret == 10 )); then
    _jigger_elever
    zle accept-line
  fi
}

# Remise à zéro à chaque nouvelle ligne : ^G ne vaut que pour la ligne où il a été frappé.
# ⏎ : la commande va s'exécuter et écrire sous le prompt — on efface le cadre avant,
# sinon sa sortie se mélangerait au cadre.
_jigger_line_finish() { _jigger_erase }

_jigger_line_init() {
  _jigger_vu=0      # le verdict négatif ne vaut que pour une ligne (cf. _jigger_utilisable)
  _jigger_shown=0   # nouvelle ligne : l'écran a défilé, il n'y a plus rien à effacer
  _jigger_sel=-1
  _jigger_selline=''
  _jigger_focused=0
  _jigger_dismissed=0
  _jigger_colle=0
  _jigger_rafale=0
  _jigger_vue=''
  _jigger_count=0
  _jigger_frame=''
  _jigger_key=''
}

zle -N _jigger_widget
zle -N _jigger_next
zle -N _jigger_prev
zle -N _jigger_up
zle -N _jigger_down
zle -N _jigger_dismiss
zle -N _jigger_toggle_regex
zle -N _jigger_accept

_jigger_prendre "$JIGGER_KEY" _jigger_widget
if (( JIGGER_LIVE )); then
  _jigger_prendre '^N' _jigger_next
  _jigger_prendre '^P' _jigger_prev
  _jigger_prendre '^G' _jigger_dismiss
    # ^R : on relève d'abord ce qu'il faisait, puis on le prend — comme les flèches.
    # Hors popup, la touche retourne à ce widget-là (A-19).
    typeset -g _jigger_regex_widget=$(_jigger_bound_widget '^R')
    _jigger_prendre '^R' _jigger_toggle_regex

  # Les flèches : on relève d'abord ce qu'elles faisaient, puis on les prend. Les deux
  # formes des séquences (mode normal et mode application) sont couvertes, plus celle
  # que déclare le terminfo — c'est ce que fait zsh lui-même.
  typeset -ga _jigger_up_keys=( '^[[A' '^[OA' )
  typeset -ga _jigger_down_keys=( '^[[B' '^[OB' )
  if zmodload -i zsh/terminfo 2>/dev/null; then
    [[ -n ${terminfo[kcuu1]-} ]] && _jigger_up_keys+=( ${terminfo[kcuu1]} )
    [[ -n ${terminfo[kcud1]-} ]] && _jigger_down_keys+=( ${terminfo[kcud1]} )
  fi
  for _jigger_k in $_jigger_up_keys;   do _jigger_up_widget=$(_jigger_bound_widget $_jigger_k)   && break; done
  for _jigger_k in $_jigger_down_keys; do _jigger_down_widget=$(_jigger_bound_widget $_jigger_k) && break; done
  for _jigger_k in $_jigger_up_keys;   do _jigger_prendre $_jigger_k _jigger_up;   done
  for _jigger_k in $_jigger_down_keys; do _jigger_prendre $_jigger_k _jigger_down; done

  # ⏎ : même traitement que les flèches. Les deux séquences que les terminaux envoient
  # pour la touche Entrée (^M en mode ordinaire, ^J quand le retour chariot est traduit)
  # sont prises ; le repli relevé sur la première qui en a un vaut pour les deux, ces
  # deux séquences désignant la même touche.
  typeset -ga _jigger_accept_keys=( '^M' '^J' )
  for _jigger_k in $_jigger_accept_keys; do _jigger_accept_widget=$(_jigger_bound_widget $_jigger_k) && break; done
  for _jigger_k in $_jigger_accept_keys; do _jigger_prendre $_jigger_k _jigger_accept; done
  unset _jigger_k
  add-zle-hook-widget line-pre-redraw _jigger_redisplay
  add-zle-hook-widget line-init _jigger_line_init
  add-zle-hook-widget line-finish _jigger_line_finish
fi

# ── Après une commande qui change l'état ──────────────────────────────────────────────
#
# Deux choses vieillissent quand une commande brew passe, et une seule des deux regarde
# le bloc de prompt :
#
#   • le **catalogue** — `brew tap`, `untap` et `update` changent la liste des noms
#     connus. Sans rafraîchissement, une formule fraîchement tapée manquerait à la
#     complétion jusqu'à la péremption du cache (24 h) ;
#   • le **compteur du prompt**, faux dès qu'on installe ou qu'on met à niveau.
#
# La détection est donc ici, hors du bloc oh-my-posh : le catalogue doit être à jour même
# sans JIGGER_PROMPT (c'est le pendant du `warm --installed` du module PowerShell).

# Le TTL (JIGGER_PROMPT_TTL) seul laisserait le compteur mentir une demi-heure après un
# `brew upgrade`. On repère donc les commandes brew qui changent l'état, et on rafraîchit dans la foulée —
# en avant-plan, pour que le prompt qui suit immédiatement l'upgrade soit déjà juste.
# C'est le seul endroit où le plugin fait attendre le prompt (quelques dixièmes de
# seconde, après une commande qui a duré bien plus). JIGGER_PROMPT_SYNC=0 rend ce
# rafraîchissement détaché : plus rien n'attend, mais le compteur ne se corrige qu'au
# prompt suivant.
: "${JIGGER_PROMPT_SYNC:=1}"

zmodload -i zsh/datetime          # $EPOCHSECONDS et $EPOCHREALTIME, sans forker `date`
autoload -Uz add-zsh-hook

typeset -gi _jigger_prompt_dirty=0    # le compteur du prompt est connu faux
typeset -gi _jigger_catalog_dirty=0   # la liste des noms connus est connue fausse

# Sous-commandes qui changent ce que `brew outdated` répondra. `update` en fait partie :
# il ne touche à rien d'installé, mais renouvelle le catalogue, donc la liste des
# obsolètes. `cleanup` et `doctor`, eux, n'y changent rien.
typeset -ga _jigger_brew_mutants=(
  install reinstall uninstall remove rm upgrade update tap untap pin unpin
  bundle autoremove
)
# Celles qui changent la liste des *noms* connus. `install` n'en est pas : elle installe
# un paquet que le catalogue connaissait déjà — et les installés, eux, se lisent dans
# Cellar et Caskroom, donc sans cache à refaire.
typeset -ga _jigger_brew_catalog_mutants=( update tap untap )

# pacman et ses assistants AUR. Leur « sous-commande » est un DRAPEAU — `pacman -Syu`, pas
# `pacman upgrade` —, donc la reconnaissance ne peut pas passer par une liste de mots comme
# celle de brew : c'est une lecture des lettres de l'opération.
typeset -ga _jigger_pacman_cmds=( pacman yay paru )

# _jigger_pacman_mutant rend vrai si l'opération change ce que `pacman -Qu` répondra.
#
#   -R…  retrait          -U…  installation d'un fichier local     -D…  base de données
#   -S…  installation, SAUF les lectures pures : -Ss (recherche), -Si (info), -Sl (liste),
#        -Sg (groupe), -Sp (chemins), -Sw (téléchargement seul), -Sc (nettoyage du cache).
#        Mais dès qu'un `y` ou un `u` apparaît — -Sy, -Syu — la base de synchronisation
#        change, donc la liste des obsolètes aussi.
_jigger_pacman_mutant() {
  local op=${1#-}
  [[ $op == -* ]] && return 1        # option longue (--noconfirm) : pas une opération
  case $op in
    (R*|U*|D*) return 0 ;;
    (S*)
      [[ $op == *[yu]* ]] && return 0
      [[ $op == S[silgpwc]* ]] && return 1
      return 0
      ;;
  esac
  return 1
}
# _jigger_pacman_root rend vrai si l'opération pacman exige root. C'est une question
# DIFFÉRENTE de celle de _jigger_pacman_mutant, et les deux tables divergent : `-Sc` ne
# change pas ce que `pacman -Qu` répondra — il est donc une lecture là-haut — mais il vide
# /var/cache/pacman/pkg, donc il exige root ici. Même écart pour `-Sw` et `-Fy`. Les
# fusionner ferait payer à l'une la table de l'autre (#167).
#
#   -R… -U… -D…   retrait, fichier local, base de données : toujours root
#   -S…           root, SAUF les lectures pures -Ss -Si -Sl -Sg. `y`, `c` et `w` écrivent
#                 (base de synchronisation, cache), donc ils exigent root même accolés à
#                 une lecture ; `p` n'imprime que des URI, donc il ne l'exige jamais —
#                 sauf si un `y` l'accompagne, et le test de `y` passe avant.
#   -F…           root uniquement pour `y`, qui renouvelle la base des fichiers
#
# Les options LONGUES (`--sync`, `--remove`) ne sont pas lues : les distinguer de leurs
# lectures (`--sync --search`) demanderait une vraie analyse d'options. La ligne part alors
# sans préfixe — c'est-à-dire comme avant cette fonction, jamais moins bien.
_jigger_pacman_root() {
  local op=${1#-}
  [[ $op == -* ]] && return 1        # option longue : hors de cette lecture
  case $op in
    (R*|U*|D*) return 0 ;;
    (S*)
      [[ $op == *[ycw]* ]] && return 0
      [[ $op == *p* ]] && return 1
      [[ $op == S[silg]* ]] && return 1
      return 0
      ;;
    (F*) [[ $op == *y* ]] && return 0 ;;
  esac
  return 1
}

# Mots qui élèvent déjà : les rencontrer, c'est n'avoir plus rien à faire.
typeset -ga _jigger_sudo_eleveurs=( sudo doas su pkexec run0 )

# Mots qui peuvent précéder `pacman` sans que « sudo » en tête cesse d'être juste.
# Volontairement plus court que _jigger_prefixes : `time` et `exec` en sont ABSENTS parce
# que ce sont des mots du shell — `sudo time pacman …` chercherait un binaire `time`, et
# `sudo exec …` n'a pas de sens. Un opérateur (`;`, `&&`, `|`) n'y est pas non plus, et
# c'est le point important : sur « echo hi && pacman -S fd », préfixer la LIGNE élèverait
# `echo`, pas `pacman`.
typeset -ga _jigger_sudo_transparents=( command env nohup arch )

# _jigger_besoin_sudo : la ligne réclame-t-elle qu'on lui pose « sudo » en tête ?
#
# Trois refus, et ils comptent autant que l'acceptation :
#   * `yay` et `paru` ne sont JAMAIS préfixés. Ils appellent sudo eux-mêmes au bon moment
#     et refusent de tourner en root : les élever casserait ce qui marche.
#   * une ligne déjà élevée n'est pas élevée deux fois.
#   * `pacman` doit être la PREMIÈRE commande de la ligne. Tout autre mot rencontré avant
#     lui arrête la lecture, faute de quoi le préfixe irait sur la mauvaise commande.
#
# Rien n'est évalué : ${(z)…} découpe comme le ferait le shell, et on ne lit que des mots.
_jigger_besoin_sudo() {
  (( JIGGER_SUDO )) || return 1
  (( EUID == 0 )) && return 1        # déjà root : il n'y a rien à élever

  local mot
  local -i vu_pacman=0
  for mot in ${(z)1}; do
    if (( vu_pacman )); then
      [[ $mot == --* ]] && continue
      [[ $mot == -* ]] && { _jigger_pacman_root "$mot" && return 0; continue }
      continue
    fi
    (( ${_jigger_sudo_eleveurs[(Ie)${mot:t}]} ))   && return 1
    (( ${_jigger_sudo_transparents[(Ie)${mot:t}]} )) && continue
    [[ $mot == *=* || $mot == -* ]] && continue    # affectation ou option d'un préfixe
    [[ ${mot:t} == pacman ]] && { vu_pacman=1; continue }
    return 1                                       # une autre commande : ce n'est pas pour nous
  done
  return 1                                         # `pacman` sans opération : rien à élever
}

# _jigger_elever pose « sudo » en tête de la ligne sur le point de partir.
#
# À l'EXÉCUTION seulement, jamais à l'insertion : ⇥ ne réécrit pas une ligne qu'on est en
# train de composer, et surtout la question ne se pose pas au même moment. ⏎ n'appelle
# _jigger_insert que s'il reste un candidat à poser (cf. _jigger_completable) — un
# « pacman -Syu » frappé en entier n'en a aucun, et devrait pourtant être élevé. C'est donc
# la touche qui lance, pas celle qui complète, qui porte le préfixe.
#
# La ligne reste lisible : zsh la redessine avant de l'exécuter, l'écho et l'historique
# portent le « sudo », et l'invite de mot de passe est celle de sudo, sur le terminal.
# jigger ne détient aucun secret et n'ouvre aucune fenêtre (cf. #167, conception (a)).
_jigger_elever() {
  _jigger_besoin_sudo "$BUFFER" || return 0
  BUFFER="sudo $BUFFER"
  (( CURSOR += 5 ))
  return 0
}

# Mots qui précèdent une commande sans en être une : la commande brew reste à venir.
typeset -ga _jigger_prefixes=(
  ';' '&' '&&' '||' '|' '|&' '(' ')' '{' '}' '!' then do else elif
  sudo command env exec nohup time arch
)

# _jigger_preexec repère `brew <mutant>` et `pacman <opération mutante>` dans la ligne sur
# le point de s'exécuter. On ne lit que des mots — rien n'est évalué — et on n'accepte le
# nom du gestionnaire qu'en tête de commande : « git commit -m 'brew upgrade' » ne
# déclenche donc rien.
_jigger_preexec() {
  local mot gest=''
  local -i debut=1
  # ${(z)…} découpe comme le ferait le shell, sans rien exécuter.
  for mot in ${(z)${3:-$1}}; do
    if [[ -n $gest ]]; then
      if [[ $gest == brew ]]; then
        [[ $mot == -* ]] && continue  # « brew --quiet upgrade » compte pour un upgrade
        (( ${_jigger_brew_mutants[(Ie)$mot]} ))         && _jigger_prompt_dirty=1
        (( ${_jigger_brew_catalog_mutants[(Ie)$mot]} )) && _jigger_catalog_dirty=1
      else
        # `yay <mot>` sans opération ouvre le menu « chercher puis installer » : c'est
        # une installation, même sans drapeau.
        if [[ $mot != -* ]]; then
          [[ $gest != pacman ]] && _jigger_prompt_dirty=1
        else
          _jigger_pacman_mutant "$mot" && _jigger_prompt_dirty=1
          # Seule la synchronisation renouvelle la liste des NOMS connus. Installer un
          # paquet ne la change pas, et les installés se lisent dans /var/lib/pacman/local
          # — donc sans cache à refaire.
          [[ ${mot#-} == S*y* ]] && _jigger_catalog_dirty=1
        fi
      fi
      # Le premier mot retenu est la sous-commande (ou l'opération) : ce qui suit ne nous
      # apprend plus rien.
      gest='' debut=0
      continue
    fi
    if (( ${_jigger_prefixes[(Ie)$mot]} )); then
      debut=1
      continue
    fi
    # Options d'un préfixe (`arch -arm64 brew …`) et affectations en tête
    # (`HOMEBREW_NO_AUTO_UPDATE=1 brew …`) : la commande n'a toujours pas commencé.
    if (( debut )) && [[ $mot == -* || $mot == *=* ]]; then
      continue
    fi
    if (( debut )) && [[ ${mot:t} == brew ]]; then
      gest=brew
      continue
    fi
    if (( debut )) && (( ${_jigger_pacman_cmds[(Ie)${mot:t}]} )); then
      gest=${mot:t}
      continue
    fi
    debut=0
  done
  # `yay` tout seul vaut `yay -Syu` : la ligne s'achève sans qu'on ait vu d'opération.
  [[ -n $gest && $gest != pacman && $gest != brew ]] && _jigger_prompt_dirty=1
  return 0
}

# _jigger_precmd tourne avant chaque prompt, que le bloc oh-my-posh soit activé ou non :
# le catalogue, lui, sert à la complétion.
_jigger_precmd() {
  if (( _jigger_catalog_dirty )); then
    _jigger_catalog_dirty=0
    # Détaché : personne n'attend après un catalogue. Le rendu qui suit se contentera de
    # l'ancien s'il n'est pas encore prêt — c'est toute la règle du réchauffement.
    { command "$JIGGER_BIN" warm --all >/dev/null 2>&1 &! } 2>/dev/null
  fi
  (( JIGGER_PROMPT )) && _jigger_prompt_precmd
  return 0
}

# ── Bloc Homebrew pour oh-my-posh ─────────────────────────────────────────────────────
#
# Exporte à chaque prompt JIGGER_BREW_VERSION et JIGGER_BREW_OUTDATED, qu'un segment
# `text` d'oh-my-posh affiche (cf. shell/oh-my-posh/brew.segment.json). Désactivé par
# défaut : ça ne sert qu'à ceux qui utilisent oh-my-posh.
#
#   JIGGER_PROMPT=1
#   source /chemin/vers/jigger.plugin.zsh
#
# Règle qui gouverne tout ce qui suit : **aucun fork dans le chemin normal**. `brew
# outdated` coûte plusieurs secondes ; il tourne en tâche de fond (`jigger prompt
# --refresh`) et dépose son résultat dans un fichier d'une ligne, que ce hook relit avec
# les seuls builtins de zsh. Un prompt ne doit rien attendre.
#
# Unique exception, assumée : le prompt qui suit une commande brew mutante. Là, le cache
# est *connu* faux, et l'attendre coûte moins cher que d'afficher un mensonge (cf.
# JIGGER_PROMPT_SYNC).

# Une fonction, et non un simple `if` : le fichier de configuration peut n'être lu qu'après
# le chargement, et demander le bloc à ce moment-là (cf. _jigger_rattraper).
_jigger_armer_prompt() {
  typeset -g _jigger_status_file="$JIGGER_CACHE_DIR/status"
  typeset -gi _jigger_last_refresh=0

  # Exporte <nom>=<valeur>, ou le retire de l'environnement si la valeur est nulle. C'est
  # ce qui permet aux templates de tester la simple présence de la variable.
  _jigger_export_compteur() {
    if (( $2 > 0 )); then
      export $1=$2
    else
      unset $1
    fi
  }

  # Le fichier d'état ne nomme pas le gestionnaire : ses quatre champs sont les mêmes
  # partout (cf. prompt.Status — version, compteur primaire, compteur secondaire, date).
  # Ce sont les NOMS des variables exportées qui changent, et ils se décident une fois, au
  # chargement : sur une machine à pacman, appeler « formulae » un compte de dépôts serait
  # un mensonge dans le prompt de quelqu'un.
  if [[ -x /usr/bin/pacman ]]; then
    typeset -g _jigger_pm=PACMAN _jigger_c1=REPOS _jigger_c2=AUR
  else
    typeset -g _jigger_pm=BREW _jigger_c1=FORMULAE _jigger_c2=CASKS
  fi

  _jigger_prompt_precmd() {
    local line
    local -a champs
    local -i age=$JIGGER_PROMPT_TTL   # cache absent → réputé périmé

    # Le cache est connu faux : on le refait avant de lire, pas au prochain TTL. --wait
    # parce que le rafraîchissement paresseux d'un autre onglet a fort bien pu partir
    # pendant l'upgrade et tenir encore le verrou : sans attendre, on renoncerait
    # justement dans le cas qu'on cherche à corriger.
    if (( _jigger_prompt_dirty )); then
      _jigger_prompt_dirty=0
      _jigger_last_refresh=$EPOCHSECONDS
      if (( JIGGER_PROMPT_SYNC )); then
        command "$JIGGER_BIN" prompt --refresh --wait >/dev/null 2>&1
      else
        { command "$JIGGER_BIN" prompt --refresh --wait >/dev/null 2>&1 &! } 2>/dev/null
      fi
    fi

    if [[ -r $_jigger_status_file ]] && read -r line < $_jigger_status_file; then
      # Découpage sur tabulation par expansion (pas de `cut`). Le drapeau `p` fait
      # interpréter \t dans le séparateur : pas de tabulation littérale dans ce
      # fichier, qu'un éditeur pourrait convertir en espaces.
      champs=( "${(@ps.\t.)line}" )
      # `<->` = suite de chiffres : une ligne bricolée à la main ne doit pas se
      # retrouver dans une expansion arithmétique.
      if (( $#champs == 4 )) && [[ "$champs[2]$champs[3]$champs[4]" == <-> ]]; then
        export "JIGGER_${_jigger_pm}_VERSION=$champs[1]"
        # Un compteur n'est exporté que s'il a quelque chose à signaler : le template
        # oh-my-posh se réduit alors à « {{ if .Env.JIGGER_BREW_FORMULAE }} », sans
        # comparaison de chaînes. Le total reste exposé pour qui préfère un seul chiffre.
        _jigger_export_compteur "JIGGER_${_jigger_pm}_${_jigger_c1}" $champs[2]
        _jigger_export_compteur "JIGGER_${_jigger_pm}_${_jigger_c2}" $champs[3]
        _jigger_export_compteur "JIGGER_${_jigger_pm}_OUTDATED" $(( champs[2] + champs[3] ))
        age=$(( EPOCHSECONDS - champs[4] ))
      fi
    fi

    # Rafraîchissement paresseux : on affiche toujours la valeur connue, et on prépare
    # la suivante. Le garde-fou évite qu'une rafale de prompts (ou dix onglets) ne
    # relance brew en boucle ; le verrou côté Go couvre le cas inter-processus.
    if (( age >= JIGGER_PROMPT_TTL && EPOCHSECONDS - _jigger_last_refresh > 60 )); then
      _jigger_last_refresh=$EPOCHSECONDS
      { jigger prompt --refresh >/dev/null 2>&1 &! } 2>/dev/null
    fi
  }
}
if (( JIGGER_PROMPT )); then _jigger_armer_prompt; fi

add-zsh-hook preexec _jigger_preexec
add-zsh-hook precmd _jigger_precmd

# oh-my-posh calcule tout son prompt dans son propre precmd, à partir de l'environnement
# tel qu'il le trouve. Si le nôtre passait après, il exporterait des compteurs qui ne
# seraient affichés qu'au prompt d'après — le bloc aurait toujours un coup de retard,
# exactement le symptôme qu'on corrige. On se place donc en tête, quel que soit l'ordre
# des `source` dans ~/.zshrc.
precmd_functions=( _jigger_precmd ${precmd_functions:#_jigger_precmd} )

# Au premier prompt, le catalogue peut être vieux d'un jour — ou absent, à la première
# installation. On lance le réchauffement tout de suite, détaché : le binaire décide
# lui-même s'il y a quelque chose à faire, et une frappe n'attend jamais après brew.
{ command "$JIGGER_BIN" warm >/dev/null 2>&1 &! } 2>/dev/null
