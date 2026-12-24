package config

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Les valeurs hostiles : chacune a déjà cassé quelque chose quelque part.
var valeursHostiles = []struct{ nom, valeur string }{
	{"simple", "12"},
	{"espaces", "^ "},
	{"apostrophe", "l'apostrophe"},        // le défaut qui a tronqué des messages
	{"guillemets", `des "guillemets"`},    //
	{"dollar", "$HOME et ${PATH}"},        // ne doit jamais être développé
	{"backtick", "des `backticks`"},       // ni exécuté
	{"substitution", "$(echo compromis)"}, // surtout pas
	{"accents", "éèçàù"},                  // le catalogue en contient
	{"chevrons", "a > b | c & d"},         // redirections et tubes
	{"antislash", `un\antislash`},         //
	{"tout", `'"$(x)` + "`y`" + ` z\ é`},  //
}

// exporteEtRelit fait passer une valeur par l'export, puis par le shell, et rend ce que le
// shell a réellement mis dans la variable. C'est une EXÉCUTION : relire le code
// d'échappement ne prouverait rien — c'est précisément ainsi que le projet s'est fait
// prendre par une apostrophe non échappée.
func exporteEtRelit(t *testing.T, sh Shell, valeur string) (string, bool) {
	t.Helper()
	neutraliseEnvironnement(t)

	f := Nouveau()
	f.Poser("key", valeur)
	code := Export(f, sh)

	var cmd *exec.Cmd
	switch sh {
	case PowerShell:
		if _, err := exec.LookPath("pwsh"); err != nil {
			return "", false
		}
		// [Console]::Out.Write encode avec [Console]::OutputEncoding, qui vaut la page de
		// code OEM quand la sortie est redirigée — CP850 sur un Windows français, où
		// « éèçàù » ressortait en 82 8A 87 85 97. La valeur DANS pwsh était juste ; seule
		// sa relecture la perdait, et l'export n'y était pour rien. La sonde la pose donc
		// en UTF-8, avant `code` : elle ne change rien à ce qui est mesuré.
		//
		// Deux précautions, toutes deux déjà pratiquées ailleurs dans le dépôt :
		//
		//   - le try/catch, parce que le setter lève quand aucune console n'est attachée
		//     (session redirigée, tâche planifiée) — shell/jigger.psm1:282 le documente.
		//     Sans lui, l'échec remonterait en « le shell a refusé ce que l'export a
		//     produit », qui accuserait Export d'un défaut de la sonde ;
		//   - la restitution, parce que la page de code appartient à la console PARTAGÉE
		//     avec le parent et n'est pas rendue à la sortie du processus : sans elle, un
		//     `go test ./internal/config` laisserait le terminal en CP65001 pour la suite
		//     de la session. tests/captures-scoop.ps1 sauvegarde et restaure pour cette
		//     même raison.
		cmd = exec.Command("pwsh", "-NoProfile", "-Command",
			"$encodageInitial=[Console]::OutputEncoding\n"+
				"try{[Console]::OutputEncoding=[System.Text.Encoding]::UTF8}catch{}\n"+
				"try{\n"+code+"\n[Console]::Out.Write($env:JIGGER_KEY)\n}"+
				"finally{[Console]::Out.Flush();try{[Console]::OutputEncoding=$encodageInitial}catch{}}")
	default:
		if _, err := exec.LookPath("zsh"); err != nil {
			return "", false
		}
		cmd = exec.Command("zsh", "-c", code+"\nprintf %s \"$JIGGER_KEY\"")
	}
	// Un environnement nu : sinon un JIGGER_KEY hérité fausserait le résultat, et
	// l'export sauterait la ligne (la valeur venant alors de l'environnement).
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("le shell a refusé ce que l'export a produit : %v\n--- code émis ---\n%s", err, code)
	}
	return string(out), true
}

func TestExportSurvitAZsh(t *testing.T) {
	for _, c := range valeursHostiles {
		t.Run(c.nom, func(t *testing.T) {
			got, ok := exporteEtRelit(t, Zsh, c.valeur)
			if !ok {
				t.Skip("zsh absent")
			}
			if got != c.valeur {
				t.Fatalf("zsh a lu %q, la valeur était %q", got, c.valeur)
			}
		})
	}
}

func TestExportSurvitAPowerShell(t *testing.T) {
	for _, c := range valeursHostiles {
		t.Run(c.nom, func(t *testing.T) {
			got, ok := exporteEtRelit(t, PowerShell, c.valeur)
			if !ok {
				t.Skip("pwsh absent")
			}
			if got != c.valeur {
				t.Fatalf("pwsh a lu %q, la valeur était %q", got, c.valeur)
			}
		})
	}
}

