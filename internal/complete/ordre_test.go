package complete

import (
	"slices"
	"strings"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pacman"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

func noms(items []Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Name)
	}
	return strings.Join(out, " ")
}

// Le premier candidat est celui que ⇥ insère et que ⏎ exécute. Sous Arch, c'est donc le
// paquet officiel, pas la première de ses variantes par ordre alphabétique — sauf si le nom
// tapé est exactement celui d'un paquet, de l'AUR compris.
func TestLesDepotsPassentAvantLAUR(t *testing.T) {
	compterWarm(t)
	cat := pacman.NewCatalog(
		[]string{"extra firefox 162.0.2-1", "extra firecracker 1.19.0-1", "extra yayc 1-1", "extra Firewalld 2-1"},
		[]string{"fire-cli", "firefox-bin", "fire", "yay", "yay-bin"},
		[]string{"fire-cli 1-1", "firefox 162.0.1-1"},
	)
	yay := pacman.New("yay")
	cats := map[string]*pm.Catalog{"yay": cat}
	for _, c := range []struct{ ligne, want string }{
		{"yay -S fir", "firecracker firefox Firewalld fire fire-cli firefox-bin"},
		{"yay -S fire", "fire firecracker firefox Firewalld fire-cli firefox-bin"},
		{"yay -S FIRE", "fire firecracker firefox Firewalld fire-cli firefox-bin"},
		{"yay -S yay", "yay yayc yay-bin"},
		{"yay -S ", "firecracker firefox Firewalld yayc fire fire-cli firefox-bin yay yay-bin"},
		// Une liste d'installés n'a pas de variantes à écarter : elle reste alphabétique.
		{"yay -Rns fire", "fire-cli firefox"},
	} {
		if got := noms(CompleteWith(c.ligne, yay, cat).Items); got != c.want {
			t.Errorf("%q\n  obtenu  %s\n  attendu %s", c.ligne, got, c.want)
		}
		// La façade suit la même règle.
		jg := strings.NewReplacer("yay -S", "jg install", "yay -Rns", "jg uninstall").Replace(c.ligne)
		if got := noms(CompleteFacade(jg, []pm.Manager{yay}, cats).Items); got != c.want {
			t.Errorf("%q\n  obtenu  %s\n  attendu %s", jg, got, c.want)
		}
	}

	// En regex aussi, un nom tapé en entier passe premier.
	res := completeWith("yay -S yay", yay, func(pm.Recherche) *pm.Catalog { return cat }, mode{regex: true})
	if !slices.Equal(strings.Fields(noms(res.Items)), []string{"yay", "yayc", "yay-bin"}) {
		t.Errorf("regex : %s", noms(res.Items))
	}
}
