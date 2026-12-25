#!/usr/bin/env bash
# Contrôles de la page avant déploiement. `--reseau` ajoute la vérification des
# liens externes (sinon la passe est hors-ligne, donc déterministe).
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
RACINE="$(cd .. && pwd)"
RESEAU=0
[ "${1:-}" = "--reseau" ] && RESEAU=1

# Les quatre pages du site et la page 404. Tout contrôle qui lit « la page » les lit toutes.
PAGES=(index.html parcours.html utiliser.html ssh.html 404.html)

# Les systèmes que le site montre. Le sélecteur en a trois depuis qu'Omarchy s'y
# est ajouté ; les énumérer ici plutôt que de les écrire en dur dans le contrôle 8
# fait qu'un quatrième ne demandera qu'une ligne.
SYSTEMES=(macos windows omarchy)

for p in "${PAGES[@]}"; do
    [ -f "$p" ] || { printf 'ÉCHEC  — page absente : %s\n' "$p" >&2; exit 1; }
done

echecs=0
ok()    { printf 'ok     — %s\n' "$1"; }
echec() { printf 'ÉCHEC  — %s\n' "$1" >&2; echecs=$((echecs + 1)); }

# --- 1. Parité des langues ------------------------------------------------
# Les clés employées dans le HTML, et celles définies dans le dictionnaire FR.
cles_html="$(cat "${PAGES[@]}" | grep -o 'data-i18n="[^"]*"' | cut -d'"' -f2 | sort -u)"
cles_fr="$(sed -n '/--- FR ---/,/--- \/FR ---/p' app.js \
           | grep -oE "^[[:space:]]+'[^']+':" \
           | sed -E "s/^[[:space:]]+'([^']+)':/\1/" | sort -u)"

manquantes="$(comm -23 <(printf '%s\n' "$cles_html") <(printf '%s\n' "$cles_fr"))"
orphelines="$(comm -13 <(printf '%s\n' "$cles_html") <(printf '%s\n' "$cles_fr"))"

if [ -n "$manquantes" ]; then
    echec "clés sans traduction française : $(echo "$manquantes" | tr '\n' ' ')"
else
    ok "toutes les clés du HTML sont traduites ($(printf '%s\n' "$cles_html" | wc -l | tr -d ' '))"
fi

if [ -n "$orphelines" ]; then
    echec "clés françaises inutilisées : $(echo "$orphelines" | tr '\n' ' ')"
else
    ok "aucune entrée orpheline dans le dictionnaire"
fi

# --- 2. Liens -------------------------------------------------------------
# Internes : chaque ancre doit désigner un id existant.
for p in "${PAGES[@]}"; do
    for ancre in $(grep -o 'href="#[^"]*"' "$p" | cut -d'"' -f2 | cut -c2- | sort -u); do
        [ "$ancre" = "top" ] && continue
        if grep -q "id=\"$ancre\"" "$p"; then
            ok "ancre #$ancre ($p)"
        else
            echec "ancre #$ancre ne désigne aucun id dans $p"
        fi
    done
done

# Externes : seulement sur demande, car ça dépend du réseau. Les quatre pages, et
# non la seule page d'accueil : le guide d'installation n'est cité que par
# utiliser.html, l'ADR-0005 que par ssh.html — deux liens qui échappaient au filet.
if [ "$RESEAU" = 1 ]; then
    for p in "${PAGES[@]}"; do
        for url in $(grep -o 'href="https\?://[^"]*"' "$p" | cut -d'"' -f2 | sort -u); do
            code="$(curl -sIL --max-time 10 -o /dev/null -w '%{http_code}' "$url" || echo 000)"
            case "$code" in
                2*|3*) ok "$url → $code ($p)" ;;
                *)     echec "$url → $code ($p)" ;;
            esac
        done
    done
fi

