// Package manage applique les ajouts, modifications et suppressions d'hôtes et de
// clusters sur ~/.ssh/config.
//
// Chaque opération est « tout ou rien » : elle modifie la configuration en mémoire,
// l'enregistre (sauvegarde horodatée, écriture atomique, refus si le fichier a changé
// ailleurs) et, en cas d'échec à n'importe quelle étape, recharge le fichier depuis le
// disque pour ne garder aucune modification partielle.
//
// L'appartenance à un cluster passe d'abord par la déduction (suffixe numérique) ;
// un commentaire « # hop: cluster=… » n'est écrit que si elle ne suffit pas.
package manage

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
)

// HostSpec décrit un hôte tel que saisi dans un formulaire.
type HostSpec struct {
	Alias        string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	Cluster      string // "" = sans cluster
	Tags         []string
}

type Manager struct {
	path      string
	opts      sshconfig.Options
	backupDir string
	defUser   string

	cfg *sshconfig.Config
	inv *inventory.Inventory
}

// Open charge la configuration. backupDir reçoit une copie de chaque fichier avant réécriture.
func Open(path string, opts sshconfig.Options, backupDir, defaultUser string) (*Manager, error) {
	m := &Manager{path: path, opts: opts, backupDir: backupDir, defUser: defaultUser}
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return m, nil
}

// Reload relit la configuration depuis le disque.
func (m *Manager) Reload() error {
	cfg, err := sshconfig.Load(m.path, m.opts)
	if err != nil {
		return err
	}
	m.cfg = cfg
	m.inv = inventory.Build(cfg.Hosts(), m.defUser)
	return nil
}

func (m *Manager) Config() *sshconfig.Config              { return m.cfg }
func (m *Manager) Inventory() *inventory.Inventory        { return m.inv }
func (m *Manager) MainFile() string                       { return m.cfg.Files[0].Path }
func (m *Manager) BackupDir() string                      { return m.backupDir }
func (m *Manager) cluster(name string) *inventory.Cluster { return findCluster(m.inv, name) }

// apply exécute fn puis enregistre ; tout échec annule (rechargement depuis le disque).
func (m *Manager) apply(fn func() error) error {
	if err := fn(); err != nil {
		_ = m.Reload()
		return err
	}
	if _, err := m.cfg.Save(sshconfig.SaveOptions{BackupDir: m.backupDir}); err != nil {
		if rerr := m.Reload(); rerr != nil {
			return fmt.Errorf("%w (et relecture impossible : %v)", err, rerr)
		}
		return err
	}
	m.inv = inventory.Build(m.cfg.Hosts(), m.defUser)
	return nil
}

// ---------- hôtes ----------

// AddHost ajoute un hôte dans le fichier principal, juste après le dernier nœud de son
// cluster s'il y est, sinon à la fin.
func (m *Manager) AddHost(s HostSpec) error {
	if err := validate(s); err != nil {
		return err
	}
	if s.Cluster != "" && m.cluster(s.Cluster) == nil {
		return fmt.Errorf("cluster « %s » introuvable", s.Cluster)
	}
	baseline := assignments(m.inv)
	return m.apply(func() error {
		after := ""
		if c := m.cluster(s.Cluster); c != nil && len(c.Hosts) > 0 {
			if last := c.Hosts[len(c.Hosts)-1]; last.File == m.MainFile() {
				after = last.Alias
			}
		}
		if err := m.cfg.AddHost(entry(s), after, m.cfg.Files[0]); err != nil {
			return err
		}
		return m.settle(map[string]string{s.Alias: s.Cluster}, baseline)
	})
}

// EditHost modifie un hôte : renommage, champs, tags, cluster. Seuls les champs qui
// changent sont réécrits ; un champ absent de la config et inchangé n'est pas ajouté.
func (m *Manager) EditHost(alias string, s HostSpec) error {
	if err := validate(s); err != nil {
		return err
	}
	old, ok := m.cfg.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, sshconfig.ErrNotFound)
	}
	if s.Cluster != "" && m.cluster(s.Cluster) == nil {
		return fmt.Errorf("cluster « %s » introuvable", s.Cluster)
	}
	baseline := assignments(m.inv)
	delete(baseline, strings.ToLower(old.Alias))
	return m.apply(func() error {
		if s.Alias != old.Alias {
			if err := m.cfg.RenameHost(old.Alias, s.Alias); err != nil {
				return err
			}
		}
		user := s.User
		if old.User == "" && user == m.defUser {
			user = "" // User implicite (utilisateur local) : on ne l'écrit pas
		}
		port := s.Port
		if old.Port == "" && port == "22" {
			port = ""
		}
		for _, kv := range [][3]string{
			{"HostName", old.HostName, s.HostName}, {"User", old.User, user},
			{"Port", old.Port, port}, {"IdentityFile", old.IdentityFile, s.IdentityFile},
		} {
			if kv[1] != kv[2] {
				if err := m.cfg.SetOption(s.Alias, kv[0], kv[2]); err != nil {
					return err
				}
			}
		}
		if !sameTags(old.Meta.Tags, s.Tags) {
			meta := old.Meta
			meta.Tags = s.Tags
			if err := m.cfg.SetMeta(s.Alias, meta); err != nil {
				return err
			}
		}
		return m.settle(map[string]string{s.Alias: s.Cluster}, baseline)
	})
}

