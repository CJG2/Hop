package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/remote"
)

func (m *Model) copy() tea.Cmd {
	r, ok := m.cur()
	switch {
	case !ok || r.kind == rowCluster:
		return m.flash("Sélectionne un hôte ou un conteneur pour copier sa commande")
	case r.kind == rowCtr:
		return m.copyText(remote.ExecLine(r.h.Alias, m.sudo(r.h), r.k.ID))
	}
	return m.copyText("ssh " + r.h.Alias)
}

func (m *Model) copyText(text string) tea.Cmd {
	if m.deps.Copy == nil || m.deps.Copy(text) != nil {
		// Pas d'outil de presse-papiers local : on passe par le terminal (OSC 52).
		return tea.Batch(tea.SetClipboard(text), m.flash("Copié : "+text))
	}
	return m.flash("Copié : " + text)
}

func (m *Model) flash(text string) tea.Cmd {
	m.toastID++
	m.toast = text
	id := m.toastID
	return tea.Tick(m.deps.ToastTTL, func(time.Time) tea.Msg { return toastDoneMsg{id: id} })
}
