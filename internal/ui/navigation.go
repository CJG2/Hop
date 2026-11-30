package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/CJG2/Hop/internal/inventory"
)

func (m *Model) collapsed(c *inventory.Cluster) bool { return m.st.IsCollapsed(c.Name) }

// forcedOpen : pendant une recherche ou un filtre, tous les clusters sont dépliés.
func (m *Model) forcedOpen() bool { return m.query != "" || m.scope != scopeAll }

// refresh recalcule les lignes et replace la sélection.
func (m *Model) refresh() {
	var keep func(*inventory.Host) bool
	if m.scope != scopeAll {
		keep = m.inScope
	}
	m.rows = buildRows(m.inv, m.query, m.collapsed, keep, m.containers)
	m.setSel(pickIndex(m.rows, m.selKey, m.sel, strings.TrimSpace(m.query) != ""))
}

func (m *Model) setSel(i int) {
	if len(m.rows) == 0 {
		m.sel, m.selKey = -1, ""
		return
	}
	m.sel = min(max(i, 0), len(m.rows)-1)
	if key := m.rows[m.sel].key(); key != m.selKey {
		m.selKey = key
		m.pane, m.ctrIdx = paneList, 0
	}
	m.keepVisible()
}

func (m *Model) cur() (row, bool) {
	if m.sel < 0 || m.sel >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.sel], true
}

func (m *Model) selectKey(key string) {
	for i, r := range m.rows {
		if r.key() == key {
			m.setSel(i)
			return
		}
	}
}

func (m *Model) keepVisible() {
	lh := m.listHeight()
	if m.sel < m.offset {
		m.offset = m.sel
	}
	if m.sel >= m.offset+lh {
		m.offset = m.sel - lh + 1
	}
	m.offset = max(0, min(m.offset, len(m.rows)-lh))
}

func (m *Model) setCollapsed(c *inventory.Cluster, v bool) {
	if v == m.collapsed(c) {
		return
	}
	m.st.SetCollapsed(c.Name, v)
	if err := m.st.Save(); err != nil {
		m.deps.OnError(err)
	}
	m.refresh()
}

func (m *Model) left() {
	r, ok := m.cur()
	if !ok {
		return
	}
	if r.kind == rowCtr {
		m.selectKey(row{kind: rowHost, h: r.h}.key())
	} else if r.kind == rowHost {
		m.selectKey(row{kind: rowCluster, c: r.c}.key())
	} else if !m.forcedOpen() && !m.collapsed(r.c) {
		m.setCollapsed(r.c, true)
	}
}

func (m *Model) right() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	if r.kind == rowCluster {
		if !m.forcedOpen() && m.collapsed(r.c) {
			m.setCollapsed(r.c, false)
		} else {
			m.setSel(m.sel + 1)
		}
		return nil
	}
	return m.enterCtrs()
}

func (m *Model) enter() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	if r.kind == rowCluster {
		if !m.forcedOpen() {
			m.setCollapsed(r.c, !m.collapsed(r.c))
		}
		return nil
	}
	if r.kind == rowCtr {
		return m.exec(r.h, r.k, false)
	}
	return m.connect(r.h)
}
