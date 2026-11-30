package sshconfig

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrNotFound    = errors.New("hôte introuvable")
	ErrExists      = errors.New("cet hôte existe déjà")
	ErrSharedBlock = errors.New("ce bloc déclare plusieurs hôtes (« Host a b ») : modification refusée pour ne pas toucher les autres")
	ErrInvalidName = errors.New("nom invalide : lettres, chiffres, . _ - seulement")
)

// HostEntry décrit un hôte à ajouter. Les champs vides ne sont pas écrits.
type HostEntry struct {
	Alias        string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	Meta         Meta
}

const defaultIndent = "    "

// ---------- opérations sur la configuration complète ----------

// AddHost ajoute un bloc Host. S'il est donné, after désigne l'hôte après lequel
// insérer le bloc (dans le même fichier), pour garder les nœuds d'un cluster ensemble.
// Sinon le bloc va à la fin de target (le fichier principal si target est nil).
func (c *Config) AddHost(e HostEntry, after string, target *File) error {
	if !validName(e.Alias) {
		return ErrInvalidName
	}
	if _, ok := c.Find(e.Alias); ok {
		return fmt.Errorf("%s : %w", e.Alias, ErrExists)
	}
	if after != "" {
		h, ok := c.Find(after)
		if !ok {
			return fmt.Errorf("%s : %w", after, ErrNotFound)
		}
		return h.File.addHost(e, h.Block.End)
	}
	if target == nil {
		target = c.Files[0]
	}
	return target.addHost(e, target.contentEnd())
}

// SetOption fixe (ou supprime si value est vide) une directive de l'hôte.
func (c *Config) SetOption(alias, key, value string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.SetOption(h.Alias, key, value)
}

// RenameHost renomme un alias.
func (c *Config) RenameHost(alias, name string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	if !strings.EqualFold(alias, name) {
		if _, taken := c.Find(name); taken {
			return fmt.Errorf("%s : %w", name, ErrExists)
		}
	}
	return h.File.RenameHost(h.Alias, name)
}

// RemoveHost supprime un alias (et son bloc s'il était seul dedans).
func (c *Config) RemoveHost(alias string) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.RemoveHost(h.Alias)
}

// SetMeta écrit (ou retire si m est vide) le commentaire « # hop: … » de l'hôte.
func (c *Config) SetMeta(alias string, m Meta) error {
	h, ok := c.Find(alias)
	if !ok {
		return fmt.Errorf("%s : %w", alias, ErrNotFound)
	}
	return h.File.SetMeta(h.Alias, m)
}

// ---------- opérations sur un fichier ----------

// SetOption fixe une directive dans le bloc de l'alias. La première occurrence est
// réécrite en gardant son indentation, la casse du mot-clé et son séparateur ;
// sinon la directive est ajoutée à la fin du bloc. Une valeur vide supprime le mot-clé.
func (f *File) SetOption(alias, key, value string) error {
	b, err := f.block(alias)
	if err != nil {
		return err
	}
	if len(b.Patterns) > 1 {
		return ErrSharedBlock
	}
	var found []Directive
	for _, d := range b.Directives {
		if strings.EqualFold(d.Key, key) {
			found = append(found, d)
		}
	}
	if value == "" {
		for i := len(found) - 1; i >= 0; i-- {
			f.splice(found[i].Line, found[i].Line+1, nil)
		}
		return nil
	}
	if len(found) > 0 {
		d := found[0]
		sep := d.sep
		if sep == "" {
			sep = " "
		}
		f.splice(d.Line, d.Line+1, []string{leading(f.lines[d.Line]) + d.Key + sep + quote(value)})
		return nil
	}
	f.splice(b.End, b.End, []string{f.indent(b) + key + " " + quote(value)})
	return nil
}

// RenameHost remplace l'alias sur la ligne Host.
func (f *File) RenameHost(alias, name string) error {
	if !validName(name) {
		return ErrInvalidName
	}
	b, err := f.block(alias)
	if err != nil {
		return err
	}
	pats := append([]string(nil), b.Patterns...)
	for i, p := range pats {
		if strings.EqualFold(p, alias) {
			pats[i] = name
		}
	}
	f.splice(b.Header, b.Header+1, []string{f.header(b, pats)})
	return nil
}

