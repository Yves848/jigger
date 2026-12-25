package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

func items(n int) []complete.Item {
	out := make([]complete.Item, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, complete.Item{Name: fmt.Sprintf("p%03d", i), Badge: "F"})
	}
	return out
}

// Le popup vivant est dessiné dans un terminal dont la largeur n'est pas la nôtre :
// toutes les lignes doivent tenir dans la largeur demandée, sans quoi le terminal
// replie et le compte de lignes à effacer devient faux.
func TestFrameRespecteLaLargeurDemandee(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	for _, w := range []int{30, 40, 58, 80} {
		for _, focus := range []bool{false, true} {
			f := Frame{Title: "brew install", Items: items(3), Width: w, Rows: 3,
				Focused: focus, Keys: []Key{{"⇥", "insérer"}}}
			for i, line := range strings.Split(f.Render(), "\n") {
				// +2 : les deux colonnes de bordure du cadre.
				if got := lipgloss.Width(line); got != w+2 {
					t.Errorf("largeur %d (focus=%v) : ligne %d fait %d colonnes (attendu %d)",
						w, focus, i, got, w+2)
				}
			}
		}
	}
}

// Une ligne qui déborde est le pire défaut possible : le terminal la replie, le popup
// occupe alors deux fois les lignes annoncées, et tout l'affichage du shell se décale.
// Le cas réel qui l'a révélé : les identifiants des applications détectées hors
// catalogue winget, longs, suivis d'une version à quatre nombres et du point d'installé.
func TestFrameNeDeborderJamais(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	longs := []complete.Item{
		{Name: `ARP\Machine\X64\{226CEF88-E174-49A6-865C-874AB2C5F6D1}`,
			Badge: pm.BadgeOther, Installed: true, Version: "6.4.0.3079"},
		{Name: "AgileBits.1Password", Badge: pm.BadgeWinget, Installed: true, Version: "8.12.32.33"},
		{Name: "court", Badge: pm.BadgeWinget},
	}
	touches := []Key{{"⇥", "insérer"}, {"↑↓", "naviguer"}, {"^G", "fermer"}}

	for _, w := range []int{24, 30, 40, 58, 80} {
		for _, sel := range []int{-1, 0, 1} {
			f := Frame{Title: "winget uninstall", Items: longs, Width: w, Rows: 3,
				Sel: sel, Focused: sel == 1, Keys: touches}
			for i, line := range strings.Split(f.Render(), "\n") {
				if got := lipgloss.Width(line); got != w+2 {
					t.Errorf("largeur %d (sel=%d) : ligne %d fait %d colonnes (attendu %d)",
						w, sel, i, got, w+2)
				}
			}
		}
	}
}

// Le focus dit où ira la prochaine flèche — au popup ou à l'historique du shell. Il n'y
// a aucun autre moyen de le savoir que de le voir : le cadre et la ligne courante
// s'allument quand le popup a le clavier, et restent éteints sinon — sans que la ligne
// cesse d'être désignée, puisque c'est elle que ⇥ insère.
func TestFrameFocusChangeLaLigneCourante(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.TrueColor)

	repos := Frame{Title: "winget install", Items: items(3), Sel: 1, Keys: []Key{{"⇥", "insérer"}}}
	actif := repos
	actif.Focused = true
	aucune := repos
	aucune.Sel = -1

	if actif.Render() == repos.Render() {
		t.Error("le focus doit se voir : le rendu ne change pas avec lui")
	}
	if repos.Render() == aucune.Render() {
		t.Error("sans le focus, la ligne courante doit rester distinguée des autres")
	}

	// La désignation ne tient pas à la couleur : sans aucune (TERM=dumb, NO_COLOR), le
	// marqueur ▌ ouvre encore la ligne courante, et elle seule.
	lipgloss.SetColorProfile(termenv.Ascii)
	for _, f := range []Frame{repos, actif} {
		var marquees []string
		for _, l := range strings.Split(visible(f.Render()), "\n") {
			if strings.Contains(l, "▌") {
				marquees = append(marquees, l)
			}
		}
		if len(marquees) != 1 || !strings.Contains(marquees[0], f.Items[f.Sel].Name) {
			t.Errorf("focus=%v, sans couleur : lignes marquées %q, attendu la seule ligne %s",
				f.Focused, marquees, f.Items[f.Sel].Name)
		}
	}
}

// Le widget zsh réduit le nombre de lignes quand le terminal est court : la frame doit
// alors compter exactement ce qui a été demandé.
func TestFrameRowsLimiteLesCandidats(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	f := Frame{Title: "brew install", Items: items(20), Rows: 4, Keys: []Key{{"⇥", "insérer"}}}
	shown := 0
	for _, it := range items(20) {
		if strings.Contains(visible(f.Render()), it.Name) {
			shown++
		}
	}
	if shown != 4 {
		t.Errorf("%d candidats affichés, attendu 4", shown)
	}
}

