package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
)

// vueEssai ouvre la vue sur `n` paquets, dans un terminal de `cols` × `lignes`. Le premier
// est celui qui repliait la ligne courante (#212) : plus large que les 56 colonnes du popup.
func vueEssai(t *testing.T, n, cols, lignes int) Tableau {
	t.Helper()
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	cellules := [][]string{{"visual-studio-code-insiders", "1.109.0.20261224", "1.110.0.20261224", "extras"}}
	for i := 1; i < n; i++ {
		cellules = append(cellules, []string{fmt.Sprintf("paquet-%03d", i), "1.0", "1.1", "main"})
	}
	tb := NouveauTableau("jg outdated", []string{"PAQUET", "ACTUEL", "DISPO", "SOURCE"}, cellules)
	nt, _ := tb.Update(tea.WindowSizeMsg{Width: cols, Height: lignes})
	return nt.(Tableau)
}

func lignesVues(tb Tableau) []string { return strings.Split(visible(tb.View()), "\n") }

// colonneDe rend la colonne d'affichage où commence `motif`, ou -1.
func colonneDe(ligne, motif string) int {
	i := strings.Index(ligne, motif)
	if i < 0 {
		return -1
	}
	return lipgloss.Width(ligne[:i])
}

// Une ligne par paquet, quelle que soit sa largeur, et jamais plus que l'écran : une ligne
// repliée décale tout ce qui la suit à chaque pas du curseur (#212).
func TestLaVueTientDansLeTerminal(t *testing.T) {
	for _, cols := range []int{30, 60, 80, 100, 200} {
		tb := vueEssai(t, 250, cols, 24)
		for pas := 0; pas < 3; pas++ {
			vues := lignesVues(tb)
			if len(vues) != 24 {
				t.Fatalf("%d colonnes, pas %d : %d lignes, attendu 24", cols, pas, len(vues))
			}
			for i, l := range vues {
				if w := lipgloss.Width(l); w != cols {
					t.Errorf("%d colonnes, pas %d, ligne %d : large de %d\n%s", cols, pas, i, w, l)
				}
			}
			tb = touche(tb, tea.KeyDown)
		}
	}
}

// Les en-têtes tombent sur leurs cellules, ligne courante comprise.
func TestLesEntetesTombentSurLeursCellules(t *testing.T) {
	vues := lignesVues(vueEssai(t, 50, 100, 24))
	entete, courante, autre := vues[2], vues[3], vues[4]
	for _, c := range [][3]string{
		{"PAQUET", "visual-studio", "paquet-001"},
		{"ACTUEL", "1.109.0", "1.0"},
		{"DISPO", "1.110.0", "1.1"},
		{"SOURCE", "extras", "main"},
	} {
		col := colonneDe(entete, c[0])
		if col < 0 || colonneDe(courante, c[1]) != col || colonneDe(autre, c[2]) != col {
			t.Errorf("%s en colonne %d, cellules en %d et %d\n%s\n%s\n%s", c[0], col,
				colonneDe(courante, c[1]), colonneDe(autre, c[2]), entete, courante, autre)
		}
	}
}

// Le cadre dit ce qu'on regarde, où l'on est, combien il y en a et combien sont cochés.
func TestLeCadreDeLaVue(t *testing.T) {
	tb := vueEssai(t, 250, 80, 24)
	haut := func() string { return lignesVues(tb)[0] }
	bas := func() string { v := lignesVues(tb); return v[len(v)-1] }

	if h := haut(); !strings.HasPrefix(h, "╭─ jg outdated ─") || !strings.HasSuffix(h, "─ 1/250 ─╮") {
		t.Errorf("bordure du haut : %s", h)
	}
	if b := bas(); !strings.HasPrefix(b, "╰─ ⇥ cocher  ^A tout  ↵ valider  ^R regex  ^G annuler ─") {
		t.Errorf("bordure du bas : %s", b)
	}
	tb = touche(touche(tb, tea.KeyTab), tea.KeyDown)
	if h := haut(); !strings.HasSuffix(h, "─ ● 1 cochée   2/250 ─╮") {
		t.Errorf("une ligne cochée : %s", h)
	}
	tb = touche(tb, tea.KeyTab)
	if h := haut(); !strings.HasSuffix(h, "─ ● 2 cochées   2/250 ─╮") {
		t.Errorf("deux lignes cochées : %s", h)
	}
	tb = saisir(tb, "paquet-00")
	if h := haut(); !strings.HasSuffix(h, " 2 cochées   2/9 ─╮") {
		t.Errorf("filtrée : %s", h)
	}
}

