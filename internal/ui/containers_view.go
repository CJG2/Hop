package ui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/state"
)

// ctrSection rend l'en-tête « Conteneurs Docker (n) », la boîte des conteneurs et la
// fiche du conteneur sélectionné, sur room lignes au plus.
func (m *Model) ctrSection(host *inventory.Host, w, room int) []string {
	k := strings.ToLower(host.Alias)
	snap := m.snapshot(host)
	focus := m.pane == paneCtr

	n := "?"
	if snap != nil && snap.Unavailable == "" {
		n = strconv.Itoa(len(snap.Containers))
	}
	key := chip("→ entrer")
	if focus {
		key = lipgloss.NewStyle().Foreground(colOnSel).Background(colAccent).Render(" ← sortir ")
	}
	sub, subCol := "non listé · r", colDim
	switch {
	case m.fetching[k]:
		sub, subCol = "◌ docker ps…", colYellow
	case m.fetchErr[k] != "":
		sub, subCol = "docker ps impossible", colRed
	case snap != nil && snap.Unavailable != "":
		sub = "indisponible"
	case snap != nil:
		sub = "docker ps · " + state.Ago(snap.At, m.deps.Now()) + " · r"
	}
	// Si la place manque : d'abord la forme courte de l'état, puis sans la pastille
	// « → entrer » (l'action reste rappelée en bas du panneau).
	title := stDim.Render("▾ ") + stText.Bold(true).Render("Conteneurs Docker ("+n+")")
	fits := func(t, s string) bool { return lipgloss.Width(t)+2+lipgloss.Width(s) <= w }
	if !fits(title+" "+key, sub) {
		sub = strings.TrimPrefix(sub, "docker ps · ")
	}
	if fits(title+" "+key, sub) {
		title += " " + key
	}
	head := spread(title, fg(subCol).Render(sub), w)

	border := colBorder
	if focus {
		border = colAccent
	}
	sel, passive := -1, -1
	if focus {
		sel = m.ctrIdx
	} else if r, ok := m.cur(); ok && r.kind == rowCtr {
		for i, c := range m.containers(host) {
			if c.ID == r.k.ID {
				passive = i
			}
		}
	}
	var card []string
	if all, hi := m.containers(host), max(sel, passive); hi >= 0 && hi < len(all) {
		card = ctrCard(all[hi], w)
	}
	boxH := room - 1 - 2 - len(card)
	if boxH < 3 && len(card) > 0 { // pas la place pour la fiche
		card, boxH = nil, room-3
	}
	if boxH < 1 {
		return []string{head}
	}

	var body []string
	if snap == nil || len(snap.Containers) == 0 {
		// La raison, sans le nom de l'hôte (déjà affiché), repliée sur plusieurs lignes.
		why := strings.TrimPrefix(m.noCtrReason(host), host.Alias+" : ")
		why = strings.ToUpper(why[:1]) + why[1:]
		body = strings.Split(stDim.Width(w-4).Render(why), "\n")
	} else {
		body = ctrBody(snap.Groups(), w-4, sel, passive, boxH)
	}
	return append(append([]string{head}, box(body, w-4, boxH, border, colBoxBg)...), card...)
}

// ctrBody rend les groupes (service ECS) et leurs conteneurs, en faisant défiler pour
// garder la sélection visible.
func ctrBody(groups []docker.Group, w, sel, passive, h int) []string {
	nameW := 0
	for _, c := range docker.Flatten(groups) {
		nameW = max(nameW, lipgloss.Width(ctrName(c)))
	}
	var body []string
	target, idx := 0, 0
	for _, g := range groups {
		label := stSky.Bold(true).Render(g.Service)
		if g.Standalone {
			label = stSky.Bold(true).Render("hors ECS")
		}
		if g.Env != "" {
			label += " " + stTag.Render("#"+g.Env)
		}
		var meta string
		switch {
		case g.System:
			meta = "agent ECS"
		case g.Rev == "":
			meta = g.Tag
		default:
			meta = strings.TrimPrefix(g.Tag+" · rév. "+g.Rev, " · ")
		}
		body = append(body, spread(label, stDim.Render(meta), w))
		for _, c := range g.Items {
			if idx == sel || idx == passive {
				target = len(body)
			}
			body = append(body, ctrLine(c, w, nameW, idx == sel, idx == passive))
			idx++
		}
	}
	start := 0
	if target >= h {
		start = target - h + 1
	}
	return body[start:min(len(body), start+h)]
}

func ctrName(k docker.Container) string {
	if k.Standalone {
		return k.Names
	}
	return k.Part
}

// ctrLine : pastille, nom, premier port (+n), ancienneté — comme le prototype.
func ctrLine(k docker.Container, w, maxName int, active, passive bool) string {
	p := palette(active || passive, passive && !active)
	dot := colGreen
	switch {
	case !k.Running(), k.Health() == "unhealthy":
		dot = colRed
	case k.Health() == "starting":
		dot = colYellow
	}
	ports := strings.Split(k.PortsShort(), ", ")
	port := "—"
	if ports[0] != "" {
		port = ports[0]
		if len(ports) > 1 {
			port += " +" + strconv.Itoa(len(ports)-1)
		}
	}
	upW, portW := 8, 16
	nameW := min(maxName+2, max(8, w-4-upW-portW))
	line := fg(p.status(dot)).Render("  ▣ ") +
		padTo(fg(p.text).Render(fit(ctrName(k), nameW-1)), nameW) +
		padTo(fg(p.dim).Render(fit(port, portW-1)), portW)
	return p.line(spread(line, fg(p.dim).Render(k.Uptime()), w), w)
}

// ctrCard : la fiche du conteneur sélectionné (Image, ID, Ports, Cmd).
func ctrCard(k docker.Container, w int) []string {
	status := fg(colGreen).Render(k.Status)
	if !k.Running() || k.Health() == "unhealthy" {
		status = fg(colRed).Render(k.Status)
	}
	ports := strings.ReplaceAll(k.PortsShort(), ", ", " · ")
	if ports == "" {
		ports = "aucun port publié"
	}
	cmd := strings.Trim(k.Command, `"`)
	if cmd == "" {
		cmd = "—"
	}
	lbl := func(s string) string { return stDim.Render(fmt.Sprintf("%-7s", s)) }
	image := k.Image
	if lipgloss.Width(image) > w-4-7 { // registre trop long : nom court de l'image
		image = image[strings.LastIndex(image, "/")+1:]
	}
	lines := []string{
		lbl("Image") + stBright.Render(image),
		lbl("ID") + stText.Render(k.ShortID()+" · ") + status,
		lbl("Ports") + stText.Render(ports),
		lbl("Cmd") + fg(colMint).Render(cmd),
	}
	return box(lines, w-4, len(lines), colBorder, nil)
}
