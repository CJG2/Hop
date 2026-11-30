package manage

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// ParseSSH lit une commande collée (« ssh -i ~/.ssh/k -p 2222 ec2-user@10.0.0.5 ») et
// renvoie les champs trouvés, ainsi que leur nombre.
func ParseSSH(cmd string) (HostSpec, int) {
	var s HostSpec
	t := strings.Fields(strings.TrimSpace(cmd))
	for i := 0; i < len(t); i++ {
		x := t[i]
		next := func() string {
			if i+1 < len(t) {
				i++
				return t[i]
			}
			return ""
		}
		switch {
		case i == 0 && x == "ssh":
		case x == "-p":
			s.Port = next()
		case strings.HasPrefix(x, "-p") && len(x) > 2:
			s.Port = x[2:]
		case x == "-i":
			s.IdentityFile = next()
		case strings.HasPrefix(x, "-i") && len(x) > 2:
			s.IdentityFile = x[2:]
		case x == "-l":
			s.User = next()
		case strings.HasPrefix(x, "-o"):
			opt := strings.TrimPrefix(x, "-o")
			if opt == "" {
				opt = next()
			}
			k, v, _ := strings.Cut(strings.Replace(opt, " ", "=", 1), "=")
			switch strings.ToLower(k) {
			case "port":
				s.Port = v
			case "user":
				s.User = v
			case "identityfile":
				s.IdentityFile = v
			}
		case strings.HasPrefix(x, "-"):
			// Options de ssh qui prennent un argument : on saute l'argument.
			if len(x) == 2 && strings.ContainsRune("BbcDEeFIJLmOoQRSWw", rune(x[1])) {
				next()
			}
		case strings.HasPrefix(x, "ssh://"):
			u := strings.TrimPrefix(x, "ssh://")
			if at := strings.LastIndex(u, "@"); at >= 0 {
				s.User, u = u[:at], u[at+1:]
			}
			if h, p, err := net.SplitHostPort(u); err == nil {
				s.HostName, s.Port = h, p
			} else {
				s.HostName = u
			}
		case strings.Contains(x, "@"):
			at := strings.LastIndex(x, "@")
			s.User, s.HostName = x[:at], x[at+1:]
		case s.HostName == "":
			s.HostName = x
		}
	}
	n := 0
	for _, v := range []string{s.HostName, s.User, s.Port, s.IdentityFile} {
		if v != "" {
			n++
		}
	}
	return s, n
}

var rangeRe = regexp.MustCompile(`^(\d{1,3}\.\d{1,3}\.\d{1,3}\.)(\d{1,3})(?:-(\d{1,3}))?$`)

// ParseRange développe « 10.200.2.10-13 » ou « 10.0.0.5, 10.0.0.9 » en liste d'IP (64 au plus).
func ParseRange(str string) ([]string, error) {
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, nil
	}
	var out []string
	for _, part := range regexp.MustCompile(`\s*[,\s]\s*`).Split(str, -1) {
		if part == "" {
			continue
		}
		m := rangeRe.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("plage invalide « %s » (exemple : 10.200.2.10-13 ou 10.0.0.5, 10.0.0.9)", part)
		}
		a, _ := strconv.Atoi(m[2])
		b := a
		if m[3] != "" {
			b, _ = strconv.Atoi(m[3])
		}
		if b < a || b > 254 || net.ParseIP(m[1]+m[2]) == nil {
			return nil, fmt.Errorf("plage invalide « %s »", part)
		}
		for k := a; k <= b; k++ {
			out = append(out, m[1]+strconv.Itoa(k))
		}
		if len(out) > 64 {
			return nil, errors.New("plage trop grande (64 hôtes au plus)")
		}
	}
	return out, nil
}

// NextIP renvoie l'IPv4 suivante (« 10.200.0.196 » → « 10.200.0.197 »), ou "".
func NextIP(ip string) string {
	p := strings.Split(ip, ".")
	if len(p) != 4 || net.ParseIP(ip) == nil {
		return ""
	}
	n, err := strconv.Atoi(p[3])
	if err != nil || n >= 254 {
		return ""
	}
	p[3] = strconv.Itoa(n + 1)
	return strings.Join(p, ".")
}

// SplitTags lit « prod, web #api » en [prod web api].
func SplitTags(s string) []string {
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if t = strings.TrimPrefix(t, "#"); t != "" {
			out = append(out, t)
		}
	}
	return out
}
