package complete

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pacman"
	"gitlab.yg-devworks.com/yves/jigger/internal/plugin"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// fauxChercheur retient ce que la complétion lui demande. Le charger en entier est une
// faute : c'est le coût que l'ADR-0013 retire de la frappe.
type fauxChercheur struct {
	sansCatalogue
	demandes *[]pm.Recherche
}

func (f fauxChercheur) Chercher(r pm.Recherche) *pm.Catalog {
	*f.demandes = append(*f.demandes, r)
	return pm.NewCatalog()
}

func TestLaCompletionNeDemandeQueCeQuElleFiltre(t *testing.T) {
	compterWarm(t)
	for _, c := range []struct {
		ligne     string
		regex     bool
		debut     string
		installes bool
		garde     bool
	}{
		{ligne: "brew install Fire", debut: "Fire"},
		{ligne: "brew install "},
		{ligne: "brew uninstall fi", debut: "fi", installes: true},
		{ligne: "brew install ^f.*x$", regex: true, garde: true},
		{ligne: "brew install ", regex: true}, // rien à filtrer : pas de regard sur chaque nom
		{ligne: "jg install Fire", debut: "Fire"},
		{ligne: "jg uninstall fi", debut: "fi", installes: true},
		{ligne: "jg install ^f.*x$", regex: true, garde: true},
	} {
		var demandes []pm.Recherche
		m := fauxChercheur{sansCatalogue{brew.New(), t}, &demandes}
		if c.ligne[:2] == "jg" {
			completerFacade(c.ligne, []pm.Manager{m}, mode{regex: c.regex})
		} else {
			completerNatif(c.ligne, m, mode{regex: c.regex})
		}
		if len(demandes) != 1 {
			t.Errorf("%q : %d recherche(s), attendu 1", c.ligne, len(demandes))
			continue
		}
		if r := demandes[0]; r.Debut != c.debut || r.Installes != c.installes || (r.Garde != nil) != c.garde {
			t.Errorf("%q : recherche %+v", c.ligne, r)
		}
	}
}

// À la mise à jour de jigger, les caches de la version d'avant sont là et le catalogue trié
// ne l'est pas : la première frappe doit répondre comme les suivantes, et demander que le
// catalogue soit écrit.
func TestLesCachesDeLaVersionDAvantServentEncore(t *testing.T) {
	plug := plugin.NewPluginManager(plugin.Config{Name: "plug", Cmd: "sh",
		Verbs: map[string]plugin.Verb{"install": {Native: []string{"install"}, Pool: "catalogue"}}}, "")
	trier := func(nom string, lignes ...string) func() error {
		return func() error { return pm.StoreTrie(nom, lignes) }
	}

	for _, c := range []struct {
		m       pm.Manager
		ligne   string
		bruts   map[string][]string
		index   string
		ecrire  func() error // ce que fait `warm`
		attendu []Item
	}{
		{
			m: brew.New(), ligne: "brew install fire", index: "brew-noms-index",
			bruts:  map[string][]string{"formulae": {"zsh", "firefoxpwa", "fire"}, "casks": {"firefox", "fire"}},
			ecrire: func() error { return errors.Join(pm.Store("brew-aliases", nil), brew.New().Warm(pm.ScopeStale)) },
			attendu: []Item{
				{Name: "fire", Badge: pm.BadgeFormula}, {Name: "firefox", Badge: pm.BadgeCask},
				{Name: "firefoxpwa", Badge: pm.BadgeFormula},
			},
		},
		{
			// Des noms qui n'existent pas : sur Arch, les installés viennent de la vraie base.
			m: pacman.New("yay"), ligne: "yay -S zorg", index: "yay-noms-index",
			bruts: map[string][]string{"pacman-sync": {"extra zorglub 1-1", "extra zsh 1-1"}, "aur-names": {"zorglub-bin", "Zorgdragon"}},
			ecrire: func() error {
				return errors.Join(pm.StoreTrie("pacman-groupes", nil), pm.StoreTrie("pacman-fournis", nil), pacman.New("yay").Warm(pm.ScopeStale))
			},
			attendu: []Item{{Name: "zorglub", Badge: pm.BadgeRepo}, {Name: "Zorgdragon", Badge: pm.BadgeAUR}, {Name: "zorglub-bin", Badge: pm.BadgeAUR}},
		},
		{
			m: winget.New(), ligne: "winget install git.", index: "winget-index",
			bruts:   map[string][]string{"winget-catalog": {"Zed.Zed", "Git.MinGit", "Git.Git"}, "winget-installed": {"Git.Git\t2.55.0"}},
			ecrire:  trier("winget-index", "Zed.Zed\tW", "Git.MinGit\tW", "Git.Git\tW"),
			attendu: []Item{{Name: "Git.Git", Badge: pm.BadgeWinget, Installed: true, Version: "2.55.0"}, {Name: "Git.MinGit", Badge: pm.BadgeWinget}},
		},
		{
			m: plug, ligne: "plug install al", index: "plugin-plug-index",
			bruts:   map[string][]string{"plugin-plug-catalog": {"zeta\tG", "alpha\tG"}, "plugin-plug-installed": {"alba\tG\t1.0\torigin"}},
			ecrire:  trier("plugin-plug-index", "zeta\tG", "alpha\tG"),
			attendu: []Item{{Name: "alba", Badge: "G", Installed: true, Version: "1.0"}, {Name: "alpha", Badge: "G"}},
		},
	} {
		t.Run(c.m.Cmd(), func(t *testing.T) {
			n := compterWarm(t)
			t.Setenv("HOMEBREW_PREFIX", t.TempDir())
			t.Setenv("PATH", "")
			for nom, lignes := range c.bruts {
				if err := pm.Store(nom, lignes); err != nil {
					t.Fatal(err)
				}
			}
			if got := completerNatif(c.ligne, c.m, mode{}).Items; !reflect.DeepEqual(got, c.attendu) {
				t.Errorf("caches d'avant : %+v\nattendu %+v", got, c.attendu)
			}
			if *n != 1 {
				t.Errorf("%d réchauffement(s) demandé(s), attendu 1", *n)
			}

			if err := c.ecrire(); err != nil {
				t.Fatal(err)
			}
			if !pm.IndexAJour(c.index) {
				t.Fatalf("%s n'a pas été écrit", c.index)
			}
			os.Remove(filepath.Join(pm.CacheDir(), "warm.stamp"))
			if got := completerNatif(c.ligne, c.m, mode{}).Items; !reflect.DeepEqual(got, c.attendu) {
				t.Errorf("catalogue trié : %+v\nattendu %+v", got, c.attendu)
			}
			if *n != 1 {
				t.Errorf("catalogue trié en place : un réchauffement de plus a été demandé")
			}
		})
	}
}
