package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/manage"
)

func (m *Model) submit() tea.Cmd {
	f := m.form
	mgr := m.deps.Manager
	cluster := f.get("cluster")
	if cluster == inventory.SoloName {
		cluster = ""
	}
	spec := manage.HostSpec{
		Alias: f.get("alias"), HostName: f.get("host"), User: f.get("user"), Port: f.get("port"),
		IdentityFile: f.get("key"), Cluster: cluster, Tags: manage.SplitTags(f.get("tags")),
	}
	var err error
	var sel, msg string
	switch f.kind {
	case formAddHost:
		err = mgr.AddHost(spec)
		sel, msg = row{kind: rowHost, h: &inventory.Host{Alias: spec.Alias}}.key(), "✓ "+spec.Alias+" ajouté"
		if cluster != "" {
			msg += " à " + cluster
		}
	case formEditHost:
		err = mgr.EditHost(f.target, spec)
		sel, msg = row{kind: rowHost, h: &inventory.Host{Alias: spec.Alias}}.key(), "✓ "+spec.Alias+" modifié"
	case formAddCluster:
		name := f.get("name")
		var ips []string
		if ips, err = manage.ParseRange(f.get("range")); err == nil {
			var aliases []string
			aliases, err = mgr.AddCluster(name, manage.SplitTags(f.get("tags")), ips, f.get("user"), f.get("port"), f.get("key"))
			msg = "✓ cluster " + name + " créé · " + plural(len(aliases), "hôte", "hôtes") + " · p pour les pinger"
		}
		sel = row{kind: rowCluster, c: &inventory.Cluster{Name: name}}.key()
	case formEditCluster:
		name := f.get("name")
		err = mgr.EditCluster(f.target, name, manage.SplitTags(f.get("tags")))
		sel, msg = row{kind: rowCluster, c: &inventory.Cluster{Name: name}}.key(), "✓ cluster "+name+" modifié"
	}
	if err != nil {
		f.err = errMessage(err)
		return nil
	}
	m.form = nil
	m.reloadInventory(sel)
	return m.flash(msg + " · " + m.tilde(mgr.MainFile()) + " (sauvegarde faite)")
}

func (m *Model) confirmDelete(keep bool) tea.Cmd {
	f := m.form
	mgr := m.deps.Manager
	var err error
	var msg string
	switch {
	case f.delHost:
		err, msg = mgr.DeleteHost(f.target), "✓ "+f.target+" supprimé"
	case keep:
		err, msg = mgr.DeleteCluster(f.target, true), "✓ cluster "+f.target+" supprimé · ses hôtes vont dans « sans cluster »"
	default:
		err, msg = mgr.DeleteCluster(f.target, false), "✓ cluster "+f.target+" et ses "+plural(f.delCount, "hôte", "hôtes")+" supprimés"
	}
	m.form = nil
	if err != nil {
		m.reloadInventory(m.selKey)
		return m.flash("Suppression impossible : " + errMessage(err))
	}
	prev := m.sel
	m.reloadInventory("")
	m.setSel(prev)
	return m.flash(msg + " · sauvegarde faite")
}

// reloadInventory reprend l'inventaire du Manager et sélectionne key si elle existe.
func (m *Model) reloadInventory(key string) {
	m.inv = m.deps.Manager.Inventory()
	m.query, m.scope = "", scopeAll
	if key != "" {
		m.selKey = key
		if strings.HasPrefix(key, "h:") {
			for _, h := range m.inv.Hosts() {
				if "h:"+strings.ToLower(h.Alias) == key && m.st.IsCollapsed(h.Cluster.Name) {
					m.st.SetCollapsed(h.Cluster.Name, false) // on montre l'hôte ajouté
				}
			}
		}
	}
	m.refresh()
}
