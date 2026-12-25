package complete

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pacman"
	"gitlab.yg-devworks.com/yves/jigger/internal/plugin"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/scoop"
	"gitlab.yg-devworks.com/yves/jigger/internal/ssh"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// catalogues donne à chaque gestionnaire un petit catalogue sur disque, et des installés dont
// l'un n'y figure pas. Les alias et les groupes n'y comptent pas : au mot vide, la liste les
// tait (ADR-0014). scoop reste en dessous du seuil des tests, les autres au-dessus.
func catalogues(t *testing.T) (dispo []pm.Manager) {
	t.Helper()
	compterWarm(t)
	base := t.TempDir()
	dossiers := func(chemins ...string) {
		for _, c := range chemins {
			if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(c)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	ranger := func(ecrire func(string, []string) error, nom string, lignes ...string) {
		if err := ecrire(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}
	serie := func(prefixe, suite string, n int) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf("%s%02d%s", prefixe, i, suite))
		}
		return out
	}

	t.Setenv("HOMEBREW_PREFIX", filepath.Join(base, "brew"))
	dossiers("brew/Cellar/f00/1.0", "brew/Cellar/maison/1.0", "brew/Caskroom/maison/1.0", "brew/Cellar/residu",
		"brew/Caskroom/dash/1.0") // un cask installé dont le nom est aussi l'alias d'une formule
	ranger(pm.StoreTrie, "brew-noms-index",
		append(append(serie("f", "\tF", 20), serie("c", "\tC", 5)...), "alias\tF>f00", "dash\tF>f01")...)

	t.Setenv("JIGGER_PACMAN_LOCAL", filepath.Join(base, "alpm"))
	dossiers("alpm/p00-1.0-1", "alpm/hors-depot-1.0-1")
	ranger(pm.StoreTrie, "pacman-noms-index", append(serie("p", "\tR", 15), "groupe\tR>*3")...)
	ranger(pm.StoreTrie, "yay-noms-index", append(append(serie("p", "\tR", 15), serie("a", "\tA", 15)...), "groupe\tR>*3")...)

	ranger(pm.StoreTrie, "winget-index", serie("W.", "\tW", 12)...)
	ranger(pm.Store, "winget-installed", "W.00\t1.0", "ARP\\Truc\t2.0")

	t.Setenv("SCOOP", filepath.Join(base, "scoop"))
	t.Setenv("SCOOP_GLOBAL", filepath.Join(base, "aucun"))
	dossiers("scoop/buckets/main/bucket", "scoop/apps/7zip/26.00")
	for _, nom := range []string{"7zip", "fd"} {
		if err := os.WriteFile(filepath.Join(base, "scoop/buckets/main/bucket", nom+".json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ranger(pm.StoreTrie, "plugin-plug-index", serie("g", "\tG", 11)...)
	ranger(pm.Store, "plugin-plug-installed", "g00\tG\t1.0\torigine", "ailleurs\tG\t1.0\torigine")
	plug := plugin.NewPluginManager(plugin.Config{Name: "plug", Cmd: "sh",
		Verbs: map[string]plugin.Verb{"install": {Native: []string{"install"}, Pool: "catalogue"}}}, "")
	return []pm.Manager{brew.New(), pacman.New("pacman"), pacman.New("yay"), winget.New(), scoop.New(), plug}
}

// Au mot vide, le popup annonce un nombre de paquets : il doit être celui de la liste qu'on
// n'a pas construite, chez chaque gestionnaire et pour tous ensemble (#225).
func TestLeNombreEstCeluiDeLaListe(t *testing.T) {
	dispo := catalogues(t)
	verifier := func(ligne string, attendu int, completer func(o mode) Result) {
		t.Helper()
		liste := completer(mode{})
		if len(liste.Items) != attendu || liste.EnNombre != 0 {
			t.Errorf("%q sans seuil : %d candidat(s) et nombre %d, attendu %d et 0", ligne, len(liste.Items), liste.EnNombre, attendu)
		}
		for _, regex := range []bool{false, true} {
			if res := completer(mode{seuil: attendu - 1, regex: regex}); res.EnNombre != attendu || len(res.Items) != 0 {
				t.Errorf("%q au-delà du seuil (regex=%v) : nombre %d et %d candidat(s), attendu %d et 0", ligne, regex, res.EnNombre, len(res.Items), attendu)
			}
			if res := completer(mode{seuil: attendu, regex: regex}); res.EnNombre != 0 || len(res.Items) != attendu {
				t.Errorf("%q au seuil (regex=%v) : nombre %d et %d candidat(s), attendu 0 et %d", ligne, regex, res.EnNombre, len(res.Items), attendu)
			}
		}
	}

	for i, c := range []struct {
		ligne string
		n     int
	}{
		{"brew install ", 27}, {"pacman -S ", 16}, {"yay -S ", 31}, {"winget install ", 13},
		{"scoop install ", 2}, {"plug install ", 12},
	} {
		verifier(c.ligne, c.n, func(o mode) Result { return completerNatif(c.ligne, dispo[i], o) })
	}
	verifier("brew uninstall ", 3, func(o mode) Result { return completerNatif("brew uninstall ", dispo[0], o) })

	facade := func(ligne string) func(o mode) Result {
		return func(o mode) Result { return completerFacade(ligne, dispo, o) }
	}
	const jg = 27 + 31 + 13 + 2 + 12 // pacman ne pilote pas « install » : yay le fait (ADR-0007)
	verifier("jg install ", jg, facade("jg install "))
	// Entre les deux : certains gestionnaires dépassent le seuil à eux seuls, d'autres non.
	if res := completerFacade("jg install ", dispo, mode{seuil: 14}); res.EnNombre != jg || len(res.Items) != 0 {
		t.Errorf("jg install, seuil 14 : nombre %d et %d candidat(s), attendu %d et 0", res.EnNombre, len(res.Items), jg)
	}
}

// Le nombre ne remplace la liste que là où le popup la cacherait : mot vide, et gestionnaire
// qui a des verbes. Une liste d'hôtes ssh s'affiche, quelle que soit sa longueur.
func TestLeNombreNeRemplacePasUneListeUtile(t *testing.T) {
	compterWarm(t)
	for ligne, seuil := range map[string]int{"brew install ": 300, "brew install f": 0} {
		var demandes []pm.Recherche
		m := fauxChercheur{sansCatalogue{brew.New(), t}, &demandes}
		completerNatif(ligne, m, mode{seuil: 300})
		completerFacade("jg"+ligne[4:], []pm.Manager{m}, mode{seuil: 300})
		if len(demandes) != 2 || demandes[0].Seuil != seuil || demandes[1].Seuil != seuil {
			t.Errorf("%q : recherches %+v, attendu deux au seuil %d", ligne, demandes, seuil)
		}
	}

	hotes := pm.NewCatalog()
	for _, h := range []string{"a", "b", "c"} {
		hotes.Add(h, "")
	}
	n := 0
	s := fauxCatalogue{sansCatalogue{ssh.New("ssh"), t}, hotes, &n}
	if res := completerNatif("ssh ", s, mode{seuil: 1}); len(res.Items) != 3 || res.EnNombre != 0 {
		t.Errorf("ssh : nombre %d et %d hôte(s), attendu 0 et 3", res.EnNombre, len(res.Items))
	}
}
