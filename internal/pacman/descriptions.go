package pacman

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// ficDescriptions associe à chaque paquet des dépôts sa description. Un seul fichier pour
// pacman et yay : la liste de l'AUR ne donne que des noms.
const ficDescriptions = "pacman-descriptions"

// Description : cf. pm.Descripteur. Un groupe n'en a pas : ses membres le disent.
func (Manager) Description(nom, _ string) string {
	d, ok := pm.LireFiche(ficDescriptions, nom)
	if !ok {
		d, _ = pm.LireFiche(ficGroupes, nom)
	}
	return d
}

// warmDescriptions les redemande à pacman quand la liste des dépôts a changé, une seule fois
// par processus (cf. lignesSync). `pacman -Ss` sans argument rend tous les paquets.
var descriptionsUneFois sync.Once

func warmDescriptions() {
	descriptionsUneFois.Do(func() {
		depots, _ := durees()
		if pm.IndexAJour(ficDescriptions, pm.Source{Fichier: cacheSync, TTL: depots}) {
			return
		}
		out, _ := pm.Run(Path("pacman"), "-Ss")
		paires := lireDescriptions(out)
		if _, err := os.Stat(filepath.Join(pm.CacheDir(), ficDescriptions)); err == nil && len(paires) == 0 {
			return // celles d'avant valent mieux que rien
		}
		_ = pm.StoreDescriptions(ficDescriptions, paires)
	})
}

// lireDescriptions lit la sortie de `pacman -Ss` : une ligne « dépôt/nom version », puis la
// description, indentée. Deux dépôts peuvent porter le même nom : le premier est celui que
// pacman installerait, et c'est lui que le fichier garde.
func lireDescriptions(out []byte) [][2]string {
	var paires [][2]string
	nom := ""
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		ligne := sc.Text()
		if strings.HasPrefix(ligne, " ") {
			if nom != "" {
				paires = append(paires, [2]string{nom, strings.TrimSpace(ligne)})
			}
			nom = ""
			continue
		}
		qualifie, _, _ := strings.Cut(ligne, " ")
		_, nom, _ = strings.Cut(qualifie, "/")
	}
	return paires
}
