package ui

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/CJG2/Hop/internal/manage"
)

// overlay renvoie la fenêtre à superposer (formulaire, confirmation, aide) et sa position.
func (m *Model) overlay() (string, int, int) {
	var lines []string
	w := min(86, m.w-6)
	if m.help {
		w = min(112, m.w-6)
	}
	inner := w - 4
	switch {
	case m.form != nil:
		lines = m.formLines(inner)
	case m.help:
		lines = m.helpLines(inner)
	default:
		return "", 0, 0
	}
	maxH := m.h - 3
	if len(lines)+2 > maxH {
		lines = lines[:maxH-2]
	}
	border := colAccent
	if m.form != nil && (m.form.kind == formDelete || m.form.kind == formQuit) {
		border = colRed
	}
	b := box(lines, inner, len(lines), border, colModalBg)
	y := min(2, m.h-len(b))
	return strings.Join(b, "\n"), (m.w - w) / 2, max(0, y)
}

func button(label string, bg, fgc color.Color, bold bool) string {
	return lipgloss.NewStyle().Background(bg).Foreground(fgc).Bold(bold).Render(" " + label + " ")
}

func ghost(label string) string { return button(label, colBorder, colText, false) }

func titleLine(title string, w int) string {
	return spread(stBright.Bold(true).Render(title), stDim.Render("Esc fermer"), w)
}

// ---------- formulaires ----------

func (m *Model) formLines(w int) []string {
	f := m.form
	switch f.kind {
	case formDelete:
		var text []string
		buttons := ghost("n Annuler")
		if f.delHost {
			text = []string{
				stText.Render("Supprimer l’hôte ") + stBright.Bold(true).Render(f.target) + stText.Render(" ?"),
				stDim.Render("Son bloc Host sera retiré de " + m.tilde(m.deps.Manager.MainFile()) + " (sauvegarde faite avant)."),
			}
		} else {
			text = []string{
				stText.Render("Supprimer le cluster ") + stBright.Bold(true).Render(f.target) + stText.Render(" ("+plural(f.delCount, "hôte", "hôtes")+") ?"),
				stDim.Render("y supprime aussi ses hôtes · k garde les hôtes dans « sans cluster »"),
			}
			buttons += " " + ghost("k Garder les hôtes")
		}
		buttons += " " + button("y Supprimer", colRed, colOnDanger, true)
		return append(append([]string{titleLine("Supprimer ?", w), ""}, text...), "", spread("", buttons, w))
	case formQuit:
		return []string{
			titleLine("Quitter hop ?", w), "",
			stText.Render(plural(f.delCount, "session SSH est ouverte", "sessions SSH sont ouvertes") + "."),
			stDim.Render("Quitter les ferme toutes (sans toucher aux serveurs ni aux conteneurs)."),
			stDim.Render("Pour les garder, ferme simplement la fenêtre du terminal : hop les retrouvera."),
			"",
			spread("", ghost("n Rester")+" "+button("y Quitter et fermer les sessions", colRed, colOnDanger, true), w),
		}
	}

	lines := []string{titleLine(f.title, w), ""}
	labelW := 16
	inputW := w - labelW
	for i, fl := range f.fields {
		focused := i == f.focus
		name := []rune(fl.label)
		name[0] = []rune(strings.ToUpper(string(name[0])))[0]
		label := stDim.Render(padTo(string(name), labelW))
		if focused {
			label = stAccent.Render(padTo(string(name), labelW))
		}
		var val string
		switch {
		case len(fl.choices) > 0:
			arrows := stDim
			if focused {
				arrows = stAccent
			}
			val = arrows.Render("‹ ") + stBright.Render(fl.value) + arrows.Render(" ›")
		case focused:
			val = stBright.Render(fit(fl.value, inputW-4)) + lipgloss.NewStyle().Background(colKeyChip).Render(" ")
		case fl.value == "":
			val = stDim.Render(fit(fl.placeholder(), inputW-3))
		default:
			val = stText.Render(fit(fl.value, inputW-3))
		}
		lines = append(lines, label+fillBG(" "+val, inputW, colBoxBg))
		if focused && fl.hint != "" {
			lines = append(lines, strings.Repeat(" ", labelW)+stDim.Render(fit(fl.hint, inputW)))
		}
	}
	if f.kind == formAddCluster {
		lines = append(lines, "")
		for _, l := range m.rangePreview() {
			lines = append(lines, fillBG(" "+l, w, colBoxBg))
		}
	}
	lines = append(lines, "")
	switch {
	case f.err != "":
		lines = append(lines, fg(colRed).Render(fit("✕ "+f.err, w)))
	case f.info != "":
		lines = append(lines, fg(colGreen).Render(f.info))
	default:
		lines = append(lines, stDim.Render(fit("écrit dans "+m.tilde(m.deps.Manager.MainFile())+", avec sauvegarde", w)))
	}
	buttons := ghost("Annuler") + " " + button("Enregistrer", colAccent, colOnSel, true)
	return append(lines,
		fg(colBorder).Render(strings.Repeat("─", w)),
		spread(stDim.Render("⏎ enregistrer · ↑↓ ou Tab champ · ←→ choix · Esc annuler"), buttons, w),
	)
}

