package ui

import (
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/manage"
)

// Manager modifie ~/.ssh/config (implémenté par manage.Manager).
type Manager interface {
	Inventory() *inventory.Inventory
	MainFile() string
	AddHost(manage.HostSpec) error
	EditHost(alias string, s manage.HostSpec) error
	DeleteHost(alias string) error
	AddCluster(name string, tags, ips []string, user, port, key string) ([]string, error)
	EditCluster(name, newName string, tags []string) error
	DeleteCluster(name string, keepHosts bool) error
}

type formKind int

const (
	formAddHost formKind = iota
	formEditHost
	formAddCluster
	formEditCluster
	formDelete
	formQuit // confirmation : quitter ferme aussi les sessions ouvertes
)

type formField struct {
	key, label string
	value      string
	hint       string   // aide sous le champ
	choices    []string // non vide : sélecteur (←/→)
}

type form struct {
	kind   formKind
	title  string
	fields []formField
	focus  int
	err    string
	info   string // message d'information (champs remplis par le collage…)

	target    string // alias ou cluster modifié / supprimé
	delHost   bool   // formDelete : hôte (sinon cluster)
	delCount  int    // formDelete d'un cluster : nombre d'hôtes
	soloLabel string // libellé du choix « sans cluster »
}

func (f *form) get(key string) string {
	for _, x := range f.fields {
		if x.key == key {
			return strings.TrimSpace(x.value)
		}
	}
	return ""
}

func (f *form) set(key, v string) {
	for i := range f.fields {
		if f.fields[i].key == key {
			f.fields[i].value = v
		}
	}
}

// ---------- ouverture ----------

var errContainers = "Les conteneurs sont gérés par ECS : hop les liste et s’y connecte, sans les modifier"

func (m *Model) clusterChoices() []string {
	var out []string
	for _, c := range m.inv.Clusters {
		if !c.Solo {
			out = append(out, c.Name)
		}
	}
	return append(out, inventory.SoloName)
}

// selCluster renvoie le cluster de la sélection (celui de l'hôte, ou le cluster lui-même).
func (m *Model) selCluster() *inventory.Cluster {
	if r, ok := m.cur(); ok {
		return r.c
	}
	return nil
}

var trailingNum = regexp.MustCompile(`^(.*?)(\d+)$`)

// openAddHost prépare le formulaire « a » : dans un cluster, le nom et l'IP suivants
// sont proposés, ainsi que l'utilisateur, le port et la clé du dernier nœud.
func (m *Model) openAddHost() tea.Cmd {
	if m.deps.Manager == nil {
		return nil
	}
	name, ip, user, port, key := "", "", m.deps.DefaultUser, "22", ""
	cluster := inventory.SoloName
	if c := m.selCluster(); c != nil && !c.Solo && len(c.Hosts) > 0 {
		cluster = c.Name
		last := c.Hosts[len(c.Hosts)-1]
		ip, user, port, key = manage.NextIP(last.Addr()), last.User, last.PortOrDefault(), last.IdentityFile
		name = "ssh-" + c.Name + strconv.Itoa(len(c.Hosts)+1)
		if mm := trailingNum.FindStringSubmatch(last.Alias); mm != nil {
			best := 0
			for _, h := range c.Hosts {
				if hm := trailingNum.FindStringSubmatch(h.Alias); hm != nil && hm[1] == mm[1] {
					n, _ := strconv.Atoi(hm[2])
					best = max(best, n)
				}
			}
			name = mm[1] + strconv.Itoa(best+1)
		}
	}
	m.form = &form{kind: formAddHost, title: "Ajouter un hôte", soloLabel: inventory.SoloName, fields: []formField{
		{key: "paste", label: "coller", hint: "colle une commande « ssh -i … -p … user@ip » pour remplir les champs"},
		{key: "alias", label: "nom", value: name},
		{key: "host", label: "adresse", value: ip},
		{key: "user", label: "utilisateur", value: user},
		{key: "port", label: "port", value: port},
		{key: "key", label: "clé", value: key, hint: "vide = clés par défaut de ssh"},
		{key: "tags", label: "tags", hint: "séparés par des virgules : prod, web"},
		{key: "cluster", label: "cluster", value: cluster, choices: m.clusterChoices()},
	}}
	if name != "" {
		m.form.focus = 1
	}
	return nil
}

func (m *Model) openNewCluster() tea.Cmd {
	if m.deps.Manager == nil {
		return nil
	}
	m.form = &form{kind: formAddCluster, title: "Créer un cluster", fields: []formField{
		{key: "name", label: "nom", hint: "les hôtes s’appelleront ssh-<nom>1, ssh-<nom>2…"},
		{key: "tags", label: "tags", hint: "séparés par des virgules"},
		{key: "range", label: "IP", hint: "10.200.2.10-13 ou 10.0.0.5, 10.0.0.9"},
		{key: "user", label: "utilisateur", value: "ec2-user"},
		{key: "port", label: "port", value: "22"},
		{key: "key", label: "clé", hint: "vide = clés par défaut de ssh"},
	}}
	return nil
}

func (m *Model) openEdit() tea.Cmd {
	r, ok := m.cur()
	switch {
	case !ok:
		return nil
	case m.pane == paneCtr || r.kind == rowCtr:
		return m.flash(errContainers)
	case m.deps.Manager == nil:
		return nil
	case r.kind == rowHost:
		h := r.h
		cluster := h.Cluster.Name
		if h.Cluster.Solo {
			cluster = inventory.SoloName
		}
		m.form = &form{kind: formEditHost, title: "Modifier " + h.Alias, target: h.Alias, fields: []formField{
			{key: "alias", label: "nom", value: h.Alias, hint: "renommer change l’alias ssh"},
			{key: "host", label: "adresse", value: h.HostName},
			{key: "user", label: "utilisateur", value: h.User},
			{key: "port", label: "port", value: h.PortOrDefault()},
			{key: "key", label: "clé", value: h.IdentityFile, hint: "vide = clés par défaut de ssh"},
			{key: "tags", label: "tags", value: strings.Join(h.Tags, ", ")},
			{key: "cluster", label: "cluster", value: cluster, choices: m.clusterChoices(), hint: "←/→ pour déplacer l’hôte"},
		}}
	case r.c.Solo:
		return m.flash("« sans cluster » est un groupe automatique : sélectionne un hôte pour l’éditer")
	default:
		m.form = &form{kind: formEditCluster, title: "Modifier le cluster " + r.c.Name, target: r.c.Name, fields: []formField{
			{key: "name", label: "nom", value: r.c.Name, hint: "renommer ajoute « # hop: cluster=… » ; les alias ssh ne changent pas"},
			{key: "tags", label: "tags", value: strings.Join(r.c.Tags, ", "), hint: "tags communs à tous les nœuds"},
		}}
	}
	return nil
}

func (m *Model) openDelete() tea.Cmd {
	r, ok := m.cur()
	switch {
	case !ok:
		return nil
	case m.pane == paneCtr || r.kind == rowCtr:
		return m.flash("Les conteneurs sont gérés par ECS : hop ne les supprime pas")
	case m.deps.Manager == nil:
		return nil
	case r.kind == rowHost:
		m.form = &form{kind: formDelete, title: "Supprimer " + r.h.Alias, target: r.h.Alias, delHost: true}
	case r.c.Solo:
		return m.flash("« sans cluster » ne peut pas être supprimé : supprime ses hôtes un par un")
	default:
		m.form = &form{kind: formDelete, title: "Supprimer le cluster " + r.c.Name, target: r.c.Name, delCount: len(r.c.Hosts)}
	}
	return nil
}
