package app

import (
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/CJG2/Hop/internal/manage"
	"github.com/CJG2/Hop/internal/sshconfig"
	"github.com/CJG2/Hop/internal/state"
	"github.com/CJG2/Hop/internal/ui"
)

// Run ouvre l'interface sur la configuration configPath, jusqu'à ce qu'on la quitte.
func Run(env Env, configPath string, stderr io.Writer) error {
	mgr, err := manage.Open(configPath, sshconfig.Options{}, env.backupDir(), env.User)
	if err != nil {
		return err
	}
	var saveErr error
	deps := newDeps(env, mgr, func(err error) { saveErr = err })
	model := ui.New(mgr.Inventory(), state.Load(env.StateDir), deps)

	var opts []tea.ProgramOption
	if env.InTmux {
		// Le tmux de Hop transmet les couleurs 24 bits (ou les convertit lui-même si le
		// terminal ne les affiche pas) : sans cela, elles seraient réduites à 256 couleurs.
		opts = append(opts, tea.WithColorProfile(colorprofile.TrueColor))
	}
	if _, err := tea.NewProgram(model, opts...).Run(); err != nil {
		return err
	}

	for _, w := range mgr.Config().Warnings {
		fmt.Fprintln(stderr, "hop : attention :", w)
	}
	if saveErr != nil {
		return fmt.Errorf("état non enregistré : %w", saveErr)
	}
	return nil
}