// RemoveHost retire l'alias. Si le bloc n'en déclarait pas d'autre, tout le bloc part
// (commentaires attachés compris) avec les lignes vides qui le séparaient du suivant.
func (f *File) RemoveHost(alias string) error {
	b, err := f.block(alias)
	if err != nil {
		return err
	}
	if len(b.Patterns) > 1 {
		var pats []string
		for _, p := range b.Patterns {
			if !strings.EqualFold(p, alias) {
				pats = append(pats, p)
			}
		}
		f.splice(b.Header, b.Header+1, []string{f.header(b, pats)})
		return nil
	}
	start, end := b.Start, b.End
	for end < len(f.lines) && isBlank(f.lines[end]) {
		end++
	}
	if end == len(f.lines) {
		// Dernier bloc du fichier : on retire plutôt les lignes vides qui le précèdent.
		for start > 0 && isBlank(f.lines[start-1]) {
			start--
		}
		end = b.End
	}
	f.splice(start, end, nil)
	return nil
}

// SetMeta réécrit le commentaire « # hop: … » au-dessus du bloc, l'ajoute juste
// au-dessus de la ligne Host s'il n'existait pas, ou le retire si m est vide.
func (f *File) SetMeta(alias string, m Meta) error {
	b, err := f.block(alias)
	if err != nil {
		return err
	}
	_, i := parseMeta(b.Comments)
	switch {
	case i >= 0 && m.IsZero():
		f.splice(b.Start+i, b.Start+i+1, nil)
	case i >= 0:
		line := b.Start + i
		f.splice(line, line+1, []string{leading(f.lines[line]) + m.String()})
	case !m.IsZero():
		f.splice(b.Header, b.Header, []string{leading(f.lines[b.Header]) + m.String()})
	}
	return nil
}

func (f *File) addHost(e HostEntry, at int) error {
	var lines []string
	if at > 0 {
		lines = append(lines, "")
	}
	if !e.Meta.IsZero() {
		lines = append(lines, e.Meta.String())
	}
	lines = append(lines, "Host "+e.Alias)
	for _, kv := range [][2]string{
		{"HostName", e.HostName}, {"User", e.User}, {"Port", e.Port}, {"IdentityFile", e.IdentityFile},
	} {
		if kv[1] != "" {
			lines = append(lines, defaultIndent+kv[0]+" "+quote(kv[1]))
		}
	}
	// Bloc inséré avant du contenu existant : on garde une ligne vide de séparation.
	if at < len(f.lines) && !isBlank(f.lines[at]) {
		lines = append(lines, "")
	}
	if len(f.lines) == 0 {
		f.finalNewline = true
	}
	f.splice(at, at, lines)
	return nil
}

// ---------- utilitaires ----------

// block renvoie le premier bloc Host du fichier qui déclare l'alias.
func (f *File) block(alias string) (*Block, error) {
	for _, b := range f.Blocks {
		if !b.IsHost() {
			continue
		}
		for _, p := range b.Patterns {
			if strings.EqualFold(p, alias) {
				return b, nil
			}
		}
	}
	return nil, fmt.Errorf("%s : %w", alias, ErrNotFound)
}

// splice remplace les lignes [start, end) par repl, puis recalcule la structure.
func (f *File) splice(start, end int, repl []string) {
	if f.crlf {
		for i := range repl {
			repl[i] += "\r"
		}
	}
	out := make([]string, 0, len(f.lines)-(end-start)+len(repl))
	out = append(out, f.lines[:start]...)
	out = append(out, repl...)
	out = append(out, f.lines[end:]...)
	f.lines = out
	f.dirty = true
	f.reindex()
}

// contentEnd renvoie l'index juste après la dernière ligne non vide du fichier.
func (f *File) contentEnd() int {
	n := len(f.lines)
	for n > 0 && isBlank(f.lines[n-1]) {
		n--
	}
	return n
}

// indent reprend l'indentation des directives existantes du bloc.
func (f *File) indent(b *Block) string {
	if len(b.Directives) > 0 {
		return leading(f.lines[b.Directives[0].Line])
	}
	return defaultIndent
}

// header reconstruit la ligne Host avec d'autres motifs, en gardant indentation,
// casse du mot-clé et séparateur.
func (f *File) header(b *Block, pats []string) string {
	d, _ := parseDirective(f.lines[b.Header], b.Header)
	sep := d.sep
	if sep == "" {
		sep = " "
	}
	return leading(f.lines[b.Header]) + d.Key + sep + strings.Join(pats, " ")
}

func leading(raw string) string {
	s := clean(raw)
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func quote(v string) string {
	if strings.ContainsAny(v, " \t") && !strings.HasPrefix(v, `"`) {
		return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
	}
	return v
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
