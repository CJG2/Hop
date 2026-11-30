// Package inventory transforme les hôtes lus dans ~/.ssh/config en arbre
// cluster › hôtes, et porte la recherche.
//
// Règles de regroupement :
//   - un commentaire « # hop: cluster=X » place l'hôte dans le cluster X ;
//   - sinon, les hôtes dont l'alias se termine par un numéro et qui partagent la même
//     racine forment un cluster, à partir de 2 hôtes (ssh-nova-prod1…4 → nova-prod) ;
//   - les autres vont dans le groupe « sans cluster », toujours affiché en dernier ;
//     « # hop: cluster=- » y force un hôte même si son nom formerait un cluster.
package inventory

import (
	"strings"

	"github.com/CJG2/Hop/internal/sshconfig"
)

// SoloName est le nom affiché du groupe des hôtes isolés.
const SoloName = "sans cluster"

// NoCluster, comme valeur de « # hop: cluster= », force l'hôte dans « sans cluster ».
const NoCluster = "-"

type Inventory struct {
	Clusters []*Cluster
}

type Cluster struct {
	Name  string
	Tags  []string // tags communs à tous ses hôtes
	Hosts []*Host
	Solo  bool // groupe « sans cluster »
}

type Host struct {
	Alias        string
	HostName     string // tel qu'écrit dans la config (peut être vide)
	User         string
	Port         string
	IdentityFile string
	Tags         []string
	File         string
	Line         int // ligne du « Host » (1-based)
	Cluster      *Cluster
}

// Addr renvoie l'adresse à joindre : HostName, ou l'alias lui-même.
func (h *Host) Addr() string {
	if h.HostName != "" {
		return h.HostName
	}
	return h.Alias
}

// PortOrDefault renvoie le port, 22 par défaut.
func (h *Host) PortOrDefault() string {
	if h.Port != "" {
		return h.Port
	}
	return "22"
}

// Build construit l'inventaire. defaultUser remplace un User absent (l'utilisateur local, comme ssh).
func Build(hosts []sshconfig.Host, defaultUser string) *Inventory {
	stems := map[string]int{}
	for _, h := range hosts {
		if h.Meta.Cluster == "" {
			if s, ok := Stem(h.Alias); ok {
				stems[strings.ToLower(s)]++
			}
		}
	}

	inv := &Inventory{}
	byName := map[string]*Cluster{}
	solo := &Cluster{Name: SoloName, Solo: true}
	for _, sh := range hosts {
		h := &Host{
			Alias: sh.Alias, HostName: sh.HostName, User: sh.User, Port: sh.Port,
			IdentityFile: sh.IdentityFile, Tags: sh.Meta.Tags, File: sh.File.Path, Line: sh.Block.Header + 1,
		}
		if h.User == "" {
			h.User = defaultUser
		}
		name := sh.Meta.Cluster
		if name == NoCluster {
			name = ""
		} else if name == "" {
			if s, ok := Stem(sh.Alias); ok && stems[strings.ToLower(s)] >= 2 {
				name = s
			}
		}
		c := solo
		if name != "" {
			key := strings.ToLower(name)
			if c = byName[key]; c == nil {
				c = &Cluster{Name: name}
				byName[key] = c
				inv.Clusters = append(inv.Clusters, c)
			}
		}
		h.Cluster = c
		c.Hosts = append(c.Hosts, h)
	}
	for _, c := range inv.Clusters {
		c.Tags = commonTags(c.Hosts)
	}
	if len(solo.Hosts) > 0 {
		inv.Clusters = append(inv.Clusters, solo)
	}
	return inv
}

// Stem renvoie la racine de cluster d'un alias terminé par un numéro :
// « ssh-nova-prod1 » → « nova-prod », « web-02 » → « web ». ok est faux sans numéro final.
func Stem(alias string) (string, bool) {
	s := strings.TrimRight(alias, "0123456789")
	if s == alias {
		return "", false
	}
	s = strings.TrimRight(s, "-_.")
	if low := strings.ToLower(s); strings.HasPrefix(low, "ssh-") || strings.HasPrefix(low, "ssh_") {
		s = s[4:]
	}
	if s == "" {
		return "", false
	}
	return s, true
}

// Hosts renvoie tous les hôtes, dans l'ordre d'affichage.
func (inv *Inventory) Hosts() []*Host {
	var out []*Host
	for _, c := range inv.Clusters {
		out = append(out, c.Hosts...)
	}
	return out
}

// RealClusters compte les clusters, sans le groupe « sans cluster ».
func (inv *Inventory) RealClusters() int {
	n := 0
	for _, c := range inv.Clusters {
		if !c.Solo {
			n++
		}
	}
	return n
}

// MatchCluster indique si la recherche q (en minuscules) désigne le cluster : nom ou #tag.
func MatchCluster(c *Cluster, q string) bool {
	if q == "" || c.Solo {
		return false
	}
	if strings.Contains(strings.ToLower(c.Name), q) {
		return true
	}
	for _, t := range c.Tags {
		if strings.Contains("#"+strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// MatchHost indique si la recherche q (en minuscules) désigne l'hôte :
// alias, adresse, « @user » ou « #tag ».
func MatchHost(h *Host, q string) bool {
	if q == "" {
		return true
	}
	hay := strings.ToLower(h.Alias + " " + h.Addr() + " @" + h.User)
	for _, t := range h.Tags {
		hay += " #" + strings.ToLower(t)
	}
	return strings.Contains(hay, q)
}

// commonTags renvoie les tags présents sur tous les hôtes, dans l'ordre du premier.
func commonTags(hosts []*Host) []string {
	if len(hosts) == 0 {
		return nil
	}
	var out []string
	for _, t := range hosts[0].Tags {
		all := true
		for _, h := range hosts[1:] {
			all = all && contains(h.Tags, t)
		}
		if all && !contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}
