package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
)

// LigneConfig est un réglage tel que l'écran l'affiche. Les valeurs sont calculées par
// l'appelant : l'écran ne lit ni l'environnement ni le fichier, et n'écrit rien — il rend
// les modifications, et c'est main qui les enregistre.
// TypeLigne dit quelle sorte de valeur la ligne porte, donc comment la montrer et la
// modifier. Défini ici plutôt qu'importé de internal/config, à dessein : l'écran ne lit ni
// l'environnement ni le fichier (cf. LigneConfig), et c'est cette indépendance qui le rend
// éprouvable sans eux. L'appelant traduit ses propres types vers ceux-ci.
type TypeLigne int

const (
	LigneTexte TypeLigne = iota
	LigneBooleen
	LigneEntier
	LigneDuree
)

type LigneConfig struct {
	Cle         string // clé du fichier, sans le préfixe (« rows »)
	Env         string // nom de la variable d'environnement (« JIGGER_ROWS »)
	Valeur      string
	Provenance  string
	Description string
	Type        TypeLigne
	// Choix propose des valeurs ; Ferme dit si la liste est exhaustive. Aide dit le format
	// attendu, pour un champ qu'on saisit. Cf. config.Reglage, qui les déclare.
	Choix []string
	Ferme bool
	Aide  string
	// ParDefaut : rien n'a été choisi pour cette ligne. L'écran l'estompe, pour que l'œil
	// aille droit aux réglages réellement posés — ils sont trois sur dix-huit, et se
	// noyaient dans autant de « [default] » de même poids visuel.
	ParDefaut bool
	// Fige marque les lignes que jigger observe sans les posséder — $SCOOP, les
	// gestionnaires détectés. Les proposer à la modification serait mentir.
	Fige bool
}

// GroupeConfig rassemble des réglages de même nature. La note explique une fois, sur le
// groupe, ce qui vaudrait sinon d'être répété à chaque ligne — « prend effet au prochain
// shell », par exemple.
type GroupeConfig struct {
	Titre  string
	Note   string
	Lignes []LigneConfig
}

// Configuration est l'écran de réglage.
//
// Deux modes, et c'est ce qui rend ses raccourcis confortables : en **navigation**, aucun
// champ ne détient le clavier, donc les lettres simples sont libres. En **édition**, le
// champ prend tout, et seuls ↵ et esc en sortent. La pénurie de touches qui contraint le
// popup (A-19) n'existe pas ici.
type Configuration struct {
	groupes []GroupeConfig
	plates  []indexLigne // les lignes modifiables, à plat, dans l'ordre d'affichage
	curseur int
	edition bool
	// choix : la saisie en cours se fait dans une liste fermée, donc au curseur et non au
	// clavier. idxChoix sert aux deux modes — il désigne la valeur retenue dans une liste
	// fermée, et la proposition suivante dans un combo.
	choix    bool
	idxChoix int
	input    textinput.Model
	largeur  int
	quitting bool

	// colProv est la largeur de la colonne de provenance, fixée à la création : la calculer
	// à chaque rendu ferait bouger les descriptions au premier « r ».
	colProv int

	// Modifs porte les valeurs changées, prêtes à être écrites. Retraits porte les clés
	// remises à leur défaut, donc à supprimer du fichier.
	Modifs   map[string]string
	Retraits []string

	// Abandon dit que l'écran a été quitté SANS vouloir enregistrer. L'appelant écrit
	// Modifs et Retraits ; c'est donc à lui de ne rien écrire quand ce drapeau est levé,
	// et non à l'écran de vider ses champs — les effacer priverait un test de ce qu'il
	// vérifie, et masquerait un appelant qui aurait oublié de lire le drapeau.
	Abandon bool

	// histoire empile ce qu'il faut pour défaire chaque geste, du plus ancien au plus
	// récent. Non exportée : l'appelant lit Modifs, Retraits et Abandon, et n'a rien à
	// savoir de la pile.
	histoire []geste
}

