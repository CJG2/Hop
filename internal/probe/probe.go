// Package probe teste si un hôte est joignable en ouvrant une connexion TCP sur son
// port SSH. C'est plus fiable que l'ICMP, souvent filtré (security groups AWS), et ça
// mesure ce qui compte : peut-on joindre sshd.
package probe

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
)

// Result est le résultat d'un test.
type Result struct {
	Up      bool
	Latency time.Duration // temps d'établissement de la connexion TCP (≈ un aller-retour)
	Reason  string        // pourquoi l'hôte est injoignable, en français court
}

// Dialer ouvre une connexion ; remplacé en test.
type Dialer func(ctx context.Context, network, addr string) (net.Conn, error)

// Pinger teste des hôtes en limitant le nombre de connexions simultanées.
type Pinger struct {
	Timeout time.Duration
	Dial    Dialer
	sem     chan struct{}
}

// New renvoie un Pinger (délai par hôte, connexions simultanées au plus).
func New(timeout time.Duration, parallel int) *Pinger {
	var d net.Dialer
	return &Pinger{Timeout: timeout, Dial: d.DialContext, sem: make(chan struct{}, max(1, parallel))}
}

// Ping teste host:port. Bloquant : à appeler depuis une commande Bubble Tea.
func (p *Pinger) Ping(host, port string) Result {
	p.sem <- struct{}{}
	defer func() { <-p.sem }()

	ctx, cancel := context.WithTimeout(context.Background(), p.Timeout)
	defer cancel()
	start := time.Now()
	conn, err := p.Dial(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return Result{Reason: reason(err)}
	}
	lat := time.Since(start)
	conn.Close()
	return Result{Up: true, Latency: lat}
}

func reason(err error) string {
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return "délai dépassé"
	case errors.As(err, &dnsErr):
		return "nom inconnu (DNS)"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "port fermé"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return "réseau inaccessible (VPN ?)"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "délai dépassé"
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		msg = msg[i+2:]
	}
	return msg
}
