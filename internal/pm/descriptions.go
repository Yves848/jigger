package pm

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Descripteur est le contrat optionnel d'un gestionnaire qui sait dire ce qu'est un paquet.
// Le popup ne le demande que pour le candidat courant, à chaque frappe : une seule fiche à
// chercher, jamais la liste à lire.
//
// Une description inconnue est une chaîne vide, et la ligne reste ce qu'elle était. C'est le
// cas de tout l'AUR et de winget, dont les listes ne donnent que des noms.
type Descripteur interface {
	Description(nom, badge string) string
}

// Description rend celle d'un candidat, prête à afficher.
//
// Elle vient de n'importe qui — l'auteur d'un tap, d'un bucket — et finit dans le terminal :
// ce qui ne s'imprime pas est retiré, séquences d'échappement et inversions de sens
// d'écriture comprises, et les blancs sont réduits à un espace.
func Description(m Manager, it Item) string {
	d, ok := m.(Descripteur)
	if !ok {
		return ""
	}
	nom := it.Name
	if it.Renvoi.Vers != "" {
		nom = it.Renvoi.Vers // « gpg » n'a pas de description, « gnupg » en a une
	}
	texte := []rune(d.Description(nom, it.Badge))
	return imprimable(string(texte[:min(len(texte), descriptionMax)]))
}

func imprimable(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// descriptionMax borne une description : bien plus que n'en montre le popup, et assez
// peu pour qu'une fiche tienne toujours dans le bloc que LireFiche relit.
const descriptionMax = 200

// StoreDescriptions range des paires (nom, description) dans un fichier trié. De deux paires
// au même nom, la première gagne.
func StoreDescriptions(fichier string, paires [][2]string) error {
	lignes := make([]string, 0, len(paires))
	for _, p := range paires {
		texte := []rune(imprimable(p[1]))
		if len(texte) > descriptionMax {
			texte = texte[:descriptionMax]
		}
		lignes = append(lignes, p[0]+"\t"+string(texte))
	}
	return StoreTrie(fichier, lignes)
}

// LireFiche rend ce qu'un fichier trié dit d'un nom exact, sans lire le fichier : une
// dichotomie, puis un bloc. Le second retour est faux si le nom n'y est pas.
func LireFiche(fichier, nom string) (string, bool) {
	f, err := os.Open(filepath.Join(CacheDir(), fichier))
	if err != nil {
		return "", false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !marque(f) || nom == "" {
		return "", false
	}
	debut := borne(f, int64(len(marqueTri)), info.Size(), func(n []byte) bool { return avant(n, nom) })

	// Les homonymes à la casse près se suivent : c'est parmi eux qu'est le nom, ou nulle part.
	bloc := make([]byte, 8192)
	n, _ := f.ReadAt(bloc, debut)
	for reste := bloc[:n]; len(reste) > 0; {
		var ligne []byte
		ligne, reste, _ = bytes.Cut(reste, []byte{'\n'})
		cle, fiche, _ := bytes.Cut(ligne, tabulation)
		if len(cle) != len(nom) || !commence(cle, nom) {
			break
		}
		if string(cle) == nom {
			return string(fiche), true
		}
	}
	return "", false
}
