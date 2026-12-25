#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

# Les machines visées décrivent un réseau privé : elles changent d'une
# installation à l'autre et n'ont rien à faire dans un dépôt public. Elles
# arrivent par l'environnement, ou par un deploy.env non versionné posé à côté
# de ce script. Modèle : deploy.env.example
if [ -f "$SCRIPT_DIR/deploy.env" ]; then
  # shellcheck source=/dev/null
  . "$SCRIPT_DIR/deploy.env"
fi
: "${WEB_HOST:?non défini : cible SSH du conteneur nginx, ex. root@web.interne. Copier deploy.env.example en deploy.env, ou exporter la variable.}"
: "${PROXY_HOST:?non défini : cible SSH du proxy Caddy, ex. root@proxy.interne. Copier deploy.env.example en deploy.env, ou exporter la variable.}"

# Ce que le proxy doit joindre pour atteindre le site. Déduit de WEB_HOST pour
# qu'une seule valeur reste à renseigner ; WEB_ORIGIN la remplace au besoin
# (adresse interne différente de la cible SSH, port autre que 80).
WEB_ORIGIN="${WEB_ORIGIN:-${WEB_HOST#*@}:80}"

DOMAIN="jigger.yg-devworks.com"
RELEASE="$(date -u +%Y%m%d%H%M%S)"
WORK_DIR="$(mktemp -d)"
# Les sockets Unix sont limités à 104 octets sur macOS, et TMPDIR y vit sous un
# long /var/folders : on garde les sockets de multiplexage SSH sous /tmp.
CONTROL_DIR="$(mktemp -d /tmp/jigger-ssh.XXXXXX)"
ARCHIVE="$WORK_DIR/jigger-site.tar.gz"

chmod 700 "$CONTROL_DIR"
trap 'rm -rf "$WORK_DIR" "$CONTROL_DIR"' EXIT

SSH_OPTIONS=(
  -o StrictHostKeyChecking=accept-new
  -o ControlMaster=auto
  -o ControlPersist=60
  -o "ControlPath=$CONTROL_DIR/%C"
)

echo "Contrôles avant publication…"
"$SCRIPT_DIR/verifier.sh"

# --- Empreintes de contenu -------------------------------------------------
# `styles.css` et `app.js` gardent leur nom d'un déploiement à l'autre. Un
# navigateur qui les a déjà vus peut donc servir l'ANCIEN fichier sous le
# nouveau nom, sans rien demander au serveur et sans que personne s'en aperçoive
# — c'est ce qui a rendu les schémas SVG en noir après la refonte du site, chez
# un visiteur dont le cache datait d'avant. Le vhost revalide désormais, mais
# une consigne ne rattrape jamais une entrée de cache déjà posée : seule l'URL
# le peut. On publie donc les pages avec une empreinte du contenu dans l'URL,
# `/styles.css?v=1a2b3c4d`. Le fichier change, l'empreinte change, l'URL change,
# et le cache ne peut plus se tromper de version.
#
# L'empreinte est posée sur la COPIE publiée, jamais dans le dépôt : les pages
# y restent lisibles telles quelles et le site s'ouvre en local sans rien
# construire, ce qui est tout l'intérêt d'un site sans build.
SITE_DIR="$WORK_DIR/site"
mkdir -p "$SITE_DIR"

# shasum sur macOS, sha256sum sur Linux : le script tourne des deux côtés.
empreinte() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -c1-8
  else
    shasum -a 256 "$1" | cut -c1-8
  fi
}

V_CSS="$(empreinte "$SCRIPT_DIR/styles.css")"
V_JS="$(empreinte "$SCRIPT_DIR/app.js")"
echo "Empreintes : styles.css?v=$V_CSS · app.js?v=$V_JS"

# Pas de `sed -i` : il demande un argument sur BSD et pas sur GNU. On écrit la
# copie, le fichier du dépôt n'est jamais touché.
for page in index.html parcours.html utiliser.html ssh.html 404.html; do
  sed -e "s|href=\"/styles\.css\"|href=\"/styles.css?v=$V_CSS\"|" \
      -e "s|src=\"/app\.js\"|src=\"/app.js?v=$V_JS\"|" \
      "$SCRIPT_DIR/$page" > "$SITE_DIR/$page"
  # Une page qui ne cite plus la feuille attendue sortirait sans style, et
  # personne ne le verrait avant la mise en ligne.
  grep -q "styles.css?v=$V_CSS" "$SITE_DIR/$page" \
    || { echo "empreinte non posée dans $page — le lien a-t-il changé de forme ?" >&2; exit 1; }
done

cp "$SCRIPT_DIR/styles.css" "$SCRIPT_DIR/app.js" \
   "$SCRIPT_DIR/jigger-icon.svg" "$SCRIPT_DIR/og.png" \
   "$SCRIPT_DIR/robots.txt" "$SCRIPT_DIR/sitemap.xml" "$SITE_DIR/"
cp -R "$SCRIPT_DIR/media" "$SITE_DIR/media"
cp -R "$SCRIPT_DIR/assets" "$SITE_DIR/assets"