// geste retient l'état d'une ligne avant qu'on la change. Il faut rendre cinq choses, pas
// seulement la valeur affichée : Valeur, Provenance, ParDefaut, l'appartenance à Modifs
// (d'où deux champs, la valeur et sa présence) et celle à Retraits. Restituer la valeur
// sans les deux dernières donnerait un écran qui MONTRE l'ancienne et ÉCRIT la nouvelle.
type geste struct {
	cle        string
	valeur     string // li.Valeur avant
	provenance string // li.Provenance avant
	parDefaut  bool   // li.ParDefaut avant
	modif      string // la valeur portée par Modifs avant, si elle y était
	avaitModif bool   // Modifs contenait-il la clé
	retrait    bool   // Retraits contenait-il la clé
}

type indexLigne struct{ groupe, ligne int }

// La ligne courante de l'écran : même accent que le sélecteur, sans sa largeur imposée.
var configSelStyle = lipgloss.NewStyle().Foreground(accent).Background(panelBg).Bold(true)

// NouvelleConfiguration crée l'écran.
func NouvelleConfiguration(groupes []GroupeConfig) Configuration {
	ti := textinput.New()
	ti.Prompt = ""
	ti.TextStyle = base.Foreground(ink)
	ti.PlaceholderStyle = base.Foreground(muted)

	c := Configuration{
		groupes: groupes,
		input:   ti,
		largeur: 100,
		Modifs:  map[string]string{},
	}
	// Les deux provenances qu'un geste peut poser comptent même si aucune ligne ne les
	// porte encore.
	for _, prov := range []string{i18n.T("cfg.from_default"), i18n.T("cfg.from_file")} {
		c.colProv = max(c.colProv, largeurProv(prov))
	}
	for g, gr := range groupes {
		for l, li := range gr.Lignes {
			c.colProv = max(c.colProv, largeurProv(li.Provenance))
			if !li.Fige {
				c.plates = append(c.plates, indexLigne{g, l})
			}
		}
	}
	return c
}

func (c Configuration) Init() tea.Cmd { return nil }

// courante rend la ligne sous le curseur, ou nil si l'écran n'a rien de modifiable.
func (c *Configuration) courante() *LigneConfig {
	if c.curseur < 0 || c.curseur >= len(c.plates) {
		return nil
	}
	i := c.plates[c.curseur]
	return &c.groupes[i.groupe].Lignes[i.ligne]
}

func (c Configuration) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.largeur = msg.Width
		if c.edition && !c.choix {
			c.dimensionnerChamp()
		}
		return c, nil

	case tea.KeyMsg:
		if c.edition {
			return c.editer(msg)
		}
		return c.naviguer(msg)
	}
	return c, nil
}

