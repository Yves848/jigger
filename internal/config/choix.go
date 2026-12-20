package config

import (
	"os"
	"strings"
)

// Choisi rend la valeur retenue d'un réglage à liste fermée — environnement, puis fichier,
// puis défaut déclaré —, sous la forme exacte où la déclaration l'écrit.
//
// Même politique que Duree, pour la même raison : ces réglages passent par le chemin de la
// frappe. Une valeur hors de la liste ne fait pas échouer, elle rend le défaut — un
// « JIGGER_THEME=light » ne doit pas faire disparaître le popup, seulement rester sans
// effet. La casse et les espaces de bord ne comptent pas : « Terminal » écrit à la main
// désigne la même valeur.
//
// Une clé non déclarée rend "" : l'appelant n'a rien à comparer, et rien n'est inventé.
func Choisi(cle string) string {
	r, ok := Trouver(cle)
	if !ok {
		return ""
	}
	brut, _ := Resoudre(os.Getenv(r.Env()), chargerUneFois().Valeur(cle), r.Defaut)
	brut = strings.TrimSpace(brut)
	for _, c := range r.Choix {
		if c != "" && strings.EqualFold(c, brut) {
			return c
		}
	}
	return r.Defaut
}
