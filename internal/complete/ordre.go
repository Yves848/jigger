package complete

import (
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// ranger décide qui passe premier — donc ce que ⇥ insère et ce que ⏎ exécute. Les candidats
// arrivent par ordre alphabétique et le restent à l'intérieur de chaque groupe :
//
//  1. le nom tapé en entier, d'où qu'il vienne ;
//  2. les paquets des dépôts, dont tout ce qui n'est pas Arch ;
//  3. ceux de l'AUR — `yay -S fire` y trouve quarante variantes de firefox avant firefox.
//
// Une liste d'installés n'a pas de variantes à écarter : l'AUR y garde sa place.
func ranger(items []Item, mot string, seulInstalles bool) []Item {
	exacts, aur := 0, 0
	groupe := func(it Item) int {
		switch {
		case mot != "" && strings.EqualFold(it.Name, mot):
			return 0
		case !seulInstalles && it.Badge == pm.BadgeAUR:
			return 2
		}
		return 1
	}
	dejaRange := true
	dernier := 0
	for _, it := range items {
		g := groupe(it)
		dejaRange, dernier = dejaRange && g >= dernier, g
		switch g {
		case 0:
			exacts++
		case 2:
			aur++
		}
	}
	if dejaRange {
		return items
	}

	out := make([]Item, len(items))
	place := [3]int{0, exacts, len(items) - aur}
	for _, it := range items {
		g := groupe(it)
		out[place[g]] = it
		place[g]++
	}
	return out
}
