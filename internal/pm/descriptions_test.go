package pm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Une description se cherche au nom exact, dans un fichier où un nom peut être le début de
// centaines d'autres et avoir un homonyme à la casse près.
func TestLireFicheTrouveLeNomExact(t *testing.T) {
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	paires := [][2]string{{"go", "le langage"}, {"Go", "le jeu"}, {"zz", "la fin"}, {"0", "le début"}, {"é", "accentué"}}
	for i := 0; i < 5000; i++ {
		paires = append(paires, [2]string{fmt.Sprintf("go%04d", i), strings.Repeat("x", i%300)})
	}
	if err := StoreDescriptions("d", paires); err != nil {
		t.Fatal(err)
	}
	for nom, want := range map[string]string{
		"go": "le langage", "Go": "le jeu", "zz": "la fin", "0": "le début", "é": "accentué",
		"go0001": "x", "go4999": strings.Repeat("x", 4999%300),
	} {
		if got, ok := LireFiche("d", nom); !ok || got != want {
			t.Errorf("%s : %q, %v ; attendu %q", nom, got, ok, want)
		}
	}
	for _, nom := range []string{"gO", "g", "go5000", "zzz", "", "go0000"} { // go0000 : description vide
		if got, _ := LireFiche("d", nom); got != "" {
			t.Errorf("%q : %q, attendu rien", nom, got)
		}
	}
	if _, ok := LireFiche("absent", "go"); ok {
		t.Error("un fichier absent ne connaît rien")
	}
	// Un fichier sans la marque n'est pas trié : on n'y cherche pas.
	if err := os.WriteFile(filepath.Join(CacheDir(), "brut"), []byte("go\tfaux\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := LireFiche("brut", "go"); ok {
		t.Errorf("fichier sans marque : %q", got)
	}
}

type decrit struct {
	Manager
	texte string
}

func (d decrit) Description(string, string) string { return d.texte }

// Une description vient de n'importe qui — un tap, un bucket, l'AUR : rien de ce qu'elle
// contient ne doit atteindre le terminal comme une commande, ni casser la ligne.
func TestUneDescriptionNeCommandePasLeTerminal(t *testing.T) {
	for brut, want := range map[string]string{
		"Any-to-PostScript filter":               "Any-to-PostScript filter",
		"  deux\tmots\r\n et   demi ":            "deux mots et demi",
		"rouge \x1b[31mvif\x1b[0m\x07":           "rouge [31mvif[0m",
		"à l'envers \u202egnihtemos\u2066 caché": "à l'envers gnihtemos caché",
		"浏览器 — navigateur":                       "浏览器 — navigateur",
	} {
		if got := Description(decrit{texte: brut}, Item{Name: "x"}); got != want {
			t.Errorf("%q → %q, attendu %q", brut, got, want)
		}
	}
	if got := Description(nil, Item{Name: "x"}); got != "" {
		t.Errorf("sans gestionnaire : %q", got)
	}
}
