package config

import (
	"fmt"
	"os"
	"strings"
)

// Shell dit pour quel langage l'export est écrit.
type Shell int

const (
	Zsh Shell = iota
	PowerShell
)

// Export rend les lignes que le greffon évalue au chargement.
//
// Ce que cette fonction émet est un CONTRAT qui traverse deux langages de shell. Le projet
// s'est déjà fait prendre par une apostrophe non échappée, qui tronquait des messages dans
// les deux langues sur un chemin qu'aucun test n'exerçait. Les valeurs sont donc citées
// selon les règles de chaque shell, et la vérification se fait par **exécution** dans un
// vrai zsh et un vrai pwsh, jamais par relecture (spec §4).
//
// Trois cas, selon qui lit le réglage :
//
//   - Greffon : la valeur du fichier, s'il en fixe une et que le shell n'a rien posé ;
//   - Binaire : jamais de valeur — le binaire lit le fichier lui-même. Mais une variable
//     posée dans le shell sans `export`, comme les guides le disent, ne l'atteindrait pas :
//     sous zsh, on émet donc de quoi l'exporter si elle est posée (#204) ;
//   - LesDeux : les deux.
//
// Ce que le shell a posé l'emporte toujours sur le fichier (ADR-0003). Le test se fait dans
// le code émis, et non ici : ce processus ne voit que les variables exportées, et prendrait
// un `JIGGER_ROWS=12` sans `export` pour une absence (#206).
//
// Dériver ces lignes de Declares, plutôt que de tenir une liste dans le greffon, couvre
// d'office le prochain réglage et ceux que les gestionnaires déclarent. PowerShell n'en a
// pas besoin : `$env:` est déjà l'environnement des processus fils.
func Export(f *Fichier, sh Shell) string {
	var b strings.Builder
	for _, r := range Declares {
		valeur, prov := Resoudre(os.Getenv(r.Env()), f.Valeur(r.Cle), r.Defaut)
		// Ce qui vient de l'environnement y est déjà : le réémettre ne servirait qu'à
		// écraser une valeur par elle-même, et masquerait un `JIGGER_ROWS=3 zsh`.
		if prov == DeLEnvironnement {
			continue
		}
		// Un défaut n'a pas besoin d'être dicté : le greffon a le même. On ne dicte que ce
		// que le fichier a réellement fixé, et seulement au greffon.
		dicter := prov == DuFichier && r.Portee != Binaire
		switch {
		case sh == PowerShell:
			if dicter {
				fmt.Fprintf(&b, "$env:%s = %s\n", r.Env(), citerPowerShell(valeur))
			}
		case r.Portee == Greffon:
			if dicter {
				fmt.Fprintf(&b, "if [ -z \"${%s-}\" ]; then export %s=%s; fi\n",
					r.Env(), r.Env(), citerPosix(valeur))
			}
		default:
			// ${X-} et `if` plutôt que $X et `&&` : ces lignes s'évaluent dans le shell de
			// l'utilisateur, qui peut avoir posé `nounset` ou `errexit`.
			fmt.Fprintf(&b, "if [ -n \"${%s-}\" ]; then export %s", r.Env(), r.Env())
			if dicter {
				fmt.Fprintf(&b, "; else export %s=%s", r.Env(), citerPosix(valeur))
			}
			b.WriteString("; fi\n")
		}
	}
	return b.String()
}

// citerPosix cite pour zsh et tout shell POSIX : apostrophes simples, et la seule séquence
// qui compte — une apostrophe interne se ferme, s'échappe et se rouvre. Rien d'autre n'a de
// sens à l'intérieur d'apostrophes simples, pas même $ ni `.
func citerPosix(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// citerPowerShell cite pour PowerShell : apostrophes simples également, où seule
// l'apostrophe se double. À l'intérieur, $ et ` sont inertes — contrairement aux guillemets
// doubles, qui interpoleraient.
func citerPowerShell(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
