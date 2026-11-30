package sshconfig

import (
	"fmt"
	"strings"
)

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
