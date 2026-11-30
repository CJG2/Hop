package ui

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/inventory"
)

func (m *Model) connect(h *inventory.Host) tea.Cmd {
	alias := h.Alias
	if m.query != "" {
		m.selKey = row{kind: rowHost, h: h}.key()
		m.setQuery("")
	}
	if m.deps.Sessions != nil {
		return m.openSession("host:"+strings.ToLower(alias), "host", alias, m.deps.SSH(alias).Args, alias)
	}
	return tea.ExecProcess(m.deps.SSH(alias), func(err error) tea.Msg {
		return sshDoneMsg{alias: alias, err: err}
	})
}

// openSession ouvre (ou rouvre) un onglet ; alias non vide : on note la connexion.
func (m *Model) openSession(key, kind, name string, argv []string, alias string) tea.Cmd {
	s := m.deps.Sessions
	return func() tea.Msg { return sessionMsg{alias: alias, err: s.Open(key, kind, name, argv)} }
}

func (m *Model) sessionOpened(msg sessionMsg) tea.Cmd {
	if msg.err != nil {
		return m.flash("Ouverture de la session impossible : " + msg.err.Error())
	}
	if msg.alias != "" {
		m.st.MarkSeen(msg.alias, m.deps.Now())
		if err := m.st.Save(); err != nil {
			m.deps.OnError(err)
		}
	}
	return nil
}

// quit ferme Hop ; avec des sessions ouvertes, on demande confirmation (elles seront fermées).
func (m *Model) quit() tea.Cmd {
	if m.deps.Sessions != nil {
		if n := m.deps.Sessions.Count(); n > 0 {
			m.form = &form{kind: formQuit, title: "Quitter hop", delCount: n}
			return nil
		}
	}
	return tea.Quit
}

// sshDone traite le retour de ssh. Le code 255 est l'erreur de ssh lui-même ; les
// autres codes sont ceux de la dernière commande du shell distant.
func (m *Model) sshDone(msg sshDoneMsg) tea.Cmd {
	var exitErr *exec.ExitError
	if msg.err != nil && !(errors.As(msg.err, &exitErr) && exitErr.ExitCode() != 255) {
		return m.flash("ssh " + msg.alias + " a échoué : " + errText(msg.err))
	}
	m.st.MarkSeen(msg.alias, m.deps.Now())
	// La session a abouti : l'hôte est joignable, même sans ping.
	if s := m.statusRef(msg.alias); s.state != pingUp {
		s.state, s.reason = pingUp, ""
		m.refresh()
	}
	if err := m.st.Save(); err != nil {
		m.deps.OnError(err)
	}
	return m.flash("Connexion à " + msg.alias + " fermée")
}

func errText(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "code " + strconv.Itoa(exitErr.ExitCode())
	}
	return err.Error()
}
