package sshconfig

import (
	"fmt"
	"strings"
)

// AddHost ajoute un bloc Host. S'il est donné, after désigne l'hôte après lequel
// insérer le bloc (dans le même fichier), pour garder les nœuds d'un cluster ensemble.
// Sinon le bloc va à la fin de target (le fichier principal si target est nil).
func (c *Config) AddHost(e HostEntry, after string, target *File) error {
	if !validName(e.Alias) {
		return ErrInvalidName
	}
	if _, ok := c.Find(e.Alias); ok {
		return fmt.Errorf("%s : %w", e.Alias, ErrExists)
	}
	if after != "" {
		h, ok := c.Find(after)
		if !ok {
			return fmt.Errorf("%s : %w", after, ErrNotFound)
		}
		return h.File.addHost(e, h.Block.End)
	}
	if target == nil {
		target = c.Files[0]
	}
	return target.addHost(e, target.contentEnd())
}

// SetOption fixe (ou supprime si value est vide) une directive de l'hôte.
func (c *Config) SetOption(alias, key, value string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.SetOption(h.Alias, key, value)
}

// RenameHost renomme un alias.
func (c *Config) RenameHost(alias, name string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	if !strings.EqualFold(alias, name) {
		if _, taken := c.Find(name); taken {
			return fmt.Errorf("%s : %w", name, ErrExists)
		}
	}
	return h.File.RenameHost(h.Alias, name)
}

// RemoveHost supprime un alias (et son bloc s'il était seul dedans).
func (c *Config) RemoveHost(alias string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.RemoveHost(h.Alias)
}

// SetMeta écrit (ou retire si m est vide) le commentaire « # hop: … » de l'hôte.
func (c *Config) SetMeta(alias string, m Meta) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.SetMeta(h.Alias, m)
}
