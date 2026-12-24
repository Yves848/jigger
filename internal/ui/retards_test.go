package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

func enRetard(nom, ancienne, nouvelle string) complete.Item {
	return complete.Item{Name: nom, Badge: pm.BadgeFormula, Installed: true, Version: ancienne, Nouvelle: nouvelle}
}

// corps rend les lignes de candidats d'un cadre sans couleur, bordures ôtées.
func corps(f Frame) []string {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(termenv.Ascii)
	l := strings.Split(f.Render(), "\n")
	l = l[1 : len(l)-1]
	for i := range l {
		l[i] = strings.TrimRight(strings.Trim(xansi.Strip(l[i]), "│"), " ")
	}
	return l
}

// Une mise à jour en attente se lit « ancienne → nouvelle », les flèches l'une sous l'autre ;
// le point d'installé n'y dirait rien de plus. Un paquet à jour garde sa ligne.
func TestUnRetardMontreLesDeuxVersions(t *testing.T) {
	f := Frame{Title: "brew upgrade", Sel: 0, Width: 58, Items: []complete.Item{
		enRetard("a2ps", "4.15.8", "4.15.9"),
		enRetard("gallery-dl", "1.32.23", "1.32.24"),
		{Name: "git", Badge: pm.BadgeFormula, Installed: true, Version: "2.55.0"},
		enRetard("md4c", "0.6.0", "0.6.1"),
	}}
	want := []string{
		"▌ ◆  a2ps                               4.15.8 → 4.15.9",
		"  ◆  gallery-dl                        1.32.23 → 1.32.24",
		"  ◆  git                                       2.55.0  ●",
		"  ◆  md4c                                0.6.0 → 0.6.1",
	}
	got := corps(f)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ligne %d\n  obtenu  %q\n  attendu %q", i, got[i], want[i])
		}
	}
}

// Le nom est ce qui sera inséré : des versions longues ne le chassent pas, et le cadre ne
// déborde jamais. Quand la place manque, c'est la nouvelle version qui reste.
func TestUnRetardTientDansToutesLesLargeurs(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	longs := []complete.Item{
		enRetard("outil", "2026.12.24-1234567890abcdef", "2026.12.25-fedcba0987654321"),
		enRetard("un-nom-de-paquet-vraiment-tres-long", "1.0", "1.1"),
		{Name: "sans-ancienne", Badge: pm.BadgeWinget, Installed: true, Nouvelle: "2.0", PM: "winget"},
		{Name: "autre", Badge: pm.BadgeScoop, Installed: true, Version: "1", Nouvelle: "2", PM: "scoop"},
	}
	for _, w := range []int{24, 30, 40, 58, 80} {
		for sel := range longs {
			f := Frame{Title: "jg upgrade", Items: longs, Width: w, Sel: sel, Focused: sel%2 == 0}
			for i, ligne := range strings.Split(f.Render(), "\n") {
				if got := lipgloss.Width(ligne); got != w+2 {
					t.Errorf("largeur %d, ligne %d : %d colonnes, attendu %d", w, i, got, w+2)
				}
			}
		}
		if l := corps(Frame{Items: longs, Width: w, Sel: -1})[0]; !strings.Contains(l, "outil") || !strings.Contains(l, "→ 2026") {
			t.Errorf("largeur %d : %q", w, l)
		}
	}
}

// Le sélecteur plein écran montre d'abord les paquets en retard ; dès qu'on tape, il cherche
// parmi tous les installés — la même règle que le popup vivant.
func TestLeSelecteurChercheAussiHorsDesRetards(t *testing.T) {
	retards := []complete.Item{enRetard("a2ps", "4.15.8", "4.15.9"), enRetard("wget", "1.25", "1.26")}
	tous := []complete.Item{retards[0], {Name: "git", Installed: true, Version: "2.55"}, retards[1]}
	m := New("brew upgrade", complete.Result{Items: retards, Executable: true}).AvecTous(tous)

	noms := func() string {
		var out []string
		for _, it := range m.filtered {
			out = append(out, it.Name)
		}
		return strings.Join(out, " ")
	}
	taper := func(k tea.KeyMsg) {
		suivant, _ := m.Update(k)
		m = suivant.(Model)
	}
	if noms() != "a2ps wget" {
		t.Errorf("à l'ouverture : %s", noms())
	}
	taper(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if noms() != "git wget" {
		t.Errorf("« g » tapé : %s", noms())
	}
	taper(tea.KeyMsg{Type: tea.KeyBackspace})
	if noms() != "a2ps wget" {
		t.Errorf("« g » effacé : %s", noms())
	}
}
