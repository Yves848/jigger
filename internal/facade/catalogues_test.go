package facade

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// temoin est un vrai gestionnaire qui compte ce qu'on lui demande.
type temoin struct {
	pm.Manager
	charges, veilles int
}

func (t *temoin) Load() *pm.Catalog             { t.charges++; return pm.NewCatalog() }
func (t *temoin) Veiller()                      { t.veilles++ }
func (t *temoin) Verbs() map[pm.Verb]pm.Binding { return t.Manager.(pm.Bindings).Verbs() }

// `jg list` et `jg outdated` lisaient 150 000 noms sans en regarder un (#214). Router ne
// consulte un catalogue que pour résoudre un nom de paquet : sans nom, ou pour un verbe qui
// n'en prend pas, rien n'est chargé — mais l'âge des caches reste surveillé.
func TestCataloguesChargesSeulementPourResoudreUnNom(t *testing.T) {
	for _, c := range []struct {
		verbe   pm.Verb
		args    []string
		charges int
	}{
		{"list", nil, 0},
		{"outdated", nil, 0},
		{"search", []string{"fd"}, 0},
		{"source add", []string{"foo/bar"}, 0},
		{"upgrade", nil, 0},
		{"install", []string{"--cask"}, 0},
		{"install", []string{"fd"}, 1},
		{"upgrade", []string{"--greedy", "fd"}, 1},
	} {
		b, w := &temoin{Manager: brew.New()}, &temoin{Manager: winget.New()}
		mgrs := []pm.Manager{b, w}
		cats := Catalogues(c.verbe, c.args, mgrs)
		for _, m := range []*temoin{b, w} {
			if m.charges != c.charges {
				t.Errorf("%s %v, %s : %d catalogue(s) chargé(s), attendu %d", c.verbe, c.args, m.Cmd(), m.charges, c.charges)
			}
			if m.veilles != 1-c.charges {
				t.Errorf("%s %v, %s : %d surveillance(s), attendu %d", c.verbe, c.args, m.Cmd(), m.veilles, 1-c.charges)
			}
		}
		// Ce que Router ne reçoit pas, il ne doit pas en avoir besoin : sans nom à résoudre,
		// il rend une cible par gestionnaire.
		if c.charges == 0 {
			cibles, amb, err := Router(c.verbe, c.args, "", nil, mgrs, cats)
			if err != nil || amb != nil || len(cibles) != 2 {
				t.Errorf("%s %v : Router rend %v, %v, %v sans catalogue", c.verbe, c.args, cibles, amb, err)
			}
		}
	}
}