// Sans couleur, tout ce qui compte se lit encore : la ligne courante, les lignes cochées et
// la place dans la liste.
func TestLaVueSeLitSansCouleur(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(termenv.Ascii)
	tb := touche(touche(vueEssai(t, 250, 80, 24), tea.KeyTab), tea.KeyDown)
	vues := lignesVues(tb)
	if !strings.HasPrefix(vues[3], "│  ● visual-studio-code-insiders") {
		t.Errorf("ligne cochée : %s", vues[3])
	}
	if !strings.HasPrefix(vues[4], "│▌   paquet-001") {
		t.Errorf("ligne courante : %s", vues[4])
	}
	// L'ascenseur : en haut au départ, en bas à la fin, absent quand tout est visible.
	ascenseur := func() (out []int) {
		for i, l := range lignesVues(tb) {
			if strings.HasSuffix(l, "┃") {
				out = append(out, i)
			}
		}
		return out
	}
	if a := ascenseur(); len(a) != 2 || a[0] != 3 {
		t.Errorf("ascenseur en haut de liste : lignes %v", a)
	}
	for i := 0; i < 20; i++ {
		tb = touche(tb, tea.KeyPgDown)
	}
	if a := ascenseur(); len(a) != 2 || a[1] != 22 {
		t.Errorf("ascenseur en bas de liste : lignes %v", a)
	}
	tb = vueEssai(t, 5, 80, 24)
	if a := ascenseur(); len(a) != 0 {
		t.Errorf("ascenseur sur une liste entièrement visible : lignes %v", a)
	}
}

// Sous JIGGER_THEME=terminal comme en 16 couleurs : ni fond, ni couleur figée.
func TestLaVueSuitLeThemeDuTerminal(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(Profil(ThemeTerminal, termenv.TrueColor))
	rendu := touche(vueEssai(t, 250, 80, 24), tea.KeyTab).View()
	for _, ps := range paramsSGR(rendu) {
		for _, p := range ps {
			if p == 38 || p == 48 || (p >= 40 && p <= 47) || (p >= 100 && p <= 107) {
				t.Fatalf("fond ou couleur figée (SGR %v)\n%s", ps, rendu)
			}
		}
	}
	if ps := sgrAvant(ligneDe(rendu, "PAQUET"), "PAQUET"); !attribut(ps, 2) {
		t.Errorf("en-tête : SGR %v, attendu Faint (2)", ps)
	}
	if ps := sgrAvant(ligneDe(rendu, "visual-studio"), "visual-studio"); !attribut(ps, 1) {
		t.Errorf("nom de la ligne courante : SGR %v, attendu gras (1)", ps)
	}
}

// Filtrer ne fait pas sauter le cadre, et une recherche vaine le dit : ne restent alors que
// les touches qui font encore quelque chose.
func TestLeCadreNeBougePasQuandOnFiltre(t *testing.T) {
	tb := saisir(vueEssai(t, 250, 80, 24), "zzz")
	vues := lignesVues(tb)
	if len(vues) != 24 {
		t.Errorf("%d lignes après un filtre, attendu 24", len(vues))
	}
	if !strings.Contains(vues[3], "zzz") {
		t.Errorf("rien ne dit pourquoi la liste est vide :\n%s", strings.Join(vues, "\n"))
	}
	if bas := vues[len(vues)-1]; strings.Contains(bas, "cocher") || strings.Contains(bas, "valider") || !strings.Contains(bas, "^R regex  ^G annuler") {
		t.Errorf("pied d'une liste vide : %s", bas)
	}
	// Trois paquets et un grand écran : le cadre ne prend que la place utile.
	if vues := lignesVues(vueEssai(t, 3, 80, 50)); len(vues) != 7 {
		t.Errorf("%d lignes pour trois paquets, attendu 7", len(vues))
	}
}
