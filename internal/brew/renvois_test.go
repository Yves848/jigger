package brew

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

func ecrire(t *testing.T, chemin, texte string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(chemin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(chemin, []byte(texte), 0o644); err != nil {
		t.Fatal(err)
	}
}

// poserHomebrew fabrique ce que Homebrew 7 laisse sur le disque : le cache de son API, et un
// tap qui a ses propres alias. Les formes sont celles relevées le 25 décembre 2026.
func poserHomebrew(t *testing.T) (cache, depot string) {
	t.Helper()
	cache, depot = t.TempDir(), t.TempDir()
	ecrire(t, filepath.Join(cache, "api", "formula_aliases.txt"), "dash|dash-shell\ngpg|gnupg\npython|python@3.15\n")
	charge, _ := json.Marshal(map[string]any{"casks": map[string]any{}, "cask_renames": map[string]string{"cursor": "grok-build-app"}})
	enveloppe, _ := json.Marshal(map[string]any{"payload": string(charge), "signatures": []string{}})
	ecrire(t, filepath.Join(cache, "api", "internal", "packages.arm64_golden_gate.jws.json"), string(enveloppe))

	tap := filepath.Join(depot, "Library", "Taps", "yves", "homebrew-outils")
	ecrire(t, filepath.Join(tap, "Formula", "wgetter.rb"), "")
	ecrire(t, filepath.Join(tap, "formula_renames.json"), `{"vieux-wgetter": "wgetter"}`)
	ecrire(t, filepath.Join(tap, "cask_renames.json"), `{"vieille-app": "app"}`)
	if err := os.Mkdir(filepath.Join(tap, "Aliases"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../Formula/wgetter.rb", filepath.Join(tap, "Aliases", "wg")); err != nil {
		t.Skip("pas de lien symbolique ici : ", err)
	}
	return cache, depot
}

func TestLireAliases(t *testing.T) {
	assertLines(t, lireAliases(poserHomebrew(t)), []string{
		"dash\tF>dash-shell", "gpg\tF>gnupg", "python\tF>python@3.15",
		"cursor\tC>grok-build-app",
		"wg\tF>yves/outils/wgetter",
		"vieux-wgetter\tF>yves/outils/wgetter",
		"vieille-app\tC>yves/outils/app",
	})
}

// Un nom porté deux fois est celui que brew choisirait : la formule, puis l'alias de formule,
// puis le cask.
func TestFusionnerDepartageLesHomonymes(t *testing.T) {
	assertLines(t, pm.Trier(fusionner(
		[]string{"dash-shell", "git", "yves/outils/git", "yves/outils/wgetter"},
		[]string{"cursor", "dash", "git"},
		[]string{"cursor\tC>grok-build-app", "dash\tF>dash-shell", "git\tF>autre"},
	)), []string{
		"cursor\tC", "dash\tF>dash-shell", "dash-shell\tF", "git\tF",
		"wgetter\tF>yves/outils/wgetter", "yves/outils/git\tF", "yves/outils/wgetter\tF",
	})
}

// Le cask « dash » est installé. Son nom est aussi l'alias d'une formule, et c'est elle que
// `brew reinstall dash` installerait sans `--cask`.
func TestUnCaskInstalleHomonymeDUnAliasResteUnCask(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	prefixe := t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", prefixe)
	mkKeg(t, filepath.Join(prefixe, "Caskroom"), "dash", "8.0")
	if err := pm.StoreTrie(ficIndex, []string{"dash\tF>dash-shell", "dash-shell\tF"}); err != nil {
		t.Fatal(err)
	}

	cat := Chercher(pm.Recherche{Debut: "dash", Mot: "dash", Installes: true})
	if got := (Manager{}).Insert(cat, "reinstall", "brew reinstall ", "dash"); got != "--cask dash" {
		t.Errorf("reinstall : %q", got)
	}
	// À l'installation, la ligne parle de la formule, et le cask n'y change rien.
	cat = Chercher(pm.Recherche{Debut: "dash", Mot: "dash"})
	if got := (Manager{}).Insert(cat, "install", "brew install ", "dash"); got != "dash" {
		t.Errorf("install : %q", got)
	}
	if cat.Installed["dash"] || cat.Renvois["dash"].Vers != "dash-shell" {
		t.Errorf("« dash » passe pour la formule installée : %v, %v", cat.Installed, cat.Renvois)
	}
}

// Le nom court d'un paquet de tap est celui de son dossier dans Cellar : installé, c'est lui,
// pas un renvoi vers lui-même.
func TestLeNomCourtDUnTapEstLePaquetInstalle(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	prefixe := t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", prefixe)
	mkKeg(t, filepath.Join(prefixe, "Cellar"), "wgetter", "1.2")
	if err := pm.StoreTrie(ficIndex, fusionner([]string{"yves/outils/wgetter"}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	for _, installes := range []bool{false, true} {
		cat := Chercher(pm.Recherche{Debut: "wget", Mot: "wget", Installes: installes})
		if !cat.Installed["wgetter"] || cat.Version("wgetter") != "1.2" || !cat.Renvois["wgetter"].Aucun() {
			t.Errorf("installés seulement=%v : %v %v %v", installes, cat.Installed, cat.Versions, cat.Renvois)
		}
	}
}

// Homebrew a changé ses fichiers : `jigger warm` le dit, et garde les alias d'avant.
func TestWarmDitQuAucunAliasNEstTrouve(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	cache, depot := poserHomebrew(t)
	bin := filepath.Join(t.TempDir(), "brew")
	ecrire(t, bin, "#!/bin/sh\ncase $1 in --cache) echo '"+cache+"' ;; --repository) echo '"+depot+"' ;; esac\n")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+":"+os.Getenv("PATH"))
	if Path() != bin {
		t.Skip("un vrai Homebrew est installé ici : ", Path())
	}

	lignes, err := warmAliases()
	if err != nil || len(lignes) != 7 {
		t.Fatalf("%d alias, %v", len(lignes), err)
	}
	for _, d := range []string{filepath.Join(cache, "api"), filepath.Join(depot, "Library")} {
		if err := os.RemoveAll(d); err != nil {
			t.Fatal(err)
		}
	}
	lignes, err = warmAliases()
	if err == nil || !strings.Contains(err.Error(), cache) {
		t.Errorf("rien de trouvé, et l'erreur est %v", err)
	}
	if len(lignes) != 7 {
		t.Errorf("les alias d'avant sont perdus : %q", lignes)
	}
}
