package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gitlab.yg-devworks.com/yves/jigger/internal/complete"
	"gitlab.yg-devworks.com/yves/jigger/internal/config"
	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/managers"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
	"gitlab.yg-devworks.com/yves/jigger/internal/ui"
)

// Les six mots réservés ne doivent jamais devenir des verbes de façade. Contrainte
// permanente : aucune sous-commande interne future ne peut porter le nom d'un verbe
// canonique (cf. spec §1).
func TestMotsReserves(t *testing.T) {
	attendus := []string{"pick", "render", "complete", "prompt", "warm", "demo"}
	for _, m := range attendus {
		if !motsReserves[m] {
			t.Errorf("« %s » doit être réservé", m)
		}
	}
	// Un verbe de la façade ne doit surtout pas y figurer.
	for _, v := range []string{"install", "list", "outdated", "search", "info"} {
		if motsReserves[v] {
			t.Errorf("« %s » est un verbe de façade, il ne peut pas être réservé", v)
		}
	}
}

func TestSeparerDrapeaux(t *testing.T) {
	verbe, args, o, err := separerDrapeaux(
		[]string{"install", "--pm", "scoop", "fd", "--yes"})
	if err != nil {
		t.Fatal(err)
	}
	if verbe != "install" {
		t.Fatalf("verbe = %q", verbe)
	}
	if len(args) != 1 || args[0] != "fd" {
		t.Fatalf("args = %v, attendu [fd]", args)
	}
	if o.PM != "scoop" {
		t.Fatalf("PM = %q, attendu scoop", o.PM)
	}
	if !o.Yes {
		t.Fatal("--yes non pris en compte")
	}
}

