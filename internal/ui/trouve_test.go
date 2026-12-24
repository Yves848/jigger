package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// segments découpe une ligne rendue en morceaux de même style : texte nu et séquence SGR.
type segment struct {
	texte string
	sgr   []int
}

func segments(ligne string) []segment {
	var out []segment
	var style []int
	for len(ligne) > 0 {
		if m := sgr.FindStringIndex(ligne); m != nil && m[0] == 0 {
			style = nil
			if ps := paramsSGR(ligne[:m[1]]); len(ps) > 0 {
				style = ps[0]
			}
			ligne = ligne[m[1]:]
			continue
		}
		fin := len(ligne)
		if m := sgr.FindStringIndex(ligne); m != nil {
			fin = m[0]
		}
		out = append(out, segment{ligne[:fin], style})
		ligne = ligne[fin:]
	}
	return out
}

func styleDe(t *testing.T, ligne, texte string) []int {
	t.Helper()
	for _, s := range segments(ligne) {
		// Sans style, un nom ne se sépare pas de ce qui le suit.
		if s.texte == texte || strings.HasPrefix(s.texte, texte+" ") {
			return s.sgr
		}
	}
	t.Fatalf("aucun segment « %s » dans %q", texte, ligne)
	return nil
}

func couleurDe(ps []int) string {
	for i, p := range ps {
		switch {
		case p == 38 && i+1 < len(ps) && ps[i+1] == 2:
			return "24 bits"
		case p == 38 && i+1 < len(ps) && ps[i+1] == 5:
			return "256"
		case p >= 30 && p <= 37, p >= 90 && p <= 97:
			return "16"
		}
	}
	return ""
}

func cadreTrouve(focus bool, trouve func(string) (int, int)) Frame {
	return Frame{
		Title: "brew install", Sel: 1, Focused: focus, Trouve: trouve,
		Items: []complete.Item{
			{Name: "firebase-cli", Badge: pm.BadgeFormula},
			{Name: "firefox", Badge: pm.BadgeCask, Installed: true, Version: "162.0"},
		},
	}
}

func premieres(n int) func(string) (int, int) { return func(string) (int, int) { return 0, n } }

// La partie trouvée ressort en gras et à la couleur d'accent, sur toutes les lignes. Sur la
// ligne courante au focus, dont le nom était entièrement en gras, le reste repasse en maigre :
// sans cela, le gras n'y distinguerait plus rien (#221).
func TestLaPartieTrouveeRessort(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	for _, c := range []struct {
		profil  termenv.Profile
		couleur string
	}{
		{termenv.TrueColor, "24 bits"},
		{termenv.ANSI256, "256"},
		// En 16 couleurs, et sous le thème « terminal », le gras vient seul : le cyan d'un
		// thème clair ne fait que 2 à 3,3:1 sur son fond, trop peu pour des lettres.
		{termenv.ANSI, ""},
	} {
		lipgloss.SetColorProfile(c.profil)
		for _, focus := range []bool{false, true} {
			f := cadreTrouve(focus, premieres(4))
			rendu := f.Render()
			for _, l := range []struct{ nom, reste string }{{"firebase", "base-cli"}, {"firefox", "fox"}} {
				ligne := ligneDe(rendu, l.nom)
				trouve, reste := styleDe(t, ligne, "fire"), styleDe(t, ligne, l.reste)
				if !attribut(trouve, 1) || couleurDe(trouve) != c.couleur {
					t.Errorf("profil %v focus=%v %s : partie trouvée SGR %v, attendu gras et couleur %q", c.profil, focus, l.nom, trouve, c.couleur)
				}
				if attribut(reste, 1) {
					t.Errorf("profil %v focus=%v %s : le reste du nom est en gras aussi (SGR %v)", c.profil, focus, l.nom, reste)
				}
			}
			// Rien d'autre ne bouge : le même cadre, au caractère près.
			f.Trouve = nil
			if avant := f.Render(); visible(avant) != visible(rendu) {
				t.Errorf("profil %v focus=%v : le texte du cadre a changé\n%s\n%s", c.profil, focus, avant, rendu)
			}
		}
	}

	// Sans rien de trouvé, la ligne courante au focus garde son nom en gras.
	lipgloss.SetColorProfile(termenv.TrueColor)
	if ps := styleDe(t, ligneDe(cadreTrouve(true, premieres(0)).Render(), "firefox"), "firefox"); !attribut(ps, 1) {
		t.Errorf("mot vide : SGR %v, attendu gras", ps)
	}
}

// Un nom coupé ne montre que ce qui en reste à l'écran, et l'ellipse n'en fait pas partie.
func TestLaPartieTrouveeDUnNomCoupe(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	long := "github-copilot-for-éverything-and-then-some"
	for _, c := range []struct {
		debut, fin int
		want       string
	}{
		{0, 14, "github-copilot"},
		{15, len(long), "for-év"},
		{len(long) - 4, len(long), ""},
	} {
		f := Frame{Title: "t", Width: 30, Sel: -1, Items: []complete.Item{{Name: long}},
			Trouve: func(string) (int, int) { return c.debut, c.fin }}
		ligne := ligneDe(f.Render(), "github")
		got := ""
		for _, s := range segments(ligne) {
			if couleurDe(s.sgr) != "" && attribut(s.sgr, 1) {
				got += s.texte
			}
		}
		if got != c.want || !strings.Contains(visible(ligne), "…") {
			t.Errorf("[%d:%d] : « %s » ressort, attendu « %s » (%s)", c.debut, c.fin, got, c.want, visible(ligne))
		}
	}
}

// Le sélecteur montre ce que sa saisie a trouvé — et, avant toute saisie, ce que le mot de la
// ligne avait trouvé.
func TestLeSelecteurMontreCeQuIlATrouve(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	m := New("brew install", complete.Result{Items: []complete.Item{{Name: "Firefox"}, {Name: "campfire"}, {Name: "fire-fire"}}})
	ressort := func(nom string) string {
		out := ""
		for _, s := range segments(ligneDe(m.View(), nom)) {
			if attribut(s.sgr, 1) && couleurDe(s.sgr) != "" && strings.Contains(nom, s.texte) {
				out += s.texte
			}
		}
		return out
	}
	m.input.SetValue("fire ")
	m.applyFilter()
	if a, b, c := ressort("Firefox"), ressort("campfire"), ressort("fire-fire"); a != "Fire" || b != "fire" || c != "fire" {
		t.Errorf("texte : %q %q %q", a, b, c)
	}
	m.input.SetValue("f.r")
	m.liste.BasculerMode()
	m.applyFilter()
	if a, b := ressort("Firefox"), ressort("campfire"); a != "Fir" || b != "fir" {
		t.Errorf("regex : %q %q", a, b)
	}
	m.input.SetValue("f(")
	m.applyFilter()
	if a := ressort("campfire"); a != "" {
		t.Errorf("motif invalide : %q", a)
	}
}
