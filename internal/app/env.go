// Package app assemble Hop : il lit l'environnement, construit les dépendances de
// l'interface et exécute les commandes (interface, hop check). cmd/hop ne fait que
// lui passer les arguments.
package app

import (
	"os"
	"os/user"
	"path/filepath"

	"github.com/CJG2/Hop/internal/session"
	"github.com/CJG2/Hop/internal/state"
)

// DefaultConfig est la configuration SSH lue par défaut.
const DefaultConfig = "~/.ssh/config"

// Env regroupe ce que Hop lit de son environnement, une fois au démarrage.
type Env struct {
	Home     string   // répertoire personnel
	StateDir string   // ~/.local/state/hop : état, cache, sauvegardes, sockets
	User     string   // utilisateur local (User par défaut de ssh)
	InTmux   bool     // Hop tourne dans son propre tmux (onglets disponibles)
	NoTmux   bool     // HOP_NO_TMUX : ne pas utiliser tmux
	Environ  []string // variables d'environnement brutes
}

// LoadEnv lit l'environnement du processus.
func LoadEnv() (Env, error) {
	dir, err := state.Dir()
	if err != nil {
		return Env{}, err
	}
	home, _ := os.UserHomeDir()
	return Env{
		Home:     home,
		StateDir: dir,
		User:     localUser(),
		InTmux:   os.Getenv(session.EnvInner) != "",
		NoTmux:   os.Getenv("HOP_NO_TMUX") != "",
		Environ:  os.Environ(),
	}, nil
}

// Chemins dans le répertoire d'état.
func (e Env) backupDir() string  { return filepath.Join(e.StateDir, "backups") }
func (e Env) controlDir() string { return filepath.Join(e.StateDir, "cm") }
func (e Env) tmuxConf() string   { return filepath.Join(e.StateDir, "tmux.conf") }

func localUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return os.Getenv("USER")
}
