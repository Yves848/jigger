package pacman

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

func TestLireGroupes(t *testing.T) {
	assertLignes(t, lireGroupes([]byte("gnome baobab\ngnome gdm\nxorg xorg-server\ngnome baobab\n")),
		[]string{"gnome\tbaobab gdm", "xorg\txorg-server"})
}

func TestLireFournis(t *testing.T) {
	fiches := `Repository      : core
Name            : bash
Provides        : sh=5.3.9
Depends On      : readline  glibc

Repository      : extra
Name            : code
Provides        : vscode
Description     : Provides        : piege

Repository      : extra
Name            : openssh
Provides        : None

Repository      : core
Name            : acl
Provides        : xfsacl  libacl.so=1-64

Repository      : extra
Name            : dash
Provides        : sh  bash

`
	assertLignes(t, lireFournis([]byte(fiches), []string{"core bash 5.3.9-1", "extra code 1.120-1"}),
		[]string{"sh\tbash dash", "vscode\tcode", "xfsacl\tacl"})
}

func poserRenvois(t *testing.T, installes ...string) {
	t.Helper()
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	local := t.TempDir()
	t.Setenv("JIGGER_PACMAN_LOCAL", local)
	mkPaquet(t, local, installes...)
	groupes := []string{"gnome\tbaobab gdm", "xorg\txorg-server"}
	for fichier, lignes := range map[string][]string{
		ficGroupes: groupes,
		ficFournis: {"sh\tbash", "vscode\tcode"},
		fichierCatalogue("pacman"): Fusionner([]string{"core bash 5.3-1", "extra baobab 50-1", "extra gdm 50-1", "extra code 1.120-1",
			"extra shadow 4-1", "extra vscode-css-languageserver 4-1", "extra xorg-server 21-1"}, nil, groupes),
	} {
		if err := pm.StoreTrie(fichier, lignes); err != nil {
			t.Fatal(err)
		}
	}
}

// Un nom fourni ne se propose que tapé en entier : il y en a six mille.
func TestUnNomFourniNeSeProposeQuEntier(t *testing.T) {
	poserRenvois(t, "bash-5.3-1")
	assertLignes(t, Chercher("pacman", pm.Recherche{Debut: "vscod", Mot: "vscod"}).Names, []string{"vscode-css-languageserver"})

	cat := Chercher("pacman", pm.Recherche{Debut: "vscode", Mot: "vscode"})
	assertLignes(t, cat.Names, []string{"vscode", "vscode-css-languageserver"})
	if cat.Renvois["vscode"].Vers != "code" || cat.Installed["vscode"] {
		t.Errorf("vscode : %+v, installé=%v", cat.Renvois["vscode"], cat.Installed["vscode"])
	}
	// La façade, elle, cherche un nom entier dans tout le catalogue.
	if _, connu := Charger("pacman").Badges["vscode"]; !connu {
		t.Error("Charger ne connaît pas vscode : jg install vscode le refuserait")
	}
}

// Un groupe est installé dès qu'un de ses membres l'est ; un nom fourni, quand l'est un de
// ceux qui le fournissent.
func TestLesRenvoisInstalles(t *testing.T) {
	poserRenvois(t, "bash-5.3-1", "gdm-50-1")
	for mot, attendu := range map[string]bool{"gnome": true, "xorg": false, "sh": true, "vscode": false} {
		cat := Chercher("pacman", pm.Recherche{Debut: mot, Mot: mot, Installes: true})
		if cat.Installed[mot] != attendu {
			t.Errorf("%s installé : %v", mot, cat.Installed[mot])
		}
		for nom, oui := range cat.Installed {
			if !oui {
				t.Errorf("%s est dans la liste des installés sans l'être", nom)
			}
		}
		if !cat.Connait(mot) {
			t.Errorf("%s n'est pas reconnu : ⏎ le remplacerait", mot)
		}
	}
	if cat := Chercher("pacman", pm.Recherche{Debut: "gno", Mot: "gno", Installes: true}); cat.Connait("gno") {
		t.Error("« gno » passe pour un nom entier")
	}
}

func TestUnGroupeSeDecritParSesMembres(t *testing.T) {
	poserRenvois(t)
	it := pm.Item{Name: "gnome", Badge: pm.BadgeRepo, Renvoi: pm.Renvoi{Groupe: 2}}
	if d := pm.Description(New("pacman"), it); d != "baobab gdm" {
		t.Errorf("description : %q", d)
	}
}

// Les champs de `pacman -Si` sont traduits. Lus en français, ils ne donneraient aucun nom, et
// rien ne le dirait.
func TestWarmLitPacmanEnAnglais(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	t.Setenv("LC_ALL", "fr_BE.UTF-8")
	bin := filepath.Join(t.TempDir(), "pacman")
	script := `#!/bin/sh
case "$1 $LC_ALL" in
  "-Sgg "*) echo "gnome gdm" ;;
  "-Si C") printf 'Name            : code\nProvides        : vscode\n' ;;
  "-Si "*) printf 'Nom                      : code\nFournit                  : vscode\n' ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+":"+os.Getenv("PATH"))
	if Path("pacman") != bin {
		t.Skip("un vrai pacman est installé ici : ", Path("pacman"))
	}
	renvoisUneFois = sync.Once{}
	warmRenvois([]string{"extra code 1.120-1"})
	assertLignes(t, lireFiches(ficGroupes), []string{"gnome\tgdm"})
	assertLignes(t, lireFiches(ficFournis), []string{"vscode\tcode"})
}
