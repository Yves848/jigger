package pacman

import (
	"os"
	"sort"
	"strings"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Les caches du module, et leur raison d'être.
//
// Deux étages plutôt qu'un, et c'est **mesuré**. Les listes brutes — `pacman -Sl` et
// `yay -Slq aur` — comptent ensemble 134 000 lignes ; les fusionner, les dédupliquer et
// les trier coûtait 45 ms, à chaque frappe, parce que Chercher est dans le chemin du rendu
// (`jigger render` tourne dans le widget zle, en substitution de commande : ces
// millisecondes-là sont de la latence de frappe). Le budget que le projet se donne est de
// « quelques ms au plus » (cf. BenchmarkComplete).
//
// La fusion est donc faite **une fois par jour, au réchauffement**, et déposée dans un
// fichier trié où Chercher va droit aux noms voulus (ADR-0013). C'est le même déplacement
// que celui qui a sorti `brew list` du chemin du rendu : le travail n'a pas disparu, il a
// changé de côté.
const (
	cacheSync = "pacman-sync" // brut : sortie de `pacman -Sl`
	cacheAUR  = "aur-names"   // brut : sortie de `yay -Slq aur`
)

// fichierCatalogue rend le cache fusionné d'un fournisseur. Deux fichiers distincts : le
// catalogue de pacman ne contient QUE les dépôts, celui de yay y ajoute l'AUR. Le nom n'est pas
// celui d'un jigger plus ancien, qui y écrirait sans les groupes (cf. brew.ficIndex).
func fichierCatalogue(cmd string) string { return cmd + "-noms-index" }

// dossierLocal est la base des paquets installés. Chaque entrée est un répertoire nommé
// « <nom>-<pkgver>-<pkgrel> ». JIGGER_PACMAN_LOCAL la déplace, pour les tests et le banc de
// rendu : sans elle, ils répondraient d'après les paquets de la machine qui les lance.
func dossierLocal() string {
	if d := os.Getenv("JIGGER_PACMAN_LOCAL"); d != "" {
		return d
	}
	return "/var/lib/pacman/local"
}

func veiller(cmd string) {
	depots, aur := durees()
	sources := []pm.Source{
		{Fichier: cacheSync, TTL: depots},
		{Fichier: ficGroupes, TTL: pm.SansAge}, {Fichier: ficFournis, TTL: pm.SansAge},
	}
	if cmd == "yay" {
		sources = append(sources, pm.Source{Fichier: cacheAUR, TTL: aur})
	}
	if !pm.IndexAJour(fichierCatalogue(cmd), sources...) {
		pm.TriggerWarm()
	}
}

// Charger rend le catalogue entier d'un des deux fournisseurs.
//
// Lui seul porte les noms fournis : la façade y cherche ceux qu'on lui donne, sans rien en
// montrer (cf. ficFournis).
func Charger(cmd string) *pm.Catalog {
	cat := Chercher(cmd, pm.Recherche{})
	for _, l := range lireFiches(ficFournis) {
		nom, vers, _ := strings.Cut(l, "\t")
		cat.AjouterRenvoi(nom, pm.BadgeRepo, pm.Renvoi{Vers: vers})
	}
	return cat
}

// Chercher rend la partie du catalogue d'un des deux fournisseurs que demande une frappe,
// sans jamais lancer pacman : un fichier de cache et un readdir. Un cache périmé est utilisé
// tel quel et déclenche un réchauffement détaché, qui le refera pour la frappe suivante
// (même règle que brew).
func Chercher(cmd string, r pm.Recherche) *pm.Catalog {
	veiller(cmd)
	index, ok := pm.LireIndex(fichierCatalogue(cmd), r)
	if !ok {
		// Les listes brutes d'une version d'avant sont encore là : on les fusionne en
		// mémoire, le temps que `warm` dépose le fichier trié.
		depots, aurTTL := durees()
		sync, _ := pm.Cached(cacheSync, depots)
		var aur []string
		if cmd == "yay" {
			aur, _ = pm.Cached(cacheAUR, aurTTL)
		}
		index = pm.NouvelIndex(Fusionner(sync, aur, lireFiches(ficGroupes)))
	}

	installes := lireInstalles(InstallesDe(dossierLocal()))
	cat := index.Catalogue(r, installes)
	renvoyer(index, cat, r, installes)
	if index.Vide() {
		// Première utilisation : le réchauffement vient d'être lancé, mais il dure une
		// seconde ou deux. Mieux vaut le dire que d'annoncer « aucun candidat ».
		cat.Note = i18n.T("popup.catalog_pacman")
	}
	return cat
}

// Fusionner réunit les dépôts et l'AUR en lignes d'index, une par paquet. C'est le travail
// lent du module, et il est fait au réchauffement — jamais à la frappe.
//
// Un nom que les dépôts et l'AUR portent tous les deux reste une seule entrée, celle du
// dépôt, et reçoit son nom qualifié (« extra/rustup ») : c'est ce qui permettra à Insert
// d'éviter que `yay -S rustup` n'ouvre son menu « dépôt ou AUR ? » au milieu de ce que
// jigger vient d'insérer.
//
// Les groupes viennent entre les deux, chacun en « nom<TAB>membres » : `yay -S gnome` prend le
// groupe avant un paquet de l'AUR du même nom, et le paquet d'un dépôt avant le groupe.
func Fusionner(sync, aur, groupes []string) []string {
	dansAUR := make(map[string]bool, len(aur))
	for _, nom := range aur {
		dansAUR[nom] = true
	}
	lignes := make([]string, 0, len(sync)+len(aur))

	// Les dépôts d'abord : de deux lignes au même nom, l'index garde la première — le dépôt
	// avant l'AUR, et entre deux dépôts le premier, comme pacman lui-même les départage.
	for _, ligne := range sync {
		depot, nom, _ := CoupeSync(ligne)
		if nom == "" {
			continue
		}
		qualifie := ""
		if dansAUR[nom] {
			qualifie = depot + "/" + nom
		}
		lignes = append(lignes, pm.LigneIndex(nom, pm.BadgeRepo, qualifie))
	}
	for _, l := range groupes {
		nom, membres, _ := strings.Cut(l, "\t")
		lignes = append(lignes, pm.LigneGroupe(nom, pm.BadgeRepo, len(strings.Fields(membres))))
	}
	for _, nom := range aur {
		lignes = append(lignes, pm.LigneIndex(nom, pm.BadgeAUR, ""))
	}
	return lignes
}

// lireInstalles lit les lignes « nom version » d'InstallesDe. Un paquet que le catalogue ne
// connaît pas — bâti localement par `pacman -U`, ou retiré de l'AUR depuis — se range avec
// ceux de l'AUR.
func lireInstalles(lignes []string) []pm.Installe {
	installes := make([]pm.Installe, 0, len(lignes))
	for _, l := range lignes {
		nom, version, _ := strings.Cut(l, " ")
		installes = append(installes, pm.Installe{Nom: nom, Version: strings.TrimSpace(version), Badge: pm.BadgeAUR})
	}
	return installes
}

// NewCatalog construit un catalogue à partir des trois listes brutes du module :
//
//   - `sync` : les lignes de `pacman -Sl`, « dépôt nom version [installed[: v]] ».
//   - `aur`  : des noms nus (`yay -Slq aur`), vide pour pacman.
//   - `installes` : des lignes « nom version », telles que les rend InstallesDe.
//
// C'est le chemin complet — fusion, tri, lecture —, tel que la production le déroule en deux
// temps.
func NewCatalog(sync, aur, installes []string) *pm.Catalog {
	return pm.NouvelIndex(Fusionner(sync, aur, nil)).Catalogue(pm.Recherche{}, lireInstalles(installes))
}

// CoupeSync lit une ligne de `pacman -Sl` : « core acl 2.4.0-1 [installed] ». Une ligne
// qui n'a pas au moins trois champs n'est pas un paquet et ne rend rien.
func CoupeSync(ligne string) (depot, nom, version string) {
	champs := strings.Fields(ligne)
	if len(champs) < 3 {
		return "", "", ""
	}
	return champs[0], champs[1], champs[2]
}

// InstallesDe lit les paquets installés directement dans la base locale d'alpm, sous la
// forme « nom version » — le même format que celui de brew.
//
// Un readdir de mille entrées coûte moins d'une milliseconde, là où `pacman -Qq` coûte
// 10 ms : peu en absolu, mais c'est un sous-processus, donc exclu du chemin d'un rendu par
// principe (cf. la règle d'ouverture de pm).
//
// Un répertoire absent ou illisible n'est pas une erreur — machine sans pacman, chemin
// inattendu : il ne contribue simplement rien.
func InstallesDe(dir string) []string {
	entrees, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	lignes := make([]string, 0, len(entrees))
	for _, e := range entrees {
		// ALPM_DB_VERSION est la seule entrée non répertoire de la base ; un nom qui
		// commence par un point n'en est pas une non plus.
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if nom, version := CoupeNomVersion(e.Name()); nom != "" {
			lignes = append(lignes, nom+" "+version)
		}
	}
	sort.Strings(lignes)
	return lignes
}

// CoupeNomVersion découpe « <nom>-<pkgver>-<pkgrel> ».
//
// Le découpage est **exact**, pas heuristique : Arch interdit le tiret dans pkgver comme
// dans pkgrel, donc les deux derniers tirets du nom de répertoire sont toujours les bons
// séparateurs — y compris pour « gpu-screen-recorder-6.0.1-1 », dont le nom en porte deux.
func CoupeNomVersion(entree string) (nom, version string) {
	rel := strings.LastIndexByte(entree, '-')
	if rel <= 0 {
		return "", ""
	}
	ver := strings.LastIndexByte(entree[:rel], '-')
	if ver <= 0 {
		return "", ""
	}
	return entree[:ver], entree[ver+1:]
}

// cachedLines rend les lignes de `<bin> <args>`, mises en cache <ttl>. Un cache frais
// dispense du sous-processus ; un échec se rabat sur le cache périmé s'il existe.
func cachedLines(nomCache string, ttl time.Duration, bin string, args ...string) []string {
	if lignes, frais := pm.Cached(nomCache, ttl); frais {
		return lignes
	}
	out, err := pm.Run(Path(bin), args...)
	if err != nil {
		lignes, _ := pm.Cached(nomCache, ttl)
		return lignes
	}
	lignes := pm.SplitLines(out)
	_ = pm.Store(nomCache, lignes)
	return lignes
}
