// Package brew récupère (et met en cache) les noms connus de Homebrew : toutes les
// formulae, tous les casks, et les paquets installés. Ces listes alimentent la
// complétion contextuelle.
package brew

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Path renvoie le chemin du binaire brew (Apple Silicon puis Intel).
func Path() string {
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("brew"); err == nil {
		return p
	}
	return "brew"
}

// prefix renvoie le préfixe Homebrew (le parent de bin/brew), d'où pendent Cellar
// et Caskroom.
func prefix() string {
	if p := os.Getenv("HOMEBREW_PREFIX"); p != "" {
		return p
	}
	return filepath.Dir(filepath.Dir(Path())) // …/bin/brew -> …
}

// installesDans lit les paquets installés directement sur le disque. Homebrew range chaque
// paquet dans <Cellar|Caskroom>/<nom>/<version> : un readdir suffit, là où `brew list` coûte
// ~300 ms de démarrage Ruby — inacceptable pour un rendu à chaque frappe. Seuls les noms que
// la recherche retient voient leur version cherchée : un lien à lire par paquet, ou un readdir.
//
// `lus` dit si ces répertoires portent au moins un paquet, retenu ou non. Un répertoire
// absent ou illisible n'est pas une erreur (pas de cask installé, préfixe inattendu) : il ne
// contribue simplement rien.
func installesDans(r pm.Recherche, dirs ...string) (installes []pm.Installe, lus bool) {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if !r.Retient(e.Name()) {
				lus = true
				continue
			}
			if v := versionInstallee(filepath.Join(dir, e.Name())); v != "" {
				lus = true
				installes = append(installes, pm.Installe{Nom: e.Name(), Version: v, Badge: pm.BadgeFormula})
			}
		}
	}
	return installes, lus
}

// installedFromDirs rend tous les installés sous la forme « nom version », celle de
// `brew list --versions`.
func installedFromDirs(dirs ...string) []string {
	installes, _ := installesDans(pm.Recherche{}, dirs...)
	lines := make([]string, len(installes))
	for i, p := range installes {
		lines[i] = p.Nom + " " + p.Version
	}
	sort.Strings(lines)
	return lines
}

// versionInstallee rend la version en service d'un paquet : pour une formule, celle que
// désigne le lien opt/<nom>, que Homebrew tient à jour. À défaut — cask, qui n'a pas de tel
// lien, ou lien absent ou cassé — c'est le dernier sous-répertoire par ordre alphabétique.
// Vide si le paquet n'a aucun keg (répertoire résiduel après une désinstallation).
func versionInstallee(pkgDir string) string {
	if v := versionLiee(pkgDir); v != "" {
		return v
	}
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return ""
	}
	derniere := ""
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.Name() > derniere {
			derniere = e.Name()
		}
	}
	return derniere
}

// versionLiee lit la version dans <préfixe>/opt/<nom> → ../Cellar/<nom>/<version>. La cible
// doit désigner un keg présent de ce paquet-ci : un cask peut porter le nom d'une formule, et
// opt/<nom> suivre une formule renommée. Seuls les noms se comparent, car Cellar peut
// lui-même être un lien, que Homebrew résout avant d'écrire la cible.
func versionLiee(pkgDir string) string {
	racine, nom := filepath.Split(pkgDir)
	racine = filepath.Clean(racine)
	cible, err := os.Readlink(filepath.Join(filepath.Dir(racine), "opt", nom))
	if err != nil {
		return ""
	}
	keg, version := filepath.Split(filepath.Clean(cible))
	keg = filepath.Clean(keg)
	if filepath.Base(keg) != nom || filepath.Base(filepath.Dir(keg)) != filepath.Base(racine) {
		return ""
	}
	if !existe(filepath.Join(pkgDir, version)) {
		return ""
	}
	return version
}

// cachedLines renvoie les lignes de `brew <args>`, mises en cache <ttl>. Le fichier
// de cache accélère massivement les invocations répétées (chaque appel du widget).
func cachedLines(cacheName string, ttl time.Duration, args ...string) []string {
	if lines, frais := pm.Cached(cacheName, ttl); frais {
		return lines
	}

	out, err := pm.Run(Path(), args...)
	if err != nil {
		// En cas d'échec, on se rabat sur un cache périmé s'il existe.
		lines, _ := pm.Cached(cacheName, ttl)
		return lines
	}
	lines := pm.SplitLines(out)
	_ = pm.Store(cacheName, lines)
	return lines
}

