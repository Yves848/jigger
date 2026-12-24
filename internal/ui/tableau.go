package ui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
)

// ligneTableau est une ligne de tableau : des cellules déjà calculées. La première
// cellule est le nom du paquet — c'est elle qui sert de clé au filtre et à la sélection.
//
// La vue ne connaît ni pm.Package ni la façade : elle reçoit des colonnes toutes faites
// (facade.Colonnes), ce qui lui évite d'avoir un avis sur ce qu'est un paquet.
type ligneTableau struct{ cellules []string }

func (l ligneTableau) Cle() string {
	if len(l.cellules) == 0 {
		return ""
	}
	return l.cellules[0]
}

func (l ligneTableau) Cellules() []string { return l.cellules }

// Hauteur et largeur par défaut, tant que le terminal n'a pas annoncé les siennes.
const (
	tableauLignesDefaut  = 20
	tableauLargeurDefaut = 100
	// Ce que le cadre prend en plus des lignes : ses deux bordures, qui portent le titre et
	// les touches, la ligne de filtre et l'en-tête de colonnes.
	tableauChrome = 4
	// Devant les cellules : le marqueur « ▌ » et le point des lignes cochées, un espace
	// après chacun. L'en-tête en tient compte, sans quoi il ne tombe pas sur ses cellules.
	tableauMarge = 4
	// Entre deux colonnes, et entre la dernière et la bordure.
	tableauEcart = 2
)

// Tableau est la vue paginée des verbes tabulaires. Elle lit, elle filtre, elle coche —
// elle n'exécute rien (spec, non-buts).
type Tableau struct {
	titre    string
	entete   []string
	liste    *Liste
	input    textinput.Model
	largeurs []int // largeur de chaque colonne, calculée sur TOUTES les lignes
	largeur  int
	quitting bool
	annule   bool

	// Choisis porte le résultat à la sortie : les lignes cochées, ou la ligne courante
	// si aucune ne l'est. Vide si l'utilisateur a annulé.
	Choisis []string
}

// NouveauTableau crée la vue pour un en-tête et des cellules déjà calculés.
func NouveauTableau(titre string, entete []string, cellules [][]string) Tableau {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = i18n.T("popup.filter")
	ti.TextStyle = base.Foreground(ink)
	ti.PlaceholderStyle = base.Foreground(muted)
	ti.Focus()

	lignes := make([]Ligne, len(cellules))
	for i, c := range cellules {
		lignes[i] = ligneTableau{c}
	}

	t := Tableau{
		titre:   titre,
		entete:  entete,
		liste:   NouvelleListe(lignes, tableauLignesDefaut),
		input:   ti,
		largeur: tableauLargeurDefaut,
	}
	t.mesurer(cellules)
	return t
}

// mesurer fixe la largeur de chaque colonne sur l'ensemble des lignes, et non sur les
// seules lignes visibles : sans cela, les colonnes sauteraient à chaque défilement.
func (t *Tableau) mesurer(cellules [][]string) {
	t.largeurs = make([]int, len(t.entete))
	for i, e := range t.entete {
		t.largeurs[i] = lipgloss.Width(e)
	}
	for _, ligne := range cellules {
		for i, c := range ligne {
			if i < len(t.largeurs) {
				t.largeurs[i] = max(t.largeurs[i], lipgloss.Width(c))
			}
		}
	}
}

func (t Tableau) Init() tea.Cmd { return textinput.Blink }

