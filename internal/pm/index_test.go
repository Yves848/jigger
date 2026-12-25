package pm

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// catalogueFabrique rend n noms distincts, avec les pièges d'un vrai catalogue : casses
// mêlées et noms qui ne diffèrent que par elle, noms qui sont le début d'un autre, signes
// rangés avant et après les lettres, quelques noms accentués.
func catalogueFabrique(n int) (lignes []string, installes []Installe) {
	alea := rand.New(rand.NewSource(215))
	syllabes := []string{"fire", "fox", "Git", "py", "lib", "X", "ré", "nö", "vim", "0", "7z", "K"}
	signes := []string{"-", "_", ".", "+", "@", "", ""}
	vus := map[string]bool{}
	for len(lignes) < n {
		nom := ""
		for range 1 + alea.Intn(4) {
			nom += syllabes[alea.Intn(len(syllabes))] + signes[alea.Intn(len(signes))]
		}
		if alea.Intn(3) > 0 {
			nom += fmt.Sprint(alea.Intn(n))
		}
		switch alea.Intn(6) {
		case 0:
			nom = strings.ToUpper(nom)
		case 1:
			nom = strings.ToLower(nom)
		}
		if vus[nom] {
			continue
		}
		vus[nom] = true
		badge, qualifie := []string{BadgeRepo, BadgeAUR}[alea.Intn(2)], ""
		if alea.Intn(40) == 0 {
			qualifie = "extra/" + nom
		}
		lignes = append(lignes, LigneIndex(nom, badge, qualifie))
		if alea.Intn(500) == 0 {
			installes = append(installes, Installe{nom, fmt.Sprintf("1.%d", alea.Intn(99)), BadgeAUR})
		}
	}
	for _, nom := range []string{"fire-maison", "Zz-maison", "0-maison"} { // hors catalogue
		installes = append(installes, Installe{nom, "1.0", BadgeAUR})
	}
	return lignes, installes
}

// parBalayage est ce que jigger faisait à chaque frappe avant l'ADR-0013 : lire toutes les
// lignes, bâtir les tables, trier, puis balayer. C'est la référence, écrite sans rien
// reprendre de l'index.
func parBalayage(lignes []string, installes []Installe) *Catalog {
	cat := NewCatalog()
	for _, l := range lignes {
		champs := strings.Split(l+"\t\t", "\t")
		cat.Add(champs[0], champs[1])
		if champs[2] != "" {
			cat.Qualified[champs[0]] = champs[2]
		}
	}
	for _, p := range installes {
		cat.MarkInstalled(p.Nom, p.Version, p.Badge)
	}
	cat.Sort()
	return cat
}

type fiche struct {
	Nom, Badge, Version, Qualifie string
	Installe                      bool
	bas                           string // le nom en minuscules, calculé une fois
}

// fiches met un catalogue à plat ; filtrer en garde ce que jigger proposerait.
func fiches(cat *Catalog, installes bool) []fiche {
	noms := cat.Names
	if installes {
		noms = cat.InstalledNames()
	}
	out := make([]fiche, len(noms))
	for i, n := range noms {
		out[i] = fiche{n, cat.Badges[n], cat.Versions[n], cat.Qualified[n], cat.Installed[n], strings.ToLower(n)}
	}
	return out
}

func filtrer(fs []fiche, garde func(bas string) bool) []fiche {
	out := []fiche{}
	for _, f := range fs {
		if garde(f.bas) {
			out = append(out, f)
		}
	}
	return out
}

