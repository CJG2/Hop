package ui

import (
	"strings"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
)

type rowKind int

const (
	rowCluster rowKind = iota
	rowHost
	rowCtr // conteneur trouvé par la recherche, affiché sous son hôte
)

// row est une ligne de l'arbre de gauche.
type row struct {
	kind   rowKind
	c      *inventory.Cluster
	h      *inventory.Host  // nil pour un cluster
	k      docker.Container // pour rowCtr
	direct bool             // hôte trouvé par la recherche (et pas seulement via son cluster)
}

func (r row) key() string {
	switch r.kind {
	case rowCluster:
		return "c:" + strings.ToLower(r.c.Name)
	case rowCtr:
		return "k:" + strings.ToLower(r.h.Alias) + ":" + r.k.ID
	}
	return "h:" + strings.ToLower(r.h.Alias)
}

// buildRows calcule les lignes visibles, comme view() dans le prototype :
//   - sans recherche, les clusters repliés cachent leurs hôtes ;
//   - avec une recherche, un cluster trouvé (nom ou #tag) montre tous ses hôtes,
//     sinon seuls les hôtes trouvés sont montrés, sous leur cluster déplié ;
//   - keep (filtre Tab, nil = tous) retire des hôtes ; les clusters vides disparaissent ;
//   - ctrs donne les conteneurs connus d'un hôte : ceux qui correspondent à la recherche
//     sont listés sous leur hôte, qui apparaît alors même s'il ne correspond pas lui-même.
func buildRows(inv *inventory.Inventory, query string, collapsed func(*inventory.Cluster) bool,
	keep func(*inventory.Host) bool, ctrs func(*inventory.Host) []docker.Container) []row {
	q := strings.ToLower(strings.TrimSpace(query))
	var rows []row
	for _, c := range inv.Clusters {
		cm := inventory.MatchCluster(c, q)
		var hosts []row
		for _, h := range c.Hosts {
			if keep != nil && !keep(h) {
				continue
			}
			hm := q == "" || cm || inventory.MatchHost(h, q)
			var found []row
			if q != "" && ctrs != nil {
				for _, k := range ctrs(h) {
					if k.Matches(q) {
						found = append(found, row{kind: rowCtr, c: c, h: h, k: k})
					}
				}
			}
			if hm || len(found) > 0 {
				hosts = append(hosts, row{kind: rowHost, c: c, h: h, direct: q != "" && hm && !cm})
				hosts = append(hosts, found...)
			}
		}
		filtered := keep != nil
		if len(hosts) == 0 && (c.Solo || q != "" || filtered) {
			continue
		}
		rows = append(rows, row{kind: rowCluster, c: c})
		if q != "" || filtered || !collapsed(c) {
			rows = append(rows, hosts...)
		}
	}
	return rows
}

// pickIndex retrouve la sélection après un changement de lignes : même clé si elle est
// encore visible ; sinon, pendant une recherche, le premier hôte trouvé ; sinon la
// même position, bornée.
func pickIndex(rows []row, key string, prev int, searching bool) int {
	if len(rows) == 0 {
		return -1
	}
	for i, r := range rows {
		if r.key() == key {
			return i
		}
	}
	if searching {
		for i, r := range rows {
			if r.direct || r.kind == rowCtr {
				return i
			}
		}
		for i, r := range rows {
			if r.kind == rowHost {
				return i
			}
		}
	}
	return min(max(prev, 0), len(rows)-1)
}
