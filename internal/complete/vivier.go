package complete

import (
	"slices"
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// vivier dit où une ligne puise ses noms de paquets, et lesquels elle retient. Le chemin
// natif et la façade s'en servent tous les deux : une règle qui ne vaudrait que pour
// `brew upgrade` et pas pour `jg upgrade` se verrait tout de suite.
type vivier struct {
	filtre        Filtre
	seulInstalles bool

	// retards est rempli sur une ligne qui met à jour des paquets, quand le gestionnaire
	// sait lesquels attendent ; nil sinon.
	retards pm.Retards
	tout    bool // proposer aussi ce qu'une ligne sans mot tait (cf. SansRestriction)

	seuil int // cf. mode.seuil
}

// reduire demande au gestionnaire ce qui est en retard, si la ligne met à jour des paquets.
func (v *vivier) reduire(m pm.Manager, sub string) {
	if r, ok := m.(pm.Retardataire); ok && v.seulInstalles && r.MetAJour(sub) {
		v.retards = r.Retards()
	}
}

// restreint dit si seuls les paquets en retard sont proposés : tant qu'aucun nom n'est tapé.
// La liste vient d'un cache et peut être incomplète. Un nom tapé cherche donc parmi tous les
// installés, sans quoi elle cacherait une mise à jour possible.
func (v vivier) restreint() bool { return v.retards != nil && v.filtre.Vide && !v.tout }

func (v vivier) recherche() pm.Recherche {
	r := v.filtre.recherche(v.seulInstalles)
	r.SansRenvois = v.sansRenvois()
	if v.restreint() {
		r.Garde = v.enRetard
	} else if v.filtre.Vide {
		r.Seuil = v.seuil
	}
	return r
}

// sansRenvois dit si la ligne tait les renvois : tant qu'aucun mot n'est tapé, ils redisent des
// paquets que la liste montre déjà.
func (v vivier) sansRenvois() bool { return v.filtre.Vide && !v.tout }

func (v vivier) enRetard(nom string) bool { _, ok := v.retards[nom]; return ok }

// candidats tire du catalogue les candidats de la ligne.
func (v vivier) candidats(cat *pm.Catalog, cmd string) []Item {
	noms := cat.Names
	if v.seulInstalles {
		noms = cat.InstalledNames()
	}
	var items []Item
	if v.filtre.Vide && !v.restreint() {
		items = make([]Item, 0, len(noms)) // tous retenus : 147 000 pour yay
	}
	for _, n := range noms {
		if !v.filtre.Correspond(n) || (v.restreint() && !v.enRetard(n)) {
			continue
		}
		renvoi := cat.Renvois[n]
		if v.sansRenvois() && !renvoi.Aucun() {
			continue
		}
		it := Item{Name: n, Badge: cat.Badge(n), Installed: cat.Installed[n], Version: cat.Version(n), PM: cmd, Renvoi: renvoi}
		if r, ok := v.retards[n]; ok {
			it.Nouvelle = r.Nouvelle
			if r.Ancienne != "" {
				it.Version = r.Ancienne
			}
		}
		items = append(items, it)
	}
	return items
}

// nomEntier dit si le mot est un nom que le gestionnaire connaît, alors qu'aucun candidat ne
// le porte (cf. Result.NomEntier).
func nomEntier(cat *pm.Catalog, mot string, items []Item) bool {
	return mot != "" && cat.Connait(mot) &&
		!slices.ContainsFunc(items, func(it Item) bool { return strings.EqualFold(it.Name, mot) })
}
