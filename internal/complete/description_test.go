package complete

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

type avecDescription struct{ sansCatalogue }

func (avecDescription) Description(nom, badge string) string { return nom + " selon " + badge }

func (m avecDescription) Chercher(pm.Recherche) *pm.Catalog {
	cat := pm.NewCatalog()
	cat.Add("firefly", pm.BadgeFormula)
	return cat
}

// La description se demande au gestionnaire qui propose le candidat, et seulement pour un
// paquet : une sous-commande ou une option n'en a pas.
func TestDescriptionDuCandidat(t *testing.T) {
	compterWarm(t)
	m := avecDescription{sansCatalogue{brew.New(), t}}
	for ligne, want := range map[string]string{
		"brew install fire": "firefly selon F",
		"jg install fire":   "firefly selon F",
		"brew inst":         "",
		"brew install --f":  "",
		"jg inst":           "",
	} {
		var res Result
		if ligne[:2] == "jg" {
			res = completerFacade(ligne, []pm.Manager{m}, mode{})
		} else {
			res = completerNatif(ligne, m, mode{})
		}
		if len(res.Items) == 0 {
			t.Errorf("%q : aucun candidat", ligne)
			continue
		}
		if got := res.Description(res.Items[0]); got != want {
			t.Errorf("%q : %q, attendu %q", ligne, got, want)
		}
	}
}