func TestSeparerDrapeauxJSON(t *testing.T) {
	_, _, o, err := separerDrapeaux([]string{"outdated", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if !o.JSON {
		t.Fatal("--json non pris en compte")
	}
}

// Un drapeau destiné au gestionnaire ne doit pas être avalé par jigger.
func TestDrapeauxInconnusPassentAuGestionnaire(t *testing.T) {
	_, args, _, err := separerDrapeaux([]string{"install", "--cask", "firefox"})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 || args[0] != "--cask" || args[1] != "firefox" {
		t.Fatalf("args = %v, attendu [--cask firefox]", args)
	}
}

func TestPMSansValeur(t *testing.T) {
	if _, _, _, err := separerDrapeaux([]string{"install", "--pm"}); err == nil {
		t.Fatal("attendu une erreur : --pm sans valeur")
	}
}

// capturerStdout rend ce que f a imprimé sur la sortie standard.
func capturerStdout(t *testing.T, f func()) string {
	t.Helper()
	out, err := capturerStdoutErr(f)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// capturerStdoutErr fait le travail sans *testing.T, pour rester appelable depuis une
// goroutine. La distinction n'est pas cosmétique : t.Fatal hors de la goroutine de test
// n'interrompt pas le test, il l'égare — FailNow ne fait Goexit que sur la goroutine
// appelante, si bien que l'appelant attendrait un résultat qui ne viendra jamais, et un
// t.Fatal arrivé après la fin du test fait paniquer le binaire entier.
func capturerStdoutErr(f func()) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer r.Close()

	// Le tube est drainé PENDANT que f écrit, et non après : son tampon vaut 4096 octets
	// sous Windows, et une écriture qui le dépasse bloque jusqu'à ce que quelqu'un lise.
	// Lire après coup était donc un interblocage dès que la sortie grossissait — ce qu'elle
	// a fait avec l'aperçu coloré de runDemo et ses 6043 octets, qui envoyait `go test ./...`
	// au timeout de dix minutes. Sous Linux le tampon fait 64 Ko, si bien que la CI ne
	// pouvait pas voir le défaut.
	type lecture struct {
		texte string
		err   error
	}
	lu := make(chan lecture, 1)
	go func() {
		out, err := io.ReadAll(r)
		lu <- lecture{string(out), err}
	}()

	ancien := os.Stdout
	os.Stdout = w
	f()
	os.Stdout = ancien

	// Fermer AVANT d'attendre : sans fin de flux, io.ReadAll ne rendrait jamais la main.
	// La fermeture a lieu même quand elle échoue, et le résultat est reçu dans tous les
	// cas : sortir sans lire laisserait la goroutine bloquée sur le tube pour la durée du
	// binaire de test.
	errFermeture := w.Close()
	res := <-lu

	if res.err != nil {
		return "", res.err
	}
	return res.texte, errFermeture
}

// Le tube d'os.Pipe fait 4096 octets sous Windows. capturerStdout écrivait tout avant de
// lire : au-delà du tampon, l'écriture bloquait et le lecteur qui l'aurait débloquée
// n'était jamais atteint — il venait après. `go test ./...` partait alors au timeout de
// dix minutes, sur l'aperçu coloré de runDemo et ses 6043 octets.
//
// Ce test lit sous délai plutôt que d'attendre : une régression doit ÉCHOUER, et non
// reproduire le blocage de dix minutes qu'on cherche précisément à supprimer.
func TestCapturerStdoutNeBloquePasSurUneGrosseSortie(t *testing.T) {
	// Au-delà du tampon de tube de TOUTES les plateformes : 4 Ko sous Windows, 16 Ko sous
	// macOS, 64 Ko sous Linux. Dimensionner sur le seul Windows rendrait ce test muet sur
	// la CI, qui tourne sous Linux — soit très exactement l'asymétrie qui a laissé le
	// défaut passer jusqu'ici.
	const taille = 1 << 17 // 128 Ko

	// os.Stdout est repris ici pour pouvoir le rendre si l'attente expire. En cas de
	// blocage, la capture le laisse branché sur un tube plein : le t.Fatalf qui suit, et
	// la ligne « FAIL » du framework, s'y bloqueraient à leur tour. Le test qui dénonce
	// l'interblocage le reproduirait au lieu de le signaler.
	ancien := os.Stdout

	type resultat struct {
		texte string
		err   error
	}
	fait := make(chan resultat, 1)
	go func() {
		texte, err := capturerStdoutErr(func() {
			fmt.Print(strings.Repeat("x", taille))
		})
		fait <- resultat{texte, err}
	}()

	select {
	case res := <-fait:
		if res.err != nil {
			t.Fatalf("la capture a échoué : %v", res.err)
		}
		if len(res.texte) != taille {
			t.Errorf("la capture a rendu %d octets, attendu %d", len(res.texte), taille)
		}
	case <-time.After(10 * time.Second):
		// Écriture concurrente assumée : la goroutine bloquée détient encore os.Stdout.
		// Ne pas le rendre coûterait le message d'échec lui-même, ce qui est pire que la
		// course — et en cas de vrai interblocage la goroutine ne le rendra jamais.
		os.Stdout = ancien
		t.Fatalf("la capture s'est bloquée sur %d octets — le tube n'est pas drainé", taille)
	}
}

// TestRenderSeTaitSansConfigurationSSH vérifie le protocole du silence, et non seulement
// le drapeau qui le porte : une sortie d'UNE SEULE ligne. C'est ce que les deux greffons
// traitent comme « rien à afficher » — `_jigger_fetch` exige deux lignes, `Get-JiggerFrame`
// aussi — et qui les fait effacer le cadre resté à l'écran. Émettre un cadre vide, comme
// avant, faisait clignoter une boîte « aucun candidat » sous chaque frappe d'une ligne ssh
// sur une machine neuve.
func TestRenderSeTaitSansConfigurationSSH(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir() sous Windows

	sortie := capturerStdout(t, func() {
		runRender([]string{"--line", "ssh serv", "--color", "never"})
	})
	lignes := strings.Split(strings.TrimRight(sortie, "\n"), "\n")
	if len(lignes) != 1 {
		t.Fatalf("render a émis %d lignes, attendu la seule ligne de métadonnées :\n%s", len(lignes), sortie)
	}
	if !strings.HasPrefix(lignes[0], "count=0\t") {
		t.Errorf("métadonnées = %q", lignes[0])
	}
}

// ⏎ ne pose le candidat courant que si quelque chose l'a choisi : un mot commencé, ou le
// focus. Au mot vide sans le focus, le premier candidat par ordre alphabétique n'est la
// réponse à rien — `brew uninstall ␣⏎` désinstallait le premier paquet venu. ⇥, lui,
// insère toujours : `left` ne bouge pas.
func TestRenderEnterAuMotVide(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".ssh", "config")
	if err := os.WriteFile(cfg, []byte("Host serveur\n    HostName 10.0.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cas := []struct {
		ligne, focus, enter string
	}{
		{"ssh ", "false", "enter=0"},  // mot vide, sans focus : rien n'est choisi
		{"ssh ", "true", "enter=1"},   // le focus est un choix
		{"ssh s", "false", "enter=1"}, // un mot commencé aussi
	}
	for _, c := range cas {
		sortie := capturerStdout(t, func() {
			runRender([]string{"--line", c.ligne, "--focus=" + c.focus, "--color", "never"})
		})
		meta, _, _ := strings.Cut(sortie, "\n")
		if !strings.Contains(meta, "\t"+c.enter+"\t") {
			t.Errorf("%q focus=%s : métadonnées %q, attendu %s", c.ligne, c.focus, meta, c.enter)
		}
		if !strings.HasSuffix(meta, "left=ssh serveur") {
			t.Errorf("%q focus=%s : ⇥ doit toujours pouvoir insérer, métadonnées %q", c.ligne, c.focus, meta)
		}
	}
}

// Au mot vide, une liste trop longue laisse place au nombre de paquets, et rien n'est choisi :
// ⏎ et ⇥ laissent la ligne telle quelle. À une entrée près, la liste revient.
func TestRenderAnnonceLeNombreDePaquets(t *testing.T) {
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	defer i18n.Recharger()
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	t.Setenv("HOMEBREW_PREFIX", t.TempDir())
	t.Setenv("PATH", "")
	t.Setenv("JIGGER_PARTOUT", "1")

	for _, c := range []struct {
		n             int
		drapeau       string
		compte, cadre string
	}{
		{tropDeCandidats, "--regex=false", "count=300\tsel=0\t", "f000"},
		{tropDeCandidats + 1, "--regex=false", "count=0\tsel=-1\texec=1\tenter=0\tleft=brew install \n", "301 paquets — commence à taper"},
		{tropDeCandidats + 1, "--regex", "count=0\tsel=-1\texec=1\tenter=0\tleft=brew install \n", "301 paquets — tape un motif"},
	} {
		noms := make([]string, c.n)
		for i := range noms {
			noms[i] = fmt.Sprintf("f%03d", i)
		}
		if err := pm.StoreTrie("brew-noms-index", noms); err != nil {
			t.Fatal(err)
		}
		sortie := capturerStdout(t, func() {
			runRender([]string{"--line", "brew install ", c.drapeau, "--color", "never"})
		})
		if !strings.HasPrefix(sortie, c.compte) || !strings.Contains(sortie, c.cadre) {
			t.Errorf("%d paquets, %s : attendu %q et « %s »\n%s", c.n, c.drapeau, c.compte, c.cadre, sortie)
		}
	}
}

// Quand rien ne commence par le mot, les noms qui le contiennent sont montrés, et aucun
// n'est courant : ⏎ laisse la ligne telle quelle (#220). C'est la garde qui empêche une
// faute de frappe d'installer un inconnu ; elle tient en trois champs, sel, enter et left.
func TestRenderPartoutNeDesigneRien(t *testing.T) {
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	defer i18n.Recharger()
	t.Setenv("JIGGER_CACHE_DIR", t.TempDir())
	t.Setenv("HOMEBREW_PREFIX", t.TempDir())
	t.Setenv("PATH", "")
	for nom, lignes := range map[string][]string{
		"formulae": {"dmidiplayer", "mplayer", "wget"}, "casks": {"5kplayer", "vlc"},
	} {
		if err := pm.Store(nom, lignes); err != nil {
			t.Fatal(err)
		}
	}

	const tapee = "left=brew install player"
	cas := []struct {
		nom, partout, ligne, sel, focus string
		meta, cadre                     string
	}{
		{"rien de choisi", "1", "brew install player", "-1", "false",
			"count=3\tsel=-1\texec=1\tenter=0\t" + tapee, "contient « player »  ↓ parcourir  ^G fermer"},
		{"le premier n'est pas choisi pour autant", "1", "brew install player", "0", "false",
			"count=3\tsel=-1\texec=1\tenter=0\t" + tapee, "–/3"},
		{"tapé après ↓", "1", "brew install player", "-1", "true",
			"count=3\tsel=-1\texec=1\tenter=0\t" + tapee, "contient « player »  ↓ parcourir  ^G fermer"},
		{"↓", "1", "brew install player", "0", "true",
			"count=3\tsel=0\texec=1\tenter=1\tleft=brew install --cask 5kplayer", "↩ exécuter  ↑↓ naviguer"},
		{"↓↓", "1", "brew install player", "1", "true",
			"count=3\tsel=1\texec=1\tenter=1\tleft=brew install dmidiplayer", "2/3"},
		{"au-delà de la liste", "1", "brew install player", "9", "true",
			"count=3\tsel=2\texec=1\tenter=1\tleft=brew install mplayer", "3/3"},
		{"rien nulle part", "1", "brew install zzqxw", "-1", "false",
			"count=0\tsel=-1\texec=1\tenter=1\tleft=brew install zzqxw", "aucun nom ne contient « zzqxw »"},
		// Une liste ordinaire ne bouge pas : son premier candidat reste désigné.
		{"liste ordinaire", "1", "brew install w", "-1", "false",
			"count=1\tsel=0\texec=1\tenter=1\tleft=brew install wget", "⇥ insérer  ↩ exécuter  ↓ parcourir"},
		// Un greffon d'avant n'annonce rien : il ne sait pas qu'une ligne peut n'être pas
		// choisie, et prendrait la première. Il reçoit la réponse d'avant.
		{"greffon d'avant", "", "brew install player", "0", "true",
			"count=0\tsel=-1\texec=1\tenter=1\t" + tapee, "rien ne commence par « player »"},
	}
	for _, c := range cas {
		t.Setenv("JIGGER_PARTOUT", c.partout)
		sortie := capturerStdout(t, func() {
			runRender([]string{"--line", c.ligne, "--sel", c.sel, "--focus=" + c.focus, "--color", "never"})
		})
		meta, cadre, _ := strings.Cut(sortie, "\n")
		if meta != c.meta {
			t.Errorf("%s\n  obtenu  %q\n  attendu %q", c.nom, meta, c.meta)
		}
		if !strings.Contains(cadre, c.cadre) {
			t.Errorf("%s : « %s » absent du cadre\n%s", c.nom, c.cadre, cadre)
		}
	}

	// En regex, le motif cherche déjà partout : la règle ne s'y ajoute pas.
	t.Setenv("JIGGER_PARTOUT", "1")
	sortie := capturerStdout(t, func() {
		runRender([]string{"--line", "brew install player", "--regex", "--color", "never"})
	})
	if !strings.HasPrefix(sortie, "count=3\tsel=0\texec=1\tenter=1\t") {
		t.Errorf("regex : %q", sortie)
	}
}

// Le pendant : dès que la configuration existe, le cadre revient. Sans lui, faire taire
// jigger en toutes circonstances passerait pour une correction.
func TestRenderDessineUnCadreQuandLaConfigurationExiste(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".ssh", "config")
	if err := os.WriteFile(cfg, []byte("Host serveur\n    HostName 10.0.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sortie := capturerStdout(t, func() {
		runRender([]string{"--line", "ssh serv", "--color", "never"})
	})
	lignes := strings.Split(strings.TrimRight(sortie, "\n"), "\n")
	if len(lignes) < 2 {
		t.Fatalf("render n'a émis que %d ligne(s), attendu un cadre :\n%s", len(lignes), sortie)
	}
	if !strings.HasPrefix(lignes[0], "count=1\t") {
		t.Errorf("métadonnées = %q, attendu un candidat", lignes[0])
	}
}

// L'aperçu doit parler du gestionnaire qu'on lui nomme, et de lui seul.
//
// Le défaut que ce test ferme : runDemo testait `runtime.GOOS == "windows"` et retombait
// sur brew partout ailleurs. `jigger demo` annonçait donc « brew install », et listait des
// formules Homebrew, sur une machine Arch qui n'a pas de brew — le module pacman l'a rendu
// faux sans jamais le toucher, et rien ne le disait.
//
// L'assertion porte sur la CONCORDANCE — le titre commence par le mot de commande, les
// pastilles appartiennent au gestionnaire — et jamais sur une valeur choisie d'avance :
// c'est ce qui la rend vraie pour les trois plateformes, depuis n'importe laquelle.
func TestApercuSuitLeGestionnaire(t *testing.T) {
	pastilles := map[string][]string{
		"brew":   {pm.BadgeFormula, pm.BadgeCask},
		"winget": {pm.BadgeWinget, pm.BadgeOther},
		"pacman": {pm.BadgeRepo, pm.BadgeAUR},
		"yay":    {pm.BadgeRepo, pm.BadgeAUR},
	}
	for cmd, permises := range pastilles {
		titre, items := apercu(cmd)
		if !strings.HasPrefix(titre, cmd+" ") {
			t.Errorf("apercu(%q) : titre = %q, attendu qu'il commence par le mot de commande", cmd, titre)
		}
		if len(items) == 0 {
			t.Errorf("apercu(%q) : aucun candidat", cmd)
			continue
		}
		for _, it := range items {
			ok := false
			for _, b := range permises {
				if it.Badge == b {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("apercu(%q) : « %s » porte la pastille %q, étrangère à ce gestionnaire",
					cmd, it.Name, it.Badge)
			}
		}
	}
}

// Un mot que l'aperçu ne connaît pas ne doit pas rendre un cadre vide : brew reste le
// repli, comme chez managers.Default().
func TestApercuReplieSurBrew(t *testing.T) {
	titre, items := apercu("ssh")
	if titre != "brew install" || len(items) == 0 {
		t.Errorf("apercu(\"ssh\") = %q, %d candidat(s) ; attendu le repli brew", titre, len(items))
	}
}

// Le câblage, qui est l'endroit exact où le défaut se trouvait : runDemo doit montrer le
// gestionnaire de LA MACHINE. Comparé à managers.Default() et non à « brew » ou
// « pacman » — la valeur dépend de la machine qui lance les tests, la concordance non.
func TestDemoMontreLeGestionnaireDeLaMachine(t *testing.T) {
	attendu, _ := apercu(managers.Default().Cmd())
	sortie := capturerStdout(t, runDemo)
	if !strings.Contains(sortie, attendu) {
		t.Errorf("demo n'annonce pas « %s » :\n%s", attendu, sortie)
	}
}

// Les bannières des cadres doivent annoncer la version du binaire.
//
// Elles sont treize, dans six fichiers, et elles ont fait mentir la documentation quatre
// versions de suite : les deux guides et le site sont restés à « jigger 0.10.0 » de la
// v0.11.0 à la v0.14.1, l'image Open Graph à « jigger 0.9.0 ». Le retard était connu et
// signalé à chaque release ; il n'a jamais fait échouer quoi que ce soit, alors il a duré.
// C'est exactement ce qu'un contrôle vaut mieux qu'une bonne intention.
//
// Le test ne recopie pas le numéro : il le lit dans `version`, l'unique source de vérité,
// quelques centaines de lignes plus haut. Poser une nouvelle version dans main.go sans
// repasser sur les cadres fait donc échouer `make test`, en nommant chaque fichier resté
// en arrière.
func TestLesBannieresSuiventLaVersion(t *testing.T) {
	fichiers := []string{
		"README.md", "README.fr.md",
		"docs/getting-started.md", "docs/fr/getting-started.md",
		"website/index.html", "website/og.html",
	}
	// Le motif attrape n'importe quel numéro, pas seulement le bon : c'est ce qui permet
	// de DIRE ce qu'on a trouvé plutôt que de rendre un « 0 occurrence » muet.
	banniere := regexp.MustCompile(`jigger \d+\.\d+\.\d+`)
	attendu := "jigger " + version

	for _, f := range fichiers {
		contenu, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("%s : %v", f, err)
			continue
		}
		trouvees := banniere.FindAllString(string(contenu), -1)
		if len(trouvees) == 0 {
			// Pas une broutille : un fichier qui perd ses cadres perd la capture qui
			// montre à quoi jigger ressemble, et le test ne le dirait plus jamais.
			t.Errorf("%s : plus aucune bannière de cadre", f)
			continue
		}
		for _, v := range trouvees {
			if v != attendu {
				t.Errorf("%s : « %s » au lieu de « %s » — capture à reprendre", f, v, attendu)
			}
		}
	}
}

// La décision d'écrire, éprouvée sans terminal : c'est elle qui distingue « q » d'« esc »,
// et l'écran ne peut pas être piloté de façon fiable dans un pseudo-terminal (cf. aEcrire).
func TestAEcrire(t *testing.T) {
	for _, cas := range []struct {
		nom    string
		ecran  ui.Configuration
		attend bool
	}{
		{"abandon avec des modifications : rien n'est écrit",
			ui.Configuration{Abandon: true, Modifs: map[string]string{"rows": "12"}}, false},
		{"abandon avec des remises : rien n'est écrit",
			ui.Configuration{Abandon: true, Retraits: []string{"rows"}}, false},
		{"enregistrement avec une modification",
			ui.Configuration{Modifs: map[string]string{"rows": "12"}}, true},
		{"enregistrement avec une remise",
			ui.Configuration{Retraits: []string{"rows"}}, true},
		{"enregistrement sans rien changer : inutile d'écrire",
			ui.Configuration{}, false},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			if got := aEcrire(cas.ecran); got != cas.attend {
				t.Errorf("aEcrire = %v, attendu %v", got, cas.attend)
			}
		})
	}
}

