package complete

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pacman"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/ssh"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// fauxCatalogue est un vrai gestionnaire qui rend un catalogue donné, et compte les
// recherches qu'on y fait.
type fauxCatalogue struct {
	sansCatalogue
	cat      *pm.Catalog
	demandes *int
}

func (f fauxCatalogue) Chercher(pm.Recherche) *pm.Catalog { *f.demandes++; return f.cat }

// Quand aucun nom ne commence par le mot, ceux qui le contiennent sont proposés (#220). Dès
// qu'un seul commence par lui, la réponse est celle d'avant.
func TestChercherPartoutQuandRienNeCommenceParLeMot(t *testing.T) {
	compterWarm(t)
	cat := pacman.NewCatalog(
		[]string{"extra vlc-player 1-1", "extra Player-X 1-1", "extra musicplayer 1-1", "extra firefox 1-1"},
		[]string{"5kplayer", "aplayer-git"},
		[]string{"musicplayer 1-1"},
	)
	n := 0
	yay := fauxCatalogue{sansCatalogue{pacman.New("yay"), t}, cat, &n}
	for _, c := range []struct {
		ligne     string
		want      string
		partout   bool
		recherche int
	}{
		// Un nom commence par le mot : rien ne change, et rien n'est cherché en plus.
		{"yay -S player", "Player-X", false, 1},
		{"yay -S fire", "firefox", false, 1},
		// Aucun : les dépôts d'abord, puis l'AUR, comme partout.
		{"yay -S layer", "musicplayer Player-X vlc-player 5kplayer aplayer-git", true, 2},
		{"yay -S LAYER", "musicplayer Player-X vlc-player 5kplayer aplayer-git", true, 2},
		// Une ligne qui ne vise que des installés n'en montre pas d'autres.
		{"yay -Rns player", "musicplayer", true, 2},
		{"yay -S zzqxw", "", true, 2},
		{"yay -S l.yer", "", true, 2}, // le mot est un texte, pas un motif
		// Le mot vide, un drapeau, une opération : pas de recherche.
		{"yay -S --nstall", "", false, 0},
		{"yay ns", "", false, 0},
	} {
		n = 0
		res := partoutNatif(c.ligne, yay, 0)
		if got := noms(res.Items); got != c.want || res.Partout != c.partout || n != c.recherche {
			t.Errorf("%q\n  obtenu  %q partout=%v, %d recherche(s)\n  attendu %q partout=%v, %d",
				c.ligne, got, res.Partout, n, c.want, c.partout, c.recherche)
		}
	}

	for _, c := range []struct {
		ligne, want string
		partout     bool
	}{
		{"jg install player", "Player-X", false},
		{"jg install layer", "musicplayer Player-X vlc-player 5kplayer aplayer-git", true},
		{"jg uninstall player", "musicplayer", true},
		{"jg nstall", "", false},
	} {
		res := partoutFacade(c.ligne, []pm.Manager{yay}, 0)
		if got := noms(res.Items); got != c.want || res.Partout != c.partout {
			t.Errorf("%q : %q partout=%v, attendu %q partout=%v", c.ligne, got, res.Partout, c.want, c.partout)
		}
	}

	// Complete, lui, ne change pas : c'est à l'appelant de demander la recherche élargie.
	if res := completerNatif("yay -S layer", yay, mode{}); len(res.Items) != 0 || res.Partout {
		t.Errorf("sans la demander : %q partout=%v", noms(res.Items), res.Partout)
	}
}

// Avec plusieurs gestionnaires, un seul nom qui commence par le mot suffit à garder la
// réponse ordinaire : sinon ⏎ aurait à choisir entre deux sortes de candidats.
func TestPartoutSeJugeSurTousLesGestionnaires(t *testing.T) {
	compterWarm(t)
	n := 0
	w := pm.NewCatalog()
	for _, nom := range []string{"Fire.Fox", "Camp.Fire"} {
		w.Add(nom, pm.BadgeWinget)
	}
	dispo := []pm.Manager{
		fauxCatalogue{sansCatalogue{winget.New(), t}, w, &n},
		fauxCatalogue{sansCatalogue{pacman.New("yay"), t}, pacman.NewCatalog([]string{"extra campfire 1-1"}, nil, nil), &n},
	}
	if res := partoutFacade("jg install fire", dispo, 0); noms(res.Items) != "Fire.Fox" || res.Partout {
		t.Errorf("%q partout=%v", noms(res.Items), res.Partout)
	}
	if res := partoutFacade("jg install ire", dispo, 0); noms(res.Items) != "Camp.Fire campfire Fire.Fox" || !res.Partout {
		t.Errorf("%q partout=%v", noms(res.Items), res.Partout)
	}
}

// Deux cas où il ne faut pas élargir : un gestionnaire qui a mieux à dire (son catalogue est
// en préparation), et ssh, qui se tait plutôt que de proposer autre chose (ADR-0006).
func TestPartoutLaisseLaNoteEtLeSilence(t *testing.T) {
	compterWarm(t)
	n := 0
	vide := pm.NewCatalog()
	vide.Note = "catalogue en préparation…"
	m := fauxCatalogue{sansCatalogue{pacman.New("yay"), t}, vide, &n}
	if res := partoutNatif("yay -S layer", m, 0); res.Note != vide.Note || res.Partout || n != 1 {
		t.Errorf("note %q partout=%v, %d recherche(s)", res.Note, res.Partout, n)
	}

	hotes := pm.NewCatalog()
	hotes.Add("serveur", "")
	n = 0
	s := fauxCatalogue{sansCatalogue{ssh.New("ssh"), t}, hotes, &n}
	if res := partoutNatif("ssh erveur", s, 0); !res.Silencieux || len(res.Items) != 0 || res.Partout {
		t.Errorf("ssh : %+v", res.Items)
	}
}
