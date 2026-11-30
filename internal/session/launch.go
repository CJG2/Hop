package session

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Available indique si tmux est installé.
func (t *Tmux) Available() bool {
	_, err := exec.LookPath(t.Bin)
	return err == nil
}

// LaunchArgs renvoie la commande à exécuter (à la place du processus courant) pour
// ouvrir Hop dans son tmux : on rejoint la session existante — les sessions SSH ont
// survécu à la fermeture du terminal — ou on en crée une. exe est le binaire hop.
func (t *Tmux) LaunchArgs(confPath, exe string) ([]string, error) {
	env := []string{"-e", EnvInner + "=1", "-e", "COLORTERM=truecolor"}
	base := []string{t.Bin, "-L", t.Socket}
	if _, err := t.run("has-session", "-t", Name); err != nil {
		args := append(append(base, "-f", confPath, "new-session", "-s", Name, "-n", Name), env...)
		return append(args, "--", exe), nil
	}
	// Serveur déjà là : on recharge la configuration (Hop a pu être mis à jour) et on
	// recrée la fenêtre de la liste si elle a disparu.
	if _, err := t.run("source-file", confPath); err != nil {
		return nil, fmt.Errorf("configuration tmux : %w", err)
	}
	names, err := t.run("list-windows", "-t", Name+":", "-F", "#{window_name}")
	if err != nil {
		return nil, err
	}
	list := strings.Split(names, "\n")
	if !contains(list, Name) {
		args := append(append([]string{"new-window", "-d", "-b", "-t", Name + ":^", "-n", Name}, env...), "--", exe)
		if _, err := t.run(args...); err != nil {
			return nil, err
		}
		list = append(list, Name)
	}
	// La barre d'onglets n'apparaît que s'il y a des sessions.
	status := "off"
	if len(list) > 1 {
		status = "on"
	}
	if _, err := t.run("set-option", "-t", Name, "status", status); err != nil {
		return nil, err
	}
	return append(base, "attach-session", "-t", Name+":"+Name), nil
}

// LaunchEnv est l'environnement du processus tmux lancé : sans TMUX, pour pouvoir
// démarrer Hop depuis une autre session tmux.
func LaunchEnv() []string { return withoutTMUX(os.Environ()) }

func withoutTMUX(env []string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, "TMUX=") && !strings.HasPrefix(e, "TMUX_PANE=") {
			out = append(out, e)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