// Un cadre vide dit ce qui a été cherché, et comment s'en sortir. « aucun candidat » ne
// disait ni l'un ni l'autre — et le disait aussi d'un motif regex qui ne compile pas.
// ^R n'est proposé que là où il agit : parmi les noms d'un catalogue, jamais pour un
// verbe ou une option, qui gardent leur préfixe dans les deux modes.
func TestEtatVide(t *testing.T) {
	t.Setenv("JIGGER_LANG", "fr")
	i18n.Recharger()
	defer i18n.Recharger()

	cas := []struct {
		nom     string
		res     complete.Result
		regex   bool
		message string
		touche  string // libellé de ^R attendu ; "" = aucune touche
	}{
		{"préfixe sans résultat", complete.Result{Word: "zzqxw", Catalogue: true}, false,
			"rien ne commence par « zzqxw »", "chercher partout"},
		{"regex sans résultat", complete.Result{Word: "(bird|fx)z", Catalogue: true}, true,
			"rien ne correspond à « (bird|fx)z »", "chercher depuis le début"},
		{"regex fautive", complete.Result{Word: "fire(", Catalogue: true}, true,
			"motif invalide : « fire( »", "chercher depuis le début"},
		{"option : pas de ^R", complete.Result{Word: "--zz"}, true,
			"rien ne commence par « --zz »", ""},
		{"mot vide", complete.Result{Catalogue: true}, false, "rien à proposer", ""},
		// Cherché partout, et rien : ^R chercherait au même endroit.
		{"rien nulle part", complete.Result{Word: "zzqxw", Catalogue: true, Partout: true}, false,
			"aucun nom ne contient « zzqxw »", ""},
		{"note du gestionnaire", complete.Result{Word: "fd", Catalogue: true, Note: "catalogue en préparation…"}, false,
			"catalogue en préparation…", ""},
	}
	for _, c := range cas {
		message, touches := etatVide(c.res, c.regex)
		if message != c.message {
			t.Errorf("%s : %q, attendu %q", c.nom, message, c.message)
		}
		switch {
		case c.touche == "" && len(touches) != 0:
			t.Errorf("%s : touches %v, attendu aucune", c.nom, touches)
		case c.touche != "" && (len(touches) != 1 || touches[0].Key != "^R" || touches[0].Label != c.touche):
			t.Errorf("%s : touches %v, attendu ^R %s", c.nom, touches, c.touche)
		}
	}
}

