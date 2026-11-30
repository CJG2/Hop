package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" && m.form == nil {
		return m.quit()
	}
	if m.form != nil {
		return m.formKey(k)
	}
	if m.help {
		switch s {
		case "esc", "?", "q", "enter":
			m.help, m.helpOff = false, 0
		case "down", "j":
			m.helpOff++
		case "up", "k":
			m.helpOff--
		case "pgdown", "space":
			m.helpOff += 10
		case "pgup":
			m.helpOff -= 10
		}
		return nil
	}
	if m.searching {
		return m.searchKey(k)
	}
	if m.pane == paneCtr {
		if cmd, ok := m.ctrKey(s); ok {
			return cmd
		}
	}
	switch s {
	case "q":
		return m.quit()
	case "down", "j":
		m.setSel(m.sel + 1)
	case "up", "k":
		m.setSel(m.sel - 1)
	case "pgdown", "ctrl+f":
		m.setSel(m.sel + m.listHeight())
	case "pgup", "ctrl+b":
		m.setSel(m.sel - m.listHeight())
	case "home", "g":
		m.setSel(0)
	case "end", "G":
		m.setSel(len(m.rows) - 1)
	case "left", "h":
		m.left()
	case "right":
		return m.right()
	case "l":
		if r, ok := m.cur(); ok && r.kind == rowCtr {
			return m.exec(r.h, r.k, true)
		}
		return m.right()
	case "r":
		return m.refreshSel()
	case "a":
		return m.openAddHost()
	case "c":
		return m.openNewCluster()
	case "e":
		return m.openEdit()
	case "d", "delete":
		return m.openDelete()
	case "enter":
		return m.enter()
	case "/":
		m.searching = true
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "&", "é", "\"", "'", "(", "§", "è", "!", "ç", "@", "#", "$", "%", "^", "*":
		return m.selectTab(k)
	case "?":
		m.help = true
	case "y":
		return m.copy()
	case "p":
		return m.pingSel()
	case "P":
		return m.pingAll()
	case "tab":
		m.cycleScope(1)
	case "shift+tab":
		m.cycleScope(-1)
	case "esc":
		if m.query != "" {
			m.setQuery("")
		} else if m.scope != scopeAll {
			m.scope = scopeAll
			m.refresh()
		} else if m.deps.Sessions != nil && m.deps.Sessions.Count() > 0 {
			if err := m.deps.Sessions.Last(); err != nil {
				return m.flash("Retour à la session impossible : " + err.Error())
			}
		}
	}
	return nil
}

func (m *Model) searchKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		if m.query != "" {
			m.setQuery("")
		} else {
			m.searching = false
		}
	case "enter":
		m.searching = false
		return m.enter()
	case "down", "ctrl+n":
		m.setSel(m.sel + 1)
	case "up", "ctrl+p":
		m.setSel(m.sel - 1)
	case "backspace":
		if r := []rune(m.query); len(r) > 0 {
			m.typed(string(r[:len(r)-1]))
		}
	case "ctrl+u":
		m.typed("")
	case "ctrl+w":
		q := strings.TrimRight(m.query, " ")
		if i := strings.LastIndex(q, " "); i >= 0 {
			m.typed(q[:i+1])
		} else {
			m.typed("")
		}
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			m.typed(m.query + k.Text)
		}
	}
	return nil
}

// typed applique une frappe dans la recherche : la sélection saute au premier résultat.
func (m *Model) typed(q string) {
	m.query = q
	m.selKey = ""
	m.refresh()
}

// setQuery change la recherche en gardant la ligne sélectionnée si elle reste visible.
func (m *Model) setQuery(q string) {
	m.query = q
	m.refresh()
}

// Touches de la rangée des chiffres, pour l'onglet n (index + 1) :
//   - AZERTY : le chiffre avec Maj, la touche seule sans Maj (& é " ' ( § è ! ç) ;
//   - QWERTY : les symboles de Maj+chiffre qui ne prêtent pas à confusion avec l'AZERTY.
var (
	azertyRow = []string{"&", "é", "\"", "'", "(", "§", "è", "!", "ç"}
	qwertyRow = []string{"", "@", "#", "$", "%", "^", "", "*", ""}
)

// selectTab ouvre l'onglet n depuis la liste. Depuis une session : Ctrl+G (retour à la
// liste) puis la touche n — dans une session, ces touches restent au shell distant.
func (m *Model) selectTab(k tea.KeyPressMsg) tea.Cmd {
	if m.deps.Sessions == nil {
		return nil
	}
	key := k.Text
	if key == "" {
		key = k.String()
	}
	n := 0
	if len(key) == 1 && key >= "1" && key <= "9" {
		n = int(key[0] - '0')
	}
	for i := range azertyRow {
		if key == azertyRow[i] || key == qwertyRow[i] {
			n = i + 1
		}
	}
	if n <= 0 {
		return nil
	}
	if err := m.deps.Sessions.Select(n); err != nil {
		return m.flash(errMessage(err))
	}
	return nil
}
