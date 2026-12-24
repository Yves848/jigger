package brew

import (
	"maps"
	"testing"
)

// Une sortie réelle de `brew desc --search /./`, réduite aux formes qui comptent.
const descriptionsReelles = `==> Formulae
a2ps: Any-to-PostScript filter
docker: Pack, ship and run any application as a lightweight container
yves/cocktails/jigger: Contextual completion and interactive package picker for your shell

==> Casks
0-ad: (0 A.D.) Real-time strategy game
android-studio-preview@beta: (Android Studio Preview (Beta)) Tools for building Android applications
docker: (Docker Desktop) App to build and share containerised applications
docker-desktop: (Docker Desktop, Docker) App to build and share: containers
nikitabobko/tap/aerospace: (AeroSpace) AeroSpace is an i3-like tiling window manager for macOS
`

func TestLireDescriptions(t *testing.T) {
	got := map[string]string{}
	for _, p := range lireDescriptions([]byte(descriptionsReelles)) {
		if _, vu := got[p[0]]; !vu { // la première gagne, comme dans le fichier trié
			got[p[0]] = p[1]
		}
	}
	want := map[string]string{
		"a2ps": "Any-to-PostScript filter",
		// Formule et cask du même nom : le popup montre la formule.
		"docker": "Pack, ship and run any application as a lightweight container",
		// Un paquet d'un tap se propose sous son nom court, ou sous son nom complet.
		"jigger":                      "Contextual completion and interactive package picker for your shell",
		"yves/cocktails/jigger":       "Contextual completion and interactive package picker for your shell",
		"0-ad":                        "Real-time strategy game",
		"android-studio-preview@beta": "Tools for building Android applications",
		"docker-desktop":              "App to build and share: containers",
		"aerospace":                   "AeroSpace is an i3-like tiling window manager for macOS",
		"nikitabobko/tap/aerospace":   "AeroSpace is an i3-like tiling window manager for macOS",
	}
	if !maps.Equal(got, want) {
		t.Errorf("obtenu  %q\nattendu %q", got, want)
	}
}
