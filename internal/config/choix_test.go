package config

import "testing"

func declarerEssaiTheme(cle string) {
	Declarer(Reglage{Cle: cle, CleI18n: "cfg.theme", Type: TypeTexte, Defaut: "jigger",
		Choix: []string{"jigger", "terminal"}, Ferme: true})
}

func TestChoisiLuDepuisLeFichier(t *testing.T) {
	declarerEssaiTheme("essai_theme1")
	ecrireConfig(t, "essai_theme1 = terminal\n")

	if got := Choisi("essai_theme1"); got != "terminal" {
		t.Fatalf("%q, attendu « terminal »", got)
	}
}

func TestChoisiDefautQuandRienNEstRegle(t *testing.T) {
	declarerEssaiTheme("essai_theme2")
	ecrireConfig(t, "")

	if got := Choisi("essai_theme2"); got != "jigger" {
		t.Fatalf("%q, attendu le défaut « jigger »", got)
	}
}

// La préséance est la même partout : l'environnement l'emporte sur le fichier.
func TestChoisiEnvironnementLEmporte(t *testing.T) {
	declarerEssaiTheme("essai_theme3")
	ecrireConfig(t, "essai_theme3 = jigger\n")
	t.Setenv("JIGGER_ESSAI_THEME3", "terminal")

	if got := Choisi("essai_theme3"); got != "terminal" {
		t.Fatalf("%q, attendu « terminal » (environnement)", got)
	}
}

// Une valeur hors de la liste ne fait pas échouer : le défaut s'applique, comme pour une
// durée illisible. Ce réglage est lu à chaque frappe ; une faute de frappe dans un
// .zshrc ne doit pas faire disparaître le popup.
func TestChoisiHorsListeRetombeSurLeDefaut(t *testing.T) {
	declarerEssaiTheme("essai_theme4")
	for _, mauvaise := range []string{"light", "termnial", ""} {
		ecrireConfig(t, "essai_theme4 = \""+mauvaise+"\"\n")
		if got := Choisi("essai_theme4"); got != "jigger" {
			t.Errorf("fichier %q → %q, attendu le défaut", mauvaise, got)
		}
	}
	ecrireConfig(t, "")
	t.Setenv("JIGGER_ESSAI_THEME4", "sombre")
	if got := Choisi("essai_theme4"); got != "jigger" {
		t.Errorf("environnement « sombre » → %q, attendu le défaut", got)
	}
}

// Ni la casse ni les espaces de bord ne comptent : « Terminal » écrit à la main désigne
// la même valeur, et c'est la forme déclarée qui revient — l'appelant compare à une
// constante.
func TestChoisiIgnoreCasseEtEspaces(t *testing.T) {
	declarerEssaiTheme("essai_theme5")
	for _, ecrite := range []string{"TERMINAL", "Terminal", " terminal "} {
		ecrireConfig(t, "")
		t.Setenv("JIGGER_ESSAI_THEME5", ecrite)
		if got := Choisi("essai_theme5"); got != "terminal" {
			t.Errorf("%q → %q, attendu « terminal »", ecrite, got)
		}
	}
}

// Une clé que personne n'a déclarée n'a pas de valeur : rien à inventer.
func TestChoisiCleInconnue(t *testing.T) {
	ecrireConfig(t, "essai_inconnu = terminal\n")
	if got := Choisi("essai_inconnu"); got != "" {
		t.Fatalf("%q, attendu une chaîne vide", got)
	}
}