func (t Tableau) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		t.largeur = msg.Width
		t.liste.DefinirHauteur(msg.Height - tableauChrome)
		return t, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c", "ctrl+g":
			t.annule = true
			t.Choisis = nil
			t.quitting = true
			return t, tea.Quit

		case "enter":
			for _, l := range t.liste.Choix() {
				t.Choisis = append(t.Choisis, l.Cle())
			}
			t.quitting = true
			return t, tea.Quit

		// ⇥ coche : le champ de filtre a le focus en permanence, donc Espace est une
		// lettre et ne peut pas servir de raccourci (spec §3).
		case "tab":
			t.liste.Cocher()
			return t, nil

		// ^A, le « tout sélectionner » que personne n'a besoin d'apprendre. Repris au
		// champ de saisie, qui l'employait pour « aller au début de ligne » — geste de
		// bien moindre valeur dans un filtre de quelques mots, et que `Début` assure
		// toujours (A-19).
		case "ctrl+a":
			t.liste.CocherTout()
			return t, nil

		case "ctrl+r":
			t.liste.BasculerMode()
			return t, nil

		case "up", "ctrl+p":
			t.liste.Haut()
			return t, nil
		case "down", "ctrl+n":
			t.liste.Bas()
			return t, nil
		// Les pages restent sur PgPréc/PgSuiv seulement : ^B et ^F appartiennent au
		// champ de saisie, qui s'en sert pour déplacer le curseur. Les intercepter ici
		// les lui volait — défaut introduit par A-10, corrigé par A-19.
		case "pgup":
			t.liste.PageHaut()
			return t, nil
		case "pgdown":
			t.liste.PageBas()
			return t, nil
		}
	}

	var cmd tea.Cmd
	t.input, cmd = t.input.Update(msg)
	t.liste.Filtrer(t.input.Value())
	return t, cmd
}

// Annule dit si la vue a été quittée sans rien retenir.
func (t Tableau) Annule() bool { return t.annule }

// cadre rend le cadre du popup à la largeur du terminal. La vue possède le clavier : il est
// donc toujours allumé.
func (t Tableau) cadre() Frame {
	return Frame{Title: t.titre, Width: t.largeur - 2, Focused: true, Keys: t.touches()}
}

func (t Tableau) View() string {
	if t.quitting {
		return ""
	}
	cadre := t.cadre()
	w := cadre.boxWidth()
	largeurs := ajuster(t.largeurs, w-tableauMarge-tableauEcart)

	entete := estompe(base.Foreground(muted))
	if !entete.GetFaint() { // gras et estompé s'annulent dans bien des terminaux
		entete = entete.Bold(true)
	}
	lignes := []string{
		clip(pad(2)+filterHint.Render("› ")+t.input.View()+modeFiltre(t.liste), w),
		clip(pad(tableauMarge)+entete.Render(strings.Join(colonnes(t.entete, largeurs), strings.Repeat(" ", tableauEcart))), w),
	}
	chrome := len(lignes)

	visibles, sel := t.liste.Visibles()
	if len(visibles) == 0 {
		vide := tronquer(videDuFiltre(t.input.Value()), w-tableauMarge-tableauEcart)
		lignes = append(lignes, clip(pad(tableauMarge)+estompe(emptyStyle).Render(vide), w))
	}
	for i, l := range visibles {
		cochee := t.liste.EstCochee(t.liste.Offset() + i)
		lignes = append(lignes, clip(t.ligne(colonnes(l.Cellules(), largeurs), i == sel, cochee, w), w))
	}
	// Le cadre garde sa hauteur quand le filtre raccourcit la liste : seul le contenu bouge.
	for len(lignes) < chrome+min(t.liste.Hauteur(), t.liste.Total()) {
		lignes = append(lignes, "")
	}

	debut, taille := t.liste.Ascenseur()
	return marquerAscenseur(cadre.encadrer(lignes, t.compteur(), t.pied()), 1+chrome+debut, taille)
}