// Hors d'un terminal, `outdated` rend exactement ce qu'il a toujours rendu : ni couleur ni
// total, sans quoi le script qui lit cette sortie casse sans rien dire. Les octets attendus
// sont ceux de la version 0.22.1.
func TestOutdatedRedirigeNeBougePas(t *testing.T) {
	racine := t.TempDir()
	for chemin, contenu := range map[string]string{
		"apps/ripgrep/current/manifest.json": `{"version":"14.1.0"}`,
		"apps/ripgrep/current/install.json":  `{"bucket":"main"}`,
		"buckets/main/bucket/ripgrep.json":   `{"version":"15.1.0"}`,
	} {
		complet := filepath.Join(racine, filepath.FromSlash(chemin))
		if err := os.MkdirAll(filepath.Dir(complet), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(complet, []byte(contenu), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SCOOP", racine)
	t.Setenv("SCOOP_GLOBAL", filepath.Join(racine, "aucun"))
	t.Setenv("JIGGER_LANG", "en")
	// Ce qui pourrait faire croire à un terminal en couleur.
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR_FORCE", "1")
	i18n.Recharger()
	t.Cleanup(i18n.Recharger)

	for _, c := range []struct {
		argv    []string
		attendu string
	}{
		{[]string{"outdated", "--pm", "scoop"},
			"PACKAGE  CURRENT  AVAILABLE  SOURCE\nripgrep  14.1.0   15.1.0     main\n"},
		{[]string{"outdated", "--pm", "scoop", "--json"}, `[
  {
    "name": "ripgrep",
    "version": "14.1.0",
    "available": "15.1.0",
    "kind": "S",
    "source": "main",
    "pm": "scoop"
  }
]`},
	} {
		if out := capturerStdout(t, func() { runFacade(c.argv) }); out != c.attendu {
			t.Errorf("%v rend\n%q\nattendu\n%q", c.argv, out, c.attendu)
		}
	}
}

// isolerConfiguration fait lire au binaire un fichier de configuration à soi, et neutralise
// JIGGER_THEME : le verdict ne doit rien devoir au shell qui lance `go test` (#186).
func isolerConfiguration(t *testing.T, contenu string) {
	t.Helper()
	t.Setenv("JIGGER_THEME", "")
	chemin := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(chemin, []byte(contenu), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JIGGER_CONFIG", chemin)
	config.Recharger()
	t.Cleanup(config.Recharger)
}

// rendreSSH rend le popup d'une ligne ssh, sur un ~/.ssh/config fabriqué : le seul
// fournisseur dont les candidats ne dépendent pas de la machine.
func rendreSSH(t *testing.T, couleur string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".ssh", "config")
	if err := os.WriteFile(cfg, []byte("Host serveur\n    HostName 10.0.0.1\nHost autre\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return capturerStdout(t, func() {
		runRender([]string{"--line", "ssh ", "--color", couleur, "--focus=true"})
	})
}

var couleurFigee = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;[25];`)

// Le thème « terminal » atteint le popup par l'environnement comme par le fichier (#201).
// Le cas par défaut est rejoué d'abord : sans lui, un rendu qui aurait perdu toute
// couleur passerait le test pour une bonne raison qu'il n'a pas.
func TestRenderSuitLeTheme(t *testing.T) {
	isolerConfiguration(t, "")
	if !couleurFigee.MatchString(rendreSSH(t, "truecolor")) {
		t.Fatal("thème par défaut : le panneau sombre et ses couleurs figées devraient être là")
	}

	t.Setenv("JIGGER_THEME", "terminal")
	if s := rendreSSH(t, "truecolor"); couleurFigee.MatchString(s) {
		t.Errorf("JIGGER_THEME=terminal : couleur figée dans le rendu\n%q", s)
	}

	isolerConfiguration(t, "theme = terminal\n")
	if s := rendreSSH(t, "truecolor"); couleurFigee.MatchString(s) {
		t.Errorf("theme = terminal dans le fichier : couleur figée dans le rendu\n%q", s)
	}
}

// L'aperçu montre ce que l'utilisateur verra : sous le thème « terminal », lui aussi perd
// le panneau sombre. C'est un second point d'entrée, que rien ne relie à `render`.
func TestDemoSuitLeTheme(t *testing.T) {
	isolerConfiguration(t, "theme = terminal\n")
	if s := capturerStdout(t, runDemo); couleurFigee.MatchString(s) {
		t.Errorf("jigger demo sous le thème terminal : couleur figée\n%q", s)
	}
}

// Chaque point d'entrée qui dessine — popup, sélecteur, désambiguïsation, élévation, vue
// paginée, écran de configuration, aperçu — fixe son profil par appliquerProfil, qui y
// mêle le thème. Un SetColorProfile direct échapperait au thème sans que rien ne le dise :
// les points d'entrée qui ont besoin d'un terminal ne s'éprouvent pas ici, c'est donc le
// source qu'on interroge.
func TestAucunPointDEntreeNEchappeAuTheme(t *testing.T) {
	for _, fichier := range []string{"main.go", "config_cli.go"} {
		src, err := os.ReadFile(fichier)
		if err != nil {
			t.Fatal(err)
		}
		n := strings.Count(string(src), "lipgloss.SetColorProfile(")
		if fichier == "main.go" {
			n-- // celui d'appliquerProfil lui-même
		}
		if n != 0 {
			t.Errorf("%s : %d appel(s) à lipgloss.SetColorProfile hors d'appliquerProfil", fichier, n)
		}
	}
}

// Le réglage déclaré (internal/config) et le rendu (internal/ui) parlent des mêmes thèmes.
// Les deux paquets ne se connaissent pas ; sans ce test, renommer une constante d'un côté
// laisserait l'écran de configuration proposer une valeur que le rendu ne reconnaît plus
// — sans effet, et sans erreur, puisqu'un thème inconnu vaut le défaut.
func TestThemesDeclaresConnusDuRendu(t *testing.T) {
	r, ok := config.Trouver("theme")
	if !ok {
		t.Fatal("le réglage theme n'est pas déclaré")
	}
	if r.Defaut != ui.ThemeJigger {
		t.Errorf("défaut déclaré %q, attendu %q", r.Defaut, ui.ThemeJigger)
	}
	attendus := []string{ui.ThemeJigger, ui.ThemeTerminal}
	if !r.Ferme || strings.Join(r.Choix, ",") != strings.Join(attendus, ",") {
		t.Errorf("choix déclarés %q (fermé=%v), attendu %q, liste fermée", r.Choix, r.Ferme, attendus)
	}
}