// `jigger render` est appelé avec un index venu de zsh : rien ne garantit qu'il soit
// dans les bornes (liste rétrécie par la frappe précédente). Ça ne doit pas paniquer,
// et aucune ligne ne doit être marquée courante.
func TestFrameSelHorsBornes(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	for _, sel := range []int{-1, 3, 99} {
		f := Frame{Title: "brew install", Items: items(3), Sel: sel, Keys: []Key{{"⇥", "insérer"}}}
		out := f.Render()
		if sel >= 0 && sel < 3 {
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			for _, on := range underlinedColumns(line) {
				if on {
					t.Fatalf("sel=%d : une ligne est marquée courante alors que l'index est hors bornes", sel)
				}
			}
		}
	}
}

// Contexte paquet avec un mot vide : ~7000 candidats n'apprendraient rien, le widget
// n'envoie aucun item et fait afficher une invite à la place.
func TestFrameMessageQuandAucunItem(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	out := visible(Frame{Title: "brew install", Empty: "tapez pour filtrer…"}.Render())
	if !strings.Contains(out, "tapez pour filtrer…") {
		t.Errorf("message d'invite absent : %q", out)
	}
}

// La colonne PM apparaît selon les données, pas selon un drapeau — même règle que les
// tableaux de sortie.
func TestFrameColonnePMSelonLesDonnees(t *testing.T) {
	avec := Frame{
		Title: "jigger install",
		Items: []pm.Item{
			{Name: "Git.Git", Badge: pm.BadgeWinget, PM: "winget"},
			{Name: "git", Badge: pm.BadgeScoop, PM: "scoop"},
		},
		Rows: 8,
	}.Render()
	if !strings.Contains(avec, "winget") || !strings.Contains(avec, "scoop") {
		t.Errorf("les deux gestionnaires doivent apparaître dans le cadre :\n%s", avec)
	}

	sans := Frame{
		Title: "brew install",
		Items: []pm.Item{{Name: "git", Badge: pm.BadgeFormula}},
		Rows:  8,
	}.Render()
	if strings.Contains(sans, "brew") && !strings.Contains(sans, "brew install") {
		t.Errorf("aucun PM sur les items : rien ne doit s'ajouter :\n%s", sans)
	}
}

// Un seul gestionnaire disponible (macOS, brew seul) : CompleteFacade marque tout de même
// Item.PM sur chaque candidat (cf. internal/complete.CompleteFacade), puisque c'est ce
// champ qui permet à InsertItem de retrouver la correction du bon gestionnaire — mais un
// seul gestionnaire a contribué, la colonne serait du bruit. avecPM doit suivre la même
// règle que facade.plusieursPM (§4) : au moins deux gestionnaires DISTINCTS, pas « au
// moins un item porte un PM ». Avant la correction, `jg render --line "jg install fire"`
// sur cette machine posait une colonne « brew » sur chaque ligne.
func TestFrameColonnePMPasAvecUnSeulGestionnaireQuiContribue(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)

	out := visible(Frame{
		Title: "jigger install",
		Items: []pm.Item{
			{Name: "fd", Badge: pm.BadgeFormula, PM: "brew"},
			{Name: "fzf", Badge: pm.BadgeFormula, PM: "brew"},
		},
		Rows: 8,
	}.Render())
	if strings.Contains(out, "brew") {
		t.Errorf("un seul gestionnaire a contribué (brew partout) : aucune colonne PM attendue :\n%s", out)
	}
}

// ScrollOffset remplace la mémoire de défilement du sélecteur : le seul état conservé
// entre deux frappes est l'index, il faut donc recalculer la fenêtre à chaque rendu.
func TestScrollOffset(t *testing.T) {
	cases := []struct{ sel, count, rows, want int }{
		{0, 100, 10, 0},   // début de liste
		{9, 100, 10, 0},   // dernière ligne visible sans défiler
		{10, 100, 10, 1},  // premier défilement
		{99, 100, 10, 90}, // fin de liste : la fenêtre s'arrête au dernier écran
		{5, 3, 10, 0},     // moins de candidats que de lignes
		{0, 0, 10, 0},     // liste vide
	}
	for _, c := range cases {
		if got := ScrollOffset(c.sel, c.count, c.rows); got != c.want {
			t.Errorf("ScrollOffset(%d, %d, %d) = %d, attendu %d", c.sel, c.count, c.rows, got, c.want)
		}
	}
}

