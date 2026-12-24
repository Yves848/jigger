package brew

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// ficDescriptions associe à chaque formule et à chaque cask sa description. Écrit par `warm`.
const ficDescriptions = "brew-descriptions"

// Description : cf. pm.Descripteur.
func (Manager) Description(nom, _ string) string {
	d, _ := pm.LireFiche(ficDescriptions, nom)
	return d
}

// warmDescriptions les redemande à brew quand les listes de noms ont changé. `brew desc` les
// tire des fichiers que `brew update` a déjà déposés : 0,2 s pour 14 000 paquets, réseau
// coupé compris. C'est aussi une commande publique, là où les fichiers eux-mêmes changent de
// forme d'une version de Homebrew à l'autre.
func warmDescriptions() {
	ttl := ttlCatalogue()
	if pm.IndexAJour(ficDescriptions, pm.Source{Fichier: "formulae", TTL: ttl}, pm.Source{Fichier: "casks", TTL: ttl}) {
		return
	}
	out, _ := pm.RunAvec([]string{"HOMEBREW_NO_AUTO_UPDATE=1"}, Path(), "desc", "--search", "/./")
	paires := lireDescriptions(out)
	if len(paires) == 0 && existe(filepath.Join(pm.CacheDir(), ficDescriptions)) {
		return // celles d'avant valent mieux que rien
	}
	_ = pm.StoreDescriptions(ficDescriptions, paires)
}

// lireDescriptions lit la sortie de `brew desc --search`, formules d'abord :
//
//	==> Formulae
//	a2ps: Any-to-PostScript filter
//	yves/cocktails/jigger: Contextual completion…
//	==> Casks
//	0-ad: (0 A.D.) Real-time strategy game
//
// Le nom affiché d'un cask est retiré : il redit le nom du paquet, et la place est comptée.
// Un paquet d'un tap entre sous son nom complet et sous son nom court, le popup proposant
// l'un ou l'autre ; les noms courts viennent en dernier, pour ne prendre la place de personne.
func lireDescriptions(out []byte) [][2]string {
	var paires, courts [][2]string
	casks := false
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		ligne := sc.Text()
		if titre, ok := strings.CutPrefix(ligne, "==> "); ok {
			casks = titre == "Casks"
			continue
		}
		nom, texte, ok := strings.Cut(ligne, ": ")
		if !ok || strings.Contains(nom, " ") {
			continue
		}
		if casks {
			texte = sansNomAffiche(texte)
		}
		paires = append(paires, [2]string{nom, texte})
		if i := strings.LastIndexByte(nom, '/'); i >= 0 {
			courts = append(courts, [2]string{nom[i+1:], texte})
		}
	}
	return append(paires, courts...)
}

// sansNomAffiche retire la parenthèse de tête, qui peut en contenir d'autres.
func sansNomAffiche(texte string) string {
	if !strings.HasPrefix(texte, "(") {
		return texte
	}
	ouvertes := 0
	for i, r := range texte {
		switch r {
		case '(':
			ouvertes++
		case ')':
			if ouvertes--; ouvertes == 0 {
				return strings.TrimSpace(texte[i+1:])
			}
		}
	}
	return texte
}

func existe(chemin string) bool { _, err := os.Stat(chemin); return err == nil }
