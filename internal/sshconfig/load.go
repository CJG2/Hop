package sshconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Config regroupe le fichier principal et tous les fichiers inclus, dans l'ordre où ssh les lit.
type Config struct {
	Files    []*File
	Warnings []string

	opts Options
}

// Options règle le chargement. Les valeurs vides prennent les défauts de ssh.
type Options struct {
	Home    string // répertoire personnel, pour « ~ » (défaut : os.UserHomeDir)
	BaseDir string // base des Include relatifs (défaut : ~/.ssh, comme ssh pour la config utilisateur)
}

// Host est un alias concret déclaré dans un bloc Host.
type Host struct {
	Alias        string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	Meta         Meta

	File   *File
	Block  *Block
	Shared bool // le bloc déclare plusieurs alias (« Host a b »)
}

// Load lit le fichier principal puis, récursivement, ses Include.
// Un fichier principal absent donne une configuration vide, pas une erreur.
func Load(path string, opts Options) (*Config, error) {
	if opts.Home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		opts.Home = h
	}
	if opts.BaseDir == "" {
		opts.BaseDir = filepath.Join(opts.Home, ".ssh")
	}
	c := &Config{opts: opts}
	if err := c.load(expandHome(path, opts.Home), map[string]bool{}, true); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) load(path string, seen map[string]bool, root bool) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if seen[abs] {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s : Include en boucle, ignoré", abs))
		return nil
	}
	seen[abs] = true

	data, err := os.ReadFile(abs)
	if err != nil {
		if root && os.IsNotExist(err) {
			c.Files = append(c.Files, Parse(abs, nil))
			return nil
		}
		return err
	}
	f := Parse(abs, data)
	c.Files = append(c.Files, f)

	// ssh lit les Include là où ils apparaissent. Hop n'a pas besoin de l'ordre exact
	// entre blocs de fichiers différents : il ajoute les fichiers inclus à la suite.
	visit := func(d Directive, inBlock bool) error {
		if !strings.EqualFold(d.Key, "include") {
			return nil
		}
		if inBlock {
			c.Warnings = append(c.Warnings, fmt.Sprintf(
				"%s:%d : Include placé dans un bloc Host/Match, il ne s'applique qu'à ce bloc ; mets-le en haut du fichier",
				abs, d.Line+1))
		}
		for _, pat := range d.Args {
			pat = expandHome(pat, c.opts.Home)
			if !filepath.IsAbs(pat) {
				pat = filepath.Join(c.opts.BaseDir, pat)
			}
			matches, err := filepath.Glob(pat)
			if err != nil {
				c.Warnings = append(c.Warnings, fmt.Sprintf("%s:%d : motif Include invalide %q", abs, d.Line+1, pat))
				continue
			}
			sort.Strings(matches)
			for _, m := range matches {
				if st, err := os.Stat(m); err != nil || st.IsDir() {
					continue
				}
				if err := c.load(m, seen, false); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, d := range f.Preamble {
		if err := visit(d, false); err != nil {
			return err
		}
	}
	for _, b := range f.Blocks {
		for _, d := range b.Directives {
			if err := visit(d, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// Hosts renvoie les alias concrets, dans l'ordre des fichiers et des blocs.
// Comme ssh, si un alias est déclaré deux fois, seule la première déclaration compte.
func (c *Config) Hosts() []Host {
	var out []Host
	seen := map[string]bool{}
	for _, f := range c.Files {
		out = append(out, f.hosts(seen)...)
	}
	return out
}

func (f *File) hosts(seen map[string]bool) []Host {
	var out []Host
	for _, b := range f.Blocks {
		if !b.IsHost() {
			continue
		}
		var concrete []string
		for _, p := range b.Patterns {
			if isConcrete(p) {
				concrete = append(concrete, p)
			}
		}
		meta, _ := parseMeta(b.Comments)
		for _, alias := range concrete {
			key := strings.ToLower(alias)
			if seen[key] {
				continue
			}
			seen[key] = true
			h := Host{Alias: alias, Meta: meta, File: f, Block: b, Shared: len(b.Patterns) > 1}
			h.HostName, _ = b.Get("HostName")
			h.User, _ = b.Get("User")
			h.Port, _ = b.Get("Port")
			h.IdentityFile, _ = b.Get("IdentityFile")
			out = append(out, h)
		}
	}
	return out
}

// Find renvoie l'alias demandé (insensible à la casse, comme ssh), ou false.
func (c *Config) Find(alias string) (Host, bool) {
	for _, h := range c.Hosts() {
		if strings.EqualFold(h.Alias, alias) {
			return h, true
		}
	}
	return Host{}, false
}

func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}
