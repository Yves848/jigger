package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// La description occupe la place vide de la ligne courante, et d'elle seule.
func TestLaDescriptionDuCandidatCourant(t *testing.T) {
	f := Frame{Title: "brew install", Sel: 1, Width: 58, Description: "Firebase command-line tools", Items: []complete.Item{
		{Name: "firebase-admin", Badge: pm.BadgeCask},
		{Name: "firebase-cli", Badge: pm.BadgeFormula},
		{Name: "firefly", Badge: pm.BadgeFormula, Installed: true, Version: "1.4.1"},
	}}
	rangee := func(debut, droite string) string {
		return debut + strings.Repeat(" ", 56-lipgloss.Width(debut)-lipgloss.Width(droite)) + droite
	}
	for _, c := range []struct {
		sel  int
		want string
	}{
		{1, rangee("▌ ◆  firebase-cli", "Firebase command-line tools")},
		// Une ligne qui montre une version la garde.
		{2, rangee("▌ ◆  firefly", "Firebase command-line tools  1.4.1  ●")},
	} {
		f.Sel = c.sel
		got := corps(f)
		if got[c.sel] != c.want {
			t.Errorf("obtenu  %q\nattendu %q", got[c.sel], c.want)
		}
		for i, l := range got {
			if i != c.sel && strings.Contains(l, "Firebase") {
				t.Errorf("description sur une ligne ordinaire : %q", l)
			}
		}
	}
	f.Sel, f.Description = 1, ""
	if got := corps(f)[1]; got != "▌ ◆  firebase-cli" {
		t.Errorf("sans description : %q", got)
	}
}

// Elle cède la première : jamais un nom raccourci pour elle, jamais un cadre qui déborde, et
// pas de bribe illisible quand il ne reste que quelques colonnes.
func TestLaDescriptionCedeLaPlace(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	longue := "浏览器 Extremely fast tool to discover and audit secrets, 浏览器 and more, 浏览器 everywhere"
	items := []complete.Item{
		{Name: "gh", Badge: pm.BadgeFormula},
		{Name: "firefox-extension-plasma-integration", Badge: pm.BadgeRepo, PM: "yay"},
		{Name: "firefox", Badge: pm.BadgeCask, Installed: true, Version: "151.0", Nouvelle: "151.0.1", PM: "brew"},
	}
	for _, w := range []int{24, 30, 40, 48, 58, 80} {
		for sel := range items {
			avec := Frame{Title: "jg install", Items: items, Width: w, Sel: sel, Focused: true, Description: longue}
			for i, l := range strings.Split(avec.Render(), "\n") {
				if got := lipgloss.Width(l); got != w+2 {
					t.Errorf("largeur %d, sel %d, ligne %d : %d colonnes", w, sel, i, got)
				}
			}
			sans := avec
			sans.Description = ""
			a, s := corps(avec)[sel], corps(sans)[sel]
			nom := strings.Fields(s)[2]
			if !strings.Contains(a, " "+nom+" ") && !strings.HasSuffix(a, " "+nom) {
				t.Errorf("largeur %d : le nom a changé\navec %q\nsans %q", w, a, s)
			}
			if a != s && lipgloss.Width(strings.SplitN(a, nom, 2)[1]) < 12 {
				t.Errorf("largeur %d : bribe %q", w, a)
			}
		}
	}
	if l := corps(Frame{Items: items, Width: 58, Description: longue})[0]; !strings.Contains(l, "…") {
		t.Errorf("trop longue, elle doit finir par une ellipse : %q", l)
	}
}
