package manage

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
)

// AddCluster crée un cluster à partir d'une liste d'IP : ssh-<nom>1, ssh-<nom>2…,
// ajoutés à la fin du fichier principal. Renvoie les alias créés.
func (m *Manager) AddCluster(name string, tags, ips []string, user, port, key string) ([]string, error) {
	if !validName(name) {
		return nil, sshconfig.ErrInvalidName
	}
	if strings.EqualFold(name, inventory.SoloName) || name == inventory.NoCluster {
		return nil, fmt.Errorf("nom de cluster réservé : %s", name)
	}
	if m.cluster(name) != nil {
		return nil, fmt.Errorf("le cluster « %s » existe déjà", name)
	}
	if len(ips) == 0 {
		return nil, errors.New("aucune adresse : un cluster n’existe que par ses hôtes")
	}
	if port != "" && !isPort(port) {
		return nil, errors.New("le port doit être un nombre entre 1 et 65535")
	}
	var aliases []string
	for i := range ips {
		a := "ssh-" + name + strconv.Itoa(i+1)
		if _, taken := m.cfg.Find(a); taken {
			return nil, fmt.Errorf("l’hôte %s existe déjà", a)
		}
		aliases = append(aliases, a)
	}
	baseline := assignments(m.inv)
	err := m.apply(func() error {
		for i, ip := range ips {
			s := HostSpec{Alias: aliases[i], HostName: ip, User: user, Port: port, IdentityFile: key, Tags: tags}
			after := ""
			if i > 0 {
				after = aliases[i-1]
			}
			if err := m.cfg.AddHost(entry(s), after, m.cfg.Files[0]); err != nil {
				return err
			}
		}
		// Placement une fois tous les nœuds écrits : à partir de 2, la déduction suffit.
		targets := map[string]string{}
		for _, a := range aliases {
			targets[a] = name
		}
		return m.settle(targets, baseline)
	})
	return aliases, err
}

// EditCluster renomme un cluster (commentaire « # hop: cluster=… » sur chacun de ses
// hôtes, alias inchangés) et remplace ses tags.
func (m *Manager) EditCluster(name, newName string, tags []string) error {
	c := m.cluster(name)
	if c == nil || c.Solo {
		return fmt.Errorf("cluster « %s » introuvable", name)
	}
	renamed := newName != c.Name
	if renamed {
		if !validName(newName) || newName == inventory.NoCluster {
			return sshconfig.ErrInvalidName
		}
		if other := m.cluster(newName); other != nil && other != c {
			return fmt.Errorf("le cluster « %s » existe déjà", newName)
		}
	}
	oldTags := c.Tags
	hosts := append([]*inventory.Host(nil), c.Hosts...)
	baseline := assignments(m.inv)
	return m.apply(func() error {
		for _, h := range hosts {
			sh, _ := m.cfg.Find(h.Alias)
			meta := sh.Meta
			if renamed {
				meta.Cluster = newName
			}
			meta.Tags = mergeTags(meta.Tags, oldTags, tags)
			if err := m.cfg.SetMeta(h.Alias, meta); err != nil {
				return err
			}
		}
		target := c.Name
		if renamed {
			target = newName
		}
		targets := map[string]string{}
		for _, h := range hosts {
			targets[h.Alias] = target
		}
		return m.settle(targets, baseline)
	})
}

// DeleteCluster supprime un cluster : avec ses hôtes, ou en les gardant dans « sans cluster ».
func (m *Manager) DeleteCluster(name string, keepHosts bool) error {
	c := m.cluster(name)
	if c == nil || c.Solo {
		return fmt.Errorf("cluster « %s » introuvable", name)
	}
	hosts := append([]*inventory.Host(nil), c.Hosts...)
	baseline := assignments(m.inv)
	return m.apply(func() error {
		targets := map[string]string{}
		for _, h := range hosts {
			if keepHosts {
				targets[h.Alias] = ""
			} else if err := m.cfg.RemoveHost(h.Alias); err != nil {
				return err
			}
		}
		return m.settle(targets, baseline)
	})
}

func findCluster(inv *inventory.Inventory, name string) *inventory.Cluster {
	for _, c := range inv.Clusters {
		if !c.Solo && strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

// mergeTags remplace, dans les tags d'un hôte, les anciens tags du cluster par les nouveaux.
func mergeTags(host, oldCluster, newCluster []string) []string {
	var out []string
	add := func(t string) {
		for _, x := range out {
			if strings.EqualFold(x, t) {
				return
			}
		}
		out = append(out, t)
	}
	for _, t := range host {
		drop := false
		for _, o := range oldCluster {
			drop = drop || strings.EqualFold(o, t)
		}
		if !drop {
			add(t)
		}
	}
	for _, t := range newCluster {
		add(t)
	}
	return out
}
