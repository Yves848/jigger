// Package site éprouve website/deploy-proxmox.sh sans toucher à aucune machine : le script
// tourne en entier, `ssh` et `scp` sont remplacés par des doubles qui jouent sa partie
// distante dans un dossier. Le Caddyfile du proxy est partagé avec d'autres sites : ce qui
// est gardé ici, c'est qu'une mise en ligne de jigger ne puisse ni l'abîmer ni bloquer les
// leurs (#231).
package site

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	voisin = "voisin.exemple.org {\n    respond \"voisin\"\n}\n"
	jigger = "jigger.yg-devworks.com {"
)

// Les doubles. `ssh` ne joue que ce qui vise le proxy ; ce qui part vers le serveur web est
// seulement noté.
var doubles = map[string]string{
	"ssh": `script="$(cat)"
while [ "$1" != bash ]; do cible="$1"; shift; done
echo "ssh $cible" >>"$BANC/journal"
[ "$cible" = root@proxy ] || exit 0
printf '%s\n' "$script" >>"$BANC/proxy.sh"
printf '%s\n' "$script" | sed -E "s#/(etc/caddy|root|dev/shm|tmp)(/|\$)#$BANC/proxy/\1\2#g" >"$BANC/joue.sh"
"$@" <"$BANC/joue.sh"`,
	"scp": `for dest; do :; done
echo "scp $dest" >>"$BANC/journal"
case "$dest" in root@proxy:*) ;; *) exit 0 ;; esac
while [ $# -gt 1 ]; do case "$1" in -o) shift ;; *) cp "$1" "$BANC/proxy${dest#*:}" ;; esac; shift; done`,
	"curl": `exit 0`,
	// Comme l'outil du proxy : il copie d'abord, puis refuse si une copie est égarée.
	"caddy-backup": `echo "caddy-backup $*" >>"$BANC/journal"
dest="$BANC/proxy/var/backups/caddy/Caddyfile.20261225-000000.$1"
cp "$BANC/proxy/etc/caddy/Caddyfile" "$dest"
echo "copie: $dest"
for f in "$BANC"/proxy/etc/caddy/Caddyfile.*; do
  [ -e "$f" ] && { echo "ALERTE: copies hors coffre"; exit 1; }
done
exit 0`,
	"caddy": `while [ "$1" != --config ]; do shift; done
echo "caddy validate $2" >>"$BANC/journal"
cp "$2" "$BANC/valide"
[ -z "${CADDY_REFUSE:-}" ]`,
	"systemctl": `echo "systemctl $*" >>"$BANC/journal"
[ -z "${RELOAD_REFUSE:-}" ]`,
}

type banc struct {
	t   *testing.T
	dir string
}

func monter(t *testing.T, caddyfile string) banc {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("le script de mise en ligne est un script bash")
	}
	b := banc{t, t.TempDir()}
	for _, d := range []string{"bin", "proxy/etc/caddy", "proxy/root", "proxy/dev/shm", "proxy/tmp", "proxy/var/backups/caddy"} {
		b.verifie(os.MkdirAll(filepath.Join(b.dir, d), 0o755))
	}
	for nom, corps := range doubles {
		b.verifie(os.WriteFile(filepath.Join(b.dir, "bin", nom), []byte("#!/usr/bin/env bash\nset -eu\n"+corps+"\n"), 0o755))
	}
	// Une copie du site : le deploy.env du poste n'y entre pas, et verifier.sh, qui a sa
	// propre raison d'échouer, y est neutralisé.
	b.verifie(os.CopyFS(filepath.Join(b.dir, "website"), os.DirFS("../../website")))
	b.verifie(os.RemoveAll(filepath.Join(b.dir, "website/deploy.env")))
	b.verifie(os.WriteFile(filepath.Join(b.dir, "website/verifier.sh"), []byte("#!/bin/sh\n"), 0o755))
	b.verifie(os.WriteFile(b.chemin("etc/caddy/Caddyfile"), []byte(caddyfile), 0o640))
	return b
}

func (b banc) verifie(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b banc) chemin(rel string) string { return filepath.Join(b.dir, "proxy", rel) }

func (b banc) lire(chemin string) string {
	b.t.Helper()
	o, err := os.ReadFile(chemin)
	b.verifie(err)
	return string(o)
}

func (b banc) journal() string { return b.lire(filepath.Join(b.dir, "journal")) }

