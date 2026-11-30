package probe

import (
	"context"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestPingUp(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	r := New(2*time.Second, 4).Ping("127.0.0.1", port)
	if !r.Up || r.Latency <= 0 || r.Reason != "" {
		t.Fatalf("résultat = %+v", r)
	}
}

func TestPingRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close() // plus personne n'écoute
	if r := New(2*time.Second, 4).Ping("127.0.0.1", port); r.Up || r.Reason != "port fermé" {
		t.Fatalf("résultat = %+v", r)
	}
}

func TestPingTimeout(t *testing.T) {
	p := New(50*time.Millisecond, 4)
	p.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	start := time.Now()
	r := p.Ping("10.88.7.80", "22")
	if r.Up || r.Reason != "délai dépassé" {
		t.Fatalf("résultat = %+v", r)
	}
	if time.Since(start) > time.Second {
		t.Fatal("le délai doit être respecté")
	}
}

func TestPingDNS(t *testing.T) {
	p := New(time.Second, 4)
	p.Dial = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "x"}}
	}
	if r := p.Ping("x", "22"); r.Reason != "nom inconnu (DNS)" {
		t.Fatalf("raison = %q", r.Reason)
	}
}

func TestPingParallelLimit(t *testing.T) {
	p := New(time.Second, 2)
	var cur, peak atomic.Int32
	p.Dial = func(context.Context, string, string) (net.Conn, error) {
		n := cur.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		cur.Add(-1)
		return nil, &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
	}
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() { p.Ping("h", "22"); done <- struct{}{} }()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if peak.Load() > 2 {
		t.Fatalf("%d connexions simultanées, limite 2", peak.Load())
	}
}