// DeleteHost supprime un hôte (son bloc et ses commentaires attachés). Les autres nœuds
// de son cluster y restent, même s'il n'en reste qu'un.
func (m *Manager) DeleteHost(alias string) error {
	baseline := assignments(m.inv)
	return m.apply(func() error {
		if err := m.cfg.RemoveHost(alias); err != nil {
			return err
		}
		return m.settle(nil, baseline)
	})
}

// ---------- clusters ----------

// AddCluster crée un cluster à partir d'une liste d'IP : ssh-<nom>1, ssh-<nom>2…,
// ajoutés à la fin du fichier principal. Renvoie les alias créés.
func (m *Manager) AddCluster(name string, tags, ips []string, user, port, key string) ([]string, error) {
	if !validName(name) {
		return nil, sshconfig.ErrInvalidName
	}
	if strings.EqualFold(name, inventory.SoloName) || name == inventory.NoCluster {
		return nil, fmt.Errorf("nom de cluster réservé : %s", name)
	}
	if m.cluster(name) != nil {
		return nil, fmt.Errorf("le cluster « %s » existe déjà", name)
	}
	if len(ips) == 0 {
		return nil, errors.New("aucune adresse : un cluster n’existe que par ses hôtes")
	}
	if port != "" && !isPort(port) {
		return nil, errors.New("le port doit être un nombre entre 1 et 65535")
	}
	var aliases []string
	for i := range ips {
		a := "ssh-" + name + strconv.Itoa(i+1)
		if _, taken := m.cfg.Find(a); taken {
			return nil, fmt.Errorf("l’hôte %s existe déjà", a)
		}
		aliases = append(aliases, a)
	}
	baseline := assignments(m.inv)
	err := m.apply(func() error {
		for i, ip := range ips {
			s := HostSpec{Alias: aliases[i], HostName: ip, User: user, Port: port, IdentityFile: key, Tags: tags}
			after := ""
			if i > 0 {
				after = aliases[i-1]
			}
			if err := m.cfg.AddHost(entry(s), after, m.cfg.Files[0]); err != nil {
				return err
			}
		}
		// Placement une fois tous les nœuds écrits : à partir de 2, la déduction suffit.
		targets := map[string]string{}
		for _, a := range aliases {
			targets[a] = name
		}
		return m.settle(targets, baseline)
	})
	return aliases, err
}

// EditCluster renomme un cluster (commentaire « # hop: cluster=… » sur chacun de ses
// hôtes, alias inchangés) et remplace ses tags.
func (m *Manager) EditCluster(name, newName string, tags []string) error {
	c := m.cluster(name)
	if c == nil || c.Solo {
		return fmt.Errorf("cluster « %s » introuvable", name)
	}
	renamed := newName != c.Name
	if renamed {
		if !validName(newName) || newName == inventory.NoCluster {
			return sshconfig.ErrInvalidName
		}
		if other := m.cluster(newName); other != nil && other != c {
			return fmt.Errorf("le cluster « %s » existe déjà", newName)
		}
	}
	oldTags := c.Tags
	hosts := append([]*inventory.Host(nil), c.Hosts...)
	baseline := assignments(m.inv)
	return m.apply(func() error {
		for _, h := range hosts {
			sh, _ := m.cfg.Find(h.Alias)
			meta := sh.Meta
			if renamed {
				meta.Cluster = newName
			}
			meta.Tags = mergeTags(meta.Tags, oldTags, tags)
			if err := m.cfg.SetMeta(h.Alias, meta); err != nil {
				return err
			}
		}
		target := c.Name
		if renamed {
			target = newName
		}
		targets := map[string]string{}
		for _, h := range hosts {
			targets[h.Alias] = target
		}
		return m.settle(targets, baseline)
	})
}

