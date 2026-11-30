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
	"fmt"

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
