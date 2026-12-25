package pm

import (
	"bytes"
	"strconv"
	"strings"
)

// Renvoi dit ce que désigne un nom que le gestionnaire accepte, sans que ce soit celui d'un
// paquet : l'alias « python » de Homebrew, le groupe « gnome » de pacman. La valeur zéro est
// celle d'un paquet ordinaire, qui ne désigne que lui-même.
//
// Un renvoi est un nom connu du catalogue comme un autre. Sans lui, le popup ne trouvait
// rien à ce nom et proposait celui d'un autre paquet qui commence pareil, que ⏎ installait
// sans le dire (#211, ADR-0014).
type Renvoi struct {
	// Vers nomme le paquet désigné — ou les paquets, séparés par des espaces, quand
	// plusieurs fournissent le même nom.
	Vers string
	// Groupe compte les paquets d'un groupe ; zéro si ce n'en est pas un.
	Groupe int
}

// Aucun dit que le nom est celui d'un paquet.
func (rv Renvoi) Aucun() bool { return rv == Renvoi{} }

// NomCourt rend le dernier segment d'un nom : « jigger » pour « yves/cocktails/jigger ».
func NomCourt(nom string) string { return nom[strings.LastIndexByte(nom, '/')+1:] }

// Dans l'index, un renvoi s'écrit à la suite du badge :
//
//	python	F>python@3.15
//	gnome	R>*60
//
// Et non dans un champ de plus : un jigger plus ancien, installé à côté, lit le même fichier
// et prendrait ce champ pour un nom qualifié à insérer. Il ne voit ici qu'un badge inconnu.
const (
	signeRenvoi = ">"
	signeGroupe = "*" // aucun nom de paquet ne commence ainsi
)

// LigneRenvoi compose la ligne d'index d'un nom qui en désigne un autre.
func LigneRenvoi(nom, badge, vers string) string {
	return LigneIndex(nom, badge+signeRenvoi+vers, "")
}

// LigneGroupe compose celle d'un groupe de n paquets.
func LigneGroupe(nom, badge string, n int) string {
	return LigneRenvoi(nom, badge, signeGroupe+strconv.Itoa(n))
}

// lireBadge sépare le badge d'un nom de ce qu'il désigne.
func lireBadge(champ string) (badge string, rv Renvoi) {
	badge, vers, renvoi := strings.Cut(champ, signeRenvoi)
	if !renvoi {
		return champ, Renvoi{}
	}
	if n, groupe := strings.CutPrefix(vers, signeGroupe); groupe {
		rv.Groupe, _ = strconv.Atoi(n)
		return badge, rv
	}
	return badge, Renvoi{Vers: vers}
}

// AjouterRenvoi déclare un renvoi que l'index ne porte pas. Un paquet du même nom l'emporte.
func (c *Catalog) AjouterRenvoi(nom, badge string, rv Renvoi) {
	if _, connu := c.Badges[nom]; connu {
		return
	}
	c.Add(nom, badge)
	c.Renvois[nom] = rv
}

// Connait dit si un nom, pris en entier, est connu du gestionnaire — y compris quand la
// recherche ne visait que des installés, et qu'il n'en est pas un.
func (c *Catalog) Connait(nom string) bool {
	_, connu := c.Badges[nom]
	return connu || c.MotConnu
}

// Renvoyer dit quels renvois sont installés : ceux dont l'est ce qu'ils désignent, et seul le
// gestionnaire le sait. Quand la recherche ne visait que des installés, elle les fait aussi
// entrer dans le catalogue, qui ne porte alors que les paquets lus sur le disque.
func (ix Index) Renvoyer(cat *Catalog, r Recherche, installe func(nom string, rv Renvoi) bool) {
	if r.Installes && !r.SansRenvois {
		avant := len(cat.Names)
		ix.renvois(func(nom, badge string, rv Renvoi) {
			if r.Retient(nom) && installe(nom, rv) {
				cat.AjouterRenvoi(nom, badge, rv)
			}
		})
		if len(cat.Names) > avant {
			cat.Sort()
		}
	}
	for nom, rv := range cat.Renvois {
		if installe(nom, rv) {
			cat.Installed[nom] = true
		}
	}
}

// renvois appelle f sur chaque renvoi de l'index. Ils sont quelques centaines parmi des
// milliers de noms — 147 000 pour yay —, et aucun nom ne contient leur signe : on saute de
// l'un à l'autre sans regarder le reste.
func (ix Index) renvois(f func(nom, badge string, rv Renvoi)) {
	for i := 0; i < len(ix.lignes); {
		n := bytes.IndexByte(ix.lignes[i:], signeRenvoi[0])
		if n < 0 {
			return
		}
		ligne, suite := ix.ligne(i + bytes.LastIndexByte(ix.lignes[i:i+n], '\n') + 1)
		i = suite
		nom, reste, _ := strings.Cut(string(ligne), "\t")
		champ, _, _ := strings.Cut(reste, "\t")
		if badge, rv := lireBadge(champ); !rv.Aucun() {
			f(nom, badge, rv)
		}
	}
}
