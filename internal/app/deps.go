package app

import (
	"context"
	"os/exec"
	"time"

	"github.com/CJG2/Hop/internal/clipboard"
	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/manage"
	"github.com/CJG2/Hop/internal/probe"
	"github.com/CJG2/Hop/internal/remote"
	"github.com/CJG2/Hop/internal/session"
	"github.com/CJG2/Hop/internal/ui"
)

// Réglages du ping : délai par hôte et hôtes testés en même temps.
const (
	pingTimeout  = 3 * time.Second
	pingParallel = 16
)

// newDeps branche l'interface sur le monde réel : ssh, ping, docker, presse-papiers,
// gestion de ~/.ssh/config et, dans le tmux de Hop, les onglets de sessions.
func newDeps(env Env, mgr *manage.Manager, onError func(error)) ui.Deps {
	r := remote.New(env.controlDir())
	sshCmd := func(args []string) *exec.Cmd {
		argv := session.Wrap(args, env.InTmux)
		return exec.Command(argv[0], argv[1:]...)
	}
	deps := ui.Deps{
		SSH:  func(alias string) *exec.Cmd { return sshCmd(r.Session(alias)) },
		Copy: clipboard.Copy,
		Ping: probe.New(pingTimeout, pingParallel).Ping,
		DockerPS: func(alias string) (*docker.Snapshot, error) {
			return r.DockerPS(context.Background(), alias)
		},
		Exec: func(alias string, sudo bool, id string, logs bool) *exec.Cmd {
			if logs {
				return sshCmd(r.Logs(alias, sudo, id))
			}
			return sshCmd(r.Exec(alias, sudo, id))
		},
		Cache:       docker.LoadCache(env.StateDir),
		AutoDocker:  true,
		Manager:     mgr,
		DefaultUser: env.User,
		InTmux:      env.InTmux,
		Home:        env.Home,
		OnError:     onError,
	}
	if env.InTmux {
		deps.Sessions = session.New()
	}
	return deps
}