# --- 3. Commandes d'installation ------------------------------------------
# Chaque commande affichée doit exister mot pour mot dans l'un des deux guides :
# si un guide change et pas la page, la page ment. Deux fichiers et non un seul,
# parce que la marche à suivre est répartie entre eux — le parcours pas à pas
# vit dans getting-started.md, le bloc à copier-coller par plateforme dans
# installation.md, et le `git clone` du greffon Windows n'existe que là. Exiger
# le seul getting-started.md revenait à interdire d'écrire une étape pourtant
# documentée, donc à laisser le lecteur Windows sans son module.
GUIDES=("$RACINE/docs/getting-started.md" "$RACINE/docs/installation.md")
for p in "${PAGES[@]}"; do
    # `|| true` : une page sans commande fait sortir grep en 1, et `set -e`
    # arrêterait le vérificateur au milieu au lieu de passer à la page suivante.
    commandes="$(grep -o '<code data-verifier="install">[^<]*</code>' "$p" \
                 | sed 's/<[^>]*>//g' || true)"

    # Here-string, pas un tube : un `while` en bout de tube tourne dans un sous-shell,
    # où l'incrément de $echecs serait perdu et où le premier échec masquerait les suivants.
    while IFS= read -r commande; do
        [ -z "$commande" ] && continue
        trouve=""
        for g in "${GUIDES[@]}"; do
            if grep -Fq "$commande" "$g"; then trouve="$(basename "$g")"; break; fi
        done
        if [ -n "$trouve" ]; then
            ok "commande présente dans $trouve : $commande"
        else
            echec "commande absente de getting-started.md et d'installation.md ($p) : $commande"
        fi
    done <<< "$commandes"
done

# --- 4. En-têtes identiques -----------------------------------------------
# L'en-tête est recopié dans chaque page plutôt qu'injecté par app.js : la
# navigation doit exister sans JavaScript. Le prix, c'est cette vérification.
entete() { sed -n '/<header class="site-header">/,/<\/header>/p' "$1" | sed 's/ class="on"//'; }
reference="$(entete index.html)"
for p in "${PAGES[@]:1}"; do
    if [ "$(entete "$p")" = "$reference" ]; then
        ok "en-tête identique à celui d'index.html : $p"
    else
        echec "en-tête différent de celui d'index.html : $p"
    fi
done

# --- 5. Aucune couleur écrite en dur hors des jetons -----------------------
# Une couleur posée à la main dans une règle échappe à la palette : elle ne
# suivra pas le jour où la palette bouge, et c'est exactement ce qui a fait
# diverger la page de ses propres captures.
hors_jetons="$(sed '/^:root {/,/^}/d' styles.css \
               | grep -nE '#[0-9a-fA-F]{3,8}\b|rgba?\(' || true)"
if [ -n "$hors_jetons" ]; then
    echec "couleurs en dur hors de :root dans styles.css — $(printf '%s' "$hors_jetons" | head -3 | tr '\n' ' ')"
else
    ok "toutes les couleurs de styles.css viennent des jetons"
fi

# --- 6. Médias ------------------------------------------------------------
# website/media/ est une COPIE de docs/media/out/. La duplication est assumée
# — un lien symbolique ne survit pas à un git checkout sous Windows —, mais
# elle est vérifiée : une capture refaite et non recopiée échoue ici, elle ne
# part pas en ligne en silence.
source_medias="$RACINE/docs/media/out"
if ! compgen -G 'media/*.mp4' > /dev/null; then
    echec "aucun média dans website/media/"
