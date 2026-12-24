package pacman

import (
	"slices"
	"testing"
)

func TestLireDescriptions(t *testing.T) {
	// Sortie réelle de `pacman -Ss`, sans argument.
	got := lireDescriptions([]byte(`core/acl 2.4.0-1 [installed]
    Access control list utilities, libraries and headers
extra/firefox 162.0.2-1 (gecko browsers)
    Fast, Private & Safe Web Browser
extra/muet 1.0-1
extra/zsh 5.9.2-1
    A very advanced and programmable command interpreter (shell) for UNIX
`))
	want := [][2]string{
		{"acl", "Access control list utilities, libraries and headers"},
		{"firefox", "Fast, Private & Safe Web Browser"},
		{"zsh", "A very advanced and programmable command interpreter (shell) for UNIX"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("obtenu %q", got)
	}
}
