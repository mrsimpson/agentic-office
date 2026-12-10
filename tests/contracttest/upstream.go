package contracttest

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
)

// Upstream is a stand-in for the internet behind a proxy. A test hands its address to the real
// nono as the upstream proxy (NONO_UPSTREAM_PROXY), so nono sends every request that its policy
// lets through to Upstream and nothing to the real hosts. Upstream records the host of each
// CONNECT and answers every request with 502, so no request leaves this computer.
type Upstream struct {
	// Addr is host:port of the proxy.
	Addr string

	mu    sync.Mutex
	hosts []string
}

// StartUpstream starts an Upstream that stops when the test ends.
func StartUpstream(t testing.TB) *Upstream {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u := &Upstream{Addr: ln.Addr().String()}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go u.serve(c)
		}
	}()
	return u
}

func (u *Upstream) serve(c net.Conn) {
	defer c.Close()
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return
	}
	if f := strings.Fields(line); len(f) >= 2 && f[0] == "CONNECT" {
		host, _, _ := strings.Cut(f[1], ":")
		u.mu.Lock()
		u.hosts = append(u.hosts, host)
		u.mu.Unlock()
	}
	_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
}

// Hosts returns the hosts that reached Upstream, in order.
func (u *Upstream) Hosts() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.hosts...)
}