// L'export ne dicte que ce que le fichier a fixé : ni les défauts, que le greffon connaît
// déjà, ni ce qui vient de l'environnement, qui y est déjà.
func TestExportNEmetQueLeFichier(t *testing.T) {
	neutraliseEnvironnement(t)

	f := Nouveau()
	f.Poser("rows", "12")
	f.Poser("pager", "0")
	code := Export(f, Zsh)

	if !strings.Contains(code, "JIGGER_ROWS='12'") {
		t.Errorf("le réglage du fichier doit être dicté :\n%s", code)
	}
	if strings.Contains(code, "JIGGER_MIN_COLUMNS") {
		t.Errorf("un défaut n'a pas à être dicté :\n%s", code)
	}
	if strings.Contains(code, "JIGGER_PAGER=") {
		t.Errorf("le binaire lit le fichier lui-même : sa valeur n'a pas à être dictée :\n%s", code)
	}
}

// Ce qui vient de l'environnement n'est pas réémis : sinon `JIGGER_ROWS=3 zsh` serait
// écrasé par le fichier au chargement du greffon — l'inverse de la préséance annoncée.
func TestExportNEcrasePasLEnvironnement(t *testing.T) {
	t.Setenv("JIGGER_ROWS", "3")
	f := Nouveau()
	f.Poser("rows", "12")
	if code := Export(f, Zsh); strings.Contains(code, "JIGGER_ROWS") {
		t.Errorf("l'environnement l'emporte, donc rien à dicter :\n%s", code)
	}
}

// zshApresExport joue `avant` puis l'export dans un vrai zsh, et rend la valeur que chaque
// variable JIGGER_* a chez un processus FILS — la seule qui compte pour le binaire. Une
// lecture par `$JIGGER_X` dans le même shell verrait aussi les variables non exportées, et
// ne prouverait donc rien. err_exit est posé : un réglage absent ne doit pas faire échouer
// l'eval, donc le shell de qui l'a mis dans son .zshrc.
//
// `apres` se joue entre l'export et le relevé.
func zshApresExport(t *testing.T, f *Fichier, avant, apres string) map[string]string {
	t.Helper()
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh absent")
	}
	env, err := exec.LookPath("env")
	if err != nil {
		t.Skip("env absent")
	}
	cmd := exec.Command(zsh, "-f", "-c",
		"setopt err_exit no_unset\n"+avant+"\neval \"$CODE\"\n"+apres+"\n"+env)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "CODE=" + Export(f, Zsh)}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh a refusé l'export : %v\n%s", err, Export(f, Zsh))
	}
	vus := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if nom, v, ok := strings.Cut(l, "="); ok && strings.HasPrefix(nom, "JIGGER_") {
			vus[nom] = v
		}
	}
	return vus
}

// Un réglage que le binaire lit, posé sans `export` avant le source comme les guides le
// disent, doit atteindre le binaire (#204). Le parcours de Declares, et non une liste :
// c'est ce qui couvre le prochain réglage.
func TestExportTransmetLesReglagesDuBinaire(t *testing.T) {
	neutraliseEnvironnement(t)

	var avant strings.Builder
	for _, r := range Declares {
		avant.WriteString(r.Env() + "='posé $ici'\n")
	}
	vus := zshApresExport(t, Nouveau(), avant.String(), "")
	for _, r := range Declares {
		got, exporte := vus[r.Env()]
		if r.Portee == Greffon {
			if exporte {
				t.Errorf("%s : lu par le greffon seul, il n'a pas à être exporté", r.Env())
			}
			continue
		}
		if got != "posé $ici" {
			t.Errorf("%s : le binaire lirait %q, l'utilisateur a posé %q", r.Env(), got, "posé $ici")
		}
	}
}

// Sans réglage posé, rien n'entre dans l'environnement : une variable exportée vide, ou à
// son défaut, ferait dire « environnement » à `jigger config` pour un choix que personne
// n'a fait.
func TestExportNExporteRienDeNonPose(t *testing.T) {
	neutraliseEnvironnement(t)
	if vus := zshApresExport(t, Nouveau(), "JIGGER_PAGER=", ""); len(vus) != 0 {
		t.Errorf("rien n'était posé, mais l'environnement porte %v", vus)
	}
}

// Ce que le shell a posé l'emporte sur le fichier (ADR-0003), pour tous les réglages : ceux
// du binaire (#204) comme ceux du greffon (#206). La valeur se lit dans le shell même, où
// le greffon la lit.
func TestExportLeShellPrimeSurLeFichier(t *testing.T) {
	neutraliseEnvironnement(t)
	f := Nouveau()
	var avant, apres strings.Builder
	for _, r := range Declares {
		f.Poser(r.Cle, "du fichier")
		avant.WriteString(r.Env() + "='du shell'\n")
		apres.WriteString("export " + r.Env() + "\n")
	}
	vus := zshApresExport(t, f, avant.String(), apres.String())
	for _, r := range Declares {
		if got := vus[r.Env()]; got != "du shell" {
			t.Errorf("%s = %q : le fichier a écrasé ce que le shell avait posé", r.Env(), got)
		}
	}

	// Et sans rien de posé, le fichier est bien dicté au greffon.
	vus = zshApresExport(t, f, "", "")
	for _, r := range Declares {
		if got := vus[r.Env()]; r.Portee != Binaire && got != "du fichier" {
			t.Errorf("%s = %q, attendu la valeur du fichier", r.Env(), got)
		}
	}
}
