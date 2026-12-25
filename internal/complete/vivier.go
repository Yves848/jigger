package complete

import "gitlab.yg-devworks.com/yves/jigger/internal/pm"

// vivier dit où une ligne puise ses noms de paquets, et lesquels elle retient. Le chemin
// natif et la façade s'en servent tous les deux : une règle qui ne vaudrait que pour
// `brew upgrade` et pas pour `jg upgrade` se verrait tout de suite.
type vivier struct {
	filtre        Filtre
	seulInstalles bool

	// retards est rempli sur une ligne qui met à jour des paquets, quand le gestionnaire
	// sait lesquels attendent ; nil sinon.
	retards pm.Retards
	tout    bool // ne pas s'en tenir aux paquets en retard

	seuil int // cf. mode.seuil
}

// reduire demande au gestionnaire ce qui est en retard, si la ligne met à jour des paquets.
func (v *vivier) reduire(m pm.Manager, sub string, tout bool) {
	if r, ok := m.(pm.Retardataire); ok && v.seulInstalles && r.MetAJour(sub) {
		v.retards, v.tout = r.Retards(), tout
	}
}

// restreint dit si seuls les paquets en retard sont proposés : tant qu'aucun nom n'est tapé.
// La liste vient d'un cache et peut être incomplète. Un nom tapé cherche donc parmi tous les
// installés, sans quoi elle cacherait une mise à jour possible.
func (v vivier) restreint() bool { return v.retards != nil && v.filtre.Vide && !v.tout }

func (v vivier) recherche() pm.Recherche {
	r := v.filtre.recherche(v.seulInstalles)
	if v.restreint() {
		r.Garde = v.enRetard
	} else if v.filtre.Vide {
		r.Seuil = v.seuil
	}
	return r
}

func (v vivier) enRetard(nom string) bool { _, ok := v.retards[nom]; return ok }

// candidats tire du catalogue les candidats de la ligne.
func (v vivier) candidats(cat *pm.Catalog, cmd string) []Item {
	noms := cat.Names
	if v.seulInstalles {
		noms = cat.InstalledNames()
	}
	var items []Item
	for _, n := range noms {
		if !v.filtre.Correspond(n) || (v.restreint() && !v.enRetard(n)) {
			continue
		}
		it := Item{Name: n, Badge: cat.Badge(n), Installed: cat.Installed[n], Version: cat.Version(n), PM: cmd}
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
