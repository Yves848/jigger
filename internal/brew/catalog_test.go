package brew

import (
	"os"
	"path/filepath"
	"testing"
)

// mkKeg crée <racine>/<paquet>/<version> comme le fait Homebrew dans Cellar/Caskroom.
func mkKeg(t *testing.T, root, name string, versions ...string) {
	t.Helper()
	for _, v := range versions {
		if err := os.MkdirAll(filepath.Join(root, name, v), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInstalledFromDirs(t *testing.T) {
	dir := t.TempDir()
	cellar := filepath.Join(dir, "Cellar")
	caskroom := filepath.Join(dir, "Caskroom")

	mkKeg(t, cellar, "git", "2.55.0")
	mkKeg(t, cellar, "jq", "1.7.1")
	mkKeg(t, caskroom, "firefox", "142.0")

	got := installedFromDirs(cellar, caskroom)
	want := []string{"firefox 142.0", "git 2.55.0", "jq 1.7.1"}
	assertLines(t, got, want)
}

func TestInstalledFromDirsGardeLaVersionLaPlusRecente(t *testing.T) {
	// Plusieurs kegs pour un même paquet (ancienne version non nettoyée) : on annonce
	// la plus récente, celle que brew utilise.
	cellar := filepath.Join(t.TempDir(), "Cellar")
	mkKeg(t, cellar, "node", "22.9.0", "24.1.0", "23.11.0")

	assertLines(t, installedFromDirs(cellar, ""), []string{"node 24.1.0"})
}

// lier pose <préfixe>/opt/<nom> → cible, comme le fait Homebrew à l'installation.
func lier(t *testing.T, prefixe, nom, cible string) {
	t.Helper()
	opt := filepath.Join(prefixe, "opt")
	if err := os.MkdirAll(opt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cible, filepath.Join(opt, nom)); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
}

// La version affichée est celle que Homebrew a mise en service (opt/<nom>), pas la dernière
// d'un tri de texte, où « 9.9 » passe après « 10.1 ».
func TestInstalledFromDirsSuitLeLienOpt(t *testing.T) {
	for _, c := range []struct {
		nom, cible, veut string
	}{
		{"lien relatif", "../Cellar/outil/10.1", "outil 10.1"},
		{"version ancienne remise en service", "../Cellar/outil/10.0", "outil 10.0"},
		{"Cellar déplacé par un lien", "/ailleurs/Cellar/outil/10.1", "outil 10.1"},
		// Un lien qui ne désigne pas un keg présent de ce paquet ne dit rien : on se rabat
		// sur le tri.
		{"keg disparu", "../Cellar/outil/11.0", "outil 9.9"},
		{"autre formule", "../Cellar/outil@10/10.1", "outil 9.9"},
	} {
		t.Run(c.nom, func(t *testing.T) {
			p := t.TempDir()
			mkKeg(t, filepath.Join(p, "Cellar"), "outil", "9.9", "10.0", "10.1")
			lier(t, p, "outil", c.cible)
			assertLines(t, installedFromDirs(filepath.Join(p, "Cellar"), ""), []string{c.veut})
		})
	}
}

// Une formule et un cask peuvent porter le même nom (docker) : le lien est celui de la formule.
func TestInstalledFromDirsLeLienOptNeVautPasPourUnCask(t *testing.T) {
	p := t.TempDir()
	mkKeg(t, filepath.Join(p, "Cellar"), "docker", "28.0")
	mkKeg(t, filepath.Join(p, "Caskroom"), "docker", "28.0", "4.50")
	lier(t, p, "docker", "../Cellar/docker/28.0")
	assertLines(t, installedFromDirs(filepath.Join(p, "Caskroom")), []string{"docker 4.50"})
}

func TestInstalledFromDirsIgnoreLeBruit(t *testing.T) {
	dir := t.TempDir()
	cellar := filepath.Join(dir, "Cellar")
	mkKeg(t, cellar, "git", "2.55.0")
	mkKeg(t, cellar, ".DS_Store_dir")                    // caché : ignoré
	mkKeg(t, cellar, "vide")                             // sans keg : ignoré
	os.WriteFile(filepath.Join(cellar, "f"), nil, 0o644) // fichier : ignoré

	assertLines(t, installedFromDirs(cellar, ""), []string{"git 2.55.0"})
}

func TestInstalledFromDirsRepertoiresAbsents(t *testing.T) {
	// Machine sans Caskroom (ou préfixe inattendu) : pas d'erreur, liste vide.
	if got := installedFromDirs("/nexiste/pas/Cellar", "/nexiste/pas/Caskroom"); len(got) != 0 {
		t.Fatalf("attendu vide, obtenu %v", got)
	}
}

func assertLines(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("obtenu %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ligne %d : obtenu %q, attendu %q", i, got[i], want[i])
		}
	}
}