// naviguer : aucun champ n'a le clavier, donc les lettres simples servent de raccourcis.
func (c Configuration) naviguer(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	// Quitter SANS enregistrer. « esc » et « ctrl+c » signifient « abandonne » partout
	// ailleurs, et « ctrl+g » est déjà le geste d'annulation du dépôt — il annule une
	// édition en cours quelques lignes plus bas, et referme le popup. Les trois faisaient
	// pourtant enregistrer, avec « q », jusqu'ici : quelqu'un qui modifiait une valeur, se
	// ravisait et frappait ctrl+c obtenait exactement ce qu'il essayait d'éviter.
	case "esc", "ctrl+c", "ctrl+g":
		c.Abandon = true
		c.quitting = true
		return c, tea.Quit

	// Enregistrer et quitter. Une seule touche le fait, et c'est celle que le pied annonce.
	case "q":
		c.quitting = true
		return c, tea.Quit

	case "up", "ctrl+p", "k":
		if c.curseur > 0 {
			c.curseur--
		}
		return c, nil

	case "down", "ctrl+n", "j":
		if c.curseur < len(c.plates)-1 {
			c.curseur++
		}
		return c, nil

	case "enter":
		li := c.courante()
		if li == nil {
			return c, nil
		}
		c.edition = true
		c.idxChoix = indexDe(li.Choix, brut(li.Valeur))

		// Liste FERMÉE : la valeur se prend dans la liste. Ouvrir un champ libre inviterait
		// à écrire ce qui sera refusé — « francais » pour la langue, par exemple — sans
		// jamais dire pourquoi.
		if li.Ferme && len(li.Choix) > 0 {
			c.choix = true
			return c, nil
		}
		c.choix = false
		c.input.SetValue(brut(li.Valeur))
		c.input.CursorEnd()
		c.dimensionnerChamp()
		c.input.Focus()
		return c, textinput.Blink

	// Espace bascule un booléen sur place. C'est la raison d'être des deux modes : en
	// navigation, les touches simples sont libres, et régler un booléen ne devrait pas
	// demander d'ouvrir un champ pour y taper un chiffre puis valider.
	case " ", "space":
		if li := c.courante(); li != nil && li.Type == LigneBooleen {
			v := "0"
			if !vrai(li.Valeur) {
				v = "1"
			}
			c.poser(li, v)
		}
		return c, nil

	// « r » comme remise : la ligne reprend sa valeur par défaut, donc disparaît du
	// fichier. Distinct d'une valeur vide, qui est un choix délibéré.
	case "r":
		if li := c.courante(); li != nil {
			c.memoriser(li)
			// Retraits est un ensemble. Rien à l'écran ne distingue une ligne remise
			// d'une ligne remise deux fois, donc la double frappe est ordinaire ; un
			// doublon rendrait la clé à la fois posée et retirée dans le fichier, et
			// survivrait à autant d'annulations qu'il y a eu de remises.
			if !contientCle(c.Retraits, li.Cle) {
				c.Retraits = append(c.Retraits, li.Cle)
			}
			delete(c.Modifs, li.Cle)
			li.Valeur = "—"
			li.Provenance = i18n.T("cfg.from_default")
			li.ParDefaut = true
		}
		return c, nil

	// « u » comme undo : le dernier geste se défait, et lui seul. esc abandonne toute la
	// session ; entre les deux il n'y avait rien, et « r » frappé sur la mauvaise ligne
	// ne laissait que le dégât ou la perte du reste.
	case "u":
		c.annuler()
		return c, nil
	}
	return c, nil
}

// memoriser empile l'état d'une ligne avant qu'on la change. Appelée par les deux gestes
// qui modifient — poser() et la remise — donc par les trois touches qui y mènent.
func (c *Configuration) memoriser(li *LigneConfig) {
	g := geste{cle: li.Cle, valeur: li.Valeur, provenance: li.Provenance, parDefaut: li.ParDefaut}
	g.modif, g.avaitModif = c.Modifs[li.Cle]
	g.retrait = contientCle(c.Retraits, li.Cle)
	c.histoire = append(c.histoire, g)
}

// contientCle dit si la tranche porte cette clé.
func contientCle(cles []string, cle string) bool {
	for _, c := range cles {
		if c == cle {
			return true
		}
	}
	return false
}

// ligneParCle rend l'index plat de la ligne portant cette clé, ou -1.
func (c *Configuration) ligneParCle(cle string) int {
	for n, i := range c.plates {
		if c.groupes[i.groupe].Lignes[i.ligne].Cle == cle {
			return n
		}
	}
	return -1
}

// annuler défait le dernier geste, et lui seul. Le curseur va sur la ligne rendue : une
// annulation qu'on ne voit pas est une annulation dont on doute.
func (c *Configuration) annuler() {
	if len(c.histoire) == 0 {
		return
	}
	g := c.histoire[len(c.histoire)-1]
	c.histoire = c.histoire[:len(c.histoire)-1]

	n := c.ligneParCle(g.cle)
	if n < 0 {
		// Les groupes sont fixes, donc le cas ne se produit pas ; l'écran ne doit pas
		// paniquer pour autant.
		return
	}
	c.curseur = n
	li := c.courante()
	li.Valeur, li.Provenance, li.ParDefaut = g.valeur, g.provenance, g.parDefaut

	if g.avaitModif {
		c.Modifs[g.cle] = g.modif
	} else {
		delete(c.Modifs, g.cle)
	}
	c.Retraits = sansCle(c.Retraits, g.cle)
	if g.retrait {
		c.Retraits = append(c.Retraits, g.cle)
	}
}

