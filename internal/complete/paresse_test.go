package complete

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pacman"
	"gitlab.yg-devworks.com/yves/jigger/internal/plugin"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/scoop"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// sansCatalogue est un vrai gestionnaire dont le catalogue ne doit pas être lu : le charger
// fait échouer le test. Ce qui l'entoure — verbes, sous-commandes, options — est intact.
type sansCatalogue struct {
	pm.Manager
	t *testing.T
}

func (s sansCatalogue) Load() *pm.Catalog {
	s.t.Errorf("%s : catalogue chargé pour une ligne qui n'en a pas besoin", s.Cmd())
	return pm.NewCatalog()
}

func (s sansCatalogue) Verbs() map[pm.Verb]pm.Binding {
	return s.Manager.(pm.Bindings).Verbs()
}

// compterWarm remplace le lancement du réchauffement par un compteur, dans un dossier de
// cache à soi.
func compterWarm(t *testing.T) *int {
	t.Helper()
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	n := 0
	avant := pm.DemarrerWarm
	pm.DemarrerWarm = func() { n++ }
	t.Cleanup(func() { pm.DemarrerWarm = avant })
	return &n
}

// Une ligne qui en est encore aux verbes ou aux options n'attend pas un catalogue : c'est
// 50 ms de moins par frappe sur « yay » et « jg » (#214).
func TestVerbesEtOptionsNeChargentAucunCatalogue(t *testing.T) {
	compterWarm(t)
	for _, c := range []struct {
		ligne string
		m     pm.Manager
	}{
		{"brew ", brew.New()},
		{"brew", brew.New()},
		{"brew inst", brew.New()},
		{"brew install --", brew.New()},
		{"yay ", pacman.New("yay")},
		{"yay -", pacman.New("yay")},
		{"yay -S --", pacman.New("yay")},
		{"winget ins", winget.New()},
		{"scoop update --", scoop.New()},
	} {
		if res := completerNatif(c.ligne, sansCatalogue{c.m, t}, mode{}); len(res.Items) == 0 {
			t.Errorf("%q : aucun candidat", c.ligne)
		}
	}

	dispo := []pm.Manager{
		sansCatalogue{brew.New(), t}, sansCatalogue{pacman.New("yay"), t},
		sansCatalogue{winget.New(), t}, sansCatalogue{scoop.New(), t},
	}
	for _, ligne := range []string{"jg ", "jg inst", "jg source "} {
		if res := completerFacade(ligne, dispo, mode{}); len(res.Items) == 0 {
			t.Errorf("%q : aucun candidat", ligne)
		}
	}
}

// Un verbe qui ne prend pas de nom de paquet ne charge rien non plus, et la façade ne
// demande leur catalogue qu'aux gestionnaires qui ont le verbe.
func TestFacadeNeChargeQueLesGestionnairesDuVerbe(t *testing.T) {
	compterWarm(t)
	completerFacade("jg list ", []pm.Manager{sansCatalogue{brew.New(), t}, sansCatalogue{winget.New(), t}}, mode{})

	// « cleanup » n'existe pas chez winget ; « pin » n'existe pas chez yay.
	charge := &fauxCharge{Manager: brew.New()}
	completerFacade("jg pin ", []pm.Manager{sansCatalogue{pacman.New("yay"), t}, charge}, mode{})
	if charge.n != 1 {
		t.Errorf("brew : %d chargement(s), attendu 1", charge.n)
	}
}

type fauxCharge struct {
	pm.Manager
	n int
}

func (f *fauxCharge) Load() *pm.Catalog             { f.n++; return pm.NewCatalog() }
func (f *fauxCharge) Verbs() map[pm.Verb]pm.Binding { return f.Manager.(pm.Bindings).Verbs() }

