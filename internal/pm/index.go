package pm

import (
	"bytes"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Le catalogue trié, et la recherche dedans (ADR-0013).
//
// Un gestionnaire dépose son catalogue dans un seul fichier, trié par nom : trouver ceux
// qui commencent par un mot est alors une recherche dichotomique, et le catalogue entier
// n'est plus reconstruit à chaque frappe. `yay -S fire` lisait 147 000 noms et bâtissait
// deux tables pour en montrer huit.
//
// Une ligne par paquet, champs séparés par des tabulations, les deux derniers facultatifs :
//
//	nom	badge	nom qualifié
//	firefox	R
//	rustup	R	extra/rustup
//
// Un nom qui n'est pas celui d'un paquet dit, à la suite du badge, ce qu'il désigne (cf.
// Renvoi).

// marqueTri ouvre un fichier trié. Une recherche dichotomique dans un fichier mal trié ne
// se trompe pas bruyamment : elle fait **disparaître des candidats**. Ranger les lignes et
// poser cette marque sont donc un seul geste, celui de StoreTrie, et un fichier qui ne la
// porte pas n'est jamais cherché — il est refait. Changer la règle de tri (LessFold), c'est
// changer ce numéro.
const marqueTri = "#jigger-tri-1\n"

// Recherche dit quels noms d'un catalogue une frappe demande. La valeur zéro les demande
// tous.
type Recherche struct {
	// Debut retient les noms qui commencent par ce texte, sans égard à la casse.
	Debut string
	// Contient retient les noms où ce texte se trouve, n'importe où et sans égard à la casse.
	Contient string
	// Garde retient les noms pour lesquels elle rend vrai ; nil les retient tous. Elle
	// oblige à regarder chaque nom, là où Debut va droit au but.
	Garde func(nom string) bool
	// Installes ne retient que les paquets installés.
	Installes bool
	// SansRenvois laisse de côté les noms qui ne sont pas ceux d'un paquet (cf. Renvoi).
	SansRenvois bool
	// Mot est le mot tapé, quelle que soit la façon de le chercher. Il ne retient rien : il
	// demande en plus si, pris en entier, c'est un nom connu (cf. Catalog.Connait).
	Mot string
	// Seuil, s'il n'est pas nul, dit qu'au-delà de tant de noms leur nombre suffit : le
	// catalogue rendu peut alors n'avoir que lui (Catalog.EnNombre). Il ne vaut que pour une
	// recherche qui prend tout sauf les renvois. Un gestionnaire peut l'ignorer et rendre les
	// noms.
	Seuil int
}

// Retient dit si un nom répond à la recherche, sans juger s'il est installé.
func (r Recherche) Retient(nom string) bool {
	return CommencePar(nom, r.Debut) && contientTexte(nom, r.Contient) && (r.Garde == nil || r.Garde(nom))
}

// CommencePar dit si un nom commence par un texte, sans égard à la casse.
func CommencePar(nom, debut string) bool {
	return strings.HasPrefix(strings.ToLower(nom), strings.ToLower(debut))
}

func contientTexte(nom, texte string) bool {
	return texte == "" || strings.Contains(strings.ToLower(nom), strings.ToLower(texte))
}

// Chercheur est le contrat optionnel d'un gestionnaire qui sait rendre une partie de son
// catalogue sans le lire en entier (ADR-0013). Le catalogue rendu contient au moins tous
// les noms que la recherche retient ; il peut en contenir d'autres, l'appelant filtre.
//
// L'oublier ne fausse rien : la recherche retombe sur Load, plus lente et complète.
type Chercheur interface {
	Chercher(Recherche) *Catalog
}

// Chercher rend la partie du catalogue d'un gestionnaire qui répond à la recherche — ou
// tout le catalogue, s'il ne sait pas faire mieux.
func Chercher(m Manager, r Recherche) *Catalog {
	if c, ok := m.(Chercheur); ok {
		return c.Chercher(r)
	}
	return m.Load()
}

// Index est un catalogue trié, ou la partie qu'une recherche en a lue.
type Index struct {
	lignes []byte
	vide   bool // le catalogue entier est vide
}

// LigneIndex compose la ligne d'un paquet.
func LigneIndex(nom, badge, qualifie string) string {
	switch {
	case qualifie != "":
		return nom + "\t" + badge + "\t" + qualifie
	case badge != "":
		return nom + "\t" + badge
	}
	return nom
}

// Trier range des lignes d'index selon LessFold et retire les doublons. De deux lignes au
// même nom, la première donnée gagne : les gestionnaires listent leurs sources par ordre de
// priorité, comme pour Catalog.Add.
func Trier(lignes []string) []string {
	type entree struct{ nom, ligne string }
	entrees := make([]entree, 0, len(lignes))
	for _, l := range lignes {
		if nom, _, _ := strings.Cut(l, "\t"); nom != "" {
			entrees = append(entrees, entree{nom, l})
		}
	}
	sort.SliceStable(entrees, func(i, j int) bool { return LessFold(entrees[i].nom, entrees[j].nom) })

	out := make([]string, 0, len(entrees))
	for i, e := range entrees {
		if i == 0 || e.nom != entrees[i-1].nom {
			out = append(out, e.ligne)
		}
	}
	return out
}

// NouvelIndex bâtit un index en mémoire, depuis des lignes dans n'importe quel ordre.
func NouvelIndex(lignes []string) Index {
	var b strings.Builder
	for _, l := range Trier(lignes) {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return Index{lignes: []byte(b.String()), vide: b.Len() == 0}
}

// StoreTrie range des lignes et les dépose dans le cache, sous la marque qui autorise à y
// chercher. C'est le seul endroit qui écrit un catalogue trié.
func StoreTrie(name string, lignes []string) error {
	return Store(name, append([]string{strings.TrimSuffix(marqueTri, "\n")}, Trier(lignes)...))
}

// LireIndex relit d'un catalogue trié ce que la recherche regardera : les noms qui commencent
// par son début, ou tout. Le second retour est faux si le fichier manque ou ne porte pas la
// marque : l'appelant repart alors de ses listes brutes.
//
// La dichotomie se fait dans le fichier, par petits blocs. Le lire en entier — 2,5 Mo pour
// yay — coûtait trois fois la recherche elle-même.
func LireIndex(name string, r Recherche) (Index, bool) {
	f, err := os.Open(filepath.Join(CacheDir(), name))
	if err != nil {
		return Index{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !marque(f) {
		return Index{}, false
	}

	debut, fin := int64(len(marqueTri)), info.Size()
	ix := Index{vide: debut == fin}
	if r.Debut != "" && estASCII(r.Debut) {
		debut = borne(f, debut, fin, func(nom []byte) bool { return avant(nom, r.Debut) })
		fin = borne(f, debut, fin, func(nom []byte) bool { return avant(nom, r.Debut) || commence(nom, r.Debut) })
	}
	ix.lignes = make([]byte, fin-debut)
	if _, err := io.ReadFull(io.NewSectionReader(f, debut, fin-debut), ix.lignes); err != nil {
		return Index{}, false
	}
	return ix, true
}

// marque dit si un fichier commence par la marque des catalogues triés.
func marque(f io.ReaderAt) bool {
	entete := make([]byte, len(marqueTri))
	n, _ := f.ReadAt(entete, 0)
	return n == len(entete) && string(entete) == marqueTri
}

// borne rend le début de la première ligne de [bas, haut) dont le nom ne vérifie pas
// `precede`, ou `haut`. Les lignes qui le vérifient sont toutes avant les autres : c'est ce
// que le tri garantit. `bas` et `haut` sont des débuts de ligne.
func borne(f io.ReaderAt, bas, haut int64, precede func(nom []byte) bool) int64 {
	bloc := make([]byte, 4096)
	for haut-bas > int64(len(bloc)) {
		// Le milieu tombe n'importe où : c'est la ligne suivante qu'on regarde.
		milieu := bas + (haut-bas)/2
		n, _ := f.ReadAt(bloc, milieu)
		_, suite, _ := bytes.Cut(bloc[:n], []byte{'\n'})
		ligne, _, entiere := bytes.Cut(suite, []byte{'\n'})
		position := milieu + int64(n-len(suite))
		if !entiere || position >= haut {
			break // une ligne plus longue que le bloc, ou plus de ligne : on finit en mémoire
		}
		nom, _, _ := bytes.Cut(ligne, tabulation)
		if precede(nom) {
			bas = position + int64(len(ligne)) + 1
		} else {
			haut = position
		}
	}

	reste := make([]byte, haut-bas)
	n, _ := f.ReadAt(reste, bas)
	for reste = reste[:n]; len(reste) > 0; {
		ligne, suite, _ := bytes.Cut(reste, []byte{'\n'})
		nom, _, _ := bytes.Cut(ligne, tabulation)
		if !precede(nom) {
			break
		}
		bas += int64(len(reste) - len(suite))
		reste = suite
	}
	return bas
}

// Vide dit si le catalogue ne contient aucun paquet — et non si la recherche n'en a trouvé
// aucun.
func (ix Index) Vide() bool { return ix.vide }

// Parcourir appelle f sur chaque nom que la recherche retient, dans l'ordre du tri.
func (ix Index) Parcourir(r Recherche, f func(nom, badge, qualifie string)) {
	// L'ordre du fichier ne connaît que la casse ASCII. Un début accentué (« É ») se
	// cherche donc en regardant tout : rare, et juste.
	if !estASCII(r.Debut) {
		debut, garde := strings.ToLower(r.Debut), r.Garde
		r = Recherche{Contient: r.Contient, Garde: func(nom string) bool {
			return strings.HasPrefix(strings.ToLower(nom), debut) && (garde == nil || garde(nom))
		}}
	}
	sauter := func(i int) int { return i }
	if r.Contient != "" && estASCII(r.Contient) {
		sauter = ix.contenant(r.Contient)
	}
	for i := sauter(ix.debut(r.Debut)); i < len(ix.lignes); {
		ligne, suite := ix.ligne(i)
		i = sauter(suite)
		octets, reste, _ := bytes.Cut(ligne, tabulation)
		if !commence(octets, r.Debut) {
			return // trié : plus aucun nom ne commencera ainsi
		}
		if nom := string(octets); contientTexte(nom, r.Contient) && (r.Garde == nil || r.Garde(nom)) {
			badge, qualifie, _ := strings.Cut(string(reste), "\t")
			f(nom, badge, qualifie)
		}
	}
}

// contenant rend de quoi aller, depuis un début de ligne, à la prochaine ligne où `texte`
// apparaît, sans égard à la casse. Le texte peut s'y trouver ailleurs que dans le nom : à
// l'appelant de vérifier.
//
// Un texte rare saute ainsi d'un nom à l'autre. Regarder chacun des 147 000 noms de yay
// coûtait 35 ms par frappe.
func (ix Index) contenant(texte string) func(int) int {
	minuscules := func(source []byte) []byte {
		out := make([]byte, len(source))
		for i, c := range source {
			out[i] = bas(c)
		}
		return out
	}
	lignes, cherche := minuscules(ix.lignes), minuscules([]byte(texte))
	return func(i int) int {
		n := bytes.Index(lignes[i:], cherche)
		if n < 0 {
			return len(lignes)
		}
		return i + bytes.LastIndexByte(lignes[i:i+n], '\n') + 1
	}
}

// Trouver rend la fiche d'un nom exact.
func (ix Index) Trouver(nom string) (badge, qualifie string, ok bool) {
	for i := ix.debut(nom); i < len(ix.lignes); {
		ligne, suite := ix.ligne(i)
		i = suite
		n, reste, _ := bytes.Cut(ligne, tabulation)
		if !commence(n, nom) || len(n) != len(nom) {
			return "", "", false
		}
		if string(n) == nom { // et non un homonyme à la casse près
			badge, qualifie, _ = strings.Cut(string(reste), "\t")
			return badge, qualifie, true
		}
	}
	return "", "", false
}

// connait dit si un nom entier est dans l'index, sans égard à la casse.
func (ix Index) connait(nom string) bool {
	ligne, _ := ix.ligne(ix.debut(nom)) // le plus court des noms qui commencent ainsi
	trouve, _, _ := bytes.Cut(ligne, tabulation)
	return len(trouve) == len(nom) && commence(trouve, nom)
}

var tabulation = []byte{'\t'}

// ligne rend la ligne qui commence en i, sans son saut, et la position de la suivante.
func (ix Index) ligne(i int) (ligne []byte, suite int) {
	n := bytes.IndexByte(ix.lignes[i:], '\n')
	if n < 0 {
		return ix.lignes[i:], len(ix.lignes)
	}
	return ix.lignes[i : i+n], i + n + 1
}

// debut rend la position de la première ligne dont le nom ne vient pas avant `texte` : la
// première qui commence par lui, s'il y en a une.
func (ix Index) debut(texte string) int {
	bas, haut := 0, len(ix.lignes)
	for bas < haut {
		// Le milieu tombe n'importe où : on recule au début de sa ligne.
		milieu := bas + (haut-bas)/2
		milieu = bas + bytes.LastIndexByte(ix.lignes[bas:milieu], '\n') + 1
		ligne, suite := ix.ligne(milieu)
		nom, _, _ := bytes.Cut(ligne, tabulation)
		if avant(nom, texte) {
			bas = suite
		} else {
			haut = milieu
		}
	}
	return bas
}

// avant dit si un nom se range avant `texte` — la règle de LessFold, moins le départage à
// la casse, qui n'a pas de sens pour un début de nom.
func avant(nom []byte, texte string) bool {
	for i := 0; i < len(nom) && i < len(texte); i++ {
		if x, y := bas(nom[i]), bas(texte[i]); x != y {
			return x < y
		}
	}
	return len(nom) < len(texte)
}

// commence est CommencePar pour un début en ASCII, sans allocation.
func commence(nom []byte, debut string) bool {
	if len(nom) < len(debut) {
		return false
	}
	for i := range len(debut) {
		if bas(nom[i]) != bas(debut[i]) {
			return false
		}
	}
	return true
}

func estASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// Installe est un paquet installé tel que le gestionnaire le constate. Badge sert à celui
// que le catalogue ne connaît pas.
type Installe struct{ Nom, Version, Badge string }

// Catalogue bâtit ce que la recherche demande : les lignes retenues, et les installés
// marqués. Un installé absent du catalogue y entre avec son propre badge.
//
// Au-delà de r.Seuil noms, elle n'en rend que le nombre : bâtir les tables de 164 000 paquets
// pour les compter coûtait 150 ms à la frappe qui précède la première lettre (#225).
func (ix Index) Catalogue(r Recherche, installes []Installe) *Catalog {
	if r.Seuil > 0 && r.SansRenvois && r.Debut == "" && r.Contient == "" && r.Garde == nil {
		if n := ix.compter(r.Installes, installes); n > r.Seuil {
			cat := NewCatalog()
			cat.EnNombre = n
			return cat
		}
	}

	n := 0
	if r.Debut == "" && r.Contient == "" && r.Garde == nil && !r.Installes {
		n = bytes.Count(ix.lignes, []byte{'\n'})
	}
	cat := NewCatalogDe(n)
	poser := func(nom, champ, qualifie string) {
		badge, renvoi := lireBadge(champ)
		if !renvoi.Aucun() {
			if r.SansRenvois {
				return
			}
			cat.Renvois[nom] = renvoi
		}
		cat.Names = append(cat.Names, nom)
		cat.Badges[nom] = badge
		if qualifie != "" {
			cat.Qualified[nom] = qualifie
		}
	}
	if !r.Installes {
		ix.Parcourir(r, poser)
	} else if r.Mot != "" {
		cat.MotConnu = ix.connait(r.Mot)
	}

	ajouts := false
	for _, p := range installes {
		if p.Nom == "" || !r.Retient(p.Nom) {
			continue
		}
		if _, connu := cat.Badges[p.Nom]; !connu {
			badge, qualifie, ok := "", "", false
			if r.Installes { // l'index n'a pas été parcouru : la fiche se cherche au nom
				badge, qualifie, ok = ix.Trouver(p.Nom)
			}
			if _, renvoi := lireBadge(badge); !ok || !renvoi.Aucun() {
				badge, qualifie = p.Badge, "" // ce qui est installé est un paquet, pas un renvoi
			}
			poser(p.Nom, badge, qualifie)
			ajouts = true
		} else if rv, renvoi := cat.Renvois[p.Nom]; renvoi {
			// Un nom, deux choses. Le nom court d'un paquet de tap est ce paquet-là, installé.
			// Sinon c'est un homonyme : le cask « dash » est installé, mais la ligne parle de
			// la formule dont « dash » est l'alias.
			if NomCourt(rv.Vers) != p.Nom {
				continue
			}
			delete(cat.Renvois, p.Nom)
		}
		cat.Installed[p.Nom] = true
		if p.Version != "" {
			cat.Versions[p.Nom] = p.Version
		}
	}
	if ajouts {
		cat.Sort()
	}
	return cat
}

// compter rend le nombre de noms qu'aurait le catalogue entier sans ses renvois, ou ses seuls
// installés, sans le bâtir : un nom par ligne de paquet, plus les installés qui n'ont pas la
// leur. Un paquet installé qui porte le nom d'un renvoi est de ceux-là, comme dans Catalogue.
func (ix Index) compter(seulInstalles bool, installes []Installe) int {
	n := 0
	if !seulInstalles {
		n = bytes.Count(ix.lignes, []byte{'\n'})
		ix.renvois(func(string, string, Renvoi) { n-- })
	}
	vus := make(map[string]bool, len(installes))
	for _, p := range installes {
		if p.Nom == "" || vus[p.Nom] {
			continue
		}
		vus[p.Nom] = true
		if !seulInstalles {
			champ, _, connu := ix.Trouver(p.Nom)
			if _, renvoi := lireBadge(champ); connu && renvoi.Aucun() {
				continue
			}
		}
		n++
	}
	return n
}

// Source est une liste brute dont un catalogue trié est tiré, et sa durée de validité.
type Source struct {
	Fichier string
	TTL     time.Duration
}

// SansAge est la durée d'une source que rien ne périme : elle doit seulement exister, et ne
// pas être plus récente que le catalogue. C'est celle d'une liste refaite avec une autre, dont
// l'âge est déjà surveillé.
const SansAge = time.Duration(math.MaxInt64)

// IndexAJour dit si un catalogue trié peut servir sans être refait : il existe, aucune de
// ses sources n'est périmée, et aucune n'est plus récente que lui. Regarder les sources, et
// pas seulement le fichier trié, est voulu : `warm` le réécrit même quand le gestionnaire
// n'a pas répondu, et sa seule date ferait passer une vieille liste pour fraîche.
//
// Un fichier sans la marque n'est pas un catalogue trié : il est à refaire tout de suite,
// pas quand il aura l'âge de l'être.
func IndexAJour(index string, sources ...Source) bool {
	f, err := os.Open(filepath.Join(CacheDir(), index))
	if err != nil {
		return false
	}
	defer f.Close()
	if !marque(f) {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	for _, s := range sources {
		src, err := os.Stat(filepath.Join(CacheDir(), s.Fichier))
		if err != nil || time.Since(src.ModTime()) >= s.TTL || src.ModTime().After(info.ModTime()) {
			return false
		}
	}
	return true
}
