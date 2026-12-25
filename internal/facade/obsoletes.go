package facade

import (
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Les teintes du tableau d'`outdated`. Il s'imprime sur le fond du terminal, pas sur le
// panneau du popup : ce sont donc celles du thème « terminal » (cf. ui/theme.go) — Faint
// pour le secondaire, l'index 2 pour le vert —, que le thème de l'utilisateur définit.
var (
	estompe = lipgloss.NewStyle().Faint(true)
	change  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
)

// FormaterObsoletes rend le tableau d'`outdated` pour un terminal en couleur : ce qui change
// d'une version à l'autre ressort, le reste s'efface, et un total suit, avec la commande qui
// met tout à jour (tue si elle est vide).
//
// À n'employer que vers un terminal : ailleurs, un script lit cette sortie, et c'est
// Formater qui la lui doit, octet pour octet.
func FormaterObsoletes(rows []pm.Package, commande string) string {
	entete, cellules := Colonnes(rows)
	actuel := slices.Index(entete, i18n.T("table.current"))
	dispo := slices.Index(entete, i18n.T("table.available"))

	total := i18n.T("outdated.total_one")
	if len(rows) > 1 {
		total = i18n.Tf("outdated.total", len(rows))
	}
	if commande != "" {
		total = estompe.Render(total+" · ") + commande
	} else {
		total = estompe.Render(total)
	}

	return alignerAvec(append([][]string{entete}, cellules...), func(ligne, col int, cell string) string {
		switch {
		case cell == "":
			return ""
		case ligne == 0 || col == actuel:
			return estompe.Render(cell)
		case col == dispo:
			i := debutDuChangement(rows[ligne-1].Version, cell)
			if i == len(cell) {
				return cell
			}
			return cell[:i] + change.Render(cell[i:])
		}
		return cell
	}) + "\n" + total + "\n"
}

// debutDuChangement rend la position, en octets, du premier segment d'`apres` qui diffère de
// celui d'`avant` ; len(apres) si rien n'y est nouveau. Un segment est une suite de lettres
// et de chiffres : la coupure ne tombe jamais au milieu d'un nombre.
//
// Rien n'est comparé en grandeur : savoir laquelle des deux versions est la plus récente
// demanderait les règles de chaque gestionnaire, et c'est lui qui a déjà tranché.
func debutDuChangement(avant, apres string) int {
	// « < 1.2.3 » chez winget : ce qui précède le premier segment n'est pas de la version.
	_, avant = separateur(avant)
	_, reste := separateur(apres)
	sep, sepAvant := "", ""
	for reste != "" {
		seg, suite := segment(reste)
		segAvant, suiteAvant := segment(avant)
		if seg != segAvant || sep != sepAvant {
			return len(apres) - len(reste)
		}
		sep, reste = separateur(suite)
		sepAvant, avant = separateur(suiteAvant)
	}
	return len(apres)
}

// segment et separateur coupent une version à la fin de ce qui la commence : une suite de
// lettres et de chiffres pour l'un, tout le reste pour l'autre.
func segment(v string) (tete, suite string) {
	return couper(v, func(r rune) bool { return !alphanumerique(r) })
}
func separateur(v string) (tete, suite string) { return couper(v, alphanumerique) }

func couper(v string, fin func(rune) bool) (tete, suite string) {
	i := strings.IndexFunc(v, fin)
	if i < 0 {
		return v, ""
	}
	return v[:i], v[i:]
}

func alphanumerique(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// CommandeDeMiseAJour rend la ligne qui met à jour ce que `outdated` vient de lister, ou ""
// s'il n'y en a pas une qui le fasse (cf. commandeDeMiseAJour).
func CommandeDeMiseAJour(rows []pm.Package, args []string, forcePM string) string {
	_, _, capables, err := ResoudreVerbe([]string{"upgrade"})
	if err != nil {
		return ""
	}
	return commandeDeMiseAJour(rows, args, forcePM, capables)
}

// commandeDeMiseAJour ne propose `jg upgrade` que si la commande tient la promesse du total.
// Trois cas l'écartent : la liste a été restreinte par un argument (`outdated --cask`), que
// `upgrade` ne reprendrait pas ; l'un des gestionnaires qu'elle lancerait prend un nom à la
// fois sans dire ce qu'il fait sans nom (un plugin qui déclare « {arg} ») ; ou l'un de ceux
// qui ont des mises à jour ne sait pas les faire, et elle n'en dirait rien.
func commandeDeMiseAJour(rows []pm.Package, args []string, forcePM string, capables []pm.Manager) string {
	mgrs, err := filtrerParPM(capables, forcePM)
	if err != nil || len(mgrs) == 0 || len(args) > 0 {
		return ""
	}
	for _, m := range mgrs {
		b, ok := m.(pm.Bindings)
		if !ok {
			return ""
		}
		if l := b.Verbs()["upgrade"]; l.SansNom == nil && slices.Contains(l.Native, pm.MarqueurUn) {
			return ""
		}
	}
	for _, r := range rows {
		if trouverCmd(mgrs, r.PM) == nil {
			return ""
		}
	}
	if forcePM != "" {
		return "jg upgrade --pm " + forcePM
	}
	return "jg upgrade"
}