// TestContexteLongNeChassePasLeNom : depuis l'ADR-0009, la colonne de droite est remplie
// par un DESCRIPTEUR TIERS et non plus par une version de gestionnaire natif, toujours
// courte. Une chaine longue n'est donc plus un cas tordu. Sans borne, elle chassait le nom
// entierement — cadre deborde, candidat illisible, et c'est le nom qui sera insere (#156).
func TestContexteLongNeChassePasLeNom(t *testing.T) {
	long := "il y a 17 minutes · Version 0.18.0 — les plugins servent enfin à ce qu'ils sont"
	items := []complete.Item{{Name: "v0.18.0", Version: long}}

	for _, w := range []int{30, 40, 58, 80} {
		for _, sel := range []int{-1, 0} {
			f := Frame{Title: "git tag", Items: items, Width: w, Rows: 3, Sel: sel,
				Keys: []Key{{"⇥", "insérer"}}}
			rendu := f.Render()

			// Le nom doit survivre en entier : c'est lui qu'on insere.
			if !strings.Contains(rendu, "v0.18.0") {
				t.Errorf("largeur %d (sel=%d) : le nom a disparu\n%s", w, sel, rendu)
			}
			// Et aucune ligne ne deborde, sans quoi le terminal replie le popup.
			for i, line := range strings.Split(rendu, "\n") {
				if got := lipgloss.Width(line); got != w+2 {
					t.Errorf("largeur %d (sel=%d) : ligne %d fait %d colonnes (attendu %d)",
						w, sel, i, got, w+2)
				}
			}
		}
	}
}

// TestContexteCourtResteEntier : la borne ne doit pas mutiler ce qui tenait deja. Les
// gestionnaires natifs mettent la des versions et des adresses, et elles doivent rester
// lisibles telles quelles.
func TestContexteCourtResteEntier(t *testing.T) {
	f := Frame{Title: "ssh", Width: 58, Rows: 3,
		Items: []complete.Item{{Name: "archlight", Version: "192.0.2.207"}},
		Keys:  []Key{{"⇥", "insérer"}}}
	rendu := f.Render()
	if !strings.Contains(rendu, "192.0.2.207") {
		t.Errorf("l'adresse a été tronquée alors qu'elle tenait\n%s", rendu)
	}
}

// Le pied d'une liste où rien n'est choisi commence par dire pourquoi elle est là. Quand la
// place manque, ce sont les libellés des touches qui cèdent, puis la fin de ce texte ; les
// touches restent.
func TestLePiedDitCeQueLaListeContient(t *testing.T) {
	lipgloss.SetColorProfile(termenv.Ascii)
	f := Frame{
		Title: "brew install", Items: items(28), Sel: -1, Contexte: "contient « player »",
		Keys: []Key{{"↓", "parcourir"}, {"^G", "fermer"}},
	}
	for _, c := range []struct {
		largeur int
		pied    string
	}{
		{58, "contient « player »  ↓ parcourir  ^G fermer"},
		{44, "contient « player »  ↓  ^G fermer"},
		{34, "contient « player »  ↓  ^G"},
		{26, "contient « pl…  ↓  ^G"},
	} {
		f.Width = c.largeur
		lignes := strings.Split(f.Render(), "\n")
		pied := strings.Trim(lignes[len(lignes)-1], "╰─╯ ")
		if pied != c.pied {
			t.Errorf("largeur %d : pied « %s », attendu « %s »", c.largeur, pied, c.pied)
		}
		if !strings.Contains(lignes[0], " –/28 ") {
			t.Errorf("largeur %d : le compteur ne dit pas que rien n'est choisi : %s", c.largeur, lignes[0])
		}
		for _, l := range lignes {
			if lipgloss.Width(l) != c.largeur+2 {
				t.Errorf("largeur %d : ligne de %d colonnes : %s", c.largeur, lipgloss.Width(l), l)
			}
		}
	}
}

// À la place de la version, ce que désigne un nom qui n'est pas celui d'un paquet.
func TestUnRenvoiDitCeQuIlDesigne(t *testing.T) {
	t.Setenv("JIGGER_LANG", "en")
	i18n.Recharger()
	t.Cleanup(i18n.Recharger)
	for want, it := range map[string]complete.Item{
		"→ python@3.15  ":            {Name: "python", Badge: pm.BadgeFormula, Renvoi: pm.Renvoi{Vers: "python@3.15"}},
		"→ gnupg  ●":                 {Name: "gpg", Badge: pm.BadgeFormula, Installed: true, Renvoi: pm.Renvoi{Vers: "gnupg"}},
		"→ jdk-openjdk, jdk21":       {Name: "java", Badge: pm.BadgeRepo, Renvoi: pm.Renvoi{Vers: "jdk-openjdk jdk21"}},
		"group of 60 packages":       {Name: "gnome", Badge: pm.BadgeRepo, Renvoi: pm.Renvoi{Groupe: 60}},
		"group of 1 package  ●  yay": {Name: "seul", Badge: pm.BadgeRepo, Installed: true, PM: "yay", Renvoi: pm.Renvoi{Groupe: 1}},
	} {
		out := visible(Frame{Items: []complete.Item{it, {Name: "z", PM: map[bool]string{true: "brew"}[it.PM != ""]}}}.Render())
		if !strings.Contains(out, it.Name) || !strings.Contains(out, want) {
			t.Errorf("« %s » absent du cadre :\n%s", want, out)
		}
	}
}