// sansCle rend la tranche privée d'une clé — de TOUTES ses occurrences. poser() faisait ce
// retrait à la main et n'en enlevait qu'une : il suffisait alors qu'un doublon existe pour
// qu'une ligne reste à la fois posée et retirée. Retraits est désormais tenu sans doublon,
// et cette fonction ne dépend plus de cette promesse pour être correcte.
func sansCle(cles []string, cle string) []string {
	garde := cles[:0]
	for _, c := range cles {
		if c != cle {
			garde = append(garde, c)
		}
	}
	return garde
}

// poser inscrit une valeur choisie : même geste pour l'édition et pour la bascule à
// l'espace, donc un seul endroit où se tromper.
func (c *Configuration) poser(li *LigneConfig, v string) {
	c.memoriser(li)
	c.Modifs[li.Cle] = v
	// Une modification retire la ligne des remises : le dernier geste gagne.
	c.Retraits = sansCle(c.Retraits, li.Cle)
	li.Valeur = v
	if v == "" {
		li.Valeur = "—"
	}
	li.Provenance = i18n.T("cfg.from_file")
	li.ParDefaut = false
}

// vrai lit un booléen de configuration. « 1 » est la forme écrite dans le fichier ; les
// autres sont acceptées parce qu'un humain les tape.
// affiche rend une valeur telle qu'on la montre : le vide se voit, sinon la ligne aurait
// l'air tronquée.
func affiche(v string) string {
	if v == "" {
		return "—"
	}
	return v
}

// brut fait l'inverse : « — » est ce que l'écran MONTRE d'une valeur vide, pas ce qu'il
// faut chercher dans les choix ni réinjecter dans un champ de saisie. Les confondre mettait
// littéralement « — » dans le champ au moment d'éditer une valeur absente.
func brut(v string) string {
	if v == "—" {
		return ""
	}
	return v
}

func indexDe(choix []string, v string) int {
	for i, c := range choix {
		if c == v {
			return i
		}
	}
	return 0
}

func choixA(choix []string, i int, repli string) string {
	if i < 0 || i >= len(choix) {
		return repli
	}
	return choix[i]
}

func vrai(v string) bool {
	switch v {
	case "1", "true", "on", "yes", "oui":
		return true
	}
	return false
}

func (c Configuration) editer(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	li := c.courante()

	switch msg.String() {
	case "esc", "ctrl+g":
		c.edition, c.choix = false, false
		c.input.Blur()
		return c, nil

	case "enter":
		if li != nil {
			if c.choix {
				c.poser(li, choixA(li.Choix, c.idxChoix, brut(li.Valeur)))
			} else {
				c.poser(li, c.input.Value())
			}
		}
		c.edition, c.choix = false, false
		c.input.Blur()
		return c, nil
	}

	// Parcourir les propositions. Les mêmes touches dans les deux modes, et c'est ce qui
	// rend le geste apprenable : dans une liste fermée elles CHOISISSENT, dans un combo
	// elles remplissent le champ — qu'on reste libre de corriger ensuite.
	if li != nil && len(li.Choix) > 0 {
		var pas int
		switch msg.String() {
		case "left", "shift+tab":
			pas = -1
		case "right", "tab":
			pas = 1
		}
		if pas != 0 {
			c.idxChoix = (c.idxChoix + pas + len(li.Choix)) % len(li.Choix)
			if !c.choix {
				c.input.SetValue(li.Choix[c.idxChoix])
				c.input.CursorEnd()
			}
			return c, nil
		}
	}

	// Liste fermée : rien d'autre ne s'écrit. Laisser filer les frappes vers un champ que
	// l'écran n'affiche pas donnerait une saisie invisible.
	if c.choix {
		return c, nil
	}

	var cmd tea.Cmd
	c.input, cmd = c.input.Update(msg)
	return c, cmd
}

