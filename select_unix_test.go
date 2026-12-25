//go:build !windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Sans terminal de contrôle — cron, CI —, --select n'a nulle part où dessiner. Il refuse, le
// dit, n'imprime rien et échoue : une table partie sur la sortie standard deviendrait les
// arguments de `jg install $(jg search fd --select)` (#224).
//
// Le test se relance lui-même dans une session à part : c'est la seule façon de ne pas avoir
// de /dev/tty, même quand `go test` est lancé depuis un terminal.
func TestSelectSansTerminalDeControle(t *testing.T) {
	if os.Getenv("JIGGER_TEST_SELECT") == "1" {
		os.Exit(runFacade([]string{"outdated", "--pm", "scoop", "--select"}))
	}

	racine := t.TempDir()
	for chemin, contenu := range map[string]string{
		"apps/ripgrep/current/manifest.json": `{"version":"14.1.0"}`,
		"apps/ripgrep/current/install.json":  `{"bucket":"main"}`,
		"buckets/main/bucket/ripgrep.json":   `{"version":"15.1.0"}`,
	} {
		complet := filepath.Join(racine, chemin)
		if err := os.MkdirAll(filepath.Dir(complet), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(complet, []byte(contenu), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	c := exec.Command(os.Args[0], "-test.run=^TestSelectSansTerminalDeControle$")
	c.Env = append(os.Environ(), "JIGGER_TEST_SELECT=1", "JIGGER_LANG=en",
		"SCOOP="+racine, "SCOOP_GLOBAL="+filepath.Join(racine, "aucun"))
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var sortie, erreurs bytes.Buffer
	c.Stdout, c.Stderr = &sortie, &erreurs
	err := c.Run()

	if sortie.Len() != 0 {
		t.Errorf("la sortie standard porte %q, attendu rien", sortie.String())
	}
	if !strings.Contains(erreurs.String(), "--select needs a terminal") {
		t.Errorf("le refus ne dit pas pourquoi : %q", erreurs.String())
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 2 {
		t.Errorf("code de sortie : %v, attendu 2", err)
	}
}
