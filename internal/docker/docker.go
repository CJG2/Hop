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
