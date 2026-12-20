package ui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// sgr capture les paramètres de chaque séquence SGR (ESC [ … m).
var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// paramsSGR rend les paramètres de toutes les séquences SGR d'un rendu.
func paramsSGR(s string) [][]int {
	var out [][]int
	for _, m := range sgr.FindAllStringSubmatch(s, -1) {
		var ps []int
		for _, p := range strings.Split(m[1], ";") {
			if n, err := strconv.Atoi(p); err == nil {
				ps = append(ps, n)
			}
		}
		out = append(out, ps)
	}
	return out
}

// sgrAvant rend les paramètres de la dernière séquence SGR qui précède la première
// occurrence de `motif` dans `ligne` — c'est-à-dire le style du segment qui le porte,
// lipgloss refermant chaque segment par un reset.
func sgrAvant(ligne, motif string) []int {
	i := strings.Index(ligne, motif)
	if i < 0 {
		return nil
	}
	ps := paramsSGR(ligne[:i])
	if len(ps) == 0 {
		return nil
	}
	return ps[len(ps)-1]
}

// attribut dit si l'attribut SGR `v` (1 gras, 2 estompé, 36 cyan…) est posé par la
// séquence `ps`. Les couleurs étendues sont sautées : le « 2 » de 38;2;r;g;b est le mode
// 24 bits, pas l'attribut Faint — un test naïf y voyait du Faint partout, et passait sur
// un rendu qui n'en avait aucun.
func attribut(ps []int, v int) bool {
	for i := 0; i < len(ps); i++ {
		switch {
		case (ps[i] == 38 || ps[i] == 48 || ps[i] == 58) && i+1 < len(ps) && ps[i+1] == 5:
			i += 2
		case (ps[i] == 38 || ps[i] == 48 || ps[i] == 58) && i+1 < len(ps) && ps[i+1] == 2:
			i += 4
		case ps[i] == v:
			return true
		}
	}
	return false
}

// ligneDe rend la ligne du rendu qui contient `motif`.
// Le motif doit être propre à une ligne de candidat : « install » se trouve d'abord dans
// le titre « brew install », où il n'y a ni puce ni marqueur — un test qui l'y cherchait
// tombait pour une mauvaise raison. D'où le refus d'un motif ambigu.
func ligneDe(rendu, motif string) string {
	var trouvees []string
	for _, l := range strings.Split(rendu, "\n") {
		if strings.Contains(visible(l), motif) {
			trouvees = append(trouvees, l)
		}
	}
	if len(trouvees) != 1 {
		panic("motif « " + motif + " » : " + strconv.Itoa(len(trouvees)) + " lignes, attendu une seule")
	}
	return trouvees[0]
}

// Un cadre qui exerce toute la palette : les deux classes de paquets, une sous-commande
// (puce), un paquet installé avec sa version, et une ligne courante.
func cadreEssai(focus bool) Frame {
	return Frame{
		Title: "brew install",
		Items: []complete.Item{
			{Name: "upgrade", Badge: ""},
			{Name: "git", Badge: pm.BadgeFormula, Installed: true, Version: "2.55.0"},
			{Name: "firefox", Badge: pm.BadgeCask},
			{Name: "gh", Badge: pm.BadgeFormula, Installed: true, Version: "2.62.0"},
		},
		Sel:     2,
		Rows:    8,
		Focused: focus,
		Keys:    []Key{{"⇥", "insérer"}, {"^G", "fermer"}},
	}
}

// Le thème « terminal » rend le popup au thème de l'utilisateur, quel que soit ce que le
// terminal sait faire (#201) : aucun fond posé — ni panneau, ni bande —, et aucune
// couleur figée. Les seules couleurs émises sont des index 0–15, que le thème définit ;
// sur un thème clair, plus de pavé sombre à chaque frappe.
func TestThemeTerminalNImposeNiFondNiCouleurFigee(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)

	for _, terminal := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.ANSI} {
		lipgloss.SetColorProfile(Profil(ThemeTerminal, terminal))
		for _, focus := range []bool{false, true} {
			rendu := cadreEssai(focus).Render()
			for _, ps := range paramsSGR(rendu) {
				for i, p := range ps {
					switch {
					case p == 38 || p == 48:
						t.Fatalf("profil %v, focus=%v : couleur figée (SGR %v)\n%s", terminal, focus, ps, rendu)
					case (p >= 40 && p <= 47) || (p >= 100 && p <= 107):
						t.Fatalf("profil %v, focus=%v : fond imposé (SGR %v, paramètre %d)\n%s",
							terminal, focus, ps, i, rendu)
					}
				}
			}
		}
	}
}