// DeleteCluster supprime un cluster : avec ses hôtes, ou en les gardant dans « sans cluster ».
func (m *Manager) DeleteCluster(name string, keepHosts bool) error {
	c := m.cluster(name)
	if c == nil || c.Solo {
		return fmt.Errorf("cluster « %s » introuvable", name)
	}
	hosts := append([]*inventory.Host(nil), c.Hosts...)
	baseline := assignments(m.inv)
	return m.apply(func() error {
		targets := map[string]string{}
		for _, h := range hosts {
			if keepHosts {
				targets[h.Alias] = ""
			} else if err := m.cfg.RemoveHost(h.Alias); err != nil {
				return err
			}
		}
		return m.settle(targets, baseline)
	})
}

// ---------- placement dans les clusters ----------

// settle place chaque hôte de targets dans son cluster ("" = sans cluster) et garde
// tous les autres là où ils étaient (baseline). On compte d'abord sur la déduction ;
// un « # hop: cluster=… » n'est écrit que pour les hôtes qui ne tombent pas au bon
// endroit. Un hôte explicite ne compte plus dans la déduction, ce qui peut déplacer un
// voisin : on recommence jusqu'à ce que plus rien ne bouge.
func (m *Manager) settle(targets map[string]string, baseline map[string]string) error {
	want := map[string]string{}
	for k, v := range baseline {
		want[k] = v
	}
	for alias, target := range targets {
		want[strings.ToLower(alias)] = target
		if err := m.setCluster(alias, ""); err != nil { // d'abord : déduction seule
			return err
		}
	}
	for range len(want) + 2 {
		inv := inventory.Build(m.cfg.Hosts(), m.defUser)
		moved := false
		for _, c := range inv.Clusters {
			for _, h := range c.Hosts {
				w, ok := want[strings.ToLower(h.Alias)]
				if !ok || strings.EqualFold(clusterName(c), w) {
					continue
				}
				explicit := w
				if w == "" {
					explicit = inventory.NoCluster
				}
				if err := m.setCluster(h.Alias, explicit); err != nil {
					return err
				}
				moved = true
			}
		}
		if !moved {
			m.inv = inv
			return nil
		}
	}
	return errors.New("placement des hôtes impossible à stabiliser")
}

// setCluster écrit la valeur « cluster= » du commentaire hop (les tags sont gardés).
func (m *Manager) setCluster(alias, cluster string) error {
	sh, ok := m.cfg.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, sshconfig.ErrNotFound)
	}
	if sh.Meta.Cluster == cluster {
		return nil
	}
	meta := sh.Meta
	meta.Cluster = cluster
	return m.cfg.SetMeta(alias, meta)
}

// assignments : alias (minuscules) → nom du cluster ("" pour sans cluster).
func assignments(inv *inventory.Inventory) map[string]string {
	out := map[string]string{}
	for _, c := range inv.Clusters {
		for _, h := range c.Hosts {
			out[strings.ToLower(h.Alias)] = clusterName(c)
		}
	}
	return out
}

func clusterName(c *inventory.Cluster) string {
	if c.Solo {
		return ""
	}
	return c.Name
}

func findCluster(inv *inventory.Inventory, name string) *inventory.Cluster {
	for _, c := range inv.Clusters {
		if !c.Solo && strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

// ---------- utilitaires ----------

func entry(s HostSpec) sshconfig.HostEntry {
	port := s.Port
	if port == "22" {
		port = ""
	}
	return sshconfig.HostEntry{
		Alias: s.Alias, HostName: s.HostName, User: s.User, Port: port, IdentityFile: s.IdentityFile,
		Meta: sshconfig.Meta{Tags: s.Tags},
	}
}

func validate(s HostSpec) error {
	switch {
	case s.Alias == "":
		return errors.New("le nom est obligatoire")
	case !validName(s.Alias):
		return sshconfig.ErrInvalidName
	case strings.TrimSpace(s.HostName) == "":
		return errors.New("l’adresse est obligatoire")
	case strings.ContainsAny(s.HostName+s.User+s.IdentityFile, "\n\r"):
		return errors.New("retour à la ligne interdit dans un champ")
	case s.Port != "" && !isPort(s.Port):
		return errors.New("le port doit être un nombre entre 1 et 65535")
	}
	return nil
}

func isPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// mergeTags remplace, dans les tags d'un hôte, les anciens tags du cluster par les nouveaux.
func mergeTags(host, oldCluster, newCluster []string) []string {
	var out []string
	add := func(t string) {
		for _, x := range out {
			if strings.EqualFold(x, t) {
				return
			}
		}
		out = append(out, t)
	}
	for _, t := range host {
		drop := false
		for _, o := range oldCluster {
			drop = drop || strings.EqualFold(o, t)
		}
		if !drop {
			add(t)
		}
	}
	for _, t := range newCluster {
		add(t)
	}
	return out
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
