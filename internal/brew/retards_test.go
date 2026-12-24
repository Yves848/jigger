package brew

import (
	"testing"

	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Une sortie réelle de `brew outdated --json=v2`, réduite aux formes qui comptent : une
// formule d'un tap, une révision (« _1 »), un paquet épinglé, un cask.
const sortieReelle = `{
  "formulae": [
    {"name": "jandedobbeleer/oh-my-posh/oh-my-posh", "installed_versions": ["33.4.3"], "current_version": "33.4.4", "pinned": false, "pinned_version": null},
    {"name": "ruby", "installed_versions": ["4.0.9", "4.0.10"], "current_version": "4.0.10_1", "pinned": false, "pinned_version": null},
    {"name": "node", "installed_versions": ["24.1.0"], "current_version": "26.0.0", "pinned": true, "pinned_version": "24.1.0"}
  ],
  "casks": [
    {"name": "kitty", "installed_versions": ["0.51.0"], "current_version": "0.51.1"}
  ]
}`

func TestObsoletes(t *testing.T) {
	rows, err := Obsoletes([]byte(sortieReelle))
	if err != nil {
		t.Fatal(err)
	}
	want := []pm.Package{
		{Name: "oh-my-posh", Version: "33.4.3", Available: "33.4.4", Kind: pm.BadgeFormula, PM: "brew"},
		{Name: "ruby", Version: "4.0.10", Available: "4.0.10_1", Kind: pm.BadgeFormula, PM: "brew"},
		{Name: "kitty", Version: "0.51.0", Available: "0.51.1", Kind: pm.BadgeCask, PM: "brew"},
	}
	if len(rows) != len(want) {
		t.Fatalf("%+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("ligne %d : %+v, attendu %+v", i, rows[i], want[i])
		}
	}

	// `jg outdated`, lui, montre ce que brew montre : tout, sous son nom complet.
	if tous, _ := parseOutdated([]byte(sortieReelle)); len(tous) != 4 || tous[0].Name != "jandedobbeleer/oh-my-posh/oh-my-posh" {
		t.Errorf("le verbe outdated a changé : %+v", tous)
	}

	// Rien en retard n'est pas « on ne sait pas » (cf. pm.StoreRetards).
	if rien, err := Obsoletes([]byte(`{"formulae":[],"casks":[]}`)); err != nil || rien == nil || len(rien) != 0 {
		t.Errorf("rien en retard : %v, %v", rien, err)
	}
	if _, err := Obsoletes([]byte("Error: brew introuvable")); err == nil {
		t.Error("une sortie illisible devait être une erreur")
	}
}
