package sshconfig

import (
	"sort"
	"strings"
)

// Meta contient les informations propres à Hop, lues dans un commentaire placé
// au-dessus du bloc Host :
//
//	# hop: cluster=nova-prod tags=prod,web
//
// Les clés inconnues sont conservées telles quelles à la réécriture.
type Meta struct {
	Cluster string
	Tags    []string
	Extra   map[string]string
}

const metaPrefix = "hop:"

// IsZero indique qu'il n'y a rien à écrire.
func (m Meta) IsZero() bool { return m.Cluster == "" && len(m.Tags) == 0 && len(m.Extra) == 0 }

// parseMeta cherche la ligne « hop: … » parmi les commentaires attachés.
// Elle renvoie aussi l'index de ce commentaire (-1 s'il n'existe pas).
func parseMeta(comments []string) (Meta, int) {
	for i, c := range comments {
		t := strings.TrimSpace(c)
		if !strings.HasPrefix(strings.ToLower(t), metaPrefix) {
			continue
		}
		var m Meta
		for _, kv := range strings.Fields(t[len(metaPrefix):]) {
			k, v, _ := strings.Cut(kv, "=")
			switch strings.ToLower(k) {
			case "cluster":
				m.Cluster = v
			case "tags", "tag":
				for _, tag := range strings.Split(v, ",") {
					if tag = strings.TrimPrefix(strings.TrimSpace(tag), "#"); tag != "" {
						m.Tags = append(m.Tags, tag)
					}
				}
			default:
				if m.Extra == nil {
					m.Extra = map[string]string{}
				}
				m.Extra[k] = v
			}
		}
		return m, i
	}
	return Meta{}, -1
}

// String renvoie le commentaire complet, par exemple « # hop: cluster=nova-prod tags=prod ».
func (m Meta) String() string {
	parts := []string{}
	if m.Cluster != "" {
		parts = append(parts, "cluster="+m.Cluster)
	}
	if len(m.Tags) > 0 {
		parts = append(parts, "tags="+strings.Join(m.Tags, ","))
	}
	keys := make([]string, 0, len(m.Extra))
	for k := range m.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+m.Extra[k])
	}
	return "# hop: " + strings.Join(parts, " ")
}