// ligne compose une ligne segment par segment, comme celles du popup (cf. Frame.renderRow) :
// la courante est une bande d'un bord à l'autre, marquée d'un « ▌ » que l'absence de couleur
// n'efface pas.
func (t Tableau) ligne(cellules []string, courante, cochee bool, w int) string {
	fond, nom, reste := base, nameStyle, estompe(verStylePkg)
	marque := pad(1)
	if courante {
		fond = lipgloss.NewStyle().Background(bandeVive)
		nom, reste = fond.Foreground(ink).Bold(true), fond.Foreground(fg)
		marque = fond.Foreground(accent).Render("▌")
	}
	esp := func(n int) string { return fond.Render(strings.Repeat(" ", max(n, 0))) }

	point := esp(1)
	if cochee {
		point = dotStyle.Background(fond.GetBackground()).Render("●")
	}
	out := marque + esp(1) + point + esp(1)
	for i, c := range cellules {
		if i == 0 {
			out += nom.Render(c)
		} else {
			out += esp(tableauEcart) + reste.Render(c)
		}
	}
	return out + esp(w-lipgloss.Width(out))
}

// colonnes amène chaque cellule à la largeur de sa colonne.
func colonnes(cellules []string, largeurs []int) []string {
	out := make([]string, 0, len(largeurs))
	for i, l := range largeurs {
		c := ""
		if i < len(cellules) {
			c = tronquer(cellules[i], l)
		}
		out = append(out, caler(c, l))
	}
	return out
}

// ajuster rétrécit les colonnes pour qu'elles tiennent dans `place`. C'est la plus large qui
// cède, colonne par colonne : elle seule doit sa largeur à quelques valeurs hors norme (un
// identifiant winget, une version datée), et couper la fin de la ligne ferait disparaître la
// dernière colonne entière. À égalité, la plus à droite cède : le nom est ce qu'on choisit.
func ajuster(largeurs []int, place int) []int {
	out := slices.Clone(largeurs)
	total := tableauEcart * (len(out) - 1)
	for _, l := range out {
		total += l
	}
	for ; total > place; total-- {
		large := 0
		for i, l := range out {
			if l >= out[large] {
				large = i
			}
		}
		if out[large] <= 1 {
			break
		}
		out[large]--
	}
	return out
}

// compteur dit où l'on est, combien il y en a, et combien sont cochées — y compris celles
// que le filtre cache, qui partiront avec les autres.
func (t Tableau) compteur() string {
	var parts []string
	if n := t.liste.NbCochees(); n > 0 {
		cle := "table.selected"
		if n == 1 {
			cle = "table.selected_one"
		}
		parts = append(parts, dotStyle.Render("●")+nameStyle.Render(" "+i18n.Tf(cle, n)))
	}
	if n := len(t.liste.Filtrees()); n > 0 {
		parts = append(parts, compteur(t.liste.Curseur(), n))
	}
	return strings.Join(parts, pad(3))
}

// marquerAscenseur épaissit la bordure droite sur `taille` lignes du cadre, à partir de la
// ligne `debut`. Un trait plus épais plutôt qu'une couleur : il se voit sans elle.
func marquerAscenseur(rendu string, debut, taille int) string {
	lignes := strings.Split(rendu, "\n")
	for i := debut; i < debut+taille && i < len(lignes)-1; i++ {
		if j := strings.LastIndex(lignes[i], "│"); j >= 0 {
			lignes[i] = lignes[i][:j] + "┃" + lignes[i][j+len("│"):]
		}
	}
	return strings.Join(lignes, "\n")
}

// touches rend les rappels du pied. Une liste vide n'a rien à cocher ; valider n'y a de sens
// que pour ce qui a été coché avant de filtrer.
func (t Tableau) touches() []Key {
	var keys []Key
	vide := len(t.liste.Filtrees()) == 0
	if !vide {
		keys = append(keys, Key{"⇥", i18n.T("table.toggle")}, Key{"^A", i18n.T("table.toggleall")})
	}
	if !vide || t.liste.NbCochees() > 0 {
		keys = append(keys, Key{"↵", i18n.T("table.confirm")})
	}
	return append(keys, Key{"^R", i18n.T("table.regex")}, Key{"^G", i18n.T("popup.cancel")})
}

func (t Tableau) pied() string {
	cadre := t.cadre()
	return cadre.footer(cadre.boxWidth() - 5)
}
