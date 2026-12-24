package pacman

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// faux écrit un programme qui répond d'une seule façon.
func faux(t *testing.T, corps string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("pacman ne vit pas sous Windows")
	}
	f := filepath.Join(t.TempDir(), "faux")
	if err := os.WriteFile(f, []byte("#!/bin/sh\n"+corps+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// « Rien à mettre à jour » et « pas de réseau » rendent tous deux un code et une sortie vide.
// Prendre le second pour le premier viderait `jg upgrade ⇥` sans un mot.
func TestListerDistingueRienDUnePanne(t *testing.T) {
	for _, c := range []struct {
		nom, corps string
		n          int
		sur, echec bool
	}{
		{"une mise à jour", `echo "zsh 5.9-1 -> 5.9.2-1"`, 1, true, false},
		{"rien, checkupdates", `exit 2`, 0, true, false},
		{"rien, pacman -Qu", `exit 1`, 0, true, false},
		{"pas de réseau", `echo "==> ERROR: Cannot fetch updates" >&2; exit 1`, 0, false, false},
		{"panne en cours de liste", `echo "zsh 5.9-1 -> 5.9.2-1"; exit 3`, 0, false, true},
	} {
		rows, sur, err := lister(pm.BadgeAUR, faux(t, c.corps))
		if len(rows) != c.n || sur != c.sur || (err != nil) != c.echec {
			t.Errorf("%s : %v, sûr=%v, err=%v", c.nom, rows, sur, err)
		}
		if len(rows) > 0 && rows[0].Kind != pm.BadgeAUR {
			t.Errorf("%s : badge %q", c.nom, rows[0].Kind)
		}
	}
}

func TestListesRetardsNeRangeQueLeSur(t *testing.T) {
	bin := filepath.Dir(faux(t, "exit 0"))
	if err := os.Rename(filepath.Join(bin, "faux"), filepath.Join(bin, "yay")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin) // une machine avec yay
	depots := []pm.Package{{Name: "zsh"}}
	if l := ListesRetards(depots, false, nil, true); len(l) != 0 {
		t.Errorf("dépôts incertains : %v", l)
	}
	l := ListesRetards(depots, true, []pm.Package{{Name: "yay-bin"}}, false)
	if _, ok := l["yay"]; ok || len(l["pacman"]) != 1 {
		t.Errorf("AUR incertain : %v", l)
	}
	if l := ListesRetards(depots, true, []pm.Package{{Name: "yay-bin"}}, true); len(l["yay"]) != 2 {
		t.Errorf("dépôts et AUR : %v", l)
	}
	if l := ListesRetards(nil, true, nil, true); l["pacman"] == nil || l["yay"] == nil {
		t.Error("« rien en attente » est devenu « on ne sait pas »")
	}
}

func TestRetardsRecoupesAvecLaBaseLocale(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	base := t.TempDir()
	t.Setenv("JIGGER_PACMAN_LOCAL", base)
	mkPaquet(t, base, "zsh-5.9-1", "acl-2.4.0-1")
	if (Manager{"yay"}).Retards() != nil {
		t.Error("sans liste, on ne sait pas")
	}
	if err := pm.StoreRetards("yay", []pm.Package{
		{Name: "zsh", Version: "5.9-1", Available: "5.9.2-1", Kind: pm.BadgeRepo},
		{Name: "acl", Version: "2.3.0-1", Available: "2.4.0-1", Kind: pm.BadgeRepo}, // mis à jour depuis
		{Name: "parti", Version: "1-1", Available: "2-1", Kind: pm.BadgeAUR},        // désinstallé depuis
	}); err != nil {
		t.Fatal(err)
	}
	if got := New("yay").Retards(); len(got) != 1 || got["zsh"].Nouvelle != "5.9.2-1" {
		t.Errorf("obtenu %v", got)
	}
}
