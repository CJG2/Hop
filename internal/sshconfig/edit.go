package sshconfig

import (
	"errors"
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