// Load() demandait aussi le réchauffement d'un cache périmé. Ne plus l'appeler ne doit pas
// faire perdre cette demande : le catalogue vieillirait sans que rien ne le dise.
func TestUnCatalogueNonChargeEstQuandMemeSurveille(t *testing.T) {
	plug := plugin.NewPluginManager(plugin.Config{Name: "plug", Cmd: "sh",
		Verbs: map[string]plugin.Verb{"install": {Native: []string{"install"}, Pool: "catalogue"}}}, "")

	for _, c := range []struct {
		nom      string
		m        pm.Manager
		ligne    string
		fichiers []string // les listes, puis le catalogue trié qui en est tiré
		renvois  []string // refaits avec les listes : leur absence compte, pas leur âge
	}{
		{"brew", brew.New(), "brew ", []string{"formulae", "casks", "brew-noms-index"}, []string{"brew-aliases"}},
		{"yay", pacman.New("yay"), "yay ", []string{"pacman-sync", "aur-names", "yay-noms-index"}, []string{"pacman-groupes", "pacman-fournis"}},
		{"pacman", pacman.New("pacman"), "pacman ", []string{"pacman-sync", "pacman-noms-index"}, []string{"pacman-groupes", "pacman-fournis"}},
		{"winget", winget.New(), "winget ", []string{"winget-installed", "winget-index"}, nil},
		{"plugin", plug, "plug ", []string{"plugin-plug-catalog", "plugin-plug-installed", "plugin-plug-index"}, nil},
	} {
		t.Run(c.nom, func(t *testing.T) {
			n := compterWarm(t)
			ecrire := func(age time.Duration) {
				t.Helper()
				os.Remove(filepath.Join(pm.CacheDir(), "warm.stamp"))
				for _, f := range slices.Concat(c.renvois, c.fichiers) {
					ecrire := pm.Store
					if strings.HasSuffix(f, "-index") {
						ecrire = pm.StoreTrie
					}
					if err := ecrire(f, []string{"un-nom"}); err != nil {
						t.Fatal(err)
					}
					quand := time.Now().Add(-age)
					if err := os.Chtimes(filepath.Join(pm.CacheDir(), f), quand, quand); err != nil {
						t.Fatal(err)
					}
				}
			}

			ecrire(0)
			completerNatif(c.ligne, c.m, mode{})
			if *n != 0 {
				t.Errorf("cache frais : %d réchauffement(s) demandé(s), attendu 0", *n)
			}

			ecrire(48 * time.Hour)
			completerNatif(c.ligne, c.m, mode{})
			if *n != 1 {
				t.Errorf("%q, cache périmé : %d réchauffement(s) demandé(s), attendu 1", c.ligne, *n)
			}

			ecrire(48 * time.Hour)
			completerFacade("jg ", []pm.Manager{c.m}, mode{})
			if *n != 2 {
				t.Errorf("« jg », cache périmé : %d réchauffement(s) demandé(s), attendu 2", *n)
			}

			// Un jigger d'avant n'écrivait pas les renvois : ses listes, encore fraîches, ne
			// doivent pas faire attendre un jour les alias et les groupes.
			for _, f := range c.renvois {
				ecrire(0)
				avant := *n
				if err := os.Remove(filepath.Join(pm.CacheDir(), f)); err != nil {
					t.Fatal(err)
				}
				completerNatif(c.ligne, c.m, mode{})
				if *n != avant+1 {
					t.Errorf("%s absent : %d réchauffement(s) demandé(s), attendu 1", f, *n-avant)
				}
			}

			// Chaque fichier compte. Le catalogue trié, surtout : `warm` le réécrit même quand
			// le gestionnaire n'a pas répondu, et sa seule date cacherait une liste périmée.
			for i, f := range c.fichiers {
				ecrire(0)
				avant := *n
				vieux := time.Now().Add(-48 * time.Hour)
				if err := os.Chtimes(filepath.Join(pm.CacheDir(), f), vieux, vieux); err != nil {
					t.Fatal(err)
				}
				completerNatif(c.ligne, c.m, mode{})
				if *n != avant+1 {
					t.Errorf("%s périmé, seul (%d) : aucun réchauffement demandé", f, i)
				}
			}
		})
	}
}
