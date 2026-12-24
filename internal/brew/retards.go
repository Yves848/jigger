package brew

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// MetAJour : cf. pm.Retardataire.
func (Manager) MetAJour(sub string) bool { return strings.EqualFold(sub, "upgrade") }

// Retards relit la liste écrite par `warm`, recoupée avec le disque : un paquet n'est plus en
// retard si la version attendue est installée, ni si celle qu'il fallait remplacer ne l'est
// plus. Deux stat par paquet en retard, contre une seconde pour `brew outdated`.
func (Manager) Retards() pm.Retards {
	retards := pm.LireRetards("brew")
	p := prefix()
	cellar, caskroom := filepath.Join(p, "Cellar"), filepath.Join(p, "Caskroom")
	if !existe(cellar) && !existe(caskroom) {
		return nil // préfixe inattendu : rien ne peut confirmer la liste, ni la démentir
	}
	for nom, r := range retards {
		dossier := filepath.Join(cellar, nom)
		if r.Badge == pm.BadgeCask {
			dossier = filepath.Join(caskroom, nom)
		}
		if !existe(filepath.Join(dossier, r.Ancienne)) || existe(filepath.Join(dossier, r.Nouvelle)) {
			delete(retards, nom)
		}
	}
	return retards
}

func existe(chemin string) bool { _, err := os.Stat(chemin); return err == nil }

// Obsoletes lit la sortie de `brew outdated --json=v2` pour en faire la liste des paquets
// qu'une mise à jour changerait. Deux écarts avec le verbe `outdated`, qui rend tout :
//   - un paquet épinglé n'y est pas : `brew upgrade` le laisserait où il est, comme les
//     paquets tenus de scoop et de pacman, que jigger n'annonce pas non plus ;
//   - une formule d'un tap perd son préfixe (« user/tap/outil ») : c'est sous son seul nom
//     qu'elle est rangée dans Cellar, et proposée par le popup.
func Obsoletes(out []byte) ([]pm.Package, error) {
	var s sortieOutdated
	if err := json.Unmarshal(out, &s); err != nil {
		return nil, err
	}
	s.Formulae, s.Casks = sansEpingles(s.Formulae), sansEpingles(s.Casks)
	rows := s.paquets()
	for i := range rows {
		rows[i].Name = rows[i].Name[strings.LastIndex(rows[i].Name, "/")+1:]
	}
	return rows, nil
}

func sansEpingles(entrees []entreeOutdated) []entreeOutdated {
	var out []entreeOutdated
	for _, e := range entrees {
		if !e.Pinned {
			out = append(out, e)
		}
	}
	return out
}

// warmRetards redemande la liste à brew. HOMEBREW_NO_AUTO_UPDATE : `brew outdated` lancerait
// sinon un `brew update` en tâche de fond, qui tiendrait son verrou pendant que
// l'utilisateur lance le sien.
func warmRetards() {
	out, err := pm.RunAvec([]string{"HOMEBREW_NO_AUTO_UPDATE=1"}, Path(), "outdated", "--json=v2")
	if err != nil {
		return // la liste d'avant reste, et vieillit
	}
	if rows, err := Obsoletes(out); err == nil {
		_ = pm.StoreRetards("brew", rows)
	}
}
