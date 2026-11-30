package app

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"

	"github.com/CJG2/Hop/internal/session"
)

// Start ouvre l'interface. Hors de son tmux, Hop s'y relance d'abord (onglets, Ctrl+G,
// sessions qui survivent au terminal) ; sans tmux, ou avec HOP_NO_TMUX=1, il s'ouvre
// en plein écran et les sessions ssh le remplacent le temps de leur durée.
func Start(env Env, configPath string, stderr io.Writer) error {
	if !env.InTmux && !env.NoTmux {
		if t := session.New(); t.Available() {
			err := launch(env, t) // ne revient qu'en cas d'échec
			fmt.Fprintln(stderr, "hop : onglets indisponibles ("+err.Error()+"), mode plein écran")
		}
	}
	return Run(env, configPath, stderr)
}

// launch remplace le processus courant par le client tmux de Hop.
func launch(env Env, t *session.Tmux) error {
	if err := os.MkdirAll(env.StateDir, 0o700); err != nil {
		return err
	}
	if err := session.WriteConfig(env.tmuxConf(), session.TrueColor(env.Environ)); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args, err := t.LaunchArgs(env.tmuxConf(), exe)
	if err != nil {
		return err
	}
	bin, err := exec.LookPath(t.Bin)
	if err != nil {
		return err
	}
	return syscall.Exec(bin, args, session.LaunchEnv())
}
