#!/usr/bin/env zsh
# Harnais de test du widget zsh : lance un zsh interactif dans un pseudo-terminal,
# tape une séquence de touches, et rend le flux écrit par le terminal.
#
# C'est le seul moyen de tester le popup vivant sans intervention humaine : tout ce qui
# compte (le cadre s'affiche, il disparaît, la ligne est réécrite) ne se voit que dans
# ce que zsh écrit sur le TTY.
#
#   ./tests/zpty.zsh 'brew inst'          → flux brut
#   ./tests/zpty.zsh 'brew inst' --visible → texte visible (séquences ANSI retirées)
#
# Lancer la suite d'assertions : ./tests/zpty.zsh --suite
# Une seule de ses parties :       ./tests/zpty.zsh --partie navigation
# Seulement les cas du collage :   ./tests/zpty.zsh --collage

emulate -L zsh
setopt err_return extendedglob
zmodload zsh/zpty

local script=${0:A} root=${0:A:h:h}
local bin=$root/jigger
[[ -x $bin ]] || { print -u2 "compile d'abord : go build -o jigger ."; return 1 }

# rc minimal : pas de ~/.zshrc, uniquement le plugin. JIGGER_TEST_PLUGINS=1 y ajoute
# zsh-autosuggestions et zsh-syntax-highlighting — les deux greffons de ligne d'édition
# les plus répandus, et ceux avec lesquels le popup a le plus de chances de se marcher
# dessus (ils enrobent des widgets et écrivent eux aussi sous le prompt).
_jigger_rc() {
  # $2 : des lignes à placer juste avant le `source`, là où l'utilisateur pose ses réglages.
  local rc=$1 avant=${2:-}
  local extra=''
  if (( ${JIGGER_TEST_PLUGINS:-0} )); then
    local as=/opt/homebrew/share/zsh-autosuggestions/zsh-autosuggestions.zsh
    local sh=/opt/homebrew/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh
    [[ -r $as ]] && extra+="source $as"$'\n'
    [[ -r $sh ]] && extra+="source $sh"$'\n'   # doit être chargé en dernier
  fi
  cat > $rc <<RC
PS1='%% '
PATH="$root:\$PATH"
COLORTERM=truecolor
# Cette suite assère des libellés français en dur (cf. i18n.T) : sans l'exporter, le
# popup (un sous-processus) parlerait la langue de la machine qui lance les tests.
export JIGGER_LANG=fr
# Les flèches arrivent en trois octets (ESC [ A), et le harnais tape caractère par
# caractère avec des pauses entre eux : sans allonger le délai, zsh conclurait à un
# simple Échap avant d'avoir vu le reste. C'est un artefact du pseudo-terminal, pas du
# plugin — un humain tape ses flèches d'un coup.
KEYTIMEOUT=100
# Stub : la ligne réellement exécutée est la seule chose observable de façon fiable
# (zsh réécrit la ligne en incrémental, le texte complet n'apparaît jamais dans le flux).
brew() { print -r -- "CMD:[\$*]" }
$avant
source $root/shell/jigger.plugin.zsh
$extra
RC
}

# rc pour le cas « suggestion périmée » : le greffon, zsh-autosuggestions, et une
# histoire d'une seule ligne. L'histoire est ce qui donne matière à suggérer — sans elle
# POSTDISPLAY reste vide et le test passerait sans rien éprouver.
#
# L'hôte suggéré (debian13) est choisi pour n'être le préfixe d'AUCUN hôte du
# ~/.ssh/config de la machine : si la suggestion survit à l'insertion, elle se voit.
_jigger_suggest_rc() {
  local rc=$1 hist=$2
  local as=/opt/homebrew/share/zsh-autosuggestions/zsh-autosuggestions.zsh
  [[ -r $as ]] || return 1
  print -r -- 'ssh debian13' > $hist
  cat > $rc <<RC
PS1='%% '
PATH="$root:\$PATH"
COLORTERM=truecolor
export JIGGER_LANG=fr
KEYTIMEOUT=100
HISTFILE=$hist
HISTSIZE=100
SAVEHIST=100
fc -R \$HISTFILE
source $root/shell/jigger.plugin.zsh
source $as
RC
}

# rc du bloc oh-my-posh (JIGGER_PROMPT). Trois pièces :
#   • un cache fabriqué, frais et mensonger (10 formulae, 1 cask) ;
#   • un faux binaire `jigger` qui journalise ses appels et, sur --refresh, réécrit le
#     cache à 0/0 — c'est ce qui rend l'invalidation observable. Un vrai fichier
#     exécutable, pas une fonction : le plugin appelle `command jigger`, qui saute les
#     fonctions ;
#   • un PS1 qui affiche le compteur exporté, seul moyen de voir ce que le prompt aurait
#     montré.
# Le popup vivant est éteint : il n'a rien à voir ici, et son DSR brouillerait le flux.
_jigger_prompt_rc() {
  local rc=$1 dir=$2
  mkdir -p $dir/bin
  # printf, pas `print -r` : il faut de vraies tabulations, celles-là mêmes que le hook
  # cherche.
  printf '9.9.9\t10\t1\t%s\n' "$(date +%s)" > $dir/status
  : > $dir/appels   # doit exister même quand rien n'appelle jigger (err_return)

  cat > $dir/bin/jigger <<STUB
#!/bin/sh
printf '%s\n' "\$*" >> $dir/appels
case "\$*" in
  *--refresh*) printf '9.9.9\t0\t0\t%s\n' "\$(date +%s)" > $dir/status ;;
esac
STUB
  chmod +x $dir/bin/jigger

  cat > $rc <<RC
setopt prompt_subst
# Le pty hérite de l'environnement de celui qui lance les tests — lequel a fort bien pu
# ouvrir son terminal avec le bloc activé. Sans ce nettoyage, on lirait ses compteurs à
# lui et le test passerait sans rien prouver. Les DEUX familles : le greffon choisit la
# sienne selon la machine, et celle qu'on ne nettoie pas est justement celle qu'on lit.
unset JIGGER_BREW_VERSION JIGGER_BREW_FORMULAE JIGGER_BREW_CASKS JIGGER_BREW_OUTDATED
unset JIGGER_PACMAN_VERSION JIGGER_PACMAN_REPOS JIGGER_PACMAN_AUR JIGGER_PACMAN_OUTDATED
PATH="$dir/bin:\$PATH"
brew() { print -r -- "CMD:[\$*]" }
JIGGER_LIVE=0
JIGGER_PROMPT=1
JIGGER_CACHE_DIR=$dir
source $root/shell/jigger.plugin.zsh
# PS1 APRÈS le source, et bâti sur le choix du greffon plutôt que sur un nom en dur.
# Les noms exportés par le bloc dépendent du gestionnaire présent (_jigger_pm,
# _jigger_c1) : JIGGER_PACMAN_REPOS sur une machine à pacman, JIGGER_BREW_FORMULAE sur
# un Mac. Un « jf=\${JIGGER_BREW_FORMULAE} » en dur lisait donc une variable vide sous
# Arch, et les deux assertions du bloc échouaient sans qu'aucune régression n'ait eu
# lieu. Même règle que pour la langue plus haut : c'est la CONCORDANCE avec le greffon
# qu'on assère, jamais une valeur choisie d'avance.
typeset -g _jigger_test_compteur="JIGGER_\${_jigger_pm}_\${_jigger_c1}"
PS1='jf=\${(P)\${_jigger_test_compteur}:-vide} %% '
RC
}

