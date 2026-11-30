package ui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fit tronque un texte brut à w colonnes.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func plural(n int, one, many string) string {
	if n > 1 {
		return strconv.Itoa(n) + " " + many
	}
	return strconv.Itoa(n) + " " + one
}

func (m *Model) tilde(p string) string {
	if m.deps.Home != "" && strings.HasPrefix(p, m.deps.Home+"/") {
		return "~" + p[len(m.deps.Home):]
	}
	return p
}

// errMessage met une majuscule au message d'erreur.
func errMessage(err error) string {
	r := []rune(err.Error())
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
