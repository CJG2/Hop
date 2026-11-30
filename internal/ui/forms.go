package ui

import (
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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

// ---------- clavier ----------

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

// ---------- enregistrement ----------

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

// errMessage met une majuscule au message d'erreur.
func errMessage(err error) string {
	r := []rune(err.Error())
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ---------- rendu ----------

func (m *Model) formBox() string {
	f := m.form
	w := min(76, m.w-6)
	inner := w - 6
	var b strings.Builder
	b.WriteString(stAccent.Render(f.title) + "\n\n")

	if f.kind == formQuit {
		b.WriteString(stText.Render(plural(f.delCount, "session SSH est ouverte", "sessions SSH sont ouvertes")+".") + "\n")
		b.WriteString(stDim.Render("Quitter hop les ferme toutes (sans toucher aux serveurs ni aux conteneurs).") + "\n")
		b.WriteString(stDim.Render("Pour les garder, ferme simplement la fenêtre du terminal : hop les retrouvera.") + "\n\n")
		b.WriteString(stKey.Render("y") + stDim.Render(" quitter et fermer les sessions   ") + stKey.Render("n") + stDim.Render(" annuler"))
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colYellow).Padding(1, 2).Width(w).Render(b.String())
	}
	if f.kind == formDelete {
		if f.delHost {
			b.WriteString(stText.Render("Le bloc Host « "+f.target+" » sera retiré de ") + stBright.Render(m.tilde(m.deps.Manager.MainFile())) + stText.Render(".") + "\n")
			b.WriteString(stDim.Render("Une sauvegarde est faite avant l’écriture.") + "\n\n")
			b.WriteString(stKey.Render("y") + stDim.Render(" supprimer   ") + stKey.Render("n") + stDim.Render(" annuler"))
		} else {
			b.WriteString(stText.Render("Le cluster « "+f.target+" » compte "+plural(f.delCount, "hôte", "hôtes")+".") + "\n")
			b.WriteString(stDim.Render("Une sauvegarde est faite avant l’écriture.") + "\n\n")
			b.WriteString(stKey.Render("y") + stDim.Render(" supprimer le cluster et ses hôtes") + "\n")
			b.WriteString(stKey.Render("k") + stDim.Render(" supprimer le cluster, garder les hôtes (« sans cluster »)") + "\n")
			b.WriteString(stKey.Render("n") + stDim.Render(" annuler"))
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colRed).Padding(1, 2).Width(w).Render(b.String())
	}

	labelW := 13
	for i, fl := range f.fields {
		focused := i == f.focus
		label := stDim.Render(padRight(fl.label, labelW))
		if focused {
			label = stAccent.Render(padRight(fl.label, labelW))
		}
		var val string
		if len(fl.choices) > 0 {
			arrows := stDim
			if focused {
				arrows = stAccent
			}
			val = arrows.Render("‹ ") + stBright.Render(fl.value) + arrows.Render(" ›")
		} else {
			val = stBright.Render(fit(fl.value, inner-labelW-2))
			if focused {
				val += lipgloss.NewStyle().Background(colKeyChip).Render(" ")
			}
		}
		b.WriteString(label + val + "\n")
		if focused && fl.hint != "" {
			b.WriteString(strings.Repeat(" ", labelW) + stDim.Render(fit(fl.hint, inner-labelW)) + "\n")
		}
		if f.kind == formAddCluster && fl.key == "range" {
			b.WriteString(strings.Repeat(" ", labelW) + m.rangePreview(inner-labelW) + "\n")
		}
	}
	b.WriteString("\n")
	switch {
	case f.err != "":
		b.WriteString(stErr.Render(fit("✗ "+f.err, inner)) + "\n")
	case f.info != "":
		b.WriteString(lipgloss.NewStyle().Foreground(colGreen).Render(f.info) + "\n")
	default:
		b.WriteString(stDim.Render(fit("écrit dans "+m.tilde(m.deps.Manager.MainFile())+", avec sauvegarde", inner)) + "\n")
	}
	b.WriteString(stKey.Render("Tab") + stDim.Render(" champ suivant   ") + stKey.Render("⏎") + stDim.Render(" enregistrer   ") + stKey.Render("Esc") + stDim.Render(" annuler"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Padding(1, 2).Width(w).Render(b.String())
}

// rangePreview montre les hôtes que la plage d'IP va créer.
func (m *Model) rangePreview(w int) string {
	f := m.form
	ips, err := manage.ParseRange(f.get("range"))
	switch {
	case err != nil:
		return stErr.Render(fit(err.Error(), w))
	case len(ips) == 0:
		return ""
	}
	name := f.get("name")
	if name == "" {
		name = "<nom>"
	}
	txt := "→ " + plural(len(ips), "hôte", "hôtes") + " : ssh-" + name + "1"
	if len(ips) > 1 {
		txt += " … ssh-" + name + strconv.Itoa(len(ips))
	}
	return lipgloss.NewStyle().Foreground(colGreen).Render(fit(txt, w))
}

func padRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
