#!/bin/sh
# Banc de non-régression de `jigger render`.
#
#   tests/render-golden.sh --capturer   # écrit la référence (après un changement de rendu voulu)
#   tests/render-golden.sh --verifier   # compare la sortie courante à la référence
#
# La sortie du popup est ce que le greffon lit à chaque frappe : elle ne doit pas bouger
# d'un octet sans qu'on l'ait voulu. Le banc balaie 920 combinaisons — 23 lignes, 5
# largeurs, 4 profils de couleur, avec et sans focus.
#
# ── Un catalogue fixe, versionné ──────────────────────────────────────────────────────
#
# La référence a longtemps été celle d'UNE machine : les candidats sortaient du cache
# Homebrew local, et un `brew update` suffisait à la faire échouer. Personne ne pouvait
# donc la rejouer ailleurs, ni lire dans une revue ce qu'un changement déplaçait.
#
# Le catalogue vient maintenant de tests/golden/catalogue : quelques noms publics par
# gestionnaire, leurs descriptions, une liste d'installés. Le banc en fait un dossier
# jetable, y bâtit les caches avec `jigger warm` — donc par le binaire éprouvé, quel que
# soit son format de cache —, et de faux gestionnaires, qui ne savent que rendre leurs
# descriptions, tiennent lieu des vrais : la réponse est la même sur toute machine.
#
# Le banc fait partie de `make test-all`. Un changement de rendu voulu se recapture à la
# main, dans le même commit : la différence de la référence est ce qu'on relit pour savoir
# ce qui a bougé.
#
#   JIGGER_BINAIRE=…   éprouve un autre binaire que ./jigger
set -eu

racine=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
reference="$racine/tests/golden/render-fr.txt"
binaire="${JIGGER_BINAIRE:-$racine/jigger}"
source="$racine/tests/golden/catalogue"

[ -x "$binaire" ] || { echo "compile d'abord : make build" >&2; exit 1; }

banc=$(mktemp -d)
trap 'rm -rf "$banc"' EXIT INT TERM

preparer() {
  mkdir -p "$banc/cache" "$banc/bin" "$banc/home/.ssh" "$banc/sorties" "$banc/scoop/apps/7zip/26.00" \
           "$banc/scoop/buckets/main/bucket" "$banc/pacman/firefox-162.0.1-1" "$banc/pacman/zsh-5.9.2-1"
  # `cp` pose des dates fraîches : les caches bruts ne sont pas périmés, donc `warm` ne
  # demande rien aux gestionnaires et se contente de les fusionner.
  cp "$source"/cache/* "$banc/cache/"
  while read -r chemin; do mkdir -p "$banc/prefix/$chemin"; done < "$source/installes"
  echo '{"version":"26.00","description":"File archiver"}' > "$banc/scoop/buckets/main/bucket/7zip.json"
  printf 'Host archlight\n  HostName 192.0.2.207\nHost pve\n  HostName 192.0.2.8\n' > "$banc/home/.ssh/config"
  # Les gestionnaires ne répondent qu'à ce que `warm` demande toujours : les descriptions, les
  # alias de Homebrew, les groupes de pacman.
  for nom in brew winget pacman yay; do printf '#!/bin/sh\n' > "$banc/bin/$nom"; done
  echo "case \"\$1\" in desc) cat '$source/reponses/brew-desc' ;; --cache) echo '$source/reponses/brew-cache' ;; esac" >> "$banc/bin/brew"
  echo "case \"\$1\" in -Ss) cat '$source/reponses/pacman-Ss' ;; -Sgg) cat '$source/reponses/pacman-Sgg' ;; esac" >> "$banc/bin/pacman"
  chmod +x "$banc"/bin/*

  export JIGGER_CACHE_DIR="$banc/cache" JIGGER_CONFIG="$banc/home/config" JIGGER_LANG=fr
  export HOME="$banc/home" XDG_CONFIG_HOME="$banc/home/.config" XDG_CACHE_HOME="$banc/home/.cache"
  export HOMEBREW_PREFIX="$banc/prefix"
  export SCOOP="$banc/scoop" SCOOP_GLOBAL="$banc/aucun" JIGGER_PACMAN_LOCAL="$banc/pacman" PATH="$banc/bin:$PATH"
  export JIGGER_PARTOUT=1 # comme les deux greffons (cf. runRender)
  unset JIGGER_THEME NO_COLOR 2>/dev/null || true
  "$binaire" warm > /dev/null
}

# Une ligne, toutes ses combinaisons. Chacune écrit dans son fichier : les lignes sont
# rendues en même temps, et l'ordre de la référence n'en dépend pas.
engendrer_ligne() {
  for cols in 30 48 58 80 120; do
    for couleur in never 16 256 truecolor; do
      for focus in true false; do
        printf '### %s | %s | %s | %s\n' "$1" "$cols" "$couleur" "$focus"
        "$binaire" render --line "$1" --cols "$cols" \
          --color "$couleur" --focus="$focus" --rows 8 2>&1 || true
      done
    done
  done
}

engendrer() {
  preparer
  n=10
  for ligne in "brew" "brew inst" "brew install fire" "brew install firefl" "brew uninstall " \
               "brew upgrade " "brew upgrade fire" "brew install refox" "brew install zzq" "brew list --" "winget install Git." \
               "scoop uninstall 7z" "yay -S fire" "yay -Qu " "jg upgrade " \
               "ssh " "jg" "jg inst" "jg install fire" "jg source " \
               "brew install python" "brew uninstall c4" "pacman -S gnome"; do
    engendrer_ligne "$ligne" > "$banc/sorties/$n" &
    n=$((n + 1))
  done
  wait
  cat "$banc"/sorties/*
}

case "${1:---verifier}" in
  --capturer)
    mkdir -p "$(dirname "$reference")"
    engendrer > "$reference"
    echo "référence écrite : $reference ($(grep -c '^### ' "$reference") combinaisons)"
    ;;
  --verifier)
    [ -f "$reference" ] || { echo "référence absente : lance --capturer" >&2; exit 1; }
    engendrer > "$banc/courant"
    if diff -u "$reference" "$banc/courant" > "$banc/ecart"; then
      echo "aucune différence ($(grep -c '^### ' "$reference") combinaisons)"
    else
      echo "ÉCART détecté :" >&2
      head -40 "$banc/ecart" >&2
      exit 1
    fi
    ;;
  *) echo "usage: $0 [--capturer|--verifier]" >&2; exit 2 ;;
esac