func (b banc) publier(env ...string) (string, error) {
	cmd := exec.Command("bash", filepath.Join(b.dir, "website/deploy-proxmox.sh"))
	cmd.Env = append(os.Environ(), "BANC="+b.dir, "WEB_HOST=root@web", "PROXY_HOST=root@proxy", "WEB_ORIGIN=",
		"PATH="+filepath.Join(b.dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Env = append(cmd.Env, env...)
	sortie, err := cmd.CombinedOutput()
	return string(sortie), err
}

// proxyPropre : après une mise en ligne, réussie ou non, il ne reste sur le proxy que son
// Caddyfile et la copie du coffre.
func (b banc) proxyPropre() {
	b.t.Helper()
	for dossier, attendu := range map[string]int{"etc/caddy": 1, "root": 0, "dev/shm": 0, "tmp": 0} {
		entrees, err := os.ReadDir(b.chemin(dossier))
		b.verifie(err)
		if len(entrees) != attendu {
			b.t.Errorf("/%s du proxy porte %v, attendu %d entrée(s)", dossier, entrees, attendu)
		}
	}
}

func TestMiseEnLigneAjouteLaRoute(t *testing.T) {
	b := monter(t, voisin)
	if sortie, err := b.publier(); err != nil {
		t.Fatalf("la mise en ligne échoue : %v\n%s", err, sortie)
	}
	caddyfile := b.lire(b.chemin("etc/caddy/Caddyfile"))
	if !strings.HasPrefix(caddyfile, voisin) || !strings.Contains(caddyfile, jigger) || !strings.Contains(caddyfile, "reverse_proxy web:80") {
		t.Errorf("Caddyfile inattendu :\n%s", caddyfile)
	}
	if valide := b.lire(filepath.Join(b.dir, "valide")); valide != caddyfile {
		t.Errorf("ce qui est en service n'est pas ce qui a été validé :\n%s", valide)
	}
	journal := b.journal()
	if !strings.Contains(journal, "caddy-backup jigger\n") {
		t.Errorf("le Caddyfile n'est pas sauvegardé par « caddy-backup jigger » :\n%s", journal)
	}
	if strings.Contains(journal, "caddy validate "+b.chemin("etc/caddy/Caddyfile")+"\n") {
		t.Error("la validation porte sur le Caddyfile en service, pas sur une copie de travail")
	}
	if !strings.Contains(journal, "systemctl reload caddy\n") {
		t.Error("Caddy n'est pas rechargé")
	}
	if info, err := os.Stat(b.chemin("etc/caddy/Caddyfile")); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("le Caddyfile a perdu son mode 0640 : %v", info.Mode())
	}
	b.proxyPropre()
}

func TestRienNePasseParTmpSurLeProxy(t *testing.T) {
	b := monter(t, voisin)
	b.publier()
	// Le banc vit lui-même sous /tmp : son chemin ne compte pas.
	vu := strings.ReplaceAll(b.journal()+b.lire(filepath.Join(b.dir, "proxy.sh")), b.dir, "")
	for _, l := range strings.Split(vu, "\n") {
		if strings.Contains(l, "/tmp") && !strings.HasPrefix(l, "scp root@web:") {
			t.Errorf("le proxy reçoit ou lit quelque chose dans /tmp : %s", l)
		}
	}
}

func TestUnRefusDeCaddyBackupArreteTout(t *testing.T) {
	b := monter(t, voisin)
	b.verifie(os.WriteFile(b.chemin("etc/caddy/Caddyfile.avant-autre"), []byte("x"), 0o640))
	sortie, err := b.publier()
	if err == nil {
		t.Errorf("la mise en ligne passe outre le refus de caddy-backup :\n%s", sortie)
	}
	if got := b.lire(b.chemin("etc/caddy/Caddyfile")); got != voisin {
		t.Errorf("le Caddyfile en service a changé :\n%s", got)
	}
	if j := b.journal(); strings.Contains(j, "systemctl") || strings.Contains(j, "root@web") {
		t.Errorf("quelque chose a été modifié malgré le refus :\n%s", j)
	}
	if !strings.Contains(sortie, "ALERTE: copies hors coffre") {
		t.Errorf("le message de caddy-backup n'est pas rendu :\n%s", sortie)
	}
}

func TestUneConfigurationRefuseeNeRemplaceRien(t *testing.T) {
	b := monter(t, voisin)
	if sortie, err := b.publier("CADDY_REFUSE=1"); err == nil {
		t.Errorf("la mise en ligne passe outre la validation :\n%s", sortie)
	}
	if got := b.lire(b.chemin("etc/caddy/Caddyfile")); got != voisin {
		t.Errorf("le Caddyfile en service a changé :\n%s", got)
	}
	if j := b.journal(); strings.Contains(j, "systemctl") || strings.Contains(j, "root@web") {
		t.Errorf("quelque chose a été modifié malgré la validation refusée :\n%s", j)
	}
	b.proxyPropre()
}

func TestUnRechargementEnEchecRestaureLeCaddyfile(t *testing.T) {
	b := monter(t, voisin)
	if sortie, err := b.publier("RELOAD_REFUSE=1"); err == nil {
		t.Errorf("la mise en ligne passe outre le rechargement en échec :\n%s", sortie)
	}
	if got := b.lire(b.chemin("etc/caddy/Caddyfile")); got != voisin {
		t.Errorf("le Caddyfile n'est pas restauré :\n%s", got)
	}
	b.proxyPropre()
}

func TestUneRouteDejaPoseeNEstPasReecrite(t *testing.T) {
	enPlace := voisin + "\n" + jigger + "\n    reverse_proxy web:80\n}\n"
	b := monter(t, enPlace)
	if sortie, err := b.publier(); err != nil {
		t.Fatalf("la mise en ligne échoue : %v\n%s", err, sortie)
	}
	if got := b.lire(b.chemin("etc/caddy/Caddyfile")); got != enPlace {
		t.Errorf("le Caddyfile en service a changé :\n%s", got)
	}
	j := b.journal()
	if strings.Contains(j, "systemctl") {
		t.Error("Caddy est rechargé alors que rien n'a changé")
	}
	if !strings.Contains(j, "caddy-backup jigger\n") || !strings.Contains(j, "ssh root@web") {
		t.Errorf("sauvegarde ou publication absente :\n%s", j)
	}
	b.proxyPropre()
}
