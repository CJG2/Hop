// Package sshconfig lit et modifie les fichiers ssh_config sans rien perdre :
// commentaires, lignes vides, indentation, casse des mots-clés et ordre des blocs
// sont conservés à l'octet près. Seules les lignes touchées par une modification changent.
//
// Le fichier est gardé sous forme de lignes brutes ; la structure (préambule, blocs
// Host/Match, directives, commentaires attachés) est recalculée après chaque modification.
package sshconfig

import (
	"strings"
)

// File est un fichier ssh_config chargé en mémoire.
type File struct {
	Path string // chemin tel que résolu (Include compris)

	lines        []string // lignes brutes, sans le "\n" final (un "\r" éventuel est conservé)
	finalNewline bool     // le contenu d'origine se terminait par "\n"
	crlf         bool     // le fichier utilise des fins de ligne "\r\n"

	original []byte // contenu lu sur disque, pour détecter une modification externe
	dirty    bool

	Preamble []Directive // directives globales, avant le premier bloc
	Blocks   []*Block
}

// Block est un bloc Host ou Match.
type Block struct {
	Kind     string   // "Host" ou "Match", tel qu'écrit dans le fichier
	Patterns []string // arguments de la ligne Host (motifs) ou Match (critères)

	Start  int // première ligne du bloc, commentaires attachés compris (index 0)
	Header int // ligne Host/Match
	End    int // fin exclusive : après la dernière ligne non vide du corps

	Comments   []string // texte des commentaires attachés au-dessus de la ligne Host, sans le '#'
	Directives []Directive
}

// Directive est une ligne « Mot-clé valeur ».
type Directive struct {
	Key   string   // tel qu'écrit (casse d'origine)
	Args  []string // arguments, guillemets retirés
	Line  int      // index de ligne (0-based)
	sep   string   // séparateur d'origine entre le mot-clé et la valeur (" ", "=", " = "…)
	value string   // valeur brute, telle qu'écrite
}

// Value renvoie la valeur brute de la directive (guillemets compris).
func (d Directive) Value() string { return d.value }

// IsHost indique si le bloc est un bloc Host (et non Match).
func (b *Block) IsHost() bool { return strings.EqualFold(b.Kind, "host") }

// Get renvoie la première valeur du mot-clé dans le bloc (ssh garde la première occurrence).
func (b *Block) Get(key string) (string, bool) {
	for _, d := range b.Directives {
		if strings.EqualFold(d.Key, key) {
			return strings.Join(d.Args, " "), true
		}
	}
	return "", false
}

// Parse construit un File à partir de son contenu.
func Parse(path string, data []byte) *File {
	f := &File{Path: path, original: append([]byte(nil), data...)}
	s := string(data)
	if s != "" {
		f.finalNewline = strings.HasSuffix(s, "\n")
		s = strings.TrimSuffix(s, "\n")
		f.lines = strings.Split(s, "\n")
		f.crlf = strings.HasSuffix(f.lines[0], "\r")
	}
	f.reindex()
	return f
}

// Bytes renvoie le contenu du fichier, identique à l'original s'il n'a pas été modifié.
func (f *File) Bytes() []byte {
	if len(f.lines) == 0 {
		return nil
	}
	s := strings.Join(f.lines, "\n")
	if f.finalNewline {
		s += "\n"
	}
	return []byte(s)
}

// Dirty indique si le fichier a été modifié en mémoire.
func (f *File) Dirty() bool { return f.dirty }

// reindex recalcule préambule, blocs et directives à partir des lignes brutes.
func (f *File) reindex() {
	f.Preamble = nil
	f.Blocks = nil
	var cur *Block
	for i, raw := range f.lines {
		d, ok := parseDirective(raw, i)
		if !ok {
			continue
		}
		if strings.EqualFold(d.Key, "host") || strings.EqualFold(d.Key, "match") {
			cur = &Block{Kind: d.Key, Patterns: d.Args, Header: i, Start: i}
			f.Blocks = append(f.Blocks, cur)
			continue
		}
		if cur == nil {
			f.Preamble = append(f.Preamble, d)
		} else {
			cur.Directives = append(cur.Directives, d)
		}
	}

	// Commentaires attachés : lignes de commentaire contiguës juste au-dessus de la ligne Host.
	for bi, b := range f.Blocks {
		floor := 0
		if bi > 0 {
			floor = f.Blocks[bi-1].Header + 1
		}
		for j := b.Header - 1; j >= floor && isComment(f.lines[j]); j-- {
			b.Start = j
		}
		for j := b.Start; j < b.Header; j++ {
			b.Comments = append(b.Comments, commentText(f.lines[j]))
		}
	}

	// Fin du corps : jusqu'au début du bloc suivant, sans les lignes vides finales.
	for bi, b := range f.Blocks {
		limit := len(f.lines)
		if bi+1 < len(f.Blocks) {
			limit = f.Blocks[bi+1].Start
		}
		end := limit
		for end > b.Header+1 && isBlank(f.lines[end-1]) {
			end--
		}
		b.End = end
	}
}

func clean(raw string) string { return strings.TrimRight(raw, "\r") }

func isBlank(raw string) bool { return strings.TrimSpace(clean(raw)) == "" }

func isComment(raw string) bool { return strings.HasPrefix(strings.TrimSpace(clean(raw)), "#") }

func commentText(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(clean(raw)), "#")
}

// parseDirective découpe une ligne « Mot-clé[ =]valeur ». Les lignes vides et les
// commentaires ne sont pas des directives.
func parseDirective(raw string, line int) (Directive, bool) {
	s := clean(raw)
	t := strings.TrimLeft(s, " \t")
	if t == "" || t[0] == '#' {
		return Directive{}, false
	}
	k := strings.IndexAny(t, " \t=")
	if k < 0 {
		return Directive{Key: t, Line: line}, true
	}
	key, rest := t[:k], t[k:]
	v := strings.TrimLeft(rest, " \t")
	if strings.HasPrefix(v, "=") {
		v = strings.TrimLeft(v[1:], " \t")
	}
	sep := rest[:len(rest)-len(v)]
	v = strings.TrimRight(v, " \t")
	return Directive{Key: key, Args: splitArgs(v), Line: line, sep: sep, value: v}, true
}

// splitArgs découpe les arguments comme ssh : espaces, guillemets simples ou doubles,
// antislash d'échappement, et un mot commençant par '#' termine la ligne.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inTok := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && i+1 < len(s) && (s[i+1] == quote || s[i+1] == '\\') {
				i++
				cur.WriteByte(s[i])
			} else {
				cur.WriteByte(c)
			}
		case c == ' ' || c == '\t':
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
		case c == '#' && !inTok:
			return out
		case c == '"' || c == '\'':
			quote = c
			inTok = true
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			inTok = true
		default:
			cur.WriteByte(c)
			inTok = true
		}
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out
}

// isConcrete indique si un motif Host désigne un hôte précis (pas de joker ni de négation).
func isConcrete(pattern string) bool {
	return pattern != "" && !strings.ContainsAny(pattern, "*?!")
}