func (c Configuration) View() string {
	if c.quitting {
		return ""
	}

	l := c.largeurUtile()
	var b strings.Builder
	b.WriteString(titleStyle.Render(caler(i18n.T("cfg.title"), l)) + "\n")
	b.WriteString(base.Render(caler("", l)) + "\n")

	plate := 0
	for _, gr := range c.groupes {
		b.WriteString(base.Foreground(accent).Bold(true).Render(caler(gr.Titre, l)) + "\n")
		if gr.Note != "" {
			b.WriteString(filterHint.Render(caler("  "+gr.Note, l)) + "\n")
		}
		for _, li := range gr.Lignes {
			courante := !li.Fige && plate == c.curseur
			b.WriteString(c.ligne(li, courante, l) + "\n")
			if courante && c.edition {
				for _, aide := range c.panneauAide(li, l) {
					b.WriteString(aide + "\n")
				}
			}
			if !li.Fige {
				plate++
			}
		}
		// Séparation REMPLIE, et non un simple saut de ligne : le fond des lignes vient de
		// `base`, donc une ligne vide non calée perce le panneau d'un trou de la couleur du
		// terminal. Le bloc se lit alors comme des rangées flottantes plutôt que comme un
		// panneau continu.
		b.WriteString(base.Render(caler("", l)) + "\n")
	}

	b.WriteString(c.pied())
	return b.String()
}

// Largeurs des colonnes, espace de séparation compris. Communes à tous les groupes, donc
// les valeurs et les provenances s'alignent d'un groupe à l'autre — c'est ce qui fait lire
// le bloc comme un tableau. colValeur est un minimum (cf. colonneValeur) ; la provenance a
// la largeur de la plus longue (cf. Configuration.colProv) — « [environnement] » débordait
// d'une colonne taillée pour « [défaut] ».
const (
	colNom    = 24
	colValeur = 22
	ecart     = 2 // ce qui sépare toujours deux colonnes
)

func largeurProv(prov string) int { return lipgloss.Width("["+prov+"]") + ecart }

// colonneValeur donne la largeur de la colonne des valeurs : celle de la plus longue, dans
// la limite de ce que les descriptions laissent libre. Une valeur longue ne se tronque donc
// que faute de place, et jamais au prix de sa provenance ou de sa description.
func (c Configuration) colonneValeur() int {
	voulue, desc := colValeur, 0
	for _, gr := range c.groupes {
		for _, li := range gr.Lignes {
			if li.Description == "" {
				continue // sans rien à sa droite, elle a la place qu'elle veut (cf. ligne)
			}
			voulue = max(voulue, lipgloss.Width(valeurAffichee(li))+ecart)
			desc = max(desc, lipgloss.Width(li.Description))
		}
	}
	if c.largeur > 0 {
		voulue = min(voulue, c.largeur-colNom-c.colProv-desc)
	}
	return max(voulue, colValeur)
}

// dimensionnerChamp borne le champ de saisie à sa colonne : au-delà, il défile. Sans
// borne, il afficherait toute la valeur et pousserait le curseur hors de l'écran.
func (c *Configuration) dimensionnerChamp() {
	c.input.Width = c.colonneValeur() - ecart - 1 // le curseur occupe une colonne de plus
	// Le champ ne recalcule son défilement que lorsque le curseur bouge.
	c.input.SetCursor(c.input.Position())
}

// largeurUtile donne la largeur COMMUNE à toutes les lignes.
//
// Elle n'est pas cosmétique. Les styles de cet écran portent un fond (cf. base) : sans
// calage, le fond de chaque ligne s'arrête où finit son texte, et le bloc a des bords
// droits en dents de scie. C'est ce qui donnait à l'écran son aspect inachevé.
func (c Configuration) largeurUtile() int {
	utile := 0
	val := c.colonneValeur()
	for _, gr := range c.groupes {
		utile = max(utile, lipgloss.Width(gr.Titre))
		for _, li := range gr.Lignes {
			v := val
			if li.Description == "" {
				v = max(v, lipgloss.Width(valeurAffichee(li))+ecart)
			}
			utile = max(utile, colNom+v+c.colProv+lipgloss.Width(li.Description))
		}
	}
	// Le terminal a le dernier mot : déborder replierait chaque ligne en deux.
	if c.largeur > 0 {
		utile = min(utile, c.largeur)
	}
	return utile
}

// cellule rend un texte dans sa colonne : tronqué à `limite`, calé à `largeur`, et toujours
// suivi de l'écart qui le sépare de la colonne suivante.
func cellule(s string, largeur, limite int) string {
	return caler(tronquer(s, limite-ecart)+strings.Repeat(" ", ecart), largeur)
}