// placeholder : texte gris d'un champ vide (début de l'aide du champ).
func (fl formField) placeholder() string {
	if fl.hint == "" {
		return ""
	}
	return fl.hint
}

// rangePreview montre les hôtes que la plage d'IP va créer (comme le prototype).
func (m *Model) rangePreview() []string {
	f := m.form
	ips, err := manage.ParseRange(f.get("range"))
	switch {
	case err != nil:
		return []string{fg(colRed).Render("Plage illisible. Exemples : 10.200.2.10-13 · 10.0.0.5, 10.0.0.9")}
	case len(ips) == 0:
		return []string{stDim.Render("Indique une plage d’IP : un cluster n’existe que par ses hôtes.")}
	}
	name := f.get("name")
	if name == "" {
		name = "…"
	}
	txt := "→ crée " + plural(len(ips), "hôte", "hôtes") + " : ssh-" + name + "1"
	rng := ips[0]
	if len(ips) > 1 {
		txt += " … ssh-" + name + strconv.Itoa(len(ips))
		rng += " → " + ips[len(ips)-1]
	}
	user := f.get("user")
	if user == "" {
		user = m.deps.DefaultUser
	}
	return []string{fg(colMint).Render(txt), fg(colMint).Render("  " + rng + " · " + user + " · " + m.tilde(m.deps.Manager.MainFile()))}
}

// ---------- aide ----------

type helpEntry struct {
	key, label string
	col        color.Color
}

func (m *Model) helpEntries() []helpEntry {
	h := func(k, l string, c color.Color) helpEntry { return helpEntry{k, l, c} }
	e := []helpEntry{
		h("↑↓ / j k", "naviguer", colSky), h("← / h", "replier, remonter au parent", colSky),
		h("→", "déplier / entrer dans les conteneurs", colSky), h("g / G", "début / fin", colSky),
		h("⏎", "connexion · shell dans un conteneur", colSky), h("/", "chercher : hôte, IP, #tag, conteneur", colSky),
		h("p", "pinger l’hôte ou le cluster", colGreen), h("P", "pinger tous les hôtes", colGreen),
		h("r", "relancer docker ps (hôte ou cluster)", colGreen), h("Tab", "filtre tous / joignables / injoignables", colGreen),
		h("a", "ajouter un hôte (coller « ssh … »)", colYellow), h("c", "créer un cluster (plage d’IP)", colYellow),
		h("e", "éditer, renommer, déplacer", colYellow), h("d", "supprimer (confirmation y/n)", colRed),
		h("l", "logs du conteneur (docker logs -f)", colSky), h("y", "copier la commande ssh / exec", colSky),
		h("?", "cette aide", colSky), h("q", "quitter", colSky),
	}
	if m.deps.Sessions != nil {
		e = append(e,
			h("Ctrl+G", "liste ⇄ dernière session", colPurple), h("Ctrl+← / →", "onglet précédent / suivant", colPurple), h("Ctrl+1…9", "onglet n (si le terminal le permet)", colPurple), h("Ctrl+G puis 1…9", "onglet n, depuis une session", colPurple), h("1…9 (liste)", "onglet n (avec ou sans Maj)", colPurple),
			h("Alt+1…9", "partout : onglet n (Alt+0 : liste)", colPurple),
			h("Ctrl+D / exit", "fermer la session", colPurple), h("Esc", "liste : effacer, puis revenir en session", colPurple),
			h("Maj+PgUp", "historique d’une session (q pour sortir)", colPurple), h("fenêtre fermée", "les sessions continuent : relance hop", colPurple),
		)
	} else {
		e = append(e, h("tmux", "brew install tmux : onglets et Ctrl+G", colPurple))
	}
	return e
}

func (m *Model) helpLines(w int) []string {
	entries := m.helpEntries()
	colW := (w - 3) / 2
	keyW := 14
	cell := func(e helpEntry) string {
		return fg(e.col).Render(padTo(e.key, keyW)) + stText.Render(fit(e.label, colW-keyW))
	}
	var grid []string
	for i := 0; i < len(entries); i += 2 {
		l := padTo(cell(entries[i]), colW)
		if i+1 < len(entries) {
			l += "   " + cell(entries[i+1])
		}
		grid = append(grid, l)
	}
	// Défilement si l'aide ne tient pas : cadre 2, titre 2.
	room := max(3, m.h-3-2-2)
	m.helpOff = min(max(m.helpOff, 0), max(0, len(grid)-room))
	title := "Raccourcis clavier"
	if len(grid) > room {
		title += "  ↑↓ " + strconv.Itoa(m.helpOff+room) + "/" + strconv.Itoa(len(grid))
		grid = grid[m.helpOff : m.helpOff+room]
	}
	return append([]string{titleLine(title, w), ""}, grid...)
}
