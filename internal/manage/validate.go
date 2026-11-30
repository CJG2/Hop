package manage

import (
	"errors"
	"strconv"
	"strings"

	"github.com/CJG2/Hop/internal/sshconfig"
)

func entry(s HostSpec) sshconfig.HostEntry {
	port := s.Port
	if port == "22" {
		port = ""
	}
	return sshconfig.HostEntry{
		Alias: s.Alias, HostName: s.HostName, User: s.User, Port: port, IdentityFile: s.IdentityFile,
		Meta: sshconfig.Meta{Tags: s.Tags},
	}
}

func validate(s HostSpec) error {
	switch {
	case s.Alias == "":
		return errors.New("le nom est obligatoire")
	case !validName(s.Alias):
		return sshconfig.ErrInvalidName
	case strings.TrimSpace(s.HostName) == "":
		return errors.New("l’adresse est obligatoire")
	case strings.ContainsAny(s.HostName+s.User+s.IdentityFile, "\n\r"):
		return errors.New("retour à la ligne interdit dans un champ")
	case s.Port != "" && !isPort(s.Port):
		return errors.New("le port doit être un nombre entre 1 et 65535")
	}
	return nil
}

func isPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535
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

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
