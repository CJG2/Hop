package docker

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
