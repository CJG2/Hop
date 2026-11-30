package docker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Snapshot est le dernier `docker ps` connu d'un hôte.
type Snapshot struct {
	At          time.Time   `json:"at"`
	Sudo        bool        `json:"sudo"`                  // docker n'est accessible qu'avec sudo
	Unavailable string      `json:"unavailable,omitempty"` // pourquoi il n'y a pas de liste (docker absent…)
	Containers  []Container `json:"containers"`
}

// Groups regroupe les conteneurs du snapshot.
func (s *Snapshot) Groups() []Group { return GroupContainers(s.Containers) }

// Cache garde les snapshots entre deux lancements, dans containers.json.
type Cache struct {
	Hosts map[string]*Snapshot `json:"hosts"` // alias en minuscules

	path string
}

// LoadCache lit le cache ; absent ou illisible, il est simplement vide.
func LoadCache(dir string) *Cache {
	c := &Cache{path: filepath.Join(dir, "containers.json")}
	if data, err := os.ReadFile(c.path); err == nil {
		_ = json.Unmarshal(data, c)
	}
	if c.Hosts == nil {
		c.Hosts = map[string]*Snapshot{}
	}
	for _, s := range c.Hosts {
		for i := range s.Containers {
			s.Containers[i].derive()
		}
	}
	return c
}

func (c *Cache) Get(alias string) *Snapshot { return c.Hosts[strings.ToLower(alias)] }

func (c *Cache) Put(alias string, s *Snapshot) { c.Hosts[strings.ToLower(alias)] = s }

// NewCache renvoie un cache en mémoire seulement (Save ne fait rien).
func NewCache() *Cache { return &Cache{Hosts: map[string]*Snapshot{}} }

// Save écrit le cache de façon atomique.
func (c *Cache) Save() error {
	if c.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
