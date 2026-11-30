// Package state garde ce que Hop retient entre deux lancements (dernières connexions,
// clusters repliés), dans $XDG_STATE_HOME/hop (défaut : ~/.local/state/hop).
// Rien de tout ça n'est écrit dans ~/.ssh.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type State struct {
	LastSeen  map[string]time.Time `json:"last_seen"` // alias en minuscules → dernière connexion
	Collapsed map[string]bool      `json:"collapsed"` // nom de cluster en minuscules → replié

	path string
}

// Dir renvoie le répertoire d'état de Hop.
func Dir() (string, error) {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "hop"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "hop"), nil
}

// Load lit state.json dans dir. Un fichier absent ou illisible donne un état vide :
// l'état n'est qu'un confort, il ne doit jamais empêcher Hop de démarrer.
func Load(dir string) *State {
	s := &State{path: filepath.Join(dir, "state.json")}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	if s.LastSeen == nil {
		s.LastSeen = map[string]time.Time{}
	}
	if s.Collapsed == nil {
		s.Collapsed = map[string]bool{}
	}
	return s
}

// Save écrit l'état de façon atomique.
func (s *State) Save() error {
	if s.path == "" {
		return errors.New("state: chemin inconnu")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *State) Seen(alias string) (time.Time, bool) {
	t, ok := s.LastSeen[strings.ToLower(alias)]
	return t, ok
}

func (s *State) MarkSeen(alias string, t time.Time) { s.LastSeen[strings.ToLower(alias)] = t }

func (s *State) IsCollapsed(cluster string) bool { return s.Collapsed[strings.ToLower(cluster)] }

func (s *State) SetCollapsed(cluster string, v bool) {
	if v {
		s.Collapsed[strings.ToLower(cluster)] = true
	} else {
		delete(s.Collapsed, strings.ToLower(cluster))
	}
}

// Ago formate une date passée en français : « à l'instant », « il y a 5 min »…, « jamais ».
func Ago(t time.Time, now time.Time) string {
	if t.IsZero() {
		return "jamais"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "à l’instant"
	case d < time.Hour:
		return "il y a " + strconv.Itoa(int(d/time.Minute)) + " min"
	case d < 24*time.Hour:
		return "il y a " + strconv.Itoa(int(d/time.Hour)) + " h"
	case d < 7*24*time.Hour:
		return "il y a " + strconv.Itoa(int(d/(24*time.Hour))) + " j"
	case d < 30*24*time.Hour:
		return "il y a " + strconv.Itoa(int(d/(7*24*time.Hour))) + " sem."
	case d < 365*24*time.Hour:
		return "il y a " + strconv.Itoa(int(d/(30*24*time.Hour))) + " mois"
	default:
		return "il y a " + strconv.Itoa(int(d/(365*24*time.Hour))) + " an(s)"
	}
}