// Un candidat qui manque ne se signale par rien : la recherche doit rendre, à l'identique,
// ce que rendait le balayage — noms, ordre, badges, versions, marques d'installé.
func TestLaRechercheRendCeQueRendaitLeBalayage(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	lignes, installes := catalogueFabrique(150_000)
	balaye := parBalayage(lignes, installes)
	reference := map[bool][]fiche{false: fiches(balaye, false), true: fiches(balaye, true)}

	rand.New(rand.NewSource(1)).Shuffle(len(lignes), func(i, j int) { lignes[i], lignes[j] = lignes[j], lignes[i] })
	if err := StoreTrie("essai", lignes); err != nil {
		t.Fatal(err)
	}
	lire := func(r Recherche) *Catalog {
		t.Helper()
		ix, ok := LireIndex("essai", r)
		if !ok || ix.Vide() {
			t.Fatalf("catalogue trié illisible, ou donné pour vide (%+v)", r)
		}
		return ix.Catalogue(r, installes)
	}

	mots := []string{"", "f", "fire", "FIRE", "firefox", "fire-", "fire-m", "git", "Git.", "x", "0", "7z",
		"zz", "zzz", "~", "-", "é", "RÉ", "ré", "nö", "K", "firefoxfirefoxfirefoxx"}
	alea := rand.New(rand.NewSource(2))
	for range 300 { // des noms réels, coupés n'importe où, dans une casse ou l'autre
		nom, _, _ := strings.Cut(lignes[alea.Intn(len(lignes))], "\t")
		runes := []rune(nom)
		mot := string(runes[:min(len(runes), 4+alea.Intn(len(runes)))]) // assez long pour peu de noms
		if alea.Intn(2) == 0 {
			mot = strings.ToUpper(mot)
		}
		mots = append(mots, mot)
	}
	for _, mot := range mots {
		for _, seulInstalles := range []bool{false, true} {
			debut := strings.ToLower(mot)
			garde := func(bas string) bool { return strings.HasPrefix(bas, debut) }
			cat := lire(Recherche{Debut: mot, Installes: seulInstalles})
			got := filtrer(fiches(cat, seulInstalles), garde)
			want := filtrer(reference[seulInstalles], garde)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("mot %q (installés=%v) : %d candidat(s), attendu %d", mot, seulInstalles, len(got), len(want))
			}
		}
	}

	// Le mot n'importe où dans le nom (#220) — et dans le nom seulement : « extra » est
	// partout dans les noms qualifiés, « R » et « A » dans les badges.
	for _, mot := range append([]string{"ox7", "OX7", "extra", "\t", "e", "-git", "3", "öx", "É"}, mots[22:52]...) {
		bas := strings.ToLower(mot)
		for _, seulInstalles := range []bool{false, true} {
			garde := func(nom string) bool { return strings.Contains(nom, bas) }
			got := fiches(lire(Recherche{Contient: mot, Installes: seulInstalles}), seulInstalles)
			if want := filtrer(reference[seulInstalles], garde); !reflect.DeepEqual(got, want) {
				t.Fatalf("contient %q (installés=%v) : %d candidat(s), attendu %d", mot, seulInstalles, len(got), len(want))
			}
		}
	}

	// Le filtre qui regarde chaque nom : la regex d'aujourd'hui.
	garde := func(n string) bool { return strings.Contains(strings.ToLower(n), "ox7") }
	got := fiches(lire(Recherche{Garde: garde}), false)
	want := filtrer(reference[false], garde)
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("filtre par nom : %d candidat(s), attendu %d", len(got), len(want))
	}
}

// Le fichier et la recherche doivent ranger avec la même règle. Un tri octet à octet, lui,
// placerait toutes les capitales avant les minuscules — et ferait disparaître des noms.
func TestStoreTrieRangeCommeLaRecherche(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	if err := StoreTrie("essai", []string{"zsh\tR", "Git.Git\tW", "git\tR", "acl\tR", "git\tA", "Alpha\tR", "git-lfs\tR"}); err != nil {
		t.Fatal(err)
	}
	ix, _ := LireIndex("essai", Recherche{})
	var noms []string
	ix.Parcourir(Recherche{}, func(nom, badge, _ string) { noms = append(noms, nom+":"+badge) })
	want := []string{"acl:R", "Alpha:R", "git:R", "git-lfs:R", "Git.Git:W", "zsh:R"} // le premier « git » gagne
	if !slices.Equal(noms, want) {
		t.Errorf("obtenu %v, attendu %v", noms, want)
	}
}

