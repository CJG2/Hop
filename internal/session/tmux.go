// Package session ouvre les sessions SSH dans des onglets, grâce à un serveur tmux dédié
// à Hop (socket « hop », configuration propre : ~/.tmux.conf n'est ni lu ni modifié).
//
//   - fenêtre « hop » : la liste ; chaque session (ssh, docker exec, logs) a sa fenêtre ;
//   - Ctrl+G : de la liste vers la dernière session, et de toute session vers la liste ;
//   - Alt+1…9 : onglet n ; Alt+0 : la liste ;
//   - fermer le terminal ne ferme rien : relancer `hop` retrouve les sessions.
package session

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	Socket    = "hop" // tmux -L hop
	Name      = "hop" // nom de la session tmux et de la fenêtre de la liste
	keyOption = "@hop_key"
	// EnvInner est posé dans la fenêtre de la liste : Hop sait qu'il tourne dans son tmux.
	EnvInner = "HOP_INNER"
)

// Tmux pilote le serveur tmux de Hop.
type Tmux struct {
	Bin    string // binaire tmux (défaut « tmux »)
	Socket string // nom du socket (-L)
}

func New() *Tmux { return &Tmux{Bin: "tmux", Socket: Socket} }

func (t *Tmux) cmd(args ...string) *exec.Cmd {
	c := exec.Command(t.Bin, append([]string{"-L", t.Socket}, args...)...)
	c.Env = withoutTMUX(os.Environ())
	return c
}

func (t *Tmux) run(args ...string) (string, error) {
	var out, errb bytes.Buffer
	c := t.cmd(args...)
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// window est une fenêtre de session (hors liste).
type window struct {
	id, key string
}

func (t *Tmux) windows() ([]window, error) {
	out, err := t.run("list-windows", "-t", Name+":", "-F", "#{window_id}\t#{window_name}\t#{"+keyOption+"}")
	if err != nil {
		return nil, err
	}
	var ws []window
	for _, l := range strings.Split(out, "\n") {
		parts := strings.SplitN(l, "\t", 3)
		if len(parts) == 3 && parts[2] != "" {
			ws = append(ws, window{id: parts[0], key: parts[2]})
		}
	}
	return ws, nil
}

// Icônes d'onglet par type de session, et leur couleur (comme le prototype).
var icons = map[string][2]string{
	"host": {"●", "#4ade80"},
	"exec": {"▣", "#7dd3fc"},
	"logs": {"≡", "#7dd3fc"},
}

// Open affiche la session identifiée par key : la fenêtre existante si elle est encore
// ouverte, sinon une nouvelle fenêtre nommée name qui exécute argv. kind (host, exec,
// logs) choisit l'icône de l'onglet.
func (t *Tmux) Open(key, kind, name string, argv []string) error {
	ws, err := t.windows()
	if err != nil {
		return err
	}
	for _, w := range ws {
		if w.key == key {
			_, err := t.run("select-window", "-t", w.id)
			return err
		}
	}
	// Création et réglages en une seule commande tmux (séparateur « ; ») : ils
	// s'appliquent avant que la fenêtre puisse disparaître, même si sa commande se
	// termine aussitôt.
	icon := icons[kind]
	args := []string{"new-window", "-t", Name + ":", "-n", name, "--"}
	args = append(args, argv...)
	for _, kv := range [][2]string{{keyOption, key}, {"@hop_icon", icon[0]}, {"@hop_icolor", icon[1]}} {
		args = append(args, ";", "set-option", "-w", kv[0], kv[1])
	}
	_, err = t.run(args...)
	return err
}

// Count renvoie le nombre de sessions ouvertes (sans la liste).
func (t *Tmux) Count() int {
	ws, err := t.windows()
	if err != nil {
		return 0
	}
	return len(ws)
}

// Select affiche l'onglet n (1 = première session). Erreur s'il n'existe pas.
func (t *Tmux) Select(n int) error {
	if _, err := t.run("select-window", "-t", Name+":"+strconv.Itoa(n)); err != nil {
		return fmt.Errorf("pas d’onglet %d", n)
	}
	return nil
}

// Last revient à la dernière session affichée.
func (t *Tmux) Last() error {
	_, err := t.run("last-window", "-t", Name+":")
	return err
}

// KillAll ferme toutes les sessions et Hop lui-même (arrêt du serveur tmux).
func (t *Tmux) KillAll() error {
	_, err := t.run("kill-server")
	return err
}