// warmInstalled remplit le cache des installés — et seulement là où il sert : quand
// Cellar et Caskroom ne donnent rien (préfixe inattendu), Load se rabat dessus. Ailleurs,
// ce cache n'est jamais lu, et `brew list` coûterait 300 ms pour rien.
func warmInstalled() {
	p := prefix()
	if len(installedFromDirs(filepath.Join(p, "Cellar"), filepath.Join(p, "Caskroom"))) > 0 {
		return
	}
	cachedLines("installed", 0, "list", "--versions")
}

// ficIndex est le catalogue trié : formulae et casks réunis, une fois, par `warm`
// (ADR-0013). Les deux listes brutes restent en cache : elles disent de quand date ce que
// brew a répondu, et servent tant que l'index n'est pas là.
const ficIndex = "brew-index"

// veiller demande un réchauffement si le catalogue est périmé. La durée est celle que Warm
// applique : avec deux durées différentes, un `brew_ttl` long faisait demander, une fois par
// minute, un réchauffement qui ne refaisait rien.
func veiller() {
	ttl := ttlCatalogue()
	if !pm.IndexAJour(ficIndex, pm.Source{Fichier: "formulae", TTL: ttl}, pm.Source{Fichier: "casks", TTL: ttl}) {
		pm.TriggerWarm()
	}
}

// Load rend le catalogue entier.
func Load() *pm.Catalog { return Chercher(pm.Recherche{}) }

// Chercher rend la partie du catalogue que demande une frappe, à partir des fichiers de
// cache — et sans jamais appeler brew, qui coûte une bonne seconde là où l'on rend un cadre
// à chaque frappe. Un cache périmé est utilisé tel quel et déclenche un réchauffement
// détaché, qui le refera pour la frappe suivante (même règle que winget, cf. TriggerWarm).
//
// Les installés, eux, sont lus sur le disque à chaque fois : toujours frais, et pour un
// coût négligeable (cf. installesDans).
func Chercher(r pm.Recherche) *pm.Catalog {
	veiller()
	index, ok := pm.LireIndex(ficIndex, r)
	if !ok {
		// Premier lancement après une mise à jour de jigger : les listes brutes sont là,
		// l'index pas encore. On le bâtit en mémoire, le temps que `warm` le dépose.
		formulae, _ := pm.Cached("formulae", ttlCatalogue())
		casks, _ := pm.Cached("casks", ttlCatalogue())
		index = pm.NouvelIndex(fusionner(formulae, casks))
	}

	p := prefix()
	installes, lus := installesDans(r, filepath.Join(p, "Cellar"), filepath.Join(p, "Caskroom"))
	if !lus {
		// Préfixe inattendu (ou vraiment rien d'installé) : on repasse par le cache que
		// `warm` a rempli avec `brew list --versions`.
		lignes, _ := pm.Cached("installed", ttlCatalogue())
		installes = lireInstalles(lignes)
	}

	cat := index.Catalogue(r, installes)
	if index.Vide() {
		// Première utilisation : le réchauffement vient d'être lancé, mais il dure une
		// seconde ou deux. Mieux vaut le dire que d'annoncer « aucun candidat ».
		cat.Note = i18n.T("popup.catalog_brew")
	}
	return cat
}

// fusionner réunit les deux listes de Homebrew en lignes d'index. Un nom que portent les
// deux garde la première, celle de la formula : seul un cask *pur* est un cask aux yeux de
// la complétion — c'est lui, et lui seul, qui réclame `--cask`.
func fusionner(formulae, casks []string) []string {
	lignes := make([]string, 0, len(formulae)+len(casks))
	for _, n := range formulae {
		lignes = append(lignes, pm.LigneIndex(n, pm.BadgeFormula, ""))
	}
	for _, n := range casks {
		lignes = append(lignes, pm.LigneIndex(n, pm.BadgeCask, ""))
	}
	return lignes
}

// lireInstalles lit des noms simples (« git ») ou des lignes « nom version » : le premier
// champ est le nom, le second (s'il existe) la version.
func lireInstalles(lignes []string) []pm.Installe {
	installes := make([]pm.Installe, 0, len(lignes))
	for _, l := range lignes {
		nom, version, _ := strings.Cut(l, " ")
		installes = append(installes, pm.Installe{Nom: nom, Version: strings.TrimSpace(version), Badge: pm.BadgeFormula})
	}
	return installes
}

// NewCatalog construit un catalogue à partir des trois listes de Homebrew. `installed`
// accepte ce que lireInstalles accepte (sortie de `brew list --versions`).
func NewCatalog(formulae, casks, installed []string) *pm.Catalog {
	return pm.NouvelIndex(fusionner(formulae, casks)).Catalogue(pm.Recherche{}, lireInstalles(installed))
}
