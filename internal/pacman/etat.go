package pacman

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"sync"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// L'état affiché par le bloc de prompt : la version de pacman, et les deux compteurs
// d'obsolètes. Tout ce fichier est **lent** — réseau compris — et n'est appelé que par
// `jigger prompt --refresh` et `jigger warm`, détachés, jamais dans le chemin d'un prompt ni
// d'une frappe. Seule exception : Retards, qui relit ce que les deux autres ont rangé.

// Version rend la version de pacman, sans le « v ».
func Version() (string, error) {
	out, err := pm.Run(Path("pacman"), "--version")
	if err != nil {
		return "", err
	}
	return ParseVersion(string(out)), nil
}

// Outdated rend les paquets des dépôts qui ont une mise à jour en attente. `sur` est faux
// quand une liste vide ne prouve rien.
//
// `checkupdates` (pacman-contrib) est préféré quand il est là, et pas seulement par
// commodité : il synchronise une base **privée**, sans toucher à /var/lib/pacman/sync. Un
// `pacman -Sy` lancé pour compter laisserait le système dans l'état « base à jour, paquets
// anciens » — le moyen le plus sûr de casser une installation Arch au prochain install.
// jigger ne lance donc jamais `-Sy` lui-même.
//
// Sans checkupdates, on se rabat sur `pacman -Qu` : instantané, sans réseau, mais il ne dit
// que ce que la dernière synchronisation faite par l'utilisateur sait. C'est exactement la
// réserve que scoop porte déjà — ses buckets datent du dernier `scoop update`.
func Outdated() (rows []pm.Package, sur bool, err error) {
	if Present("checkupdates") {
		return lister(pm.BadgeRepo, Path("checkupdates"))
	}
	rows, sur, err = lister(pm.BadgeRepo, Path("pacman"), "-Qu")
	// Qui ne synchronise qu'en mettant à jour (`pacman -Syu`) n'a jamais rien dans -Qu.
	return rows, sur && len(rows) > 0, err
}

// OutdatedAUR rend les paquets AUR à mettre à jour. Aucun sans yay : la machine n'a alors
// pas d'AUR, et le prompt masque ce qu'il ne sait pas plutôt que d'afficher un compteur qui
// n'a aucun sens (même règle que scoop sur une machine sans scoop).
func OutdatedAUR() (rows []pm.Package, sur bool, err error) {
	if !Present("yay") {
		return nil, true, nil
	}
	return lister(pm.BadgeAUR, Path("yay"), "-Qua")
}

// lister lance une commande qui écrit « nom ancienne -> nouvelle » et rend ses lignes.
//
// Les codes de sortie du « rien à faire » diffèrent d'un outil à l'autre — 2 pour
// checkupdates, 1 pour `pacman -Qu` et `yay -Qua` — et aucun n'est une panne. Une sortie
// vide les couvre tous les trois sans avoir à tenir une table de codes par binaire. Mais une
// panne de réseau rend elle aussi un code et une sortie vide ; elle se plaint seulement sur
// la sortie d'erreur, et c'est ce qui la distingue : la réponse n'est alors pas sûre.
func lister(badge, bin string, args ...string) (rows []pm.Package, sur bool, err error) {
	out, err := pm.Run(bin, args...)
	if err != nil {
		var sortie *exec.ExitError
		if !errors.As(err, &sortie) || len(bytes.TrimSpace(out)) > 0 {
			return nil, false, err
		}
		return nil, len(bytes.TrimSpace(sortie.Stderr)) == 0, nil // rien à mettre à jour
	}
	rows, err = parseOutdated(out)
	for i := range rows {
		rows[i].Kind = badge
	}
	return rows, err == nil, err
}

// ListesRetards rend ce qu'il faut ranger pour chaque fournisseur : pacman ne voit que les
// dépôts, yay y ajoute l'AUR. Une réponse qui n'est pas sûre ne se range pas — « rien en
// attente » cacherait alors des mises à jour.
func ListesRetards(depots []pm.Package, depotsSurs bool, aur []pm.Package, aurSur bool) map[string][]pm.Package {
	listes := map[string][]pm.Package{}
	if depotsSurs {
		listes["pacman"] = append([]pm.Package{}, depots...)
	}
	if depotsSurs && aurSur && Present("yay") {
		listes["yay"] = append(append([]pm.Package{}, depots...), aur...)
	}
	return listes
}

// MetAJour : cf. pm.Retardataire. `-Qu` interroge les paquets en retard, `upgrade` est le
// verbe de la façade ; `-Syu`, lui, prend des paquets à installer en plus.
func (Manager) MetAJour(sub string) bool { return strings.EqualFold(sub, "-qu") || sub == "upgrade" }

// Retards relit la liste écrite par `warm`, recoupée avec la base locale de pacman : un
// paquet dont la version installée n'est plus celle de la liste a bougé depuis.
func (m Manager) Retards() pm.Retards {
	return recouper(pm.LireRetards(m.cmd), InstallesDe(dossierLocal()))
}

func recouper(retards pm.Retards, installes []string) pm.Retards {
	if len(retards) == 0 {
		return retards
	}
	versions := make(map[string]string, len(installes))
	for _, p := range lireInstalles(installes) {
		versions[p.Nom] = p.Version
	}
	for nom, r := range retards {
		if versions[nom] != r.Ancienne {
			delete(retards, nom)
		}
	}
	return retards
}

// warmRetards redemande les deux listes, une seule fois par processus : `jigger warm`
// appelle les deux fournisseurs (cf. lignesSync).
var retardsUneFois sync.Once

func warmRetards() {
	retardsUneFois.Do(func() {
		depots, depotsSurs, _ := Outdated()
		aur, aurSur, _ := OutdatedAUR()
		for cmd, rows := range ListesRetards(depots, depotsSurs, aur, aurSur) {
			_ = pm.StoreRetards(cmd, rows)
		}
	})
}
