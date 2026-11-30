// Package clipboard copie du texte dans le presse-papiers du système.
package clipboard

import (
	"bytes"
	"errors"
	"os/exec"
)

// ErrUnavailable : aucun outil de presse-papiers n'est installé. L'interface se
// rabat alors sur la séquence OSC 52, transmise par le terminal.
var ErrUnavailable = errors.New("aucun outil de presse-papiers")

// tools : les outils essayés, dans l'ordre (macOS, Wayland, X11).
var tools = [][]string{
	{"pbcopy"},
	{"wl-copy"},
	{"xclip", "-selection", "clipboard"},
	{"xsel", "--clipboard", "--input"},
}

// Copy copie text avec le premier outil disponible.
func Copy(text string) error {
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.Command(t[0], t[1:]...)
		cmd.Stdin = bytes.NewBufferString(text)
		return cmd.Run()
	}
	return ErrUnavailable
}
