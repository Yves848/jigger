package complete

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// La façade suit la même règle que `brew uninstall` : « node » est un paquet connu, il n'est
// pas installé, et node-sass n'est pas ce qu'on a demandé (#211).
func TestFacadeUnNomEntierNEstPasComplete(t *testing.T) {
	cat := brew.NewCatalog([]string{"node", "node-sass", "git"}, nil, []string{"node-sass 1.0", "git 2.55"})
	for ligne, attendu := range map[string]bool{
		"jg uninstall node": true,
		"jg uninstall nod":  false, // un début se complète
		"jg uninstall git":  false, // installé, donc proposé
		"jg install node":   false,
	} {
		res := CompleteFacade(ligne, []pm.Manager{brew.New()}, map[string]*pm.Catalog{"brew": cat})
		if len(res.Items) == 0 || res.NomEntier != attendu {
			t.Errorf("%q : %d candidats, NomEntier=%v, attendu %v", ligne, len(res.Items), res.NomEntier, attendu)
		}
	}
}
