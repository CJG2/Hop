// Commande hop.
//
//	hop          ouvre l'interface (liste des hôtes de ~/.ssh/config)
//	hop check    lit la configuration, liste les hôtes et vérifie que Hop sait la
//	             réécrire à l'identique ; n'écrit rien
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"syscall"
	"text/tabwriter"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/manage"
	"github.com/CJG2/Hop/internal/probe"
	"github.com/CJG2/Hop/internal/remote"
	"github.com/CJG2/Hop/internal/session"
	"github.com/CJG2/Hop/internal/sshconfig"
	"github.com/CJG2/Hop/internal/state"
	"github.com/CJG2/Hop/internal/ui"
)

const usage = "usage : hop [check [~/.ssh/config] | --version]"

// version est fixée à la compilation (make install : -ldflags "-X main.version=…").
var version = "dev"

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 0:
		// Hors de son tmux, Hop s'y relance (onglets, Ctrl+G, sessions qui survivent au
		// terminal). Sans tmux, ou avec HOP_NO_TMUX=1 : plein écran puis retour à la liste.
		if os.Getenv(session.EnvInner) == "" && os.Getenv("HOP_NO_TMUX") == "" {
			if t := session.New(); t.Available() {
				err = launch(t) // ne revient qu'en cas d'échec
				fmt.Fprintln(os.Stderr, "hop : onglets indisponibles ("+err.Error()+"), mode plein écran")
			}
		}
		err = run("~/.ssh/config")
	case args[0] == "check":
		path := "~/.ssh/config"
		if len(args) > 1 {
			path = args[1]
		}
		err = check(path)
	case args[0] == "-v" || args[0] == "--version" || args[0] == "version":
		fmt.Println("hop", version)
		return
	case args[0] == "-h" || args[0] == "--help" || args[0] == "help":
		fmt.Println(usage)
		return
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hop :", err)
		os.Exit(1)
	}
}

func run(path string) error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	mgr, err := manage.Open(path, sshconfig.Options{}, filepath.Join(dir, "backups"), localUser())
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	inv := mgr.Inventory()
	r := remote.New(filepath.Join(dir, "cm"))

	// Dans le tmux de Hop, les sessions s'ouvrent dans des onglets.
	inTmux := os.Getenv(session.EnvInner) != ""
	var sessions ui.Sessions
	if inTmux {
		sessions = session.New()
	}
	sshCommand := func(args []string) *exec.Cmd {
		argv := session.Wrap(args, inTmux)
		return exec.Command(argv[0], argv[1:]...)
	}

	var saveErr error
	m := ui.New(inv, state.Load(dir), ui.Deps{
		SSH:  func(alias string) *exec.Cmd { return sshCommand(r.Session(alias)) },
		Copy: copyToClipboard,
		Ping: probe.New(3*time.Second, 16).Ping,
		DockerPS: func(alias string) (*docker.Snapshot, error) {
			return r.DockerPS(context.Background(), alias)
		},
		Exec: func(alias string, sudo bool, id string, logs bool) *exec.Cmd {
			if logs {
				return sshCommand(r.Logs(alias, sudo, id))
			}
			return sshCommand(r.Exec(alias, sudo, id))
		},
		Cache:       docker.LoadCache(dir),
		AutoDocker:  true,
		Manager:     mgr,
		DefaultUser: localUser(),
		Sessions:    sessions,
		InTmux:      inTmux,
		Home:        home,
		OnError:     func(err error) { saveErr = err },
	})
	var opts []tea.ProgramOption
	if inTmux {
		// Le tmux de Hop transmet les couleurs 24 bits (ou les convertit lui-même si le
		// terminal ne les affiche pas) : sans cela, elles seraient réduites à 256 couleurs.
		opts = append(opts, tea.WithColorProfile(colorprofile.TrueColor))
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		return err
	}
	for _, w := range mgr.Config().Warnings {
		fmt.Fprintln(os.Stderr, "hop : attention :", w)
	}
	if saveErr != nil {
		return fmt.Errorf("état non enregistré : %w", saveErr)
	}
	return nil
}

// copyToClipboard essaie les outils du système ; sans eux, l'interface passe par OSC 52.
func copyToClipboard(text string) error {
	for _, c := range [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdin = bytes.NewBufferString(text)
		return cmd.Run()
	}
	return errors.New("aucun outil de presse-papiers")
}

// launch remplace le processus courant par le client tmux de Hop.
func launch(t *session.Tmux) error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	conf := filepath.Join(dir, "tmux.conf")
	if err := session.WriteConfig(conf, session.TrueColor(os.Environ())); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args, err := t.LaunchArgs(conf, exe)
	if err != nil {
		return err
	}
	bin, err := exec.LookPath(t.Bin)
	if err != nil {
		return err
	}
	return syscall.Exec(bin, args, session.LaunchEnv())
}

func localUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return os.Getenv("USER")
}

func check(path string) error {
	c, err := sshconfig.Load(path, sshconfig.Options{})
	if err != nil {
		return err
	}

	ok := true
	fmt.Println("Fichiers :")
	for _, f := range c.Files {
		data, err := os.ReadFile(f.Path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		status := "aller-retour identique"
		if !bytes.Equal(f.Bytes(), data) {
			status = "ÉCHEC : la réécriture diffère de l'original"
			ok = false
		}
		fmt.Printf("  %s (%d blocs) : %s\n", f.Path, len(f.Blocks), status)
	}

	inv := inventory.Build(c.Hosts(), localUser())
	fmt.Println("\nHôtes :")
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "  CLUSTER\tALIAS\tHOSTNAME\tUSER\tPORT\tCLÉ")
	for _, cl := range inv.Clusters {
		for _, h := range cl.Hosts {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", cl.Name, h.Alias, h.Addr(), h.User, h.PortOrDefault(), dash(h.IdentityFile))
		}
	}
	w.Flush()

	for _, warn := range c.Warnings {
		fmt.Println("attention :", warn)
	}
	if !ok {
		return fmt.Errorf("la configuration ne peut pas être réécrite sans perte")
	}
	return nil
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
