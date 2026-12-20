package ui

import "github.com/muesli/termenv"

// Les thèmes du popup : les valeurs du réglage `theme` (JIGGER_THEME), déclaré dans
// internal/config.
//
//   - ThemeJigger, le défaut : panneau sombre et palette propre (teal, ambre, violet).
//     C'est la garantie de lisibilité des couleurs figées : elles ont été mesurées contre
//     ce fond-là, et le fond voyage avec elles, quel que soit le thème du terminal.
//   - ThemeTerminal : les couleurs du thème de l'utilisateur, clair compris (#201). Pas de
//     fond de panneau, texte à la couleur par défaut, Faint pour le secondaire, et des
//     index de sens (3 jaune ◆, 5 magenta ▣, 2 vert ●, 6 cyan) que le thème définit.
const (
	ThemeJigger   = "jigger"
	ThemeTerminal = "terminal"
)

// Profil rend le profil de couleur à appliquer pour un thème, d'après ce que le terminal
// sait faire.
//
// Le thème « terminal » n'a pas de palette à lui : c'est celle que le profil 16 couleurs
// sert déjà (les champs ANSI de chaque CompleteColor, cf. picker.go), et qu'on sert alors
// quel que soit le terminal. Plafonner le profil à ANSI y suffit — et c'est ce qui garde
// une seule palette à entretenir, et un seul rendu par profil effectif : `estompe`, qui
// interroge le profil, suit ainsi le thème sans le connaître.
//
// Le plafond ne relève jamais un profil : sans couleur (NO_COLOR, TERM=dumb), le thème
// « terminal » n'en rajoute pas. Toute autre valeur que ThemeTerminal laisse le profil tel
// quel — c'est le défaut, et il ne doit pas bouger d'un octet (tests/render-golden.sh).
func Profil(theme string, terminal termenv.Profile) termenv.Profile {
	// termenv ordonne ses profils du plus riche au plus pauvre : TrueColor < ANSI256 <
	// ANSI < Ascii.
	if theme == ThemeTerminal && terminal < termenv.ANSI {
		return termenv.ANSI
	}
	return terminal
}
