package ui

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/manage"
)

func (m *Model) formKey(k tea.KeyPressMsg) tea.Cmd {
	f := m.form
	s := k.String()
	if f.kind == formQuit {
		switch s {
		case "y", "Y", "enter":
			m.form = nil
			if err := m.deps.Sessions.KillAll(); err != nil {
				m.deps.OnError(err)
			}
			return tea.Quit
		case "n", "N", "esc", "q", "ctrl+c":
			m.form = nil
		}
		return nil
	}
	if f.kind == formDelete {
		switch s {
		case "y", "Y", "enter":
			return m.confirmDelete(false)
		case "k", "K":
			if !f.delHost {
				return m.confirmDelete(true)
			}
		case "n", "N", "esc":
			m.form = nil
		}
		return nil
	}
	fl := &f.fields[f.focus]
	switch s {
	case "esc":
		m.form = nil
	case "enter", "ctrl+s":
		return m.submit()
	case "tab", "down":
		f.focus = (f.focus + 1) % len(f.fields)
	case "shift+tab", "up":
		f.focus = (f.focus - 1 + len(f.fields)) % len(f.fields)
	case "left", "right":
		if len(fl.choices) > 0 {
			i := 0
			for j, c := range fl.choices {
				if c == fl.value {
					i = j
				}
			}
			d := 1
			if s == "left" {
				d = -1
			}
			fl.value = fl.choices[(i+d+len(fl.choices))%len(fl.choices)]
		}
	case "backspace":
		if r := []rune(fl.value); len(r) > 0 && len(fl.choices) == 0 {
			m.typeInForm(string(r[:len(r)-1]))
		}
	case "ctrl+u":
		if len(fl.choices) == 0 {
			m.typeInForm("")
		}
	case "ctrl+w":
		if len(fl.choices) == 0 {
			v := strings.TrimRight(fl.value, " ")
			m.typeInForm(v[:strings.LastIndex(v, " ")+1])
		}
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 && len(fl.choices) == 0 {
			m.typeInForm(fl.value + k.Text)
		}
	}
	return nil
}

// formPaste insère un texte collé dans le champ actif.
func (m *Model) formPaste(text string) {
	fl := m.form.fields[m.form.focus]
	if len(fl.choices) == 0 {
		m.typeInForm(fl.value + strings.TrimSpace(strings.ReplaceAll(text, "\n", " ")))
	}
}

func (m *Model) typeInForm(v string) {
	f := m.form
	f.fields[f.focus].value = v
	f.err = ""
	if f.fields[f.focus].key == "paste" {
		spec, n := manage.ParseSSH(v)
		for key, val := range map[string]string{"host": spec.HostName, "user": spec.User, "port": spec.Port, "key": spec.IdentityFile} {
			if val != "" {
				f.set(key, val)
			}
		}
		if spec.HostName != "" && f.get("alias") == "" {
			f.set("alias", regexp.MustCompile(`[^A-Za-z0-9._-]`).ReplaceAllString(spec.HostName, "-"))
		}
		f.info = ""
		if n > 0 {
			f.info = "✓ " + plural(n, "champ rempli", "champs remplis") + " depuis la commande"
		}
	}
}