// caler complète s jusqu'à n colonnes.
//
// lipgloss.Width et non len : la valeur en cours d'édition porte des séquences ANSI, et les
// libellés portent des accents — len compterait les unes et les autres comme des colonnes,
// et le calage serait faux là où il compte le plus.
func caler(s string, n int) string {
	if l := lipgloss.Width(s); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s
}

// valeurAffichee : un booléen se montre coché, pas en « 0 » ou « 1 ».
//
// Le glyphe se lit d'un coup d'œil, ne demande aucune traduction, et dit du même coup que
// la ligne se bascule — ce qu'un chiffre ne disait pas.
func valeurAffichee(li LigneConfig) string {
	if li.Type != LigneBooleen {
		return li.Valeur
	}
	if vrai(li.Valeur) {
		return "[✓]"
	}
	return "[ ]"
}

// panneauAide rend les lignes d'assistance montrées SOUS la ligne en cours de saisie.
//
// Sous la ligne et non ailleurs : l'aide sert au moment où l'on tape, et un encart posé en
// pied de l'écran obligerait l'œil à faire l'aller-retour à chaque frappe. Elle n'apparaît
// que pendant la saisie, donc elle ne coûte rien au reste du temps.
func (c Configuration) panneauAide(li LigneConfig, largeur int) []string {
	var out []string
	marge := strings.Repeat(" ", colNom)

	if len(li.Choix) > 0 {
		var rendu, brutLigne strings.Builder
		rendu.WriteString(base.Render(marge))
		brutLigne.WriteString(marge)
		for i, v := range li.Choix {
			t := " " + affiche(v) + " "
			brutLigne.WriteString(t)
			if i == c.idxChoix {
				rendu.WriteString(configSelStyle.Render(t))
			} else {
				rendu.WriteString(base.Foreground(ink).Render(t))
			}
		}
		// Ce que les touches font ici, dit à l'endroit où on les cherche — et avec le MÊME
		// mot que le pied. Une liste fermée « se choisit » ; un combo « se propose », et
		// c'est là qu'il faut dire qu'on peut aussi écrire.
		note := "   " + i18n.T("cfg.choose")
		if !li.Ferme {
			note = "   " + i18n.T("cfg.suggest") + " · " + i18n.T("cfg.free")
		}
		brutLigne.WriteString(note)
		rendu.WriteString(hintStyle.Render(note))
		rendu.WriteString(base.Render(caler("", largeur-lipgloss.Width(brutLigne.String()))))
		out = append(out, rendu.String())
	}

	if li.Aide != "" {
		out = append(out, filterHint.Render(caler(marge+tronquer(li.Aide, largeur-colNom), largeur)))
	}
	return out
}

func (c Configuration) ligne(li LigneConfig, courante bool, largeur int) string {
	colVal := c.colonneValeur()
	limite := colVal
	if li.Description == "" {
		// Rien à protéger à droite que la provenance. Les lignes figées sont dans ce cas,
		// et comme elles ne s'éditent pas, rien ne montrerait la fin de leur valeur.
		limite = max(colVal, largeur-colNom-c.colProv)
	}
	val := cellule(valeurAffichee(li), colVal, limite)
	if courante && c.edition {
		if c.choix {
			// Les chevrons disent « ça se parcourt » là où un champ dirait « ça se tape ».
			val = cellule("‹ "+affiche(choixA(li.Choix, c.idxChoix, brut(li.Valeur)))+" ›", colVal, limite)
		} else {
			// Le champ se borne lui-même à la colonne (cf. dimensionnerChamp) : il porte des
			// séquences ANSI, que tronquer couperait.
			val = caler(c.input.View(), colVal)
		}
	}

	nom := cellule("  "+li.Env, colNom, colNom)
	prov := caler("["+li.Provenance+"]", c.colProv)
	// tronquer AVANT de caler, sans quoi une description plus longue que la place restante
	// déborde la largeur commune et ramène les bords en dents de scie qu'on vient de
	// supprimer — caler complète, il ne raccourcit pas. C'est le test de largeur qui l'a
	// montré, pas la relecture.
	reste := max(0, largeur-lipgloss.Width(nom+val+prov))
	desc := caler(tronquer(li.Description, reste), reste)

	// La ligne courante et les lignes figées se rendent d'un seul tenant : un fond découpé
	// en segments de couleurs différentes se lirait comme trois cellules côte à côte, pas
	// comme une ligne choisie.
	if li.Fige {
		return base.Foreground(muted).Render(clip(nom+val+prov+desc, largeur))
	}
	if courante {
		// Sans largeur fixe dans le style : ici, c'est l'écran qui donne la largeur.
		return configSelStyle.Render(clip(nom+val+prov+desc, largeur))
	}

	// Hors sélection, les trois colonnes n'ont pas le même poids. Le nom et la valeur
	// portent l'information ; la provenance par défaut et la description ne sont là que si
	// on les cherche. Estomper ce qui est au défaut est ce qui fait ressortir les réglages
	// réellement posés — ils sont une poignée, et se noyaient dans autant de mentions de
	// même intensité.
	styleProv := base.Foreground(muted)
	if !li.ParDefaut {
		styleProv = base.Foreground(accent)
	}
	return clip(nameStyle.Render(nom+val)+styleProv.Render(prov)+hintStyle.Render(desc), largeur)
}