// Un fichier sans la marque — écrit par une version d'avant, ou par autre chose — n'est pas
// cherché : rien ne dit qu'il est trié.
func TestUnFichierSansMarqueNEstPasCherche(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	if err := Store("essai", []string{"zsh\tR", "acl\tR"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := LireIndex("essai", Recherche{}); ok {
		t.Error("un fichier sans marque a été accepté")
	}
	if _, ok := LireIndex("absent", Recherche{}); ok {
		t.Error("un fichier absent a été accepté")
	}
}

// Le budget d'une frappe : quelques millisecondes au plus, sur le plus gros catalogue que
// jigger rencontre. « balayage » est ce que ce même geste coûtait avant l'ADR-0013.
func BenchmarkCatalogue150000(b *testing.B) {
	b.Setenv("JIGGER_CACHE_DIR", b.TempDir())
	lignes, installes := catalogueFabrique(150_000)
	if err := StoreTrie("essai", lignes); err != nil {
		b.Fatal(err)
	}
	b.Run("recherche", func(b *testing.B) {
		for b.Loop() {
			r := Recherche{Debut: "firef"}
			ix, _ := LireIndex("essai", r)
			ix.Catalogue(r, installes)
		}
	})
	b.Run("installes", func(b *testing.B) {
		for b.Loop() {
			r := Recherche{Installes: true}
			ix, _ := LireIndex("essai", r)
			ix.Catalogue(r, installes)
		}
	})
	b.Run("entier", func(b *testing.B) {
		for b.Loop() {
			r := Recherche{}
			ix, _ := LireIndex("essai", r)
			ix.Catalogue(r, installes)
		}
	})
	b.Run("nombre", func(b *testing.B) {
		for b.Loop() {
			r := Recherche{Seuil: 300, SansRenvois: true}
			ix, _ := LireIndex("essai", r)
			ix.Catalogue(r, installes)
		}
	})
	b.Run("balayage", func(b *testing.B) {
		for b.Loop() {
			data, _ := os.ReadFile(filepath.Join(CacheDir(), "essai"))
			for _, n := range parBalayage(SplitLines(data)[1:], installes).Names {
				CommencePar(n, "firef")
			}
		}
	})
}

// Une ligne plus longue que le bloc de lecture ne doit ni bloquer la recherche ni la fausser.
func TestLesLignesDemesureesSeCherchentAussi(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	long := strings.Repeat("m", 9000)
	lignes := []string{long + "\tR", "zsh\tR"}
	for i := range 2000 {
		lignes = append(lignes, fmt.Sprintf("a%04d\tR", i), fmt.Sprintf("x%04d\tR", i))
	}
	if err := StoreTrie("essai", lignes); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		debut string
		n     int
	}{{"a", 2000}, {"a19", 100}, {"mm", 1}, {long, 1}, {long + "m", 0}, {"x0000", 1}, {"z", 1}, {"zz", 0}, {"0", 0}} {
		r := Recherche{Debut: c.debut}
		ix, _ := LireIndex("essai", r)
		if got := len(ix.Catalogue(r, nil).Names); got != c.n {
			t.Errorf("début de %d caractère(s) %.6q : %d nom(s), attendu %d", len(c.debut), c.debut, got, c.n)
		}
	}
}

// Au-delà du seuil, le nombre seul — et le même que celui de la liste : les lignes du
// catalogue, plus les installés qu'il ne connaît pas, chacun compté une fois (#225).
func TestAuDelaDuSeuilSeulLeNombreEstRendu(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	lignes, installes := catalogueFabrique(20_000)
	nom, _, _ := strings.Cut(lignes[0], "\t")
	installes = append(installes,
		Installe{"fire-maison", "2.0", BadgeAUR}, // hors catalogue, listé deux fois
		Installe{nom, "1.0", BadgeAUR}, Installe{nom, "1.1", BadgeAUR},
		Installe{"FIRE-MAISON", "1.0", BadgeAUR}, // un autre nom, à la casse près
		Installe{"", "1.0", BadgeAUR})
	balaye := parBalayage(lignes, append(installes, Installe{"homonyme", "1.0", BadgeCask}))

	// Les renvois ne comptent pas, sauf si un paquet installé porte le même nom : c'est lui
	// que la liste montre (ADR-0014).
	installes = append(installes, Installe{"homonyme", "1.0", BadgeCask})
	lignes = append(lignes, LigneRenvoi("un-alias", BadgeFormula, nom), LigneRenvoi("homonyme", BadgeFormula, nom),
		LigneGroupe("un-groupe", BadgeRepo, 58))
	if err := StoreTrie("essai", lignes); err != nil {
		t.Fatal(err)
	}

	for _, seulInstalles := range []bool{false, true} {
		n := len(fiches(balaye, seulInstalles))
		for _, c := range []struct{ seuil, nombre, noms int }{
			{0, 0, n}, {n + 1, 0, n}, {n, 0, n}, {n - 1, n, 0}, {1, n, 0},
		} {
			r := Recherche{Installes: seulInstalles, SansRenvois: true, Seuil: c.seuil}
			ix, _ := LireIndex("essai", r)
			cat := ix.Catalogue(r, installes)
			if cat.EnNombre != c.nombre || len(cat.Names) != c.noms {
				t.Errorf("installés=%v, seuil %d : nombre %d et %d nom(s), attendu %d et %d",
					seulInstalles, c.seuil, cat.EnNombre, len(cat.Names), c.nombre, c.noms)
			}
		}
	}

	// Une recherche qui ne prend pas tout rend toujours ses noms.
	for _, r := range []Recherche{{Debut: "f"}, {Contient: "f"}, {Garde: func(string) bool { return true }}} {
		r.Seuil, r.SansRenvois = 1, true
		ix, _ := LireIndex("essai", r)
		if cat := ix.Catalogue(r, installes); cat.EnNombre != 0 || len(cat.Names) < 2 {
			t.Errorf("%+v : nombre %d et %d nom(s)", r, cat.EnNombre, len(cat.Names))
		}
	}
}