# .well-known : le répertoire prouve à Bluesky que le domaine nous appartient, en
# servant le DID du compte en texte brut. Recopié à part parce que les `cp` ci-dessus
# nomment leurs fichiers un par un — un glob les aurait manqués de toute façon, les
# noms commençant par un point échappant à l'expansion par défaut.
mkdir -p "$SITE_DIR/.well-known"
cp -R "$SCRIPT_DIR/.well-known/." "$SITE_DIR/.well-known/"

# og.html est le gabarit qui a produit og.png : il n'a rien à faire en ligne.
tar -czf "$ARCHIVE" -C "$SITE_DIR" \
  index.html parcours.html utiliser.html ssh.html 404.html \
  robots.txt sitemap.xml styles.css app.js jigger-icon.svg og.png media assets .well-known

# --- La route HTTPS, sur le proxy -------------------------------------------
# Elle passe AVANT les fichiers du site, à dessein : si le proxy refuse, la mise en ligne
# s'arrête sans avoir rien modifié, ni chez lui ni sur le serveur web.
#
# Le Caddyfile est partagé avec d'autres sites, et le proxy a ses règles
# (/etc/caddy/POLITIQUE-SAUVEGARDES.md) :
#   — la sauvegarde passe par caddy-backup ; une copie laissée dans /etc/caddy lui fait
#     refuser les mises en ligne de tous les autres sites (#231) ;
#   — aucun extrait de configuration dans le répertoire temporaire commun : le travail se
#     fait dans un dossier 0700 de /dev/shm, effacé au shred ;
#   — la nouvelle configuration est validée sur sa copie de travail, jamais en place.
echo "Route HTTPS sur ${PROXY_HOST}…"
# Le gabarit ne porte pas l'adresse du serveur web ; elle est posée ici, à
# partir de la configuration locale. Ses commentaires sont retirés : le fragment
# rendu est concaténé au Caddyfile du proxy, qui n'a pas à les recevoir.
sed -e '/^#/d' -e "s|@@WEB_ORIGIN@@|${WEB_ORIGIN}|" \
  "$SCRIPT_DIR/deploy/caddy-jigger.conf.tmpl" > "$WORK_DIR/caddy-jigger.conf"
if grep -q '@@' "$WORK_DIR/caddy-jigger.conf"; then
  echo "gabarit Caddy incomplet : un marqueur @@…@@ subsiste" >&2
  exit 1
fi
scp "${SSH_OPTIONS[@]}" \
  "$WORK_DIR/caddy-jigger.conf" \
  "${PROXY_HOST}:/root/caddy-jigger.conf"

ssh "${SSH_OPTIONS[@]}" "${PROXY_HOST}" bash -s -- "${DOMAIN}" <<'REMOTE_PROXY'
set -euo pipefail
domain="$1"
caddyfile=/etc/caddy/Caddyfile
fragment=/root/caddy-jigger.conf
travail="$(mktemp -d /dev/shm/jigger.XXXXXX)"
nettoyer() {
    find "$travail" -type f -exec shred -u {} + 2>/dev/null || true
    rm -rf "$travail" "$fragment"
}
trap nettoyer EXIT

# caddy-backup refuse (code 1) tant qu'une copie traîne dans /etc/caddy : on s'arrête
# alors plutôt que de passer outre.
if ! sortie="$(caddy-backup jigger 2>&1)"; then
    printf '%s\n' "$sortie" >&2
    echo "caddy-backup refuse : rien n'est modifié." >&2
    exit 1
fi
sauvegarde="$(printf '%s\n' "$sortie" | sed -n 's/^copie: //p')"
if [ ! -s "$sauvegarde" ]; then
    printf '%s\n' "$sortie" >&2
    echo "caddy-backup n'a pas dit où est sa copie : rien n'est modifié." >&2
    exit 1
fi

neuf="$travail/Caddyfile"
cat "$caddyfile" > "$neuf"
if ! grep -Fq "$domain {" "$neuf"; then
    printf '\n' >> "$neuf"
    cat "$fragment" >> "$neuf"
fi

if ! caddy validate --config "$neuf" --adapter caddyfile > "$travail/validation.txt" 2>&1; then
    cat "$travail/validation.txt" >&2
    echo "Configuration Caddy invalide : rien n'est modifié." >&2
    exit 1
fi

if cmp -s "$neuf" "$caddyfile"; then
    echo "La route de $domain est déjà en place."
    exit 0
fi

# Réécrit en place : le Caddyfile garde son propriétaire et son mode (0640 root:caddy),
# qu'un `mv` remplacerait par ceux de la copie de travail.
cat "$neuf" > "$caddyfile"
if ! systemctl reload caddy; then
    cat "$sauvegarde" > "$caddyfile"
    systemctl reload caddy || true
    echo "Échec du rechargement de Caddy : Caddyfile restauré depuis $sauvegarde" >&2
    exit 1
fi
REMOTE_PROXY