func (c Configuration) pied() string {
	var keys []Key
	if c.edition {
		keys = []Key{}
		// Annoncer le parcours seulement là où il existe : promettre des propositions
		// devant un champ qui n'en a pas serait pire que se taire.
		if li := c.courante(); li != nil && len(li.Choix) > 0 {
			libelle := i18n.T("cfg.suggest")
			if li.Ferme {
				libelle = i18n.T("cfg.choose")
			}
			keys = append(keys, Key{"←→", libelle})
		}
		keys = append(keys,
			Key{"↵", i18n.T("table.confirm")},
			Key{"esc", i18n.T("popup.cancel")},
		)
	} else {
		keys = []Key{
			{"↵", i18n.T("cfg.edit")},
		}
		// L'espace n'est annoncé que sur une ligne où il fait quelque chose : promettre une
		// bascule devant un champ de texte serait pire que se taire.
		if li := c.courante(); li != nil && li.Type == LigneBooleen {
			keys = append(keys, Key{"espace", i18n.T("cfg.toggle")})
		}
		keys = append(keys, Key{"r", i18n.T("cfg.reset")})
		// « u » n'est annoncé que s'il a quelque chose à défaire, comme l'espace ne
		// s'annonce que sur une ligne qui bascule : promettre une annulation devant une
		// pile vide serait pire que se taire.
		if len(c.histoire) > 0 {
			keys = append(keys, Key{"u", i18n.T("cfg.undo")})
		}
		keys = append(keys,
			Key{"↑↓", i18n.T("popup.navigate")},
			Key{"esc", i18n.T("cfg.quit_discard")},
			Key{"q", i18n.T("cfg.quit_save")},
		)
	}

	// Le pied se replie entre deux touches plutôt que de se couper : Bubble Tea tronque en
	// silence une ligne plus large que le terminal, et c'est la touche qui enregistre —
	// la dernière — qui disparaissait.
	const separateur = "   "
	var lignes []string
	var ligne string
	for _, k := range keys {
		touche := keyStyle.Render(k.Key) + hintStyle.Render(" "+k.Label)
		suite := touche
		if ligne != "" {
			suite = ligne + hintStyle.Render(separateur) + touche
		}
		if ligne != "" && c.largeur > 0 && lipgloss.Width(suite) > c.largeur {
			lignes = append(lignes, ligne)
			suite = touche
		}
		ligne = suite
	}
	lignes = append(lignes, ligne)

	// Replié, il se cale comme le reste de l'écran : deux lignes de longueurs différentes
	// laisseraient un bord droit en escalier.
	if len(lignes) > 1 {
		l := c.largeurUtile()
		for i, s := range lignes {
			lignes[i] = s + hintStyle.Render(strings.Repeat(" ", max(0, l-lipgloss.Width(s))))
		}
	}
	return strings.Join(lignes, "\n")
}
