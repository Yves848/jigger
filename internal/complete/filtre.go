package complete

import (
	"regexp"
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Filtre décide si un **nom de paquet** correspond au mot en cours de saisie. Trois modes,
// choisis par l'appelant : préfixe — le comportement historique du popup —, expression
// rationnelle, ou « contient » (cf. CompletePartout).
//
// Il ne s'applique qu'aux noms de paquets. Les verbes, les sous-commandes et les options
// gardent leur filtre par préfixe : ce sont des vocabulaires de quelques dizaines
// d'entrées, où une expression rationnelle n'apprendrait rien et surprendrait.
type Filtre struct {
	brut   string         // mot saisi, tel quel
	mot    string         // le même, en minuscules
	re     *regexp.Regexp // non nil en mode regex, si le motif compile
	Regex  bool           // mode demandé
	Vide   bool           // le mot est vide : tout correspond
	Fautif bool           // mode regex, et le motif ne compile pas

	// Partout retient les noms qui contiennent le mot, et non plus ceux qui commencent par
	// lui. Le mot reste un texte : un point n'y vaut qu'un point.
	Partout bool
}

// NouveauFiltre prépare le filtre une fois pour toutes, avant de balayer le catalogue :
// compiler l'expression à chaque nom coûterait le budget de la frappe (16 000 entrées
// côté winget).
func NouveauFiltre(mot string, regex bool) Filtre {
	bas := strings.ToLower(mot)
	f := Filtre{brut: mot, mot: bas, Regex: regex, Vide: bas == ""}
	if regex && !f.Vide {
		// (?i) : la casse est ignorée, comme en mode préfixe. Basculer de mode ne doit
		// pas changer discrètement la sensibilité à la casse.
		re, err := regexp.Compile("(?i)" + mot)
		if err != nil {
			f.Fautif = true
		} else {
			f.re = re
		}
	}
	return f
}

// Correspond dit si le nom est retenu.
//
// Un motif fautif ne retient rien : le cadre affichera « aucun candidat » plutôt que le
// catalogue entier. C'est l'inverse du choix fait dans le sélecteur plein écran, et c'est
// délibéré — ici, le motif est le mot de la ligne de commande, et montrer 16 000 entrées
// parce qu'une parenthèse manque serait une avalanche, pas une aide.
func (f Filtre) Correspond(nom string) bool {
	switch {
	case f.Vide:
		return true
	case f.Fautif:
		return false
	case f.re != nil:
		return f.re.MatchString(nom)
	case f.Partout:
		return strings.Contains(strings.ToLower(nom), f.mot)
	default:
		return strings.HasPrefix(strings.ToLower(nom), f.mot)
	}
}

// Trouve rend la partie du nom que le filtre a reconnue, en octets ; vide s'il n'y en a pas.
func (f Filtre) Trouve(nom string) (debut, fin int) {
	if f.Vide || !f.Correspond(nom) {
		return 0, 0
	}
	if f.re != nil {
		partie := f.re.FindStringIndex(nom)
		return partie[0], partie[1]
	}
	bas := strings.ToLower(nom)
	if len(bas) != len(nom) {
		return 0, 0 // une lettre change de taille avec sa casse : les positions ne valent plus
	}
	debut = strings.Index(bas, f.mot)
	return debut, debut + len(f.mot)
}

// recherche dit à un gestionnaire quelle partie de son catalogue ce filtre regardera. Un
// préfixe s'y trouve directement ; une expression rationnelle oblige à voir chaque nom.
func (f Filtre) recherche(seulInstalles bool) pm.Recherche {
	r := pm.Recherche{Installes: seulInstalles, Mot: f.brut}
	switch {
	case f.Vide:
	case f.Regex:
		r.Garde = f.Correspond
	case f.Partout:
		r.Contient = f.brut
	default:
		r.Debut = f.brut
	}
	return r
}
