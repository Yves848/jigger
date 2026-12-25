package complete

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/brew"
	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/scoop"
	"gitlab.yg-devworks.com/yves/jigger/internal/winget"
)

// prefixeBrew installe des paquets fictifs (« Cellar/wget/1.25 ») et range un catalogue.
func prefixeBrew(t *testing.T, chemins ...string) string {
	t.Helper()
	p := t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", p)
	for _, c := range chemins {
		if err := os.MkdirAll(filepath.Join(p, filepath.FromSlash(c)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for nom, lignes := range map[string][]string{"formulae": {"atool", "wget", "git", "gitui", "zsh"}, "casks": {"kitty"}} {
		if err := pm.Store(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// noter range une liste de paquets en retard, vieille de `age`.
func noter(t *testing.T, cmd string, age time.Duration, rows ...pm.Package) {
	t.Helper()
	if err := pm.StoreRetards(cmd, rows); err != nil {
		t.Fatal(err)
	}
	quand := time.Now().Add(-age)
	if err := os.Chtimes(filepath.Join(pm.CacheDir(), cmd+"-outdated"), quand, quand); err != nil {
		t.Fatal(err)
	}
}

func retard(nom, ancienne, nouvelle, badge string) pm.Package {
	return pm.Package{Name: nom, Version: ancienne, Available: nouvelle, Kind: badge}
}

// lignes met des candidats à plat : « wget 1.25 → 1.26 », « git 2.55 ».
func lignes(items []Item) string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name + " " + it.Version
		if it.Nouvelle != "" {
			out[i] += " → " + it.Nouvelle
		}
	}
	return strings.Join(out, ", ")
}

var parcBrew = []string{"Cellar/git/2.55", "Cellar/gitui/0.27", "Cellar/wget/1.9", "Cellar/wget/1.25", "Caskroom/kitty/0.51.0"}

func TestUpgradeNeProposeQueLesPaquetsEnRetard(t *testing.T) {
	compterWarm(t)
	prefixeBrew(t, parcBrew...)
	noter(t, "brew", 0, retard("wget", "1.25", "1.26", pm.BadgeFormula), retard("kitty", "0.51.0", "0.51.1", pm.BadgeCask),
		retard("gitui", "0.27", "0.28", pm.BadgeFormula))

	for _, c := range []struct {
		ligne string
		regex bool
		veut  string
	}{
		{ligne: "brew upgrade ", veut: "gitui 0.27 → 0.28, kitty 0.51.0 → 0.51.1, wget 1.25 → 1.26"},
		{ligne: "jg upgrade ", veut: "gitui 0.27 → 0.28, kitty 0.51.0 → 0.51.1, wget 1.25 → 1.26"},
		// Un paquet que la liste ne connaît pas se propose dès qu'on tape son nom : elle peut
		// avoir une heure, et ne doit cacher aucune mise à jour possible.
		{ligne: "brew upgrade gi", veut: "git 2.55, gitui 0.27 → 0.28"},
		{ligne: "jg upgrade gi", veut: "git 2.55, gitui 0.27 → 0.28"},
		{ligne: "brew upgrade ^git$", regex: true, veut: "git 2.55"},
		// Les autres lignes qui portent sur les installés ne changent pas.
		{ligne: "brew uninstall ", veut: "git 2.55, gitui 0.27, kitty 0.51.0, wget 1.9"},
	} {
		var res Result
		if strings.HasPrefix(c.ligne, "jg") {
			res = completerFacade(c.ligne, []pm.Manager{brew.New()}, mode{regex: c.regex})
		} else {
			res = completerNatif(c.ligne, brew.New(), mode{regex: c.regex})
		}
		if got := lignes(res.Items); got != c.veut {
			t.Errorf("%q\n  obtenu  %s\n  attendu %s", c.ligne, got, c.veut)
		}
	}
}

// Sans liste, ou avec une liste trop vieille pour renseigner, le popup est celui d'avant.
func TestUpgradeSansListeProposeLesInstalles(t *testing.T) {
	n := compterWarm(t)
	prefixeBrew(t, parcBrew...)
	tous := "git 2.55, gitui 0.27, kitty 0.51.0, wget 1.9"

	if got := lignes(completerNatif("brew upgrade ", brew.New(), mode{}).Items); got != tous {
		t.Errorf("sans liste : %s", got)
	}
	noter(t, "brew", 25*time.Hour, retard("wget", "1.25", "1.26", pm.BadgeFormula))
	if got := lignes(completerNatif("brew upgrade ", brew.New(), mode{}).Items); got != tous {
		t.Errorf("liste de la veille : %s", got)
	}

	// Une liste vieillie sert encore, et demande qu'on la refasse. Le catalogue, lui, est à
	// jour : c'est bien elle qui le demande.
	noter(t, "brew", 0) // fraîche : `warm` n'appellera pas le vrai brew
	if err := brew.New().Warm(pm.ScopeStale); err != nil {
		t.Fatal(err)
	}
	noter(t, "brew", 2*time.Hour, retard("wget", "1.25", "1.26", pm.BadgeFormula))
	os.Remove(filepath.Join(pm.CacheDir(), "warm.stamp"))
	*n = 0
	if got := lignes(completerNatif("brew upgrade ", brew.New(), mode{}).Items); got != "wget 1.25 → 1.26" {
		t.Errorf("liste de deux heures : %s", got)
	}
	if *n != 1 {
		t.Errorf("liste vieillie : %d réchauffement(s) demandé(s), attendu 1", *n)
	}
}

// La liste vient d'un cache, le disque est à jour : ce qui vient d'être mis à jour, ou
// retiré, la quitte tout de suite.
func TestUnPaquetMisAJourQuitteLaListe(t *testing.T) {
	compterWarm(t)
	p := prefixeBrew(t, parcBrew...)
	noter(t, "brew", 0, retard("wget", "1.25", "1.26", pm.BadgeFormula), retard("kitty", "0.51.0", "0.51.1", pm.BadgeCask),
		retard("gitui", "0.27", "0.28", pm.BadgeFormula))
	voir := func(veut string) {
		t.Helper()
		if got := lignes(completerNatif("brew upgrade ", brew.New(), mode{}).Items); got != veut {
			t.Errorf("obtenu %s, attendu %s", got, veut)
		}
	}

	// brew garde l'ancienne version à côté (HOMEBREW_NO_INSTALL_CLEANUP)…
	if err := os.MkdirAll(filepath.Join(p, "Cellar", "wget", "1.26"), 0o755); err != nil {
		t.Fatal(err)
	}
	voir("gitui 0.27 → 0.28, kitty 0.51.0 → 0.51.1")
	// … ou la retire, et la nouvelle peut être plus récente que celle qu'on attendait.
	if err := os.Rename(filepath.Join(p, "Caskroom", "kitty", "0.51.0"), filepath.Join(p, "Caskroom", "kitty", "0.52.0")); err != nil {
		t.Fatal(err)
	}
	voir("gitui 0.27 → 0.28")
	// Désinstallé.
	if err := os.RemoveAll(filepath.Join(p, "Cellar", "gitui")); err != nil {
		t.Fatal(err)
	}
	voir("")
	if res := completerNatif("brew upgrade ", brew.New(), mode{}); res.Note != i18n.T("popup.no_update") {
		t.Errorf("tout est à jour : note %q", res.Note)
	}
	if res := completerFacade("jg upgrade ", []pm.Manager{brew.New()}, mode{}); res.Note != i18n.T("popup.no_update") {
		t.Errorf("« jg upgrade », tout est à jour : note %q", res.Note)
	}
	if res := completerNatif("brew upgrade zzz", brew.New(), mode{}); res.Note != "" {
		t.Errorf("un mot sans résultat : note %q", res.Note)
	}

	// Un préfixe où rien ne se lit ne dément rien : on ne sait pas, on ne cache pas.
	t.Setenv("HOMEBREW_PREFIX", filepath.Join(p, "ailleurs"))
	if err := pm.Store("installed", []string{"wget 1.25"}); err != nil {
		t.Fatal(err)
	}
	voir("wget 1.25")
}

func TestUpgradeChezWingetEtScoop(t *testing.T) {
	compterWarm(t)
	if err := pm.Store("winget-installed", []string{"Git.Git\t2.55.0", "Zed.Zed\t1.0", "Vim.Vim\t9.1", "Sans.Version"}); err != nil {
		t.Fatal(err)
	}
	liste := []pm.Package{retard("Git.Git", "2.55.0", "2.56.0", pm.BadgeWinget), retard("Vim.Vim", "9.0", "9.1", pm.BadgeWinget),
		retard("Sans.Version", "1.0", "1.1", pm.BadgeWinget), retard("Parti.Parti", "1", "2", pm.BadgeWinget)}

	// Les installés ont été relus après la liste : ils la démentent (Vim est déjà à jour).
	noter(t, "winget", time.Minute, liste...)
	for _, ligne := range []string{"winget upgrade ", "winget update "} {
		if got, veut := lignes(completerNatif(ligne, winget.New(), mode{}).Items), "Git.Git 2.55.0 → 2.56.0, Sans.Version 1.0 → 1.1"; got != veut {
			t.Errorf("%q : obtenu %s, attendu %s", ligne, got, veut)
		}
	}
	// La liste est plus récente que les installés : c'est elle qui sait.
	noter(t, "winget", -time.Minute, liste...)
	if got := lignes(completerNatif("winget upgrade v", winget.New(), mode{}).Items); got != "Vim.Vim 9.0 → 9.1" {
		t.Errorf("liste plus récente que les installés : %s", got)
	}
	if got := lignes(completerNatif("winget uninstall v", winget.New(), mode{}).Items); got != "Vim.Vim 9.1" {
		t.Errorf("winget uninstall : %s", got)
	}

	// scoop lit tout sur le disque : rien à recouper.
	racine := t.TempDir()
	t.Setenv("SCOOP", racine)
	t.Setenv("SCOOP_GLOBAL", filepath.Join(racine, "aucun"))
	for chemin, contenu := range map[string]string{
		"buckets/main/bucket/7zip.json":   `{"version":"26.01"}`,
		"buckets/main/bucket/fd.json":     `{"version":"10.3"}`,
		"apps/7zip/current/manifest.json": `{"version":"26.00"}`,
		"apps/fd/current/manifest.json":   `{"version":"10.3"}`,
	} {
		f := filepath.Join(racine, filepath.FromSlash(chemin))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(contenu), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := lignes(completerNatif("scoop update ", scoop.New(), mode{}).Items); got != "7zip 26.00 → 26.01" {
		t.Errorf("scoop update : %s", got)
	}
	if got := lignes(completerNatif("scoop update f", scoop.New(), mode{}).Items); got != "fd 10.3" {
		t.Errorf("scoop update f : %s", got)
	}

	// La façade réunit ; un gestionnaire qui ne sait pas garde tous ses installés.
	os.Remove(filepath.Join(pm.CacheDir(), "winget-outdated"))
	got := lignes(completerFacade("jg upgrade ", []pm.Manager{winget.New(), scoop.New()}, mode{}).Items)
	if veut := "7zip 26.00 → 26.01, Git.Git 2.55.0, Sans.Version , Vim.Vim 9.1, Zed.Zed 1.0"; got != veut {
		t.Errorf("jg upgrade : obtenu %s, attendu %s", got, veut)
	}
}

// Le sélecteur plein écran filtre lui-même une liste donnée une fois : il lui faut aussi ce
// que la ligne n'a pas montré.
func TestSansRestrictionRendTousLesInstalles(t *testing.T) {
	compterWarm(t)
	prefixeBrew(t, parcBrew...)
	noter(t, "brew", 0, retard("wget", "1.25", "1.26", pm.BadgeFormula))
	res := completerNatif("brew upgrade ", brew.New(), mode{})
	if !res.Restreint {
		t.Error("la liste réduite aux retards ne le dit pas")
	}
	if got, veut := lignes(SansRestriction("brew upgrade ").Items), "git 2.55, gitui 0.27, kitty 0.51.0, wget 1.25 → 1.26"; got != veut {
		t.Errorf("obtenu %s, attendu %s", got, veut)
	}
	for _, ligne := range []string{"brew upgrade g", "brew uninstall "} {
		if completerNatif(ligne, brew.New(), mode{}).Restreint {
			t.Errorf("%q n'est pas une liste réduite", ligne)
		}
	}
	if !reflect.DeepEqual(SansRestriction("brew uninstall ").Items, completerNatif("brew uninstall ", brew.New(), mode{}).Items) {
		t.Error("« brew uninstall » : les deux réponses diffèrent")
	}
}

// brew garde « 9.9 » à côté de « 10.1 », qu'il a mise en service : la ligne courante montre
// celle-ci, et le paquet n'attend plus rien (#228).
func TestLaVersionAfficheeEstCelleEnService(t *testing.T) {
	compterWarm(t)
	p := prefixeBrew(t, "Cellar/wget/9.9", "Cellar/wget/10.1", "opt")
	if err := os.Symlink("../Cellar/wget/10.1", filepath.Join(p, "opt", "wget")); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	noter(t, "brew", 0, retard("wget", "9.9", "10.1", pm.BadgeFormula))

	for ligne, veut := range map[string]string{
		"brew uninstall ":  "wget 10.1",
		"brew upgrade ":    "",
		"brew upgrade wge": "wget 10.1",
	} {
		if got := lignes(completerNatif(ligne, brew.New(), mode{}).Items); got != veut {
			t.Errorf("%q : obtenu %q, attendu %q", ligne, got, veut)
		}
	}
}
