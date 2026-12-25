package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// poserCatalogues dépose les listes brutes que `warm` tire de Homebrew et de pacman, et de
// quoi avoir des paquets installés. Les noms sont ceux de l'issue #211.
func poserCatalogues(t *testing.T) {
	t.Helper()
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	t.Cleanup(i18n.Recharger)
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	t.Setenv("JIGGER_PARTOUT", "1")
	t.Setenv("PATH", "")
	prefixe, local := t.TempDir(), t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", prefixe)
	t.Setenv("JIGGER_PACMAN_LOCAL", local)
	for _, d := range []string{
		filepath.Join(prefixe, "Cellar", "gnupg", "2.5.24"),
		filepath.Join(prefixe, "Cellar", "gpgme", "2.0"),
		filepath.Join(prefixe, "Cellar", "node-sass", "1.0"),
		filepath.Join(local, "gnome-2048-50.1-1"),
		filepath.Join(local, "kate-26.08-1"),
		filepath.Join(local, "kde-cli-tools-6.7-1"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	bruts := map[string][]string{
		"formulae": {"dash-shell", "gnupg", "gpgme", "kubectl-ai", "kubernetes-cli", "node", "node-sass",
			"python-argcomplete", "python@3.15", "wget", "yves/outils/wgetter"},
		"casks": {"cursor-cli", "dash", "gpg-suite", "grok-build-app"},
		"brew-aliases": {"dash\tF>dash-shell", "gpg\tF>gnupg", "kubectl\tF>kubernetes-cli",
			"python\tF>python@3.15", "cursor\tC>grok-build-app"},
		"pacman-sync": {"extra gnome-2048 50.1-1", "extra gnome-calculator 50-1", "extra baobab 50-1",
			"extra code 1.120-1", "extra kate 26.08-1", "extra kde-cli-tools 6.7-1", "extra vscode-css-languageserver 4.10-1"},
	}
	for nom, lignes := range bruts {
		if err := pm.Store(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}
	for nom, lignes := range map[string][]string{
		"pacman-groupes": {"gnome\tbaobab gnome-calculator", "kde-applications\tkate"},
		"pacman-fournis": {"vscode\tcode"},
	} {
		if err := pm.StoreTrie(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}
}

// Un nom que le gestionnaire accepte part tel qu'il a été tapé : ⏎ ne le remplace jamais par
// celui d'un autre paquet (#211). La panne était muette — `brew install python` installait
// python-argcomplete —, et rien d'autre que `left` et `enter` ne la montre.
func TestRenderUnNomValidePartTelQuel(t *testing.T) {
	poserCatalogues(t)

	for _, c := range []struct {
		ligne string
		recu  string // ce que ⏎ lance
		cadre string
	}{
		// Alias et anciens noms de Homebrew.
		{"brew install python", "brew install python", "→ python@3.15"},
		{"brew install gpg", "brew install gpg", "→ gnupg"},
		{"brew install kubectl", "brew install kubectl", "→ kubernetes-cli"},
		{"brew install cursor", "brew install cursor", "→ grok-build-app"},
		// Homebrew y voit l'alias d'une formule, pas le cask du même nom.
		{"brew install dash", "brew install dash", "→ dash-shell"},
		// Le nom court d'une formule d'un tap.
		{"brew install wgetter", "brew install wgetter", "→ yves/outils/wgetter"},
		// Groupes de pacman, et noms qu'un paquet fournit.
		{"pacman -S gnome", "pacman -S gnome", "groupe de 2 paquets"},
		{"yay -S gnome", "yay -S gnome", "groupe de 2 paquets"},
		{"pacman -S vscode", "pacman -S vscode", "→ code"},
		// Rien de tout cela n'est installé, et un autre paquet commence par le même nom.
		{"brew uninstall node", "brew uninstall node", "« node » n'est pas installé"},
		{"brew upgrade node", "brew upgrade node", "« node » n'est pas installé"},
		{"pacman -Rns gnome", "pacman -Rns gnome", "« gnome » n'est pas installé"},
		// Ce qu'ils désignent est installé : ils y sont.
		{"brew uninstall gpg", "brew uninstall gpg", "→ gnupg  ●"},
		{"pacman -Rns kde-applications", "pacman -Rns kde-applications", "groupe d'un paquet"},

		// Les témoins : ⏎ complète toujours un nom commencé et une sous-commande (A-20).
		{"brew install wget", "brew install wget", "wget"},
		{"brew install node-", "brew install node-sass", "node-sass"},
		{"brew uninstall nod", "brew uninstall node-sass", "node-sass"},
		{"brew install gpg-", "brew install --cask gpg-suite", "gpg-suite"},
		{"pacman -S vscod", "pacman -S vscode-css-languageserver", "vscode-css-languageserver"},
		{"brew u", "brew uninstall", "uninstall"},
	} {
		sortie := capturerStdout(t, func() {
			runRender([]string{"--line", c.ligne, "--sel", "-1", "--color", "never"})
		})
		meta, cadre, _ := strings.Cut(sortie, "\n")
		// La règle des deux greffons : ⏎ pose `left` si `enter` le permet, et lance la ligne.
		recu := c.ligne
		if strings.Contains(meta, "\tenter=1\t") {
			_, recu, _ = strings.Cut(meta, "\tleft=")
		}
		if recu != c.recu {
			t.Errorf("%q ⏎ lance %q, attendu %q", c.ligne, recu, c.recu)
		}
		if !strings.Contains(cadre, c.cadre) {
			t.Errorf("%q : « %s » absent du cadre\n%s", c.ligne, c.cadre, cadre)
		}
	}
}

// Un greffon d'avant ne sait pas qu'une liste peut ne rien désigner : il garde son candidat
// marqué, et c'est enter=0 seul qui l'empêche de le lancer.
func TestRenderUnNomEntierPourUnGreffonDAvant(t *testing.T) {
	poserCatalogues(t)
	for _, c := range []struct{ partout, sel, focus, meta string }{
		{"1", "-1", "false", "count=1\tsel=-1\texec=1\tenter=0\tleft=brew uninstall node"},
		{"", "0", "false", "count=1\tsel=0\texec=1\tenter=0\tleft=brew uninstall node-sass"},
		// ↓ puis ⏎ reste un choix, chez l'un comme chez l'autre.
		{"1", "0", "true", "count=1\tsel=0\texec=1\tenter=1\tleft=brew uninstall node-sass"},
		{"", "0", "true", "count=1\tsel=0\texec=1\tenter=1\tleft=brew uninstall node-sass"},
	} {
		t.Setenv("JIGGER_PARTOUT", c.partout)
		sortie := capturerStdout(t, func() {
			runRender([]string{"--line", "brew uninstall node", "--sel", c.sel, "--focus=" + c.focus, "--color", "never"})
		})
		if meta, _, _ := strings.Cut(sortie, "\n"); meta != c.meta {
			t.Errorf("JIGGER_PARTOUT=%q sel=%s focus=%s\n  obtenu  %q\n  attendu %q", c.partout, c.sel, c.focus, meta, c.meta)
		}
	}
}

// Sans mot, la liste ne redit pas ses paquets sous un autre nom ; le sélecteur, lui, reçoit
// tout, puisqu'on y tape après coup.
func TestLesRenvoisAttendentUnMot(t *testing.T) {
	poserCatalogues(t)
	noms := func(res complete.Result) (tous, renvois int) {
		for _, it := range res.Items {
			if !it.Renvoi.Aucun() {
				renvois++
			}
		}
		return len(res.Items), renvois
	}
	for ligne, attendu := range map[string][2]int{"brew install ": {14, 6}, "brew uninstall ": {3, 1}, "pacman -S ": {7, 2}, "pacman -Rns ": {3, 1}} {
		if n, r := noms(complete.Complete(ligne)); n != attendu[0] || r != 0 {
			t.Errorf("%q propose %d noms dont %d renvois, attendu %d et 0", ligne, n, r, attendu[0])
		}
		if n, r := noms(complete.SansRestriction(ligne)); n != attendu[0]+attendu[1] || r != attendu[1] {
			t.Errorf("%q, tout : %d noms dont %d renvois, attendu %d et %d", ligne, n, r, attendu[0]+attendu[1], attendu[1])
		}
	}
}

// Un jigger d'avant, installé à côté, réécrit son catalogue trié sans les alias. Le nôtre doit
// l'ignorer : lu comme à jour, il ramènerait le défaut pour un jour entier, sans un mot.
func TestUnJiggerDAvantNEffacePasLesRenvois(t *testing.T) {
	poserCatalogues(t)
	for nom, lignes := range map[string][]string{
		"brew-index":   {"python-argcomplete\tF", "python@3.15\tF"},
		"pacman-index": {"baobab\tR", "gnome-2048\tR", "gnome-calculator\tR"},
	} {
		if err := pm.StoreTrie(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}
	for _, ligne := range []string{"brew install python", "pacman -S gnome"} {
		sortie := capturerStdout(t, func() { runRender([]string{"--line", ligne, "--color", "never"}) })
		if meta, _, _ := strings.Cut(sortie, "\n"); !strings.HasSuffix(meta, "\tleft="+ligne) {
			t.Errorf("%q : %q", ligne, meta)
		}
	}
}
