// Package docker lit la sortie de `docker ps --format '{{json .}}'` et regroupe les
// conteneurs par service ECS. Hop ne fait que lire : les conteneurs sont gérés par ECS.
package docker

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Labels posés par l'agent ECS sur chaque conteneur.
const (
	labelFamily    = "com.amazonaws.ecs.task-definition-family"
	labelVersion   = "com.amazonaws.ecs.task-definition-version"
	labelContainer = "com.amazonaws.ecs.container-name"
)

// Container est une ligne de `docker ps`. Les champs exportés en JSON sont ceux de
// docker ; les autres sont déduits par derive().
type Container struct {
	ID      string `json:"ID"`
	Image   string `json:"Image"`
	Names   string `json:"Names"`
	Status  string `json:"Status"`
	Ports   string `json:"Ports"`
	Labels  string `json:"Labels"`
	Command string `json:"Command"` // tronquée par docker, entre guillemets

	Service    string `json:"-"` // famille de tâche ECS sans l'environnement : « order-service-back »
	Env        string `json:"-"` // « recette », « prod »…
	Rev        string `json:"-"` // révision de la définition de tâche
	Part       string `json:"-"` // conteneur dans la tâche : « web », « app », « filebeat »…
	Tag        string `json:"-"` // tag de l'image (souvent la version)
	System     bool   `json:"-"` // agent ECS
	Standalone bool   `json:"-"` // conteneur hors ECS
}

// ecs-<famille>-<révision>-<conteneur>-<hash> : nom donné par l'agent ECS.
var ecsName = regexp.MustCompile(`^ecs-(.+)-(\d+)-(.+)-[0-9a-f]{16,}$`)

// Environnements reconnus en suffixe de la famille de tâche.
var envSuffix = regexp.MustCompile(`^(.*)-(recette|prod|production|preprod|staging|dev|test)$`)

// ParsePS lit une sortie `docker ps --format '{{json .}}'` (une ligne JSON par conteneur).
func ParsePS(data []byte) ([]Container, error) {
	var out []Container
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var c Container
		if err := json.Unmarshal(line, &c); err != nil {
			return nil, fmt.Errorf("docker ps, ligne %d : %w", n, err)
		}
		c.derive()
		out = append(out, c)
	}
	return out, sc.Err()
}

// derive calcule service, environnement, révision… à partir des labels ECS,
// ou du nom du conteneur si les labels manquent.
func (c *Container) derive() {
	img := c.Image[strings.LastIndex(c.Image, "/")+1:]
	if i := strings.Index(img, "@"); i >= 0 {
		img = img[:i]
	}
	c.Tag = ""
	if i := strings.LastIndex(img, ":"); i >= 0 {
		c.Tag = img[i+1:]
	}
	c.System = strings.Contains(c.Image, "amazon-ecs-agent") || c.Names == "ecs-agent"
	c.Standalone = false

	labels := c.LabelMap()
	fam, rev, part := labels[labelFamily], labels[labelVersion], labels[labelContainer]
	if fam == "" || rev == "" {
		if m := ecsName.FindStringSubmatch(c.Names); m != nil {
			fam, rev, part = m[1], m[2], m[3]
		}
	}
	switch {
	case c.System:
		c.Service, c.Env, c.Rev, c.Part = "système", "", "", c.Names
	case fam == "":
		c.Service, c.Env, c.Rev, c.Part, c.Standalone = c.Names, "", "", c.Names, true
	default:
		c.Service, c.Env, c.Rev, c.Part = fam, "", rev, part
		if m := envSuffix.FindStringSubmatch(fam); m != nil {
			c.Service, c.Env = m[1], m[2]
		}
	}
}

// LabelMap découpe le champ Labels (« a=1,b=2 »).
func (c Container) LabelMap() map[string]string {
	out := map[string]string{}
	for _, kv := range strings.Split(c.Labels, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// ShortID renvoie les 12 premiers caractères de l'identifiant.
func (c Container) ShortID() string {
	if len(c.ID) > 12 {
		return c.ID[:12]
	}
	return c.ID
}

// Label est le nom court affiché : « order-service-back/web », ou le nom brut hors ECS.
func (c Container) Label() string {
	if c.System || c.Standalone {
		return c.Part
	}
	return c.Service + "/" + c.Part
}

// Running indique si docker dit le conteneur démarré.
func (c Container) Running() bool { return strings.HasPrefix(c.Status, "Up") }

// Health renvoie « healthy », « unhealthy », « starting » ou "".
func (c Container) Health() string {
	for _, h := range []string{"unhealthy", "healthy", "health: starting"} {
		if strings.Contains(c.Status, "("+h+")") {
			return strings.TrimPrefix(h, "health: ")
		}
	}
	return ""
}

// Uptime résume « Up 6 hours (healthy) » en « 6 h ».
func (c Container) Uptime() string {
	s := c.Status
	if !strings.HasPrefix(s, "Up ") {
		return s
	}
	s = strings.TrimPrefix(s, "Up ")
	if i := strings.Index(s, " ("); i >= 0 {
		s = s[:i]
	}
	switch s {
	case "Less than a second":
		return "<1 s"
	case "About a minute":
		return "1 min"
	case "About an hour":
		return "1 h"
	}
	n, unit, ok := strings.Cut(s, " ")
	if !ok {
		return s
	}
	unit = strings.TrimSuffix(unit, "s")
	short := map[string]string{"second": "s", "minute": "min", "hour": "h", "day": "j", "week": "sem.", "month": "mois", "year": "an"}[unit]
	if short == "" {
		return s
	}
	return n + " " + short
}

// PortsShort résume les ports publiés : « 0.0.0.0:32779->80/tcp, :::32779->80/tcp » → « 32779→80 ».
func (c Container) PortsShort() string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(c.Ports, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if host, ctr, ok := strings.Cut(p, "->"); ok {
			host = host[strings.LastIndex(host, ":")+1:]
			ctr = strings.TrimSuffix(ctr, "/tcp")
			p = host + "→" + ctr
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

// Matches indique si la recherche q (en minuscules) désigne le conteneur.
func (c Container) Matches(q string) bool {
	return strings.Contains(strings.ToLower(c.Names+" "+c.Image+" "+c.Label()), q)
}

// Group rassemble les conteneurs d'une même tâche ECS (même famille et révision).
type Group struct {
	Service, Env, Rev, Tag string
	System, Standalone     bool
	Items                  []Container
}

// GroupContainers regroupe par tâche, dans l'ordre d'apparition ; l'agent ECS va à la fin.
func GroupContainers(cs []Container) []Group {
	var groups []Group
	index := map[string]int{}
	var sys *Group
	for _, c := range cs {
		if c.System {
			if sys == nil {
				sys = &Group{Service: "système", System: true}
			}
			sys.Items = append(sys.Items, c)
			continue
		}
		key := c.Service + "\x00" + c.Env + "\x00" + c.Rev
		if c.Standalone {
			key = "\x01" + c.Names
		}
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, Group{Service: c.Service, Env: c.Env, Rev: c.Rev, Tag: c.Tag, Standalone: c.Standalone})
		}
		groups[i].Items = append(groups[i].Items, c)
	}
	if sys != nil {
		groups = append(groups, *sys)
	}
	return groups
}

// Flatten renvoie les conteneurs dans l'ordre d'affichage des groupes.
func Flatten(groups []Group) []Container {
	var out []Container
	for _, g := range groups {
		out = append(out, g.Items...)
	}
	return out
}