# _drain lit tout ce que le pty a à dire (non bloquant) et répond aux interrogations du
# curseur (DSR 6n) : personne n'est derrière ce pseudo-terminal pour le faire, et le
# widget refuse d'afficher tant qu'il ignore où est le curseur. C'est le seul endroit où
# le harnais doit imiter un vrai terminal.
: ${JIGGER_TEST_ROW:=3}
typeset -gi _jigger_test_row=$JIGGER_TEST_ROW   # ligne du curseur, telle qu'elle évolue
_drain() {
  setopt local_options extendedglob
  local chunk all=''
  while zpty -r -t z chunk 2>/dev/null; do
    all+=$chunk
    if [[ $chunk == *$'\e[6n'* ]] && (( ! ${_jigger_test_muet:-0} )); then
      # Un texte à glisser juste avant la réponse, comme s'il arrivait pendant la question
      # (cf. suite_collage). Un fichier, parce que _drain tourne dans une substitution de
      # commande : une variable remise à vide ici ne le serait pas chez l'appelant.
      if [[ -s ${_jigger_test_glisse:-} ]]; then
        zpty -w -n z "$(<$_jigger_test_glisse)"
        : > $_jigger_test_glisse
      fi
      zpty -w -n z $'\e['$_jigger_test_row';1R'
    fi
    # Le greffon a poussé l'écran pour faire la place au cadre (cf. _jigger_room). Dans un
    # vrai terminal, tout monte d'autant et la ligne du curseur diminue : le harnais doit
    # le simuler, sans quoi il répondrait éternellement la même ligne et le greffon
    # redemanderait la place à chaque frappe. La séquence est reconnaissable — un DECRC
    # suivi d'une remontée de N lignes, que rien d'autre n'émet.
    if [[ $chunk == (#b)*$'\e8\e['([0-9]##)'A'* ]]; then
      (( _jigger_test_row -= match[1] ))
      (( _jigger_test_row < 1 )) && _jigger_test_row=1
    fi
  done
  print -rn -- $all
}

# jigger_type tape une chaîne (caractère par caractère, comme un humain) et rend le flux.
# Un rc déjà écrit peut être passé en second argument (cf. _jigger_prompt_rc).
jigger_type() {
  local keys=$1 rc=${2:-}
  if [[ -z $rc ]]; then
    rc=${TMPDIR:-/tmp}/jigger-zpty-rc.zsh
    _jigger_rc $rc
  fi

  _jigger_test_row=$JIGGER_TEST_ROW
  zpty -b z zsh -f -i
  sleep 0.6; _drain >/dev/null
  zpty -w z "source $rc"
  sleep 0.6; _drain >/dev/null

  # Vider le pty au fur et à mesure est vital : un cadre fait quelques kilo-octets, le
  # tampon du pseudo-terminal sature en deux frappes et zsh se bloque en écriture — la
  # session se fige alors sans le moindre message.
  local out=''
  for (( i = 1; i <= ${#keys}; i++ )); do
    zpty -w -n z ${keys[i]}
    # Scruter souvent : le widget n'attend la réponse au DSR que 150 ms, et il faut la
    # lui donner dans ce délai sous peine de tester un popup qui ne s'affiche jamais.
    for (( j = 0; j < 12; j++ )); do
      out+=$(_drain)
      sleep 0.02
    done
  done
  sleep 0.4
  out+=$(_drain)
  zpty -d z 2>/dev/null
  print -r -- $out
}

# jigger_etapes joue une suite d'étapes dans une même session, et rend le flux de chacune,
# séparé par « §<n>§ » — ce qui permet de juger l'écran APRÈS une étape sans y mêler la
# précédente. Le premier argument est un rc ('' : celui par défaut), les autres :
#
#   T:<texte>  tapé, caractère par caractère, comme jigger_type ;
#   C:<texte>  collé, entre les balises du collage (ESC[200~ … ESC[201~) que zsh demande ;
#   N:<texte>  collé nu, d'une seule écriture : un terminal qui ne pose pas ces balises ;
#   M:<texte>  tapé, sur un terminal trop lent pour dire où est le curseur.
jigger_etapes() {
  local rc=$1 etape texte out='' ; shift
  local -a envois
  local -i n=0 i j _jigger_test_muet
  if [[ -z $rc ]]; then
    rc=${TMPDIR:-/tmp}/jigger-zpty-rc.zsh
    _jigger_rc $rc
  fi
  _jigger_test_row=$JIGGER_TEST_ROW
  zpty -b z zsh -f -i
  sleep 0.6; _drain >/dev/null
  zpty -w z "source $rc"
  sleep 0.6; _drain >/dev/null
  for etape; do
    (( n += 1 ))
    out+="§$n§"
    texte=${etape#?:}
    _jigger_test_muet=0; [[ $etape == M:* ]] && _jigger_test_muet=1
    case $etape in
      ([TM]:*) envois=( "${(@s::)texte}" ) ;;
      (C:*) envois=( $'\e[200~'$texte$'\e[201~' ) ;;
      (N:*) envois=( "$texte" ) ;;
    esac
    for (( i = 1; i <= $#envois; i++ )); do
      zpty -w -n z "$envois[i]"
      for (( j = 0; j < 12; j++ )); do out+=$(_drain); sleep 0.02; done
    done
    # Un popup de trop arriverait en retard : on lui laisse le temps de se montrer.
    for (( j = 0; j < 20; j++ )); do out+=$(_drain); sleep 0.02; done
  done
  zpty -d z 2>/dev/null
  print -r -- $out
}

# _jigger_un_installeur dit si la façade a, sur cette machine, un gestionnaire qui sait
# installer : brew, ou yay — pacman seul ne fait que lire (ADR-0007), et sa façade n'a pas
# de verbe « install ». Même détection que le binaire (brew.Path, pacman.Path : chemins
# connus, puis PATH) — et surtout PAS le binaire lui-même : un jigger qui ne verrait plus
# ses gestionnaires ferait alors sauter les assertions qui en dépendent, au lieu de les
# faire échouer.
_jigger_un_installeur() {
  [[ -e /opt/homebrew/bin/brew || -e /usr/local/bin/brew || -e /usr/bin/yay ]] && return 0
  (( $+commands[brew] || $+commands[yay] ))
}

# visible retire les séquences ANSI : les assertions portent sur ce que l'œil verrait.
visible() {
  # setopt local : `emulate -L zsh` (en tête de script) rend les fonctions définies
  # ensuite « collantes » à cette émulation — les options posées au niveau du script
  # sont réinitialisées à l'entrée de la fonction, extendedglob compris.
  setopt local_options extendedglob
  local s=$1
  s=${s//$'\e'\[[0-9;?]#[a-zA-Z]/}   # séquences CSI
  print -r -- ${s//$'\e'[78]/}         # sauvegarde/restauration du curseur (DECSC/DECRC)
}

# ---------------------------------------------------------------- suite d'assertions

local -i failed=0
# Le « haystack » se passe entre guillemets, toujours : une expansion nue et vide est
# purement élidée par zsh, les arguments glissent d'un cran, et l'assertion se met à
# comparer n'importe quoi — en passant, de préférence.
check() {
  local label=$1 haystack=$2 needle=$3 want=${4:-oui}
  local hit=non
  [[ $haystack == *$needle* ]] && hit=oui
  if [[ $hit == $want ]]; then
    print -r -- "  ok   $label"
  else
    (( failed += 1 ))
    if [[ $want == oui ]]; then
      print -r -- "  FAIL $label — « $needle » absent"
    else
      print -r -- "  FAIL $label — « $needle » présent alors qu'il devait avoir disparu"
    fi
  fi
}

# Un collage n'est pas une frappe : le popup ne s'ouvre ni pendant, ni après (#208).
suite_collage() { suite_collage_balise; suite_collage_nu }
suite_collage_nu() { collage_cas N 'collage nu' }

collage_cas() {
  local out sorte=$1 nom=$2

  print -r -- "→ $nom : le popup ne s'ouvre ni pendant ni après"
  out=$(visible "$(jigger_etapes '' $sorte:'brew install git' T:$'\n')")
  check "$nom : aucun cadre"            "$out" '╭─' non
  check "$nom : la ligne est entière"   "$out" 'CMD:[install git]'

  # « brew uninst » a un candidat évident : ⏎ le poserait si le popup était là. Un texte
  # collé part tel qu'il a été collé.
  out=$(visible "$(jigger_etapes '' $sorte:'brew uninst' T:$'\n')")
  check "$nom : ⏎ ne complète pas"      "$out" 'CMD:[uninst]'

  print -r -- "→ $nom : la frappe suivante rouvre le popup, ⇥ aussi"
  out=$(visible "$(jigger_etapes '' $sorte:'brew unins' T:'t')")
  check "$nom : rien avant la frappe"   "${out%%§2§*}" '╭─' non
  check "$nom : le cadre à la frappe"   "${out##*§2§}" '╭─ brew'
  out=$(visible "$(jigger_etapes '' $sorte:'brew uninst' T:$'\t' T:$'\t\n')")
  check "$nom : ⇥ ouvre le cadre"       "${${out##*§2§}%%§3§*}" '╭─ brew'
  check "$nom : ⇥ insère ensuite"       "$out" 'CMD:[uninstall]'

  print -r -- "→ $nom : popup déjà ouvert, il se ferme"
  out=$(jigger_etapes '' T:'brew ' $sorte:'install git' T:$'\n')
  check "$nom : le cadre était là"      "${out%%§2§*}" '╭─'
  check "$nom : il est effacé"          "${${out##*§2§}%%§3§*}" $'\n\e[J\e8'
  check "$nom : et pas redessiné"       "${out##*§2§}" '╭─' non
  check "$nom : la ligne est entière"   "$out" 'CMD:[install git]'
}

suite_collage_balise() {
  local out rc_magic=${TMPDIR:-/tmp}/jigger-zpty-magic.zsh

  collage_cas C 'collage balisé'

  print -r -- "→ collage balisé, repris par bracketed-paste-magic (oh-my-zsh)"
  # Chargé APRÈS le greffon : qui reprend le widget après nous ne doit rien défaire.
  _jigger_rc $rc_magic
  print -r -- 'autoload -Uz bracketed-paste-magic; zle -N bracketed-paste bracketed-paste-magic' >> $rc_magic
  out=$(visible "$(jigger_etapes $rc_magic C:'brew install git' T:$'\n')")
  check "magic : aucun cadre"             "$out" '╭─' non
  check "magic : la ligne est entière"    "$out" 'CMD:[install git]'
  rm -f $rc_magic

  print -r -- "→ un collage arrivé pendant l'interrogation du curseur n'y perd rien"
  # Le greffon lit la réponse du terminal sur le même canal que les touches. Un « R » — la
  # lettre qui finit cette réponse — dans le texte collé la faisait croire arrivée, et tout
  # ce qui était lu jusque-là disparaissait. Le harnais glisse donc le texte juste avant la
  # réponse, une seule fois.
  typeset -g _jigger_test_glisse=${TMPDIR:-/tmp}/jigger-zpty-glisse
  print -rn -- ' install Ruby' > $_jigger_test_glisse
  out=$(visible "$(jigger_etapes '' T:'brew' T:$'\n')")
  rm -f $_jigger_test_glisse; _jigger_test_glisse=''
  check "rien n'est perdu"                "$out" 'CMD:[install Ruby]'
}

# Les sous-commandes brew sont une liste figée dans le code : « brew u » donne toujours
# uninstall, upgrade, uses… dans cet ordre. Les tests de navigation s'appuient dessus
# plutôt que sur le catalogue local, qui varie d'une machine à l'autre.
suite_reglages() {
  local out

  print -r -- "→ la langue résolue par le greffon concorde avec celle du binaire"
  # Trois implémentations de la même règle (binaire, greffon zsh, module PowerShell),
  # mesurées à la main à la tâche 6 : sans assertion, la prochaine modification les fait
  # diverger sans bruit — un popup dans une langue, un module dans l'autre. On compare
  # donc à chaque fois la résolution du greffon à celle du binaire, jamais à une valeur
  # en dur : c'est la concordance qui est l'exigence, pas la valeur.
  #
  # Résolution du greffon : $_jigger_lang est observable sans pseudo-terminal, en
  # sourçant le greffon dans un zsh jetable (-f : pas de rc, pour ne rien devoir à la
  # locale de la machine qui lance les tests).
  #
  # Résolution du binaire : « jigger » sans argument imprime son usage sur stderr, et
  # cli.usage1 (internal/i18n/catalogue.go) est la seule chaîne du catalogue qui diffère
  # par un simple mot entre les deux langues — « <verb> » contre « <verbe> ». C'est le
  # marqueur le plus direct, sans avoir à exposer i18n.Courante() par une commande dédiée.
  local val zsh_lang bin_lang
  for val in fr FR fr-FR fr_FR.UTF-8 ja; do
    zsh_lang=$(JIGGER_LANG=$val zsh -f -c "source $root/shell/jigger.plugin.zsh; print \$_jigger_lang" 2>/dev/null)
    bin_lang=en
    [[ "$(JIGGER_LANG=$val $bin 2>&1)" == *'<verbe>'* ]] && bin_lang=fr
    check "JIGGER_LANG=$val : greffon ($zsh_lang) d'accord avec le binaire" "$zsh_lang" "$bin_lang"
  done

  # Le repli d'une langue que jigger ne sait pas traduire, posé explicitement : avec
  # JIGGER_LANG=ja, la résolution doit descendre jusqu'à LANG et rendre « fr ». Le cas
  # « ja » du tableau ci-dessus n'exerce ce chemin que si l'hôte est déjà en français —
  # sur une machine anglaise, il passerait avec un repli cassé. On pose donc LANG nous-
  # mêmes, et on retire LC_ALL et LC_MESSAGES, qui primeraient sur lui.
  local -a ja_env=(env -u LC_ALL -u LC_MESSAGES JIGGER_LANG=ja LANG=fr_FR.UTF-8)
  zsh_lang=$($ja_env zsh -f -c "source $root/shell/jigger.plugin.zsh; print \$_jigger_lang" 2>/dev/null)
  bin_lang=en
  [[ "$($ja_env $bin 2>&1)" == *'<verbe>'* ]] && bin_lang=fr
  check "JIGGER_LANG=ja + LANG=fr_FR.UTF-8 : greffon ($zsh_lang) d'accord avec le binaire" "$zsh_lang" "$bin_lang"
  check "JIGGER_LANG=ja + LANG=fr_FR.UTF-8 : le repli descend jusqu'à LANG" "$zsh_lang" fr

  # Le cas qui a débusqué la rupture de parité : sans lui, une résolution qui s'arrête à
  # la première variable *non vide*, reconnue ou pas (l'ancien code, cf. commentaire de
  # jigger.plugin.zsh) ne se voit jamais — les cinq valeurs ci-dessus posent toutes
  # JIGGER_LANG. `env -u` retire les quatre variables entièrement, y compris celles que
  # `LANG=… make test-all` (Makefile) a posées dans l'environnement de ce processus : sans
  # ce nettoyage, le cas ne serait « aucune variable » que par accident, sous une seule des
  # trois locales de la vérification croisée.
  zsh_lang=$(env -u JIGGER_LANG -u LC_ALL -u LC_MESSAGES -u LANG zsh -f -c "source $root/shell/jigger.plugin.zsh; print \$_jigger_lang" 2>/dev/null)
  bin_lang=en
  [[ "$(env -u JIGGER_LANG -u LC_ALL -u LC_MESSAGES -u LANG $bin 2>&1)" == *'<verbe>'* ]] && bin_lang=fr
  check "aucune variable de locale posée : greffon ($zsh_lang) d'accord avec le binaire" "$zsh_lang" "$bin_lang"

  print -r -- "→ le popup apparaît en tapant une commande brew"
  out=$(visible "$(jigger_type 'brew inst')")
  check "cadre affiché"                 "$out" '╭─'
  check "en-tête du contexte"           "$out" '╭─ brew'
  check "candidat install"              "$out" 'install'

  print -r -- "→ JIGGER_THEME=terminal, posé sans export avant le source, atteint le popup"
  # C'est la forme que la documentation donne pour tous les réglages (JIGGER_ROWS=12 avant
  # le source). Le greffon lit les siens lui-même ; celui-ci, c'est le binaire qui le lit
  # (#201) — et une variable de shell non exportée ne lui parvient pas. Le cas par défaut
  # est joué d'abord : sans panneau sombre là, son absence ensuite ne prouverait rien. Les
  # deux rc neutralisent l'environnement et le fichier de configuration de qui lance les
  # tests, pour que le défaut soit bien le défaut.
  local theme_rc=${TMPDIR:-/tmp}/jigger-zpty-theme.zsh
  local neutre="unset JIGGER_THEME; export JIGGER_CONFIG=${TMPDIR:-/tmp}/jigger-zpty-config-absente"
  _jigger_rc $theme_rc "$neutre"
  out=$(jigger_type 'brew u' $theme_rc)
  check "thème par défaut : panneau sombre (fond 24 bits)" "$out" $'\e[48;2;'
  _jigger_rc $theme_rc "$neutre"$'\n'"JIGGER_THEME=terminal"
  out=$(jigger_type 'brew u' $theme_rc)
  check "thème terminal : cadre affiché"                  "$(visible "$out")" '╭─ brew'
  check "thème terminal : aucun fond 24 bits"             "$out" $'48;2;' non
  check "thème terminal : aucune couleur figée"           "$out" $'38;2;' non
  rm -f $theme_rc

  print -r -- "→ les réglages du binaire, posés sans export avant le source, l'atteignent (#204)"
  # `env` est lancé APRÈS le source : il voit ce que verrait le binaire. Les crochets
  # encadrent chaque valeur, pour qu'une valeur plus longue ne passe pas pour la bonne.
  local reglages_zsh=${TMPDIR:-/tmp}/jigger-zpty-reglages.zsh
  local -a nu=(env -u JIGGER_PAGER -u JIGGER_CACHE_DIR -u JIGGER_LIVE -u JIGGER_BREW_TTL
    -u JIGGER_ROWS JIGGER_BIN=$bin JIGGER_CONFIG=${TMPDIR:-/tmp}/jigger-zpty-config-absente)
  cat > $reglages_zsh <<RC
vus() { env | sed -nE 's/^JIGGER_(PAGER|CACHE_DIR|LIVE|BREW_TTL|ROWS)=(.*)/[\1=\2]/p' }
charger() { source $root/shell/jigger.plugin.zsh }
RC
  out=$($nu zsh -f -c "source $reglages_zsh; JIGGER_PAGER=0; JIGGER_CACHE_DIR=/srv/essai
    JIGGER_BREW_TTL=3h; JIGGER_ROWS=12; charger; vus" 2>/dev/null)
  check "JIGGER_PAGER"                               "$out" '[PAGER=0]'
  check "JIGGER_CACHE_DIR"                           "$out" '[CACHE_DIR=/srv/essai]'
  check "JIGGER_BREW_TTL, déclaré par un gestionnaire" "$out" '[BREW_TTL=3h]'
  check "JIGGER_ROWS, lu par le greffon seul, reste local" "$out" '[ROWS=' non

  # Recharger son .zshrc est un geste courant. Les défauts que le greffon a posés lui-même
  # au premier passage ne doivent pas passer, au second, pour des choix de l'utilisateur :
  # exportés, ils l'emporteraient pour de bon sur le fichier de configuration.
  out=$($nu zsh -f -c "source $reglages_zsh; charger; charger; vus; print fin" 2>/dev/null)
  check "rechargé : le shell va au bout"             "$out" 'fin'
  check "rechargé : le dossier de cache par défaut n'est pas exporté" "$out" '[CACHE_DIR=' non
  check "rechargé : JIGGER_LIVE par défaut n'est pas exporté"         "$out" '[LIVE=' non
  out=$($nu zsh -f -c "source $reglages_zsh; JIGGER_CACHE_DIR=/srv/essai; charger; charger; vus" 2>/dev/null)
  check "rechargé : un choix de l'utilisateur tient" "$out" '[CACHE_DIR=/srv/essai]'

  # Le greffon éteint le popup quand CE terminal ne répond pas au DSR. Les terminaux lancés
  # d'ici n'ont pas à en hériter, même si l'utilisateur avait posé JIGGER_LIVE=1.
  out=$($nu zsh -f -c "source $reglages_zsh; JIGGER_LIVE=1; charger; vus; _jigger_eteindre
    print \"live=\$JIGGER_LIVE\"; vus; charger; print \"apres=\$JIGGER_LIVE\"" 2>/dev/null)
  check "JIGGER_LIVE posé est transmis"              "$out" '[LIVE=1]'
  check "terminal muet : popup éteint ici"           "$out" 'live=0'
  check "terminal muet : les processus fils n'en héritent pas" "$out" '[LIVE=0]' non
  check "terminal muet : recharger rallume le popup" "$out" 'apres=1'
  rm -f $reglages_zsh

  print -r -- "→ un réglage posé sans export l'emporte sur le fichier de configuration (#206)"
  local fic=${TMPDIR:-/tmp}/jigger-zpty-config prec_zsh=${TMPDIR:-/tmp}/jigger-zpty-precedence.zsh
  local -a purge=(env)
  local nom
  for nom in $($bin config --list | awk '{print $1}'); do purge+=(-u $nom); done
  purge+=(PATH=$root:$PATH JIGGER_CONFIG=$fic)
  cat > $prec_zsh <<RC
charger() { source $root/shell/jigger.plugin.zsh }
vus() { print -r -- "[ROWS=\$JIGGER_ROWS][KEY=\$JIGGER_KEY][BIN=\$JIGGER_BIN][SUDO=\$JIGGER_SUDO]" }
RC
  print -r -- $'rows = 5\nkey = "^ "\nsudo = 0\nbin = '$bin > $fic
  out=$($purge zsh -f -c "source $prec_zsh; charger; vus" 2>/dev/null)
  check "rien de posé : le fichier vaut"      "$out" "[ROWS=5][KEY=^ ][BIN=$bin][SUDO=0]"
  out=$($purge zsh -f -c "source $prec_zsh; JIGGER_ROWS=12; JIGGER_KEY='^X^F'; JIGGER_BIN=jigger
    JIGGER_SUDO=1; charger; vus" 2>/dev/null)
  check "tout de posé : le shell l'emporte"   "$out" '[ROWS=12][KEY=^X^F][BIN=jigger][SUDO=1]'

  # Le fichier écrit après un premier chargement : les défauts posés par ce chargement-là ne
  # sont le choix de personne, et ne doivent pas l'emporter sur lui.
  rm -f $fic
  out=$($purge zsh -f -c "source $prec_zsh; charger; vus
    print -r -- \$'rows = 5\nkey = \"^ \"\nsudo = 0\nbin = $bin' > $fic; charger; vus" 2>/dev/null)
  check "sans fichier : les défauts"          "$out" '[ROWS=8][KEY=^I][BIN=jigger][SUDO=1]'
  check "fichier écrit, puis rechargé : il vaut" "$out" "[ROWS=5][KEY=^ ][BIN=$bin][SUDO=0]"

  # La garde du prochain réglage : tout réglage déclaré auquel le greffon donne un défaut
  # doit être retenu comme tel. La liste vient du binaire, pas d'ici.
  rm -f $fic
  out=$($purge zsh -f -c "source $prec_zsh; charger; print releve
    for v in \$(jigger config --list | awk '{print \$1}'); do
      (( \${(P)+v} && ! \${+_jigger_poses[\$v]} )) && print -r -- \"oublié:\$v\"
    done; print \"retenus=\${#_jigger_poses}\"" 2>/dev/null)
  check "chaque défaut du greffon est retenu" "$out" 'oublié:' non
  check "  et le relevé a bien eu lieu"       "$out" 'retenus=10'
  rm -f $fic $prec_zsh

}

suite_affichage() {
  local out

  print -r -- "→ le popup s'affiche même quand le prompt est en bas de l'écran"
  # Le cas ordinaire d'un terminal en usage : il n'y a rien sous le prompt. Tant que le
  # greffon refusait de faire la place, le cadre ne s'affichait alors jamais — et le
  # harnais ne pouvait pas le voir, puisqu'il répondait invariablement « ligne 3 ».
  out=$(visible "$(JIGGER_TEST_ROW=22 jigger_type 'brew inst')")
  check "cadre affiché malgré tout"     "$out" '╭─'
  check "candidat install"              "$out" 'install'

  print -r -- "→ une ligne qui n'est pas brew n'affiche rien"
  out=$(visible "$(jigger_type 'echo hi')")
  check "aucun cadre"                   "$out" '╭─' non

  print -r -- "→ jg, l'alias court de la façade, arme le popup comme jigger"
  # $LBUFFER porte « jg » tel quel — l'expansion d'alias n'a pas eu lieu tant que la
  # ligne n'est pas exécutée. C'est ce nom-là que le widget doit reconnaître.
  out=$(visible "$(jigger_type 'jg inst')")
  check "cadre affiché"                 "$out" '╭─'
  # « install » n'existe que si la façade a un gestionnaire qui installe : sans brew ni yay
  # (une Fedora, une Arch sans yay), elle n'a pas ce verbe, et c'est juste (#203). Le
  # cadre, lui, doit s'armer partout — l'assertion ci-dessus se joue donc toujours.
  if _jigger_un_installeur; then
    check "candidat install"            "$out" 'install'
  else
    print -r -- "  skip ni brew ni yay sur cette machine — « candidat install » non joué"
  fi

  print -r -- "→ ⇥ insère le candidat courant"
  out=$(visible "$(jigger_type $'brew u\t\n')")
  check "uninstall exécuté"             "$out" 'CMD:[uninstall]'

  print -r -- "→ ⇥ sans candidat rend la main à la complétion du shell"
  # Aucun paquet ne s'appelle « zzzzqq » : il n'y a rien à insérer. ⇥ ne doit surtout pas
  # ouvrir le sélecteur plein écran — il dessinerait par-dessus le prompt et attendrait
  # une touche, ce qui n'a rien à voir avec ce qu'on vient de demander. Son pied le
  # trahirait : « esc annuler » n'existe que là, le popup vivant proposant « ^G fermer ».
  out=$(visible "$(jigger_type $'brew install zzzzqq\t\n')")
  check "ligne exécutée telle quelle"   "$out" 'CMD:[install zzzzqq]'
  check "aucun sélecteur plein écran"   "$out" 'annuler' non

}

suite_navigation() {
  local out

  print -r -- "→ ^N descend d'un candidat avant l'insertion"
  out=$(visible "$(jigger_type $'brew u\x0e\t\n')")
  check "upgrade exécuté"               "$out" 'CMD:[upgrade]'

  print -r -- "→ ^P remonte, et ne dépasse pas le premier"
  out=$(visible "$(jigger_type $'brew u\x0e\x10\x10\t\n')")
  check "retour sur uninstall"          "$out" 'CMD:[uninstall]'

  print -r -- "→ ↓ fait entrer dans la liste, ↑ en ressort"
  out=$(visible "$(jigger_type $'brew u\e[B\t\n')")
  check "↓ descend d'un candidat"       "$out" 'CMD:[upgrade]'
  out=$(visible "$(jigger_type $'brew u\e[B\e[A\e[A\t\n')")
  check "↑ remonte, puis rend le clavier" "$out" 'CMD:[uninstall]'

  print -r -- "→ tant que le popup n'a pas le clavier, ↑ reste l'historique"
  # La commande précédente doit revenir dans la ligne, popup ouvert ou non : c'est toute
  # la raison d'être du focus.
  out=$(visible "$(jigger_type $'brew leaves\nbrew u\e[A\n')")
  check "commande précédente rappelée"  "${out#*CMD:\[leaves\]}" 'CMD:[leaves]'

  print -r -- "→ le pied dit où ira la prochaine flèche"
  out=$(visible "$(jigger_type 'brew u')")
  check "invite à entrer dans la liste" "$out" '↓ parcourir'
  out=$(visible "$(jigger_type $'brew u\e[B')")
  check "puis à naviguer"               "$out" '↑↓ naviguer'

}

suite_entree() {
  local out

  print -r -- "→ ⏎ complète la dernière partie, et exécute dans la même frappe"
  # La frappe économisée : « brew u ⏎ » lance `brew uninstall`, sans le ⇥ qu'il fallait
  # taper avant. Une seule frappe — c'est bien CMD:[uninstall] qu'on attend, pas CMD:[u].
  out=$(visible "$(jigger_type $'brew u\n')")
  check "la ligne complétée est exécutée" "$out" 'CMD:[uninstall]'

  print -r -- "→ ⏎ exécute telle quelle une ligne qui n'a rien à compléter"
  # Aucun candidat ne s'appelle « zzzzqq » : il n'y a rien à poser dans la ligne, et elle
  # part quand même. ⏎ dit « pars » — jigger ne juge pas à sa place si elle est correcte.
  out=$(visible "$(jigger_type $'brew install zzzzqq\n')")
  check "ligne exécutée telle quelle"   "$out" 'CMD:[install zzzzqq]'

  print -r -- "→ ⏎ sans le focus, sur un mot vide, part telle quelle"
  # Rien n'a été tapé, donc rien n'a été choisi : le premier candidat par ordre
  # alphabétique n'est la réponse à rien. Sans la garde, « brew ␣⏎ » lançait
  # `brew install` — et « brew uninstall ␣⏎ », le premier paquet installé.
  out=$(visible "$(jigger_type $'brew \n')")
  check "rien n'est posé"               "$out" 'CMD:[]'
  # Le focus, lui, est un choix : ↓ puis ⏎ pose le candidat désigné.
  out=$(visible "$(jigger_type $'brew \e[B\n')")
  check "avec le focus, ⏎ pose"         "$out" 'CMD:[uninstall]'

  print -r -- "→ ^G ferme le popup et laisse la ligne intacte"
  out=$(visible "$(jigger_type $'brew u\x07\n')")
  check "ligne exécutée telle quelle"   "$out" 'CMD:[u]'

  print -r -- "→ ⏎ efface le cadre avant la sortie de la commande"
  out=$(visible "$(jigger_type $'brew u\t\n')")
  check "aucun cadre après la sortie"   "${out##*CMD:\[uninstall\]}" '╭─' non

}

# Rien ne commence par le mot : ceux qui le contiennent s'affichent, et aucun n'est choisi
# (#220). La panne serait muette : ⏎ sur une faute de frappe installerait un inconnu. Seule
# la commande reçue par `brew` en juge.
#
# partout_rc pose un catalogue à soi, frais, où rien ne commence par « player ».
partout_rc() {
  local cache=${TMPDIR:-/tmp}/jigger-zpty-catalogue
  mkdir -p $cache
  print -rl -- dmidiplayer mplayer plan9port wget > $cache/formulae
  print -rl -- 5kplayer vlc > $cache/casks
  _jigger_rc $1 "export JIGGER_CACHE_DIR=$cache HOMEBREW_PREFIX=$cache"
}
# partout_recu joue des étapes et rend ce que `brew` a reçu, seul.
partout_recu() {
  local out=$(visible "$(jigger_etapes $rc "$@")")
  print -r -- "${${out##*CMD:\[}%%\]*}"
}

suite_partout() {
  local out rc=${TMPDIR:-/tmp}/jigger-zpty-partout.zsh
  partout_rc $rc

  print -r -- "→ les noms qui contiennent le mot, et pourquoi ils sont là"
  out=$(visible "$(jigger_etapes $rc 'T:brew install player')")
  check "ils sont proposés"               "$out" '5kplayer'
  check "aucun n'est courant"             "$out" ' –/3 '
  check "le pied le dit"                  "$out" 'contient « player »  ↓ parcourir  ^G fermer'

  print -r -- "→ ⏎ n'en prend jamais un de lui-même"
  check "⏎ seul"                          "$(partout_recu $'T:brew install player\n')"         'install player'
  check "⇥ puis ⏎"                        "$(partout_recu $'T:brew install player\t\n')"       'install player'
  check "↓, une lettre, puis ⏎"           "$(partout_recu $'T:brew install playe\e[Br\n')"     'install player'
  check "↓, une lettre, ⇥ puis ⏎"         "$(partout_recu $'T:brew install playe\e[Br\t\n')"   'install player'
  check "↓ ↑ puis ⏎"                      "$(partout_recu $'T:brew install player\e[B\e[A\n')" 'install player'
  # En regex, « player » trouve les mêmes noms et désigne le premier. Quitter ce mode ne le
  # garde pas choisi.
  check "↓ en regex, puis ^R"             "$(partout_recu $'T:brew install w\x12\e[B\x7fplayer\x12\n')" 'install player'
  # Le terminal n'a pas répondu à la dernière lettre : le cadre à l'écran est celui de la
  # ligne d'avant, où un nom était désigné. Ce n'est pas lui qui doit partir.
  check "⏎ sur un cadre en retard"        "$(partout_recu 'T:brew install pla' 'M:y' $'T:\n')"    'install play'
}

suite_partout_choix() {
  local rc=${TMPDIR:-/tmp}/jigger-zpty-partout.zsh
  partout_rc $rc

  print -r -- "→ ↓ entre dans la liste : là, un nom est choisi"
  check "↓ ⏎"                             "$(partout_recu $'T:brew install player\e[B\n')"      'install --cask 5kplayer'
  check "↓ ↓ ⏎"                           "$(partout_recu $'T:brew install player\e[B\e[B\n')"  'install dmidiplayer'
  check "↓ ⇥ ⏎"                           "$(partout_recu $'T:brew install player\e[B\t\n')"    'install --cask 5kplayer'

  print -r -- "→ une liste ordinaire désigne toujours son premier candidat"
  # Des mots assez longs : là où brew existe, les paquets installés de la machine s'ajoutent
  # aux candidats, et « w » y désignait warp.
  check "⏎ complète"                      "$(partout_recu $'T:brew install wge\n')"             'install wget'
  check "après ↓ et une lettre, aussi"    "$(partout_recu $'T:brew install plan\e[B9\n')"      'install plan9port'
}

# Un nom que le gestionnaire accepte part tel qu'il a été tapé (#211).
noms_rc() {
  local dir=${TMPDIR:-/tmp}/jigger-zpty-noms
  mkdir -p $dir/local $dir/Cellar/node-sass/1.0
  print -rl -- gnupg kubectl-ai kubernetes-cli node node-sass python-argcomplete python@3.15 wget > $dir/formulae
  print -rl -- gpg-suite > $dir/casks
  print -rl -- $'gpg\tF>gnupg' $'kubectl\tF>kubernetes-cli' $'python\tF>python@3.15' > $dir/brew-aliases
  print -rl -- 'extra baobab 50-1' 'extra gnome-2048 50-1' 'extra gdm 50-1' > $dir/pacman-sync
  print -rl -- '#jigger-tri-1' $'gnome\tbaobab gdm' > $dir/pacman-groupes
  print -rl -- '#jigger-tri-1' > $dir/pacman-fournis
  _jigger_rc $1 "export JIGGER_CACHE_DIR=$dir HOMEBREW_PREFIX=$dir JIGGER_PACMAN_LOCAL=$dir/local JIGGER_SUDO=0
pacman() { print -r -- \"CMD:[\$*]\" }"
}
# recu rend ce que la commande a reçu, entre chevrons : « install python » est aussi le début
# de « install python-argcomplete ».
recu() { print -r -- "<$(partout_recu "$@")>" }

suite_nom_entier() {
  local out rc=${TMPDIR:-/tmp}/jigger-zpty-noms.zsh
  noms_rc $rc

  print -r -- "→ un alias, un groupe : affichés avec ce qu'ils désignent, et lancés tels quels"
  out=$(visible "$(jigger_etapes $rc 'T:brew install python')")
  check "le popup dit ce qu'est l'alias"  "$out" '→ python@3.15'
  out=$(visible "$(jigger_etapes $rc 'T:pacman -S gnome')")
  check "et ce qu'est le groupe"          "$out" 'groupe de 2 paquets'
  check "brew install python"             "$(recu $'T:brew install python\n')"          '<install python>'
  check "brew install gpg"                "$(recu $'T:brew install gpg\n')"             '<install gpg>'
  check "brew install kubectl"            "$(recu $'T:brew install kubectl\n')"         '<install kubectl>'
  check "pacman -S gnome"                 "$(recu $'T:pacman -S gnome\n')"              '<-S gnome>'
}

suite_nom_absent() {
  local out rc=${TMPDIR:-/tmp}/jigger-zpty-noms.zsh
  noms_rc $rc

  print -r -- "→ un paquet connu, qui n'est pas installé"
  out=$(visible "$(jigger_etapes $rc 'T:brew uninstall node')")
  check "le pied le dit"                  "$out" "« node » n'est pas installé  ↓ parcourir"
  check "⏎ laisse la ligne"               "$(recu $'T:brew uninstall node\n')"          '<uninstall node>'
  check "↓ ⏎ choisit"                     "$(recu $'T:brew uninstall node\e[B\n')"      '<uninstall node-sass>'

  print -r -- "→ les témoins : ⏎ complète toujours un nom commencé, et une sous-commande"
  check "brew install wget"               "$(recu $'T:brew install wget\n')"            '<install wget>'
  check "brew install python-"             "$(recu $'T:brew install python-\n')"         '<install python-argcomplete>'
  check "brew u"                          "$(recu $'T:brew u\n')"                       '<uninstall>'
}

suite_prompt() {
  local out

  # ── Bloc oh-my-posh ────────────────────────────────────────────────────────────────
  # Un dossier neuf par cas : le journal des appels au faux jigger ne doit rien traîner
  # d'un cas à l'autre.
  local dir rc appels

  print -r -- "→ bloc oh-my-posh : le compteur est exporté depuis le cache"
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'echo hi\n' $rc)")
  appels=$(cat $dir/appels)
  check "compteur exporté"              "$out" 'jf=10'
  check "cache frais, aucun appel"      "$appels" 'refresh' non

  print -r -- "→ une sous-commande brew inoffensive ne rafraîchit rien"
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'brew list\n' $rc)")
  appels=$(cat $dir/appels)
  check "brew list ne force rien"       "$appels" 'refresh' non
  check "compteur inchangé"             "$out" 'jf=10'

  print -r -- "→ après un brew upgrade, le compteur est juste dès le prompt suivant"
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'brew upgrade\n' $rc)")
  appels=$(cat $dir/appels)
  check "rafraîchissement forcé"        "$appels" 'prompt --refresh --wait'
  check "compteur remis à jour"         "${out##*CMD:\[upgrade\]}" 'jf=vide'
  check "l'ancien compteur a disparu"   "${out##*CMD:\[upgrade\]}" 'jf=10' non

  print -r -- "→ le catalogue est réchauffé au chargement, et après un brew tap"
  # Le réchauffement ne regarde pas le bloc de prompt : le catalogue sert à la
  # complétion. On l'observe ici parce que le faux jigger journalise ses appels.
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'brew tap foo/bar\n' $rc)")
  appels=$(cat $dir/appels)
  check "réchauffement au chargement"   "$appels" 'warm'
  check "puis après le tap"             "$appels" 'warm --all'

  print -r -- "→ un brew install ne réchauffe pas le catalogue"
  # Il installe un paquet que le catalogue connaissait déjà — et les installés se lisent
  # dans Cellar et Caskroom, sans cache à refaire.
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'brew install jq\n' $rc)")
  check "aucun réchauffement inutile"   "$(cat $dir/appels)" 'warm --all' non

  print -r -- "→ la détection voit brew derrière un préfixe, et pas dans une citation"
  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'HOMEBREW_NO_AUTO_UPDATE=1 brew install jq\n' $rc)")
  check "affectation en tête"           "$(cat $dir/appels)" 'prompt --refresh --wait'

  dir=$(mktemp -d); rc=$dir/rc.zsh; _jigger_prompt_rc $rc $dir
  out=$(visible "$(jigger_type $'echo brew upgrade\n' $rc)")
  check "brew cité ne compte pas"       "$(cat $dir/appels)" 'refresh' non

}

suite_chargement() {
  local out

  print -r -- "→ JIGGER_BIN désigne un binaire absent du PATH"
  # Le cas de développement que la documentation recommande : le `bin` de Homebrew précède
  # `~/.local/bin`, donc on désigne le binaire compilé par JIGGER_BIN. Le garde-fou
  # d'installation cherchait « jigger » en dur dans le PATH et déclarait le greffon inactif
  # alors que le binaire désigné marchait — panne d'autant plus déroutante que le message
  # parlait d'un binaire introuvable.
  local actif
  actif=$(env PATH=/usr/bin:/bin JIGGER_BIN=$bin zsh -f -c \
          "source $root/shell/jigger.plugin.zsh; print \${+functions[_jigger_elever]}" 2>&1 | tail -1)
  check "greffon actif hors PATH"       "$actif" 1

  print -r -- "→ pacman : l'élévation du chemin popup (#167)"
  # Les prédicats se lisent sans pseudo-terminal, dans un zsh jetable — comme la
  # résolution de langue plus haut. Pas de zle, pas de pacman lancé : ce qui est testé,
  # c'est la DÉCISION, et elle est pure.
  #
  # Les expansions sont ACCOLÉES — « ${op}:root » et non « $op:root ». zsh applique les
  # modificateurs d'historique à une expansion nue : « $op:root » se lit « ${op:r} » (retire
  # l'extension) suivi du littéral « oot », et « :libre » se lit « :l » (minuscules) suivi
  # de « ibre ». Le piège est sournois parce qu'il mutile les DEUX côtés de la comparaison :
  # la suite passait sur macOS en comparant « -Soot » à « -Soot », et c'est Arch qui l'a
  # démasqué.
  #
  # JIGGER_SUDO=1 est posé dans l'environnement à dessein : `config --export` n'écrase pas
  # ce qui vient de l'environnement (internal/config/export.go), donc un fichier de
  # configuration où l'utilisateur aurait mis « sudo = 0 » ne fait pas échouer la suite.
  if (( EUID == 0 )); then
    print -r -- "  (sauté : la suite tourne en root, où _jigger_besoin_sudo se désarme)"
  else
    local casfile=$(mktemp) verdicts
    cat >$casfile <<'FINCAS'
source $JIGGER_ROOT/shell/jigger.plugin.zsh
# Sentinelle. Un greffon non chargé laisse _jigger_pacman_root indéfini ; l'appel échoue
# alors, « échec » se lit « libre », et TOUTES les assertions négatives passent à vide.
# Sans cette ligne, la suite dit « ok » sur un greffon mort.
print -r -- "greffon:${+functions[_jigger_pacman_root]}"
for op in -S -Syu -Sy -Sc -Sw -Su -R -Rns -Rdd -U -D -Fy -Ss -Si -Sl -Sg -Sp -Sup -Qs -Qu -Fs -V; do
  if _jigger_pacman_root $op; then print -r -- "${op}:root"; else print -r -- "${op}:libre"; fi
done
lignes=(
  'pacman -S fd' 'pacman -Syu' 'pacman -Sc' 'pacman -Fy' 'pacman -S --noconfirm fd'
  'command pacman -S fd' 'env FOO=1 pacman -S fd' '/usr/bin/pacman -S fd'
  'pacman -Ss fd' 'pacman -Qu' 'sudo pacman -S fd' 'doas pacman -S fd'
  'yay -S fd' 'paru -S fd' 'brew install fd' 'pacman' 'echo hi && pacman -S fd'
)
for ligne in "${lignes[@]}"; do
  if _jigger_besoin_sudo "$ligne"; then print -r -- "[${ligne}]:sudo"; else print -r -- "[${ligne}]:tel-quel"; fi
done
FINCAS
    verdicts=$(JIGGER_ROOT=$root JIGGER_BIN=$bin JIGGER_SUDO=1 zsh -f $casfile 2>/dev/null)

    check "greffon chargé dans le zsh jetable" "$verdicts" 'greffon:1'

    local op
    for op in -S -Syu -Sy -Sc -Sw -Su -R -Rns -Rdd -U -D -Fy; do
      check "$op exige root"            "$verdicts" "${op}:root"
    done
    # -Sc et -Sw sont l'écart assumé avec _jigger_pacman_mutant, qui les range en lecture.
    for op in -Ss -Si -Sl -Sg -Sp -Sup -Qs -Qu -Fs -V; do
      check "$op se passe de root"      "$verdicts" "${op}:libre"
    done

    local ligne
    for ligne in 'pacman -S fd' 'pacman -Syu' 'pacman -Sc' 'pacman -Fy' \
                 'pacman -S --noconfirm fd' 'command pacman -S fd' \
                 'env FOO=1 pacman -S fd' '/usr/bin/pacman -S fd'; do
      check "« $ligne » est élevée"      "$verdicts" "[${ligne}]:sudo"
    done
    # Les refus valent autant que l'acceptation — surtout yay et paru, qui appellent sudo
    # eux-mêmes et refusent de tourner en root, et le ET logique, où préfixer la ligne
    # élèverait `echo` au lieu de `pacman`.
    for ligne in 'pacman -Ss fd' 'pacman -Qu' 'sudo pacman -S fd' 'doas pacman -S fd' \
                 'yay -S fd' 'paru -S fd' 'brew install fd' 'pacman' \
                 'echo hi && pacman -S fd'; do
      check "« $ligne » part telle quelle" "$verdicts" "[${ligne}]:tel-quel"
    done

    verdicts=$(JIGGER_ROOT=$root JIGGER_BIN=$bin JIGGER_SUDO=0 zsh -f $casfile 2>/dev/null)
    check "JIGGER_SUDO=0 désarme"       "$verdicts" '[pacman -S fd]:tel-quel'
    rm -f $casfile
  fi

  print -r -- "→ un binaire absent au chargement ne desarme plus le greffon"
  # C'est LE cas de non-regression de #184. Le greffon testait le binaire une seule fois,
  # au chargement, et sortait par `return` s'il ne le trouvait pas : plus aucun widget, et
  # ce pour toute la vie du shell. Le message partait au premier effacement d'ecran, et il
  # ne restait que « le popup ne marche plus », des heures apres la cause.
  #
  # Observable sans pseudo-terminal : il suffit de demander a un zsh jetable si le widget
  # existe. C'est aussi la seule chose qui compte ici -- que le greffon soit ARME, pret a
  # servir des que le binaire reparait.
  local arme
  arme=$(env -i HOME=$HOME PATH=/usr/bin:/bin zsh -f -c \
         "source $root/shell/jigger.plugin.zsh; print \$(( \${+widgets[_jigger_widget]} ))" 2>/dev/null)
  check "widget arme malgre l'absence de binaire" "$arme" 1

  # Et il ne se plaint pas au chargement : la plainte appartient au moment ou l'utilisateur
  # tape une commande surveillee, pas au demarrage du shell ou elle defilera.
  local bruit
  bruit=$(env -i HOME=$HOME PATH=/usr/bin:/bin zsh -f -c \
          "source $root/shell/jigger.plugin.zsh" 2>&1)
  check "rien n'est dit au chargement" "$bruit" 'jigger' non

  # Le verdict positif est memoise pour toujours, le negatif pour la LIGNE seulement.
  # Trois mesures d'affilee, qui disent les trois etages :
  #   1. sans binaire            -> echec ;
  #   2. binaire pose, meme ligne -> echec encore, et SANS relancer `--version` : c'est ce
  #      qui evite un sous-processus par frappe a qui a un binaire trop ancien ;
  #   3. ligne suivante           -> succes, sans rouvrir de terminal. C'est #184.
  local rejoue
  rejoue=$(env -i HOME=$HOME PATH=/usr/bin:/bin zsh -f -c \
           "source $root/shell/jigger.plugin.zsh
            _jigger_utilisable 2>/dev/null; a=\$?
            path=( $root /usr/bin /bin )
            _jigger_utilisable 2>/dev/null; b=\$?
            _jigger_line_init 2>/dev/null
            _jigger_utilisable 2>/dev/null; c=\$?
            print \$a\$b\$c" 2>/dev/null)
  check "verdict negatif borne a la ligne, binaire repris a la suivante" "$rejoue" '110'

  print -r -- "→ le binaire paraît après le chargement : la configuration est lue alors (#207)"
  # Le greffon est chargé sans binaire, puis le binaire entre dans le PATH et une ligne
  # commence : ce que fait un `make install` ou un `brew link` en cours de session.
  local tard=${TMPDIR:-/tmp}/jigger-zpty-tard.zsh conf=${TMPDIR:-/tmp}/jigger-zpty-tard-config
  local -a tot=(env -i HOME=$HOME PATH=/usr/bin:/bin JIGGER_CONFIG=$conf LANG=en_US.UTF-8 zsh -f -c)
  cat > $tard <<RC
charger() { source $root/shell/jigger.plugin.zsh }
paraitre() { path=( $root /usr/bin /bin ); _jigger_line_init 2>/dev/null; _jigger_utilisable }
transmis() { env | sed -nE 's/^JIGGER_(PAGER|CACHE_DIR|THEME|LIVE|ROWS|LANG)=(.*)/[\1=\2]/p' }
touche() { local -a t=( \$(bindkey -- \$1) ); print -r -- "<\$1 \$t[2]>" }
RC

  print -r -- $'rows = 5\nsudo = 0\nlang = fr\ncommands = "brew apk"' > $conf
  out=$($tot "source $tard; charger; print \"avant=\$JIGGER_ROWS\"; paraitre
    print -r -- \"[ROWS=\$JIGGER_ROWS][SUDO=\$JIGGER_SUDO][lang=\$_jigger_lang][cmd=\$_jigger_commands]\"" 2>&1)
  check "sans binaire : le défaut"             "$out" 'avant=8'
  check "le fichier vaut ensuite"              "$out" '[ROWS=5][SUDO=0]'
  check "… la langue des messages aussi"       "$out" '[lang=fr]'
  check "… et les commandes surveillées"       "$out" '[cmd=brew apk jigger jg]'

  rm -f $conf
  out=$($tot "source $tard; JIGGER_PAGER=0; JIGGER_CACHE_DIR=/srv/essai; JIGGER_THEME=terminal
    charger; paraitre; transmis" 2>&1)
  check "JIGGER_PAGER, sans export, est transmis"     "$out" '[PAGER=0]'
  check "JIGGER_CACHE_DIR, sans export, est transmis" "$out" '[CACHE_DIR=/srv/essai]'
  check "JIGGER_THEME, sans export, est transmis"     "$out" '[THEME=terminal]'
  out=$($tot "source $tard; charger; paraitre; transmis
    print \"fin rows=\$JIGGER_ROWS cache=\$JIGGER_CACHE_DIR poses=\${#_jigger_poses}\"" 2>&1)
  check "les défauts du greffon ne sont pas exportés" "$out" '[' non
  check "… et sont reposés, tous retenus"      "$out" "fin rows=8 cache=$HOME/"
  check "… les dix"                            "$out" 'poses=10'

  # Ce que l'utilisateur a posé garde le dernier mot, avant comme après le chargement.
  print -r -- $'rows = 5\nmin_columns = 40' > $conf
  out=$($tot "source $tard; JIGGER_ROWS=12; charger; JIGGER_MIN_COLUMNS=50; paraitre
    print \"[\$JIGGER_ROWS/\$JIGGER_MIN_COLUMNS]\"" 2>&1)
  check "un choix de l'utilisateur l'emporte"  "$out" '[12/50]'

  # Un popup éteint parce que CE terminal est muet le reste : c'est un constat, pas un défaut.
  out=$($tot "source $tard; JIGGER_LIVE=1; charger; _jigger_eteindre; paraitre
    print \"live=\$JIGGER_LIVE\"; transmis" 2>&1)
  check "terminal muet : le popup reste éteint" "$out" 'live=0'
  check "… et les processus fils n'en héritent pas" "$out" '[LIVE=0]' non

  # Les touches sont prises au chargement, avec les défauts : il faut rendre celles que le
  # fichier ne voulait pas, à qui les avait.
  print -r -- 'key = "^X^F"' > $conf
  out=$($tot "source $tard; bindkey '^I' menu-complete; charger; touche '^I'; paraitre
    touche '^I'; touche '^X^F'" 2>&1)
  check "touche du fichier : prise"            "$out" '<^X^F _jigger_widget>'
  check "… et ⇥ rendue à qui l'avait"          "$out" '<^I menu-complete>'
  print -r -- 'live = 0' > $conf
  out=$($tot "source $tard; bindkey '^N' menu-complete; charger; paraitre
    for t in '^N' '^R' '^M' '^[[A' '^[OB' '^I'; do touche \$t; done; print live=\$JIGGER_LIVE" 2>&1)
  check "popup refusé par le fichier : éteint" "$out" 'live=0'
  check "… ^N rendue"                          "$out" '<^N menu-complete>'
  check "… ^R rendue"                          "$out" '<^R history-incremental-search-backward>'
  check "… ⏎ rendue"                           "$out" '<^M accept-line>'
  check "… ↑ rendue"                           "$out" '<^[[A up-line-or-history>'
  check "… ↓ rendue"                           "$out" '<^[OB down-line-or-history>'
  check "… ⇥ gardée, pour le sélecteur"        "$out" '<^I _jigger_widget>'

  # Le bloc de prompt, armé par le fichier : sa fonction n'existait pas au chargement.
  print -r -- 'prompt = 1' > $conf
  out=$($tot "source $tard; charger; paraitre; JIGGER_CACHE_DIR=/nulle/part
    _jigger_last_refresh=\$EPOCHSECONDS; _jigger_precmd; print \"rc=\$? prompt=\$JIGGER_PROMPT\"" 2>&1)
  check "prompt = 1 : le bloc est armé"        "$out" 'rc=0 prompt=1'
  check "… sans fonction manquante"            "$out" 'not found' non

  # Le fichier peut désigner un AUTRE binaire : c'est lui qu'il faut alors juger.
  print -r -- 'bin = /nulle/part/jigger' > $conf
  out=$($tot "source $tard; charger; paraitre; print \"rc=\$? bin=\$JIGGER_BIN\"" 2>&1)
  check "bin du fichier : jugé à son tour"     "$out" 'rc=1 bin=/nulle/part/jigger'
  check "… et la plainte le nomme"             "$out" '"/nulle/part/jigger" not found'

  # L'export ne se paie qu'une fois : ni s'il a réussi au chargement, ni une fois rattrapé.
  local compte=${TMPDIR:-/tmp}/jigger-zpty-compte
  mkdir -p $compte
  print -r -- $'#!/bin/sh\necho "$*" >> '$compte$'/appels\nexec '$bin' "$@"' > $compte/jigger
  chmod +x $compte/jigger
  rm -f $conf
  out=$($tot "source $tard; charger; path=( $compte \$path )
    for i in 1 2 3; do _jigger_line_init 2>/dev/null; _jigger_utilisable; done
    print \"tard=\$(grep -c -- --export $compte/appels)\"
    : > $compte/appels; charger; _jigger_utilisable; print \"tot=\$(grep -c -- --export $compte/appels)\"" 2>&1)
  check "un seul export après coup"            "$out" 'tard=1'
  check "un seul quand il a réussi au chargement" "$out" 'tot=1'
  rm -rf $compte $tard

  # Et à l'écran : le PREMIER cadre a déjà la bonne hauteur, sous nounset et err_exit
  # compris — la lecture se fait dans un widget, avec les options de l'utilisateur.
  local tard_rc=${TMPDIR:-/tmp}/jigger-zpty-tard-rc.zsh options
  print -r -- 'rows = 5' > $conf
  for options in '' 'setopt nounset err_exit'; do
    _jigger_rc $tard_rc "for v in \${(k)parameters[(I)JIGGER_*]}; do unset \$v; done
export JIGGER_LANG=fr JIGGER_CONFIG=$conf; PATH=/usr/bin:/bin
arrive() { path=( $root \$path ) }"
    print -r -- "$options" >> $tard_rc
    out=$(visible "$(jigger_etapes $tard_rc T:$'brew \x15arrive\n' T:'brew ')")
    check "sans binaire : aucun cadre ${options:+($options)}" "${out%%§2§*}" '╭─' non
    out=${out##*§2§}
    check "binaire arrivé : le cadre paraît ${options:+($options)}" "$out" '╭─ brew'
    out=${${out#*╭─}%%╰*}
    check "… à la hauteur du fichier, dès le premier ${options:+($options)}" "=${#${(f)out}}=" '=6='
  done
  rm -f $tard_rc $conf

  print -r -- "→ une version qui n'est pas un nombre est une compilation de developpement (#229)"
  # `brew install --HEAD` donne « HEAD-<commit> ». is-at-least en comparait les chiffres : le
  # verdict dependait du commit. 9c0b8ec et 0bfc42b etaient refuses, ba2a5ce passait. Les
  # numeros, eux, doivent rester compares : 0.10.0 garde le refus, « (dev …) » compris.
  local faux=${TMPDIR:-/tmp}/jigger-zpty-version.$$
  local annonce attendu
  for annonce attendu in \
      'HEAD-9c0b8ec' 0  'HEAD-0bfc42b' 0  'HEAD-ba2a5ce' 0 \
      '0.11.0' 0  '0.10.0' 1  '0.10.0 (dev 9c0b8ec)' 1; do
    print -rl -- '#!/bin/sh' "[ \"\$1\" = --version ] && echo 'jigger $annonce'" 'exit 0' > $faux
    chmod +x $faux
    arme=$(env -i HOME=$HOME PATH=/usr/bin:/bin JIGGER_BIN=$faux zsh -f -c \
           "source $root/shell/jigger.plugin.zsh
            _jigger_utilisable 2>/dev/null; print \"rc=\$?\"" 2>/dev/null)
    check "« jigger $annonce » : $( (( attendu )) && print refuse || print accepte )" "$arme" "rc=$attendu"
  done
  rm -f $faux

  print -r -- "→ le greffon se charge et sert sous « setopt nounset » (#205)"
  # Sous nounset, lire une variable absente est une erreur : au chargement, elle interrompt
  # le `source` et le greffon n'est pas installé du tout ; à la frappe, elle s'écrit
  # au milieu de la ligne en cours. `env -i` ôte les variables que la machine de test
  # aurait posées, sans quoi une référence nue passerait inaperçue.
  local mode
  for mode in 0 1; do
    arme=$(env -i HOME=$HOME PATH=$root:/usr/bin:/bin JIGGER_PROMPT=$mode zsh -f -c \
           "setopt nounset
            source $root/shell/jigger.plugin.zsh; r=\$?
            print \"rc=\$r widget=\${+widgets[_jigger_widget]} precmd=\${+functions[_jigger_precmd]}\"" 2>&1)
    check "chargement complet (JIGGER_PROMPT=$mode)" "$arme" 'rc=0 widget=1 precmd=1'
    check "chargement sans erreur (JIGGER_PROMPT=$mode)" "$arme" 'parameter not set' non
  done

  # Le profil couleur se décide à chaque rendu, sur trois variables que rien ne garantit.
  # TERM ne peut pas manquer dans un pseudo-terminal : la fonction est appelée seule.
  arme=$(env -i HOME=$HOME PATH=$root:/usr/bin:/bin zsh -f -c \
         "source $root/shell/jigger.plugin.zsh
          unset NO_COLOR COLORTERM TERM; setopt nounset
          print \"profil=\$(_jigger_color)\"" 2>&1)
  check "profil couleur sans NO_COLOR, COLORTERM ni TERM" "$arme" 'profil=16'
  check "… et sans erreur"              "$arme" 'parameter not set' non

  # Et à la frappe : le chargement ne lit pas ce que lisent les widgets. Le rc retire ce
  # que le greffon consulte sans le poser lui-même.
  local nounset_rc=${TMPDIR:-/tmp}/jigger-zpty-nounset.zsh
  _jigger_rc $nounset_rc "unset NO_COLOR COLORTERM JIGGER_CACHE_DIR JIGGER_THEME; setopt nounset"
  out=$(visible "$(jigger_type $'brew u\e[B\t\n' $nounset_rc)")
  check "nounset : cadre affiché"       "$out" '╭─ brew'
  check "nounset : ↓ puis ⇥ insèrent"   "$out" 'CMD:[upgrade]'
  check "nounset : aucune erreur à la frappe" "$out" 'parameter not set' non
  rm -f $nounset_rc

  print -r -- "→ l'insertion ne laisse pas traîner la suggestion de zsh-autosuggestions"
  # zsh-autosuggestions garde sa proposition dans POSTDISPLAY et ne la recalcule qu'aux
  # widgets qu'il enveloppe. Les nôtres n'en sont pas : sans effacement explicite, la
  # suggestion calculée pour « ssh » survit à l'insertion et se colle derrière l'hôte
  # posé — « ssh aquarium » suivi d'un « debian13 » périmé (#185).
  #
  # Sauté, et non échoué, si zsh-autosuggestions n'est pas installé : c'est une
  # dépendance de la machine de test, pas du greffon.
  local srck=${TMPDIR:-/tmp}/jigger-zpty-suggest.zsh
  local hist=${TMPDIR:-/tmp}/jigger-zpty-suggest.hist
  if _jigger_suggest_rc $srck $hist 2>/dev/null; then
    # Sans Tab : la suggestion DOIT être là, sinon le cas ne prouve rien.
    out=$(visible "$(jigger_type 'ssh ' $srck)")
    check "la suggestion est bien proposée avant l'insertion" "$out" 'debian13'

    # Avec Tab : le candidat est posé, la suggestion périmée a disparu de la LIGNE.
    # On cherche la collision elle-même — le candidat immédiatement suivi de la
    # suggestion — et non « debian13 » seul, qui reste un hôte légitime du cadre.
    out=$(visible "$(jigger_type $'ssh \taq' $srck)")
    check "pas de suggestion collée au candidat inséré" "$out" 'aquariumdebian13' non
    rm -f $srck $hist
  else
    print -r -- "  skip zsh-autosuggestions absent — cas « suggestion périmée » non joué"
  fi

}

# jigger_lancer <commande> : ce qu'une commande écrit dans un pseudo-terminal, tel quel, sans
# le retour chariot que le terminal ajoute à chaque ligne. Dix secondes au plus.
#
# Bubble Tea demande sa couleur de fond au terminal dès le démarrage (OSC 11, puis la place
# du curseur) et attend la réponse cinq secondes : le banc répond, et ôte la question, qu'un
# terminal n'affiche pas.
jigger_lancer() {
  local out='' bloc question=$'\e]11;?\e\\\e[6n'
  local -i i
  # Le `read` final retient le terminal ouvert : sous Linux, fermé trop tôt, il perd la fin.
  zpty -b lancer "$1; print -n FIN; read -t 10"
  for (( i = 0; i < 500; i++ )); do
    while zpty -r -t lancer bloc 2>/dev/null; do out+=$bloc; done
    if [[ $out == *$question* ]]; then
      out=${out/$question}
      zpty -w -n lancer $'\e[1;1R'
    fi
    [[ $out == *FIN ]] && break
    sleep 0.02
  done
  zpty -d lancer 2>/dev/null
  [[ $out == *FIN ]] || { print -r -- "PAS DE FIN : $out"; return 0 }
  print -r -- "${${out%FIN}//$'\r'/}"
}

suite_obsoletes() {
  local out
  # scoop se lit sur le disque, sans sous-processus : le même sur toute machine.
  local scoop=${TMPDIR:-/tmp}/jigger-zpty-scoop
  mkdir -p $scoop/apps/ripgrep/current $scoop/buckets/main/bucket
  print -r -- '{"version":"14.1.0"}' >$scoop/apps/ripgrep/current/manifest.json
  print -r -- '{"bucket":"main"}'    >$scoop/apps/ripgrep/current/install.json
  print -r -- '{"version":"14.1.2"}' >$scoop/buckets/main/bucket/ripgrep.json
  local env="env -u NO_COLOR -u CLICOLOR JIGGER_PAGER=0 SCOOP=$scoop SCOOP_GLOBAL=$scoop/aucun JIGGER_LANG=fr TERM=xterm-256color COLORTERM=truecolor"
  local commande="$bin outdated --pm scoop" esc=$'\e['
  local nu=$'PAQUET   ACTUEL  DISPO   SOURCE\nripgrep  14.1.0  14.1.2  main'

  print -r -- "→ « outdated » dans un terminal : ce qui change, et un total"
  out=$(jigger_lancer "$env $commande")
  check "l'ancienne version s'efface"   "$out" "${esc}2m14.1.0${esc}0m"
  check "la partie qui change ressort"  "$out" "14.1.${esc}1;32m2${esc}0m"
  check "le total suit, et la commande" "$out" "${esc}2m1 paquet à mettre à jour · ${esc}0mjg upgrade --pm scoop"
  out=$(jigger_lancer "$env JIGGER_THEME=terminal $commande")
  check "le thème « terminal » aussi"   "$out" "14.1.${esc}1;32m2${esc}0m"

  print -r -- "→ « outdated » ailleurs : la sortie de toujours, octet pour octet"
  egal() { if [[ $2 == $3 ]]; then print -r -- "  ok   $1"; else
           print -r -- "  FAIL $1 : ${(qqqq)2}"; (( failed += 1 )); fi }
  egal "NO_COLOR"           "$(jigger_lancer "$env NO_COLOR=1 $commande")" $nu
  egal "TERM=dumb"          "$(jigger_lancer "$env TERM=dumb COLORTERM= $commande")" $nu
  # Le terminal est là, mais la sortie n'y va pas.
  egal "un tube"            "$(jigger_lancer "$env $commande | cat")" $nu
  egal "un tube, CLICOLOR_FORCE" "$(jigger_lancer "$env CLICOLOR_FORCE=1 $commande | cat")" $nu
  jigger_lancer "$env $commande >$scoop/sortie" >/dev/null
  egal "un fichier"         "$(<$scoop/sortie)" $nu
  out=$(jigger_lancer "$env $commande --json")
  check "--json dans un terminal"       "$out" '"available": "14.1.2"'
  check "… sans couleur"                "$out" "$esc" non
  check "… ni total"                    "$out" 'à mettre à jour' non
  rm -rf $scoop
}

# --select dans une substitution de commande : la sortie standard est un tube, mais le terminal
# est là, et c'est sur lui que la vue se dessine (#224).
suite_selection() {
  local scoop=${TMPDIR:-/tmp}/jigger-zpty-select nom out recu bloc touches
  local -i i envoye
  for nom in fd ripgrep; do
    mkdir -p $scoop/apps/$nom/current $scoop/buckets/main/bucket
    print -r -- '{"version":"1.0.0"}' >$scoop/apps/$nom/current/manifest.json
    print -r -- '{"bucket":"main"}'   >$scoop/apps/$nom/current/install.json
    print -r -- '{"version":"2.0.0"}' >$scoop/buckets/main/bucket/$nom.json
  done
  local env="env SCOOP=$scoop SCOOP_GLOBAL=$scoop/aucun JIGGER_LANG=fr TERM=xterm-256color"

  # choisir <touches> : joue la substitution, frappe une fois la vue dessinée, et laisse le
  # flux du terminal dans $out, ce que la substitution a reçu dans $recu.
  choisir() {
    touches=$1 out='' envoye=0
    rm -f $scoop/recu
    zpty -b choisir "stty cols 80 rows 24; x=\$($env $bin outdated --pm scoop --select); print -rn -- \"\$?|\$x\" >$scoop/recu; print -n FIN; read -t 10"
    for (( i = 0; i < 500; i++ )); do
      while zpty -r -t choisir bloc 2>/dev/null; do out+=$bloc; done
      if (( ! envoye )) && [[ $out == *ripgrep* ]]; then
        zpty -w -n choisir $touches
        envoye=1
      fi
      [[ $out == *FIN ]] && break
      sleep 0.02
    done
    zpty -d choisir 2>/dev/null
    recu=''; [[ -r $scoop/recu ]] && recu=$(<$scoop/recu)
    return 0
  }
  recoit() { if [[ $recu == $2 ]]; then print -r -- "  ok   $1"; else
             print -r -- "  FAIL $1 : ${(qqqq)recu}"; (( failed += 1 )); fi }

  print -r -- "→ « x=\$(jg … --select) » : la vue sur le terminal, les noms dans le tube"
  choisir $'\r'
  check "la vue s'ouvre sur le terminal"    "$out" $'\e[?1049h'
  recoit "⏎ rend le seul nom courant"       '0|fd'
  choisir $'\x01\r'
  recoit "^A ⏎ rend tous les noms, un par ligne" $'0|fd\nripgrep'
  choisir $'\x07'
  check "la vue s'est ouverte avant ^G"     "$out" $'\e[?1049h'
  recoit "^G ne rend rien"                  '0|'
  rm -rf $scoop
}

bilan() {
  if (( failed )); then
    print -r -- ""
    print -r -- "$failed assertion(s) en échec"
    return 1
  fi
  print -r -- ""
  print -r -- "tout passe"
}

# Les parties de la suite ne partagent rien : chacune ouvre ses propres pseudo-terminaux et
# pose ses fichiers dans son TMPDIR. Elles se jouent donc en même temps — la suite passe son
# temps à attendre des touches, pas à calculer — et leurs sorties s'impriment dans l'ordre.
local -a parties=(reglages affichage navigation entree partout partout_choix nom_entier nom_absent prompt obsoletes selection chargement collage_balise collage_nu)

suite() {
  local banc partie
  local -i echecs=0
  banc=$(mktemp -d)
  for partie in $parties; do
    mkdir $banc/$partie
    TMPDIR=$banc/$partie $script --partie $partie >$banc/$partie.sortie 2>&1 &
  done
  wait
  for partie in $parties; do
    print -r -- "── $partie"
    print -r -- "$(<$banc/$partie.sortie)"
    # Le verdict se lit dans la sortie, et son ABSENCE est un échec : une partie morte en
    # route ne dit ni « FAIL » ni « tout passe ».
    [[ "$(tail -n 1 $banc/$partie.sortie)" == "tout passe" ]] || (( echecs += 1 ))
  done
  rm -rf $banc
  print -r -- ""
  if (( echecs )); then
    print -r -- "$echecs partie(s) en échec"
    return 1
  fi
  print -r -- "les $#parties parties : tout passe"
}

case ${1:-} in
  (--suite) suite ;;
  (--partie)
    (( ${parties[(Ie)${2:-}]} )) || { print -u2 "parties : $parties"; return 2 }
    suite_$2; bilan ;;
  (--collage) suite_collage; bilan ;;
  ('')      print -u2 "usage: $0 <touches> [--visible] | --suite | --partie <nom> | --collage"; return 2 ;;
  (*)
    local out=$(jigger_type "$1")
    if [[ ${2:-} == --visible ]]; then visible "$out"; else print -r -- "$out"; fi
    ;;
esac