echo "Publication des fichiers sur ${WEB_HOST}…"
scp "${SSH_OPTIONS[@]}" \
  "$ARCHIVE" \
  "$SCRIPT_DIR/deploy/nginx-jigger.conf" \
  "$SCRIPT_DIR/deploy/stats/jigger-stats.sh" \
  "$SCRIPT_DIR/deploy/stats/jigger-stats.service" \
  "$SCRIPT_DIR/deploy/stats/jigger-stats.timer" \
  "$SCRIPT_DIR/deploy/etat/jigger-etat.py" \
  "$SCRIPT_DIR/deploy/etat/jigger-etat.service" \
  "$SCRIPT_DIR/deploy/etat/jigger-etat.timer" \
  "${WEB_HOST}:/tmp/"

ssh "${SSH_OPTIONS[@]}" "${WEB_HOST}" bash -s -- "$RELEASE" <<'REMOTE_WEB'
set -euo pipefail
release="$1"
release_dir="/var/www/jigger/releases/$release"

install -d -m 0755 "$release_dir"
tar -xzf /tmp/jigger-site.tar.gz -C "$release_dir"
chown -R root:root "$release_dir"
find "$release_dir" -type d -exec chmod 0755 {} +
find "$release_dir" -type f -exec chmod 0644 {} +

install -d -m 0755 /var/www/jigger
ln -sfn "$release_dir" /var/www/jigger/current

nginx_config=/etc/nginx/sites-available/jigger
nginx_backup="${nginx_config}.before-deploy"
had_nginx_config=false
if [ -e "$nginx_config" ]; then
    cp -a "$nginx_config" "$nginx_backup"
    had_nginx_config=true
fi

install -m 0644 /tmp/nginx-jigger.conf "$nginx_config"
ln -sfn "$nginx_config" /etc/nginx/sites-enabled/jigger

if ! nginx -t; then
    if [ "$had_nginx_config" = true ]; then
        cp -a "$nginx_backup" "$nginx_config"
    else
        unlink /etc/nginx/sites-enabled/jigger 2>/dev/null || true
        rm -f "$nginx_config"
    fi
    echo "Configuration Nginx invalide : restauration effectuée" >&2
    exit 1
fi

systemctl reload nginx

# ── Statistiques de visite ────────────────────────────────────────────────────────
#
# Posé APRÈS la validation de nginx, à dessein : si la configuration était mauvaise, on
# a déjà restauré et quitté, et rien de tout ceci n'a bougé.
install -m 0755 /tmp/jigger-stats.sh      /opt/jigger-stats.sh
install -m 0644 /tmp/jigger-stats.service /etc/systemd/system/
install -m 0644 /tmp/jigger-stats.timer   /etc/systemd/system/
install -d -m 0755 /var/www/jigger-stats
systemctl daemon-reload
systemctl enable --now jigger-stats.timer >/dev/null

# Une première génération tout de suite : sans elle, /stats/ rendrait 403 pendant cinq
# minutes, ce qu'on lit comme un droit refusé et non comme un rapport pas encore écrit.
systemctl start jigger-stats.service || echo "Première génération des statistiques en échec — voir journalctl -u jigger-stats" >&2

# ── État de la chaîne de distribution ─────────────────────────────────────────────
install -m 0755 /tmp/jigger-etat.py      /opt/jigger-etat.py
install -m 0644 /tmp/jigger-etat.service /etc/systemd/system/
install -m 0644 /tmp/jigger-etat.timer   /etc/systemd/system/
install -d -m 0755 /var/www/jigger-etat
systemctl daemon-reload
systemctl enable --now jigger-etat.timer >/dev/null
systemctl start jigger-etat.service || echo "Première génération de l'état en échec — voir journalctl -u jigger-etat" >&2

# Le fichier de mots de passe ne peut pas être versionné, et son absence ne se voit qu'à
# l'usage : nginx valide sa configuration sans vérifier que le fichier existe. La page
# demande alors une authentification (401) puis refuse tout identifiant (403), ce qui
# ressemble à un mot de passe faux plutôt qu'à un fichier manquant. On le dit ici.
if [ ! -f /etc/nginx/jigger-stats.htpasswd ]; then
    cat >&2 <<'AVIS'

  ATTENTION — /etc/nginx/jigger-stats.htpasswd est absent.
  /stats/ demandera un mot de passe puis refusera (403) tant qu'il n'existe pas.
  Le créer une fois, sur l'hôte web :

    printf 'yves:%s\n' "$(openssl passwd -apr1 'MOT_DE_PASSE')" > /etc/nginx/jigger-stats.htpasswd
    chmod 0640 /etc/nginx/jigger-stats.htpasswd
    chown root:www-data /etc/nginx/jigger-stats.htpasswd

AVIS
fi

rm -f /tmp/jigger-site.tar.gz /tmp/nginx-jigger.conf \
      /tmp/jigger-stats.sh /tmp/jigger-stats.service /tmp/jigger-stats.timer \
      /tmp/jigger-etat.py /tmp/jigger-etat.service /tmp/jigger-etat.timer
REMOTE_WEB

echo "Vérification de https://${DOMAIN}/…"
curl --fail --silent --show-error --location \
  --retry 12 --retry-delay 5 --retry-all-errors \
  --output /dev/null \
  "https://${DOMAIN}/"

echo "jigger est publié sur https://${DOMAIN}/"
