package complete

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// La partie trouvée d'un nom est celle que le filtre a reconnue, pas une autre occurrence du
// même texte : c'est elle qui dit pourquoi le nom est là (#221).
func TestTrouveRendLaPartieReconnue(t *testing.T) {
	for _, c := range []struct {
		mot     string
		regex   bool
		partout bool
		nom     string
		want    string // la partie trouvée, entre crochets
	}{
		{"fire", false, false, "firefox", "[fire]fox"},
		{"FIRE", false, false, "firefox", "[fire]fox"},
		{"git.", false, false, "Git.MinGit", "[Git.]MinGit"},
		{"fire", false, false, "campfire", "campfire"}, // ne commence pas : rien à montrer
		{"", false, false, "firefox", "firefox"},
		{"player", false, true, "get-iPlayer-player", "get-i[Player]-player"},
		{"fox", false, true, "wget", "wget"},
		{"f.*x", true, false, "a-firefox-b", "a-[firefox]-b"},
		{"X$", true, false, "xfirefox", "xfirefo[x]"},
		{"z*", true, false, "wget", "wget"}, // trouve la chaîne vide
		{"fire(", true, false, "firefox", "firefox"},
		{"é", false, true, "cafÉ-olé", "caf[É]-olé"},
		// Une minuscule plus longue que sa capitale décale tout ce qui suit : plutôt ne rien
		// montrer que de couper un caractère en deux.
		{"ab", false, true, "İab", "İab"},
	} {
		f := NouveauFiltre(c.mot, c.regex)
		f.Partout = c.partout
		debut, fin := f.Trouve(c.nom)
		got := c.nom
		if debut < fin {
			got = c.nom[:debut] + "[" + c.nom[debut:fin] + "]" + c.nom[fin:]
		}
		if got != c.want {
			t.Errorf("%q dans %q (regex=%v partout=%v) : %s, attendu %s", c.mot, c.nom, c.regex, c.partout, got, c.want)
		}
	}
}

// Un résultat sait montrer ce que sa ligne a trouvé : les noms selon le mode, les verbes et
// les options par leur début, même en regex.
func TestUnResultatMontreCeQuIlATrouve(t *testing.T) {
	compterWarm(t)
	cat := pm.NewCatalog()
	for _, n := range []string{"firefox", "campfire"} {
		cat.Add(n, pm.BadgeFormula)
	}
	charger := func(pm.Recherche) *pm.Catalog { return cat }
	dispo := []pm.Manager{brew.New()}
	facade := func(pm.Manager, pm.Recherche) *pm.Catalog { return cat }
	for _, c := range []struct {
		nom        string
		res        Result
		cherche    string
		debut, fin int
	}{
		{"début du nom", completeWith("brew install fire", brew.New(), charger, mode{}), "firefox", 0, 4},
		{"regex", completeWith("brew install i.e", brew.New(), charger, mode{regex: true}), "campfire", 5, 8},
		{"partout", completeWith("brew install ire", brew.New(), charger, mode{partout: true}), "campfire", 5, 8},
		{"sous-commande", completeWith("brew inst", brew.New(), charger, mode{regex: true}), "install", 0, 4},
		{"option", completeWith("brew install --c", brew.New(), charger, mode{}), "--cask", 0, 3},
		{"façade", completeFacade("jg install fire", dispo, facade, mode{}), "firefox", 0, 4},
		{"façade, partout", completeFacade("jg install ire", dispo, facade, mode{partout: true}), "campfire", 5, 8},
		{"verbe de façade", completeFacade("jg ins", dispo, facade, mode{}), "install", 0, 3},
		{"résultat fait à la main", Result{}, "firefox", 0, 0},
	} {
		if d, f := c.res.Trouve(c.cherche); d != c.debut || f != c.fin {
			t.Errorf("%s : %q[%d:%d], attendu [%d:%d]", c.nom, c.cherche, d, f, c.debut, c.fin)
		}
	}
}