else
    for f in media/*.mp4 media/*.png; do
        nom="$(basename "$f")"
        if [ ! -f "$source_medias/$nom" ]; then
            echec "média sans original dans docs/media/out : $nom"
        elif cmp -s "$f" "$source_medias/$nom"; then
            ok "média identique à son original : $nom"
        else
            echec "média différent de docs/media/out : $nom"
        fi
    done
fi

# --- 7. Démonstrations ----------------------------------------------------
# Une vidéo sans affiche montre un rectangle noir tant qu'elle n'est pas
# chargée — et, sous prefers-reduced-motion, elle ne montre jamais rien
# d'autre. L'affiche n'est donc pas un ornement : c'est le contenu de repli.
for p in "${PAGES[@]}"; do
    while IFS= read -r src; do
        [ -z "$src" ] && continue
        affiche="${src%.mp4}.png"
        if grep -Fq "poster=\"$affiche\"" "$p"; then
            ok "démonstration avec affiche : $(basename "$src") ($p)"
        else
            echec "démonstration sans affiche $affiche dans $p"
        fi
        [ -f ".$src" ] || echec "média absent : $src (cité par $p)"
    done <<< "$(grep -o 'data-src="/media/[^"]*\.mp4"' "$p" | cut -d'"' -f2)"
done

# --- 8. Symétrie des blocs par système ------------------------------------
# Sans JavaScript, TOUS les systèmes s'affichent : un bloc macOS sans son
# pendant Omarchy n'est pas une section masquée, c'est un trou. Le compte doit
# donc être le même pour chacun, dans chaque page — y compris quand un système
# n'a pas encore de capture : il a alors un bloc « demo-absent », qui dit
# l'absence au lieu de la laisser béer.
for p in "${PAGES[@]}"; do
    reference_n=""
    detail=""
    equilibre=1
    for sys in "${SYSTEMES[@]}"; do
        n="$(grep -c "data-os-block=\"$sys\"" "$p" || true)"
        detail="$detail $sys=$n"
        if [ -z "$reference_n" ]; then
            reference_n="$n"
        elif [ "$n" != "$reference_n" ]; then
            equilibre=0
        fi
    done
    if [ "$equilibre" = 1 ]; then
        ok "blocs par système équilibrés dans $p ($reference_n de chaque)"
    else
        echec "$p : blocs déséquilibrés —$detail"
    fi
done

# --- 9. Le nom d'hôte de la forge ne sort pas -----------------------------
# Rien de ce que le site publie ne cite gitlab.yg-devworks.com. Une adresse
# publiée est une porte de plus à défendre, et celle-ci désigne une machine du
# domicile ; le miroir GitHub sert le même code sous la même licence, donc la
# citer ne coûte rien au lecteur. Le contrôle vaut plus que la correction : sans
# lui, la prochaine page écrite à partir d'une copie de celle-ci reproduira
# l'adresse et personne ne rouvrira le pied de page.
#
# Les guides sont dans le lot parce que les pages y renvoient : une adresse
# chassée du HTML mais laissée dans getting-started.md reste à un clic.
FORGE='gitlab.yg-devworks.com'
PUBLIES=("${PAGES[@]}" app.js "${GUIDES[@]}")

# Trois formes n'ont pas d'équivalent sur GitHub : le tap Homebrew et le bucket
# Scoop n'y sont pas miroités, et le chemin de module Go est celui inscrit dans
# go.mod — le changer renommerait le module et casserait `go install` pour les
# versions déjà publiées. Les énumérer une par une plutôt que de les exclure par
# motif : tant qu'une ligne est ici, l'adresse est un choix assumé et pas un
# oubli, et le contrôle réclame qu'on retire la ligne dès que la forme disparaît,
# pour que la liste se vide au lieu de couvrir en silence un nouveau cas.
TOLEREES=(
    "$FORGE/yves/homebrew-cocktails.git" # tap Homebrew, pas de miroir GitHub
    "$FORGE/yves/scoop-jigger.git"       # bucket Scoop, pas de miroir GitHub
    "$FORGE/yves/jigger@latest"          # chemin de module Go, vit dans go.mod
)

for p in "${PUBLIES[@]}"; do
    # `|| true` : un fichier sans occurrence fait sortir grep en 1, et `set -e`
    # arrêterait le vérificateur avant les fichiers suivants.
    trouvees="$(grep -oE "${FORGE//./\\.}[^\"'< )]*" "$p" | sort -u || true)"
    while IFS= read -r url; do
        [ -z "$url" ] && continue
        toleree=0
        for t in "${TOLEREES[@]}"; do
            [ "$url" = "$t" ] && { toleree=1; break; }
        done
        [ "$toleree" = 1 ] || echec "$(basename "$p") publie l'adresse de la forge : $url"
    done <<< "$trouvees"
done

# Une exception qui ne correspond plus à rien est une exception morte : elle
# autoriserait demain une adresse que plus personne n'a décidé d'autoriser.
for t in "${TOLEREES[@]}"; do
    if grep -qF -- "$t" "${PUBLIES[@]}"; then
        ok "exception assumée, toujours en place : $t"
    else
        echec "exception déclarée mais introuvable : $t — à retirer de TOLEREES"
    fi
done

# --- 10. Ressources et commandes de l’interface ----------------------------
for fichier in assets/crepuscule.webp assets/inter.woff2 assets/Inter-LICENSE.txt assets/icons.svg; do
    [ -s "$fichier" ] || echec "ressource manquante : $fichier"
done
for p in "${PAGES[@]}"; do
    for cible in $(grep -oE 'aria-(controls|labelledby)="[^"]+"' "$p" | cut -d'"' -f2); do
        grep -Fq "id=\"$cible\"" "$p" || echec "$p : cible inaccessible $cible"
    done
    for icone in $(grep -oE '/assets/icons.svg#[a-z-]+' "$p" | cut -d'#' -f2 | sort -u); do
        grep -Fq "id=\"$icone\"" assets/icons.svg || echec "$p : icône absente $icone"
    done
done

if [ "$echecs" -gt 0 ]; then
    printf '\n%d contrôle(s) en échec.\n' "$echecs" >&2
    exit 1
fi
printf '\nTout est vert.\n'
