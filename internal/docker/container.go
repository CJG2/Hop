package docker

import "strings"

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
