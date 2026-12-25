package brew

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// ficAliases porte les noms que Homebrew accepte et que `brew formulae` et `brew casks` ne
// disent pas : alias de formules (`python`), anciens noms de formules et de casks. Écrit par
// `warm`, en lignes d'index (cf. pm.LigneRenvoi), puis réuni au catalogue par fusionner.
const ficAliases = "brew-aliases"

// warmAliases relit les alias en même temps que les listes de noms. Homebrew n'a aucune
// commande pour les donner tous : `brew info --json=v2` le ferait, en vingt secondes par
// liste. On lit donc les fichiers que `brew update` a déposés, à commencer par celui dont le
// script de Homebrew se sert lui-même (ADR-0014).
//
// Rien trouvé est une erreur, et elle se dit : Homebrew a déplacé ses fichiers, et sans alias
// `brew install python` retomberait sur python-argcomplete sans que rien ne le montre. Le
// fichier d'avant reste en place ; faute d'en avoir un, un vide évite de tout refaire à
// chaque minute.
func warmAliases() (lignes []string, err error) {
	cache, depot := chemin("--cache"), chemin("--repository")
	if lignes = lireAliases(cache, depot); len(lignes) > 0 {
		return lignes, pm.Store(ficAliases, lignes)
	}
	lignes, _ = pm.Cached(ficAliases, pm.SansAge)
	if cache == "" {
		return lignes, nil // brew ne répond pas : ce n'est pas ici que ça se dit
	}
	if len(lignes) == 0 {
		err = pm.Store(ficAliases, nil)
	}
	return lignes, errors.Join(errors.New(i18n.Tf("cli.warm_no_alias", filepath.Join(cache, "api"))), err)
}

// chemin rend un dossier de Homebrew, que lui seul sait situer. La réponse vient de son
// script d'entrée : quelques millisecondes, sans Ruby.
func chemin(option string) string {
	out, err := pm.Run(Path(), option)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// lireAliases réunit ce que disent le cache de l'API et les taps locaux.
func lireAliases(cache, depot string) []string {
	var lignes []string
	ajouter := func(badge, tap string, noms map[string]string) {
		for _, alias := range slices.Sorted(maps.Keys(noms)) {
			if vers := noms[alias]; alias != "" && vers != "" {
				lignes = append(lignes, pm.LigneRenvoi(alias, badge, tap+vers))
			}
		}
	}

	formules := map[string]string{}
	texte, _ := os.ReadFile(filepath.Join(cache, "api", "formula_aliases.txt"))
	for _, l := range pm.SplitLines(texte) {
		alias, vers, _ := strings.Cut(l, "|")
		formules[alias] = vers
	}
	ajouter(pm.BadgeFormula, "", formules)
	ajouter(pm.BadgeCask, "", casksRenommes(cache))

	taps, _ := filepath.Glob(filepath.Join(depot, "Library", "Taps", "*", "*"))
	for _, tap := range taps {
		// Les paquets de homebrew/core et homebrew/cask se nomment sans leur tap.
		nom := filepath.Base(filepath.Dir(tap)) + "/" + strings.TrimPrefix(filepath.Base(tap), "homebrew-") + "/"
		if nom == "homebrew/core/" || nom == "homebrew/cask/" {
			nom = ""
		}
		ajouter(pm.BadgeFormula, nom, liens(filepath.Join(tap, "Aliases")))
		ajouter(pm.BadgeFormula, nom, table(filepath.Join(tap, "formula_renames.json")))
		ajouter(pm.BadgeCask, nom, table(filepath.Join(tap, "cask_renames.json")))
	}
	return lignes
}

// casksRenommes lit les anciens noms de casks. Ils ne sont que dans le fichier de l'API,
// 17 Mo de JSON dans du JSON, un par plateforme : le plus récent est celui dont brew se sert.
func casksRenommes(cache string) map[string]string {
	fichiers, _ := filepath.Glob(filepath.Join(cache, "api", "internal", "packages.*.jws.json"))
	recent, date := "", time.Time{}
	for _, f := range fichiers {
		if info, err := os.Stat(f); err == nil && info.ModTime().After(date) {
			recent, date = f, info.ModTime()
		}
	}
	var enveloppe struct{ Payload string }
	var paquets struct {
		CaskRenames map[string]string `json:"cask_renames"`
	}
	octets, _ := os.ReadFile(recent)
	if json.Unmarshal(octets, &enveloppe) == nil {
		_ = json.Unmarshal([]byte(enveloppe.Payload), &paquets)
	}
	return paquets.CaskRenames
}

// liens lit les alias d'un tap : des liens symboliques vers le fichier de la formule.
func liens(dossier string) map[string]string {
	noms := map[string]string{}
	entrees, _ := os.ReadDir(dossier)
	for _, e := range entrees {
		if vers, err := os.Readlink(filepath.Join(dossier, e.Name())); err == nil {
			noms[e.Name()] = strings.TrimSuffix(filepath.Base(vers), ".rb")
		}
	}
	return noms
}

func table(fichier string) map[string]string {
	noms := map[string]string{}
	octets, _ := os.ReadFile(fichier)
	_ = json.Unmarshal(octets, &noms)
	return noms
}
