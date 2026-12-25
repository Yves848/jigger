package pacman

import (
	"bufio"
	"bytes"
	"maps"
	"slices"
	"strings"
	"sync"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Les noms que `pacman -S` accepte et que `pacman -Sl` ne liste pas (#211). Deux fichiers
// triés, écrits par `warm`, partagés par pacman et yay.
const (
	// ficGroupes associe à un groupe ses membres : « gnome<TAB>baobab gdm … ». Les groupes
	// entrent aussi au catalogue, une centaine : ils se proposent comme les paquets.
	ficGroupes = "pacman-groupes"

	// ficFournis associe à un nom virtuel les paquets qui le fournissent : « vscode<TAB>code ».
	// Il y en a six mille, dont la plupart ne se tapent jamais. Ils ne se proposent donc que
	// tapés en entier : `pacman -S fire` n'a pas à les énumérer.
	ficFournis = "pacman-fournis"
)

// renvoyer complète un catalogue avec ce que les renvois en disent : lesquels sont installés,
// et ce que fournit le mot tapé, s'il n'est ni un paquet ni un groupe.
func renvoyer(index pm.Index, cat *pm.Catalog, r pm.Recherche, installes []pm.Installe) {
	presents := sync.OnceValue(func() map[string]bool {
		noms := make(map[string]bool, len(installes))
		for _, p := range installes {
			noms[p.Nom] = true
		}
		return noms
	})
	unInstalle := func(noms string) bool {
		return slices.ContainsFunc(strings.Fields(noms), func(n string) bool { return presents()[n] })
	}

	index.Renvoyer(cat, r, func(nom string, rv pm.Renvoi) bool {
		if rv.Groupe == 0 {
			return unInstalle(rv.Vers)
		}
		membres, _ := pm.LireFiche(ficGroupes, nom)
		return unInstalle(membres)
	})

	if r.Mot == "" || cat.Connait(r.Mot) {
		return
	}
	vers, ok := pm.LireFiche(ficFournis, r.Mot)
	if !ok {
		return
	}
	installe := unInstalle(vers)
	if r.Installes && !installe {
		cat.MotConnu = true
		return
	}
	cat.AjouterRenvoi(r.Mot, pm.BadgeRepo, pm.Renvoi{Vers: vers})
	if installe {
		cat.Installed[r.Mot] = true
	}
	cat.Sort()
}

// lireFiches rend les lignes d'un des deux fichiers.
func lireFiches(fichier string) []string {
	var lignes []string
	index, _ := pm.LireIndex(fichier, pm.Recherche{})
	index.Parcourir(pm.Recherche{}, func(nom, noms, _ string) {
		lignes = append(lignes, nom+"\t"+noms)
	})
	return lignes
}

// warmRenvois redemande les deux listes à pacman quand celle des dépôts a changé, une seule
// fois par processus (cf. lignesSync).
var renvoisUneFois sync.Once

func warmRenvois(depots []string) {
	renvoisUneFois.Do(func() {
		ttl, _ := durees()
		source := pm.Source{Fichier: cacheSync, TTL: ttl}
		if pm.IndexAJour(ficGroupes, source) && pm.IndexAJour(ficFournis, source) {
			return
		}
		// Sans réponse, le fichier d'avant reste ; et s'il n'y en a pas, veiller redemandera.
		if groupes, err := pm.Run(Path("pacman"), "-Sgg"); err == nil {
			_ = pm.StoreTrie(ficGroupes, lireGroupes(groupes))
		}
		// Les noms des champs sont traduits, et rien d'autre ne les distingue.
		if fiches, err := pm.RunAvec([]string{"LC_ALL=C"}, Path("pacman"), "-Si"); err == nil {
			_ = pm.StoreTrie(ficFournis, lireFournis(fiches, depots))
		}
	})
}

// lireGroupes lit la sortie de `pacman -Sgg`, une ligne « groupe paquet » par membre.
func lireGroupes(out []byte) []string {
	groupes := map[string][]string{}
	for _, l := range pm.SplitLines(out) {
		groupe, paquet, _ := strings.Cut(l, " ")
		if paquet != "" && !slices.Contains(groupes[groupe], paquet) {
			groupes[groupe] = append(groupes[groupe], paquet)
		}
	}
	return enFiches(groupes)
}

// lireFournis lit la sortie de `pacman -Si`, une fiche par paquet :
//
//	Name            : code
//	Provides        : vscode
//
// Une version peut suivre le nom fourni (« sh=5.3 ») : elle n'en fait pas partie. Un nom qui
// est aussi celui d'un paquet des dépôts est laissé de côté, c'est ce paquet que pacman
// installe ; les bibliothèques (« libacl.so=1-64 ») aussi, elles ne se demandent pas à la main.
func lireFournis(out []byte, depots []string) []string {
	paquets := make(map[string]bool, len(depots))
	for _, l := range depots {
		_, nom, _ := CoupeSync(l)
		paquets[nom] = true
	}
	fournis := map[string][]string{}
	paquet := ""
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		champ, valeur, _ := strings.Cut(sc.Text(), ": ")
		switch strings.TrimSpace(champ) {
		case "Name":
			paquet = strings.TrimSpace(valeur)
		case "Provides":
			for _, nom := range strings.Fields(valeur) {
				nom, _, _ = strings.Cut(nom, "=")
				if nom == "None" || paquets[nom] || strings.HasSuffix(nom, ".so") ||
					slices.Contains(fournis[nom], paquet) {
					continue
				}
				fournis[nom] = append(fournis[nom], paquet)
			}
		}
	}
	return enFiches(fournis)
}

func enFiches(noms map[string][]string) []string {
	lignes := make([]string, 0, len(noms))
	for _, nom := range slices.Sorted(maps.Keys(noms)) {
		lignes = append(lignes, nom+"\t"+strings.Join(noms[nom], " "))
	}
	return lignes
}
