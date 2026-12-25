package facade

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/scoop"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// La mise en évidence commence au premier segment qui diffère, et jamais au milieu d'un
// nombre : « 134 → 135 » n'est pas un changement de « 4 » en « 5 ».
func TestDebutDuChangement(t *testing.T) {
	for _, c := range []struct{ avant, apres, change string }{
		{"4.15.8", "4.15.9", "9"},
		{"2.4.134", "2.4.135", "135"},
		{"1.32.23", "1.32.24", "24"},
		{"2.3", "2.4", "4"},
		{"2.54.0", "3.0.0", "3.0.0"},
		{"1.90.0_1", "1.92.0", "92.0"},
		{"9.6.2", "9.6.2_1", "1"},
		{"1:2.3-1", "1:2.3-2", "2"},
		{"1:2.3-1", "2:2.3-1", "2:2.3-1"},
		{"1.1.1w", "1.1.1x", "1x"},
		{"1.2-3", "1.2.3", "3"},
		{"1.0", "1.0.0", "0"},
		{"", "1.2", "1.2"},
		{"< 1.2.3", "1.2.5", "5"},
		{"1.0-é1", "1.0-é2", "é2"},
		// Rien de neuf dans la nouvelle version : elle ne fait que perdre sa fin.
		{"2.0-rc1", "2.0", ""},
		{"1.2", "1.2", ""},
	} {
		if got := c.apres[debutDuChangement(c.avant, c.apres):]; got != c.change {
			t.Errorf("%q → %q : ressort %q, attendu %q", c.avant, c.apres, got, c.change)
		}
	}
}

// enCouleur pose un profil de couleur et la langue le temps d'un test.
func enCouleur(t *testing.T, p termenv.Profile) {
	t.Helper()
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	ancien := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(p)
	t.Cleanup(func() { lipgloss.SetColorProfile(ancien) })
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestObsoletesMontreCeQuiChange(t *testing.T) {
	// Le tableau s'imprime sur le fond du terminal : ses couleurs sont celles du thème de
	// l'utilisateur, quel que soit le nombre de couleurs disponibles.
	for _, p := range []termenv.Profile{termenv.ANSI, termenv.ANSI256, termenv.TrueColor} {
		enCouleur(t, p)
		out := FormaterObsoletes(lignes(), "jg upgrade")
		for _, attendu := range []string{
			"\x1b[2mPAQUET\x1b[0m", "\x1b[2mACTUEL\x1b[0m", "\x1b[2mDISPO\x1b[0m", "\x1b[2mPM\x1b[0m",
			"\nfd       \x1b[2m10.1.0\x1b[0m  10.\x1b[1;32m2.0\x1b[0m  scoop\n",
			"\nGit.Git  \x1b[2m2.54.0\x1b[0m  2.\x1b[1;32m55.0\x1b[0m  winget\n",
			"\n\n\x1b[2m2 paquets à mettre à jour · \x1b[0mjg upgrade\n",
		} {
			if !strings.Contains(out, attendu) {
				t.Errorf("profil %v : %q manque dans\n%q", p, attendu, out)
			}
		}
	}
}

// Le tableau coloré est celui de toujours, plus des couleurs et un total : mêmes colonnes,
// mêmes largeurs, au caractère près.
func TestObsoletesNeBougePasLeTableau(t *testing.T) {
	enCouleur(t, termenv.TrueColor)
	for _, rows := range [][]pm.Package{
		lignes(), lignes()[:1],
		{{Name: "zoé", Version: "1.0", Available: "10.0.0"}, {Name: "a", Available: "2"}},
	} {
		nu := sgr.ReplaceAllString(FormaterObsoletes(rows, ""), "")
		if table := Formater("outdated", rows, false); !strings.HasPrefix(nu, table+"\n") {
			t.Errorf("sans ses couleurs :\n%q\ndevrait commencer par :\n%q", nu, table)
		}
	}
}

func TestTotalDesObsoletes(t *testing.T) {
	enCouleur(t, termenv.Ascii)
	for _, c := range []struct {
		rows          []pm.Package
		commande, fin string
	}{
		{lignes(), "jg upgrade", "\n\n2 paquets à mettre à jour · jg upgrade\n"},
		{lignes()[:1], "jg upgrade --pm scoop", "\n\n1 paquet à mettre à jour · jg upgrade --pm scoop\n"},
		{lignes(), "", "\n\n2 paquets à mettre à jour\n"},
	} {
		if out := FormaterObsoletes(c.rows, c.commande); !strings.HasSuffix(out, c.fin) {
			t.Errorf("fin attendue %q dans\n%q", c.fin, out)
		}
	}
}

// nommeur ne met à jour que ce qu'on lui nomme, comme un plugin qui déclare « {arg} ».
type nommeur struct{ brew.Manager }

func (nommeur) Cmd() string { return "nommeur" }
func (nommeur) Verbs() map[pm.Verb]pm.Binding {
	return map[pm.Verb]pm.Binding{"upgrade": {Native: []string{"upgrade", pm.MarqueurUn}}}
}

// La commande proposée doit faire ce que le total annonce : tout mettre à jour. Elle se tait
// dès qu'un gestionnaire qu'elle lancerait ne sait pas le faire sans qu'on nomme un paquet.
func TestCommandeDeMiseAJour(t *testing.T) {
	b, s, w, n := brew.Manager{}, scoop.Manager{}, winget.Manager{}, nommeur{}
	de := func(pms ...string) (rows []pm.Package) {
		for _, p := range pms {
			rows = append(rows, pm.Package{Name: "x", PM: p})
		}
		return rows
	}
	for _, c := range []struct {
		quoi    string
		rows    []pm.Package
		args    []string
		forcePM string
		mgrs    []pm.Manager
		attendu string
	}{
		{"brew met tout à jour", de("brew"), nil, "", []pm.Manager{b}, "jg upgrade"},
		{"scoop aussi", de("scoop", "brew"), nil, "", []pm.Manager{s, b}, "jg upgrade"},
		{"la restriction se garde", de("scoop"), nil, "scoop", []pm.Manager{s, b}, "jg upgrade --pm scoop"},
		{"winget aussi", de("winget", "scoop"), nil, "", []pm.Manager{w, s}, "jg upgrade"},
		{"un plugin veut un nom", de("nommeur"), nil, "", []pm.Manager{n}, ""},
		{"… même sans rien à lui", de("scoop"), nil, "", []pm.Manager{s, n}, ""},
		{"… mais pas si on l'écarte", de("scoop"), nil, "scoop", []pm.Manager{s, n}, "jg upgrade --pm scoop"},
		{"liste restreinte par un argument", de("brew"), []string{"--cask"}, "", []pm.Manager{b}, ""},
		{"un gestionnaire liste sans savoir mettre à jour", de("brew", "mespa"), nil, "", []pm.Manager{b}, ""},
		{"personne", nil, nil, "", nil, ""},
	} {
		if got := commandeDeMiseAJour(c.rows, c.args, c.forcePM, c.mgrs); got != c.attendu {
			t.Errorf("%s : %q, attendu %q", c.quoi, got, c.attendu)
		}
	}
}
