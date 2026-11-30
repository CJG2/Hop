package manage

import (
	"errors"
	"fmt"
	"strings"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
)

// settle place chaque hôte de targets dans son cluster ("" = sans cluster) et garde
// tous les autres là où ils étaient (baseline). On compte d'abord sur la déduction ;
// un « # hop: cluster=… » n'est écrit que pour les hôtes qui ne tombent pas au bon
// endroit. Un hôte explicite ne compte plus dans la déduction, ce qui peut déplacer un
// voisin : on recommence jusqu'à ce que plus rien ne bouge.
func (m *Manager) settle(targets map[string]string, baseline map[string]string) error {
	want := map[string]string{}
	for k, v := range baseline {
		want[k] = v
	}
	for alias, target := range targets {
		want[strings.ToLower(alias)] = target
		if err := m.setCluster(alias, ""); err != nil { // d'abord : déduction seule
			return err
		}
	}
	for range len(want) + 2 {
		inv := inventory.Build(m.cfg.Hosts(), m.defUser)
		moved := false
		for _, c := range inv.Clusters {
			for _, h := range c.Hosts {
				w, ok := want[strings.ToLower(h.Alias)]
				if !ok || strings.EqualFold(clusterName(c), w) {
					continue
				}
				explicit := w
				if w == "" {
					explicit = inventory.NoCluster
				}
				if err := m.setCluster(h.Alias, explicit); err != nil {
					return err
				}
				moved = true
			}
		}
		if !moved {
			m.inv = inv
			return nil
		}
	}
	return errors.New("placement des hôtes impossible à stabiliser")
}

// setCluster écrit la valeur « cluster= » du commentaire hop (les tags sont gardés).
func (m *Manager) setCluster(alias, cluster string) error {
	sh, ok := m.cfg.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, sshconfig.ErrNotFound)
	}
	if sh.Meta.Cluster == cluster {
		return nil
	}
	meta := sh.Meta
	meta.Cluster = cluster
	return m.cfg.SetMeta(alias, meta)
}

// assignments : alias (minuscules) → nom du cluster ("" pour sans cluster).
func assignments(inv *inventory.Inventory) map[string]string {
	out := map[string]string{}
	for _, c := range inv.Clusters {
		for _, h := range c.Hosts {
			out[strings.ToLower(h.Alias)] = clusterName(c)
		}
	}
	return out
}

func clusterName(c *inventory.Cluster) string {
	if c.Solo {
		return ""
	}
	return c.Name
}
