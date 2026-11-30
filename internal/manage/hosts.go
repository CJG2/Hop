package manage

import (
	"fmt"
	"strings"

	"github.com/CJG2/Hop/internal/sshconfig"
)

// AddHost ajoute un hôte dans le fichier principal, juste après le dernier nœud de son
// cluster s'il y est, sinon à la fin.
func (m *Manager) AddHost(s HostSpec) error {
	if err := validate(s); err != nil {
		return err
	}
	if s.Cluster != "" && m.cluster(s.Cluster) == nil {
		return fmt.Errorf("cluster « %s » introuvable", s.Cluster)
	}
	baseline := assignments(m.inv)
	return m.apply(func() error {
		after := ""
		if c := m.cluster(s.Cluster); c != nil && len(c.Hosts) > 0 {
			if last := c.Hosts[len(c.Hosts)-1]; last.File == m.MainFile() {
				after = last.Alias
			}
		}
		if err := m.cfg.AddHost(entry(s), after, m.cfg.Files[0]); err != nil {
			return err
		}
		return m.settle(map[string]string{s.Alias: s.Cluster}, baseline)
	})
}

// EditHost modifie un hôte : renommage, champs, tags, cluster. Seuls les champs qui
// changent sont réécrits ; un champ absent de la config et inchangé n'est pas ajouté.
func (m *Manager) EditHost(alias string, s HostSpec) error {
	if err := validate(s); err != nil {
		return err
	}
	old, ok := m.cfg.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, sshconfig.ErrNotFound)
	}
	if s.Cluster != "" && m.cluster(s.Cluster) == nil {
		return fmt.Errorf("cluster « %s » introuvable", s.Cluster)
	}
	baseline := assignments(m.inv)
	delete(baseline, strings.ToLower(old.Alias))
	return m.apply(func() error {
		if s.Alias != old.Alias {
			if err := m.cfg.RenameHost(old.Alias, s.Alias); err != nil {
				return err
			}
		}
		user := s.User
		if old.User == "" && user == m.defUser {
			user = "" // User implicite (utilisateur local) : on ne l'écrit pas
		}
		port := s.Port
		if old.Port == "" && port == "22" {
			port = ""
		}
		for _, kv := range [][3]string{
			{"HostName", old.HostName, s.HostName}, {"User", old.User, user},
			{"Port", old.Port, port}, {"IdentityFile", old.IdentityFile, s.IdentityFile},
		} {
			if kv[1] != kv[2] {
				if err := m.cfg.SetOption(s.Alias, kv[0], kv[2]); err != nil {
					return err
				}
			}
		}
		if !sameTags(old.Meta.Tags, s.Tags) {
			meta := old.Meta
			meta.Tags = s.Tags
			if err := m.cfg.SetMeta(s.Alias, meta); err != nil {
				return err
			}
		}
		return m.settle(map[string]string{s.Alias: s.Cluster}, baseline)
	})
}

// DeleteHost supprime un hôte (son bloc et ses commentaires attachés). Les autres nœuds
// de son cluster y restent, même s'il n'en reste qu'un.
func (m *Manager) DeleteHost(alias string) error {
	baseline := assignments(m.inv)
	return m.apply(func() error {
		if err := m.cfg.RemoveHost(alias); err != nil {
			return err
		}
		return m.settle(nil, baseline)
	})
}