// Le défaut ne bouge pas : le thème « jigger » garde le panneau sombre, garantie de
// lisibilité de ses couleurs figées, et laisse le profil du terminal tel quel. Le banc
// tests/render-golden.sh en est la preuve à l'octet ; ce test-ci en garde le principe.
func TestThemeJiggerGardeLeProfilDuTerminal(t *testing.T) {
	for _, theme := range []string{ThemeJigger, "", "inconnu"} {
		for _, p := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.ANSI, termenv.Ascii} {
			if got := Profil(theme, p); got != p {
				t.Errorf("thème %q, profil %v → %v : le défaut ne doit rien changer", theme, p, got)
			}
		}
	}
}

// Sans couleur (NO_COLOR, TERM=dumb), le thème « terminal » ne rajoute pas de couleur :
// il ne fait que retirer celles de jigger.
func TestThemeTerminalRespecteLAbsenceDeCouleur(t *testing.T) {
	if got := Profil(ThemeTerminal, termenv.Ascii); got != termenv.Ascii {
		t.Fatalf("thème terminal sans couleur → %v, attendu Ascii", got)
	}
}

// Le secondaire suit le thème, pas le seul profil détecté : sous le thème « terminal »
// d'un terminal 24 bits, la version d'un paquet installé est estompée (Faint), comme en
// 16 couleurs — c'est la seule hiérarchie qui marche sur un thème clair comme sombre.
func TestThemeTerminalEstompeLeSecondaire(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(Profil(ThemeTerminal, termenv.TrueColor))

	rendu := cadreEssai(false).Render()
	if ps := sgrAvant(ligneDe(rendu, "git"), "2.55.0"); !attribut(ps, 2) {
		t.Errorf("version d'une ligne ordinaire : SGR %v, attendu Faint (2)\n%s", ps, rendu)
	}
}

// Sans bande, le focus doit encore se voir (#201, première question) : c'est le seul
// indice qui dit où ira la prochaine flèche. Le thème « terminal » ne pose aucun fond ; le
// marqueur ▌, qui désigne déjà la ligne courante, porte alors l'état — éteint (Faint) au
// repos, allumé (cyan) au focus, avec le nom en gras. Ce sont des attributs, pas des
// teintes : ils marchent sur un thème clair comme sur un sombre.
func TestThemeTerminalLeFocusSeVoitSansBande(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(Profil(ThemeTerminal, termenv.TrueColor))

	repos := ligneDe(cadreEssai(false).Render(), "firefox")
	if ps := sgrAvant(repos, "▌"); !attribut(ps, 2) || attribut(ps, 36) {
		t.Errorf("au repos, le marqueur doit être éteint (Faint, sans cyan) : SGR %v\n%q", ps, repos)
	}
	if ps := sgrAvant(repos, "firefox"); attribut(ps, 1) {
		t.Errorf("au repos, le nom ne doit pas être en gras : SGR %v", ps)
	}

	actif := ligneDe(cadreEssai(true).Render(), "firefox")
	if ps := sgrAvant(actif, "▌"); !attribut(ps, 36) || attribut(ps, 2) {
		t.Errorf("au focus, le marqueur doit être allumé (cyan, sans Faint) : SGR %v\n%q", ps, actif)
	}
	if ps := sgrAvant(actif, "firefox"); !attribut(ps, 1) {
		t.Errorf("au focus, le nom doit être en gras : SGR %v", ps)
	}
}

// La puce des sous-commandes et des options est « discrète » par construction (cf.
// glyphe) : sous le thème « terminal », discrète veut dire estompée, sans quoi elle
// s'affiche aussi fort que le nom qu'elle précède.
func TestThemeTerminalEstompeLaPuce(t *testing.T) {
	defer lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetColorProfile(Profil(ThemeTerminal, termenv.TrueColor))

	ligne := ligneDe(cadreEssai(false).Render(), "upgrade")
	if ps := sgrAvant(ligne, "•"); !attribut(ps, 2) {
		t.Errorf("puce d'une sous-commande : SGR %v, attendu Faint (2)\n%q", ps, ligne)
	}
}
